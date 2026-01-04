package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"gospabase/internal/database"

	// Import pgx driver
	_ "github.com/jackc/pgx/v5/stdlib"
)

// User represents a user in the system
type User struct {
	ID              uuid.UUID     `json:"id"`
	Email           string        `json:"email"`
	PasswordHash    string        `json:"-"` // Don't expose password hash in JSON
	EmailConfirmed  bool          `json:"email_confirmed"`
	EmailConfirmationToken string `json:"-"` // Don't expose token in JSON
	RecoveryToken   string        `json:"-"` // Don't expose token in JSON
	RecoverySentAt  *time.Time    `json:"recovery_sent_at,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// Session represents a user session
type Session struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	UserAgent string    `json:"user_agent"`
	IPAddress string    `json:"ip_address"`
	Revoked   bool      `json:"revoked"`
}

// FailedLoginAttempt represents a failed login attempt for security tracking
type FailedLoginAttempt struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	IPAddress string    `json:"ip_address"`
	UserAgent string    `json:"user_agent"`
	Timestamp time.Time `json:"timestamp"`
}

// SecurityConfig holds security configuration
type SecurityConfig struct {
	MaxLoginAttempts int
	LockoutDuration  time.Duration
	PasswordMinLen   int
	PasswordRequireSpecialChar bool
	PasswordRequireNumber      bool
	PasswordRequireUpperLower  bool
	SessionDuration           time.Duration
}

// AuthConfig holds authentication configuration
type AuthConfig struct {
	JWTSecret       string
	SessionDuration time.Duration
	PasswordMinLen  int
}

// AuthService provides authentication services
type AuthService struct {
	config *AuthConfig
	db     *pgxpool.Pool
}

// NewAuthService creates a new authentication service
func NewAuthService(config *AuthConfig) *AuthService {
	if config == nil {
		config = &AuthConfig{
			JWTSecret:       "default-secret-key-change-in-production",
			SessionDuration: 24 * time.Hour,
			PasswordMinLen:  6,
		}
	}
	
	return &AuthService{
		config: config,
		db:     database.DB,
	}
}

// RegisterUser registers a new user with email and password
func (a *AuthService) RegisterUser(email, password string) (*User, error) {
	// Validate input
	if email == "" || password == "" {
		return nil, errors.New("email and password are required")
	}
	
	if len(password) < a.config.PasswordMinLen {
		return nil, fmt.Errorf("password must be at least %d characters", a.config.PasswordMinLen)
	}
	
	// Check if user already exists
	var exists bool
	err := a.db.QueryRow(context.Background(), 
		"SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)", 
		email).Scan(&exists)
	
	if err != nil {
		return nil, fmt.Errorf("failed to check if user exists: %v", err)
	}
	
	if exists {
		return nil, errors.New("user with this email already exists")
	}
	
	// Hash the password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %v", err)
	}
	
	// Generate email confirmation token
	confirmToken := uuid.New().String()
	
	// Insert the new user
	userID := uuid.New()
	query := `
		INSERT INTO users (id, email, password_hash, email_confirmed, email_confirm_token)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, email, email_confirmed, created_at, updated_at
	`

	var user User
	err = a.db.QueryRow(context.Background(), query,
		userID, email, string(passwordHash), false, confirmToken).Scan(
		&user.ID, &user.Email, &user.EmailConfirmed, &user.CreatedAt, &user.UpdatedAt)
	
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %v", err)
	}
	
	user.EmailConfirmationToken = confirmToken
	
	return &user, nil
}

// ConfirmEmail confirms a user's email using the confirmation token
func (a *AuthService) ConfirmEmail(token string) error {
	if token == "" {
		return errors.New("confirmation token is required")
	}

	query := `
		UPDATE users
		SET email_confirmed = TRUE, email_confirm_token = NULL
		WHERE email_confirm_token = $1
	`

	result, err := a.db.Exec(context.Background(), query, token)
	if err != nil {
		return fmt.Errorf("failed to confirm email: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("invalid confirmation token")
	}

	return nil
}

// LoginUser authenticates a user with email and password
func (a *AuthService) LoginUser(email, password string) (*User, error) {
	if email == "" || password == "" {
		return nil, errors.New("email and password are required")
	}

	var user User
	var recoveryToken *string
	var recoverySentAt *time.Time
	query := `
		SELECT id, email, password_hash, email_confirmed, recovery_token, recovery_sent_at, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	err := a.db.QueryRow(context.Background(), query, email).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.EmailConfirmed,
		&recoveryToken, &recoverySentAt, &user.CreatedAt, &user.UpdatedAt)

	// Handle nullable fields
	if recoveryToken != nil {
		user.RecoveryToken = *recoveryToken
	}
	if recoverySentAt != nil {
		user.RecoverySentAt = recoverySentAt
	}

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("invalid email or password")
		}
		return nil, fmt.Errorf("failed to find user: %v", err)
	}

	// Verify password
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if err != nil {
		return nil, errors.New("invalid email or password")
	}

	// Return user without password hash
	user.PasswordHash = ""
	return &user, nil
}

// SendPasswordReset sends a password reset email
func (a *AuthService) SendPasswordReset(email string) (string, error) {
	if email == "" {
		return "", errors.New("email is required")
	}

	// Generate reset token
	resetToken := uuid.New().String()
	now := time.Now()

	query := `
		UPDATE users
		SET recovery_token = $1, recovery_sent_at = $2
		WHERE email = $3
		RETURNING id
	`

	var userID uuid.UUID
	err := a.db.QueryRow(context.Background(), query, resetToken, now, email).Scan(&userID)
	if err != nil {
		if err == sql.ErrNoRows {
			// Don't reveal if email exists or not for security
			return resetToken, nil
		}
		return "", fmt.Errorf("failed to send password reset: %v", err)
	}

	return resetToken, nil
}

