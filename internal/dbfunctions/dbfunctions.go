package dbfunctions

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Function represents a PostgreSQL function
type Function struct {
	Name        string
	Schema      string
	Args        []FunctionArg
	ReturnType  string
	IsSet       bool // Whether the function returns a set of rows
	IsStrict    bool // Whether the function returns NULL when any input is NULL
	Language    string
	Source      string
	Description string
}

// FunctionArg represents a function argument
type FunctionArg struct {
	Name         string
	Type         string
	Mode         string // IN, OUT, INOUT, VARIADIC
	DefaultValue *string
}

// DBFunctionExecutor handles PostgreSQL function execution
type DBFunctionExecutor struct {
	dbPool *pgxpool.Pool
}

// NewDBFunctionExecutor creates a new database function executor
func NewDBFunctionExecutor(dbPool *pgxpool.Pool) *DBFunctionExecutor {
	return &DBFunctionExecutor{
		dbPool: dbPool,
	}
}

// DiscoverFunctions discovers all available PostgreSQL functions
func (d *DBFunctionExecutor) DiscoverFunctions(schema string) ([]Function, error) {
	query := `
		SELECT 
			p.proname as name,
			n.nspname as schema,
			p.prorettype::regtype as return_type,
			p.proisstrict as is_strict,
			p.proretset as is_set,
			l.lanname as language,
			p.prosrc as source,
			obj_description(p.oid) as description
		FROM pg_proc p
		LEFT JOIN pg_namespace n ON p.pronamespace = n.oid
		LEFT JOIN pg_language l ON p.prolang = l.oid
		WHERE n.nspname = $1
		AND p.prokind = 'f'  -- Only functions, not procedures
		AND NOT p.proisagg   -- Exclude aggregates
		AND NOT p.proiswindow -- Exclude window functions
		ORDER BY n.nspname, p.proname
	`

	rows, err := d.dbPool.Query(context.Background(), query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to query functions: %v", err)
	}
	defer rows.Close()

	var functions []Function
	for rows.Next() {
		var fn Function
		var returnType string
		var isStrict, isSet bool
		var language, source, description *string

		err := rows.Scan(&fn.Name, &fn.Schema, &returnType, &isStrict, &isSet, &language, &source, &description)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function: %v", err)
		}

		fn.ReturnType = returnType
		fn.IsStrict = isStrict
		fn.IsSet = isSet
		if language != nil {
			fn.Language = *language
		}
		if source != nil {
			fn.Source = *source
		}
		if description != nil {
			fn.Description = *description
		}

		// Get function arguments
		fn.Args, err = d.getFunctionArgs(fn.Schema, fn.Name)
		if err != nil {
			log.Printf("Warning: failed to get args for function %s.%s: %v", fn.Schema, fn.Name, err)
			// Continue with empty args
			fn.Args = []FunctionArg{}
		}

		functions = append(functions, fn)
	}

	return functions, nil
}

// getFunctionArgs gets the arguments for a specific function
func (d *DBFunctionExecutor) getFunctionArgs(schema, name string) ([]FunctionArg, error) {
	query := `
		SELECT 
			p.proargnames as arg_names,
			p.proargtypes as arg_types,
			p.proargmodes as arg_modes,
			p.proargdefaults as arg_defaults
		FROM pg_proc p
		LEFT JOIN pg_namespace n ON p.pronamespace = n.oid
		WHERE n.nspname = $1 AND p.proname = $2
	`

	var argNames []string
	var argTypes []string  // This will be a list of OIDs that we need to resolve
	var argModes []string
	var argDefaults *string

	row := d.dbPool.QueryRow(context.Background(), query, schema, name)
	err := row.Scan(&argNames, &argTypes, &argModes, &argDefaults)
	if err != nil {
		if err == pgx.ErrNoRows {
			return []FunctionArg{}, nil
		}
		return nil, fmt.Errorf("failed to scan function args: %v", err)
	}

	// Resolve type OIDs to type names
	var args []FunctionArg
	for i, argType := range argTypes {
		// For simplicity, we'll use the type OID directly
		// In a real implementation, you'd resolve these to actual type names
		arg := FunctionArg{
			Name: "",
			Type: argType,
			Mode: "IN", // Default mode
		}

		if len(argNames) > i && argNames[i] != "" {
			arg.Name = argNames[i]
		}

		if len(argModes) > i {
			arg.Mode = argModes[i]
		}

		args = append(args, arg)
	}

	return args, nil
}

