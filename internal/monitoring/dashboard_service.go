package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DashboardService provides dashboard and management functionality
type DashboardService struct {
	dbPool         *pgxpool.Pool
	metricsService *MetricsService
}

// NewDashboardService creates a new dashboard service
func NewDashboardService(dbPool *pgxpool.Pool, metricsService *MetricsService) *DashboardService {
	return &DashboardService{
		dbPool:         dbPool,
		metricsService: metricsService,
	}
}

// SQLQuery represents a SQL query executed in the SQL editor
type SQLQuery struct {
	ID           uuid.UUID   `json:"id"`
	ProjectID    uuid.UUID   `json:"project_id"`
	UserID       uuid.UUID   `json:"user_id"`
	Query        string      `json:"query"`
	ExecutedAt   time.Time   `json:"executed_at"`
	DurationMs   int64       `json:"duration_ms"`
	RowsAffected int         `json:"rows_affected"`
	Error        *string     `json:"error,omitempty"`
	Result       interface{} `json:"result,omitempty"`
}

// QueryResult represents the result of a SQL query
type QueryResult struct {
	Columns  []string      `json:"columns"`
	Rows     []interface{} `json:"rows"`
	RowCount int           `json:"row_count"`
	Error    string        `json:"error,omitempty"`
}

// TableData represents data for a specific table
type TableData struct {
	TableName string                   `json:"table_name"`
	Columns   []ColumnInfo             `json:"columns"`
	Rows      []map[string]interface{} `json:"rows"`
	Page      int                      `json:"page"`
	PageSize  int                      `json:"page_size"`
	TotalRows int                      `json:"total_rows"`
}

// ColumnInfo represents information about a table column
type ColumnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default"`
}

// APITest represents an API test in the playground
type APITest struct {
	ID          uuid.UUID         `json:"id"`
	ProjectID   uuid.UUID         `json:"project_id"`
	Name        string            `json:"name"`
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	QueryParams map[string]string `json:"query_params"`
	Body        interface{}       `json:"body"`
	CreatedAt   time.Time         `json:"created_at"`
	LastRunAt   *time.Time        `json:"last_run_at,omitempty"`
	LastResult  *APITestResult    `json:"last_result,omitempty"`
}

// APITestResult represents the result of an API test
type APITestResult struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       interface{}       `json:"body"`
	DurationMs int64             `json:"duration_ms"`
	Error      string            `json:"error,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
}

// UserManagement represents user management data
type UserManagement struct {
	ID          uuid.UUID        `json:"id"`
	Email       string           `json:"email"`
	Name        string           `json:"name"`
	Role        string           `json:"role"`
	Status      string           `json:"status"`
	Projects    []ProjectSummary `json:"projects"`
	LastLoginAt *time.Time       `json:"last_login_at,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// ProjectSummary represents a summary of a project
