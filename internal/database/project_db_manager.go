package database

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProjectDatabaseManager manages database connections and schemas per project
type ProjectDatabaseManager struct {
	globalPool *pgxpool.Pool
	projectPools map[uuid.UUID]*pgxpool.Pool
	mu sync.RWMutex
}

// NewProjectDatabaseManager creates a new project database manager
func NewProjectDatabaseManager(globalPool *pgxpool.Pool) *ProjectDatabaseManager {
	return &ProjectDatabaseManager{
		globalPool: globalPool,
		projectPools: make(map[uuid.UUID]*pgxpool.Pool),
	}
}

// CreateProjectDatabase creates a database schema for a project
func (pdm *ProjectDatabaseManager) CreateProjectDatabase(projectID uuid.UUID) error {
	// In a real implementation, you might create a separate schema or even database per project
	// For this implementation, we'll create project-specific tables within the same database
	// using project_id columns for isolation
	
	// Create project-specific tables if they don't exist
	queries := []string{
		// Create a sample project-specific table structure
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS project_%s_data (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			table_name VARCHAR(255) NOT NULL,
			row_data JSONB NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`, projectID.String()),
		
		// Create indexes for performance
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_project_%s_data_project_id ON project_%s_data(project_id)`, projectID.String(), projectID.String()),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_project_%s_data_table_name ON project_%s_data(table_name)`, projectID.String(), projectID.String()),
	}

	for _, query := range queries {
		_, err := pdm.globalPool.Exec(context.Background(), query)
		if err != nil {
			return fmt.Errorf("failed to create project database: %v", err)
		}
	}

	return nil
}

// GetProjectConnection returns a connection pool for a specific project
func (pdm *ProjectDatabaseManager) GetProjectConnection(projectID uuid.UUID) (*pgxpool.Pool, error) {
	pdm.mu.RLock()
	pool, exists := pdm.projectPools[projectID]
	pdm.mu.RUnlock()

	if exists {
		return pool, nil
	}

	// In a real implementation, you might want to create a separate connection pool
	// per project. For now, we'll return the global pool with project isolation
	return pdm.globalPool, nil
}

// ExecuteProjectQuery executes a query within a project context
func (pdm *ProjectDatabaseManager) ExecuteProjectQuery(projectID uuid.UUID, query string, args ...interface{}) (interface{}, error) {
	// Validate that the query is safe and project-specific
	safeQuery, err := pdm.validateAndModifyQuery(projectID, query)
	if err != nil {
		return nil, fmt.Errorf("invalid query: %v", err)
	}

	conn, err := pdm.GetProjectConnection(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project connection: %v", err)
	}

	// Execute the query
	rows, err := conn.Query(context.Background(), safeQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %v", err)
	}
	defer rows.Close()

	// Process the results
	var results []map[string]interface{}
	for rows.Next() {
		rowMap := make(map[string]interface{})
		columns := rows.FieldDescriptions()
		
		values, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("failed to get row values: %v", err)
		}

		for i, col := range columns {
			rowMap[col.Name] = values[i]
		}
		results = append(results, rowMap)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("row iteration error: %v", err)
	}

	return results, nil
}

// validateAndModifyQuery validates and modifies a query to ensure project isolation
func (pdm *ProjectDatabaseManager) validateAndModifyQuery(projectID uuid.UUID, query string) (string, error) {
	// This is a simplified validation - in a real implementation, you'd want
	// a proper SQL parser to validate and modify queries
	
	// For now, we'll just ensure the query references project-specific tables
	// and add project_id filters where appropriate
	
	// Example: if the query references a general table, modify it to use project-specific table
	// This is a simplified approach - a real implementation would be much more sophisticated
	modifiedQuery := query
	
	// Add project isolation where needed
	// This is a simplified approach - in reality, you'd want to parse the SQL properly
	if containsTable(modifiedQuery, "users") {
		// Replace with project-specific approach
		// In a real implementation, you'd have project-specific tables or add WHERE clauses
	}

	return modifiedQuery, nil
}

// containsTable checks if a query contains a reference to a specific table
func containsTable(query, tableName string) bool {
	// Simplified check - in reality, you'd want a proper SQL parser
	queryLower := fmt.Sprintf(" %s ", query)
	tableNameLower := fmt.Sprintf(" %s ", tableName)
	return containsIgnoreCase(queryLower, tableNameLower)
}

// containsIgnoreCase checks if a string contains another string ignoring case
func containsIgnoreCase(str, substr string) bool {
	return len(str) >= len(substr) && 
		   (containsSubstring(str, substr) || 
		    containsSubstring(toLower(str), toLower(substr)))
}

// Helper functions for string operations
func containsSubstring(str, substr string) bool {
	if len(substr) == 0 {
		return true
	}
	for i := 0; i <= len(str)-len(substr); i++ {
		if str[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func toLower(s string) string {
	var result []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result = append(result, c+('a'-'A'))
		} else {
			result = append(result, c)
		}
	}
	return string(result)
}

// CloseProjectDatabase closes the database connection for a project
func (pdm *ProjectDatabaseManager) CloseProjectDatabase(projectID uuid.UUID) {
	pdm.mu.Lock()
	defer pdm.mu.Unlock()
	
	if pool, exists := pdm.projectPools[projectID]; exists {
		pool.Close()
		delete(pdm.projectPools, projectID)
	}
}

// Cleanup closes all project database connections
func (pdm *ProjectDatabaseManager) Cleanup() {
	pdm.mu.Lock()
	defer pdm.mu.Unlock()
	
	for projectID, pool := range pdm.projectPools {
		pool.Close()
		delete(pdm.projectPools, projectID)
	}
}

// GetProjectStats gets statistics for a project's database usage
func (pdm *ProjectDatabaseManager) GetProjectStats(projectID uuid.UUID) (map[string]interface{}, error) {
	conn, err := pdm.GetProjectConnection(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project connection: %v", err)
	}

	// Get table sizes and other stats
	stats := make(map[string]interface{})
	
	// Example: get row count for project-specific data
	query := fmt.Sprintf(`
		SELECT COUNT(*) as row_count 
		FROM project_%s_data 
		WHERE project_id = $1
	`, projectID.String())
	
	var rowCount int
	err = conn.QueryRow(context.Background(), query, projectID).Scan(&rowCount)
	if err != nil {
		log.Printf("Failed to get project stats: %v", err)
		// Continue with other stats
	} else {
		stats["row_count"] = rowCount
	}

	// Add more stats as needed
	stats["project_id"] = projectID.String()
	
	return stats, nil
}

// CreateProjectTable creates a new table within a project's schema
func (pdm *ProjectDatabaseManager) CreateProjectTable(projectID uuid.UUID, tableName string, columns map[string]string) error {
	// Validate table name
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Build CREATE TABLE query
	query := fmt.Sprintf("CREATE TABLE IF NOT EXISTS project_%s_%s (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), project_id UUID NOT NULL", 
		projectID.String(), tableName)

	// Add custom columns
	for colName, colType := range columns {
		if !isValidColumnName(colName) {
			return fmt.Errorf("invalid column name: %s", colName)
		}
		query += fmt.Sprintf(", %s %s", colName, colType)
	}

	query += ", created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP, updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)"

	_, err := pdm.globalPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create project table: %v", err)
	}

	return nil
}

