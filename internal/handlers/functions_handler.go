package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/functions"
	"gospabase/internal/middleware"
)

// FunctionsHandler handles edge functions API requests
type FunctionsHandler struct {
	functionsService *functions.FunctionsService
}

// NewFunctionsHandler creates a new functions handler
func NewFunctionsHandler() *FunctionsHandler {
	functionsService := functions.NewFunctionsService()

	return &FunctionsHandler{
		functionsService: functionsService,
	}
}

// CreateProjectFunction handles creating a new edge function within a project
func (h *FunctionsHandler) CreateProjectFunction(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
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
		Name        string `json:"name" binding:"required"`
		Slug        string `json:"slug" binding:"required"`
		Content     string `json:"content" binding:"required"`
		Language    string `json:"language" binding:"required"`
		Description string `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you'd create the function with project association
	function, err := h.functionsService.CreateFunction(
		req.Name, req.Slug, req.Content, req.Language, req.Description, userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":  "Function created successfully",
		"function": function,
	})
}

// GetProjectFunction handles retrieving a function by slug within a project
func (h *FunctionsHandler) GetProjectFunction(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	slug := c.Param("slug")

	// In a real implementation, you'd check if the function belongs to the project
	function, err := h.functionsService.GetFunction(slug)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"function": function,
	})
}

// UpdateProjectFunction handles updating an existing function within a project
func (h *FunctionsHandler) UpdateProjectFunction(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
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

	slug := c.Param("slug")

	var req struct {
		Content     string `json:"content"`
		Description string `json:"description"`
		Enabled     bool   `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you'd check if the function belongs to the project
	err := h.functionsService.UpdateFunction(slug, req.Content, req.Description, req.Enabled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Function updated successfully",
	})
}

// DeleteProjectFunction handles deleting a function within a project
func (h *FunctionsHandler) DeleteProjectFunction(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	slug := c.Param("slug")

	// In a real implementation, you'd check if the function belongs to the project
	err := h.functionsService.DeleteFunction(slug)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Function deleted successfully",
	})
}

// ListProjectFunctions handles listing all functions for a project
func (h *FunctionsHandler) ListProjectFunctions(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context (assumes middleware sets this)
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

	// In a real implementation, you'd list functions that belong to the project
	functions, err := h.functionsService.ListFunctions(userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"functions": functions,
	})
}

// ExecuteProjectFunction handles executing a function within a project
func (h *FunctionsHandler) ExecuteProjectFunction(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	slug := c.Param("slug")

	var req functions.FunctionExecutionRequest
	req.FunctionSlug = slug

	// Parse the request body
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Set additional request properties
	req.Method = c.Request.Method
	req.Headers = make(map[string]string)
	for key, values := range c.Request.Header {
		if len(values) > 0 {
			req.Headers[key] = values[0]
		}
	}
	req.QueryParams = make(map[string]string)
	for key, values := range c.Request.URL.Query() {
		if len(values) > 0 {
			req.QueryParams[key] = values[0]
		}
	}

	result, err := h.functionsService.ExecuteFunction(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set response headers from the function result
	for key, value := range result.Headers {
		c.Header(key, value)
	}

	c.JSON(result.StatusCode, result)
}