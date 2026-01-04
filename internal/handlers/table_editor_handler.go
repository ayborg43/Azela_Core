package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/database"
	"gospabase/internal/middleware"
)

// TableEditorHandler handles table editor API requests
type TableEditorHandler struct {
	sqlEditor *database.SQLEditor
	projectDB *database.ProjectAwareDB
}

// NewTableEditorHandler creates a new table editor handler
func NewTableEditorHandler() *TableEditorHandler {
	return &TableEditorHandler{
		sqlEditor: database.NewSQLEditor(),
		projectDB: database.NewProjectAwareDB(),
	}
}

// GetProjectTableData retrieves data from a specific table within a project with pagination
func (h *TableEditorHandler) GetProjectTableData(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	tableName := c.Param("table_name")

	// Get pagination parameters
	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSizeStr := c.DefaultQuery("page_size", "50")
	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 1000 {
		pageSize = 50
	}

	offset := (page - 1) * pageSize

	// Build query with pagination and project isolation
	baseQuery := "SELECT * FROM " + tableName + " LIMIT " + strconv.Itoa(pageSize) + " OFFSET " + strconv.Itoa(offset)

	// Execute query with project isolation
	result, err := h.projectDB.ExecuteProjectQuery(baseQuery, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Get total count for pagination info
	countQuery := "SELECT COUNT(*) FROM " + tableName
	countResult, err := h.projectDB.ExecuteProjectQuery(countQuery, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var totalCount int
	if len(countResult.Rows) > 0 {
		if countRow, ok := countResult.Rows[0].([]interface{}); ok && len(countRow) > 0 {
			if len(countRow) > 0 {
				countVal := countRow[0]
				// Handle different possible types for count
				switch v := countVal.(type) {
				case int64:
					totalCount = int(v)
				case int:
					totalCount = v
				case float64:
					totalCount = int(v)
				default:
					totalCount = 0
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data":        result,
		"page":        page,
		"page_size":   pageSize,
		"total":       totalCount,
		"total_pages": (totalCount + pageSize - 1) / pageSize,
	})
}

// UpdateProjectRow updates a specific row in a table within a project
func (h *TableEditorHandler) UpdateProjectRow(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	tableName := c.Param("table_name")
	rowId := c.Param("row_id")

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate table name and row ID to prevent SQL injection
	if !isValidTableName(tableName) || !isValidRowId(rowId) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name or row ID"})
		return
	}

	// Use the project-aware database to update the row
	err := h.projectDB.UpdateProjectRow(tableName, rowId, req, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Row updated successfully"})
}

// InsertProjectRow inserts a new row into a table within a project
func (h *TableEditorHandler) InsertProjectRow(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	tableName := c.Param("table_name")

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate table name to prevent SQL injection
	if !isValidTableName(tableName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name"})
		return
	}

	// Use the project-aware database to insert the row
	err := h.projectDB.InsertProjectRow(tableName, req, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Row inserted successfully",
	})
}

// DeleteProjectRow deletes a specific row from a table within a project
func (h *TableEditorHandler) DeleteProjectRow(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	tableName := c.Param("table_name")
	rowId := c.Param("row_id")

	// Validate table name and row ID to prevent SQL injection
	if !isValidTableName(tableName) || !isValidRowId(rowId) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name or row ID"})
		return
	}

	// Use the project-aware database to delete the row
	err := h.projectDB.DeleteProjectRow(tableName, rowId, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Row deleted successfully"})
}

// isValidTableName checks if the table name is valid (simple validation)
func isValidTableName(name string) bool {
	// In a real implementation, you would have more robust validation
	// and possibly check against a list of allowed tables
	return len(name) > 0 && len(name) < 64 &&
		   strings.IndexFunc(name, func(r rune) bool {
			   return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
		   }) == -1
}

// isValidRowId checks if the row ID is valid
func isValidRowId(id string) bool {
	// In a real implementation, you would validate based on your primary key type
	// For now, we'll just check if it's a valid UUID or integer
	if len(id) == 0 {
		return false
	}

	// Try to parse as UUID first
	if _, err := uuid.Parse(id); err == nil {
		return true
	}

	// Try to parse as integer
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

// isValidColumnName checks if the column name is valid
func isValidColumnName(name string) bool {
	return len(name) > 0 && len(name) < 64 &&
		   strings.IndexFunc(name, func(r rune) bool {
			   return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
		   }) == -1
}

// hasProjectIDColumn checks if a table has a project_id column
// This is a simplified check - in a real implementation, you'd query the database schema
func hasProjectIDColumn(tableName string) bool {
	// For now, assume certain tables have project_id
	// In a real implementation, you'd check the actual table schema
	projectTables := map[string]bool{
		"users": false, // users table doesn't have project_id
		"projects": false, // projects table is the main project table
		"project_members": false, // project_members is already project-specific
		"api_keys": false, // api_keys is already project-specific
		// Add other tables that don't have project_id
	}

	_, exists := projectTables[tableName]
	return !exists // Return true if it's NOT in the list of tables without project_id
}