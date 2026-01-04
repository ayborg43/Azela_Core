package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
	"gospabase/internal/profiles"
)

// ProfileHandler handles user profile API requests
type ProfileHandler struct {
	profileService *profiles.UserProfileService
}

// NewProfileHandler creates a new profile handler
func NewProfileHandler() *ProfileHandler {
	profileService := profiles.NewUserProfileService()
	return &ProfileHandler{
		profileService: profileService,
	}
}

// GetProfile handles getting a user's profile
func (h *ProfileHandler) GetProfile(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	profile, err := h.profileService.GetProfile(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get profile: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"profile": profile,
	})
}

// UpdateProfile handles updating a user's profile
func (h *ProfileHandler) UpdateProfile(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var updates map[string]interface{}
	if err := c.ShouldBindJSON(&updates); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	profile, err := h.profileService.UpdateProfile(userID, updates)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update profile: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Profile updated successfully",
		"profile": profile,
	})
}

// AddCustomAttribute handles adding a custom attribute to a user's profile
func (h *ProfileHandler) AddCustomAttribute(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Key   string      `json:"key" binding:"required"`
		Value interface{} `json:"value" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.profileService.AddCustomAttribute(userID, req.Key, req.Value)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add custom attribute: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Custom attribute added successfully",
		"key":     req.Key,
		"value":   req.Value,
	})
}

// RemoveCustomAttribute handles removing a custom attribute from a user's profile
func (h *ProfileHandler) RemoveCustomAttribute(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Key string `json:"key" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.profileService.RemoveCustomAttribute(userID, req.Key)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove custom attribute: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Custom attribute removed successfully",
		"key":     req.Key,
	})
}

// GetCustomAttribute handles getting a specific custom attribute from a user's profile
func (h *ProfileHandler) GetCustomAttribute(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Attribute key is required"})
		return
	}

	value, err := h.profileService.GetCustomAttribute(userID, key)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Custom attribute not found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"key":   key,
		"value": value,
	})
}

// GetAllCustomAttributes handles getting all custom attributes for a user
func (h *ProfileHandler) GetAllCustomAttributes(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userIDInterface, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	userID, ok := userIDInterface.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	attributes, err := h.profileService.GetAllCustomAttributes(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get custom attributes: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"custom_attributes": attributes,
	})
}