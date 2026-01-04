package projects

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
)

// Project represents a project in the system
type Project struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OwnerID     uuid.UUID `json:"owner_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ProjectMember represents a member of a project
type ProjectMember struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	UserID    uuid.UUID `json:"user_id"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

// APIKey represents an API key for a project
type APIKey struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	Name        string    `json:"name"`
	KeyHash     string    `json:"-"` // Don't expose key hash in JSON
	KeyPrefix   string    `json:"-"` // Don't expose key prefix in JSON
	Permissions []string  `json:"permissions"`
	CreatedBy   uuid.UUID `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// ProjectService provides project management services
type ProjectService struct {
	db *pgxpool.Pool
}

// NewProjectService creates a new project service
func NewProjectService() *ProjectService {
	return &ProjectService{
		db: database.DB,
	}
}

// CreateProject creates a new project
func (ps *ProjectService) CreateProject(name, description string, ownerID uuid.UUID) (*Project, error) {
	if name == "" {
		return nil, errors.New("project name is required")
	}

	if ownerID == uuid.Nil {
		return nil, errors.New("owner ID is required")
	}

	projectID := uuid.New()
	query := `
		INSERT INTO projects (id, name, description, owner_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, description, owner_id, created_at, updated_at
	`

	var project Project
	err := ps.db.QueryRow(context.Background(), query, projectID, name, description, ownerID).Scan(
		&project.ID, &project.Name, &project.Description, &project.OwnerID,
		&project.CreatedAt, &project.UpdatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to create project: %v", err)
	}

	return &project, nil
}

// GetProject retrieves a project by ID
func (ps *ProjectService) GetProject(projectID uuid.UUID) (*Project, error) {
	if projectID == uuid.Nil {
		return nil, errors.New("project ID is required")
	}

	var project Project
	query := `
		SELECT id, name, description, owner_id, created_at, updated_at
		FROM projects
		WHERE id = $1
	`

	err := ps.db.QueryRow(context.Background(), query, projectID).Scan(
		&project.ID, &project.Name, &project.Description, &project.OwnerID,
		&project.CreatedAt, &project.UpdatedAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("project not found")
		}
		return nil, fmt.Errorf("failed to get project: %v", err)
	}

	return &project, nil
}

// GetProjectsByOwner retrieves all projects owned by a user
func (ps *ProjectService) GetProjectsByOwner(ownerID uuid.UUID) ([]*Project, error) {
	if ownerID == uuid.Nil {
		return nil, errors.New("owner ID is required")
	}

	query := `
		SELECT id, name, description, owner_id, created_at, updated_at
		FROM projects
		WHERE owner_id = $1
		ORDER BY created_at DESC
	`

	rows, err := ps.db.Query(context.Background(), query, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get projects: %v", err)
	}
	defer rows.Close()

	var projects []*Project
	for rows.Next() {
		var project Project
		err := rows.Scan(
			&project.ID, &project.Name, &project.Description, &project.OwnerID,
			&project.CreatedAt, &project.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan project: %v", err)
		}
		projects = append(projects, &project)
	}

	return projects, nil
}

// UpdateProject updates a project
func (ps *ProjectService) UpdateProject(projectID uuid.UUID, name, description string) error {
	if projectID == uuid.Nil {
		return errors.New("project ID is required")
	}

	if name == "" {
		return errors.New("project name is required")
	}

	query := `
		UPDATE projects
		SET name = $1, description = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`

	result, err := ps.db.Exec(context.Background(), query, name, description, projectID)
	if err != nil {
		return fmt.Errorf("failed to update project: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("project not found")
	}

	return nil
}

// DeleteProject deletes a project
func (ps *ProjectService) DeleteProject(projectID uuid.UUID) error {
	if projectID == uuid.Nil {
		return errors.New("project ID is required")
	}

	query := "DELETE FROM projects WHERE id = $1"

	result, err := ps.db.Exec(context.Background(), query, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete project: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("project not found")
	}

	return nil
}

// AddProjectMember adds a member to a project
func (ps *ProjectService) AddProjectMember(projectID, userID uuid.UUID, role string) error {
	if projectID == uuid.Nil || userID == uuid.Nil {
		return errors.New("project ID and user ID are required")
	}

	if role == "" {
		role = "member"
	}

	query := `
		INSERT INTO project_members (project_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (project_id, user_id) DO UPDATE
		SET role = $3, joined_at = CURRENT_TIMESTAMP
	`

	_, err := ps.db.Exec(context.Background(), query, projectID, userID, role)
	if err != nil {
		return fmt.Errorf("failed to add project member: %v", err)
	}

	return nil
}

// RemoveProjectMember removes a member from a project
func (ps *ProjectService) RemoveProjectMember(projectID, userID uuid.UUID) error {
	if projectID == uuid.Nil || userID == uuid.Nil {
		return errors.New("project ID and user ID are required")
	}

	// Don't allow removing the owner
	query := `
		DELETE FROM project_members
		WHERE project_id = $1 AND user_id = $2
		AND NOT EXISTS (
			SELECT 1 FROM projects WHERE id = $1 AND owner_id = $2
		)
	`

	result, err := ps.db.Exec(context.Background(), query, projectID, userID)
	if err != nil {
		return fmt.Errorf("failed to remove project member: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("member not found or is the project owner")
	}

	return nil
}

// GetProjectMembers retrieves all members of a project
func (ps *ProjectService) GetProjectMembers(projectID uuid.UUID) ([]*ProjectMember, error) {
	if projectID == uuid.Nil {
		return nil, errors.New("project ID is required")
	}

	query := `
		SELECT id, project_id, user_id, role, joined_at
		FROM project_members
		WHERE project_id = $1
		ORDER BY joined_at DESC
	`

	rows, err := ps.db.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project members: %v", err)
	}
	defer rows.Close()

	var members []*ProjectMember
	for rows.Next() {
		var member ProjectMember
		err := rows.Scan(
			&member.ID, &member.ProjectID, &member.UserID, &member.Role, &member.JoinedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan project member: %v", err)
		}
		members = append(members, &member)
	}

	return members, nil
}

// CreateAPIKey creates a new API key for a project
func (ps *ProjectService) CreateAPIKey(projectID uuid.UUID, name string, permissions []string, createdBy uuid.UUID) (string, *APIKey, error) {
	if projectID == uuid.Nil {
		return "", nil, errors.New("project ID is required")
	}

	if name == "" {
		return "", nil, errors.New("API key name is required")
	}

	// Generate a random API key
	apiKey := generateAPIKey()

	// Store a prefix of the key for quick lookup, and hash the full key for security
	keyPrefix := apiKey[:8] // Store first 8 characters for lookup
	keyHash, err := bcrypt.GenerateFromPassword([]byte(apiKey), bcrypt.DefaultCost)
	if err != nil {
		return "", nil, fmt.Errorf("failed to hash API key: %v", err)
	}

	keyID := uuid.New()
	query := `
		INSERT INTO api_keys (id, project_id, name, key_hash, key_prefix, permissions, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, project_id, name, permissions, created_by, created_at, expires_at
	`

	var apiKeyRecord APIKey
	err = ps.db.QueryRow(context.Background(), query, keyID, projectID, name, string(keyHash), keyPrefix, permissions, createdBy).Scan(
		&apiKeyRecord.ID, &apiKeyRecord.ProjectID, &apiKeyRecord.Name,
		&apiKeyRecord.Permissions, &apiKeyRecord.CreatedBy, &apiKeyRecord.CreatedAt, &apiKeyRecord.ExpiresAt)

	if err != nil {
		return "", nil, fmt.Errorf("failed to create API key: %v", err)
	}

	// Set the prefix for the record
	apiKeyRecord.KeyPrefix = keyPrefix

	return apiKey, &apiKeyRecord, nil
}

// ValidateAPIKey validates an API key and returns the associated project
func (ps *ProjectService) ValidateAPIKey(apiKey string) (*APIKey, error) {
	if apiKey == "" {
		return nil, errors.New("API key is required")
	}

	// Extract the prefix from the provided API key to narrow down the search
	if len(apiKey) < 8 {
		return nil, errors.New("invalid API key format")
	}

	keyPrefix := apiKey[:8]

	// Look up the key using the prefix for efficiency
	query := `
		SELECT id, project_id, name, key_hash, permissions, created_by, created_at, expires_at
		FROM api_keys
		WHERE key_prefix = $1
	`

	var apiKeyRecord APIKey
	var storedHash string

	err := ps.db.QueryRow(context.Background(), query, keyPrefix).Scan(
		&apiKeyRecord.ID, &apiKeyRecord.ProjectID, &apiKeyRecord.Name,
		&storedHash, &apiKeyRecord.Permissions, &apiKeyRecord.CreatedBy,
		&apiKeyRecord.CreatedAt, &apiKeyRecord.ExpiresAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("invalid API key")
		}
		return nil, fmt.Errorf("failed to validate API key: %v", err)
	}

	// Actually verify the full key by checking the hash
	err = bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(apiKey))
	if err != nil {
		return nil, errors.New("invalid API key")
	}

	// Check if the key has expired
	if apiKeyRecord.ExpiresAt != nil && apiKeyRecord.ExpiresAt.Before(time.Now()) {
		return nil, errors.New("API key has expired")
	}

	return &apiKeyRecord, nil
}

// GetAPIKey retrieves an API key by ID
func (ps *ProjectService) GetAPIKey(keyID uuid.UUID) (*APIKey, error) {
	if keyID == uuid.Nil {
		return nil, errors.New("key ID is required")
	}

	var apiKey APIKey
	query := `
		SELECT id, project_id, name, permissions, created_by, created_at, expires_at
		FROM api_keys
		WHERE id = $1
	`

	err := ps.db.QueryRow(context.Background(), query, keyID).Scan(
		&apiKey.ID, &apiKey.ProjectID, &apiKey.Name, &apiKey.Permissions,
		&apiKey.CreatedBy, &apiKey.CreatedAt, &apiKey.ExpiresAt)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("API key not found")
		}
		return nil, fmt.Errorf("failed to get API key: %v", err)
	}

	return &apiKey, nil
}

// DeleteAPIKey deletes an API key
func (ps *ProjectService) DeleteAPIKey(keyID uuid.UUID) error {
	if keyID == uuid.Nil {
		return errors.New("key ID is required")
	}

	query := "DELETE FROM api_keys WHERE id = $1"

	result, err := ps.db.Exec(context.Background(), query, keyID)
	if err != nil {
		return fmt.Errorf("failed to delete API key: %v", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("API key not found")
	}

	return nil
}

// generateAPIKey generates a random API key
func generateAPIKey() string {
	// In a real implementation, you'd want to use a cryptographically secure random generator
	// For now, we'll use a simple approach
	return "gosp_" + uuid.New().String()
}