package functions

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FunctionVersion represents a version of a function
type FunctionVersion struct {
	ID          uuid.UUID `json:"id"`
	FunctionID  uuid.UUID `json:"function_id"`
	Version     string    `json:"version"`
	Content     string    `json:"content"`
	Language    string    `json:"language"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   uuid.UUID `json:"created_by"`
	IsActive    bool      `json:"is_active"`
	Description string    `json:"description"`
	Size        int64     `json:"size"`
	Sha256Hash  string    `json:"sha256_hash"`
}

// FunctionDeployment represents a deployment of a function version
type FunctionDeployment struct {
	ID          uuid.UUID `json:"id"`
	FunctionID  uuid.UUID `json:"function_id"`
	VersionID   uuid.UUID `json:"version_id"`
	DeployedAt  time.Time `json:"deployed_at"`
	DeployedBy  uuid.UUID `json:"deployed_by"`
	Status      string    `json:"status"`      // pending, active, inactive, failed
	Environment string    `json:"environment"` // production, staging, development
	Description string    `json:"description"`
}

// VersionManager handles function versioning operations
type VersionManager struct {
	dbPool *pgxpool.Pool
}

// NewVersionManager creates a new version manager
func NewVersionManager(dbPool *pgxpool.Pool) *VersionManager {
	return &VersionManager{
		dbPool: dbPool,
	}
}

// CreateFunctionVersion creates a new version of a function
func (vm *VersionManager) CreateFunctionVersion(functionID uuid.UUID, version, content, language, description string, createdBy uuid.UUID) (*FunctionVersion, error) {
	versionID := uuid.New()

	// Calculate size and hash
	size := int64(len(content))
	sha256Hash := calculateSHA256(content) // In a real implementation, you'd calculate the actual hash

	query := `
		INSERT INTO function_versions (id, function_id, version, content, language, created_by, description, size, sha256_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
	`

	var createdVersion FunctionVersion
	err := vm.dbPool.QueryRow(context.Background(), query,
		versionID, functionID, version, content, language, createdBy, description, size, sha256Hash).Scan(
		&createdVersion.ID,
		&createdVersion.FunctionID,
		&createdVersion.Version,
		&createdVersion.Content,
		&createdVersion.Language,
		&createdVersion.CreatedAt,
		&createdVersion.CreatedBy,
		&createdVersion.IsActive,
		&createdVersion.Description,
		&createdVersion.Size,
		&createdVersion.Sha256Hash,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create function version: %v", err)
	}

	return &createdVersion, nil
}

// GetFunctionVersion retrieves a specific version of a function
func (vm *VersionManager) GetFunctionVersion(versionID uuid.UUID) (*FunctionVersion, error) {
	query := `
		SELECT id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
		FROM function_versions
		WHERE id = $1
	`

	var functionVersion FunctionVersion
	err := vm.dbPool.QueryRow(context.Background(), query, versionID).Scan(
		&functionVersion.ID,
		&functionVersion.FunctionID,
		&functionVersion.Version,
		&functionVersion.Content,
		&functionVersion.Language,
		&functionVersion.CreatedAt,
		&functionVersion.CreatedBy,
		&functionVersion.IsActive,
		&functionVersion.Description,
		&functionVersion.Size,
		&functionVersion.Sha256Hash,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("function version not found")
		}
		return nil, fmt.Errorf("failed to get function version: %v", err)
	}

	return &functionVersion, nil
}

// GetFunctionByVersion retrieves a specific version of a function by function ID and version string
func (vm *VersionManager) GetFunctionByVersion(functionID uuid.UUID, version string) (*FunctionVersion, error) {
	query := `
		SELECT id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
		FROM function_versions
		WHERE function_id = $1 AND version = $2
	`

	var functionVersion FunctionVersion
	err := vm.dbPool.QueryRow(context.Background(), query, functionID, version).Scan(
		&functionVersion.ID,
		&functionVersion.FunctionID,
		&functionVersion.Version,
		&functionVersion.Content,
		&functionVersion.Language,
		&functionVersion.CreatedAt,
		&functionVersion.CreatedBy,
		&functionVersion.IsActive,
		&functionVersion.Description,
		&functionVersion.Size,
		&functionVersion.Sha256Hash,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("function version not found")
		}
		return nil, fmt.Errorf("failed to get function version: %v", err)
	}

	return &functionVersion, nil
}

// UpdateFunctionVersion updates an existing function version
func (vm *VersionManager) UpdateFunctionVersion(versionID uuid.UUID, content, description string) error {
	query := `
		UPDATE function_versions
		SET content = $1, description = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`

	_, err := vm.dbPool.Exec(context.Background(), query, content, description, versionID)
	if err != nil {
		return fmt.Errorf("failed to update function version: %v", err)
	}

	return nil
}

// DeleteFunctionVersion deletes a specific function version
func (vm *VersionManager) DeleteFunctionVersion(versionID uuid.UUID) error {
	query := `
		DELETE FROM function_versions
		WHERE id = $1
	`

	result, err := vm.dbPool.Exec(context.Background(), query, versionID)
	if err != nil {
		return fmt.Errorf("failed to delete function version: %v", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("function version not found")
	}

	return nil
}

// GetFunctionDeployments retrieves all deployments for a function
func (vm *VersionManager) GetFunctionDeployments(functionID uuid.UUID) ([]*FunctionDeployment, error) {
	query := `
		SELECT id, function_id, version_id, deployed_at, deployed_by, status, environment, description
		FROM function_deployments
		WHERE function_id = $1
		ORDER BY deployed_at DESC
	`

	rows, err := vm.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get function deployments: %v", err)
	}
	defer rows.Close()

	var deployments []*FunctionDeployment
	for rows.Next() {
		var deployment FunctionDeployment
		err := rows.Scan(
			&deployment.ID,
			&deployment.FunctionID,
			&deployment.VersionID,
			&deployment.DeployedAt,
			&deployment.DeployedBy,
			&deployment.Status,
			&deployment.Environment,
			&deployment.Description,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function deployment: %v", err)
		}
		deployments = append(deployments, &deployment)
	}

	return deployments, nil
}

// GetVersionDeployments retrieves all deployments for a specific version
func (vm *VersionManager) GetVersionDeployments(versionID uuid.UUID) ([]*FunctionDeployment, error) {
	query := `
		SELECT id, function_id, version_id, deployed_at, deployed_by, status, environment, description
		FROM function_deployments
		WHERE version_id = $1
		ORDER BY deployed_at DESC
	`

	rows, err := vm.dbPool.Query(context.Background(), query, versionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get version deployments: %v", err)
	}
	defer rows.Close()

	var deployments []*FunctionDeployment
	for rows.Next() {
		var deployment FunctionDeployment
		err := rows.Scan(
			&deployment.ID,
			&deployment.FunctionID,
			&deployment.VersionID,
			&deployment.DeployedAt,
			&deployment.DeployedBy,
			&deployment.Status,
			&deployment.Environment,
			&deployment.Description,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan version deployment: %v", err)
		}
		deployments = append(deployments, &deployment)
	}

	return deployments, nil
}

// GetLatestFunctionVersion retrieves the latest version of a function
func (vm *VersionManager) GetLatestFunctionVersion(functionID uuid.UUID) (*FunctionVersion, error) {
	query := `
		SELECT id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
		FROM function_versions
		WHERE function_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`

	var functionVersion FunctionVersion
	err := vm.dbPool.QueryRow(context.Background(), query, functionID).Scan(
		&functionVersion.ID,
		&functionVersion.FunctionID,
		&functionVersion.Version,
		&functionVersion.Content,
		&functionVersion.Language,
		&functionVersion.CreatedAt,
		&functionVersion.CreatedBy,
		&functionVersion.IsActive,
		&functionVersion.Description,
		&functionVersion.Size,
		&functionVersion.Sha256Hash,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no versions found for function")
		}
		return nil, fmt.Errorf("failed to get latest function version: %v", err)
	}

	return &functionVersion, nil
}

// DeployVersion deploys a specific version of a function to an environment
func (vm *VersionManager) DeployVersion(functionID, versionID uuid.UUID, deployedBy uuid.UUID, environment, description string) (*FunctionDeployment, error) {
	deploymentID := uuid.New()

	query := `
		INSERT INTO function_deployments (id, function_id, version_id, deployed_at, deployed_by, status, environment, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, function_id, version_id, deployed_at, deployed_by, status, environment, description
	`

	var deployment FunctionDeployment
	err := vm.dbPool.QueryRow(context.Background(), query,
		deploymentID, functionID, versionID, time.Now(), deployedBy, "active", environment, description).Scan(
		&deployment.ID,
		&deployment.FunctionID,
		&deployment.VersionID,
		&deployment.DeployedAt,
		&deployment.DeployedBy,
		&deployment.Status,
		&deployment.Environment,
		&deployment.Description,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to deploy function version: %v", err)
	}

	return &deployment, nil
}

// RollbackVersion rolls back to a previous version of a function
func (vm *VersionManager) RollbackVersion(functionID, versionID uuid.UUID, rollbackBy uuid.UUID) error {
	// Verify that the version belongs to the function
	var exists bool
	err := vm.dbPool.QueryRow(context.Background(),
		"SELECT EXISTS(SELECT 1 FROM function_versions WHERE id = $1 AND function_id = $2)",
		versionID, functionID).Scan(&exists)

	if err != nil {
		return fmt.Errorf("failed to verify version: %v", err)
	}

	if !exists {
		return fmt.Errorf("version does not belong to function")
	}

	// Activate the specified version (this will deactivate others)
	err = vm.ActivateVersion(versionID)
	if err != nil {
		return fmt.Errorf("failed to activate version during rollback: %v", err)
	}

	// Create a deployment record for the rollback
	_, err = vm.DeployFunctionVersion(functionID, versionID, rollbackBy, "production", "Rollback to previous version")
	if err != nil {
		return fmt.Errorf("failed to create rollback deployment record: %v", err)
	}

	return nil
}

// GetActiveDeployment retrieves the currently active deployment for a function
func (vm *VersionManager) GetActiveDeployment(functionID uuid.UUID) (*FunctionDeployment, error) {
	query := `
		SELECT fd.id, fd.function_id, fd.version_id, fd.deployed_at, fd.deployed_by, fd.status, fd.environment, fd.description
		FROM function_deployments fd
		JOIN function_versions fv ON fd.version_id = fv.id
		WHERE fd.function_id = $1 AND fv.is_active = TRUE
		ORDER BY fd.deployed_at DESC
		LIMIT 1
	`

	var deployment FunctionDeployment
	err := vm.dbPool.QueryRow(context.Background(), query, functionID).Scan(
		&deployment.ID,
		&deployment.FunctionID,
		&deployment.VersionID,
		&deployment.DeployedAt,
		&deployment.DeployedBy,
		&deployment.Status,
		&deployment.Environment,
		&deployment.Description,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no active deployment found for function")
		}
		return nil, fmt.Errorf("failed to get active deployment: %v", err)
	}

	return &deployment, nil
}

// GetDeploymentsByVersion retrieves all deployments for a specific version
func (vm *VersionManager) GetDeploymentsByVersion(versionID uuid.UUID) ([]*FunctionDeployment, error) {
	query := `
		SELECT id, function_id, version_id, deployed_at, deployed_by, status, environment, description
		FROM function_deployments
		WHERE version_id = $1
		ORDER BY deployed_at DESC
	`

	rows, err := vm.dbPool.Query(context.Background(), query, versionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get deployments by version: %v", err)
	}
	defer rows.Close()

	var deployments []*FunctionDeployment
	for rows.Next() {
		var deployment FunctionDeployment
		err := rows.Scan(
			&deployment.ID,
			&deployment.FunctionID,
			&deployment.VersionID,
			&deployment.DeployedAt,
			&deployment.DeployedBy,
			&deployment.Status,
			&deployment.Environment,
			&deployment.Description,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan deployment: %v", err)
		}
		deployments = append(deployments, &deployment)
	}

	return deployments, nil
}

// GetDeploymentsByEnvironment retrieves all deployments for a specific environment
func (vm *VersionManager) GetDeploymentsByEnvironment(environment string) ([]*FunctionDeployment, error) {
	query := `
		SELECT id, function_id, version_id, deployed_at, deployed_by, status, environment, description
		FROM function_deployments
		WHERE environment = $1
		ORDER BY deployed_at DESC
	`

	rows, err := vm.dbPool.Query(context.Background(), query, environment)
	if err != nil {
		return nil, fmt.Errorf("failed to get deployments by environment: %v", err)
	}
	defer rows.Close()

	var deployments []*FunctionDeployment
	for rows.Next() {
		var deployment FunctionDeployment
		err := rows.Scan(
			&deployment.ID,
			&deployment.FunctionID,
			&deployment.VersionID,
			&deployment.DeployedAt,
			&deployment.DeployedBy,
			&deployment.Status,
			&deployment.Environment,
			&deployment.Description,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan deployment: %v", err)
		}
		deployments = append(deployments, &deployment)
	}

	return deployments, nil
}

// CreateVersionFromCurrent creates a new version based on the current active version
func (vm *VersionManager) CreateVersionFromCurrent(functionID uuid.UUID, newVersion, description string, createdBy uuid.UUID) (*FunctionVersion, error) {
	// Get the current active version
	activeVersion, err := vm.GetActiveVersion(functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get active version: %v", err)
	}

	// Create a new version with the same content as the active version
	newVersionRecord, err := vm.CreateFunctionVersion(functionID, newVersion, activeVersion.Content, activeVersion.Language, description, createdBy)
	if err != nil {
		return nil, fmt.Errorf("failed to create new version: %v", err)
	}

	return newVersionRecord, nil
}

// GetFunctionVersions retrieves all versions of a function
func (vm *VersionManager) GetFunctionVersions(functionID uuid.UUID) ([]*FunctionVersion, error) {
	query := `
		SELECT id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
		FROM function_versions
		WHERE function_id = $1
		ORDER BY created_at DESC
	`

	rows, err := vm.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get function versions: %v", err)
	}
	defer rows.Close()

	var versions []*FunctionVersion
	for rows.Next() {
		var version FunctionVersion
		err := rows.Scan(
			&version.ID,
			&version.FunctionID,
			&version.Version,
			&version.Content,
			&version.Language,
			&version.CreatedAt,
			&version.CreatedBy,
			&version.IsActive,
			&version.Description,
			&version.Size,
			&version.Sha256Hash,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function version: %v", err)
		}
		versions = append(versions, &version)
	}

	return versions, nil
}

// ActivateVersion activates a specific version of a function
func (vm *VersionManager) ActivateVersion(versionID uuid.UUID) error {
	// First, deactivate all other versions of this function
	deactivateQuery := `
		UPDATE function_versions
		SET is_active = FALSE
		WHERE function_id = (SELECT function_id FROM function_versions WHERE id = $1)
	`

	_, err := vm.dbPool.Exec(context.Background(), deactivateQuery, versionID)
	if err != nil {
		return fmt.Errorf("failed to deactivate other versions: %v", err)
	}

	// Then activate the specified version
	activateQuery := `
		UPDATE function_versions
		SET is_active = TRUE
		WHERE id = $1
	`

	_, err = vm.dbPool.Exec(context.Background(), activateQuery, versionID)
	if err != nil {
		return fmt.Errorf("failed to activate version: %v", err)
	}

	return nil
}

// GetActiveVersion retrieves the currently active version of a function
func (vm *VersionManager) GetActiveVersion(functionID uuid.UUID) (*FunctionVersion, error) {
	query := `
		SELECT id, function_id, version, content, language, created_at, created_by, is_active, description, size, sha256_hash
		FROM function_versions
		WHERE function_id = $1 AND is_active = TRUE
	`

	var functionVersion FunctionVersion
	err := vm.dbPool.QueryRow(context.Background(), query, functionID).Scan(
		&functionVersion.ID,
		&functionVersion.FunctionID,
		&functionVersion.Version,
		&functionVersion.Content,
		&functionVersion.Language,
		&functionVersion.CreatedAt,
		&functionVersion.CreatedBy,
		&functionVersion.IsActive,
		&functionVersion.Description,
		&functionVersion.Size,
		&functionVersion.Sha256Hash,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no active version found for function")
		}
		return nil, fmt.Errorf("failed to get active function version: %v", err)
	}

	return &functionVersion, nil
}

// DeployFunctionVersion deploys a function version with the specified parameters
func (vm *VersionManager) DeployFunctionVersion(functionID, versionID uuid.UUID, deployedBy uuid.UUID, environment, description string) (*FunctionDeployment, error) {
	deploymentID := uuid.New()

	query := `
		INSERT INTO function_deployments (id, function_id, version_id, deployed_at, deployed_by, status, environment, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, function_id, version_id, deployed_at, deployed_by, status, environment, description
	`

	var deployment FunctionDeployment
	err := vm.dbPool.QueryRow(context.Background(), query,
		deploymentID, functionID, versionID, time.Now(), deployedBy, "active", environment, description).Scan(
		&deployment.ID,
		&deployment.FunctionID,
		&deployment.VersionID,
		&deployment.DeployedAt,
		&deployment.DeployedBy,
		&deployment.Status,
		&deployment.Environment,
		&deployment.Description,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to deploy function version: %v", err)
	}

	return &deployment, nil
}

// RollbackToVersion rolls back to a previous version of a function
func (vm *VersionManager) RollbackToVersion(functionID, versionID uuid.UUID, rollbackBy uuid.UUID) error {
	// Verify that the version belongs to the function
	var exists bool
	err := vm.dbPool.QueryRow(context.Background(),
		"SELECT EXISTS(SELECT 1 FROM function_versions WHERE id = $1 AND function_id = $2)",
		versionID, functionID).Scan(&exists)

	if err != nil {
		return fmt.Errorf("failed to verify version: %v", err)
	}

	if !exists {
		return fmt.Errorf("version does not belong to function")
	}

	// Activate the specified version (this will deactivate others)
	err = vm.ActivateVersion(versionID)
	if err != nil {
		return fmt.Errorf("failed to activate version during rollback: %v", err)
	}

	// Create a deployment record for the rollback
	_, err = vm.DeployFunctionVersion(functionID, versionID, rollbackBy, "production", "Rollback to previous version")
	if err != nil {
		return fmt.Errorf("failed to create rollback deployment record: %v", err)
	}

	return nil
}

// calculateSHA256 calculates the SHA256 hash of content
func calculateSHA256(content string) string {
	// In a real implementation, you would calculate the actual SHA256 hash
	// For this implementation, we'll return a placeholder
	return fmt.Sprintf("sha256:%d", len(content)) // Placeholder implementation
}