type ProjectSummary struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OwnerID     uuid.UUID `json:"owner_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// FunctionDeployment represents a deployed function
type FunctionDeployment struct {
	ID           uuid.UUID `json:"id"`
	FunctionID   uuid.UUID `json:"function_id"`
	FunctionName string    `json:"function_name"`
	Version      string    `json:"version"`
	Code         string    `json:"code"`
	Language     string    `json:"language"`
	DeployedAt   time.Time `json:"deployed_at"`
	DeployedBy   uuid.UUID `json:"deployed_by"`
	Status       string    `json:"status"` // active, inactive, error
	Error        string    `json:"error,omitempty"`
}

// StorageObject represents a stored object
type StorageObject struct {
	ID          uuid.UUID `json:"id"`
	BucketID    uuid.UUID `json:"bucket_id"`
	BucketName  string    `json:"bucket_name"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	SizeBytes   int64     `json:"size_bytes"`
	ContentType string    `json:"content_type"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	UploadedBy  uuid.UUID `json:"uploaded_by"`
}

// AnalyticsData represents analytics information
type AnalyticsData struct {
	Timeframe   string                       `json:"timeframe"`
	Metrics     map[string]interface{}       `json:"metrics"`
	Trends      map[string][]TimeSeriesPoint `json:"trends"`
	TopItems    map[string][]TopItem         `json:"top_items"`
	Alerts      []AlertSummary               `json:"alerts"`
	Performance PerformanceMetrics           `json:"performance"`
}

// TimeSeriesPoint represents a point in a time series
type TimeSeriesPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

// TopItem represents a top item in analytics
type TopItem struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

// AlertSummary represents a summary of alerts
type AlertSummary struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Severity  string    `json:"severity"` // info, warning, error, critical
	Status    string    `json:"status"`   // active, resolved
	CreatedAt time.Time `json:"created_at"`
}

// PerformanceMetrics represents performance metrics
type PerformanceMetrics struct {
	AvgResponseTimeMs float64 `json:"avg_response_time_ms"`
	RequestsPerMin    float64 `json:"requests_per_min"`
	ErrorRatePercent  float64 `json:"error_rate_percent"`
	ThroughputBytes   int64   `json:"throughput_bytes"`
}

// ExecuteSQLQuery executes a SQL query in the SQL editor
func (ds *DashboardService) ExecuteSQLQuery(projectID, userID uuid.UUID, query string) (*QueryResult, error) {
	sqlQuery := &SQLQuery{
		ID:         uuid.New(),
		ProjectID:  projectID,
		UserID:     userID,
		Query:      query,
		ExecutedAt: time.Now(),
	}

	startTime := time.Now()

	// In a real implementation, you would execute the query against the project's database
	// with proper security checks and limitations
	rows, err := ds.dbPool.Query(context.Background(), query)
	if err != nil {
		executionTime := time.Since(startTime)
		sqlQuery.DurationMs = executionTime.Milliseconds()
		errStr := err.Error()
		sqlQuery.Error = &errStr

		// Save query execution record
		ds.saveSQLQuery(sqlQuery)

		return &QueryResult{Error: err.Error()}, nil
	}
	defer rows.Close()

	// Get column information
	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, fd := range fieldDescriptions {
		columns[i] = fd.Name
	}

	// Get rows
	var resultRows []interface{}
	var rowsAffected int
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			executionTime := time.Since(startTime)
			errStr := err.Error()
			sqlQuery.DurationMs = executionTime.Milliseconds()
			sqlQuery.Error = &errStr

			// Save query execution record
			ds.saveSQLQuery(sqlQuery)

			return &QueryResult{Error: err.Error()}, nil
		}
		resultRows = append(resultRows, values)
		rowsAffected++
	}

	if err := rows.Err(); err != nil {
		executionTime := time.Since(startTime)
		errStr := err.Error()
		sqlQuery.DurationMs = executionTime.Milliseconds()
		sqlQuery.Error = &errStr

		// Save query execution record
		ds.saveSQLQuery(sqlQuery)

		return &QueryResult{Error: err.Error()}, nil
	}

	executionTime := time.Since(startTime)
	sqlQuery.DurationMs = executionTime.Milliseconds()
	sqlQuery.RowsAffected = rowsAffected

	// Save query execution record
	ds.saveSQLQuery(sqlQuery)

	return &QueryResult{
		Columns:  columns,
		Rows:     resultRows,
		RowCount: rowsAffected,
	}, nil
}

// saveSQLQuery saves a SQL query execution record
func (ds *DashboardService) saveSQLQuery(query *SQLQuery) {
	// In a real implementation, you would save this to the database
	// For now, we'll just log it
}

// GetTableData retrieves data for a specific table with pagination
func (ds *DashboardService) GetTableData(projectID uuid.UUID, tableName string, page, pageSize int) (*TableData, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 1000 {
		pageSize = 50
	}

	offset := (page - 1) * pageSize

	// Get table schema
	columns, err := ds.getTableSchema(tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get table schema: %v", err)
	}

	// Get total row count
	var totalRows int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM %s", tableName)
	err = ds.dbPool.QueryRow(context.Background(), countQuery).Scan(&totalRows)
	if err != nil {
		return nil, fmt.Errorf("failed to get row count: %v", err)
	}

	// Get paginated data
	dataQuery := fmt.Sprintf("SELECT * FROM %s LIMIT $1 OFFSET $2", tableName)
	rows, err := ds.dbPool.Query(context.Background(), dataQuery, pageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get table data: %v", err)
	}
	defer rows.Close()

	// Get field descriptions
	fieldDescriptions := rows.FieldDescriptions()

	var tableRows []map[string]interface{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("failed to get row values: %v", err)
		}

		row := make(map[string]interface{})
		for i, fd := range fieldDescriptions {
			row[fd.Name] = values[i]
		}
		tableRows = append(tableRows, row)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %v", err)
	}

	return &TableData{
		TableName: tableName,
		Columns:   columns,
		Rows:      tableRows,
		Page:      page,
		PageSize:  pageSize,
		TotalRows: totalRows,
	}, nil
}

// getTableSchema gets the schema for a table
func (ds *DashboardService) getTableSchema(tableName string) ([]ColumnInfo, error) {
	query := `
		SELECT 
			column_name,
			data_type,
			is_nullable,
			column_default
		FROM information_schema.columns
		WHERE table_name = $1
		ORDER BY ordinal_position
	`

	rows, err := ds.dbPool.Query(context.Background(), query, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var columns []ColumnInfo
	for rows.Next() {
		var col ColumnInfo
		var isNullable string
		var colDefault *string

		err := rows.Scan(&col.Name, &col.Type, &isNullable, &colDefault)
		if err != nil {
			return nil, err
		}

		col.Nullable = isNullable == "YES"
		if colDefault != nil {
			col.Default = *colDefault
		}

		columns = append(columns, col)
	}

	return columns, nil
}

// SaveAPITest saves an API test to the playground
func (ds *DashboardService) SaveAPITest(projectID, userID uuid.UUID, name, url, method string, headers, queryParams map[string]string, body interface{}) (*APITest, error) {
	test := &APITest{
		ID:          uuid.New(),
		ProjectID:   projectID,
		Name:        name,
		URL:         url,
		Method:      method,
		Headers:     headers,
		QueryParams: queryParams,
		Body:        body,
		CreatedAt:   time.Now(),
	}

	// Save to database
	query := `
		INSERT INTO api_tests (
			id, project_id, name, url, method, headers, query_params, body, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	headersJSON, err := json.Marshal(test.Headers)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal headers: %v", err)
	}

	queryParamsJSON, err := json.Marshal(test.QueryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal query params: %v", err)
	}

	bodyJSON, err := json.Marshal(test.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal body: %v", err)
	}

	_, err = ds.dbPool.Exec(context.Background(), query,
		test.ID, test.ProjectID, test.Name, test.URL, test.Method,
		headersJSON, queryParamsJSON, bodyJSON, test.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to save API test: %v", err)
	}

	return test, nil
}

