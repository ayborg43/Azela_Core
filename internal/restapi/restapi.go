package restapi

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Table represents a database table
type Table struct {
	Name        string
	Columns     []Column
	PrimaryKey  string
	ForeignKeys []ForeignKey
}

// Column represents a database column
type Column struct {
	Name     string
	Type     string
	Nullable bool
	Default  *string
	IsArray  bool
}

// ForeignKey represents a foreign key relationship
type ForeignKey struct {
	ColumnName    string
	ReferencedTable string
	ReferencedColumn string
}

// RestAPIHandler handles auto-generated REST API requests
type RestAPIHandler struct {
	dbPool *pgxpool.Pool
	tables map[string]Table
}

// NewRestAPIHandler creates a new REST API handler
func NewRestAPIHandler(dbPool *pgxpool.Pool) *RestAPIHandler {
	handler := &RestAPIHandler{
		dbPool: dbPool,
		tables: make(map[string]Table),
	}
	
	// Discover tables on initialization
	if err := handler.discoverSchema(); err != nil {
		log.Printf("Warning: Failed to discover schema: %v", err)
	}
	
	return handler
}

// RegisterRoutes registers all auto-generated REST API routes
func (r *RestAPIHandler) RegisterRoutes(router *gin.Engine) {
	// GET /api/rest/:table - Get all records from a table
	router.GET("/api/rest/:table", r.getTableRecords)
	
	// GET /api/rest/:table/:id - Get a specific record
	router.GET("/api/rest/:table/:id", r.getRecord)
	
	// POST /api/rest/:table - Insert a new record
	router.POST("/api/rest/:table", r.insertRecord)
	
	// PUT /api/rest/:table/:id - Update a specific record
	router.PUT("/api/rest/:table/:id", r.updateRecord)
	
	// PATCH /api/rest/:table/:id - Partial update of a record
	router.PATCH("/api/rest/:table/:id", r.updateRecord)
	
	// DELETE /api/rest/:table/:id - Delete a specific record
	router.DELETE("/api/rest/:table/:id", r.deleteRecord)
	
	// GET /api/rest/:table/columns - Get table schema
	router.GET("/api/rest/:table/columns", r.getTableSchema)
}

