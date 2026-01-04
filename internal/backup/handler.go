package backup

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
)

// BackupHandler handles HTTP requests for backup operations
type BackupHandler struct {
	manager *BackupManager
}

// NewBackupHandler creates a new backup handler
func NewBackupHandler(manager *BackupManager) *BackupHandler {
	return &BackupHandler{
		manager: manager,
	}
}

// CreateBackup handles creating a new backup
func (h *BackupHandler) CreateBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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
		Name        string     `json:"name" binding:"required"`
		Description string     `json:"description"`
		Type        BackupType `json:"type"`
		Tables      []string   `json:"tables"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Set default backup type if not provided
	if req.Type == "" {
		req.Type = FullBackup
	}

	// Validate backup type
	if req.Type != FullBackup && req.Type != Differential && req.Type != Incremental {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup type"})
		return
	}

	backup, err := h.manager.CreateBackup(projectID, req.Name, req.Description, req.Type, req.Tables)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create backup: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Backup created successfully",
		"backup":  backup,
	})
}

// GetBackup handles getting a specific backup
func (h *BackupHandler) GetBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	backupIDStr := c.Param("backup_id")
	backupID, err := uuid.Parse(backupIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup ID"})
		return
	}

	backup, err := h.manager.GetBackup(backupID, projectID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Backup not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"backup": backup,
	})
}

// ListBackups handles listing all backups for a project
func (h *BackupHandler) ListBackups(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	backups, err := h.manager.ListBackups(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list backups: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"backups": backups,
		"count":   len(backups),
	})
}

// DeleteBackup handles deleting a backup
func (h *BackupHandler) DeleteBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	backupIDStr := c.Param("backup_id")
	backupID, err := uuid.Parse(backupIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup ID"})
		return
	}

	err = h.manager.DeleteBackup(backupID, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete backup: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Backup deleted successfully",
		"backup_id": backupIDStr,
	})
}

// RestoreBackup handles restoring a backup
func (h *BackupHandler) RestoreBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	backupIDStr := c.Param("backup_id")
	backupID, err := uuid.Parse(backupIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup ID"})
		return
	}

	err = h.manager.RestoreBackup(backupID, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to restore backup: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Backup restored successfully",
		"backup_id": backupIDStr,
	})
}

// CreatePointInTimeBackup handles creating a point-in-time backup
func (h *BackupHandler) CreatePointInTimeBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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
		Timestamp time.Time `json:"timestamp" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	backup, err := h.manager.CreatePointInTimeBackup(projectID, req.Timestamp)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create point-in-time backup: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Point-in-time backup created successfully",
		"backup":  backup,
	})
}

// RestoreToPointInTime handles restoring to a specific point in time
func (h *BackupHandler) RestoreToPointInTime(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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
		Timestamp time.Time `json:"timestamp" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.RestoreToPointInTime(projectID, req.Timestamp)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to restore to point in time: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Database restored to point in time successfully",
		"timestamp": req.Timestamp,
	})
}

// CreateWALBackup handles creating a WAL backup
func (h *BackupHandler) CreateWALBackup(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	err := h.manager.CreateWALBackup(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create WAL backup: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "WAL backup created successfully",
		"project_id": projectID,
	})
}

// SetupPITR handles setting up point-in-time recovery
func (h *BackupHandler) SetupPITR(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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
		ArchiveCommand string `json:"archive_command" binding:"required"`
		RestoreCommand string `json:"restore_command" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	err := h.manager.SetupPITR(projectID, req.ArchiveCommand, req.RestoreCommand)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to setup PITR: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "PITR setup successfully",
		"project_id": projectID,
	})
}

// GetWALFiles handles getting WAL files for a time range
func (h *BackupHandler) GetWALFiles(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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
		StartTime time.Time `json:"start_time" binding:"required"`
		EndTime   time.Time `json:"end_time" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	walFiles, err := h.manager.GetWALFiles(projectID, req.StartTime, req.EndTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get WAL files: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"wal_files": walFiles,
		"count":     len(walFiles),
		"project_id": projectID,
		"start_time": req.StartTime,
		"end_time":   req.EndTime,
	})
}

// GetBackupStatus handles getting the status of a backup operation
func (h *BackupHandler) GetBackupStatus(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	backupIDStr := c.Param("backup_id")
	backupID, err := uuid.Parse(backupIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup ID"})
		return
	}

	status, err := h.manager.GetBackupStatus(backupID, projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get backup status: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"backup_id": backupIDStr,
		"status":    status,
	})
}

// CleanupOldBackups handles cleaning up old backups
func (h *BackupHandler) CleanupOldBackups(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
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

	err := h.manager.CleanupOldBackups(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to cleanup old backups: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Old backups cleaned up successfully",
		"project_id": projectID,
	})
}