// GetProjectUsers retrieves all users for a project
func (ds *DashboardService) GetProjectUsers(projectID uuid.UUID) ([]*UserManagement, error) {
	query := `
		SELECT u.id, u.email, u.name, up.role, u.status, u.last_login_at, u.created_at, u.updated_at
		FROM users u
		JOIN user_projects up ON u.id = up.user_id
		WHERE up.project_id = $1
		ORDER BY u.created_at DESC
	`

	rows, err := ds.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project users: %v", err)
	}
	defer rows.Close()

	var users []*UserManagement
	for rows.Next() {
		var user UserManagement
		var lastLoginAt *time.Time

		err := rows.Scan(
			&user.ID, &user.Email, &user.Name, &user.Role, &user.Status,
			&lastLoginAt, &user.CreatedAt, &user.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user: %v", err)
		}

		user.LastLoginAt = lastLoginAt

		users = append(users, &user)
	}

	return users, nil
}

// GetProjectFunctions retrieves all functions for a project
func (ds *DashboardService) GetProjectFunctions(projectID uuid.UUID) ([]*FunctionDeployment, error) {
	query := `
		SELECT id, function_id, name, version, code, language, created_at, updated_at, status, error_message
		FROM edge_functions
		WHERE project_id = $1
		ORDER BY created_at DESC
	`

	rows, err := ds.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project functions: %v", err)
	}
	defer rows.Close()

	var functions []*FunctionDeployment
	for rows.Next() {
		var function FunctionDeployment
		var status, errorMessage *string

		err := rows.Scan(
			&function.ID, &function.FunctionID, &function.FunctionName, &function.Version,
			&function.Code, &function.Language, &function.DeployedAt, &function.UpdatedAt,
			&status, &errorMessage,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function: %v", err)
		}

		if status != nil {
			function.Status = *status
		}
		if errorMessage != nil {
			function.Error = *errorMessage
		}

		functions = append(functions, &function)
	}

	return functions, nil
}

