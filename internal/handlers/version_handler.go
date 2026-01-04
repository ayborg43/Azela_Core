package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/functions"
	"gospabase/internal/middleware"
)

// VersionHandler handles HTTP requests for function versioning
type VersionHandler struct {
	versionManager *functions.VersionManager
}

// NewVersionHandler creates a new version handler
func NewVersionHandler(versionManager *functions.VersionManager) *VersionHandler {
	return &VersionHandler{
		versionManager: versionManager,
	}
}

// CreateFunctionVersion handles creating a new version of a function
func (vh *VersionHandler) CreateFunctionVersion(c *gin.Context) {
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

	var req struct {
		FunctionID  uuid.UUID `json:"function_id" binding:"required"`
		Version     string    `json:"version" binding:"required"`
		Content     string    `json:"content" binding:"required"`
		Language    string    `json:"language" binding:"required"`
		Description string    `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	version, err := vh.versionManager.CreateFunctionVersion(req.FunctionID, req.Version, req.Content, req.Language, req.Description, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create function version: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Function version created successfully",
		"version": version,
	})
}

// GetFunctionVersion handles getting a specific version of a function
func (vh *VersionHandler) GetFunctionVersion(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	versionIDStr := c.Param("version_id")
	versionID, err := uuid.Parse(versionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid version ID"})
		return
	}

	version, err := vh.versionManager.GetFunctionVersion(versionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function version not found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"version": version,
	})
}

// GetFunctionByVersion handles getting a specific version of a function by version string
func (vh *VersionHandler) GetFunctionByVersion(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	versionStr := c.Param("version")
	if versionStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Version is required"})
		return
	}

	version, err := vh.versionManager.GetFunctionByVersion(functionID, versionStr)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Function version not found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"version": version,
	})
}

// GetFunctionVersions handles getting all versions of a function
func (vh *VersionHandler) GetFunctionVersions(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	versions, err := vh.versionManager.GetFunctionVersions(functionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get function versions: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"versions": versions,
		"count":    len(versions),
	})
}

// ActivateVersion handles activating a specific version of a function
func (vh *VersionHandler) ActivateVersion(c *gin.Context) {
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

	versionIDStr := c.Param("version_id")
	versionID, err := uuid.Parse(versionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid version ID"})
		return
	}

	err = vh.versionManager.ActivateVersion(versionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to activate version: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Version activated successfully",
		"version_id": versionIDStr,
	})
}

// DeployVersion handles deploying a function version to an environment
func (vh *VersionHandler) DeployVersion(c *gin.Context) {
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

	var req struct {
		FunctionID  uuid.UUID `json:"function_id" binding:"required"`
		VersionID   uuid.UUID `json:"version_id" binding:"required"`
		Environment string    `json:"environment" binding:"required"`
		Description string    `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	deployment, err := vh.versionManager.DeployVersion(req.FunctionID, req.VersionID, userUUID, req.Environment, req.Description)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to deploy version: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Version deployed successfully",
		"deployment": deployment,
	})
}

// RollbackVersion handles rolling back to a previous version
func (vh *VersionHandler) RollbackVersion(c *gin.Context) {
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

	var req struct {
		FunctionID uuid.UUID `json:"function_id" binding:"required"`
		VersionID  uuid.UUID `json:"version_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := vh.versionManager.RollbackVersion(req.FunctionID, req.VersionID, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to rollback version: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":    "Version rolled back successfully",
		"function_id": req.FunctionID,
		"version_id": req.VersionID,
	})
}

// GetActiveVersion handles getting the currently active version of a function
func (vh *VersionHandler) GetActiveVersion(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	version, err := vh.versionManager.GetActiveVersion(functionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No active version found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"version": version,
	})
}

// GetActiveDeployment handles getting the currently active deployment for a function
func (vh *VersionHandler) GetActiveDeployment(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	functionIDStr := c.Param("function_id")
	functionID, err := uuid.Parse(functionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function ID"})
		return
	}

	deployment, err := vh.versionManager.GetActiveDeployment(functionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No active deployment found: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"deployment": deployment,
	})
}

// GetDeploymentsByVersion handles getting all deployments for a specific version
func (vh *VersionHandler) GetDeploymentsByVersion(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	versionIDStr := c.Param("version_id")
	versionID, err := uuid.Parse(versionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid version ID"})
		return
	}

	deployments, err := vh.versionManager.GetDeploymentsByVersion(versionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get deployments: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"deployments": deployments,
		"count":       len(deployments),
	})
}

// GetDeploymentsByEnvironment handles getting all deployments for a specific environment
func (vh *VersionHandler) GetDeploymentsByEnvironment(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	environment := c.Param("environment")
	if environment == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Environment is required"})
		return
	}

	deployments, err := vh.versionManager.GetDeploymentsByEnvironment(environment)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get deployments: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"deployments": deployments,
		"count":       len(deployments),
		"environment": environment,
	})
}

// CreateVersionFromCurrent handles creating a new version based on the current active version
func (vh *VersionHandler) CreateVersionFromCurrent(c *gin.Context) {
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

	var req struct {
		FunctionID  uuid.UUID `json:"function_id" binding:"required"`
		NewVersion  string    `json:"new_version" binding:"required"`
		Description string    `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	version, err := vh.versionManager.CreateVersionFromCurrent(req.FunctionID, req.NewVersion, req.Description, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create version from current: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "New version created from current successfully",
		"version": version,
	})
}