// ExecuteFunction executes a PostgreSQL function with the given arguments
func (d *DBFunctionExecutor) ExecuteFunction(schema, name string, args []interface{}) (interface{}, error) {
	// Validate function name to prevent SQL injection
	if !isValidFunctionName(name) || !isValidSchemaName(schema) {
		return nil, fmt.Errorf("invalid function name or schema")
	}

	// Build the function call query
	var placeholders []string
	for i := range args {
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
	}

	query := fmt.Sprintf("SELECT * FROM %s.%s(%s)", schema, name, strings.Join(placeholders, ", "))

	// Execute the function
	rows, err := d.dbPool.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute function %s.%s: %v", schema, name, err)
	}
	defer rows.Close()

	// Get column descriptions
	fieldDescriptions := rows.FieldDescriptions()

	// Check if it's a single row or multiple rows
	if len(fieldDescriptions) == 0 {
		// Function doesn't return a table, just a scalar value
		var result interface{}
		if rows.Next() {
			err := rows.Scan(&result)
			if err != nil {
				return nil, fmt.Errorf("failed to scan function result: %v", err)
			}
		}
		return result, nil
	}

	// Process the results
	var results []map[string]interface{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("failed to get row values: %v", err)
		}

		row := make(map[string]interface{})
		for i, fd := range fieldDescriptions {
			row[fd.Name] = values[i]
		}
		results = append(results, row)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %v", err)
	}

	// If it's a single row result, return just that row
	if len(results) == 1 && len(fieldDescriptions) == 1 {
		// If it's a single column, return the value directly
		for _, v := range results[0] {
			return v, nil
		}
	}

	return results, nil
}

// ExecuteFunctionByName executes a PostgreSQL function by its qualified name
func (d *DBFunctionExecutor) ExecuteFunctionByName(qualifiedName string, args []interface{}) (interface{}, error) {
	// Parse qualified name (e.g., "public.my_function")
	parts := strings.Split(qualifiedName, ".")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid function name format, expected 'schema.function_name'")
	}

	schema := parts[0]
	name := parts[1]

	return d.ExecuteFunction(schema, name, args)
}

// ListFunctionsInSchema lists all functions in a specific schema
func (d *DBFunctionExecutor) ListFunctionsInSchema(schema string) ([]string, error) {
	if !isValidSchemaName(schema) {
		return nil, fmt.Errorf("invalid schema name")
	}

	query := `
		SELECT p.proname
		FROM pg_proc p
		LEFT JOIN pg_namespace n ON p.pronamespace = n.oid
		WHERE n.nspname = $1
		AND p.prokind = 'f'  -- Only functions
		AND NOT p.proisagg   -- Exclude aggregates
		AND NOT p.proiswindow -- Exclude window functions
		ORDER BY p.proname
	`

	rows, err := d.dbPool.Query(context.Background(), query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to query functions in schema %s: %v", schema, err)
	}
	defer rows.Close()

	var functionNames []string
	for rows.Next() {
		var name string
		err := rows.Scan(&name)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function name: %v", err)
		}
		functionNames = append(functionNames, name)
	}

	return functionNames, nil
}

