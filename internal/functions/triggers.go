package functions

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TriggerType defines the type of database change that triggers a function
type TriggerType string

const (
	TriggerInsert   TriggerType = "INSERT"
	TriggerUpdate   TriggerType = "UPDATE"
	TriggerDelete   TriggerType = "DELETE"
	TriggerTruncate TriggerType = "TRUNCATE"
)

// FunctionTrigger represents a database trigger that calls a function
type FunctionTrigger struct {
	ID              uuid.UUID   `json:"id"`
	FunctionID      uuid.UUID   `json:"function_id"`
	FunctionName    string      `json:"function_name"`
	TableName       string      `json:"table_name"`
	TriggerType     TriggerType `json:"trigger_type"`
	Enabled         bool        `json:"enabled"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	Description     string      `json:"description"`
	TriggerFunction string      `json:"trigger_function"` // The actual PostgreSQL function name
}

// TriggerPayload represents the payload sent to the function when a trigger fires
type TriggerPayload struct {
	Operation string      `json:"operation"` // INSERT, UPDATE, DELETE, TRUNCATE
	Table     string      `json:"table"`
	Old       interface{} `json:"old,omitempty"` // For UPDATE/DELETE operations
	New       interface{} `json:"new,omitempty"` // For INSERT/UPDATE operations
	Timestamp time.Time   `json:"timestamp"`
}

// FunctionTriggerService handles database change triggers for functions
type FunctionTriggerService struct {
	dbPool           *pgxpool.Pool
	functionsService *FunctionService
}

// NewFunctionTriggerService creates a new function trigger service
func NewFunctionTriggerService(dbPool *pgxpool.Pool, functionsService *FunctionService) *FunctionTriggerService {
	return &FunctionTriggerService{
		dbPool:           dbPool,
		functionsService: functionsService,
	}
}

// CreateFunctionTrigger creates a new database trigger that calls a function
func (fts *FunctionTriggerService) CreateFunctionTrigger(functionID uuid.UUID, tableName string, triggerType TriggerType, description string) (*FunctionTrigger, error) {
	triggerID := uuid.New()

	// Validate that the function exists
	functionExists, err := fts.validateFunctionExists(functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate function: %v", err)
	}
	if !functionExists {
		return nil, fmt.Errorf("function with ID %s does not exist", functionID.String())
	}

	// Validate table exists
	tableExists, err := fts.validateTableExists(tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to validate table: %v", err)
	}
	if !tableExists {
		return nil, fmt.Errorf("table %s does not exist", tableName)
	}

	// Generate a unique trigger function name
	triggerFunctionName := fmt.Sprintf("trigger_func_%s_%s_%s",
		tableName, strings.ToLower(string(triggerType)), triggerID.String()[:8])

	// Create the trigger function in PostgreSQL
	err = fts.createTriggerFunction(triggerFunctionName)
	if err != nil {
		return nil, fmt.Errorf("failed to create trigger function: %v", err)
	}

	// Create the actual trigger in PostgreSQL
	triggerName := fmt.Sprintf("trigger_%s_%s_%s",
		tableName, strings.ToLower(string(triggerType)), triggerID.String()[:8])

	err = fts.createPostgreSQLTrigger(triggerName, tableName, triggerType, triggerFunctionName)
	if err != nil {
		// Rollback the trigger function creation if trigger creation fails
		fts.dropTriggerFunction(triggerFunctionName)
		return nil, fmt.Errorf("failed to create PostgreSQL trigger: %v", err)
	}

	// Get function name
	functionName, err := fts.getFunctionName(functionID)
	if err != nil {
		// This shouldn't happen since we validated the function exists
		log.Printf("Warning: failed to get function name: %v", err)
		functionName = functionID.String() // Use ID as fallback
	}

	// Insert trigger record into our database
	query := `
		INSERT INTO function_triggers (
			id, function_id, function_name, table_name, trigger_type, 
			enabled, trigger_function, description
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, function_id, function_name, table_name, trigger_type, 
		          enabled, created_at, updated_at, description, trigger_function
	`

	var trigger FunctionTrigger
	err = fts.dbPool.QueryRow(context.Background(), query,
		triggerID, functionID, functionName, tableName, triggerType,
		true, triggerFunctionName, description).Scan(
		&trigger.ID, &trigger.FunctionID, &trigger.FunctionName,
		&trigger.TableName, &trigger.TriggerType, &trigger.Enabled,
		&trigger.CreatedAt, &trigger.UpdatedAt, &trigger.Description,
		&trigger.TriggerFunction,
	)
	if err != nil {
		// Rollback the PostgreSQL trigger and function
		fts.dropPostgreSQLTrigger(triggerName, tableName)
		fts.dropTriggerFunction(triggerFunctionName)
		return nil, fmt.Errorf("failed to insert trigger record: %v", err)
	}

	return &trigger, nil
}

// DeleteFunctionTrigger removes a database trigger
func (fts *FunctionTriggerService) DeleteFunctionTrigger(triggerID uuid.UUID) error {
	// Get the trigger details first
	trigger, err := fts.GetFunctionTrigger(triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %v", err)
	}

	// Remove from our database
	deleteQuery := `DELETE FROM function_triggers WHERE id = $1`
	_, err = fts.dbPool.Exec(context.Background(), deleteQuery, triggerID)
	if err != nil {
		return fmt.Errorf("failed to delete trigger record: %v", err)
	}

	// Drop the PostgreSQL trigger and function
	tableName := trigger.TableName
	triggerName := fts.extractTriggerName(trigger.TriggerFunction) // We'll implement this method

	fts.dropPostgreSQLTrigger(triggerName, tableName)
	fts.dropTriggerFunction(trigger.TriggerFunction)

	return nil
}

// GetFunctionTrigger retrieves a specific function trigger
func (fts *FunctionTriggerService) GetFunctionTrigger(triggerID uuid.UUID) (*FunctionTrigger, error) {
	query := `
		SELECT id, function_id, function_name, table_name, trigger_type, 
		       enabled, created_at, updated_at, description, trigger_function
		FROM function_triggers
		WHERE id = $1
	`

	var trigger FunctionTrigger
	err := fts.dbPool.QueryRow(context.Background(), query, triggerID).Scan(
		&trigger.ID, &trigger.FunctionID, &trigger.FunctionName,
		&trigger.TableName, &trigger.TriggerType, &trigger.Enabled,
		&trigger.CreatedAt, &trigger.UpdatedAt, &trigger.Description,
		&trigger.TriggerFunction,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("function trigger not found")
		}
		return nil, fmt.Errorf("failed to get function trigger: %v", err)
	}

	return &trigger, nil
}

// GetFunctionTriggersByFunction retrieves all triggers for a specific function
func (fts *FunctionTriggerService) GetFunctionTriggersByFunction(functionID uuid.UUID) ([]*FunctionTrigger, error) {
	query := `
		SELECT id, function_id, function_name, table_name, trigger_type, 
		       enabled, created_at, updated_at, description, trigger_function
		FROM function_triggers
		WHERE function_id = $1
		ORDER BY created_at DESC
	`

	rows, err := fts.dbPool.Query(context.Background(), query, functionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query function triggers: %v", err)
	}
	defer rows.Close()

	var triggers []*FunctionTrigger
	for rows.Next() {
		var trigger FunctionTrigger
		err := rows.Scan(
			&trigger.ID, &trigger.FunctionID, &trigger.FunctionName,
			&trigger.TableName, &trigger.TriggerType, &trigger.Enabled,
			&trigger.CreatedAt, &trigger.UpdatedAt, &trigger.Description,
			&trigger.TriggerFunction,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function trigger: %v", err)
		}
		triggers = append(triggers, &trigger)
	}

	return triggers, nil
}

// GetFunctionTriggersByTable retrieves all triggers for a specific table
func (fts *FunctionTriggerService) GetFunctionTriggersByTable(tableName string) ([]*FunctionTrigger, error) {
	query := `
		SELECT id, function_id, function_name, table_name, trigger_type, 
		       enabled, created_at, updated_at, description, trigger_function
		FROM function_triggers
		WHERE table_name = $1
		ORDER BY created_at DESC
	`

	rows, err := fts.dbPool.Query(context.Background(), query, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to query function triggers: %v", err)
	}
	defer rows.Close()

	var triggers []*FunctionTrigger
	for rows.Next() {
		var trigger FunctionTrigger
		err := rows.Scan(
			&trigger.ID, &trigger.FunctionID, &trigger.FunctionName,
			&trigger.TableName, &trigger.TriggerType, &trigger.Enabled,
			&trigger.CreatedAt, &trigger.UpdatedAt, &trigger.Description,
			&trigger.TriggerFunction,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function trigger: %v", err)
		}
		triggers = append(triggers, &trigger)
	}

	return triggers, nil
}

// EnableTrigger enables a function trigger
func (fts *FunctionTriggerService) EnableTrigger(triggerID uuid.UUID) error {
	query := `UPDATE function_triggers SET enabled = true, updated_at = CURRENT_TIMESTAMP WHERE id = $1`
	_, err := fts.dbPool.Exec(context.Background(), query, triggerID)
	if err != nil {
		return fmt.Errorf("failed to enable trigger: %v", err)
	}
	return nil
}

// DisableTrigger disables a function trigger
func (fts *FunctionTriggerService) DisableTrigger(triggerID uuid.UUID) error {
	query := `UPDATE function_triggers SET enabled = false, updated_at = CURRENT_TIMESTAMP WHERE id = $1`
	_, err := fts.dbPool.Exec(context.Background(), query, triggerID)
	if err != nil {
		return fmt.Errorf("failed to disable trigger: %v", err)
	}
	return nil
}

// validateFunctionExists checks if a function exists
func (fts *FunctionTriggerService) validateFunctionExists(functionID uuid.UUID) (bool, error) {
	query := `SELECT COUNT(*) FROM edge_functions WHERE id = $1`

	var count int
	err := fts.dbPool.QueryRow(context.Background(), query, functionID).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// validateTableExists checks if a table exists in the database
func (fts *FunctionTriggerService) validateTableExists(tableName string) (bool, error) {
	query := `
		SELECT COUNT(*) 
		FROM information_schema.tables 
		WHERE table_name = $1 AND table_schema = 'public'
	`

	var count int
	err := fts.dbPool.QueryRow(context.Background(), query, tableName).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// getFunctionName gets the name of a function by ID
func (fts *FunctionTriggerService) getFunctionName(functionID uuid.UUID) (string, error) {
	query := `SELECT name FROM edge_functions WHERE id = $1`

	var name string
	err := fts.dbPool.QueryRow(context.Background(), query, functionID).Scan(&name)
	if err != nil {
		return "", err
	}

	return name, nil
}

// createTriggerFunction creates the PostgreSQL function that will be called by the trigger
func (fts *FunctionTriggerService) createTriggerFunction(triggerFunctionName string) error {
	triggerFunctionSQL := fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION %s()
		RETURNS TRIGGER AS $$
		DECLARE
			payload TEXT;
			function_name TEXT := 'db_trigger_webhook'; -- Default function to call
			result TEXT;
		BEGIN
			-- Build the payload based on the operation
			CASE TG_OP
				WHEN 'INSERT' THEN
					payload := '{"operation":"INSERT","table":"' || TG_TABLE_NAME || '","new":' || row_to_json(NEW)::text || ',"timestamp":"' || CURRENT_TIMESTAMP || '"}';
				WHEN 'UPDATE' THEN
					payload := '{"operation":"UPDATE","table":"' || TG_TABLE_NAME || '","old":' || row_to_json(OLD)::text || ',"new":' || row_to_json(NEW)::text || ',"timestamp":"' || CURRENT_TIMESTAMP || '"}';
				WHEN 'DELETE' THEN
					payload := '{"operation":"DELETE","table":"' || TG_TABLE_NAME || '","old":' || row_to_json(OLD)::text || ',"timestamp":"' || CURRENT_TIMESTAMP || '"}';
				WHEN 'TRUNCATE' THEN
					payload := '{"operation":"TRUNCATE","table":"' || TG_TABLE_NAME || '","timestamp":"' || CURRENT_TIMESTAMP || '"}';
				ELSE
					payload := '{"operation":"' || TG_OP || '","table":"' || TG_TABLE_NAME || '","timestamp":"' || CURRENT_TIMESTAMP || '"}';
			END CASE;
			
			-- In a real implementation, you would call the appropriate function here
			-- For now, we'll log the event
			RAISE LOG 'Database trigger fired for table %% with payload: %%', TG_TABLE_NAME, payload;
			
			-- You could potentially call a function here using dblink or similar
			-- This is a simplified implementation
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
	`, triggerFunctionName)

	_, err := fts.dbPool.Exec(context.Background(), triggerFunctionSQL)
	return err
}

