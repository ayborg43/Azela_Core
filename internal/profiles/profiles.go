package profiles

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"gospabase/internal/database"
)

// UserProfile represents a user's extended profile
type UserProfile struct {
	ID             uuid.UUID         `json:"id"`
	UserID         uuid.UUID         `json:"user_id"`
	FirstName      *string           `json:"first_name,omitempty"`
	LastName       *string           `json:"last_name,omitempty"`
	AvatarURL      *string           `json:"avatar_url,omitempty"`
	CustomAttrs    json.RawMessage   `json:"custom_attributes,omitempty"` // JSON field for custom attributes
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// CustomAttributes represents extensible user profile attributes
type CustomAttributes map[string]interface{}

// Value implements the driver.Valuer interface for storing custom attributes as JSON
func (ca CustomAttributes) Value() (driver.Value, error) {
	if ca == nil {
		return nil, nil
	}
	return json.Marshal(ca)
}

// Scan implements the sql.Scanner interface for reading custom attributes from JSON
func (ca *CustomAttributes) Scan(value interface{}) error {
	if value == nil {
		*ca = make(CustomAttributes)
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("cannot scan custom attributes from non-string/non-byte type")
	}

	return json.Unmarshal(bytes, ca)
}

// UserProfileService handles user profile operations
type UserProfileService struct {
	dbPool *pgxpool.Pool
}

// NewUserProfileService creates a new user profile service
func NewUserProfileService() *UserProfileService {
	return &UserProfileService{
		dbPool: database.DB,
	}
}

// GetProfile retrieves a user's profile
func (ups *UserProfileService) GetProfile(userID uuid.UUID) (*UserProfile, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}

	query := `
		SELECT id, user_id, first_name, last_name, avatar_url, custom_attributes, created_at, updated_at
		FROM user_profiles
		WHERE user_id = $1
	`

	var profile UserProfile
	err := ups.dbPool.QueryRow(context.Background(), query, userID).Scan(
		&profile.ID,
		&profile.UserID,
		&profile.FirstName,
		&profile.LastName,
		&profile.AvatarURL,
		&profile.CustomAttrs,
		&profile.CreatedAt,
		&profile.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			// Profile doesn't exist, create a default one
			return &UserProfile{
				ID:        uuid.New(),
				UserID:    userID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			}, nil
		}
		return nil, fmt.Errorf("failed to get user profile: %v", err)
	}

	return &profile, nil
}

// CreateProfile creates a new user profile
func (ups *UserProfileService) CreateProfile(userID uuid.UUID, firstName, lastName, avatarURL string, customAttrs CustomAttributes) (*UserProfile, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}

	profileID := uuid.New()
	query := `
		INSERT INTO user_profiles (id, user_id, first_name, last_name, avatar_url, custom_attributes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING id, user_id, first_name, last_name, avatar_url, custom_attributes, created_at, updated_at
	`

	var profile UserProfile
	err := ups.dbPool.QueryRow(context.Background(), query,
		profileID, userID, firstName, lastName, avatarURL, customAttrs).Scan(
		&profile.ID,
		&profile.UserID,
		&profile.FirstName,
		&profile.LastName,
		&profile.AvatarURL,
		&profile.CustomAttrs,
		&profile.CreatedAt,
		&profile.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create user profile: %v", err)
	}

	return &profile, nil
}

// UpdateProfile updates a user's profile
func (ups *UserProfileService) UpdateProfile(userID uuid.UUID, updates map[string]interface{}) (*UserProfile, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}

	// Build dynamic update query
	setClauses := []string{}
	args := []interface{}{}
	argIndex := 1

	// Collect the values to update
	firstName, firstNameOk := updates["first_name"].(string)
	lastName, lastNameOk := updates["last_name"].(string)
	avatarURL, avatarURLOk := updates["avatar_url"].(string)
	customAttrs, customAttrsOk := updates["custom_attributes"].(CustomAttributes)

	// Build the SET clauses based on provided updates
	if firstNameOk {
		setClauses = append(setClauses, fmt.Sprintf("first_name = $%d", argIndex))
		args = append(args, firstName)
		argIndex++
	}
	if lastNameOk {
		setClauses = append(setClauses, fmt.Sprintf("last_name = $%d", argIndex))
		args = append(args, lastName)
		argIndex++
	}
	if avatarURLOk {
		setClauses = append(setClauses, fmt.Sprintf("avatar_url = $%d", argIndex))
		args = append(args, avatarURL)
		argIndex++
	}
	if customAttrsOk {
		setClauses = append(setClauses, fmt.Sprintf("custom_attributes = $%d", argIndex))
		args = append(args, customAttrs)
		argIndex++
	}

	if len(setClauses) == 0 {
		return nil, errors.New("no valid fields to update")
	}

	// Add updated_at to the SET clauses
	setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", argIndex))
	args = append(args, time.Now())
	argIndex++

	// Add userID as the last argument for WHERE clause
	args = append(args, userID)

	// Construct the query
	query := fmt.Sprintf("UPDATE user_profiles SET %s WHERE user_id = $%d",
		strings.Join(setClauses, ", "), argIndex)

	_, err := ups.dbPool.Exec(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to update user profile: %v", err)
	}

	// Return the updated profile
	return ups.GetProfile(userID)
}

