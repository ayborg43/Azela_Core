package functions

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/scrypt"
)

// FunctionSecret represents a secure environment variable for a function
type FunctionSecret struct {
	ID            uuid.UUID `json:"id"`
	FunctionID    uuid.UUID `json:"function_id"`
	Name          string    `json:"name"`
	EncryptedValue string   `json:"-"` // Never expose encrypted value in JSON
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	CreatedBy     uuid.UUID `json:"created_by"`
	IsActive      bool      `json:"is_active"`
	Description   string    `json:"description"`
}

// FunctionSecretInput represents the input for creating or updating a function secret
type FunctionSecretInput struct {
	Name        string `json:"name" binding:"required"`
	Value       string `json:"value" binding:"required"`
	Description string `json:"description"`
}

// FunctionSecretManager handles function secrets operations
type FunctionSecretManager struct {
	dbPool *pgxpool.Pool
}

// NewFunctionSecretManager creates a new function secret manager
func NewFunctionSecretManager(dbPool *pgxpool.Pool) *FunctionSecretManager {
	return &FunctionSecretManager{
		dbPool: dbPool,
	}
}

// CreateFunctionSecret creates a new function secret
func (fsm *FunctionSecretManager) CreateFunctionSecret(functionID uuid.UUID, secretInput FunctionSecretInput, createdBy uuid.UUID) (*FunctionSecret, error) {
	secretID := uuid.New()
	
	// Encrypt the secret value
	encryptedValue, err := encryptSecret(secretInput.Value)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt secret: %v", err)
	}

	query := `
		INSERT INTO function_secrets (id, function_id, name, encrypted_value, created_by, description)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, function_id, name, created_at, updated_at, created_by, is_active, description
	`

	var createdSecret FunctionSecret
	err = fsm.dbPool.QueryRow(context.Background(), query,
		secretID, functionID, secretInput.Name, encryptedValue, createdBy, secretInput.Description).Scan(
		&createdSecret.ID,
		&createdSecret.FunctionID,
		&createdSecret.Name,
		&createdSecret.CreatedAt,
		&createdSecret.UpdatedAt,
		&createdSecret.CreatedBy,
		&createdSecret.IsActive,
		&createdSecret.Description,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create function secret: %v", err)
	}

	return &createdSecret, nil
}

// GetFunctionSecret retrieves a specific function secret by ID
func (fsm *FunctionSecretManager) GetFunctionSecret(secretID uuid.UUID) (*FunctionSecret, error) {
	query := `
		SELECT id, function_id, name, created_at, updated_at, created_by, is_active, description
		FROM function_secrets
		WHERE id = $1
	`

	var secret FunctionSecret
	err := fsm.dbPool.QueryRow(context.Background(), query, secretID).Scan(
		&secret.ID,
		&secret.FunctionID,
		&secret.Name,
		&secret.CreatedAt,
		&secret.UpdatedAt,
		&secret.CreatedBy,
		&secret.IsActive,
		&secret.Description,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("function secret not found")
		}
		return nil, fmt.Errorf("failed to get function secret: %v", err)
	}

	return &secret, nil
}

// GetFunctionSecretByName retrieves a specific function secret by function ID and name
func (fsm *FunctionSecretManager) GetFunctionSecretByName(functionID uuid.UUID, name string) (*FunctionSecret, error) {
	query := `
		SELECT id, function_id, name, created_at, updated_at, created_by, is_active, description
		FROM function_secrets
		WHERE function_id = $1 AND name = $2
	`

	var secret FunctionSecret
	err := fsm.dbPool.QueryRow(context.Background(), query, functionID, name).Scan(
		&secret.ID,
		&secret.FunctionID,
		&secret.Name,
		&secret.CreatedAt,
		&secret.UpdatedAt,
		&secret.CreatedBy,
		&secret.IsActive,
		&secret.Description,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("function secret not found")
		}
		return nil, fmt.Errorf("failed to get function secret: %v", err)
	}

	return &secret, nil
}

// GetFunctionSecretValue retrieves the decrypted value of a function secret
func (fsm *FunctionSecretManager) GetFunctionSecretValue(secretID uuid.UUID) (string, error) {
	query := `
		SELECT encrypted_value
		FROM function_secrets
		WHERE id = $1
	`

	var encryptedValue string
	err := fsm.dbPool.QueryRow(context.Background(), query, secretID).Scan(&encryptedValue)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("function secret not found")
		}
		return "", fmt.Errorf("failed to get function secret: %v", err)
	}

	// Decrypt the value
	decryptedValue, err := decryptSecret(encryptedValue)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt secret: %v", err)
	}

	return decryptedValue, nil
}

// GetFunctionSecretValueByName retrieves the decrypted value of a function secret by name
func (fsm *FunctionSecretManager) GetFunctionSecretValueByName(functionID uuid.UUID, name string) (string, error) {
	query := `
		SELECT encrypted_value
		FROM function_secrets
		WHERE function_id = $1 AND name = $2
	`

	var encryptedValue string
	err := fsm.dbPool.QueryRow(context.Background(), query, functionID, name).Scan(&encryptedValue)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("function secret not found")
		}
		return "", fmt.Errorf("failed to get function secret: %v", err)
	}

	// Decrypt the value
	decryptedValue, err := decryptSecret(encryptedValue)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt secret: %v", err)
	}

	return decryptedValue, nil
}

