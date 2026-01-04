package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// StorageConfig holds storage configuration
type StorageConfig struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	UseSSL          bool
	Region          string
}

// ProjectStorageManager handles project-specific storage operations
type ProjectStorageManager struct {
	minioClient *minio.Client
	config      *StorageConfig
}

// NewProjectStorageManager creates a new project storage manager
func NewProjectStorageManager(config *StorageConfig) (*ProjectStorageManager, error) {
	// Initialize MinIO client
	minioClient, err := minio.New(config.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKeyID, config.SecretAccessKey, ""),
		Secure: config.UseSSL,
		Region: config.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create MinIO client: %v", err)
	}

	return &ProjectStorageManager{
		minioClient: minioClient,
		config:      config,
	}, nil
}

// CreateProjectBucket creates a storage bucket for a specific project
func (psm *ProjectStorageManager) CreateProjectBucket(projectID uuid.UUID) error {
	bucketName := psm.getProjectBucketName(projectID)
	
	// Check if bucket already exists
	exists, err := psm.minioClient.BucketExists(context.Background(), bucketName)
	if err != nil {
		return fmt.Errorf("failed to check if bucket exists: %v", err)
	}
	
	if exists {
		return nil // Bucket already exists
	}
	
	// Create the bucket
	err = psm.minioClient.MakeBucket(context.Background(), bucketName, minio.MakeBucketOptions{})
	if err != nil {
		return fmt.Errorf("failed to create project bucket: %v", err)
	}
	
	return nil
}

// UploadProjectFile uploads a file to a project-specific location
func (psm *ProjectStorageManager) UploadProjectFile(projectID uuid.UUID, filePath string, file io.Reader, fileSize int64, contentType string, isPublic bool) error {
	bucketName := psm.getProjectBucketName(projectID)
	
	// Ensure the file path is within the project's namespace
	safeFilePath := psm.getProjectFilePath(projectID, filePath)
	
	// Upload the file
	_, err := psm.minioClient.PutObject(context.Background(), bucketName, safeFilePath, file, fileSize, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("failed to upload project file: %v", err)
	}
	
	return nil
}

// DownloadProjectFile downloads a file from a project-specific location
func (psm *ProjectStorageManager) DownloadProjectFile(projectID uuid.UUID, filePath string) (io.Reader, error) {
	bucketName := psm.getProjectBucketName(projectID)
	safeFilePath := psm.getProjectFilePath(projectID, filePath)

	object, err := psm.minioClient.GetObject(context.Background(), bucketName, safeFilePath, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to download project file: %v", err)
	}

	// Verify the object exists by attempting to stat it
	_, err = object.Stat()
	if err != nil {
		object.Close()
		return nil, fmt.Errorf("failed to verify project file: %v", err)
	}

	return object, nil
}

// DeleteProjectFile deletes a file from a project-specific location
func (psm *ProjectStorageManager) DeleteProjectFile(projectID uuid.UUID, filePath string) error {
	bucketName := psm.getProjectBucketName(projectID)
	safeFilePath := psm.getProjectFilePath(projectID, filePath)
	
	err := psm.minioClient.RemoveObject(context.Background(), bucketName, safeFilePath, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete project file: %v", err)
	}
	
	return nil
}

// ListProjectFiles lists files in a project-specific location
func (psm *ProjectStorageManager) ListProjectFiles(projectID uuid.UUID, prefix string) ([]minio.ObjectInfo, error) {
	bucketName := psm.getProjectBucketName(projectID)
	
	// Ensure prefix is within project namespace
	safePrefix := psm.getProjectFilePath(projectID, prefix)
	
	var objects []minio.ObjectInfo
	objectCh := psm.minioClient.ListObjects(context.Background(), bucketName, minio.ListObjectsOptions{
		Prefix:    safePrefix,
		Recursive: true,
	})
	
	for object := range objectCh {
		if object.Err != nil {
			return nil, fmt.Errorf("failed to list project files: %v", object.Err)
		}
		objects = append(objects, object)
	}
	
	return objects, nil
}

// GetProjectFileURL generates a presigned URL for a project-specific file
func (psm *ProjectStorageManager) GetProjectFileURL(projectID uuid.UUID, filePath string, expiry time.Duration) (string, error) {
	bucketName := psm.getProjectBucketName(projectID)
	safeFilePath := psm.getProjectFilePath(projectID, filePath)
	
	reqParams := make(url.Values)
	presignedURL, err := psm.minioClient.PresignedGetObject(context.Background(), bucketName, safeFilePath, expiry, reqParams)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL for project file: %v", err)
	}
	
	return presignedURL.String(), nil
}