// GetStorageObjects retrieves storage objects for a project
func (ds *DashboardService) GetStorageObjects(projectID uuid.UUID, bucketName *string) ([]*StorageObject, error) {
	query := `
		SELECT id, bucket_id, bucket_name, name, path, size_bytes, content_type, created_at, updated_at, uploaded_by
		FROM storage_objects
		WHERE project_id = $1
	`

	args := []interface{}{projectID}
	argIndex := 2

	if bucketName != nil {
		query += fmt.Sprintf(" AND bucket_name = $%d", argIndex)
		args = append(args, *bucketName)
		argIndex++
	}

	query += " ORDER BY created_at DESC"

	rows, err := ds.dbPool.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage objects: %v", err)
	}
	defer rows.Close()

	var objects []*StorageObject
	for rows.Next() {
		var obj StorageObject
		var uploadedBy uuid.UUID

		err := rows.Scan(
			&obj.ID, &obj.BucketID, &obj.BucketName, &obj.Name, &obj.Path,
			&obj.SizeBytes, &obj.ContentType, &obj.CreatedAt, &obj.UpdatedAt, &uploadedBy,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan storage object: %v", err)
		}

		obj.UploadedBy = uploadedBy

		objects = append(objects, &obj)
	}

	return objects, nil
}

// GetAnalytics retrieves analytics data for a project
func (ds *DashboardService) GetAnalytics(projectID uuid.UUID, timeframe string, startTime, endTime time.Time) (*AnalyticsData, error) {
	analytics := &AnalyticsData{
		Timeframe:   timeframe,
		Metrics:     make(map[string]interface{}),
		Trends:      make(map[string][]TimeSeriesPoint),
		TopItems:    make(map[string][]TopItem),
		Alerts:      []AlertSummary{},
		Performance: PerformanceMetrics{},
	}

	// Get basic metrics
	metrics, err := ds.getProjectMetrics(projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get project metrics: %v", err)
	}
	analytics.Metrics = metrics

	// Get trends
	trends, err := ds.getProjectTrends(projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get project trends: %v", err)
	}
	analytics.Trends = trends

	// Get top items
	topItems, err := ds.getProjectTopItems(projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get project top items: %v", err)
	}
	analytics.TopItems = topItems

	// Get alerts
	alerts, err := ds.getProjectAlerts(projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get project alerts: %v", err)
	}
	analytics.Alerts = alerts

	// Get performance metrics
	perfMetrics, err := ds.getProjectPerformanceMetrics(projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get performance metrics: %v", err)
	}
	analytics.Performance = perfMetrics

	return analytics, nil
}

