package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
	"gospabase/internal/auth"
	"gospabase/internal/ratelimit"
)

// SecurityMiddleware handles security-related middleware
type SecurityMiddleware struct {
	authService    *auth.AuthService
	rateLimiter    ratelimit.RateLimiter
	dbPool         *pgxpool.Pool
}

// NewSecurityMiddleware creates a new security middleware
func NewSecurityMiddleware(rateLimiter ratelimit.RateLimiter, dbPool *pgxpool.Pool) *SecurityMiddleware {
	return &SecurityMiddleware{
		authService: auth.NewAuthService(nil),
		rateLimiter: rateLimiter,
		dbPool:      dbPool,
	}
}

// APISecurityMiddleware provides API security including authentication and rate limiting
func (sm *SecurityMiddleware) APISecurityMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get project ID from URL parameter
		projectIDStr := c.Param("project_id")
		if projectIDStr == "" {
			// Try to get from query parameter
			projectIDStr = c.Query("project_id")
		}
		
		if projectIDStr == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "project_id is required"})
			c.Abort()
			return
		}
		
		projectID, err := uuid.Parse(projectIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid project ID"})
			c.Abort()
			return
		}
		
		// Check rate limits
		endpoint := c.Request.URL.Path
		allowed, err := sm.rateLimiter.Allow(projectID, endpoint)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "rate limit check failed"})
			c.Abort()
			return
		}
		
		if !allowed {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			c.Abort()
			return
		}
		
		// Validate authentication
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authorization header required"})
			c.Abort()
			return
		}

		var userID uuid.UUID
		var isAPIKey bool

		if strings.HasPrefix(authHeader, "Bearer ") {
			// JWT token authentication
			token := strings.TrimPrefix(authHeader, "Bearer ")

			claims, err := sm.authService.ValidateJWT(token)
			if err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
				c.Abort()
				return
			}

			userID = claims.UserID
			isAPIKey = false
		} else if strings.HasPrefix(authHeader, "ApiKey ") || strings.HasPrefix(authHeader, "APIKey ") {
			// API key authentication
			apiKey := strings.TrimPrefix(strings.TrimPrefix(authHeader, "ApiKey "), "APIKey ")

			apiKeyRecord, err := sm.validateAPIKey(apiKey)
			if err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid API key"})
				c.Abort()
				return
			}

			// Check if the API key belongs to the project
			if apiKeyRecord.ProjectID != projectID {
				c.JSON(http.StatusForbidden, gin.H{"error": "API key does not belong to this project"})
				c.Abort()
				return
			}

			// For API key, we'll set the user ID to the creator of the API key
			userID = apiKeyRecord.CreatedBy
			isAPIKey = true
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization format"})
			c.Abort()
			return
		}

		// Verify user has access to the project
		hasAccess, err := sm.userHasProjectAccess(userID, projectID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check project access"})
			c.Abort()
			return
		}
		
		if !hasAccess {
			c.JSON(http.StatusForbidden, gin.H{"error": "access denied to project"})
			c.Abort()
			return
		}
		
		// Set context values
		c.Set("user_id", userID)
		c.Set("project_id", projectID)
		c.Set("is_api_key", isAPIKey)
		
		c.Next()
	}
}

// RateLimitMiddleware applies rate limiting to specific endpoints
func (sm *SecurityMiddleware) RateLimitMiddleware(limit rate.Limit, burst int) gin.HandlerFunc {
	// Create a temporary limiter for this specific rate limit
	tempLimiter := rate.NewLimiter(limit, burst)
	
	return func(c *gin.Context) {
		if !tempLimiter.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
				"limit": int(limit),
				"burst": burst,
			})
			c.Abort()
			return
		}
		
		c.Next()
	}
}

// SecurityHeadersMiddleware adds security headers to responses
func (sm *SecurityMiddleware) SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Set security headers
		c.Header("X-Frame-Options", "DENY")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-XSS-Protection", "1; mode=block")
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self' data:; connect-src 'self' https://*.supabase.co https://*.supabase.com; frame-ancestors 'none';")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		
		c.Next()
	}
}

