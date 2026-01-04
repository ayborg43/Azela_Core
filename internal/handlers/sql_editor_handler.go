package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gospabase/internal/database"
	"gospabase/internal/middleware"
)

// SQLEditorHandler handles SQL editor API requests
type SQLEditorHandler struct {
	sqlEditor *database.SQLEditor
}

// NewSQLEditorHandler creates a new SQL editor handler
func NewSQLEditorHandler() *SQLEditorHandler {
	return &SQLEditorHandler{
		sqlEditor: database.NewSQLEditor(),
	}
}

// ExecuteProjectQuery handles SQL query execution requests within a project context
func (h *SQLEditorHandler) ExecuteProjectQuery(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	var req struct {
		Query string `json:"query" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Execute query within project context with proper isolation
	result, err := h.sqlEditor.ExecuteProjectQueryWithIsolation(req.Query, projectID.String())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetProjectTableSchema handles table schema requests within a project context
func (h *SQLEditorHandler) GetProjectTableSchema(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	tableName := c.Param("table_name")

	// In a real implementation, we'd ensure the table belongs to the project
	schema, err := h.sqlEditor.GetTableSchema(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, schema)
}

// GetProjectTables handles getting all table names within a project context
func (h *SQLEditorHandler) GetProjectTables(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// In a real implementation, we'd filter tables by project
	tables, err := h.sqlEditor.GetTables()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"tables": tables})
}

// GetProjectAutocompleteSuggestions handles autocomplete suggestions within a project context
func (h *SQLEditorHandler) GetProjectAutocompleteSuggestions(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	partialQuery := c.Query("partial_query")

	if partialQuery == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "partial_query parameter is required"})
		return
	}

	suggestions, err := h.sqlEditor.GetAutocompleteSuggestions(partialQuery)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"suggestions": suggestions})
}