// getProjectMetrics gets basic project metrics
func (ds *DashboardService) getProjectMetrics(projectID uuid.UUID, startTime, endTime time.Time) (map[string]interface{}, error) {
	metrics := make(map[string]interface{})

	// Get API request count
	var apiRequests int64
	apiQuery := `
		SELECT COUNT(*) 
		FROM api_logs 
		WHERE project_id = $1 AND created_at BETWEEN $2 AND $3
	`
	err := ds.dbPool.QueryRow(context.Background(), apiQuery, projectID, startTime, endTime).Scan(&apiRequests)
	if err != nil {
		return nil, fmt.Errorf("failed to get API request count: %v", err)
	}
	metrics["api_requests"] = apiRequests

	// Get storage usage
	var storageUsed int64
	storageQuery := `
		SELECT COALESCE(SUM(size_bytes), 0) 
		FROM storage_objects 
		WHERE project_id = $1 AND created_at BETWEEN $2 AND $3
	`
	err = ds.dbPool.QueryRow(context.Background(), storageQuery, projectID, startTime, endTime).Scan(&storageUsed)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage usage: %v", err)
	}
	metrics["storage_used_bytes"] = storageUsed

	// Get function executions
	var functionExecutions int64
	funcQuery := `
		SELECT COUNT(*) 
		FROM function_logs 
		WHERE project_id = $1 AND created_at BETWEEN $2 AND $3
	`
	err = ds.dbPool.QueryRow(context.Background(), funcQuery, projectID, startTime, endTime).Scan(&functionExecutions)
	if err != nil {
		return nil, fmt.Errorf("failed to get function executions: %v", err)
	}
	metrics["function_executions"] = functionExecutions

	return metrics, nil
}

// getProjectTrends gets project trends over time
func (ds *DashboardService) getProjectTrends(projectID uuid.UUID, startTime, endTime time.Time) (map[string][]TimeSeriesPoint, error) {
	trends := make(map[string][]TimeSeriesPoint)

	// Get API requests trend (per hour)
	requestsTrendQuery := `
		SELECT 
			DATE_TRUNC('hour', created_at) as hour,
			COUNT(*) as count
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
		GROUP BY DATE_TRUNC('hour', created_at)
		ORDER BY hour
	`

	requestsRows, err := ds.dbPool.Query(context.Background(), requestsTrendQuery, projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get API requests trend: %v", err)
	}
	defer requestsRows.Close()

	var requestsTrend []TimeSeriesPoint
	for requestsRows.Next() {
		var hour time.Time
		var count int64

		err := requestsRows.Scan(&hour, &count)
		if err != nil {
			return nil, fmt.Errorf("failed to scan API requests trend: %v", err)
		}

		requestsTrend = append(requestsTrend, TimeSeriesPoint{
			Timestamp: hour,
			Value:     float64(count),
		})
	}
	trends["api_requests"] = requestsTrend

	// Get error rate trend
	errorRateTrendQuery := `
		SELECT 
			DATE_TRUNC('hour', created_at) as hour,
			COUNT(CASE WHEN status_code >= 400 THEN 1 END) * 100.0 / COUNT(*) as error_rate
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
		GROUP BY DATE_TRUNC('hour', created_at)
		ORDER BY hour
	`

	errorRows, err := ds.dbPool.Query(context.Background(), errorRateTrendQuery, projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get error rate trend: %v", err)
	}
	defer errorRows.Close()

	var errorRateTrend []TimeSeriesPoint
	for errorRows.Next() {
		var hour time.Time
		var errorRate float64

		err := errorRows.Scan(&hour, &errorRate)
		if err != nil {
			return nil, fmt.Errorf("failed to scan error rate trend: %v", err)
		}

		errorRateTrend = append(errorRateTrend, TimeSeriesPoint{
			Timestamp: hour,
			Value:     errorRate,
		})
	}
	trends["error_rate"] = errorRateTrend

	return trends, nil
}

