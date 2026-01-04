package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"gospabase/internal/database"
)

// MFAStatus represents the MFA status of a user
type MFAStatus string

const (
	MFADisabled MFAStatus = "disabled"
	MFAEnabled  MFAStatus = "enabled"
	MFARequired MFAStatus = "required"
)

// MFAProvider represents an MFA provider
type MFAProvider string

const (
	MFATOTP     MFAProvider = "totp"      // Time-based one-time password (Google Authenticator, etc.)
	MFASMS      MFAProvider = "sms"       // SMS-based verification
	MFAEmail    MFAProvider = "email"     // Email-based verification
	MFAPush     MFAProvider = "push"      // Push notification
)

// MFAInfo represents MFA information for a user
type MFAInfo struct {
	ID         uuid.UUID     `json:"id"`
	UserID     uuid.UUID     `json:"user_id"`
	Provider   MFAProvider   `json:"provider"`
	Secret     string        `json:"-"` // Don't expose secret in JSON
	Enabled    bool          `json:"enabled"`
	Verified   bool          `json:"verified"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
	LastUsedAt *time.Time    `json:"last_used_at,omitempty"`
}

// MFASession represents an MFA session
type MFASession struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	SessionID string    `json:"session_id"` // The main session ID this MFA session is tied to
	Code      string    `json:"-"`          // Don't expose code in JSON
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	Used      bool      `json:"used"`
}

// MFAService provides MFA services
type MFAService struct {
	db *pgxpool.Pool
}

// NewMFAService creates a new MFA service
func NewMFAService() *MFAService {
	return &MFAService{
		db: database.DB,
	}
}

// EnableTOTP enables TOTP-based MFA for a user
func (m *MFAService) EnableTOTP(userID uuid.UUID) (*MFAInfo, string, error) {
	if userID == uuid.Nil {
		return nil, "", fmt.Errorf("user ID is required")
	}
	
	// Generate a random secret
	secret, err := m.generateSecret()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate secret: %v", err)
	}
	
	// Create MFA info record
	mfaID := uuid.New()
	query := `
		INSERT INTO user_mfa (id, user_id, provider, secret, enabled, verified) 
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, provider, enabled, verified, created_at, updated_at
	`
	
	var mfaInfo MFAInfo
	err = m.db.QueryRow(context.Background(), query, 
		mfaID, userID, MFATOTP, secret, false, false).Scan(
		&mfaInfo.ID, &mfaInfo.UserID, &mfaInfo.Provider, 
		&mfaInfo.Enabled, &mfaInfo.Verified, &mfaInfo.CreatedAt, &mfaInfo.UpdatedAt)
	
	if err != nil {
		return nil, "", fmt.Errorf("failed to enable TOTP: %v", err)
	}
	
	// Generate a QR code URL for the authenticator app
	accountName := fmt.Sprintf("GoSupabase:%s", userID.String())
	issuer := "GoSupabase"
	
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: accountName,
		Secret:      []byte(secret),
	})
	
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate TOTP key: %v", err)
	}
	
	return &mfaInfo, key.String(), nil
}

// VerifyTOTP verifies a TOTP code for a user
func (m *MFAService) VerifyTOTP(userID uuid.UUID, code string) (bool, error) {
	if userID == uuid.Nil || code == "" {
		return false, fmt.Errorf("user ID and code are required")
	}
	
	// Get the user's MFA info
	var secret string
	query := "SELECT secret FROM user_mfa WHERE user_id = $1 AND provider = $2 AND enabled = true"
	err := m.db.QueryRow(context.Background(), query, userID, MFATOTP).Scan(&secret)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, fmt.Errorf("TOTP not enabled for user")
		}
		return false, fmt.Errorf("failed to get MFA info: %v", err)
	}
	
	// Verify the code
	opts := totp.ValidateOpts{
		Period:    30, // 30 seconds
		Skew:      1,  // Allow 1 period before and after
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	}
	
	valid, err := totp.ValidateCustom(code, secret, time.Now(), opts)
	if err != nil {
		return false, fmt.Errorf("failed to validate TOTP: %v", err)
	}
	if valid {
		// Update last used time
		updateQuery := "UPDATE user_mfa SET last_used_at = $1 WHERE user_id = $2 AND provider = $3"
		_, execErr := m.db.Exec(context.Background(), updateQuery, time.Now(), userID, MFATOTP)
		if execErr != nil {
			// Log the error but don't fail the verification
			fmt.Printf("Warning: failed to update last used time: %v\n", execErr)
		}
	}
	
	return valid, nil
}

// EnableSMS enables SMS-based MFA for a user
func (m *MFAService) EnableSMS(userID uuid.UUID, phoneNumber string) (*MFAInfo, error) {
	if userID == uuid.Nil || phoneNumber == "" {
		return nil, fmt.Errorf("user ID and phone number are required")
	}
	
	// In a real implementation, you would validate the phone number format
	// and potentially send a verification code to the phone number
	
	// Create MFA info record
	mfaID := uuid.New()
	query := `
		INSERT INTO user_mfa (id, user_id, provider, secret, enabled, verified) 
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, provider, enabled, verified, created_at, updated_at
	`
	
	var mfaInfo MFAInfo
	err := m.db.QueryRow(context.Background(), query, 
		mfaID, userID, MFASMS, phoneNumber, false, false).Scan(
		&mfaInfo.ID, &mfaInfo.UserID, &mfaInfo.Provider, 
		&mfaInfo.Enabled, &mfaInfo.Verified, &mfaInfo.CreatedAt, &mfaInfo.UpdatedAt)
	
	if err != nil {
		return nil, fmt.Errorf("failed to enable SMS MFA: %v", err)
	}
	
	return &mfaInfo, nil
}

// VerifySMS verifies an SMS code for a user
func (m *MFAService) VerifySMS(userID uuid.UUID, code string) (bool, error) {
	if userID == uuid.Nil || code == "" {
		return false, fmt.Errorf("user ID and code are required")
	}
	
	// In a real implementation, you would check the code against the one sent via SMS
	// For this implementation, we'll just return true (insecure, for demo only)
	
	// Update last used time
	updateQuery := "UPDATE user_mfa SET last_used_at = $1 WHERE user_id = $2 AND provider = $3"
	_, err := m.db.Exec(context.Background(), updateQuery, time.Now(), userID, MFASMS)
	if err != nil {
		// Log the error but don't fail the verification
		fmt.Printf("Warning: failed to update last used time: %v\n", err)
	}
	
	return true, nil
}

// SetMFAStatus sets the MFA status for a user
func (m *MFAService) SetMFAStatus(userID uuid.UUID, provider MFAProvider, enabled bool) error {
	if userID == uuid.Nil {
		return fmt.Errorf("user ID is required")
	}
	
	query := "UPDATE user_mfa SET enabled = $1, updated_at = CURRENT_TIMESTAMP WHERE user_id = $2 AND provider = $3"
	
	result, err := m.db.Exec(context.Background(), query, enabled, userID, provider)
	if err != nil {
		return fmt.Errorf("failed to set MFA status: %v", err)
	}
	
	if result.RowsAffected() == 0 {
		return fmt.Errorf("no MFA record found for user and provider")
	}
	
	return nil
}

// GetUserMFAInfo retrieves MFA information for a user
func (m *MFAService) GetUserMFAInfo(userID uuid.UUID) ([]*MFAInfo, error) {
	if userID == uuid.Nil {
		return nil, fmt.Errorf("user ID is required")
	}
	
	query := `
		SELECT id, user_id, provider, enabled, verified, created_at, updated_at, last_used_at
		FROM user_mfa 
		WHERE user_id = $1
	`
	
	rows, err := m.db.Query(context.Background(), query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get MFA info: %v", err)
	}
	defer rows.Close()
	
	var mfaInfos []*MFAInfo
	for rows.Next() {
		var mfaInfo MFAInfo
		err := rows.Scan(
			&mfaInfo.ID, &mfaInfo.UserID, &mfaInfo.Provider, 
			&mfaInfo.Enabled, &mfaInfo.Verified, &mfaInfo.CreatedAt, 
			&mfaInfo.UpdatedAt, &mfaInfo.LastUsedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan MFA info: %v", err)
		}
		mfaInfos = append(mfaInfos, &mfaInfo)
	}
	
	return mfaInfos, nil
}

// generateSecret generates a random secret for TOTP
func (m *MFAService) generateSecret() (string, error) {
	secret := make([]byte, 32) // 32 bytes = 256 bits
	_, err := rand.Read(secret)
	if err != nil {
		return "", err
	}
	
	// Encode to base32 (as required by TOTP)
	return base32.StdEncoding.EncodeToString(secret), nil
}

// CreateMFATables creates the necessary tables for MFA functionality
func (m *MFAService) CreateMFATables() error {
	query := `
		CREATE TABLE IF NOT EXISTS user_mfa (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			provider VARCHAR(20) NOT NULL,
			secret TEXT NOT NULL,
			enabled BOOLEAN DEFAULT FALSE,
			verified BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			last_used_at TIMESTAMP NULL,
			UNIQUE(user_id, provider),
			INDEX idx_user_id (user_id),
			INDEX idx_provider (provider),
			INDEX idx_enabled (enabled)
		);
		
		CREATE TABLE IF NOT EXISTS mfa_sessions (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			session_id VARCHAR(255) NOT NULL, -- The main session ID this MFA session is tied to
			code VARCHAR(10) NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			used BOOLEAN DEFAULT FALSE,
			INDEX idx_user_id (user_id),
			INDEX idx_session_id (session_id),
			INDEX idx_expires_at (expires_at)
		);
	`
	
	_, err := m.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create MFA tables: %v", err)
	}
	
	return nil
}

// SecurityService provides security-related services
type SecurityService struct {
	db *pgxpool.Pool
}

// NewSecurityService creates a new security service
func NewSecurityService() *SecurityService {
	return &SecurityService{
		db: database.DB,
	}
}

// PasswordStrengthChecker checks the strength of a password
func (s *SecurityService) PasswordStrengthChecker(password string) (bool, []string) {
	var errors []string
	
	// Check minimum length
	if len(password) < 8 {
		errors = append(errors, "Password must be at least 8 characters long")
	}
	
	// Check for uppercase letter
	hasUpper := false
	for _, r := range password {
		if r >= 'A' && r <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		errors = append(errors, "Password must contain at least one uppercase letter")
	}
	
	// Check for lowercase letter
	hasLower := false
	for _, r := range password {
		if r >= 'a' && r <= 'z' {
			hasLower = true
			break
		}
	}
	if !hasLower {
		errors = append(errors, "Password must contain at least one lowercase letter")
	}
	
	// Check for number
	hasNumber := false
	for _, r := range password {
		if r >= '0' && r <= '9' {
			hasNumber = true
			break
		}
	}
	if !hasNumber {
		errors = append(errors, "Password must contain at least one number")
	}
	
	// Check for special character
	hasSpecial := false
	for _, r := range password {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			hasSpecial = true
			break
		}
	}
	if !hasSpecial {
		errors = append(errors, "Password must contain at least one special character")
	}
	
	return len(errors) == 0, errors
}

// IsPasswordPwned checks if a password has been pwned using the HaveIBeenPwned API
// Note: This is a simplified implementation. In a real implementation, you would
// use k-anonymity to protect the password
func (s *SecurityService) IsPasswordPwned(password string) (bool, error) {
	// In a real implementation, you would hash the password and check against
	// the HaveIBeenPwned API using k-anonymity
	// For this implementation, we'll just return false (no check performed)

	// In a real implementation, you would:
	// 1. Hash the password
	// passwordHash := fmt.Sprintf("%x", sha256.Sum256([]byte(password)))
	// 2. Take the first 5 characters of the hash
	// 2. Call the HIBP API with those 5 characters
	// 3. Check if the remaining part of the hash is in the response
	
	return false, nil
}

// RateLimiter provides rate limiting functionality
type RateLimiter struct {
	// In a real implementation, you would use Redis or similar for distributed rate limiting
	// For this implementation, we'll use a simple in-memory approach
	requests map[string][]time.Time
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		requests: make(map[string][]time.Time),
	}
}

// Allow checks if a request is allowed based on rate limiting
func (r *RateLimiter) Allow(key string, maxRequests int, window time.Duration) bool {
	now := time.Now()
	cutoff := now.Add(-window)
	
	// Clean up old requests
	requests, exists := r.requests[key]
	if !exists {
		r.requests[key] = []time.Time{now}
		return true
	}
	
	// Remove requests outside the window
	var validRequests []time.Time
	for _, reqTime := range requests {
		if reqTime.After(cutoff) {
			validRequests = append(validRequests, reqTime)
		}
	}
	
	// Check if we're under the limit
	if len(validRequests) < maxRequests {
		r.requests[key] = append(validRequests, now)
		return true
	}
	
	return false
}