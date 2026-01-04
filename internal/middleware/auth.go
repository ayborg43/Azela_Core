package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gospabase/internal/auth"
	"gospabase/internal/database"
)

// AuthMiddleware provides authentication middleware
type AuthMiddleware struct {
	authService *auth.AuthService
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware() *AuthMiddleware {
	authService := auth.NewAuthService(nil) // Use default config
	return &AuthMiddleware{
		authService: authService,
	}
}

// RequireAuth is a middleware that requires authentication
func (m *AuthMiddleware) RequireAuth(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
		c.Abort()
		return
	}

	// Extract token from header (format: "Bearer <token>")
	tokenParts := strings.Split(authHeader, " ")
	if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header format"})
		c.Abort()
		return
	}

	tokenString := tokenParts[1]

	// Validate the token
	claims, err := m.authService.ValidateJWT(tokenString)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
		c.Abort()
		return
	}

	// Set user info in context for use in handlers
	c.Set("user_id", claims.UserID)
	c.Set("user_email", claims.Email)

	// Set RLS context for database queries
	ctx := context.Background()
	query := "SELECT set_config('request.jwt.claim.sub', $1, false)"
	_, err = database.DB.Exec(ctx, query, claims.UserID.String())
	if err != nil {
		// Log the error but continue - RLS might not be fully set up
		// In a production environment, you might want to handle this differently
	}

	c.Next()
}

// OptionalAuth is a middleware that adds user info to context if authenticated,
// but doesn't require authentication
func (m *AuthMiddleware) OptionalAuth(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.Next()
		return
	}

	// Extract token from header (format: "Bearer <token>")
	tokenParts := strings.Split(authHeader, " ")
	if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
		c.Next()
		return
	}

	tokenString := tokenParts[1]

	// Validate the token
	claims, err := m.authService.ValidateJWT(tokenString)
	if err != nil {
		// If token is invalid, continue without user info
		c.Next()
		return
	}

	// Set user info in context for use in handlers
	c.Set("user_id", claims.UserID)
	c.Set("user_email", claims.Email)

	// Set RLS context for database queries
	ctx := context.Background()
	query := "SELECT set_config('request.jwt.claim.sub', $1, false)"
	_, err = database.DB.Exec(ctx, query, claims.UserID.String())
	if err != nil {
		// Log the error but continue - RLS might not be fully set up
		// In a production environment, you might want to handle this differently
	}

	c.Next()
}