// getProjectTopItems gets top items for the project
func (ds *DashboardService) getProjectTopItems(projectID uuid.UUID, startTime, endTime time.Time) (map[string][]TopItem, error) {
	topItems := make(map[string][]TopItem)

	// Get top API endpoints
	endpointsQuery := `
		SELECT 
			endpoint,
			COUNT(*) as count
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
		GROUP BY endpoint
		ORDER BY count DESC
		LIMIT 10
	`

	endpointsRows, err := ds.dbPool.Query(context.Background(), endpointsQuery, projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get top API endpoints: %v", err)
	}
	defer endpointsRows.Close()

	var topEndpoints []TopItem
	for endpointsRows.Next() {
		var endpoint string
		var count int64

		err := endpointsRows.Scan(&endpoint, &count)
		if err != nil {
			return nil, fmt.Errorf("failed to scan top API endpoint: %v", err)
		}

		topEndpoints = append(topEndpoints, TopItem{
			Name:  endpoint,
			Value: float64(count),
			Count: int(count),
		})
	}
	topItems["api_endpoints"] = topEndpoints

	// Get top functions by execution count
	functionsQuery := `
		SELECT 
			function_name,
			COUNT(*) as count
		FROM function_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
		GROUP BY function_name
		ORDER BY count DESC
		LIMIT 10
	`

	functionsRows, err := ds.dbPool.Query(context.Background(), functionsQuery, projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get top functions: %v", err)
	}
	defer functionsRows.Close()

	var topFunctions []TopItem
	for functionsRows.Next() {
		var functionName string
		var count int64

		err := functionsRows.Scan(&functionName, &count)
		if err != nil {
			return nil, fmt.Errorf("failed to scan top function: %v", err)
		}

		topFunctions = append(topFunctions, TopItem{
			Name:  functionName,
			Value: float64(count),
			Count: int(count),
		})
	}
	topItems["functions"] = topFunctions

	return topItems, nil
}

// getProjectAlerts gets alerts for the project
func (ds *DashboardService) getProjectAlerts(projectID uuid.UUID, startTime, endTime time.Time) ([]AlertSummary, error) {
	query := `
		SELECT id, name, severity, status, created_at
		FROM alerts
		WHERE project_id = $1
		  AND created_at BETWEEN $2 AND $3
		ORDER BY created_at DESC
		LIMIT 20
	`

	rows, err := ds.dbPool.Query(context.Background(), query, projectID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get project alerts: %v", err)
	}
	defer rows.Close()

	var alerts []AlertSummary
	for rows.Next() {
		var alert AlertSummary
		var createdAt time.Time

		err := rows.Scan(
			&alert.ID, &alert.Name, &alert.Severity, &alert.Status, &createdAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan alert: %v", err)
		}

		alert.CreatedAt = createdAt

		alerts = append(alerts, alert)
	}

	return alerts, nil
}

