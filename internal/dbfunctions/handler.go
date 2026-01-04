package dbfunctions

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
)

// DBFunctionHandler handles HTTP requests for database functions
type DBFunctionHandler struct {
	executor *DBFunctionExecutor
}

// NewDBFunctionHandler creates a new database function handler
func NewDBFunctionHandler(executor *DBFunctionExecutor) *DBFunctionHandler {
	return &DBFunctionHandler{
		executor: executor,
	}
}

// ExecuteFunction handles executing a database function
func (h *DBFunctionHandler) ExecuteFunction(c *gin.Context) {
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

	// Get function name from URL
	functionName := c.Param("function_name")
	if functionName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Function name is required"})
		return
	}

	// Parse function name (schema.function_name)
	parts := strings.Split(functionName, ".")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function name format, expected 'schema.function_name'"})
		return
	}

	schema := parts[0]
	name := parts[1]

	// Get arguments from request body
	var args []interface{}
	if err := c.ShouldBindJSON(&args); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON arguments: " + err.Error()})
		return
	}

	// Validate function arguments
	if err := h.executor.ValidateFunctionArgs(schema, name, args); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Execute the function
	result, err := h.executor.ExecuteFunction(schema, name, args)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to execute function: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"function": functionName,
		"result":   result,
	})
}

// ListFunctions handles listing available database functions
func (h *DBFunctionHandler) ListFunctions(c *gin.Context) {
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

	// Get schema from query parameter (default to 'public')
	schema := c.Query("schema")
	if schema == "" {
		schema = "public"
	}

	// Validate schema name
	if !isValidSchemaName(schema) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid schema name"})
		return
	}

	// List functions in the schema
	functionNames, err := h.executor.ListFunctionsInSchema(schema)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list functions: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"schema":   schema,
		"functions": functionNames,
		"count":    len(functionNames),
	})
}

// GetFunctionInfo handles getting detailed information about a specific function
func (h *DBFunctionHandler) GetFunctionInfo(c *gin.Context) {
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

	// Get function name from URL
	functionName := c.Param("function_name")
	if functionName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Function name is required"})
		return
	}

	// Parse function name (schema.function_name)
	parts := strings.Split(functionName, ".")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function name format, expected 'schema.function_name'"})
		return
	}

	schema := parts[0]
	name := parts[1]

	// Get function info
	fn, err := h.executor.GetFunctionInfo(schema, name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get function info: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"function": fn,
	})
}

// ExecuteFunctionByName handles executing a function by its qualified name
func (h *DBFunctionHandler) ExecuteFunctionByName(c *gin.Context) {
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

	// Get function name from URL
	functionName := c.Param("function_name")
	if functionName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Function name is required"})
		return
	}

	// Get arguments from request body
	var args []interface{}
	if err := c.ShouldBindJSON(&args); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON arguments: " + err.Error()})
		return
	}

	// Execute the function
	result, err := h.executor.ExecuteFunctionByName(functionName, args)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to execute function: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"function": functionName,
		"result":   result,
	})
}

// CreateFunction handles creating a new database function
func (h *DBFunctionHandler) CreateFunction(c *gin.Context) {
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

	// Parse request body
	var req struct {
		Schema     string   `json:"schema" binding:"required"`
		Name       string   `json:"name" binding:"required"`
		Language   string   `json:"language" binding:"required"`
		Definition string   `json:"definition" binding:"required"`
		Args       []string `json:"args"`
		ReturnType string   `json:"return_type" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Validate schema and function name
	if !isValidSchemaName(req.Schema) || !isValidFunctionName(req.Name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid schema or function name"})
		return
	}

	// Create the function
	err := h.executor.CreateFunction(req.Schema, req.Name, req.Language, req.Definition, req.Args, req.ReturnType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create function: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":  "Function created successfully",
		"function": req.Name,
		"schema":   req.Schema,
	})
}

// DropFunction handles dropping a database function
func (h *DBFunctionHandler) DropFunction(c *gin.Context) {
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

	// Get function name from URL
	functionName := c.Param("function_name")
	if functionName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Function name is required"})
		return
	}

	// Parse function name (schema.function_name)
	parts := strings.Split(functionName, ".")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid function name format, expected 'schema.function_name'"})
		return
	}

	schema := parts[0]
	name := parts[1]

	// Check if 'if_exists' query parameter is set
	ifExists := c.Query("if_exists") == "true"

	// Drop the function
	err := h.executor.DropFunction(schema, name, ifExists)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to drop function: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Function dropped successfully",
		"function": name,
		"schema":   schema,
	})
}