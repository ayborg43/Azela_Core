package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// DataEncryptionService provides data encryption and decryption functionality
type DataEncryptionService struct {
	// In a real implementation, this would be loaded from a secure key management system
	masterKey string
}

// NewDataEncryptionService creates a new data encryption service
func NewDataEncryptionService(masterKey string) *DataEncryptionService {
	if masterKey == "" {
		// In production, this should come from a secure key management system
		masterKey = "gospabase-master-encryption-key-change-in-production"
	}

	return &DataEncryptionService{
		masterKey: masterKey,
	}
}

// EncryptData encrypts data using AES-GCM encryption
func (des *DataEncryptionService) EncryptData(plaintext string) (string, error) {
	// Generate a random salt
	salt := make([]byte, 16)
	_, err := io.ReadFull(rand.Reader, salt)
	if err != nil {
		return "", fmt.Errorf("failed to generate salt: %v", err)
	}

	// Derive a key using scrypt
	key, err := scrypt.Key([]byte(des.masterKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return "", fmt.Errorf("failed to derive key: %v", err)
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %v", err)
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %v", err)
	}

	// Generate a random nonce
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	if err != nil {
		return "", fmt.Errorf("failed to generate nonce: %v", err)
	}

	// Encrypt the data
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// Combine salt + ciphertext and encode as base64
	result := append(salt, ciphertext...)
	encodedResult := base64.StdEncoding.EncodeToString(result)

	return encodedResult, nil
}

// DecryptData decrypts data that was encrypted with EncryptData
func (des *DataEncryptionService) DecryptData(encryptedData string) (string, error) {
	// Decode from base64
	encryptedBytes, err := base64.StdEncoding.DecodeString(encryptedData)
	if err != nil {
		return "", fmt.Errorf("failed to decode: %v", err)
	}

	// Extract the salt (first 16 bytes)
	if len(encryptedBytes) < 16 {
		return "", fmt.Errorf("encrypted data too short")
	}

	salt := encryptedBytes[:16]
	ciphertext := encryptedBytes[16:]

	// Derive the key using scrypt
	key, err := scrypt.Key([]byte(des.masterKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return "", fmt.Errorf("failed to derive key: %v", err)
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %v", err)
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %v", err)
	}

	// Extract the nonce (first gcm.NonceSize() bytes of ciphertext)
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce := ciphertext[:nonceSize]
	ciphertext = ciphertext[nonceSize:]

	// Decrypt the data
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %v", err)
	}

	return string(plaintext), nil
}

// EncryptFields encrypts specific fields in a data structure
func (des *DataEncryptionService) EncryptFields(data map[string]interface{}, fieldsToEncrypt []string) (map[string]interface{}, error) {
	encryptedData := make(map[string]interface{})

	for key, value := range data {
		if contains(fieldsToEncrypt, key) {
			// Encrypt this field
			plaintext := fmt.Sprintf("%v", value) // Convert to string
			encryptedValue, err := des.EncryptData(plaintext)
			if err != nil {
				return nil, fmt.Errorf("failed to encrypt field %s: %v", key, err)
			}
			encryptedData[key] = encryptedValue
		} else {
			// Don't encrypt this field
			encryptedData[key] = value
		}
	}

	return encryptedData, nil
}

// DecryptFields decrypts specific fields in a data structure
func (des *DataEncryptionService) DecryptFields(data map[string]interface{}, fieldsToDecrypt []string) (map[string]interface{}, error) {
	decryptedData := make(map[string]interface{})

	for key, value := range data {
		if contains(fieldsToDecrypt, key) {
			// Decrypt this field
			encryptedValue, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("field %s is not a string and cannot be decrypted", key)
			}

			decryptedValue, err := des.DecryptData(encryptedValue)
			if err != nil {
				return nil, fmt.Errorf("failed to decrypt field %s: %v", key, err)
			}
			decryptedData[key] = decryptedValue
		} else {
			// Don't decrypt this field
			decryptedData[key] = value
		}
	}

	return decryptedData, nil
}

// EncryptFile encrypts file content
func (des *DataEncryptionService) EncryptFile(content []byte) ([]byte, error) {
	// Generate a random salt
	salt := make([]byte, 16)
	_, err := io.ReadFull(rand.Reader, salt)
	if err != nil {
		return nil, fmt.Errorf("failed to generate salt: %v", err)
	}

	// Derive a key using scrypt
	key, err := scrypt.Key([]byte(des.masterKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to derive key: %v", err)
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %v", err)
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %v", err)
	}

	// Generate a random nonce
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	if err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %v", err)
	}

	// Encrypt the data
	ciphertext := gcm.Seal(nonce, nonce, content, nil)

	// Combine salt + ciphertext
	result := append(salt, ciphertext...)

	return result, nil
}

// DecryptFile decrypts file content
func (des *DataEncryptionService) DecryptFile(encryptedContent []byte) ([]byte, error) {
	// Extract the salt (first 16 bytes)
	if len(encryptedContent) < 16 {
		return nil, fmt.Errorf("encrypted data too short")
	}

	salt := encryptedContent[:16]
	ciphertext := encryptedContent[16:]

	// Derive the key using scrypt
	key, err := scrypt.Key([]byte(des.masterKey), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, fmt.Errorf("failed to derive key: %v", err)
	}

	// Create a new AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %v", err)
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %v", err)
	}

	// Extract the nonce (first gcm.NonceSize() bytes of ciphertext)
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	nonce := ciphertext[:nonceSize]
	ciphertext = ciphertext[nonceSize:]

	// Decrypt the data
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt: %v", err)
	}

	return plaintext, nil
}

// contains checks if a slice contains a string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if strings.EqualFold(s, item) {
			return true
		}
	}
	return false
}

// ClientSideEncrypt encrypts data that can be decrypted on the client side
// This is useful for data that needs to be encrypted in transit but decrypted by the client
func (des *DataEncryptionService) ClientSideEncrypt(plaintext, clientKey string) (string, error) {
	// Use the client key to encrypt the data
	// In a real implementation, you'd use the client's public key for asymmetric encryption
	// For this implementation, we'll combine the master key with the client key

	combinedKey := des.masterKey + clientKey

	// Derive a key using scrypt
	key, err := scrypt.Key([]byte(combinedKey), []byte("salt"), 16384, 8, 1, 32)
	if err != nil {
		return "", fmt.Errorf("failed to derive key: %v", err)
	}

	// Create a new AES cipher (use only first 32 bytes of derived key for AES-256)
	block, err := aes.NewCipher(key[:32])
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %v", err)
	}

	// Create a GCM cipher for authenticated encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %v", err)
	}

	// Generate a random nonce
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	if err != nil {
		return "", fmt.Errorf("failed to generate nonce: %v", err)
	}

	// Encrypt the data
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// Encode as base64
	encodedResult := base64.StdEncoding.EncodeToString(ciphertext)

	return encodedResult, nil
}

// GetEncryptionStatus returns information about encryption status
func (des *DataEncryptionService) GetEncryptionStatus() map[string]interface{} {
	return map[string]interface{}{
		"algorithm":                "AES-256-GCM",
		"key_derivation":           "scrypt",
		"key_strength":             "256-bit",
		"authenticated_encryption": true,
	}
}
