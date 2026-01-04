package migrations

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
)

// MigrationHandler handles HTTP requests for database migrations
type MigrationHandler struct {
	manager *MigrationManager
}

// NewMigrationHandler creates a new migration handler
func NewMigrationHandler(manager *MigrationManager) *MigrationHandler {
	return &MigrationHandler{
		manager: manager,
	}
}

// RunMigrations handles running pending migrations
func (h *MigrationHandler) RunMigrations(c *gin.Context) {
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

	// For now, we'll run a predefined set of migrations
	// In a real implementation, you'd load migrations from files or a database
	migrations := []Migration{
		{
			Name:        "add_users_last_login",
			Description: "Add last_login column to users table",
			UpSQL:       "ALTER TABLE users ADD COLUMN last_login TIMESTAMP",
			DownSQL:     "ALTER TABLE users DROP COLUMN last_login",
		},
		{
			Name:        "create_sessions_table",
			Description: "Create sessions table for session management",
			UpSQL: `
				CREATE TABLE sessions (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					token VARCHAR(255) UNIQUE NOT NULL,
					expires_at TIMESTAMP NOT NULL,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);
				CREATE INDEX idx_sessions_user_id ON sessions(user_id);
				CREATE INDEX idx_sessions_token ON sessions(token);
			`,
			DownSQL: `
				DROP TABLE IF EXISTS sessions;
			`,
		},
	}

	err := h.manager.RunMigrations(migrations)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to run migrations: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Migrations completed successfully",
		"count":   len(migrations),
	})
}

// GetAppliedMigrations handles getting applied migrations
func (h *MigrationHandler) GetAppliedMigrations(c *gin.Context) {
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

	migrations, err := h.manager.GetAppliedMigrations()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get applied migrations: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"migrations": migrations,
		"count":      len(migrations),
	})
}

// CreateSchemaChange handles creating a schema change
func (h *MigrationHandler) CreateSchemaChange(c *gin.Context) {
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

	var change SchemaChange
	if err := c.ShouldBindJSON(&change); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Validate operation
	allowedOperations := map[string]bool{
		"create_table":    true,
		"alter_table":     true,
		"drop_table":      true,
		"add_column":      true,
		"drop_column":     true,
		"add_index":       true,
		"drop_index":      true,
		"add_constraint":  true,
		"drop_constraint": true,
		"rename_table":    true,
		"rename_column":   true,
		"modify_column":   true,
		"truncate_table":  true,
		"create_function": true,
		"drop_function":   true,
		"create_view":     true,
		"drop_view":       true,
		"create_type":     true,
		"drop_type":       true,
		"create_schema":   true,
		"drop_schema":     true,
	}

	if !allowedOperations[strings.ToLower(change.Operation)] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported operation: " + change.Operation})
		return
	}

	if err := h.manager.CreateSchemaChange(change); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create schema change: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Schema change created successfully",
		"change":  change,
	})
}

// CreateTable handles creating a new table
func (h *MigrationHandler) CreateTable(c *gin.Context) {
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

	var req struct {
		TableName  string            `json:"table_name" binding:"required"`
		Columns    map[string]string `json:"columns" binding:"required"`
		Constraints map[string]string `json:"constraints"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.CreateTable(req.TableName, req.Columns, req.Constraints)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create table: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":   "Table created successfully",
		"table":     req.TableName,
		"columns":   req.Columns,
	})
}

// DropTable handles dropping a table
func (h *MigrationHandler) DropTable(c *gin.Context) {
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

	var req struct {
		TableName string `json:"table_name" binding:"required"`
		IfExists  bool   `json:"if_exists"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.DropTable(req.TableName, req.IfExists)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to drop table: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Table dropped successfully",
		"table":   req.TableName,
	})
}

// AddColumn handles adding a column to a table
func (h *MigrationHandler) AddColumn(c *gin.Context) {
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

	var req struct {
		TableName  string `json:"table_name" binding:"required"`
		ColumnName string `json:"column_name" binding:"required"`
		ColumnType string `json:"column_type" binding:"required"`
		Constraint string `json:"constraint"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.AddColumn(req.TableName, req.ColumnName, req.ColumnType, req.Constraint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add column: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Column added successfully",
		"table":   req.TableName,
		"column":  req.ColumnName,
		"type":    req.ColumnType,
	})
}

// DropColumn handles dropping a column from a table
func (h *MigrationHandler) DropColumn(c *gin.Context) {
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

	var req struct {
		TableName  string `json:"table_name" binding:"required"`
		ColumnName string `json:"column_name" binding:"required"`
		IfExists   bool   `json:"if_exists"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.DropColumn(req.TableName, req.ColumnName, req.IfExists)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to drop column: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Column dropped successfully",
		"table":   req.TableName,
		"column":  req.ColumnName,
	})
}

// RenameTable handles renaming a table
func (h *MigrationHandler) RenameTable(c *gin.Context) {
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

	var req struct {
		OldName string `json:"old_name" binding:"required"`
		NewName string `json:"new_name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.RenameTable(req.OldName, req.NewName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to rename table: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Table renamed successfully",
		"old":     req.OldName,
		"new":     req.NewName,
	})
}

// AddIndex handles adding an index to a table
func (h *MigrationHandler) AddIndex(c *gin.Context) {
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

	var req struct {
		TableName string `json:"table_name" binding:"required"`
		IndexName string `json:"index_name" binding:"required"`
		Column    string `json:"column" binding:"required"`
		Unique    bool   `json:"unique"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.AddIndex(req.TableName, req.IndexName, req.Column, req.Unique)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add index: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Index added successfully",
		"table":   req.TableName,
		"index":   req.IndexName,
		"column":  req.Column,
		"unique":  req.Unique,
	})
}

// GenerateMigration handles generating a migration based on schema changes
func (h *MigrationHandler) GenerateMigration(c *gin.Context) {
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

	var req struct {
		Operation string                 `json:"operation" binding:"required"`
		TableName string                 `json:"table_name" binding:"required"`
		Params    map[string]interface{} `json:"params"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	migration, err := h.manager.GenerateMigration(req.Operation, req.TableName, req.Params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate migration: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"migration": migration,
	})
}

// RollbackMigration handles rolling back a migration
func (h *MigrationHandler) RollbackMigration(c *gin.Context) {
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

	migrationName := c.Param("migration_name")
	if migrationName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Migration name is required"})
		return
	}

	err := h.manager.RollbackMigration(migrationName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to rollback migration: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Migration rolled back successfully",
		"migration": migrationName,
	})
}

// GetMigrationStatus handles getting migration status
func (h *MigrationHandler) GetMigrationStatus(c *gin.Context) {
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

	appliedMigrations, err := h.manager.GetAppliedMigrations()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get migration status: " + err.Error()})
		return
	}

	// In a real implementation, you'd also check for pending migrations
	// For now, we'll just return the applied migrations count
	pendingCount := 0 // This would be calculated in a real implementation

	c.JSON(http.StatusOK, gin.H{
		"applied_count": len(appliedMigrations),
		"pending_count": pendingCount,
		"status":        "complete", // or "pending" if there are pending migrations
		"applied_migrations": appliedMigrations,
	})
}