// GetFunctionInfo gets detailed information about a specific function
func (d *DBFunctionExecutor) GetFunctionInfo(schema, name string) (*Function, error) {
	if !isValidSchemaName(schema) || !isValidFunctionName(name) {
		return nil, fmt.Errorf("invalid schema or function name")
	}

	query := `
		SELECT 
			p.proname as name,
			n.nspname as schema,
			p.prorettype::regtype as return_type,
			p.proisstrict as is_strict,
			p.proretset as is_set,
			l.lanname as language,
			p.prosrc as source,
			obj_description(p.oid) as description
		FROM pg_proc p
		LEFT JOIN pg_namespace n ON p.pronamespace = n.oid
		LEFT JOIN pg_language l ON p.prolang = l.oid
		WHERE n.nspname = $1 AND p.proname = $2
		AND p.prokind = 'f'  -- Only functions
		AND NOT p.proisagg   -- Exclude aggregates
		AND NOT p.proiswindow -- Exclude window functions
	`

	var fn Function
	var returnType string
	var isStrict, isSet bool
	var language, source, description *string

	row := d.dbPool.QueryRow(context.Background(), query, schema, name)
	err := row.Scan(&fn.Name, &fn.Schema, &returnType, &isStrict, &isSet, &language, &source, &description)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("function %s.%s not found", schema, name)
		}
		return nil, fmt.Errorf("failed to get function info: %v", err)
	}

	fn.ReturnType = returnType
	fn.IsStrict = isStrict
	fn.IsSet = isSet
	if language != nil {
		fn.Language = *language
	}
	if source != nil {
		fn.Source = *source
	}
	if description != nil {
		fn.Description = *description
	}

	// Get function arguments
	fn.Args, err = d.getFunctionArgs(schema, name)
	if err != nil {
		return nil, fmt.Errorf("failed to get function arguments: %v", err)
	}

	return &fn, nil
}

// isValidFunctionName validates function name to prevent SQL injection
func isValidFunctionName(name string) bool {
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

// isValidSchemaName validates schema name to prevent SQL injection
func isValidSchemaName(name string) bool {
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

// ValidateFunctionArgs validates arguments against function signature
func (d *DBFunctionExecutor) ValidateFunctionArgs(schema, name string, args []interface{}) error {
	fn, err := d.GetFunctionInfo(schema, name)
	if err != nil {
		return err
	}

	// Count input arguments (IN, INOUT, VARIADIC)
	inputCount := 0
	for _, arg := range fn.Args {
		if arg.Mode == "IN" || arg.Mode == "INOUT" || arg.Mode == "VARIADIC" {
			inputCount++
		}
	}

	if len(args) != inputCount {
		return fmt.Errorf("function %s.%s expects %d arguments, got %d", schema, name, inputCount, len(args))
	}

	return nil
}

// CreateFunction creates a new PostgreSQL function
func (d *DBFunctionExecutor) CreateFunction(schema, name, language, definition string, args []string, returnType string) error {
	if !isValidSchemaName(schema) || !isValidFunctionName(name) {
		return fmt.Errorf("invalid schema or function name")
	}

	// Validate language
	allowedLanguages := map[string]bool{
		"sql":      true,
		"plpgsql":  true,
		"plpython": true,
		"plpython3": true,
		"pltcl":    true,
		"plperl":   true,
		"plperlu":  true,
		"plr":      true,
		"java":     true,
	}

	if !allowedLanguages[strings.ToLower(language)] {
		return fmt.Errorf("unsupported language: %s", language)
	}

	// Build the CREATE FUNCTION query
	argsStr := strings.Join(args, ", ")
	query := fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION %s.%s(%s)
		RETURNS %s
		LANGUAGE %s
		AS $function$
		%s
		$function$;
	`, schema, name, argsStr, returnType, language, definition)

	_, err := d.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create function %s.%s: %v", schema, name, err)
	}

	return nil
}

// DropFunction drops a PostgreSQL function
func (d *DBFunctionExecutor) DropFunction(schema, name string, ifExists bool) error {
	if !isValidSchemaName(schema) || !isValidFunctionName(name) {
		return fmt.Errorf("invalid schema or function name")
	}

	existsClause := ""
	if ifExists {
		existsClause = "IF EXISTS"
	}

	query := fmt.Sprintf("DROP FUNCTION %s %s.%s();", existsClause, schema, name)
	_, err := d.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to drop function %s.%s: %v", schema, name, err)
	}

	return nil
}

// ExecuteFunctionWithJSONArgs executes a function with JSON arguments
func (d *DBFunctionExecutor) ExecuteFunctionWithJSONArgs(schema, name string, argsJSON string) (interface{}, error) {
	var args []interface{}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return nil, fmt.Errorf("invalid JSON arguments: %v", err)
	}

	return d.ExecuteFunction(schema, name, args)
}