// getProjectPerformanceMetrics gets performance metrics for the project
func (ds *DashboardService) getProjectPerformanceMetrics(projectID uuid.UUID, startTime, endTime time.Time) (PerformanceMetrics, error) {
	metrics := PerformanceMetrics{}

	// Get average response time
	var avgResponseTime *float64
	responseTimeQuery := `
		SELECT AVG(response_time_ms)
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
	`
	err := ds.dbPool.QueryRow(context.Background(), responseTimeQuery, projectID, startTime, endTime).Scan(&avgResponseTime)
	if err != nil {
		return metrics, fmt.Errorf("failed to get average response time: %v", err)
	}
	if avgResponseTime != nil {
		metrics.AvgResponseTimeMs = *avgResponseTime
	}

	// Get requests per minute
	var totalRequests int64
	var durationMinutes float64

	requestsQuery := `
		SELECT COUNT(*), EXTRACT(EPOCH FROM ($3 - $2)) / 60.0
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
	`
	err = ds.dbPool.QueryRow(context.Background(), requestsQuery, projectID, startTime, endTime).Scan(&totalRequests, &durationMinutes)
	if err != nil {
		return metrics, fmt.Errorf("failed to get requests per minute: %v", err)
	}

	if durationMinutes > 0 {
		metrics.RequestsPerMin = float64(totalRequests) / durationMinutes
	}

	// Get error rate
	var errorCount int64
	var totalCount int64

	errorRateQuery := `
		SELECT 
			COUNT(CASE WHEN status_code >= 400 THEN 1 END) as error_count,
			COUNT(*) as total_count
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
	`
	err = ds.dbPool.QueryRow(context.Background(), errorRateQuery, projectID, startTime, endTime).Scan(&errorCount, &totalCount)
	if err != nil {
		return metrics, fmt.Errorf("failed to get error rate: %v", err)
	}

	if totalCount > 0 {
		metrics.ErrorRatePercent = float64(errorCount) / float64(totalCount) * 100
	}

	// Get throughput (bytes transferred)
	var totalBytes int64
	bytesQuery := `
		SELECT COALESCE(SUM(response_size_bytes), 0)
		FROM api_logs
		WHERE project_id = $1 
		  AND created_at BETWEEN $2 AND $3
	`
	err = ds.dbPool.QueryRow(context.Background(), bytesQuery, projectID, startTime, endTime).Scan(&totalBytes)
	if err != nil {
		return metrics, fmt.Errorf("failed to get throughput: %v", err)
	}

	metrics.ThroughputBytes = totalBytes

	return metrics, nil
}

// isValidIdentifier checks if a string is a valid SQL identifier
func isValidIdentifier(name string) bool {
	if name == "" || len(name) > 63 {
		return false
	}

	// Check if name starts with a letter or underscore
	firstChar := name[0]
	if !((firstChar >= 'a' && firstChar <= 'z') || (firstChar >= 'A' && firstChar <= 'Z') || firstChar == '_') {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}

	return true
}

// CreateDashboardTables creates the necessary tables for dashboard functionality
func (ds *DashboardService) CreateDashboardTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS api_tests (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			name VARCHAR(255) NOT NULL,
			url TEXT NOT NULL,
			method VARCHAR(10) NOT NULL DEFAULT 'GET',
			headers JSONB DEFAULT '{}',
			query_params JSONB DEFAULT '{}',
			body JSONB,
			created_at TIMESTAMP DEFAULT NOW(),
			last_run_at TIMESTAMP,
			last_result JSONB
		);
		
		CREATE INDEX IF NOT EXISTS idx_api_tests_project_id ON api_tests(project_id);
		CREATE INDEX IF NOT EXISTS idx_api_tests_created_at ON api_tests(created_at);
		
		CREATE TABLE IF NOT EXISTS sql_queries (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			user_id UUID NOT NULL,
			query TEXT NOT NULL,
			executed_at TIMESTAMP DEFAULT NOW(),
			duration_ms BIGINT,
			rows_affected INTEGER,
			error TEXT,
			result JSONB
		);
		
		CREATE INDEX IF NOT EXISTS idx_sql_queries_project_id ON sql_queries(project_id);
		CREATE INDEX IF NOT EXISTS idx_sql_queries_user_id ON sql_queries(user_id);
		CREATE INDEX IF NOT EXISTS idx_sql_queries_executed_at ON sql_queries(executed_at);
		
		-- Enable RLS
		ALTER TABLE api_tests ENABLE ROW LEVEL SECURITY;
		ALTER TABLE sql_queries ENABLE ROW LEVEL SECURITY;
		
		-- Create RLS policies
		CREATE POLICY api_tests_project_policy ON api_tests
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = api_tests.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = api_tests.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
		
		CREATE POLICY sql_queries_project_policy ON sql_queries
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = sql_queries.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = sql_queries.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
	`

	_, err := ds.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create dashboard tables: %v", err)
	}

	return nil
}
