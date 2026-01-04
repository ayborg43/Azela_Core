package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QueryResult represents the result of a SQL query
type QueryResult struct {
	Columns  []string      `json:"columns"`
	Rows     []interface{} `json:"rows"`
	RowCount int           `json:"row_count"`
	Error    string        `json:"error,omitempty"`
}

// ProjectAwareDB provides database operations with project isolation
type ProjectAwareDB struct {
	dbPool *pgxpool.Pool
}

// NewProjectAwareDB creates a new project-aware database instance
func NewProjectAwareDB() *ProjectAwareDB {
	return &ProjectAwareDB{
		dbPool: DB, // Using the global database connection pool
	}
}

// ExecuteProjectQuery executes a SQL query with project isolation
func (pdb *ProjectAwareDB) ExecuteProjectQuery(query string, projectID uuid.UUID) (*QueryResult, error) {
	// Parse and rewrite the query to include project isolation
	modifiedQuery, err := pdb.rewriteQueryWithProjectIsolation(query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to rewrite query with project isolation: %v", err)
	}

	rows, err := pdb.dbPool.Query(context.Background(), modifiedQuery)
	if err != nil {
		return &QueryResult{
			Error: err.Error(),
		}, nil
	}
	defer rows.Close()

	// Get column names
	columnNames := make([]string, 0)
	for _, field := range rows.FieldDescriptions() {
		columnNames = append(columnNames, field.Name)
	}

	// Collect rows
	var resultRows []interface{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return &QueryResult{
				Error: err.Error(),
			}, nil
		}
		resultRows = append(resultRows, values)
	}

	if err = rows.Err(); err != nil {
		return &QueryResult{
			Error: err.Error(),
		}, nil
	}

	return &QueryResult{
		Columns:  columnNames,
		Rows:     resultRows,
		RowCount: len(resultRows),
	}, nil
}

// rewriteQueryWithProjectIsolation modifies a query to include project isolation
func (pdb *ProjectAwareDB) rewriteQueryWithProjectIsolation(query string, projectID uuid.UUID) (string, error) {
	query = strings.TrimSpace(query)
	lowerQuery := strings.ToLower(query)

	// Only allow SELECT statements for now
	if !strings.HasPrefix(lowerQuery, "select") {
		return "", fmt.Errorf("only SELECT queries are allowed in project context")
	}

	// For SELECT queries, we need to add WHERE clauses to filter by project_id
	// This is a simplified implementation - in a real system you'd want more sophisticated query parsing
	modifiedQuery := pdb.addProjectFilter(query, projectID.String())

	return modifiedQuery, nil
}

// addProjectFilter adds project_id filters to a query
func (pdb *ProjectAwareDB) addProjectFilter(query, projectID string) string {
	// This is a simplified implementation
	// In a real implementation, you'd want to properly parse the SQL query
	// and add WHERE clauses appropriately

	// For now, we'll just add a basic project filter
	// This assumes that tables that need project isolation have a project_id column
	// A real implementation would use an SQL parser to properly modify the query

	// Example: "SELECT * FROM users" becomes "SELECT * FROM users WHERE project_id = 'project-id'"
	// But we need to be careful not to add duplicate WHERE clauses

	// Find the table name in the query
	// This is a simplified approach - a real implementation would use an SQL parser
	queryUpper := strings.ToUpper(query)
	fromIndex := strings.Index(queryUpper, " FROM ")
	if fromIndex == -1 {
		return query // Can't determine table, return original
	}

	// Basic approach: if there's no WHERE clause, add one
	if !strings.Contains(queryUpper, " WHERE ") {
		// Add WHERE clause with project filter
		whereClause := fmt.Sprintf(" WHERE project_id = '%s'", projectID)
		return query[:fromIndex+5] + query[fromIndex+5:] + whereClause
	}

	// If there's already a WHERE clause, append to it with AND
	// This is a simplified approach - a real implementation would be more sophisticated
	whereIndex := strings.Index(queryUpper, " WHERE ")
	if whereIndex != -1 {
		andClause := fmt.Sprintf(" AND project_id = '%s'", projectID)

		// Append the project filter after the existing WHERE clause
		return query + andClause
	}

	return query
}

// InsertProjectRow inserts a new row with project_id
func (pdb *ProjectAwareDB) InsertProjectRow(tableName string, data map[string]interface{}, projectID uuid.UUID) error {
	// Validate table name
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Prepare columns and values
	columns := make([]string, 0, len(data)+1) // +1 for project_id
	values := make([]string, 0, len(data)+1)
	valueArgs := make([]interface{}, 0, len(data)+1)
	argIndex := 1

	// Add user-provided data
	for col, val := range data {
		if isValidColumnName(col) {
			columns = append(columns, col)
			values = append(values, fmt.Sprintf("$%d", argIndex))
			valueArgs = append(valueArgs, val)
			argIndex++
		}
	}

	// Add project_id
	columns = append(columns, "project_id")
	values = append(values, fmt.Sprintf("$%d", argIndex))
	valueArgs = append(valueArgs, projectID)

	// Construct query
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", 
		tableName, 
		strings.Join(columns, ", "), 
		strings.Join(values, ", "))

	_, err := pdb.dbPool.Exec(context.Background(), query, valueArgs...)
	if err != nil {
		return fmt.Errorf("failed to insert row: %v", err)
	}

	return nil
}

// UpdateProjectRow updates a row with project isolation
func (pdb *ProjectAwareDB) UpdateProjectRow(tableName string, rowID string, data map[string]interface{}, projectID uuid.UUID) error {
	// Validate table name
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Prepare SET clause
	setParts := make([]string, 0, len(data))
	valueArgs := make([]interface{}, 0, len(data)+2) // +2 for project_id and rowID
	argIndex := 1

	for col, val := range data {
		if isValidColumnName(col) {
			setParts = append(setParts, fmt.Sprintf("%s = $%d", col, argIndex))
			valueArgs = append(valueArgs, val)
			argIndex++
		}
	}

	if len(setParts) == 0 {
		return fmt.Errorf("no valid columns to update")
	}

	// Add project_id and rowID to args
	valueArgs = append(valueArgs, projectID, rowID)

	// Construct query with project isolation
	query := fmt.Sprintf("UPDATE %s SET %s WHERE id = $%d AND project_id = $%d",
		tableName,
		strings.Join(setParts, ", "),
		argIndex, // position of rowID
		argIndex+1) // position of projectID

	_, err := pdb.dbPool.Exec(context.Background(), query, valueArgs...)
	if err != nil {
		return fmt.Errorf("failed to update row: %v", err)
	}

	return nil
}

// DeleteProjectRow deletes a row with project isolation
func (pdb *ProjectAwareDB) DeleteProjectRow(tableName string, rowID string, projectID uuid.UUID) error {
	// Validate table name
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Construct query with project isolation
	query := fmt.Sprintf("DELETE FROM %s WHERE id = $1 AND project_id = $2", tableName)

	commandTag, err := pdb.dbPool.Exec(context.Background(), query, rowID, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete row: %v", err)
	}

	if commandTag.RowsAffected() == 0 {
		return fmt.Errorf("no rows were deleted - row may not exist or not belong to project")
	}

	return nil
}

// isValidTableName checks if a table name is valid
func isValidTableName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// isValidColumnName checks if a column name is valid
func isValidColumnName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// QueryResult is defined in the main sql_editor.go file
// This file uses the same QueryResult type from the database package