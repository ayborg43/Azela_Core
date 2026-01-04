package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/auth"
	"gospabase/internal/projects"
)

// ProjectAuthMiddleware handles project-level authentication
type ProjectAuthMiddleware struct {
	authService    *auth.AuthService
	projectService *projects.ProjectService
}

// NewProjectAuthMiddleware creates a new project authentication middleware
func NewProjectAuthMiddleware() *ProjectAuthMiddleware {
	return &ProjectAuthMiddleware{
		authService:    auth.NewAuthService(nil),
		projectService: projects.NewProjectService(),
	}
}

// RequireProjectAuth validates project access using either JWT token or API key
func (m *ProjectAuthMiddleware) RequireProjectAuth(c *gin.Context) {
	// Get authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
		c.Abort()
		return
	}

	var token string
	var isAPIKey bool

	// Check if it's a Bearer token (JWT) or API key
	if strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimPrefix(authHeader, "Bearer ")
		isAPIKey = false
	} else if strings.HasPrefix(authHeader, "ApiKey ") || strings.HasPrefix(authHeader, "APIKey ") {
		token = strings.TrimPrefix(strings.TrimPrefix(authHeader, "ApiKey "), "APIKey ")
		isAPIKey = true
	} else {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization format"})
		c.Abort()
		return
	}

	var userID uuid.UUID
	var projectID uuid.UUID

	if isAPIKey {
		// Validate API key
		apiKey, err := m.projectService.ValidateAPIKey(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid API key"})
			c.Abort()
			return
		}

		projectID = apiKey.ProjectID
		// For API key, we don't have a direct user ID, so we'll just validate project access
		// In a real implementation, we might want to track which user created the API key
	} else {
		// Validate JWT token
		claims, err := m.authService.ValidateJWT(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		userID = claims.UserID

		// Get project ID from URL parameter
		projectIDStr := c.Param("project_id")
		if projectIDStr == "" {
			// Some endpoints might have project_id in different locations
			// For now, we'll check if it's in the context or query
			if projectIDStrFromQuery := c.Query("project_id"); projectIDStrFromQuery != "" {
				projectIDStr = projectIDStrFromQuery
			} else {
				// If no project_id in URL, we can't validate project access
				c.JSON(http.StatusBadRequest, gin.H{"error": "project_id is required"})
				c.Abort()
				return
			}
		}

		projectID, err = uuid.Parse(projectIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
			c.Abort()
			return
		}
	}

	// Verify user has access to the project
	if !isAPIKey {
		// Check if user is the owner or a member of the project
		project, err := m.projectService.GetProject(projectID)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "Project not found or access denied"})
			c.Abort()
			return
		}

		if project.OwnerID != userID {
			// Check if user is a member of the project
			members, err := m.projectService.GetProjectMembers(projectID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Error checking project membership"})
				c.Abort()
				return
			}

			hasAccess := false
			for _, member := range members {
				if member.UserID == userID {
					hasAccess = true
					break
				}
			}

			if !hasAccess {
				c.JSON(http.StatusForbidden, gin.H{"error": "You don't have access to this project"})
				c.Abort()
				return
			}
		}
	}

	// Set user ID and project ID in context for handlers to use
	if userID != uuid.Nil {
		c.Set("user_id", userID)
	}
	c.Set("project_id", projectID)

	c.Next()
}

// RequireProjectAuthForAPIKey validates access using API key only
func (m *ProjectAuthMiddleware) RequireProjectAuthForAPIKey(c *gin.Context) {
	// Get authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
		c.Abort()
		return
	}

	var token string

	// Check if it's an API key
	if strings.HasPrefix(authHeader, "ApiKey ") || strings.HasPrefix(authHeader, "APIKey ") {
		token = strings.TrimPrefix(strings.TrimPrefix(authHeader, "ApiKey "), "APIKey ")
	} else {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "API key required"})
		c.Abort()
		return
	}

	// Validate API key
	apiKey, err := m.projectService.ValidateAPIKey(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid API key"})
		c.Abort()
		return
	}

	// Get project ID from URL parameter
	projectIDStr := c.Param("project_id")
	if projectIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "project_id is required"})
		c.Abort()
		return
	}

	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		c.Abort()
		return
	}

	// Verify the API key belongs to the specified project
	if apiKey.ProjectID != projectID {
		c.JSON(http.StatusForbidden, gin.H{"error": "API key does not belong to this project"})
		c.Abort()
		return
	}

	// Set project ID in context for handlers to use
	c.Set("project_id", projectID)

	c.Next()
}

// GetProjectIDFromContext retrieves the project ID from the request context
func GetProjectIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	projectID, exists := c.Get("project_id")
	if !exists {
		return uuid.Nil, false
	}

	if projectUUID, ok := projectID.(uuid.UUID); ok {
		return projectUUID, true
	}

	return uuid.Nil, false
}

// GetUserIDFromContext retrieves the user ID from the request context
func GetUserIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	userID, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, false
	}

	if userUUID, ok := userID.(uuid.UUID); ok {
		return userUUID, true
	}

	return uuid.Nil, false
}