// getProjectBucketName generates a bucket name for a project
func (psm *ProjectStorageManager) getProjectBucketName(projectID uuid.UUID) string {
	return fmt.Sprintf("project-%s", projectID.String())
}

// getProjectFilePath ensures the file path is within the project's namespace
func (psm *ProjectStorageManager) getProjectFilePath(projectID uuid.UUID, filePath string) string {
	// Clean the file path to prevent directory traversal
	cleanPath := filepath.Clean(filePath)
	
	// Ensure the path doesn't start with ../ or try to access parent directories
	if strings.HasPrefix(cleanPath, "../") || strings.Contains(cleanPath, "..") {
		cleanPath = strings.ReplaceAll(cleanPath, "../", "")
		cleanPath = strings.ReplaceAll(cleanPath, "..", "")
	}
	
	// Prepend project ID to ensure isolation
	return fmt.Sprintf("%s/%s", projectID.String(), cleanPath)
}

// GetProjectBucketInfo gets information about a project's storage bucket
func (psm *ProjectStorageManager) GetProjectBucketInfo(projectID uuid.UUID) (*minio.BucketInfo, error) {
	bucketName := psm.getProjectBucketName(projectID)
	
	// Check if bucket exists
	exists, err := psm.minioClient.BucketExists(context.Background(), bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to check if project bucket exists: %v", err)
	}
	
	if !exists {
		return nil, fmt.Errorf("project bucket does not exist")
	}
	
	// Return bucket name (minio.BucketInfo only has Name field)
	bucketInfo := minio.BucketInfo{
		Name: bucketName,
	}

	return &bucketInfo, nil
}

// GetProjectFileInfo gets information about a project-specific file
func (psm *ProjectStorageManager) GetProjectFileInfo(projectID uuid.UUID, filePath string) (*minio.ObjectInfo, error) {
	bucketName := psm.getProjectBucketName(projectID)
	safeFilePath := psm.getProjectFilePath(projectID, filePath)
	
	info, err := psm.minioClient.StatObject(context.Background(), bucketName, safeFilePath, minio.StatObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get project file info: %v", err)
	}
	
	return &info, nil
}

// SetProjectBucketPolicy sets the access policy for a project's bucket
func (psm *ProjectStorageManager) SetProjectBucketPolicy(projectID uuid.UUID, isPublic bool) error {
	bucketName := psm.getProjectBucketName(projectID)
	
	var policy string
	if isPublic {
		// Public read policy
		policy = fmt.Sprintf(`{
			"Version": "2012-10-17",
			"Statement": [
				{
					"Effect": "Allow",
					"Principal": {"AWS": ["*"]},
					"Action": ["s3:GetObject"],
					"Resource": ["arn:aws:s3:::%s/*"]
				}
			]
		}`, bucketName)
	} else {
		// Private policy (only allow authenticated users)
		policy = fmt.Sprintf(`{
			"Version": "2012-10-17",
			"Statement": [
				{
					"Effect": "Allow",
					"Principal": {"AWS": ["arn:aws:iam::account:user/*"]},
					"Action": ["s3:*"],
					"Resource": [
						"arn:aws:s3:::%s",
						"arn:aws:s3:::%s/*"
					]
				}
			]
		}`, bucketName, bucketName)
	}
	
	err := psm.minioClient.SetBucketPolicy(context.Background(), bucketName, policy)
	if err != nil {
		return fmt.Errorf("failed to set project bucket policy: %v", err)
	}
	
	return nil
}

// CleanupProjectStorage cleans up all storage resources for a project
func (psm *ProjectStorageManager) CleanupProjectStorage(projectID uuid.UUID) error {
	bucketName := psm.getProjectBucketName(projectID)
	
	// List all objects in the bucket
	objectCh := psm.minioClient.ListObjects(context.Background(), bucketName, minio.ListObjectsOptions{
		Recursive: true,
	})
	
	// Delete all objects
	var objectsToDelete []minio.ObjectInfo
	for object := range objectCh {
		if object.Err != nil {
			return fmt.Errorf("failed to list objects for cleanup: %v", object.Err)
		}
		objectsToDelete = append(objectsToDelete, object)
	}
	
	// Remove all objects
	for _, object := range objectsToDelete {
		err := psm.minioClient.RemoveObject(context.Background(), bucketName, object.Key, minio.RemoveObjectOptions{})
		if err != nil {
			return fmt.Errorf("failed to remove object during cleanup: %v", err)
		}
	}
	
	// Remove the bucket
	err := psm.minioClient.RemoveBucket(context.Background(), bucketName)
	if err != nil {
		return fmt.Errorf("failed to remove project bucket: %v", err)
	}
	
	return nil
}