// AddCustomAttribute adds a custom attribute to a user's profile
func (ups *UserProfileService) AddCustomAttribute(userID uuid.UUID, key string, value interface{}) error {
	if userID == uuid.Nil {
		return errors.New("user ID is required")
	}

	if key == "" {
		return errors.New("attribute key is required")
	}

	// Get current profile
	profile, err := ups.GetProfile(userID)
	if err != nil {
		return fmt.Errorf("failed to get current profile: %v", err)
	}

	// Parse existing custom attributes
	var attrs CustomAttributes
	if profile.CustomAttrs != nil {
		if err := json.Unmarshal(profile.CustomAttrs, &attrs); err != nil {
			// If there's an error parsing, start with empty map
			attrs = make(CustomAttributes)
		}
	} else {
		attrs = make(CustomAttributes)
	}

	// Add the new attribute
	attrs[key] = value

	// Update the profile with the new custom attributes
	updates := map[string]interface{}{
		"custom_attributes": attrs,
	}

	_, err = ups.UpdateProfile(userID, updates)
	return err
}

// RemoveCustomAttribute removes a custom attribute from a user's profile
func (ups *UserProfileService) RemoveCustomAttribute(userID uuid.UUID, key string) error {
	if userID == uuid.Nil {
		return errors.New("user ID is required")
	}

	if key == "" {
		return errors.New("attribute key is required")
	}

	// Get current profile
	profile, err := ups.GetProfile(userID)
	if err != nil {
		return fmt.Errorf("failed to get current profile: %v", err)
	}

	// Parse existing custom attributes
	var attrs CustomAttributes
	if profile.CustomAttrs != nil {
		if err := json.Unmarshal(profile.CustomAttrs, &attrs); err != nil {
			// If there's an error parsing, return as if key doesn't exist
			return nil
		}
	} else {
		// No custom attributes exist, nothing to remove
		return nil
	}

	// Remove the attribute
	delete(attrs, key)

	// Update the profile with the modified custom attributes
	updates := map[string]interface{}{
		"custom_attributes": attrs,
	}

	_, err = ups.UpdateProfile(userID, updates)
	return err
}

// GetCustomAttribute retrieves a specific custom attribute from a user's profile
func (ups *UserProfileService) GetCustomAttribute(userID uuid.UUID, key string) (interface{}, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}

	if key == "" {
		return nil, errors.New("attribute key is required")
	}

	// Get current profile
	profile, err := ups.GetProfile(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get profile: %v", err)
	}

	// Parse custom attributes
	var attrs CustomAttributes
	if profile.CustomAttrs != nil {
		if err := json.Unmarshal(profile.CustomAttrs, &attrs); err != nil {
			return nil, fmt.Errorf("failed to parse custom attributes: %v", err)
		}
	} else {
		// No custom attributes exist
		return nil, errors.New("attribute not found")
	}

	// Get the specific attribute
	value, exists := attrs[key]
	if !exists {
		return nil, errors.New("attribute not found")
	}

	return value, nil
}

// GetAllCustomAttributes retrieves all custom attributes for a user
func (ups *UserProfileService) GetAllCustomAttributes(userID uuid.UUID) (CustomAttributes, error) {
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}

	// Get current profile
	profile, err := ups.GetProfile(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get profile: %v", err)
	}

	// Parse custom attributes
	var attrs CustomAttributes
	if profile.CustomAttrs != nil {
		if err := json.Unmarshal(profile.CustomAttrs, &attrs); err != nil {
			return nil, fmt.Errorf("failed to parse custom attributes: %v", err)
		}
	} else {
		// Return empty map if no custom attributes exist
		attrs = make(CustomAttributes)
	}

	return attrs, nil
}

// UpdatePassword updates a user's password
func (ups *UserProfileService) UpdatePassword(userID uuid.UUID, currentPassword, newPassword string) error {
	if userID == uuid.Nil {
		return errors.New("user ID is required")
	}

	if newPassword == "" {
		return errors.New("new password is required")
	}

	if len(newPassword) < 6 {
		return errors.New("password must be at least 6 characters")
	}

	// Get current password hash
	var currentHash string
	query := "SELECT password_hash FROM users WHERE id = $1"
	err := ups.dbPool.QueryRow(context.Background(), query, userID).Scan(&currentHash)
	if err != nil {
		if err == sql.ErrNoRows {
			return errors.New("user not found")
		}
		return fmt.Errorf("failed to get current password: %v", err)
	}

	// Verify current password
	err = bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(currentPassword))
	if err != nil {
		return errors.New("current password is incorrect")
	}

	// Hash the new password
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash new password: %v", err)
	}

	// Update the password
	updateQuery := "UPDATE users SET password_hash = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2"
	_, err = ups.dbPool.Exec(context.Background(), updateQuery, string(newHash), userID)
	if err != nil {
		return fmt.Errorf("failed to update password: %v", err)
	}

	return nil
}