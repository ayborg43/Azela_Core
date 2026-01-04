package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

// SecurityService provides security-related functionality
type SecurityService struct {
	dbPool *pgxpool.Pool
}

// APIKey represents an API key
type APIKey struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	Name        string    `json:"name"`
	KeyPrefix   string    `json:"key_prefix"`
	Permissions []string  `json:"permissions"`
	CreatedBy   uuid.UUID `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

// NewSecurityService creates a new security service
func NewSecurityService(dbPool *pgxpool.Pool) *SecurityService {
	return &SecurityService{
		dbPool: dbPool,
	}
}

// CreateAPIKey creates a new API key for a project
func (ss *SecurityService) CreateAPIKey(projectID, userID uuid.UUID, name string, permissions []string, expiresAt *time.Time) (*APIKey, string, error) {
	// Validate inputs
	if projectID == uuid.Nil || userID == uuid.Nil || name == "" {
		return nil, "", fmt.Errorf("project ID, user ID, and name are required")
	}

	// Generate a new API key
	apiKey, err := ss.generateAPIKey()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate API key: %v", err)
	}

	// Hash the API key for storage
	hashedKey := ss.hashAPIKey(apiKey)

	// Store the API key in the database
	query := `
		INSERT INTO api_keys (id, project_id, name, key_hash, permissions, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, project_id, name, key_prefix, permissions, created_by, created_at, expires_at
	`

	var apiKeyRecord APIKey
	err = ss.dbPool.QueryRow(context.Background(), query,
		uuid.New(), projectID, name, hashedKey, permissions, userID, expiresAt).Scan(
		&apiKeyRecord.ID, &apiKeyRecord.ProjectID, &apiKeyRecord.Name,
		&apiKeyRecord.KeyPrefix, &apiKeyRecord.Permissions, &apiKeyRecord.CreatedBy,
		&apiKeyRecord.CreatedAt, &apiKeyRecord.ExpiresAt)

	if err != nil {
		return nil, "", fmt.Errorf("failed to create API key: %v", err)
	}

	return &apiKeyRecord, apiKey, nil
}

// ValidateAPIKey validates an API key and returns the associated project ID
func (ss *SecurityService) ValidateAPIKey(apiKey string) (*APIKey, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	// Extract the key prefix for lookup
	if len(apiKey) < 8 {
		return nil, fmt.Errorf("invalid API key format")
	}

	keyPrefix := apiKey[:8]

	// Look up the API key by prefix
	query := `
		SELECT id, project_id, name, key_hash, permissions, created_by, created_at, expires_at, last_used_at
		FROM api_keys
		WHERE key_prefix = $1 AND (expires_at IS NULL OR expires_at > NOW())
	`

	var apiKeyRecord APIKey
	var storedHash string
	err := ss.dbPool.QueryRow(context.Background(), query, keyPrefix).Scan(
		&apiKeyRecord.ID, &apiKeyRecord.ProjectID, &apiKeyRecord.Name,
		&storedHash, &apiKeyRecord.Permissions, &apiKeyRecord.CreatedBy,
		&apiKeyRecord.CreatedAt, &apiKeyRecord.ExpiresAt, &apiKeyRecord.LastUsedAt)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("invalid API key")
		}
		return nil, fmt.Errorf("failed to validate API key: %v", err)
	}

	// Verify the full key against the stored hash
	if !ss.verifyAPIKey(apiKey, storedHash) {
		return nil, fmt.Errorf("invalid API key")
	}

	// Update last used timestamp
	updateQuery := "UPDATE api_keys SET last_used_at = NOW() WHERE id = $1"
	_, err = ss.dbPool.Exec(context.Background(), updateQuery, apiKeyRecord.ID)
	if err != nil {
		// Log the error but don't fail the validation
		fmt.Printf("Warning: failed to update last used timestamp: %v\n", err)
	}

	return &apiKeyRecord, nil
}

// DeleteAPIKey deletes an API key
func (ss *SecurityService) DeleteAPIKey(keyID, userID uuid.UUID) error {
	// Verify that the user has permission to delete this API key
	query := `
		SELECT ak.id
		FROM api_keys ak
		JOIN projects p ON ak.project_id = p.id
		WHERE ak.id = $1 AND (p.owner_id = $2 OR EXISTS (
			SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2
		))
	`

	var foundID uuid.UUID
	err := ss.dbPool.QueryRow(context.Background(), query, keyID, userID).Scan(&foundID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("API key not found or access denied")
		}
		return fmt.Errorf("failed to verify API key ownership: %v", err)
	}

	// Delete the API key
	deleteQuery := "DELETE FROM api_keys WHERE id = $1"
	_, err = ss.dbPool.Exec(context.Background(), deleteQuery, keyID)
	if err != nil {
		return fmt.Errorf("failed to delete API key: %v", err)
	}

	return nil
}

// ListProjectAPIKeys lists all API keys for a project
func (ss *SecurityService) ListProjectAPIKeys(projectID, userID uuid.UUID) ([]*APIKey, error) {
	// Verify that the user has access to the project
	query := `
		SELECT ak.id, ak.project_id, ak.name, ak.key_prefix, ak.permissions, 
		       ak.created_by, ak.created_at, ak.expires_at, ak.last_used_at
		FROM api_keys ak
		JOIN projects p ON ak.project_id = p.id
		WHERE ak.project_id = $1 AND (p.owner_id = $2 OR EXISTS (
			SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2
		))
		ORDER BY ak.created_at DESC
	`

	rows, err := ss.dbPool.Query(context.Background(), query, projectID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list API keys: %v", err)
	}
	defer rows.Close()

	var apiKeys []*APIKey
	for rows.Next() {
		var apiKey APIKey
		err := rows.Scan(
			&apiKey.ID, &apiKey.ProjectID, &apiKey.Name, &apiKey.KeyPrefix,
			&apiKey.Permissions, &apiKey.CreatedBy, &apiKey.CreatedAt,
			&apiKey.ExpiresAt, &apiKey.LastUsedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan API key: %v", err)
		}
		apiKeys = append(apiKeys, &apiKey)
	}

	return apiKeys, nil
}

// generateAPIKey generates a new API key
func (ss *SecurityService) generateAPIKey() (string, error) {
	// Generate random bytes
	bytes := make([]byte, 32)
	_, err := rand.Read(bytes)
	if err != nil {
		return "", err
	}

	// Encode to base64 and add prefix
	apiKey := "gosp_" + base64.URLEncoding.EncodeToString(bytes)
	
	return apiKey, nil
}

// hashAPIKey hashes an API key using Argon2
func (ss *SecurityService) hashAPIKey(apiKey string) string {
	// Use Argon2 for hashing API keys
	// In a real implementation, you'd want to use proper parameters
	salt := make([]byte, 16)
	rand.Read(salt) // In a real implementation, use a proper CSPRNG
	
	hash := argon2.IDKey([]byte(apiKey), salt, 1, 64*1024, 4, 32)
	
	// Encode the hash and salt together
	encodedSalt := base64.StdEncoding.EncodeToString(salt)
	encodedHash := base64.StdEncoding.EncodeToString(hash)
	
	return fmt.Sprintf("%s$%s", encodedSalt, encodedHash)
}

// verifyAPIKey verifies an API key against its hash
func (ss *SecurityService) verifyAPIKey(apiKey, storedHash string) bool {
	parts := strings.Split(storedHash, "$")
	if len(parts) != 2 {
		return false
	}

	salt, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}

	expectedHash, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}

	actualHash := argon2.IDKey([]byte(apiKey), salt, 1, 64*1024, 4, 32)
	
	return subtle.ConstantTimeCompare(expectedHash, actualHash) == 1
}

// CheckPermission checks if an API key has a specific permission
func (ss *SecurityService) CheckPermission(apiKey *APIKey, permission string) bool {
	if apiKey == nil {
		return false
	}

	// If permissions is empty, assume all permissions are granted
	if len(apiKey.Permissions) == 0 {
		return true
	}

	// Check if the specific permission is in the list
	for _, perm := range apiKey.Permissions {
		if perm == permission {
			return true
		}
	}

	return false
}

// RotateAPIKey rotates an existing API key (creates a new one and invalidates the old one)
func (ss *SecurityService) RotateAPIKey(keyID, userID uuid.UUID) (string, error) {
	// First, validate that the user has permission to rotate this key
	query := `
		SELECT ak.id, ak.project_id
		FROM api_keys ak
		JOIN projects p ON ak.project_id = p.id
		WHERE ak.id = $1 AND (p.owner_id = $2 OR EXISTS (
			SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2
		))
	`

	var foundID, projectID uuid.UUID
	err := ss.dbPool.QueryRow(context.Background(), query, keyID, userID).Scan(&foundID, &projectID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("API key not found or access denied")
		}
		return "", fmt.Errorf("failed to verify API key ownership: %v", err)
	}

	// Get the current API key details
	var currentKey APIKey
	keyQuery := "SELECT name, permissions, expires_at FROM api_keys WHERE id = $1"
	err = ss.dbPool.QueryRow(context.Background(), keyQuery, keyID).Scan(
		&currentKey.Name, &currentKey.Permissions, &currentKey.ExpiresAt)
	if err != nil {
		return "", fmt.Errorf("failed to get current API key details: %v", err)
	}

	// Generate a new API key
	newAPIKey, err := ss.generateAPIKey()
	if err != nil {
		return "", fmt.Errorf("failed to generate new API key: %v", err)
	}

	// Hash the new API key
	hashedKey := ss.hashAPIKey(newAPIKey)

	// Update the API key in the database
	updateQuery := `
		UPDATE api_keys 
		SET key_hash = $1, key_prefix = $2, updated_at = NOW()
		WHERE id = $3
		RETURNING key_prefix
	`

	var keyPrefix string
	err = ss.dbPool.QueryRow(context.Background(), updateQuery, 
		hashedKey, newAPIKey[:8], keyID).Scan(&keyPrefix)
	if err != nil {
		return "", fmt.Errorf("failed to update API key: %v", err)
	}

	return newAPIKey, nil
}

// RevokeAPIKey revokes an API key by deleting it
func (ss *SecurityService) RevokeAPIKey(keyID, userID uuid.UUID) error {
	return ss.DeleteAPIKey(keyID, userID)
}

// GetAPIKeyUsageStats gets usage statistics for an API key
func (ss *SecurityService) GetAPIKeyUsageStats(keyID uuid.UUID) (map[string]interface{}, error) {
	// Get basic API key info
	query := `
		SELECT name, created_at, last_used_at, expires_at
		FROM api_keys
		WHERE id = $1
	`

	var name string
	var createdAt, lastUsedAt, expiresAt *time.Time
	err := ss.dbPool.QueryRow(context.Background(), query, keyID).Scan(
		&name, &createdAt, &lastUsedAt, &expiresAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("API key not found")
		}
		return nil, fmt.Errorf("failed to get API key info: %v", err)
	}

	// Get usage statistics
	usageQuery := `
		SELECT 
			COUNT(*) as total_requests,
			COUNT(CASE WHEN status_code >= 400 THEN 1 END) as error_count,
			AVG(response_time_ms) as avg_response_time
		FROM api_logs
		WHERE api_key_id = $1
		AND created_at >= NOW() - INTERVAL '30 days'
	`

	var totalRequests, errorCount int64
	var avgResponseTime float64
	err = ss.dbPool.QueryRow(context.Background(), usageQuery, keyID).Scan(
		&totalRequests, &errorCount, &avgResponseTime)
	if err != nil {
		// If there are no logs, that's fine - return basic stats
		avgResponseTime = 0
	}

	stats := map[string]interface{}{
		"name":              name,
		"created_at":        createdAt,
		"last_used_at":      lastUsedAt,
		"expires_at":        expiresAt,
		"total_requests":    totalRequests,
		"error_count":       errorCount,
		"error_rate":        float64(errorCount) / float64(totalRequests) * 100,
		"avg_response_time": avgResponseTime,
	}

	return stats, nil
}