// RequestValidationMiddleware validates incoming requests for security
func (sm *SecurityMiddleware) RequestValidationMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Limit request size
		const maxRequestSize = 10 << 20 // 10 MB
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestSize)
		
		// Validate content type for JSON endpoints
		if strings.Contains(c.Request.URL.Path, "/api/") && 
		   (c.Request.Method == "POST" || c.Request.Method == "PUT" || c.Request.Method == "PATCH") {
			contentType := c.GetHeader("Content-Type")
			if !strings.HasPrefix(contentType, "application/json") {
				c.JSON(http.StatusBadRequest, gin.H{"error": "content type must be application/json"})
				c.Abort()
				return
			}
		}
		
		// Validate URL length
		if len(c.Request.URL.Path) > 2048 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "URL too long"})
			c.Abort()
			return
		}
		
		// Validate query parameters
		for key, values := range c.Request.URL.Query() {
			if len(key) > 100 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter name too long"})
				c.Abort()
				return
			}
			
			for _, value := range values {
				if len(value) > 1000 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter value too long"})
					c.Abort()
					return
				}
				
				// Check for potential SQL injection patterns
				if containsSQLInjectionPattern(value) {
					c.JSON(http.StatusBadRequest, gin.H{"error": "potential SQL injection detected"})
					c.Abort()
					return
				}
				
				// Check for potential XSS patterns
				if containsXSSPattern(value) {
					c.JSON(http.StatusBadRequest, gin.H{"error": "potential XSS attack detected"})
					c.Abort()
					return
				}
			}
		}
		
		c.Next()
	}
}

// containsSQLInjectionPattern checks for common SQL injection patterns
func containsSQLInjectionPattern(input string) bool {
	patterns := []string{
		"' OR '1'='1",
		"' OR 1=1--",
		"' OR 1=1#",
		"' OR 1=1/*",
		" UNION ",
		" UNION ALL ",
		" SELECT ",
		" INSERT ",
		" UPDATE ",
		" DELETE ",
		" DROP ",
		" CREATE ",
		" ALTER ",
		" EXEC ",
		" EXECUTE ",
		" xp_",
		" sp_",
		"--",
		"/*",
		"*/",
		";--",
		";--",
	}
	
	inputLower := strings.ToLower(input)
	for _, pattern := range patterns {
		if strings.Contains(inputLower, strings.ToLower(pattern)) {
			return true
		}
	}
	
	return false
}

// containsXSSPattern checks for common XSS patterns
func containsXSSPattern(input string) bool {
	patterns := []string{
		"<script",
		"</script>",
		"javascript:",
		"vbscript:",
		"onload=",
		"onerror=",
		"onclick=",
		"onmouseover=",
		"onfocus=",
		"onblur=",
		"onchange=",
		"onsubmit=",
		"eval(",
		"expression(",
		"alert(",
		"document.cookie",
		"document.location",
		"window.location",
	}
	
	inputLower := strings.ToLower(input)
	for _, pattern := range patterns {
		if strings.Contains(inputLower, pattern) {
			return true
		}
	}
	
	return false
}

// AuditLogMiddleware logs API requests for auditing purposes
func (sm *SecurityMiddleware) AuditLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		
		// Process request
		c.Next()
		
		// Log the request
		duration := time.Since(start)
		
		// Get user and project IDs from context
		userID, _ := c.Get("user_id")
		projectID, _ := c.Get("project_id")
		
		// Create audit log entry
		auditEntry := map[string]interface{}{
			"timestamp":   time.Now(),
			"method":      c.Request.Method,
			"url":         c.Request.URL.Path,
			"status_code": c.Writer.Status(),
			"duration":    duration.Milliseconds(),
			"user_id":     userID,
			"project_id":  projectID,
			"remote_addr": c.ClientIP(),
			"user_agent":  c.Request.UserAgent(),
		}
		
		// In a real implementation, you'd save this to a database or log service
		// For now, we'll just log it
		fmt.Printf("AUDIT: %+v\n", auditEntry)
	}
}

// CORSWithCredentials sets up CORS with credentials support
func (sm *SecurityMiddleware) CORSWithCredentials() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "http://localhost:3000") // In production, make this configurable
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Header("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")
		
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		
		c.Next()
	}
}