// createPostgreSQLTrigger creates the actual PostgreSQL trigger
func (fts *FunctionTriggerService) createPostgreSQLTrigger(triggerName, tableName string, triggerType TriggerType, triggerFunctionName string) error {
	var event string
	switch triggerType {
	case TriggerInsert:
		event = "INSERT"
	case TriggerUpdate:
		event = "UPDATE"
	case TriggerDelete:
		event = "DELETE"
	case TriggerTruncate:
		event = "TRUNCATE"
	default:
		return fmt.Errorf("unsupported trigger type: %s", triggerType)
	}

	triggerSQL := fmt.Sprintf(`
		CREATE TRIGGER %s
		AFTER %s ON %s
		FOR EACH ROW
		EXECUTE FUNCTION %s();
	`, triggerName, event, tableName, triggerFunctionName)

	_, err := fts.dbPool.Exec(context.Background(), triggerSQL)
	return err
}

// dropPostgreSQLTrigger drops a PostgreSQL trigger
func (fts *FunctionTriggerService) dropPostgreSQLTrigger(triggerName, tableName string) {
	dropSQL := fmt.Sprintf("DROP TRIGGER IF EXISTS %s ON %s;", triggerName, tableName)
	_, err := fts.dbPool.Exec(context.Background(), dropSQL)
	if err != nil {
		log.Printf("Warning: failed to drop PostgreSQL trigger %s: %v", triggerName, err)
	}
}