// discoverSchema introspects the database to discover tables and their structure
func (r *RestAPIHandler) discoverSchema() error {
	// Query to get all user tables
	tablesQuery := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`
	
	rows, err := r.dbPool.Query(context.Background(), tablesQuery)
	if err != nil {
		return fmt.Errorf("failed to query tables: %v", err)
	}
	defer rows.Close()
	
	tableNames := []string{}
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return fmt.Errorf("failed to scan table name: %v", err)
		}
		tableNames = append(tableNames, tableName)
	}
	
	// Discover schema for each table
	for _, tableName := range tableNames {
		table, err := r.discoverTableSchema(tableName)
		if err != nil {
			log.Printf("Warning: Failed to discover schema for table %s: %v", tableName, err)
			continue
		}
		r.tables[tableName] = table
	}
	
	return nil
}

// discoverTableSchema discovers the schema for a specific table
func (r *RestAPIHandler) discoverTableSchema(tableName string) (Table, error) {
	table := Table{
		Name:        tableName,
		Columns:     []Column{},
		PrimaryKey:  "",
		ForeignKeys: []ForeignKey{},
	}
	
	// Get column information
	columnsQuery := `
		SELECT 
			c.column_name,
			c.data_type,
			c.is_nullable,
			c.column_default,
			c.is_identity,
			CASE 
				WHEN c.data_type = 'ARRAY' THEN true
				WHEN c.udt_name LIKE '_%' THEN true
				ELSE false
			END as is_array
		FROM information_schema.columns c
		WHERE c.table_name = $1
		AND c.table_schema = 'public'
		ORDER BY c.ordinal_position
	`
	
	rows, err := r.dbPool.Query(context.Background(), columnsQuery, tableName)
	if err != nil {
		return table, fmt.Errorf("failed to query columns for table %s: %v", tableName, err)
	}
	defer rows.Close()
	
	for rows.Next() {
		var colName, dataType, isNullable, colDefault sql.NullString
		var isIdentity sql.NullBool
		var isArray bool
		
		if err := rows.Scan(&colName, &dataType, &isNullable, &colDefault, &isIdentity, &isArray); err != nil {
			return table, fmt.Errorf("failed to scan column for table %s: %v", tableName, err)
		}
		
		column := Column{
			Name:     colName.String,
			Type:     dataType.String,
			Nullable: isNullable.String == "YES",
			IsArray:  isArray,
		}
		
		if colDefault.Valid {
			column.Default = &colDefault.String
		}
		
		table.Columns = append(table.Columns, column)
	}
	
	// Get primary key information
	pkQuery := `
		SELECT kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_name = kcu.table_name
		WHERE tc.constraint_type = 'PRIMARY KEY'
			AND tc.table_name = $1
			AND tc.table_schema = 'public'
	`
	
	pkRows, err := r.dbPool.Query(context.Background(), pkQuery, tableName)
	if err != nil {
		return table, fmt.Errorf("failed to query primary key for table %s: %v", tableName, err)
	}
	defer pkRows.Close()
	
	if pkRows.Next() {
		var pkName string
		if err := pkRows.Scan(&pkName); err != nil {
			return table, fmt.Errorf("failed to scan primary key for table %s: %v", tableName, err)
		}
		table.PrimaryKey = pkName
	}
	
	// Get foreign key information
	fkQuery := `
		SELECT 
			kcu.column_name,
			ccu.table_name AS foreign_table_name,
			ccu.column_name AS foreign_column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_name = kcu.table_name
		JOIN information_schema.constraint_column_usage ccu
			ON ccu.constraint_name = tc.constraint_name
		WHERE tc.constraint_type = 'FOREIGN KEY'
			AND tc.table_name = $1
			AND tc.table_schema = 'public'
	`
	
	fkRows, err := r.dbPool.Query(context.Background(), fkQuery, tableName)
	if err != nil {
		return table, fmt.Errorf("failed to query foreign keys for table %s: %v", tableName, err)
	}
	defer fkRows.Close()
	
	for fkRows.Next() {
		var colName, refTable, refCol string
		if err := fkRows.Scan(&colName, &refTable, &refCol); err != nil {
			return table, fmt.Errorf("failed to scan foreign key for table %s: %v", tableName, err)
		}
		
		fk := ForeignKey{
			ColumnName:       colName,
			ReferencedTable:  refTable,
			ReferencedColumn: refCol,
		}
		table.ForeignKeys = append(table.ForeignKeys, fk)
	}
	
	return table, nil
}

// getTableRecords handles GET requests to retrieve all records from a table
func (r *RestAPIHandler) getTableRecords(c *gin.Context) {
	tableName := c.Param("table")
	
	// Validate table name to prevent SQL injection
	if !isValidTableName(tableName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name"})
		return
	}
	
	// Check if table exists in our schema
	if _, exists := r.tables[tableName]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	// Get query parameters for filtering, pagination, and ordering
	limit := c.Query("limit")
	offset := c.Query("offset")
	order := c.Query("order")
	selectFields := c.Query("select")
	
	// Build query
	query := fmt.Sprintf("SELECT ")
	
	if selectFields != "" {
		// Validate select fields to prevent SQL injection
		fields := strings.Split(selectFields, ",")
		validatedFields := []string{}
		for _, field := range fields {
			field = strings.TrimSpace(field)
			if isValidColumnName(field) {
				validatedFields = append(validatedFields, field)
			}
		}
		if len(validatedFields) > 0 {
			query += strings.Join(validatedFields, ", ")
		} else {
			query += "*"
		}
	} else {
		query += "*"
	}
	
	query += fmt.Sprintf(" FROM %s", tableName)
	
	// Add ordering if specified
	if order != "" {
		// Validate order field to prevent SQL injection
		parts := strings.Split(order, ".")
		if len(parts) == 2 && (parts[1] == "asc" || parts[1] == "desc") {
			if isValidColumnName(parts[0]) {
				query += fmt.Sprintf(" ORDER BY %s %s", parts[0], strings.ToUpper(parts[1]))
			}
		} else if isValidColumnName(order) {
			query += fmt.Sprintf(" ORDER BY %s ASC", order)
		}
	}
	
	// Add limit and offset if specified
	if limit != "" {
		query += fmt.Sprintf(" LIMIT %s", limit)
	}
	if offset != "" {
		query += fmt.Sprintf(" OFFSET %s", offset)
	}
	
	// Execute query
	rows, err := r.dbPool.Query(context.Background(), query)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to execute query: %v", err)})
		return
	}
	defer rows.Close()
	
	// Get column names
	columnNames := rows.FieldDescriptions()
	
	// Convert rows to JSON
	var results []map[string]interface{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get row values: %v", err)})
			return
		}
		
		row := make(map[string]interface{})
		for i, col := range columnNames {
			row[col.Name] = values[i]
		}
		results = append(results, row)
	}
	
	c.JSON(http.StatusOK, results)
}

// getRecord handles GET requests to retrieve a specific record
func (r *RestAPIHandler) getRecord(c *gin.Context) {
	tableName := c.Param("table")
	id := c.Param("id")
	
	// Validate table name and ID
	if !isValidTableName(tableName) || !isValidID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name or ID"})
		return
	}
	
	// Check if table exists in our schema
	table, exists := r.tables[tableName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	// Use primary key for the query
	pk := table.PrimaryKey
	if pk == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Table has no primary key"})
		return
	}
	
	query := fmt.Sprintf("SELECT * FROM %s WHERE %s = $1", tableName, pk)
	
	row := r.dbPool.QueryRow(context.Background(), query, id)
	
	// Get column names and scan values
	columnNames, err := r.getColumnNames(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get column names: %v", err)})
		return
	}
	
	// Create slice of interface{} to hold the values
	values := make([]interface{}, len(columnNames))
	valuePtrs := make([]interface{}, len(columnNames))
	for i := range columnNames {
		valuePtrs[i] = &values[i]
	}
	
	err = row.Scan(valuePtrs...)
	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Record not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to scan row: %v", err)})
		return
	}
	
	// Convert to map
	result := make(map[string]interface{})
	for i, col := range columnNames {
		result[col] = values[i]
	}
	
	c.JSON(http.StatusOK, result)
}

// insertRecord handles POST requests to insert a new record
func (r *RestAPIHandler) insertRecord(c *gin.Context) {
	tableName := c.Param("table")
	
	// Validate table name
	if !isValidTableName(tableName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name"})
		return
	}
	
	// Check if table exists in our schema
	table, exists := r.tables[tableName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	// Parse request body
	var data map[string]interface{}
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid JSON: %v", err)})
		return
	}
	
	// Validate columns
	for colName := range data {
		if !isValidColumnName(colName) {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid column name: %s", colName)})
			return
		}
		
		// Check if column exists in table
		columnExists := false
		for _, col := range table.Columns {
			if col.Name == colName {
				columnExists = true
				break
			}
		}
		if !columnExists {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Column %s does not exist in table %s", colName, tableName)})
			return
		}
	}
	
	// Build query
	columns := []string{}
	values := []interface{}{}
	valuePlaceholders := []string{}
	
	i := 1
	for _, col := range table.Columns {
		if val, exists := data[col.Name]; exists {
			columns = append(columns, col.Name)
			values = append(values, val)
			valuePlaceholders = append(valuePlaceholders, fmt.Sprintf("$%d", i))
			i++
		}
	}
	
	if len(columns) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No data provided"})
		return
	}
	
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) RETURNING *",
		tableName,
		strings.Join(columns, ", "),
		strings.Join(valuePlaceholders, ", "))
	
	row := r.dbPool.QueryRow(context.Background(), query, values...)
	
	// Get column names and scan values
	columnNames, err := r.getColumnNames(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get column names: %v", err)})
		return
	}
	
	// Create slice of interface{} to hold the values
	resultValues := make([]interface{}, len(columnNames))
	valuePtrs := make([]interface{}, len(columnNames))
	for i := range columnNames {
		valuePtrs[i] = &resultValues[i]
	}
	
	err = row.Scan(valuePtrs...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to insert record: %v", err)})
		return
	}
	
	// Convert to map
	result := make(map[string]interface{})
	for i, col := range columnNames {
		result[col] = resultValues[i]
	}
	
	c.JSON(http.StatusCreated, result)
}

// updateRecord handles PUT/PATCH requests to update a record
func (r *RestAPIHandler) updateRecord(c *gin.Context) {
	tableName := c.Param("table")
	id := c.Param("id")
	
	// Validate table name and ID
	if !isValidTableName(tableName) || !isValidID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name or ID"})
		return
	}
	
	// Check if table exists in our schema
	table, exists := r.tables[tableName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	// Use primary key for the query
	pk := table.PrimaryKey
	if pk == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Table has no primary key"})
		return
	}
	
	// Parse request body
	var data map[string]interface{}
	if err := c.ShouldBindJSON(&data); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid JSON: %v", err)})
		return
	}
	
	// Validate columns
	for colName := range data {
		if !isValidColumnName(colName) {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid column name: %s", colName)})
			return
		}
		
		// Check if column exists in table
		columnExists := false
		for _, col := range table.Columns {
			if col.Name == colName {
				columnExists = true
				break
			}
		}
		if !columnExists {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Column %s does not exist in table %s", colName, tableName)})
			return
		}
	}
	
	// Build query
	setClauses := []string{}
	values := []interface{}{}
	
	i := 1
	for colName, value := range data {
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", colName, i))
		values = append(values, value)
		i++
	}
	
	if len(setClauses) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No data provided for update"})
		return
	}
	
	// Add the ID parameter for WHERE clause
	values = append(values, id)
	whereParamIndex := i
	
	query := fmt.Sprintf("UPDATE %s SET %s WHERE %s = $%d RETURNING *",
		tableName,
		strings.Join(setClauses, ", "),
		pk,
		whereParamIndex)
	
	row := r.dbPool.QueryRow(context.Background(), query, values...)
	
	// Get column names and scan values
	columnNames, err := r.getColumnNames(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get column names: %v", err)})
		return
	}
	
	// Create slice of interface{} to hold the values
	resultValues := make([]interface{}, len(columnNames))
	valuePtrs := make([]interface{}, len(columnNames))
	for i := range columnNames {
		valuePtrs[i] = &resultValues[i]
	}
	
	err = row.Scan(valuePtrs...)
	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Record not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to update record: %v", err)})
		return
	}
	
	// Convert to map
	result := make(map[string]interface{})
	for i, col := range columnNames {
		result[col] = resultValues[i]
	}
	
	c.JSON(http.StatusOK, result)
}

// deleteRecord handles DELETE requests to delete a record
func (r *RestAPIHandler) deleteRecord(c *gin.Context) {
	tableName := c.Param("table")
	id := c.Param("id")
	
	// Validate table name and ID
	if !isValidTableName(tableName) || !isValidID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name or ID"})
		return
	}
	
	// Check if table exists in our schema
	table, exists := r.tables[tableName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	// Use primary key for the query
	pk := table.PrimaryKey
	if pk == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Table has no primary key"})
		return
	}
	
	query := fmt.Sprintf("DELETE FROM %s WHERE %s = $1 RETURNING *", tableName, pk)
	
	row := r.dbPool.QueryRow(context.Background(), query, id)
	
	// Get column names and scan values
	columnNames, err := r.getColumnNames(tableName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get column names: %v", err)})
		return
	}
	
	// Create slice of interface{} to hold the values
	resultValues := make([]interface{}, len(columnNames))
	valuePtrs := make([]interface{}, len(columnNames))
	for i := range columnNames {
		valuePtrs[i] = &resultValues[i]
	}
	
	err = row.Scan(valuePtrs...)
	if err != nil {
		if err == pgx.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Record not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to delete record: %v", err)})
		return
	}
	
	// Convert to map
	result := make(map[string]interface{})
	for i, col := range columnNames {
		result[col] = resultValues[i]
	}
	
	c.JSON(http.StatusOK, result)
}

// getTableSchema handles GET requests to retrieve table schema
func (r *RestAPIHandler) getTableSchema(c *gin.Context) {
	tableName := c.Param("table")
	
	// Validate table name
	if !isValidTableName(tableName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid table name"})
		return
	}
	
	// Check if table exists in our schema
	table, exists := r.tables[tableName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Table not found"})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"table": tableName,
		"columns": table.Columns,
		"primary_key": table.PrimaryKey,
		"foreign_keys": table.ForeignKeys,
	})
}

// getColumnNames gets the column names for a table
func (r *RestAPIHandler) getColumnNames(tableName string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT column_name
		FROM information_schema.columns
		WHERE table_name = $1
		AND table_schema = 'public'
		ORDER BY ordinal_position
	`)
	
	rows, err := r.dbPool.Query(context.Background(), query, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var columnNames []string
	for rows.Next() {
		var colName string
		if err := rows.Scan(&colName); err != nil {
			return nil, err
		}
		columnNames = append(columnNames, colName)
	}
	
	return columnNames, nil
}

// isValidTableName validates table name to prevent SQL injection
func isValidTableName(name string) bool {
	// Only allow alphanumeric characters and underscores
	matched, _ := regexp.MatchString(`^[a-zA-Z_][a-zA-Z0-9_]*$`, name)
	return matched
}

// isValidColumnName validates column name to prevent SQL injection
func isValidColumnName(name string) bool {
	// Only allow alphanumeric characters and underscores
	matched, _ := regexp.MatchString(`^[a-zA-Z_][a-zA-Z0-9_]*$`, name)
	return matched
}

// isValidID validates ID to prevent SQL injection
func isValidID(id string) bool {
	// Only allow alphanumeric characters, hyphens, and underscores
	matched, _ := regexp.MatchString(`^[a-zA-Z0-9\-_]+$`, id)
	return matched
}