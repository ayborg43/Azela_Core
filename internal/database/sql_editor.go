package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SQLEditor provides SQL execution and management capabilities
type SQLEditor struct {
	dbPool *pgxpool.Pool
}

// NewSQLEditor creates a new SQL editor instance
func NewSQLEditor() *SQLEditor {
	return &SQLEditor{
		dbPool: DB, // Using the global database connection pool
	}
}

// ExecuteProjectQuery executes a SQL query within a project context
func (se *SQLEditor) ExecuteProjectQuery(query string, projectID string) (*QueryResult, error) {
	// For now, we'll implement a simple approach where we ensure the query
	// includes project isolation. In a real implementation, you'd want to
	// use separate schemas or databases per project.

	// Validate the query to prevent dangerous operations
	query = strings.TrimSpace(query)
	lowerQuery := strings.ToLower(query)

	if !isValidQueryType(lowerQuery) {
		return nil, fmt.Errorf("only SELECT queries are allowed in this context")
	}

	// In a real implementation, we'd modify the query to include project isolation
	// For example, adding WHERE clauses to filter by project_id
	// This is a simplified approach - in a production system, you'd want to
	// implement proper query parsing and rewriting

	// For now, we'll just execute the query as is, but in a real implementation
	// you'd want to parse the query and add project_id filters where appropriate
	rows, err := se.dbPool.Query(context.Background(), query)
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

// ExecuteProjectQueryWithIsolation executes a SQL query with project isolation
func (se *SQLEditor) ExecuteProjectQueryWithIsolation(query string, projectID string) (*QueryResult, error) {
	// Create a project-aware database instance
	pdb := NewProjectAwareDB()

	// Parse the project ID
	parsedProjectID, err := uuid.Parse(projectID)
	if err != nil {
		return nil, fmt.Errorf("invalid project ID: %v", err)
	}

	// Execute the query with project isolation
	return pdb.ExecuteProjectQuery(query, parsedProjectID)
}

// ExecuteQuery executes a SQL query and returns the result
func (se *SQLEditor) ExecuteQuery(query string) (*QueryResult, error) {
	// Validate the query to prevent dangerous operations in a real implementation
	// For now, we'll just execute SELECT statements for safety
	query = strings.TrimSpace(query)
	lowerQuery := strings.ToLower(query)
	
	if !isValidQueryType(lowerQuery) {
		return nil, fmt.Errorf("only SELECT queries are allowed in this context")
	}

	rows, err := se.dbPool.Query(context.Background(), query)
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

// isValidQueryType checks if the query is of an allowed type
func isValidQueryType(query string) bool {
	// Only allow SELECT statements for now
	// In a real implementation, you might want to allow more types
	// but with proper validation and security measures
	return strings.HasPrefix(query, "select") ||
		   strings.HasPrefix(query, "with") ||
		   strings.HasPrefix(query, "show") ||
		   strings.HasPrefix(query, "describe") ||
		   strings.HasPrefix(query, "explain")
}

// GetTableSchema returns the schema information for a table
func (se *SQLEditor) GetTableSchema(tableName string) (map[string]interface{}, error) {
	query := `
		SELECT 
			column_name,
			data_type,
			is_nullable,
			column_default,
			udt_name
		FROM information_schema.columns 
		WHERE table_name = $1
		ORDER BY ordinal_position;
	`
	
	rows, err := se.dbPool.Query(context.Background(), query, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schema := make(map[string]interface{})
	var columns []map[string]interface{}
	
	for rows.Next() {
		var colName, dataType, isNullable, colDefault, udtName string
		if err := rows.Scan(&colName, &dataType, &isNullable, &colDefault, &udtName); err != nil {
			return nil, err
		}
		
		column := map[string]interface{}{
			"name":         colName,
			"type":         dataType,
			"nullable":     isNullable == "YES",
			"default":      colDefault,
			"udt_name":     udtName,
		}
		columns = append(columns, column)
	}
	
	schema["table_name"] = tableName
	schema["columns"] = columns
	
	return schema, nil
}

// GetTables returns a list of all tables in the database
func (se *SQLEditor) GetTables() ([]string, error) {
	query := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		AND table_type = 'BASE TABLE'
		ORDER BY table_name;
	`
	
	rows, err := se.dbPool.Query(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, err
		}
		tables = append(tables, tableName)
	}
	
	return tables, nil
}

// GetAutocompleteSuggestions provides autocomplete suggestions for SQL queries
func (se *SQLEditor) GetAutocompleteSuggestions(partialQuery string) ([]string, error) {
	// This is a simplified implementation
	// In a real implementation, you would have more sophisticated parsing
	// and context-aware suggestions
	
	var suggestions []string
	
	// If the partial query starts with SELECT, suggest common SQL keywords
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(partialQuery)), "select") {
		suggestions = append(suggestions, "SELECT", "FROM", "WHERE", "ORDER BY", "GROUP BY", "HAVING", "LIMIT", "JOIN", "INNER JOIN", "LEFT JOIN", "RIGHT JOIN", "FULL JOIN")
	}
	
	// Add table names to suggestions
	tables, err := se.GetTables()
	if err == nil {
		for _, table := range tables {
			// Only suggest tables if the partial query might be looking for a table
			if strings.Contains(strings.ToLower(partialQuery), "from") || strings.Contains(strings.ToLower(partialQuery), "join") {
				suggestions = append(suggestions, table)
			}
		}
	}
	
	// Add common SQL keywords
	commonKeywords := []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER", "FROM", "WHERE", "ORDER BY", "GROUP BY", "HAVING", "LIMIT", "JOIN", "INNER JOIN", "LEFT JOIN", "RIGHT JOIN", "FULL JOIN", "UNION", "UNION ALL", "EXCEPT", "INTERSECT", "AS", "AND", "OR", "NOT", "IN", "EXISTS", "BETWEEN", "LIKE", "IS NULL", "IS NOT NULL"}
	
	for _, keyword := range commonKeywords {
		if strings.HasPrefix(strings.ToUpper(keyword), strings.ToUpper(strings.TrimSpace(partialQuery))) {
			suggestions = append(suggestions, keyword)
		}
	}
	
	return suggestions, nil
}