// dropTriggerFunction drops a PostgreSQL trigger function
func (fts *FunctionTriggerService) dropTriggerFunction(triggerFunctionName string) {
	dropSQL := fmt.Sprintf("DROP FUNCTION IF EXISTS %s();", triggerFunctionName)
	_, err := fts.dbPool.Exec(context.Background(), dropSQL)
	if err != nil {
		log.Printf("Warning: failed to drop trigger function %s: %v", triggerFunctionName, err)
	}
}

// extractTriggerName extracts the trigger name from the trigger function name
func (fts *FunctionTriggerService) extractTriggerName(triggerFunctionName string) string {
	// This is a simplified implementation
	// In a real system, you'd have a better way to map function names to trigger names
	parts := strings.Split(triggerFunctionName, "_")
	if len(parts) >= 4 {
		return fmt.Sprintf("trigger_%s_%s_%s", parts[2], parts[3], parts[4][:8])
	}
	return "trigger_" + triggerFunctionName[:10]
}

// ExecuteTriggerFunction executes the function associated with a trigger
func (fts *FunctionTriggerService) ExecuteTriggerFunction(triggerID uuid.UUID, payload TriggerPayload) error {
	trigger, err := fts.GetFunctionTrigger(triggerID)
	if err != nil {
		return fmt.Errorf("failed to get trigger: %v", err)
	}

	if !trigger.Enabled {
		return fmt.Errorf("trigger is disabled")
	}

	// Execute the associated function with the payload
	result, err := fts.functionsService.ExecuteFunction(trigger.FunctionID, map[string]interface{}{
		"trigger": payload,
	})

	if err != nil {
		return fmt.Errorf("failed to execute function for trigger: %v", err)
	}

	log.Printf("Trigger function executed successfully. Result: %v", result)
	return nil
}

