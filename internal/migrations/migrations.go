package migrations

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration represents a database migration
type Migration struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	UpSQL       string    `json:"up_sql"`
	DownSQL     string    `json:"down_sql"`
	AppliedAt   time.Time `json:"applied_at"`
}

// SchemaChange represents a schema change operation
type SchemaChange struct {
	Operation   string                 `json:"operation"` // create_table, alter_table, drop_table, etc.
	TableName   string                 `json:"table_name"`
	SQL         string                 `json:"sql"`
	Parameters  map[string]interface{} `json:"parameters"`
	Description string                 `json:"description"`
}

// MigrationManager handles database schema migrations
type MigrationManager struct {
	dbPool *pgxpool.Pool
}

// NewMigrationManager creates a new migration manager
func NewMigrationManager(dbPool *pgxpool.Pool) *MigrationManager {
	return &MigrationManager{
		dbPool: dbPool,
	}
}

// InitializeMigrationTable creates the schema_migrations table if it doesn't exist
func (m *MigrationManager) InitializeMigrationTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) UNIQUE NOT NULL,
			description TEXT,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
	`

	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %v", err)
	}

	return nil
}

// RunMigration executes a single migration
func (m *MigrationManager) RunMigration(migration Migration, direction string) error {
	// Validate migration name to prevent SQL injection
	if !isValidMigrationName(migration.Name) {
		return fmt.Errorf("invalid migration name: %s", migration.Name)
	}

	// Check if migration already exists (for up migrations)
	if direction == "up" {
		exists, err := m.migrationExists(migration.Name)
		if err != nil {
			return fmt.Errorf("failed to check if migration exists: %v", err)
		}
		if exists {
			return fmt.Errorf("migration %s already applied", migration.Name)
		}
	}

	// Execute the migration in a transaction
	tx, err := m.dbPool.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %v", err)
	}
	defer tx.Rollback(context.Background())

	var sql string
	if direction == "up" {
		sql = migration.UpSQL
	} else if direction == "down" {
		sql = migration.DownSQL
	} else {
		return fmt.Errorf("invalid direction: %s, must be 'up' or 'down'", direction)
	}

	// Execute the migration SQL
	_, err = tx.Exec(context.Background(), sql)
	if err != nil {
		return fmt.Errorf("failed to execute migration %s: %v", migration.Name, err)
	}

	// Record the migration in the schema_migrations table (for up migrations)
	if direction == "up" {
		_, err = tx.Exec(context.Background(),
			"INSERT INTO schema_migrations (name, description) VALUES ($1, $2)",
			migration.Name, migration.Description)
		if err != nil {
			return fmt.Errorf("failed to record migration: %v", err)
		}
	} else if direction == "down" {
		// Remove the migration record (for down migrations)
		_, err = tx.Exec(context.Background(),
			"DELETE FROM schema_migrations WHERE name = $1",
			migration.Name)
		if err != nil {
			return fmt.Errorf("failed to remove migration record: %v", err)
		}
	}

	// Commit the transaction
	if err = tx.Commit(context.Background()); err != nil {
		return fmt.Errorf("failed to commit migration: %v", err)
	}

	log.Printf("Migration %s %s successfully", migration.Name, direction)
	return nil
}

// RunMigrations executes all pending migrations
func (m *MigrationManager) RunMigrations(migrations []Migration) error {
	if err := m.InitializeMigrationTable(); err != nil {
		return fmt.Errorf("failed to initialize migration table: %v", err)
	}

	for _, migration := range migrations {
		exists, err := m.migrationExists(migration.Name)
		if err != nil {
			return fmt.Errorf("failed to check if migration exists: %v", err)
		}

		if !exists {
			if err := m.RunMigration(migration, "up"); err != nil {
				return fmt.Errorf("migration %s failed: %v", migration.Name, err)
			}
		} else {
			log.Printf("Migration %s already applied, skipping", migration.Name)
		}
	}

	return nil
}

// RollbackMigration rolls back a single migration
func (m *MigrationManager) RollbackMigration(migrationName string) error {
	if !isValidMigrationName(migrationName) {
		return fmt.Errorf("invalid migration name: %s", migrationName)
	}

	// Get the migration
	migration, err := m.GetMigration(migrationName)
	if err != nil {
		return fmt.Errorf("failed to get migration: %v", err)
	}

	// Check if migration exists in the schema_migrations table
	exists, err := m.migrationExists(migrationName)
	if err != nil {
		return fmt.Errorf("failed to check if migration exists: %v", err)
	}

	if !exists {
		return fmt.Errorf("migration %s not applied", migrationName)
	}

	// Run the migration in reverse
	return m.RunMigration(migration, "down")
}

// migrationExists checks if a migration has been applied
func (m *MigrationManager) migrationExists(name string) (bool, error) {
	var exists bool
	err := m.dbPool.QueryRow(context.Background(),
		"SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name = $1)",
		name).Scan(&exists)

	if err != nil {
		return false, err
	}

	return exists, nil
}

// GetMigration retrieves a specific migration
func (m *MigrationManager) GetMigration(name string) (Migration, error) {
	// This would typically come from a predefined list or a migrations directory
	// For now, we'll return an empty migration
	return Migration{}, fmt.Errorf("migration retrieval not implemented for dynamic migrations")
}

// GetAppliedMigrations returns all applied migrations
func (m *MigrationManager) GetAppliedMigrations() ([]Migration, error) {
	query := `
		SELECT id, name, description, applied_at
		FROM schema_migrations
		ORDER BY applied_at DESC
	`

	rows, err := m.dbPool.Query(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("failed to query applied migrations: %v", err)
	}
	defer rows.Close()

	var migrations []Migration
	for rows.Next() {
		var migration Migration
		err := rows.Scan(&migration.ID, &migration.Name, &migration.Description, &migration.AppliedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan migration: %v", err)
		}
		migrations = append(migrations, migration)
	}

	return migrations, nil
}

// CreateSchemaChange creates a schema change operation
func (m *MigrationManager) CreateSchemaChange(change SchemaChange) error {
	if !isValidTableName(change.TableName) {
		return fmt.Errorf("invalid table name: %s", change.TableName)
	}

	// Validate operation
	allowedOperations := map[string]bool{
		"create_table":     true,
		"alter_table":      true,
		"drop_table":       true,
		"add_column":       true,
		"drop_column":      true,
		"add_index":        true,
		"drop_index":       true,
		"add_constraint":   true,
		"drop_constraint":  true,
		"rename_table":     true,
		"rename_column":    true,
		"modify_column":    true,
		"truncate_table":   true,
		"create_function":  true,
		"drop_function":    true,
		"create_view":      true,
		"drop_view":        true,
		"create_type":      true,
		"drop_type":        true,
		"create_schema":    true,
		"drop_schema":      true,
	}

	if !allowedOperations[strings.ToLower(change.Operation)] {
		return fmt.Errorf("unsupported operation: %s", change.Operation)
	}

	// Execute the schema change
	_, err := m.dbPool.Exec(context.Background(), change.SQL)
	if err != nil {
		return fmt.Errorf("failed to execute schema change: %v", err)
	}

	log.Printf("Schema change executed: %s - %s", change.Operation, change.Description)
	return nil
}

// CreateTable creates a new table
func (m *MigrationManager) CreateTable(tableName string, columns map[string]string, constraints map[string]string) error {
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Validate column names and types
	for colName, colType := range columns {
		if !isValidColumnName(colName) {
			return fmt.Errorf("invalid column name: %s", colName)
		}
		if !isValidColumnType(colType) {
			return fmt.Errorf("invalid column type: %s", colType)
		}
	}

	// Build the CREATE TABLE query
	var columnDefs []string
	for colName, colType := range columns {
		def := fmt.Sprintf("%s %s", colName, colType)
		if constraint, exists := constraints[colName]; exists {
			def += " " + constraint
		}
		columnDefs = append(columnDefs, def)
	}

	query := fmt.Sprintf("CREATE TABLE %s (%s)", tableName, strings.Join(columnDefs, ", "))

	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create table %s: %v", tableName, err)
	}

	log.Printf("Table created: %s", tableName)
	return nil
}

// DropTable drops a table
func (m *MigrationManager) DropTable(tableName string, ifExists bool) error {
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	existsClause := ""
	if ifExists {
		existsClause = "IF EXISTS"
	}

	query := fmt.Sprintf("DROP TABLE %s %s", existsClause, tableName)
	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to drop table %s: %v", tableName, err)
	}

	log.Printf("Table dropped: %s", tableName)
	return nil
}

// AddColumn adds a column to a table
func (m *MigrationManager) AddColumn(tableName, columnName, columnType string, constraint string) error {
	if !isValidTableName(tableName) || !isValidColumnName(columnName) {
		return fmt.Errorf("invalid table or column name")
	}

	if !isValidColumnType(columnType) {
		return fmt.Errorf("invalid column type: %s", columnType)
	}

	query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tableName, columnName, columnType)
	if constraint != "" {
		query += " " + constraint
	}

	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to add column %s to table %s: %v", columnName, tableName, err)
	}

	log.Printf("Column added: %s to table %s", columnName, tableName)
	return nil
}

// DropColumn drops a column from a table
func (m *MigrationManager) DropColumn(tableName, columnName string, ifExists bool) error {
	if !isValidTableName(tableName) || !isValidColumnName(columnName) {
		return fmt.Errorf("invalid table or column name")
	}

	existsClause := ""
	if ifExists {
		existsClause = "IF EXISTS"
	}

	query := fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s %s", tableName, columnName, existsClause)
	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to drop column %s from table %s: %v", columnName, tableName, err)
	}

	log.Printf("Column dropped: %s from table %s", columnName, tableName)
	return nil
}

// RenameTable renames a table
func (m *MigrationManager) RenameTable(oldName, newName string) error {
	if !isValidTableName(oldName) || !isValidTableName(newName) {
		return fmt.Errorf("invalid table name")
	}

	query := fmt.Sprintf("ALTER TABLE %s RENAME TO %s", oldName, newName)
	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to rename table %s to %s: %v", oldName, newName, err)
	}

	log.Printf("Table renamed: %s to %s", oldName, newName)
	return nil
}

// AddIndex adds an index to a table
func (m *MigrationManager) AddIndex(tableName, indexName, column string, unique bool) error {
	if !isValidTableName(tableName) || !isValidIndexName(indexName) || !isValidColumnName(column) {
		return fmt.Errorf("invalid table, index, or column name")
	}

	uniqueClause := ""
	if unique {
		uniqueClause = "UNIQUE"
	}

	query := fmt.Sprintf("CREATE %s INDEX %s ON %s (%s)", uniqueClause, indexName, tableName, column)
	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create index %s on table %s: %v", indexName, tableName, err)
	}

	log.Printf("Index created: %s on table %s", indexName, tableName)
	return nil
}

// DropIndex drops an index
func (m *MigrationManager) DropIndex(indexName string, ifExists bool) error {
	if !isValidIndexName(indexName) {
		return fmt.Errorf("invalid index name: %s", indexName)
	}

	existsClause := ""
	if ifExists {
		existsClause = "IF EXISTS"
	}

	query := fmt.Sprintf("DROP INDEX %s %s", existsClause, indexName)
	_, err := m.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to drop index %s: %v", indexName, err)
	}

	log.Printf("Index dropped: %s", indexName)
	return nil
}

// isValidMigrationName validates migration name to prevent SQL injection
func isValidMigrationName(name string) bool {
	if len(name) == 0 || len(name) > 255 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}

	return true
}

// isValidTableName validates table name to prevent SQL injection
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

// isValidColumnName validates column name to prevent SQL injection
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

// isValidColumnType validates column type to prevent SQL injection
func isValidColumnType(colType string) bool {
	if len(colType) == 0 || len(colType) > 100 {
		return false
	}

	// Allow alphanumeric characters, spaces, parentheses, brackets, and common SQL type characters
	allowedPattern := regexp.MustCompile(`^[a-zA-Z0-9\s\(\)\[\],]+$`)
	return allowedPattern.MatchString(colType)
}

// isValidIndexName validates index name to prevent SQL injection
func isValidIndexName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}

	return true
}

// GenerateMigration generates a migration based on schema changes
func (m *MigrationManager) GenerateMigration(operation, tableName string, params map[string]interface{}) (*Migration, error) {
	if !isValidTableName(tableName) {
		return nil, fmt.Errorf("invalid table name: %s", tableName)
	}

	// Generate a unique migration name
	migrationName := fmt.Sprintf("%d_%s_%s", time.Now().Unix(), operation, tableName)

	var upSQL, downSQL string

	switch strings.ToLower(operation) {
	case "create_table":
		// Generate CREATE TABLE migration
		columns, ok := params["columns"].(map[string]string)
		if !ok {
			return nil, fmt.Errorf("columns parameter required for create_table operation")
		}
		constraints, _ := params["constraints"].(map[string]string)

		// Build the CREATE TABLE query
		var columnDefs []string
		for colName, colType := range columns {
			def := fmt.Sprintf("%s %s", colName, colType)
			if constraint, exists := constraints[colName]; exists {
				def += " " + constraint
			}
			columnDefs = append(columnDefs, def)
		}

		upSQL = fmt.Sprintf("CREATE TABLE %s (%s)", tableName, strings.Join(columnDefs, ", "))
		downSQL = fmt.Sprintf("DROP TABLE IF EXISTS %s", tableName)

	case "drop_table":
		upSQL = fmt.Sprintf("DROP TABLE %s", tableName)
		downSQL = fmt.Sprintf("/* Cannot automatically recreate dropped table: %s */", tableName)

	case "add_column":
		columnName, ok := params["column_name"].(string)
		if !ok {
			return nil, fmt.Errorf("column_name parameter required for add_column operation")
		}
		columnType, ok := params["column_type"].(string)
		if !ok {
			return nil, fmt.Errorf("column_type parameter required for add_column operation")
		}
		constraint, _ := params["constraint"].(string)

		upSQL = fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tableName, columnName, columnType)
		if constraint != "" {
			upSQL += " " + constraint
		}
		downSQL = fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", tableName, columnName)

	case "drop_column":
		columnName, ok := params["column_name"].(string)
		if !ok {
			return nil, fmt.Errorf("column_name parameter required for drop_column operation")
		}

		upSQL = fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", tableName, columnName)
		downSQL = fmt.Sprintf("/* Cannot automatically recreate dropped column: %s */", columnName)

	default:
		return nil, fmt.Errorf("unsupported operation: %s", operation)
	}

	migration := &Migration{
		Name:        migrationName,
		Description: fmt.Sprintf("%s operation on table %s", operation, tableName),
		UpSQL:       upSQL,
		DownSQL:     downSQL,
	}

	return migration, nil
}