package functions

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FunctionService provides a higher-level interface for managing functions and their secrets
type FunctionService struct {
	dbPool            *pgxpool.Pool
	secretManager     *FunctionSecretManager
	versionManager    *VersionManager
	monitoringService *FunctionMonitoringService
	triggerService    *FunctionTriggerService
	cronService       *CronService
}

// FunctionExecutionRequest represents a request to execute a function
type FunctionExecutionRequest struct {
	FunctionSlug    string            `json:"function_slug"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers"`
	QueryParams     map[string]string `json:"query_params"`
	Body            interface{}       `json:"body"`
	StatusCode      int               `json:"status_code"`
	ResponseHeaders map[string]string `json:"response_headers"`
}

// FunctionExecutionResult represents the result of executing a function
type FunctionExecutionResult struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       interface{}       `json:"body"`
}

// FunctionsService is the original service interface that the handler uses
type FunctionsService struct {
	dbPool            *pgxpool.Pool
	secretManager     *FunctionSecretManager
	versionManager    *VersionManager
	monitoringService *FunctionMonitoringService
	triggerService    *FunctionTriggerService
	cronService       *CronService
}

// NewFunctionsService creates a new functions service (for compatibility with existing handler)
func NewFunctionsService() *FunctionsService {
	// This would need to be initialized with a database connection
	// For now, returning a basic instance
	return &FunctionsService{}
}

// NewFunctionService creates a new function service
func NewFunctionService(dbPool *pgxpool.Pool) *FunctionService {
	return &FunctionService{
		dbPool:            dbPool,
		secretManager:     NewFunctionSecretManager(dbPool),
		versionManager:    NewVersionManager(dbPool),
		monitoringService: NewFunctionMonitoringService(dbPool),
		triggerService:    NewFunctionTriggerService(dbPool, nil), // Will be set after creation
		cronService:       NewCronService(dbPool, nil),            // Will be set after creation
	}
}

// InitializeServices initializes dependent services with the function service reference
func (fs *FunctionService) InitializeServices() {
	// Set the function service reference in the trigger service
	fs.triggerService = NewFunctionTriggerService(fs.dbPool, fs)

	// Set the function service reference in the cron service
	fs.cronService = NewCronService(fs.dbPool, fs)
}

// GetFunctionEnvironment returns the environment variables for a function including its secrets
func (fs *FunctionService) GetFunctionEnvironment(functionID uuid.UUID) (map[string]string, error) {
	// Get all secrets for this function
	secrets, err := fs.secretManager.GetFunctionSecretsForFunction(functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get function secrets: %v", err)
	}

	// In a real implementation, you might also include other environment variables
	// like database connection strings, etc.

	return secrets, nil
}

// CreateFunctionWithSecrets creates a function with initial secrets
func (fs *FunctionService) CreateFunctionWithSecrets(functionData map[string]interface{}, secrets map[string]string, ownerID uuid.UUID) error {
	// This would be implemented to create a function and its associated secrets
	// in a real implementation
	return nil
}

// ExecuteFunction executes a function with its secrets and records metrics
func (fs *FunctionService) ExecuteFunction(functionID uuid.UUID, args map[string]interface{}) (interface{}, error) {
	startTime := time.Now()

	// Get the active version of the function
	activeVersion, err := fs.versionManager.GetActiveVersion(functionID)
	if err != nil {
		// Record the error in monitoring
		fs.monitoringService.RecordFunctionExecution(functionID, "unknown", time.Since(startTime), "error", err, args, nil)
		return nil, fmt.Errorf("failed to get active version: %v", err)
	}

	// Get the environment for the function (including secrets)
	env, err := fs.GetFunctionEnvironment(functionID)
	if err != nil {
		// Record the error in monitoring
		fs.monitoringService.RecordFunctionExecution(functionID, activeVersion.Version, time.Since(startTime), "error", err, args, nil)
		return nil, fmt.Errorf("failed to get function environment: %v", err)
	}

	// Execute the function with the environment
	result, err := executeFunctionCode(activeVersion.Content, args, env)

	// Record execution metrics
	executionTime := time.Since(startTime)
	status := "success"
	if err != nil {
		status = "error"
	}

	// Record metrics for monitoring
	fs.monitoringService.RecordFunctionExecution(functionID, activeVersion.Version, executionTime, status, err, args, result)

	if err != nil {
		return nil, fmt.Errorf("failed to execute function: %v", err)
	}

	return result, nil
}

