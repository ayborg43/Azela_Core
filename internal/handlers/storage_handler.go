package handlers

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/middleware"
	"gospabase/internal/storage"
)

// StorageHandler handles storage API requests
type StorageHandler struct {
	storageService *storage.StorageService
}

// NewStorageHandler creates a new storage handler
func NewStorageHandler(storageService *storage.StorageService) *StorageHandler {
	return &StorageHandler{
		storageService: storageService,
	}
}

// CreateProjectBucket handles creating a new storage bucket within a project
func (h *StorageHandler) CreateProjectBucket(c *gin.Context) {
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
		Name   string `json:"name" binding:"required"`
		Public bool   `json:"public"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you'd create the bucket with project association
	// For now, we'll just track the project ID internally
	bucket, err := h.storageService.CreateBucket(req.Name, userUUID, req.Public)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you'd associate the bucket with the project
	// This might involve storing the project ID in a separate table or metadata

	c.JSON(http.StatusCreated, gin.H{
		"message": "Bucket created successfully",
		"bucket":  bucket,
	})
}

// GetProjectBucket handles retrieving a bucket by name within a project
func (h *StorageHandler) GetProjectBucket(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	name := c.Param("bucket_name")

	// In a real implementation, you'd check if the bucket belongs to the project
	bucket, err := h.storageService.GetBucket(name)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"bucket": bucket,
	})
}

// ListProjectBuckets handles listing all buckets for a project
func (h *StorageHandler) ListProjectBuckets(c *gin.Context) {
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

	// In a real implementation, you'd list buckets that belong to the project
	buckets, err := h.storageService.ListBuckets(userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"buckets": buckets,
	})
}

// DeleteProjectBucket handles deleting a bucket within a project
func (h *StorageHandler) DeleteProjectBucket(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	name := c.Param("bucket_name")

	// In a real implementation, you'd check if the bucket belongs to the project
	err := h.storageService.DeleteBucket(name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Bucket deleted successfully",
	})
}

// UploadProjectFile handles uploading a file to a bucket within a project
func (h *StorageHandler) UploadProjectFile(c *gin.Context) {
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

	bucketName := c.Param("bucket_name")

	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to parse multipart form"})
		return
	}

	// Get file from form
	files := form.File["file"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
		return
	}

	fileHeader := files[0]

	// Get file path from form or use filename
	filePath := c.PostForm("path")
	if filePath == "" {
		filePath = fileHeader.Filename
	}

	public := c.PostForm("public") == "true"

	// Open the file
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to open file"})
		return
	}
	defer file.Close()

	// Upload the file
	uploadedFile, err := h.storageService.UploadFile(
		bucketName,
		filePath,
		file,
		fileHeader.Size,
		fileHeader.Header.Get("Content-Type"),
		public,
		userUUID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "File uploaded successfully",
		"file":    uploadedFile,
	})
}

// GetProjectFile handles retrieving a file by path within a project
func (h *StorageHandler) GetProjectFile(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	bucketName := c.Param("bucket_name")
	filePath := c.Param("file_path")

	file, err := h.storageService.GetFile(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	// Check if file is public or user has access
	if !file.Public {
		// Check if user is authenticated and owns the file
		_, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			return
		}

		// In a real implementation, you would check if the user owns the bucket
		// For now, we'll just allow access if authenticated
	}

	// Get file content
	content, err := h.storageService.GetFileContent(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to retrieve file content: %v", err)})
		return
	}

	// Set content type and return file
	c.Data(http.StatusOK, file.ContentType, content)
}

// DeleteProjectFile handles deleting a file from a bucket within a project
func (h *StorageHandler) DeleteProjectFile(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	bucketName := c.Param("bucket_name")
	filePath := c.Param("file_path")

	// Check if user has access to the bucket
	_, exists = c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	// In a real implementation, you would check if the user owns the bucket
	// For now, we'll just check if authenticated

	err := h.storageService.DeleteFile(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "File deleted successfully",
	})
}

// ListProjectFiles handles listing all files in a bucket within a project
func (h *StorageHandler) ListProjectFiles(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	bucketName := c.Param("bucket_name")
	prefix := c.Query("prefix")

	// Check if bucket is public or user has access
	bucket, err := h.storageService.GetBucket(bucketName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	// If bucket is not public, check if user is authenticated and owns the bucket
	if !bucket.Public {
		_, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			return
		}

		// In a real implementation, you would check if the user owns the bucket
		// For now, we'll just allow access if authenticated
	}

	files, err := h.storageService.ListFiles(bucketName, prefix)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"files": files,
	})
}

// GetProjectPresignedURL handles generating a presigned URL for a file within a project
func (h *StorageHandler) GetProjectPresignedURL(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	bucketName := c.Param("bucket_name")
	filePath := c.Param("file_path")

	var req struct {
		ExpirySeconds int `json:"expiry_seconds"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.ExpirySeconds <= 0 {
		req.ExpirySeconds = 3600 // Default to 1 hour
	}

	expiry := time.Duration(req.ExpirySeconds) * time.Second

	url, err := h.storageService.GetPresignedURL(bucketName, filePath, expiry)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"presigned_url": url,
	})
}