// GetFunctionSecrets retrieves all secrets for a function
func (fsm *FunctionSecretManager) GetFunctionSecrets(functionID uuid.UUID) ([]*FunctionSecret, error) {
	query := `
		SELECT id, function_id, name, created_at, updated_at, created_by, is_active, description
		FROM function_secrets
		WHERE function_id = $1 AND is_active = TRUE
		ORDER BY name
	`

	rows, err := fsm.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get function secrets: %v", err)
	}
	defer rows.Close()

	var secrets []*FunctionSecret
	for rows.Next() {
		var secret FunctionSecret
		err := rows.Scan(
			&secret.ID,
			&secret.FunctionID,
			&secret.Name,
			&secret.CreatedAt,
			&secret.UpdatedAt,
			&secret.CreatedBy,
			&secret.IsActive,
			&secret.Description,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function secret: %v", err)
		}
		secrets = append(secrets, &secret)
	}

	return secrets, nil
}

// UpdateFunctionSecret updates an existing function secret
func (fsm *FunctionSecretManager) UpdateFunctionSecret(secretID uuid.UUID, secretInput FunctionSecretInput) error {
	// Encrypt the new secret value
	encryptedValue, err := encryptSecret(secretInput.Value)
	if err != nil {
		return fmt.Errorf("failed to encrypt secret: %v", err)
	}

	query := `
		UPDATE function_secrets
		SET encrypted_value = $1, description = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`

	result, err := fsm.dbPool.Exec(context.Background(), query, encryptedValue, secretInput.Description, secretID)
	if err != nil {
		return fmt.Errorf("failed to update function secret: %v", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("function secret not found")
	}

	return nil
}

// UpdateFunctionSecretValue updates only the value of an existing function secret
func (fsm *FunctionSecretManager) UpdateFunctionSecretValue(secretID uuid.UUID, value string) error {
	// Encrypt the new secret value
	encryptedValue, err := encryptSecret(value)
	if err != nil {
		return fmt.Errorf("failed to encrypt secret: %v", err)
	}

	query := `
		UPDATE function_secrets
		SET encrypted_value = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`

	result, err := fsm.dbPool.Exec(context.Background(), query, encryptedValue, secretID)
	if err != nil {
		return fmt.Errorf("failed to update function secret value: %v", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("function secret not found")
	}

	return nil
}

// DeleteFunctionSecret marks a function secret as inactive (soft delete)
func (fsm *FunctionSecretManager) DeleteFunctionSecret(secretID uuid.UUID) error {
	query := `
		UPDATE function_secrets
		SET is_active = FALSE, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`

	result, err := fsm.dbPool.Exec(context.Background(), query, secretID)
	if err != nil {
		return fmt.Errorf("failed to delete function secret: %v", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("function secret not found")
	}

	return nil
}

// encryptSecret encrypts a secret value using AES encryption
func encryptSecret(value string) (string, error) {
	// Get encryption key from environment or configuration
	// In a real implementation, you would have a proper key management system
	encryptionKey := getEncryptionKey()
	
	// Generate a random salt
	salt := make([]byte, 16)
	_, err := io.ReadFull(rand.Reader, salt)
	if err != nil {
		return "", err
	}

	// Derive a key using scrypt
	key, err := scrypt.Key([]byte(encryptionKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return "", err
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// Generate a random nonce
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	if err != nil {
		return "", err
	}

	// Encrypt the value
	ciphertext := gcm.Seal(nonce, nonce, []byte(value), nil)

	// Combine salt + ciphertext and encode as base64
	result := append(salt, ciphertext...)
	return base64.StdEncoding.EncodeToString(result), nil
}

// decryptSecret decrypts a secret value
func decryptSecret(encryptedValue string) (string, error) {
	// Get encryption key from environment or configuration
	encryptionKey := getEncryptionKey()

	// Decode from base64
	encryptedData, err := base64.StdEncoding.DecodeString(encryptedValue)
	if err != nil {
		return "", err
	}

	// Extract the salt (first 16 bytes)
	if len(encryptedData) < 16 {
		return "", fmt.Errorf("encrypted data too short")
	}

	salt := encryptedData[:16]
	ciphertext := encryptedData[16:]

	// Derive the key using scrypt
	key, err := scrypt.Key([]byte(encryptionKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return "", err
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// Extract the nonce (first gcm.NonceSize() bytes of ciphertext)
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce := ciphertext[:nonceSize]
	ciphertext = ciphertext[nonceSize:]

	// Decrypt the value
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// getEncryptionKey gets the encryption key from environment or configuration
// In a real implementation, this would be retrieved from a secure key management system
func getEncryptionKey() string {
	// For this implementation, we'll use a default key
	// In production, this should come from environment variables or a secure key vault
	return "gospabase-secret-key-change-in-production"
}

// GetFunctionSecretsForFunction returns secret names and values for a function (for internal use only)
func (fsm *FunctionSecretManager) GetFunctionSecretsForFunction(functionID uuid.UUID) (map[string]string, error) {
	query := `
		SELECT name, encrypted_value
		FROM function_secrets
		WHERE function_id = $1 AND is_active = TRUE
	`

	rows, err := fsm.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get function secrets: %v", err)
	}
	defer rows.Close()

	secrets := make(map[string]string)
	for rows.Next() {
		var name, encryptedValue string
		err := rows.Scan(&name, &encryptedValue)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function secret: %v", err)
		}
		
		// Decrypt the value
		decryptedValue, err := decryptSecret(encryptedValue)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt secret %s: %v", name, err)
		}
		
		secrets[name] = decryptedValue
	}

	return secrets, nil
}