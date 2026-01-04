package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/database"
	"gospabase/internal/middleware"
	"gospabase/internal/security"
)

// SecurityHandler handles security-related API requests
type SecurityHandler struct {
	securityService *security.SecurityService
}

// NewSecurityHandler creates a new security handler
func NewSecurityHandler(dbPool *pgxpool.Pool) *SecurityHandler {
	return &SecurityHandler{
		securityService: security.NewSecurityService(dbPool),
	}
}

// CreateAPIKey handles creating a new API key for a project
func (h *SecurityHandler) CreateAPIKey(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Name        string    `json:"name" binding:"required"`
		Permissions []string  `json:"permissions"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	apiKey, fullKey, err := h.securityService.CreateAPIKey(projectID, userUUID, req.Name, req.Permissions, req.ExpiresAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "API key created successfully",
		"api_key": fullKey, // Return the full API key to the user (they won't see it again)
		"key_info": apiKey,
	})
}

// ListProjectAPIKeys handles listing all API keys for a project
func (h *SecurityHandler) ListProjectAPIKeys(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	apiKeys, err := h.securityService.ListProjectAPIKeys(projectID, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"api_keys": apiKeys,
	})
}

// DeleteAPIKey handles deleting an API key
func (h *SecurityHandler) DeleteAPIKey(c *gin.Context) {
	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	keyIDStr := c.Param("key_id")
	keyID, err := uuid.Parse(keyIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid key ID"})
		return
	}

	err = h.securityService.DeleteAPIKey(keyID, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "API key deleted successfully",
	})
}

// RotateAPIKey handles rotating an API key (creating a new one and invalidating the old one)
func (h *SecurityHandler) RotateAPIKey(c *gin.Context) {
	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	keyIDStr := c.Param("key_id")
	keyID, err := uuid.Parse(keyIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid key ID"})
		return
	}

	newAPIKey, err := h.securityService.RotateAPIKey(keyID, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "API key rotated successfully",
		"new_api_key": newAPIKey, // Return the new API key (they won't see it again)
	})
}

// GetAPIKeyStats handles getting usage statistics for an API key
func (h *SecurityHandler) GetAPIKeyStats(c *gin.Context) {
	// Get user ID from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	keyIDStr := c.Param("key_id")
	keyID, err := uuid.Parse(keyIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid key ID"})
		return
	}

	// Verify user has access to this API key
	query := `
		SELECT ak.id
		FROM api_keys ak
		JOIN projects p ON ak.project_id = p.id
		WHERE ak.id = $1 AND (p.owner_id = $2 OR EXISTS (
			SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2
		))
	`

	var foundID uuid.UUID
	err = database.DB.QueryRow(context.Background(), query, keyID, userUUID).Scan(&foundID)
	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied to this API key"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify access"})
		return
	}

	stats, err := h.securityService.GetAPIKeyUsageStats(keyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stats": stats,
	})
}