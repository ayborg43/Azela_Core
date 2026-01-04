package middleware

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

// validateAPIKey validates an API key and returns the associated record
func (sm *SecurityMiddleware) validateAPIKey(apiKey string) (*APIKey, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	// Extract the key prefix for lookup (first 8 characters)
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
	err := sm.dbPool.QueryRow(context.Background(), query, keyPrefix).Scan(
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
	if !sm.verifyAPIKey(apiKey, storedHash) {
		return nil, fmt.Errorf("invalid API key")
	}

	// Update last used timestamp
	updateQuery := "UPDATE api_keys SET last_used_at = NOW() WHERE id = $1"
	_, err = sm.dbPool.Exec(context.Background(), updateQuery, apiKeyRecord.ID)
	if err != nil {
		// Log the error but don't fail the validation
		fmt.Printf("Warning: failed to update last used timestamp: %v\n", err)
	}

	return &apiKeyRecord, nil
}

// verifyAPIKey verifies an API key against its hash
func (sm *SecurityMiddleware) verifyAPIKey(apiKey, storedHash string) bool {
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

// userHasProjectAccess checks if a user has access to a project
func (sm *SecurityMiddleware) userHasProjectAccess(userID, projectID uuid.UUID) (bool, error) {
	// Check if user is the owner of the project
	query := `
		SELECT EXISTS(
			SELECT 1 FROM projects
			WHERE id = $1 AND owner_id = $2
		)
	`

	var isOwner bool
	err := sm.dbPool.QueryRow(context.Background(), query, projectID, userID).Scan(&isOwner)
	if err != nil {
		return false, fmt.Errorf("failed to check project ownership: %v", err)
	}

	if isOwner {
		return true, nil
	}

	// Check if user is a member of the project
	memberQuery := `
		SELECT EXISTS(
			SELECT 1 FROM project_members
			WHERE project_id = $1 AND user_id = $2
		)
	`

	var isMember bool
	err = sm.dbPool.QueryRow(context.Background(), memberQuery, projectID, userID).Scan(&isMember)
	if err != nil {
		return false, fmt.Errorf("failed to check project membership: %v", err)
	}

	return isMember, nil
}

// APIKey represents an API key record
type APIKey struct {
	ID          uuid.UUID   `json:"id"`
	ProjectID   uuid.UUID   `json:"project_id"`
	Name        string      `json:"name"`
	KeyPrefix   string      `json:"key_prefix"`
	Permissions []string    `json:"permissions"`
	CreatedBy   uuid.UUID   `json:"created_by"`
	CreatedAt   time.Time   `json:"created_at"`
	ExpiresAt   *time.Time  `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time  `json:"last_used_at,omitempty"`
}