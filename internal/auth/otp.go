package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/database"
)

// OTPType represents the type of OTP
type OTPType string

const (
	OTPTypeEmail OTPType = "email"
	OTPTypeSMS   OTPType = "sms"
)

// OTP represents a one-time password
type OTP struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Code      string    `json:"code"`
	Type      OTPType   `json:"type"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	Used      bool      `json:"used"`
}

// OTPService provides OTP services
type OTPService struct {
	db *pgxpool.Pool
}

// NewOTPService creates a new OTP service
func NewOTPService() *OTPService {
	return &OTPService{
		db: database.DB,
	}
}

// GenerateOTP generates a new OTP code
func (o *OTPService) GenerateOTP(userID uuid.UUID, otpType OTPType) (string, error) {
	if userID == uuid.Nil {
		return "", errors.New("user ID is required")
	}
	
	// Generate a 6-digit numeric code
	code := fmt.Sprintf("%06d", rand.Intn(1000000))
	
	// Set expiration time (5 minutes)
	expiresAt := time.Now().Add(5 * time.Minute)
	
	// Insert the OTP
	query := `
		INSERT INTO otp_codes (id, user_id, code, type, expires_at) 
		VALUES ($1, $2, $3, $4, $5)
	`
	
	otpID := uuid.New()
	_, err := o.db.Exec(context.Background(), query, otpID, userID, code, otpType, expiresAt)
	if err != nil {
		return "", fmt.Errorf("failed to generate OTP: %v", err)
	}
	
	return code, nil
}

// VerifyOTP verifies an OTP code
func (o *OTPService) VerifyOTP(userID uuid.UUID, code string, otpType OTPType) error {
	if userID == uuid.Nil || code == "" {
		return errors.New("user ID and code are required")
	}
	
	query := `
		SELECT id, expires_at, used
		FROM otp_codes
		WHERE user_id = $1 AND code = $2 AND type = $3
		ORDER BY created_at DESC
		LIMIT 1
	`
	
	var otpID uuid.UUID
	var expiresAt time.Time
	var used bool
	
	err := o.db.QueryRow(context.Background(), query, userID, code, otpType).Scan(&otpID, &expiresAt, &used)
	if err != nil {
		if err == sql.ErrNoRows {
			return errors.New("invalid OTP code")
		}
		return fmt.Errorf("failed to verify OTP: %v", err)
	}
	
	// Check if OTP is expired
	if time.Now().After(expiresAt) {
		return errors.New("OTP code has expired")
	}
	
	// Check if OTP is already used
	if used {
		return errors.New("OTP code has already been used")
	}
	
	// Mark OTP as used
	updateQuery := "UPDATE otp_codes SET used = TRUE WHERE id = $1"
	_, err = o.db.Exec(context.Background(), updateQuery, otpID)
	if err != nil {
		return fmt.Errorf("failed to mark OTP as used: %v", err)
	}
	
	return nil
}

// CreateOTPTables creates the necessary tables for OTP functionality
func (o *OTPService) CreateOTPTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS otp_codes (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			code VARCHAR(10) NOT NULL,
			type VARCHAR(10) NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			used BOOLEAN DEFAULT FALSE,
			INDEX idx_user_id (user_id),
			INDEX idx_code (code),
			INDEX idx_expires_at (expires_at)
		);
		
		-- Create index for efficient lookups
		CREATE INDEX IF NOT EXISTS idx_otp_user_type ON otp_codes(user_id, type);
	`
	
	_, err := o.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create OTP tables: %v", err)
	}
	
	return nil
}