// HandleDatabaseChange handles a database change event and executes associated triggers
func (fts *FunctionTriggerService) HandleDatabaseChange(tableName string, operation TriggerType, oldData, newData interface{}) error {
	// Get all triggers for this table and operation type
	triggers, err := fts.GetFunctionTriggersByTable(tableName)
	if err != nil {
		return fmt.Errorf("failed to get triggers for table %s: %v", tableName, err)
	}

	// Create payload
	payload := TriggerPayload{
		Operation: string(operation),
		Table:     tableName,
		Timestamp: time.Now(),
	}

	if operation == TriggerUpdate || operation == TriggerDelete {
		payload.Old = oldData
	}

	if operation == TriggerInsert || operation == TriggerUpdate {
		payload.New = newData
	}

	// Execute all matching triggers
	for _, trigger := range triggers {
		if trigger.TriggerType == operation && trigger.Enabled {
			err := fts.ExecuteTriggerFunction(trigger.ID, payload)
			if err != nil {
				log.Printf("Error executing trigger function %s: %v", trigger.ID, err)
				// Continue with other triggers even if one fails
			}
		}
	}

	return nil
}

// ProcessRealtimeChanges processes real-time database changes from PostgreSQL notifications
func (fts *FunctionTriggerService) ProcessRealtimeChanges() error {
	// This would typically run in a goroutine to listen for PostgreSQL notifications
	// In a real implementation, you'd use pgx's notification listener
	// For this implementation, we'll just return nil
	return nil
}
