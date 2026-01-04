package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/functions"
	"gospabase/internal/middleware"
)

// SecretsHandler handles HTTP requests for function secrets
type SecretsHandler struct {
	secretManager *functions.FunctionSecretManager
}

// NewSecretsHandler creates a new secrets handler
func NewSecretsHandler(secretManager *functions.FunctionSecretManager) *SecretsHandler {
	return &SecretsHandler{
		secretManager: secretManager,
	}
}

// CreateFunctionSecret handles creating a new function secret
func (sh *SecretsHandler) CreateFunctionSecret(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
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

	var req functions.FunctionSecretInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Get function ID from URL parameter
	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	secret, err := sh.secretManager.CreateFunctionSecret(functionID, req, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create function secret: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Function secret created successfully",
		"secret":  secret,
	})
}

// GetFunctionSecret handles getting a specific function secret
func (sh *SecretsHandler) GetFunctionSecret(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	secretIDStr := c.Param("secret_id")
	secretID, err := uuid.Parse(secretIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid secret ID"})
		return
	}

	secret, err := sh.secretManager.GetFunctionSecret(secretID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function secret not found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"secret": secret,
	})
}

// GetFunctionSecretByName handles getting a specific function secret by name
func (sh *SecretsHandler) GetFunctionSecretByName(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get function ID from URL parameter
	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	// Get secret name from URL parameter
	secretName := c.Param("secret_name")
	if secretName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Secret name is required"})
		return
	}

	secret, err := sh.secretManager.GetFunctionSecretByName(functionID, secretName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function secret not found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"secret": secret,
	})
}

// GetFunctionSecrets handles getting all secrets for a function
func (sh *SecretsHandler) GetFunctionSecrets(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get function ID from URL parameter
	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	secrets, err := sh.secretManager.GetFunctionSecrets(functionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get function secrets: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"secrets": secrets,
		"count":   len(secrets),
	})
}

// UpdateFunctionSecret handles updating an existing function secret
func (sh *SecretsHandler) UpdateFunctionSecret(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	_, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req functions.FunctionSecretInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	secretIDStr := c.Param("secret_id")
	secretID, err := uuid.Parse(secretIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid secret ID"})
		return
	}

	err = sh.secretManager.UpdateFunctionSecret(secretID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update function secret: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Function secret updated successfully",
		"secret_id": secretIDStr,
	})
}

// UpdateFunctionSecretValue handles updating only the value of an existing function secret
func (sh *SecretsHandler) UpdateFunctionSecretValue(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	var req struct {
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	secretIDStr := c.Param("secret_id")
	secretID, err := uuid.Parse(secretIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid secret ID"})
		return
	}

	err = sh.secretManager.UpdateFunctionSecretValue(secretID, req.Value)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update function secret value: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Function secret value updated successfully",
		"secret_id": secretIDStr,
	})
}

// DeleteFunctionSecret handles deleting (deactivating) a function secret
func (sh *SecretsHandler) DeleteFunctionSecret(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	secretIDStr := c.Param("secret_id")
	secretID, err := uuid.Parse(secretIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid secret ID"})
		return
	}

	err = sh.secretManager.DeleteFunctionSecret(secretID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete function secret: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Function secret deleted successfully",
		"secret_id": secretIDStr,
	})
}

// GetFunctionSecretValue handles getting the value of a function secret
func (sh *SecretsHandler) GetFunctionSecretValue(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	secretIDStr := c.Param("secret_id")
	secretID, err := uuid.Parse(secretIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid secret ID"})
		return
	}

	secretValue, err := sh.secretManager.GetFunctionSecretValue(secretID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function secret not found: " + err.Error()})
		return
	}

	// Note: This is a potentially sensitive operation that should be carefully considered
	// In a real implementation, you might want to restrict this endpoint or log access
	c.JSON(http.StatusOK, gin.H{
		"secret_value": secretValue,
	})
}

// GetFunctionSecretValueByName handles getting the value of a function secret by name
func (sh *SecretsHandler) GetFunctionSecretValueByName(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get function ID from URL parameter
	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	// Get secret name from URL parameter
	secretName := c.Param("secret_name")
	if secretName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Secret name is required"})
		return
	}

	secretValue, err := sh.secretManager.GetFunctionSecretValueByName(functionID, secretName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function secret not found: " + err.Error()})
		return
	}

	// Note: This is a potentially sensitive operation that should be carefully considered
	// In a real implementation, you might want to restrict this endpoint or log access
	c.JSON(http.StatusOK, gin.H{
		"secret_value": secretValue,
	})
}