// executeFunctionCode is a placeholder for the actual function execution logic
func executeFunctionCode(code string, args map[string]interface{}, env map[string]string) (interface{}, error) {
	// This is a placeholder implementation
	// In a real system, this would execute the function code in a secure sandbox
	// environment with the provided arguments and environment variables
	return nil, nil
}

// ValidateSecretAccess validates if a user can access secrets for a specific function
func (fs *FunctionService) ValidateSecretAccess(userID, functionID uuid.UUID) (bool, error) {
	// Check if the user is the owner of the function
	query := `
		SELECT COUNT(*) 
		FROM edge_functions 
		WHERE id = $1 AND owner_id = $2
	`

	var count int
	err := fs.dbPool.QueryRow(context.Background(), query, functionID, userID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to validate secret access: %v", err)
	}

	return count > 0, nil
}

// GetFunctionMonitoringService returns the monitoring service
func (fs *FunctionService) GetFunctionMonitoringService() *FunctionMonitoringService {
	return fs.monitoringService
}

// GetFunctionTriggerService returns the trigger service
func (fs *FunctionService) GetFunctionTriggerService() *FunctionTriggerService {
	return fs.triggerService
}

// GetCronService returns the cron service
func (fs *FunctionService) GetCronService() *CronService {
	return fs.cronService
}

// Methods for the FunctionsService to maintain compatibility with the existing handler

// CreateFunction creates a new function
func (fns *FunctionsService) CreateFunction(name, slug, content, language, description string, ownerID uuid.UUID) (interface{}, error) {
	// This is a placeholder implementation
	// In a real implementation, this would create the function in the database
	return map[string]interface{}{
		"id":          uuid.New(),
		"name":        name,
		"slug":        slug,
		"language":    language,
		"description": description,
		"created_at":  time.Now(),
	}, nil
}

// GetFunction retrieves a function by slug
func (fns *FunctionsService) GetFunction(slug string) (interface{}, error) {
	// This is a placeholder implementation
	return map[string]interface{}{
		"id":          uuid.New(),
		"slug":        slug,
		"name":        "Sample Function",
		"language":    "javascript",
		"description": "A sample function",
		"created_at":  time.Now(),
	}, nil
}

// UpdateFunction updates an existing function
func (fns *FunctionsService) UpdateFunction(slug, content, description string, enabled bool) error {
	// This is a placeholder implementation
	return nil
}

// DeleteFunction deletes a function
func (fns *FunctionsService) DeleteFunction(slug string) error {
	// This is a placeholder implementation
	return nil
}

// ListFunctions lists functions for a user
func (fns *FunctionsService) ListFunctions(userID uuid.UUID) ([]interface{}, error) {
	// This is a placeholder implementation
	return []interface{}{
		map[string]interface{}{
			"id":          uuid.New(),
			"slug":        "hello-world",
			"name":        "Hello World",
			"language":    "javascript",
			"description": "A simple hello world function",
			"created_at":  time.Now(),
		},
	}, nil
}

// ExecuteFunction executes a function with the provided request
func (fns *FunctionsService) ExecuteFunction(req FunctionExecutionRequest) (FunctionExecutionResult, error) {
	// This is a placeholder implementation
	return FunctionExecutionResult{
		StatusCode: 200,
		Headers:    map[string]string{"content-type": "application/json"},
		Body:       map[string]interface{}{"message": "Function executed successfully", "function": req.FunctionSlug},
	}, nil
}
