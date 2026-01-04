package storage

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"gospabase/internal/database"
)


// Bucket represents a storage bucket
type Bucket struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	OwnerID     uuid.UUID `json:"owner_id"`
	Public      bool      `json:"public"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	FileCount   int64     `json:"file_count"`
	Size        int64     `json:"size"`
}

// File represents a stored file
type File struct {
	ID          uuid.UUID `json:"id"`
	BucketID    uuid.UUID `json:"bucket_id"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	ETag        string    `json:"etag"`
	Public      bool      `json:"public"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// StorageService provides storage services
type StorageService struct {
	db                *pgxpool.Pool
	client            *minio.Client
	config            *StorageConfig
	projectStorageMgr *ProjectStorageManager
}

// NewStorageService creates a new storage service
func NewStorageService(config *StorageConfig) (*StorageService, error) {
	// Initialize MinIO client
	minioClient, err := minio.New(config.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKeyID, config.SecretAccessKey, ""),
		Secure: config.UseSSL,
		Region: config.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize MinIO client: %v", err)
	}

	// Initialize project storage manager
	projectStorageMgr, err := NewProjectStorageManager(config)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize project storage manager: %v", err)
	}

	service := &StorageService{
		db:                database.DB,
		client:            minioClient,
		config:            config,
		projectStorageMgr: projectStorageMgr,
	}

	// Create default buckets if they don't exist
	err = service.createDefaultBuckets()
	if err != nil {
		return nil, fmt.Errorf("failed to create default buckets: %v", err)
	}

	return service, nil
}


// CreateBucket creates a new storage bucket
func (s *StorageService) CreateBucket(name string, ownerID uuid.UUID, public bool) (*Bucket, error) {
	if name == "" || ownerID == uuid.Nil {
		return nil, fmt.Errorf("name and owner ID are required")
	}

	// Validate bucket name
	if !isValidBucketName(name) {
		return nil, fmt.Errorf("invalid bucket name")
	}

	// Check if bucket already exists
	exists, err := s.client.BucketExists(context.Background(), name)
	if err != nil {
		return nil, fmt.Errorf("failed to check if bucket exists: %v", err)
	}

	if exists {
		return nil, fmt.Errorf("bucket with name '%s' already exists", name)
	}

	// Create the bucket in MinIO
	err = s.client.MakeBucket(context.Background(), name, minio.MakeBucketOptions{Region: s.config.Region})
	if err != nil {
		return nil, fmt.Errorf("failed to create bucket in MinIO: %v", err)
	}

	// Create bucket record in database
	bucketID := uuid.New()
	query := `
		INSERT INTO storage_buckets (id, name, owner_id, public) 
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, owner_id, public, created_at, updated_at, file_count, size
	`

	var bucket Bucket
	err = s.db.QueryRow(context.Background(), query, bucketID, name, ownerID, public).Scan(
		&bucket.ID, &bucket.Name, &bucket.OwnerID, &bucket.Public,
		&bucket.CreatedAt, &bucket.UpdatedAt, &bucket.FileCount, &bucket.Size)

	if err != nil {
		// Rollback MinIO bucket creation if database insertion fails
		deleteErr := s.client.RemoveBucket(context.Background(), name)
		if deleteErr != nil {
			return nil, fmt.Errorf("failed to create bucket and rollback failed: %v, db error: %v", deleteErr, err)
		}
		return nil, fmt.Errorf("failed to create bucket in database: %v", err)
	}

	return &bucket, nil
}

// GetBucket retrieves a bucket by name
func (s *StorageService) GetBucket(name string) (*Bucket, error) {
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}

	query := `
		SELECT id, name, owner_id, public, created_at, updated_at, file_count, size
		FROM storage_buckets 
		WHERE name = $1
	`

	var bucket Bucket
	err := s.db.QueryRow(context.Background(), query, name).Scan(
		&bucket.ID, &bucket.Name, &bucket.OwnerID, &bucket.Public,
		&bucket.CreatedAt, &bucket.UpdatedAt, &bucket.FileCount, &bucket.Size)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("bucket with name '%s' not found", name)
		}
		return nil, fmt.Errorf("failed to get bucket: %v", err)
	}

	return &bucket, nil
}

// ListBuckets lists all buckets for a user
func (s *StorageService) ListBuckets(ownerID uuid.UUID) ([]*Bucket, error) {
	query := `
		SELECT id, name, owner_id, public, created_at, updated_at, file_count, size
		FROM storage_buckets 
		WHERE owner_id = $1
		ORDER BY created_at DESC
	`

	rows, err := s.db.Query(context.Background(), query, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to list buckets: %v", err)
	}
	defer rows.Close()

	var buckets []*Bucket
	for rows.Next() {
		var bucket Bucket
		err := rows.Scan(
			&bucket.ID, &bucket.Name, &bucket.OwnerID, &bucket.Public,
			&bucket.CreatedAt, &bucket.UpdatedAt, &bucket.FileCount, &bucket.Size)
		if err != nil {
			return nil, fmt.Errorf("failed to scan bucket: %v", err)
		}
		buckets = append(buckets, &bucket)
	}

	return buckets, nil
}

// DeleteBucket deletes a bucket and all its files
func (s *StorageService) DeleteBucket(name string) error {
	if name == "" {
		return fmt.Errorf("name is required")
	}

	// List and delete all objects in the bucket first
	objectCh := s.client.ListObjects(context.Background(), name, minio.ListObjectsOptions{
		Recursive: true,
	})

	for object := range objectCh {
		if object.Err != nil {
			return fmt.Errorf("failed to list objects in bucket: %v", object.Err)
		}

		// Delete the object from MinIO
		err := s.client.RemoveObject(context.Background(), name, object.Key, minio.RemoveObjectOptions{})
		if err != nil {
			return fmt.Errorf("failed to delete object '%s': %v", object.Key, err)
		}

		// Delete the file record from database
		deleteQuery := "DELETE FROM storage_files WHERE bucket_id = (SELECT id FROM storage_buckets WHERE name = $1) AND path = $2"
		_, err = s.db.Exec(context.Background(), deleteQuery, name, object.Key)
		if err != nil {
			return fmt.Errorf("failed to delete file record from database: %v", err)
		}
	}

	// Delete the bucket in MinIO
	err := s.client.RemoveBucket(context.Background(), name)
	if err != nil {
		return fmt.Errorf("failed to delete bucket in MinIO: %v", err)
	}

	// Delete the bucket record from database
	deleteQuery := "DELETE FROM storage_buckets WHERE name = $1"
	_, err = s.db.Exec(context.Background(), deleteQuery, name)
	if err != nil {
		return fmt.Errorf("failed to delete bucket record from database: %v", err)
	}

	return nil
}

// UploadFile uploads a file to a bucket
func (s *StorageService) UploadFile(bucketName, filePath string, file multipart.File, size int64, contentType string, public bool, ownerID uuid.UUID) (*File, error) {
	if bucketName == "" || filePath == "" || file == nil {
		return nil, fmt.Errorf("bucket name, file path, and file are required")
	}

	// Check if bucket exists
	exists, err := s.client.BucketExists(context.Background(), bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to check if bucket exists: %v", err)
	}

	if !exists {
		return nil, fmt.Errorf("bucket '%s' does not exist", bucketName)
	}

	// Get bucket ID
	var bucketID uuid.UUID
	err = s.db.QueryRow(context.Background(), 
		"SELECT id FROM storage_buckets WHERE name = $1", bucketName).Scan(&bucketID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("bucket '%s' not found in database", bucketName)
		}
		return nil, fmt.Errorf("failed to get bucket ID: %v", err)
	}

	// Upload to MinIO
	info, err := s.client.PutObject(context.Background(), bucketName, filePath, file, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload file to MinIO: %v", err)
	}

	// Create file record in database
	fileID := uuid.New()
	query := `
		INSERT INTO storage_files (id, bucket_id, name, path, size, content_type, etag, public) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, bucket_id, name, path, size, content_type, etag, public, created_at, updated_at
	`

	var dbFile File
	err = s.db.QueryRow(context.Background(), query, 
		fileID, bucketID, filepath.Base(filePath), filePath, size, contentType, info.ETag, public).Scan(
		&dbFile.ID, &dbFile.BucketID, &dbFile.Name, &dbFile.Path, 
		&dbFile.Size, &dbFile.ContentType, &dbFile.ETag, &dbFile.Public,
		&dbFile.CreatedAt, &dbFile.UpdatedAt)

	if err != nil {
		// Rollback MinIO file upload if database insertion fails
		deleteErr := s.client.RemoveObject(context.Background(), bucketName, filePath, minio.RemoveObjectOptions{})
		if deleteErr != nil {
			return nil, fmt.Errorf("failed to upload file and rollback failed: %v, db error: %v", deleteErr, err)
		}
		return nil, fmt.Errorf("failed to create file record in database: %v", err)
	}

	// Update bucket stats
	s.updateBucketStats(bucketID)

	return &dbFile, nil
}

// GetFile retrieves a file by path
func (s *StorageService) GetFile(bucketName, filePath string) (*File, error) {
	if bucketName == "" || filePath == "" {
		return nil, fmt.Errorf("bucket name and file path are required")
	}

	query := `
		SELECT f.id, f.bucket_id, f.name, f.path, f.size, f.content_type, f.etag, f.public, f.created_at, f.updated_at
		FROM storage_files f
		JOIN storage_buckets b ON f.bucket_id = b.id
		WHERE b.name = $1 AND f.path = $2
	`

	var file File
	err := s.db.QueryRow(context.Background(), query, bucketName, filePath).Scan(
		&file.ID, &file.BucketID, &file.Name, &file.Path, 
		&file.Size, &file.ContentType, &file.ETag, &file.Public,
		&file.CreatedAt, &file.UpdatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("file '%s' not found in bucket '%s'", filePath, bucketName)
		}
		return nil, fmt.Errorf("failed to get file: %v", err)
	}

	return &file, nil
}

// GetFileContent retrieves the content of a file
func (s *StorageService) GetFileContent(bucketName, filePath string) ([]byte, error) {
	if bucketName == "" || filePath == "" {
		return nil, fmt.Errorf("bucket name and file path are required")
	}

	// Use MinIO client to read the file content
	obj, err := s.client.GetObject(context.Background(), bucketName, filePath, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get file from MinIO: %v", err)
	}
	defer obj.Close()

	// Read the content
	content, err := io.ReadAll(obj)
	if err != nil {
		return nil, fmt.Errorf("failed to read file content: %v", err)
	}

	return content, nil
}

// DeleteFile deletes a file from a bucket
func (s *StorageService) DeleteFile(bucketName, filePath string) error {
	if bucketName == "" || filePath == "" {
		return fmt.Errorf("bucket name and file path are required")
	}

	// Delete from MinIO
	err := s.client.RemoveObject(context.Background(), bucketName, filePath, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete file from MinIO: %v", err)
	}

	// Delete from database
	deleteQuery := `
		DELETE FROM storage_files 
		WHERE bucket_id = (SELECT id FROM storage_buckets WHERE name = $1) AND path = $2
	`
	_, err = s.db.Exec(context.Background(), deleteQuery, bucketName, filePath)
	if err != nil {
		return fmt.Errorf("failed to delete file record from database: %v", err)
	}

	// Update bucket stats
	var bucketID uuid.UUID
	err = s.db.QueryRow(context.Background(), 
		"SELECT id FROM storage_buckets WHERE name = $1", bucketName).Scan(&bucketID)
	if err == nil {
		s.updateBucketStats(bucketID)
	}

	return nil
}

// ListFiles lists all files in a bucket
func (s *StorageService) ListFiles(bucketName string, prefix string) ([]*File, error) {
	if bucketName == "" {
		return nil, fmt.Errorf("bucket name is required")
	}

	query := `
		SELECT f.id, f.bucket_id, f.name, f.path, f.size, f.content_type, f.etag, f.public, f.created_at, f.updated_at
		FROM storage_files f
		JOIN storage_buckets b ON f.bucket_id = b.id
		WHERE b.name = $1
	`

	if prefix != "" {
		query += " AND f.path LIKE $2"
	}

	query += " ORDER BY f.created_at DESC"

	var rows pgx.Rows
	var err error

	if prefix != "" {
		rows, err = s.db.Query(context.Background(), query, bucketName, prefix+"%")
	} else {
		rows, err = s.db.Query(context.Background(), query, bucketName)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to list files: %v", err)
	}
	defer rows.Close()

	var files []*File
	for rows.Next() {
		var file File
		err := rows.Scan(
			&file.ID, &file.BucketID, &file.Name, &file.Path,
			&file.Size, &file.ContentType, &file.ETag, &file.Public,
			&file.CreatedAt, &file.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan file: %v", err)
		}
		files = append(files, &file)
	}

	return files, nil
}

// GetPresignedURL generates a presigned URL for a file
func (s *StorageService) GetPresignedURL(bucketName, filePath string, expiry time.Duration) (string, error) {
	if bucketName == "" || filePath == "" {
		return "", fmt.Errorf("bucket name and file path are required")
	}

	reqParams := make(url.Values)
	presignedURL, err := s.client.PresignedGetObject(context.Background(), bucketName, filePath, expiry, reqParams)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %v", err)
	}

	return presignedURL.String(), nil
}

// createDefaultBuckets creates default buckets if they don't exist
func (s *StorageService) createDefaultBuckets() error {
	defaultBuckets := []string{"avatars", "documents", "images", "videos", "audio"}

	for _, bucketName := range defaultBuckets {
		exists, err := s.client.BucketExists(context.Background(), bucketName)
		if err != nil {
			return fmt.Errorf("failed to check if default bucket exists: %v", err)
		}

		if !exists {
			err = s.client.MakeBucket(context.Background(), bucketName, minio.MakeBucketOptions{Region: s.config.Region})
			if err != nil {
				return fmt.Errorf("failed to create default bucket '%s': %v", bucketName, err)
			}
		}
	}

	return nil
}

// updateBucketStats updates the file count and size for a bucket
func (s *StorageService) updateBucketStats(bucketID uuid.UUID) {
	// Calculate file count and total size for the bucket
	var fileCount int64
	var totalSize int64
	
	query := "SELECT COUNT(*), COALESCE(SUM(size), 0) FROM storage_files WHERE bucket_id = $1"
	err := s.db.QueryRow(context.Background(), query, bucketID).Scan(&fileCount, &totalSize)
	if err != nil {
		// Log the error but don't fail the operation
		fmt.Printf("Warning: failed to update bucket stats: %v\n", err)
		return
	}
	
	// Update the bucket record
	updateQuery := "UPDATE storage_buckets SET file_count = $1, size = $2, updated_at = CURRENT_TIMESTAMP WHERE id = $3"
	_, err = s.db.Exec(context.Background(), updateQuery, fileCount, totalSize, bucketID)
	if err != nil {
		// Log the error but don't fail the operation
		fmt.Printf("Warning: failed to update bucket stats in database: %v\n", err)
	}
}

// CreateProjectBucket creates a storage bucket for a specific project
func (s *StorageService) CreateProjectBucket(projectID uuid.UUID, bucketName string, isPublic bool) error {
	return s.projectStorageMgr.CreateProjectBucket(projectID)
}

// UploadProjectFile uploads a file to a project-specific location
func (s *StorageService) UploadProjectFile(projectID uuid.UUID, filePath string, file multipart.File, fileSize int64, contentType string, isPublic bool) error {
	return s.projectStorageMgr.UploadProjectFile(projectID, filePath, file, fileSize, contentType, isPublic)
}

// DownloadProjectFile downloads a file from a project-specific location
func (s *StorageService) DownloadProjectFile(projectID uuid.UUID, filePath string) (io.Reader, error) {
	return s.projectStorageMgr.DownloadProjectFile(projectID, filePath)
}

// DeleteProjectFile deletes a file from a project-specific location
func (s *StorageService) DeleteProjectFile(projectID uuid.UUID, filePath string) error {
	return s.projectStorageMgr.DeleteProjectFile(projectID, filePath)
}

// ListProjectFiles lists files in a project-specific location
func (s *StorageService) ListProjectFiles(projectID uuid.UUID, prefix string) ([]minio.ObjectInfo, error) {
	return s.projectStorageMgr.ListProjectFiles(projectID, prefix)
}

// GetProjectFileURL generates a presigned URL for a project-specific file
func (s *StorageService) GetProjectFileURL(projectID uuid.UUID, filePath string, expiry time.Duration) (string, error) {
	return s.projectStorageMgr.GetProjectFileURL(projectID, filePath, expiry)
}

// GetProjectFileInfo gets information about a project-specific file
func (s *StorageService) GetProjectFileInfo(projectID uuid.UUID, filePath string) (*minio.ObjectInfo, error) {
	return s.projectStorageMgr.GetProjectFileInfo(projectID, filePath)
}

// SetProjectBucketPolicy sets the access policy for a project's bucket
func (s *StorageService) SetProjectBucketPolicy(projectID uuid.UUID, isPublic bool) error {
	return s.projectStorageMgr.SetProjectBucketPolicy(projectID, isPublic)
}

// CleanupProjectStorage cleans up all storage resources for a project
func (s *StorageService) CleanupProjectStorage(projectID uuid.UUID) error {
	return s.projectStorageMgr.CleanupProjectStorage(projectID)
}

// isValidBucketName checks if a bucket name is valid
func isValidBucketName(name string) bool {
	if len(name) < 3 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}

	// Must start and end with a letter or number
	if name[0] < 'a' || name[0] > 'z' && name[0] < '0' || name[0] > '9' {
		return false
	}

	last := name[len(name)-1]
	if last < 'a' || last > 'z' && last < '0' || last > '9' {
		return false
	}

	return true
}

// CreateStorageTables creates the necessary tables for storage functionality
func (s *StorageService) CreateStorageTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS storage_buckets (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name VARCHAR(255) UNIQUE NOT NULL,
			owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			public BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			file_count BIGINT DEFAULT 0,
			size BIGINT DEFAULT 0,
			INDEX idx_owner_id (owner_id),
			INDEX idx_name (name),
			INDEX idx_public (public)
		);

		CREATE TABLE IF NOT EXISTS storage_files (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			bucket_id UUID NOT NULL REFERENCES storage_buckets(id) ON DELETE CASCADE,
			name VARCHAR(255) NOT NULL,
			path TEXT NOT NULL,
			size BIGINT NOT NULL,
			content_type VARCHAR(255),
			etag VARCHAR(255),
			public BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_bucket_id (bucket_id),
			INDEX idx_path (path),
			INDEX idx_public (public)
		);
	`

	_, err := s.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create storage tables: %v", err)
	}

	return nil
}