// ResetPassword resets a user's password using the reset token
func (a *AuthService) ResetPassword(token, newPassword string) error {
	if token == "" || newPassword == "" {
		return errors.New("token and new password are required")
	}

	if len(newPassword) < a.config.PasswordMinLen {
		return fmt.Errorf("password must be at least %d characters", a.config.PasswordMinLen)
	}

	// Hash the new password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %v", err)
	}

	query := `
		UPDATE users
		SET password_hash = $1, recovery_token = NULL, recovery_sent_at = NULL
		WHERE recovery_token = $2
	`

	result, err := a.db.Exec(context.Background(), query, string(passwordHash), token)
	if err != nil {
		return fmt.Errorf("failed to reset password: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("invalid reset token")
	}

	return nil
}

// ChangePassword changes a user's password
func (a *AuthService) ChangePassword(userID uuid.UUID, oldPassword, newPassword string) error {
	if userID == uuid.Nil || oldPassword == "" || newPassword == "" {
		return errors.New("user ID, old password, and new password are required")
	}

	if len(newPassword) < a.config.PasswordMinLen {
		return fmt.Errorf("password must be at least %d characters", a.config.PasswordMinLen)
	}

	// Get current password hash
	var currentHash string
	query := "SELECT password_hash FROM users WHERE id = $1"
	err := a.db.QueryRow(context.Background(), query, userID).Scan(&currentHash)
	if err != nil {
		if err == sql.ErrNoRows {
			return errors.New("user not found")
		}
		return fmt.Errorf("failed to get user: %v", err)
	}

	// Verify old password
	err = bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(oldPassword))
	if err != nil {
		return errors.New("incorrect old password")
	}

	// Hash the new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %v", err)
	}

	// Update password
	updateQuery := "UPDATE users SET password_hash = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2"
	_, err = a.db.Exec(context.Background(), updateQuery, string(newHash), userID)
	if err != nil {
		return fmt.Errorf("failed to update password: %v", err)
	}

	return nil
}

// GetUserByEmail retrieves a user by email
func (a *AuthService) GetUserByEmail(email string) (*User, error) {
	if email == "" {
		return nil, errors.New("email is required")
	}

	var user User
	query := `
		SELECT id, email, email_confirmed, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	err := a.db.QueryRow(context.Background(), query, email).Scan(
		&user.ID, &user.Email, &user.EmailConfirmed, &user.CreatedAt, &user.UpdatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to find user: %v", err)
	}

	return &user, nil
}

// GetUserByID retrieves a user by ID
func (a *AuthService) GetUserByID(userID uuid.UUID) (*User, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}
	
	var user User
	query := `
		SELECT id, email, email_confirmed, created_at, updated_at
		FROM users 
		WHERE id = $1
	`
	
	err := a.db.QueryRow(context.Background(), query, userID).Scan(
		&user.ID, &user.Email, &user.EmailConfirmed, &user.CreatedAt, &user.UpdatedAt)
	
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("user not found")
		}
		return nil, fmt.Errorf("failed to find user: %v", err)
	}
	
	return &user, nil
}

// IsAccountLocked checks if an account is locked due to failed login attempts
func (a *AuthService) IsAccountLocked(userID uuid.UUID, ipAddr string) (bool, error) {
	if userID == uuid.Nil && ipAddr == "" {
		return false, errors.New("either userID or IP address must be provided")
	}

	query := `
		SELECT COUNT(*)
		FROM failed_login_attempts
		WHERE ($1::uuid IS NULL OR user_id = $1)
		AND ($2::text IS NULL OR ip_address = $2)
		AND timestamp > $3
	`

	lockoutThreshold := time.Now().Add(-a.config.SessionDuration) // Use session duration as lockout duration for now
	var count int
	err := a.db.QueryRow(context.Background(), query, userID, ipAddr, lockoutThreshold).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check account lock status: %v", err)
	}

	return count >= 5, nil // Default to 5 attempts for now
}

// RecordFailedLogin records a failed login attempt
func (a *AuthService) RecordFailedLogin(userID uuid.UUID, ipAddr, userAgent string) error {
	query := `
		INSERT INTO failed_login_attempts (id, user_id, ip_address, user_agent, timestamp)
		VALUES ($1, $2, $3, $4, $5)
	`

	attemptID := uuid.New()
	_, err := a.db.Exec(context.Background(), query, attemptID, userID, ipAddr, userAgent, time.Now())
	if err != nil {
		return fmt.Errorf("failed to record failed login attempt: %v", err)
	}

	return nil
}

// ClearFailedLogins clears failed login attempts for a user or IP
func (a *AuthService) ClearFailedLogins(userID uuid.UUID, ipAddr string) error {
	query := `
		DELETE FROM failed_login_attempts
		WHERE ($1::uuid IS NOT NULL AND user_id = $1)
		OR ($2::text IS NOT NULL AND ip_address = $2)
	`

	_, err := a.db.Exec(context.Background(), query, userID, ipAddr)
	if err != nil {
		return fmt.Errorf("failed to clear failed login attempts: %v", err)
	}

	return nil
}

// ValidatePasswordStrength validates password strength based on security config
func (a *AuthService) ValidatePasswordStrength(password string) error {
	if len(password) < a.config.PasswordMinLen {
		return fmt.Errorf("password must be at least %d characters", a.config.PasswordMinLen)
	}

	// For now, just check minimum length
	// In a real implementation, you would check for special chars, numbers, etc.
	return nil
}