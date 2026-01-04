package monitoring

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
)

// MetricsService handles application metrics collection
type MetricsService struct {
	dbPool *pgxpool.Pool

	// Prometheus metrics
	requestCount    *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	activeUsers     prometheus.Gauge
	activeProjects  prometheus.Gauge
	apiCallCount    *prometheus.CounterVec
	errorCount      *prometheus.CounterVec

	// Internal metrics
	requestsPerSecond map[string]float64
	mutex             sync.RWMutex
}

// Package-level variables to ensure metrics are only registered once
var (
	once sync.Once

	// Global metric instances
	globalRequestCount    *prometheus.CounterVec
	globalRequestDuration *prometheus.HistogramVec
	globalActiveUsers     prometheus.Gauge
	globalActiveProjects  prometheus.Gauge
	globalAPICallCount    *prometheus.CounterVec
	globalErrorCount      *prometheus.CounterVec
)

// TracingService handles distributed tracing
type TracingService struct {
	tracerProvider *sdktrace.TracerProvider
}

// HealthCheckService provides health check functionality
type HealthCheckService struct {
	dbPool *pgxpool.Pool
}

// NewMetricsService creates a new metrics service
func NewMetricsService(dbPool *pgxpool.Pool) *MetricsService {
	// Initialize the global metrics only once
	once.Do(func() {
		globalRequestCount = promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "http_requests_total",
				Help: "Total number of HTTP requests",
			},
			[]string{"method", "endpoint", "status"},
		)

		globalRequestDuration = promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: "http_request_duration_seconds",
				Help: "HTTP request duration in seconds",
			},
			[]string{"method", "endpoint"},
		)

		globalActiveUsers = promauto.NewGauge(
			prometheus.GaugeOpts{
				Name: "active_users",
				Help: "Number of active users",
			},
		)

		globalActiveProjects = promauto.NewGauge(
			prometheus.GaugeOpts{
				Name: "active_projects",
				Help: "Number of active projects",
			},
		)

		globalAPICallCount = promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "api_calls_total",
				Help: "Total number of API calls",
			},
			[]string{"project_id", "endpoint"},
		)

		globalErrorCount = promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "errors_total",
				Help: "Total number of errors",
			},
			[]string{"type", "endpoint"},
		)
	})

	ms := &MetricsService{
		dbPool:            dbPool,
		requestsPerSecond: make(map[string]float64),
		// Assign the global metrics to this instance
		requestCount:    globalRequestCount,
		requestDuration: globalRequestDuration,
		activeUsers:     globalActiveUsers,
		activeProjects:  globalActiveProjects,
		apiCallCount:    globalAPICallCount,
		errorCount:      globalErrorCount,
	}

	return ms
}

// MetricsMiddleware provides metrics collection middleware
func (ms *MetricsService) MetricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// Process request
		c.Next()

		// Record metrics
		duration := time.Since(start).Seconds()

		// Increment request counter
		ms.requestCount.WithLabelValues(
			c.Request.Method,
			c.FullPath(),
			fmt.Sprintf("%d", c.Writer.Status()),
		).Inc()

		// Record request duration
		ms.requestDuration.WithLabelValues(
			c.Request.Method,
			c.FullPath(),
		).Observe(duration)

		// Increment API call counter if it's an API endpoint
		if ms.isAPIEndpoint(c.FullPath()) {
			projectID, exists := c.Get("project_id")
			if exists {
				projectIDStr, ok := projectID.(string)
				if ok {
					ms.apiCallCount.WithLabelValues(
						projectIDStr,
						c.FullPath(),
					).Inc()
				}
			}
		}

		// Record errors
		if c.Writer.Status() >= 400 {
			ms.errorCount.WithLabelValues(
				"http_error",
				c.FullPath(),
			).Inc()
		}
	}
}

// isAPIEndpoint checks if the endpoint is an API endpoint
func (ms *MetricsService) isAPIEndpoint(path string) bool {
	return strings.HasPrefix(path, "/api/")
}

// GetMetrics returns current metrics
func (ms *MetricsService) GetMetrics() map[string]interface{} {
	metrics := make(map[string]interface{})

	// Get active users count
	activeUsers, err := ms.getActiveUsersCount()
	if err == nil {
		metrics["active_users"] = activeUsers
	}

	// Get active projects count
	activeProjects, err := ms.getActiveProjectsCount()
	if err == nil {
		metrics["active_projects"] = activeProjects
	}

	// Get request rate per second
	ms.mutex.RLock()
	requestRates := make(map[string]float64)
	for k, v := range ms.requestsPerSecond {
		requestRates[k] = v
	}
	ms.mutex.RUnlock()

	metrics["request_rates_per_second"] = requestRates

	return metrics
}

// getActiveUsersCount gets the count of active users (last 5 minutes)
func (ms *MetricsService) getActiveUsersCount() (int, error) {
	query := `
		SELECT COUNT(DISTINCT user_id)
		FROM user_sessions
		WHERE last_activity > NOW() - INTERVAL '5 minutes'
	`

	var count int
	err := ms.dbPool.QueryRow(context.Background(), query).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// getActiveProjectsCount gets the count of active projects (last 5 minutes)
func (ms *MetricsService) getActiveProjectsCount() (int, error) {
	query := `
		SELECT COUNT(DISTINCT project_id)
		FROM project_usage
		WHERE created_at > NOW() - INTERVAL '5 minutes'
	`

	var count int
	err := ms.dbPool.QueryRow(context.Background(), query).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// UpdateActiveUsers updates the active users gauge
func (ms *MetricsService) UpdateActiveUsers() {
	count, err := ms.getActiveUsersCount()
	if err == nil {
		ms.activeUsers.Set(float64(count))
	}
}

// UpdateActiveProjects updates the active projects gauge
func (ms *MetricsService) UpdateActiveProjects() {
	count, err := ms.getActiveProjectsCount()
	if err == nil {
		ms.activeProjects.Set(float64(count))
	}
}

// NewTracingService creates a new tracing service
func NewTracingService(serviceName string, collectorEndpoint string) (*TracingService, error) {
	// Create gRPC trace exporter
	traceExporter, err := otlptracegrpc.New(
		context.Background(),
		otlptracegrpc.WithInsecure(),
		otlptracegrpc.WithEndpoint(collectorEndpoint),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create trace exporter: %v", err)
	}

	// Create resource
	res, err := resource.New(context.Background(),
		resource.WithAttributes(
			semconv.ServiceNameKey.String(serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %v", err)
	}

	// Create tracer provider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
	)

	// Set global trace provider
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	ts := &TracingService{
		tracerProvider: tp,
	}

	return ts, nil
}

// Close shuts down the tracing service
func (ts *TracingService) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	return ts.tracerProvider.Shutdown(ctx)
}

// NewHealthCheckService creates a new health check service
func NewHealthCheckService(dbPool *pgxpool.Pool) *HealthCheckService {
	return &HealthCheckService{
		dbPool: dbPool,
	}
}

// HealthCheckHandler handles health check requests
func (hcs *HealthCheckService) HealthCheckHandler(c *gin.Context) {
	health := map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now(),
		"checks":    make(map[string]interface{}),
	}

	// Check database connectivity
	dbHealthy := hcs.checkDatabaseHealth()
	health["checks"].(map[string]interface{})["database"] = map[string]interface{}{
		"status": dbHealthy,
		"message": func() string {
			if dbHealthy {
				return "Database connection OK"
			}
			return "Database connection failed"
		}(),
	}

	// Check if all required services are healthy
	allHealthy := dbHealthy

	if !allHealthy {
		health["status"] = "unhealthy"
		c.JSON(http.StatusServiceUnavailable, health)
		return
	}

	c.JSON(http.StatusOK, health)
}

// checkDatabaseHealth checks if the database is accessible
func (hcs *HealthCheckService) checkDatabaseHealth() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Execute a simple query to check database connectivity
	var result int
	err := hcs.dbPool.QueryRow(ctx, "SELECT 1").Scan(&result)
	return err == nil
}

// LivenessHandler handles liveness probe requests
func (hcs *HealthCheckService) LivenessHandler(c *gin.Context) {
	// For liveness, we just check if the service is running
	c.JSON(http.StatusOK, gin.H{
		"status":    "alive",
		"timestamp": time.Now(),
	})
}

// ReadinessHandler handles readiness probe requests
func (hcs *HealthCheckService) ReadinessHandler(c *gin.Context) {
	ready := hcs.checkDatabaseHealth()

	if !ready {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status":    "not_ready",
			"timestamp": time.Now(),
			"reason":    "database_not_accessible",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "ready",
		"timestamp": time.Now(),
	})
}

// MetricsHandler serves Prometheus metrics
func (ms *MetricsService) MetricsHandler() gin.HandlerFunc {
	return gin.WrapH(promhttp.Handler())
}

// GetAPIMetrics returns API-specific metrics
func (ms *MetricsService) GetAPIMetrics(projectID string) map[string]interface{} {
	metrics := make(map[string]interface{})

	// Get API call count for the project
	var apiCalls int64
	query := `
		SELECT COUNT(*) 
		FROM api_logs 
		WHERE project_id = $1 AND created_at >= NOW() - INTERVAL '24 hours'
	`

	err := ms.dbPool.QueryRow(context.Background(), query, projectID).Scan(&apiCalls)
	if err == nil {
		metrics["api_calls_last_24h"] = apiCalls
	}

	// Get average response time for the project
	var avgResponseTime float64
	responseTimeQuery := `
		SELECT AVG(response_time_ms) 
		FROM api_logs 
		WHERE project_id = $1 AND created_at >= NOW() - INTERVAL '24 hours'
	`

	err = ms.dbPool.QueryRow(context.Background(), responseTimeQuery, projectID).Scan(&avgResponseTime)
	if err == nil {
		metrics["avg_response_time_ms"] = avgResponseTime
	}

	// Get error rate for the project
	var errorCount, totalCalls int64
	errorQuery := `
		SELECT 
			COUNT(CASE WHEN status_code >= 400 THEN 1 END) as error_count,
			COUNT(*) as total_count
		FROM api_logs 
		WHERE project_id = $1 AND created_at >= NOW() - INTERVAL '24 hours'
	`

	err = ms.dbPool.QueryRow(context.Background(), errorQuery, projectID).Scan(&errorCount, &totalCalls)
	if err == nil {
		if totalCalls > 0 {
			metrics["error_rate"] = float64(errorCount) / float64(totalCalls) * 100
			metrics["total_calls"] = totalCalls
			metrics["error_count"] = errorCount
		} else {
			metrics["error_rate"] = 0.0
			metrics["total_calls"] = 0
			metrics["error_count"] = 0
		}
	}

	return metrics
}

// GetSystemMetrics returns system-wide metrics
func (ms *MetricsService) GetSystemMetrics() map[string]interface{} {
	systemMetrics := make(map[string]interface{})

	// Get system metrics
	systemMetrics["uptime"] = time.Since(startTime).String()

	// Get Go runtime metrics
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	systemMetrics["memory"] = map[string]interface{}{
		"alloc":          m.Alloc,
		"total_alloc":    m.TotalAlloc,
		"sys":            m.Sys,
		"num_gc":         m.NumGC,
		"pause_total_ns": m.PauseTotalNs,
	}

	// Get database connection metrics
	if ms.dbPool != nil {
		stats := ms.dbPool.Stat()
		systemMetrics["database"] = map[string]interface{}{
			"acquired_conns":  stats.AcquiredConns(),
			"available_conns": stats.MaxConns() - stats.AcquiredConns(),
			"total_conns":     stats.AcquiredConns(), // Total active connections
			"max_conns":       stats.MaxConns(),
		}
	}

	return systemMetrics
}

// GetProjectMetrics returns metrics specific to a project
func (ms *MetricsService) GetProjectMetrics(projectID string) map[string]interface{} {
	projectMetrics := make(map[string]interface{})

	// Get API usage for the project
	apiUsage := ms.GetAPIMetrics(projectID)
	projectMetrics["api_usage"] = apiUsage

	// Get storage usage for the project
	storageUsage, err := ms.getStorageUsageForProject(projectID)
	if err != nil {
		// Log the error but continue
		fmt.Printf("Warning: failed to get storage usage: %v\n", err)
	} else {
		projectMetrics["storage_usage"] = storageUsage
	}

	// Get database usage for the project
	dbUsage, err := ms.getDatabaseUsageForProject(projectID)
	if err != nil {
		// Log the error but continue
		fmt.Printf("Warning: failed to get database usage: %v\n", err)
	} else {
		projectMetrics["database_usage"] = dbUsage
	}

	// Get current subscription info
	subscription, err := ms.getSubscriptionForProject(projectID)
	if err != nil {
		// Log the error but continue
		fmt.Printf("Warning: failed to get subscription info: %v\n", err)
	} else {
		projectMetrics["subscription"] = subscription
	}

	return projectMetrics
}

// getStorageUsageForProject gets storage usage for a project
func (ms *MetricsService) getStorageUsageForProject(projectID string) (map[string]interface{}, error) {
	// In a real implementation, you'd query the storage service for usage
	// For now, we'll return a placeholder
	return map[string]interface{}{
		"total_size_bytes": 0,
		"file_count":       0,
		"bucket_count":     0,
	}, nil
}

// getDatabaseUsageForProject gets database usage for a project
func (ms *MetricsService) getDatabaseUsageForProject(projectID string) (map[string]interface{}, error) {
	// In a real implementation, you'd calculate database usage for the project
	// For now, we'll return a placeholder
	return map[string]interface{}{
		"table_count":     0,
		"row_count":       0,
		"data_size_bytes": 0,
	}, nil
}

// getSubscriptionForProject gets subscription information for a project
func (ms *MetricsService) getSubscriptionForProject(projectID string) (map[string]interface{}, error) {
	// In a real implementation, you'd query the subscription service
	// For now, we'll return a placeholder
	return map[string]interface{}{
		"tier":         "free",
		"status":       "active",
		"period_start": time.Now().AddDate(0, -1, 0),
		"period_end":   time.Now().AddDate(0, 1, 0),
	}, nil
}

// startTime stores when the application started
var startTime = time.Now()

// DashboardService provides dashboard and management functionality
type DashboardService struct {
	dbPool         *pgxpool.Pool
	metricsService *MetricsService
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

// NewDashboardService creates a new dashboard service
func NewDashboardService(dbPool *pgxpool.Pool, metricsService *MetricsService) *DashboardService {
	return &DashboardService{
		dbPool:         dbPool,
		metricsService: metricsService,
	}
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

// CreateTable creates a new table
func (ds *DashboardService) CreateTable(projectID uuid.UUID, tableName string, columns []ColumnInfo) error {
	// Validate table name
	if !isValidIdentifier(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Build CREATE TABLE statement
	query := fmt.Sprintf("CREATE TABLE %s (", tableName)

	for i, col := range columns {
		if i > 0 {
			query += ", "
		}

		// Validate column name
		if !isValidIdentifier(col.Name) {
			return fmt.Errorf("invalid column name: %s", col.Name)
		}

		query += fmt.Sprintf("%s %s", col.Name, col.Type)
		if !col.Nullable {
			query += " NOT NULL"
		}
		if col.Default != "" {
			query += fmt.Sprintf(" DEFAULT %s", col.Default)
		}
	}

	query += ")"

	_, err := ds.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create table: %v", err)
	}

	return nil
}

// UpdateTableRow updates a row in a table
func (ds *DashboardService) UpdateTableRow(projectID uuid.UUID, tableName, primaryKeyColumn string, primaryKeyValue interface{}, updates map[string]interface{}) error {
	if !isValidIdentifier(tableName) || !isValidIdentifier(primaryKeyColumn) {
		return fmt.Errorf("invalid table or column name")
	}

	// Build UPDATE statement
	query := fmt.Sprintf("UPDATE %s SET ", tableName)

	setParts := []string{}
	args := []interface{}{}
	argIndex := 1

	for col, val := range updates {
		if !isValidIdentifier(col) {
			return fmt.Errorf("invalid column name: %s", col)
		}

		setParts = append(setParts, fmt.Sprintf("%s = $%d", col, argIndex))
		args = append(args, val)
		argIndex++
	}

	query += strings.Join(setParts, ", ")
	query += fmt.Sprintf(" WHERE %s = $%d", primaryKeyColumn, argIndex)
	args = append(args, primaryKeyValue)

	_, err := ds.dbPool.Exec(context.Background(), query, args...)
	if err != nil {
		return fmt.Errorf("failed to update row: %v", err)
	}

	return nil
}

// DeleteTableRow deletes a row from a table
func (ds *DashboardService) DeleteTableRow(projectID uuid.UUID, tableName, primaryKeyColumn string, primaryKeyValue interface{}) error {
	if !isValidIdentifier(tableName) || !isValidIdentifier(primaryKeyColumn) {
		return fmt.Errorf("invalid table or column name")
	}

	query := fmt.Sprintf("DELETE FROM %s WHERE %s = $1", tableName, primaryKeyColumn)

	_, err := ds.dbPool.Exec(context.Background(), query, primaryKeyValue)
	if err != nil {
		return fmt.Errorf("failed to delete row: %v", err)
	}

	return nil
}

// InsertTableRow inserts a new row into a table
func (ds *DashboardService) InsertTableRow(projectID uuid.UUID, tableName string, rowData map[string]interface{}) error {
	if !isValidIdentifier(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	// Build INSERT statement
	query := fmt.Sprintf("INSERT INTO %s (", tableName)

	columns := []string{}
	values := []string{}
	args := []interface{}{}
	argIndex := 1

	for col, val := range rowData {
		if !isValidIdentifier(col) {
			return fmt.Errorf("invalid column name: %s", col)
		}

		columns = append(columns, col)
		values = append(values, fmt.Sprintf("$%d", argIndex))
		args = append(args, val)
		argIndex++
	}

	query += strings.Join(columns, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")"

	_, err := ds.dbPool.Exec(context.Background(), query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert row: %v", err)
	}

	return nil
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

// RunAPITest runs an API test and returns the result
func (ds *DashboardService) RunAPITest(testID uuid.UUID) (*APITestResult, error) {
	// Get the test from database
	test, err := ds.GetAPITest(testID)
	if err != nil {
		return nil, fmt.Errorf("failed to get API test: %v", err)
	}

	// Create HTTP request
	req, err := http.NewRequest(test.Method, test.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %v", err)
	}

	// Set headers
	for key, value := range test.Headers {
		req.Header.Set(key, value)
	}

	// Set query parameters
	q := req.URL.Query()
	for key, value := range test.QueryParams {
		q.Set(key, value)
	}
	req.URL.RawQuery = q.Encode()

	// Set body if present
	if test.Body != nil {
		jsonBody, err := json.Marshal(test.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %v", err)
		}
		req.Body = ioutil.NopCloser(bytes.NewBuffer(jsonBody))
		req.Header.Set("Content-Type", "application/json")
	}

	// Execute request
	client := &http.Client{Timeout: 30 * time.Second}
	startTime := time.Now()
	resp, err := client.Do(req)
	duration := time.Since(startTime)

	if err != nil {
		result := &APITestResult{
			Error:      err.Error(),
			DurationMs: duration.Milliseconds(),
			Timestamp:  time.Now(),
		}

		// Update the test with the result
		ds.updateAPITestResult(testID, result)

		return result, nil
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		result := &APITestResult{
			StatusCode: resp.StatusCode,
			Error:      fmt.Sprintf("failed to read response body: %v", err),
			DurationMs: duration.Milliseconds(),
			Timestamp:  time.Now(),
		}

		// Update the test with the result
		ds.updateAPITestResult(testID, result)

		return result, nil
	}

	// Parse response body as JSON if possible
	var parsedBody interface{}
	if err := json.Unmarshal(respBody, &parsedBody); err != nil {
		// If not JSON, return as string
		parsedBody = string(respBody)
	}

	// Get response headers
	respHeaders := make(map[string]string)
	for key, values := range resp.Header {
		if len(values) > 0 {
			respHeaders[key] = values[0]
		}
	}

	result := &APITestResult{
		StatusCode: resp.StatusCode,
		Headers:    respHeaders,
		Body:       parsedBody,
		DurationMs: duration.Milliseconds(),
		Timestamp:  time.Now(),
	}

	// Update the test with the result
	ds.updateAPITestResult(testID, result)

	return result, nil
}

// updateAPITestResult updates an API test with the latest result
func (ds *DashboardService) updateAPITestResult(testID uuid.UUID, result *APITestResult) {
	// In a real implementation, you would update the database
	// For now, we'll just log it
}

// GetAPITest retrieves an API test by ID
func (ds *DashboardService) GetAPITest(testID uuid.UUID) (*APITest, error) {
	query := `
		SELECT id, project_id, name, url, method, headers, query_params, body, created_at, last_run_at
		FROM api_tests
		WHERE id = $1
	`

	var test APITest
	var headersJSON, queryParamsJSON, bodyJSON []byte
	var lastRunAt *time.Time

	err := ds.dbPool.QueryRow(context.Background(), query, testID).Scan(
		&test.ID, &test.ProjectID, &test.Name, &test.URL, &test.Method,
		&headersJSON, &queryParamsJSON, &bodyJSON, &test.CreatedAt, &lastRunAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get API test: %v", err)
	}

	err = json.Unmarshal(headersJSON, &test.Headers)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal headers: %v", err)
	}

	err = json.Unmarshal(queryParamsJSON, &test.QueryParams)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal query params: %v", err)
	}

	err = json.Unmarshal(bodyJSON, &test.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal body: %v", err)
	}

	test.LastRunAt = lastRunAt

	return &test, nil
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

		err := rows.Scan(&alert.ID, &alert.Name, &alert.Severity, &alert.Status, &createdAt)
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

// ErrorTrackingService handles centralized error tracking and monitoring
type ErrorTrackingService struct {
	dbPool *pgxpool.Pool
}

// ErrorEvent represents a tracked error
type ErrorEvent struct {
	ID          uuid.UUID              `json:"id"`
	ProjectID   *uuid.UUID             `json:"project_id,omitempty"`
	Service     string                 `json:"service"`
	ErrorClass  string                 `json:"error_class"` // Type of error (e.g., "DatabaseError", "AuthenticationError")
	Message     string                 `json:"message"`
	StackTrace  string                 `json:"stack_trace"`
	Context     map[string]interface{} `json:"context"`
	Environment string                 `json:"environment"`
	Severity    string                 `json:"severity"` // info, warning, error, critical
	Tags        []string               `json:"tags"`
	Fingerprint string                 `json:"fingerprint"` // Hash to group similar errors
	Count       int                    `json:"count"`       // How many times this error occurred
	FirstSeen   time.Time              `json:"first_seen"`
	LastSeen    time.Time              `json:"last_seen"`
	Resolved    bool                   `json:"resolved"`
	ResolvedAt  *time.Time             `json:"resolved_at,omitempty"`
	UserID      *uuid.UUID             `json:"user_id,omitempty"`
	RequestID   *string                `json:"request_id,omitempty"`
	URL         *string                `json:"url,omitempty"`
	UserAgent   *string                `json:"user_agent,omitempty"`
	IPAddress   *string                `json:"ip_address,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
}

// NewErrorTrackingService creates a new error tracking service
func NewErrorTrackingService(dbPool *pgxpool.Pool) *ErrorTrackingService {
	return &ErrorTrackingService{
		dbPool: dbPool,
	}
}

// CaptureError captures an error for tracking
func (ets *ErrorTrackingService) CaptureError(err error, context map[string]interface{}) error {
	return ets.CaptureErrorWithProject(nil, err, context)
}

// CaptureErrorWithProject captures an error associated with a specific project
func (ets *ErrorTrackingService) CaptureErrorWithProject(projectID *uuid.UUID, err error, context map[string]interface{}) error {
	if err == nil {
		return nil // Don't track nil errors
	}

	// Create error event
	event := &ErrorEvent{
		ID:          uuid.New(),
		ProjectID:   projectID,
		Service:     "gospabase-api",
		ErrorClass:  getErrorClass(err),
		Message:     err.Error(),
		StackTrace:  getStackTrace(),
		Context:     context,
		Environment: "production", // This would be configurable in real implementation
		Severity:    "error",      // Default severity
		Tags:        []string{"error"},
		Fingerprint: generateFingerprint(err.Error()),
		Count:       1,
		FirstSeen:   time.Now(),
		LastSeen:    time.Now(),
		Resolved:    false,
		CreatedAt:   time.Now(),
	}

	// Determine severity based on error class
	event.Severity = determineSeverity(event.ErrorClass)

	// Insert or update the error event in the database
	err = ets.storeErrorEvent(event)
	if err != nil {
		return fmt.Errorf("failed to store error event: %v", err)
	}

	return nil
}

// storeErrorEvent stores an error event in the database
func (ets *ErrorTrackingService) storeErrorEvent(event *ErrorEvent) error {
	// Check if an error with this fingerprint already exists
	var existingID uuid.UUID
	var existingCount int
	var existingLastSeen time.Time

	queryCheck := `
		SELECT id, count, last_seen
		FROM error_events
		WHERE fingerprint = $1
		ORDER BY last_seen DESC
		LIMIT 1
	`

	err := ets.dbPool.QueryRow(context.Background(), queryCheck, event.Fingerprint).Scan(
		&existingID, &existingCount, &existingLastSeen,
	)

	if err == nil {
		// Update existing error event
		queryUpdate := `
			UPDATE error_events
			SET count = count + 1,
				last_seen = $1,
				context = $2
			WHERE id = $3
		`

		_, err = ets.dbPool.Exec(context.Background(), queryUpdate,
			event.LastSeen, event.Context, existingID,
		)
		if err != nil {
			return fmt.Errorf("failed to update error event: %v", err)
		}
	} else {
		// Insert new error event
		queryInsert := `
			INSERT INTO error_events (
				id, project_id, service, error_class, message, stack_trace, context,
				environment, severity, tags, fingerprint, count, first_seen, last_seen,
				resolved, resolved_at, user_id, request_id, url, user_agent, ip_address
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		`

		_, err = ets.dbPool.Exec(context.Background(), queryInsert,
			event.ID, event.ProjectID, event.Service, event.ErrorClass, event.Message,
			event.StackTrace, event.Context, event.Environment, event.Severity,
			event.Tags, event.Fingerprint, event.Count, event.FirstSeen, event.LastSeen,
			event.Resolved, event.ResolvedAt, event.UserID, event.RequestID,
			event.URL, event.UserAgent, event.IPAddress,
		)
		if err != nil {
			return fmt.Errorf("failed to insert error event: %v", err)
		}
	}

	return nil
}

// getErrorClass extracts the error class from an error
func getErrorClass(err error) string {
	if err == nil {
		return "NilError"
	}

	errStr := err.Error()

	// Map common error patterns to classes
	switch {
	case strings.Contains(errStr, "connection refused"):
		return "ConnectionRefusedError"
	case strings.Contains(errStr, "timeout"):
		return "TimeoutError"
	case strings.Contains(errStr, "duplicate key"):
		return "DuplicateKeyError"
	case strings.Contains(errStr, "foreign key"):
		return "ForeignKeyConstraintError"
	case strings.Contains(errStr, "check constraint"):
		return "CheckConstraintError"
	case strings.Contains(errStr, "unique constraint"):
		return "UniqueConstraintError"
	case strings.Contains(errStr, "authentication"):
		return "AuthenticationError"
	case strings.Contains(errStr, "authorization"):
		return "AuthorizationError"
	case strings.Contains(errStr, "database"):
		return "DatabaseError"
	case strings.Contains(errStr, "validation"):
		return "ValidationError"
	default:
		return "GeneralError"
	}
}

// getStackTrace gets the current stack trace
func getStackTrace() string {
	buf := make([]byte, 1024)
	for {
		n := runtime.Stack(buf, false)
		if n < len(buf) {
			return string(buf[:n])
		}
		buf = make([]byte, 2*len(buf))
	}
}

// generateFingerprint creates a consistent fingerprint for similar errors
func generateFingerprint(message string) string {
	// In a real implementation, you'd use a more sophisticated algorithm
	// For now, we'll just return a simple hash of the error class and message
	return fmt.Sprintf("%s:%s", getErrorClass(fmt.Errorf(message)), message)
}

// determineSeverity determines the severity based on error class
func determineSeverity(errorClass string) string {
	switch errorClass {
	case "ConnectionRefusedError", "TimeoutError", "DatabaseError":
		return "critical"
	case "AuthenticationError", "AuthorizationError", "ValidationError":
		return "error"
	case "ForeignKeyConstraintError", "UniqueConstraintError":
		return "warning"
	default:
		return "error"
	}
}

// CreateErrorTrackingTable creates the error tracking table
func (ets *ErrorTrackingService) CreateErrorTrackingTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS error_events (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID,
			service VARCHAR(255) NOT NULL,
			error_class VARCHAR(255) NOT NULL,
			message TEXT NOT NULL,
			stack_trace TEXT,
			context JSONB,
			environment VARCHAR(50) DEFAULT 'production',
			severity VARCHAR(20) DEFAULT 'error',
			tags TEXT[] DEFAULT '{}',
			fingerprint VARCHAR(64) NOT NULL,
			count INTEGER DEFAULT 1,
			first_seen TIMESTAMP NOT NULL,
			last_seen TIMESTAMP NOT NULL,
			resolved BOOLEAN DEFAULT FALSE,
			resolved_at TIMESTAMP,
			user_id UUID,
			request_id VARCHAR(64),
			url TEXT,
			user_agent TEXT,
			ip_address INET,
			created_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE INDEX IF NOT EXISTS idx_error_events_project_id ON error_events(project_id);
		CREATE INDEX IF NOT EXISTS idx_error_events_fingerprint ON error_events(fingerprint);
		CREATE INDEX IF NOT EXISTS idx_error_events_last_seen ON error_events(last_seen);
		CREATE INDEX IF NOT EXISTS idx_error_events_severity ON error_events(severity);
		CREATE INDEX IF NOT EXISTS idx_error_events_resolved ON error_events(resolved);
		CREATE INDEX IF NOT EXISTS idx_error_events_created_at ON error_events(created_at);
		
		-- Enable RLS
		ALTER TABLE error_events ENABLE ROW LEVEL SECURITY;
		
		-- Create RLS policy
		CREATE POLICY error_events_project_policy ON error_events
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = error_events.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = error_events.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
	`

	_, err := ets.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create error tracking table: %v", err)
	}

	return nil
}

// GetProjectErrors retrieves errors for a specific project
func (ets *ErrorTrackingService) GetProjectErrors(projectID uuid.UUID, limit int, offset int) ([]*ErrorEvent, error) {
	query := `
		SELECT id, project_id, service, error_class, message, stack_trace, context,
		       environment, severity, tags, fingerprint, count, first_seen, last_seen,
		       resolved, resolved_at, user_id, request_id, url, user_agent, ip_address, created_at
		FROM error_events
		WHERE project_id = $1
		ORDER BY last_seen DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := ets.dbPool.Query(context.Background(), query, projectID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get project errors: %v", err)
	}
	defer rows.Close()

	var errors []*ErrorEvent
	for rows.Next() {
		var event ErrorEvent
		var contextData map[string]interface{}
		var tags []string
		var stackTrace, environment, severity, fingerprint *string
		var resolvedAt, userID *uuid.UUID
		var requestID, url, userAgent, ipAddress *string

		err := rows.Scan(
			&event.ID, &event.ProjectID, &event.Service, &event.ErrorClass, &event.Message,
			&stackTrace, &contextData, &environment, &severity, &tags,
			&fingerprint, &event.Count, &event.FirstSeen, &event.LastSeen,
			&event.Resolved, &resolvedAt, &userID, &requestID, &url, &userAgent, &ipAddress, &event.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan error event: %v", err)
		}

		if stackTrace != nil {
			event.StackTrace = *stackTrace
		}
		if environment != nil {
			event.Environment = *environment
		}
		if severity != nil {
			event.Severity = *severity
		}
		if fingerprint != nil {
			event.Fingerprint = *fingerprint
		}

		event.Context = contextData
		event.Tags = tags

		if resolvedAt != nil {
			event.ResolvedAt = resolvedAt
		}
		if userID != nil {
			event.UserID = userID
		}
		if requestID != nil {
			event.RequestID = requestID
		}
		if url != nil {
			event.URL = url
		}
		if userAgent != nil {
			event.UserAgent = userAgent
		}
		if ipAddress != nil {
			event.IPAddress = ipAddress
		}

		errors = append(errors, &event)
	}

	return errors, nil
}

// ResolveError marks an error as resolved
func (ets *ErrorTrackingService) ResolveError(errorID uuid.UUID) error {
	query := `
		UPDATE error_events
		SET resolved = true, resolved_at = $1
		WHERE id = $2
	`

	_, err := ets.dbPool.Exec(context.Background(), query, time.Now(), errorID)
	if err != nil {
		return fmt.Errorf("failed to resolve error: %v", err)
	}

	return nil
}

// GetErrorStats gets error statistics for a project
func (ets *ErrorTrackingService) GetErrorStats(projectID uuid.UUID, days int) (map[string]interface{}, error) {
	query := `
		SELECT 
			COUNT(*) as total_errors,
			COUNT(CASE WHEN severity = 'critical' THEN 1 END) as critical_errors,
			COUNT(CASE WHEN severity = 'error' THEN 1 END) as error_errors,
			COUNT(CASE WHEN severity = 'warning' THEN 1 END) as warning_errors,
			COUNT(CASE WHEN severity = 'info' THEN 1 END) as info_errors,
			COUNT(CASE WHEN resolved = false THEN 1 END) as unresolved_errors
		FROM error_events
		WHERE project_id = $1
		  AND created_at >= NOW() - INTERVAL '1 day' * $2
	`

	var totalErrors, criticalErrors, errorErrors, warningErrors, infoErrors, unresolvedErrors int64

	err := ets.dbPool.QueryRow(context.Background(), query, projectID, days).Scan(
		&totalErrors, &criticalErrors, &errorErrors, &warningErrors, &infoErrors, &unresolvedErrors,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get error stats: %v", err)
	}

	stats := map[string]interface{}{
		"total_errors":      totalErrors,
		"critical_errors":   criticalErrors,
		"error_errors":      errorErrors,
		"warning_errors":    warningErrors,
		"info_errors":       infoErrors,
		"unresolved_errors": unresolvedErrors,
		"resolution_rate":   0.0,
	}

	if totalErrors > 0 {
		stats["resolution_rate"] = float64(totalErrors-unresolvedErrors) / float64(totalErrors) * 100
	}

	return stats, nil
}

// AlertService manages alerts for metrics and errors
type AlertService struct {
	dbPool         *pgxpool.Pool
	metricsService *MetricsService
	errorService   *ErrorTrackingService
}

// Alert represents an alert configuration
type Alert struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ProjectID   uuid.UUID `json:"project_id"`
	Condition   string    `json:"condition"` // The condition that triggers the alert
	Threshold   float64   `json:"threshold"` // Threshold value for comparison
	Severity    string    `json:"severity"`  // info, warning, error, critical
	Channels    []string  `json:"channels"`  // Where to send alerts (webhook, email, etc.)
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// AlertEvent represents a triggered alert
type AlertEvent struct {
	ID         uuid.UUID  `json:"id"`
	AlertID    uuid.UUID  `json:"alert_id"`
	ProjectID  uuid.UUID  `json:"project_id"`
	Message    string     `json:"message"`
	Severity   string     `json:"severity"`
	Status     string     `json:"status"`    // triggered, acknowledged, resolved
	Value      float64    `json:"value"`     // Value that triggered the alert
	Threshold  float64    `json:"threshold"` // Threshold that was crossed
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

// NewAlertService creates a new alert service
func NewAlertService(dbPool *pgxpool.Pool, metricsService *MetricsService, errorService *ErrorTrackingService) *AlertService {
	return &AlertService{
		dbPool:         dbPool,
		metricsService: metricsService,
		errorService:   errorService,
	}
}

// CreateAlert creates a new alert configuration
func (as *AlertService) CreateAlert(name, description string, projectID uuid.UUID, condition string, threshold float64, severity string, channels []string) (*Alert, error) {
	alert := &Alert{
		ID:          uuid.New(),
		Name:        name,
		Description: description,
		ProjectID:   projectID,
		Condition:   condition,
		Threshold:   threshold,
		Severity:    severity,
		Channels:    channels,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	query := `
		INSERT INTO alerts (
			id, name, description, project_id, condition, threshold, severity, channels, enabled, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, name, description, project_id, condition, threshold, severity, channels, enabled, created_at, updated_at
	`

	var channelsArray []string
	err := as.dbPool.QueryRow(context.Background(), query,
		alert.ID, alert.Name, alert.Description, alert.ProjectID,
		alert.Condition, alert.Threshold, alert.Severity, channelsArray,
		alert.Enabled, alert.CreatedAt, alert.UpdatedAt,
	).Scan(
		&alert.ID, &alert.Name, &alert.Description, &alert.ProjectID,
		&alert.Condition, &alert.Threshold, &alert.Severity, &alert.Channels,
		&alert.Enabled, &alert.CreatedAt, &alert.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create alert: %v", err)
	}

	return alert, nil
}

// CheckAlerts checks all active alerts to see if they should be triggered
func (as *AlertService) CheckAlerts() error {
	query := `
		SELECT id, name, project_id, condition, threshold, severity, channels
		FROM alerts
		WHERE enabled = true
	`

	rows, err := as.dbPool.Query(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to get alerts: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var alertID uuid.UUID
		var name string
		var projectID uuid.UUID
		var condition string
		var threshold float64
		var severity string
		var channels []string

		err := rows.Scan(&alertID, &name, &projectID, &condition, &threshold, &severity, &channels)
		if err != nil {
			continue // Skip this alert if there's an error
		}

		// Evaluate the alert condition
		triggered, currentValue, err := as.evaluateAlertCondition(condition, projectID)
		if err != nil {
			continue // Skip this alert if evaluation fails
		}

		if triggered {
			// Create an alert event
			alertEvent := &AlertEvent{
				ID:        uuid.New(),
				AlertID:   alertID,
				ProjectID: projectID,
				Message:   fmt.Sprintf("Alert '%s' triggered with value %.2f (threshold: %.2f)", name, currentValue, threshold),
				Severity:  severity,
				Status:    "triggered",
				Value:     currentValue,
				Threshold: threshold,
				CreatedAt: time.Now(),
			}

			// Save the alert event
			err = as.saveAlertEvent(alertEvent)
			if err != nil {
				continue // Just skip saving if it fails
			}

			// Send notifications to configured channels
			as.sendAlertNotifications(alertEvent, channels)
		}
	}

	return nil
}

// evaluateAlertCondition evaluates an alert condition
func (as *AlertService) evaluateAlertCondition(condition string, projectID uuid.UUID) (bool, float64, error) {
	// This is a simplified implementation - in a real system, you'd have a more
	// sophisticated rule engine to evaluate conditions
	switch condition {
	case "api_response_time_avg > threshold":
		metrics := as.metricsService.GetAPIMetrics(projectID.String())
		if avgTime, exists := metrics["avg_response_time_ms"]; exists {
			if avgTimeFloat, ok := avgTime.(float64); ok {
				return avgTimeFloat > 1000, avgTimeFloat, nil // If avg response time > 1000ms
			}
		}
	case "api_error_rate > threshold":
		metrics := as.metricsService.GetAPIMetrics(projectID.String())
		if errorRate, exists := metrics["error_rate"]; exists {
			if errorRateFloat, ok := errorRate.(float64); ok {
				return errorRateFloat > 5, errorRateFloat, nil // If error rate > 5%
			}
		}
	case "function_error_count > threshold":
		// Get function error count
		query := `
			SELECT COUNT(*) 
			FROM function_logs 
			WHERE project_id = $1 
			  AND status = 'error' 
			  AND created_at >= NOW() - INTERVAL '1 hour'
		`

		var errorCount int64
		err := as.dbPool.QueryRow(context.Background(), query, projectID).Scan(&errorCount)
		if err != nil {
			return false, 0, err
		}

		return float64(errorCount) > 10, float64(errorCount), nil // If more than 10 errors in last hour
	}

	// For now, return false if condition doesn't match
	return false, 0, nil
}

// saveAlertEvent saves an alert event to the database
func (as *AlertService) saveAlertEvent(alertEvent *AlertEvent) error {
	query := `
		INSERT INTO alert_events (
			id, alert_id, project_id, message, severity, status, value, threshold, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := as.dbPool.Exec(context.Background(), query,
		alertEvent.ID, alertEvent.AlertID, alertEvent.ProjectID,
		alertEvent.Message, alertEvent.Severity, alertEvent.Status,
		alertEvent.Value, alertEvent.Threshold, alertEvent.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to save alert event: %v", err)
	}

	return nil
}

// sendAlertNotifications sends notifications to configured channels
func (as *AlertService) sendAlertNotifications(alertEvent *AlertEvent, channels []string) {
	for _, channel := range channels {
		switch channel {
		case "webhook":
			as.sendWebhookNotification(alertEvent)
		case "email":
			as.sendEmailNotification(alertEvent)
		case "slack":
			as.sendSlackNotification(alertEvent)
		}
	}
}

// sendWebhookNotification sends an alert to a webhook
func (as *AlertService) sendWebhookNotification(alertEvent *AlertEvent) {
	// In a real implementation, you'd send the alert to a configured webhook
	// For now, we'll just log it
	fmt.Printf("Webhook notification: %s\n", alertEvent.Message)
}

// sendEmailNotification sends an alert via email
func (as *AlertService) sendEmailNotification(alertEvent *AlertEvent) {
	// In a real implementation, you'd send an email
	// For now, we'll just log it
	fmt.Printf("Email notification: %s\n", alertEvent.Message)
}

// sendSlackNotification sends an alert to Slack
func (as *AlertService) sendSlackNotification(alertEvent *AlertEvent) {
	// In a real implementation, you'd send to a Slack webhook
	// For now, we'll just log it
	fmt.Printf("Slack notification: %s\n", alertEvent.Message)
}

// CreateAlertTables creates the necessary tables for alerting
func (as *AlertService) CreateAlertTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS alerts (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name VARCHAR(255) NOT NULL,
			description TEXT,
			project_id UUID NOT NULL,
			condition TEXT NOT NULL,
			threshold DOUBLE PRECISION NOT NULL,
			severity VARCHAR(20) NOT NULL DEFAULT 'warning',
			channels TEXT[] DEFAULT '{}',
			enabled BOOLEAN DEFAULT TRUE,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE TABLE IF NOT EXISTS alert_events (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			alert_id UUID NOT NULL,
			project_id UUID NOT NULL,
			message TEXT NOT NULL,
			severity VARCHAR(20) NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'triggered',
			value DOUBLE PRECISION,
			threshold DOUBLE PRECISION,
			created_at TIMESTAMP DEFAULT NOW(),
			resolved_at TIMESTAMP
		);
		
		CREATE INDEX IF NOT EXISTS idx_alerts_project_id ON alerts(project_id);
		CREATE INDEX IF NOT EXISTS idx_alert_events_project_id ON alert_events(project_id);
		CREATE INDEX IF NOT EXISTS idx_alert_events_alert_id ON alert_events(alert_id);
		CREATE INDEX IF NOT EXISTS idx_alert_events_status ON alert_events(status);
		CREATE INDEX IF NOT EXISTS idx_alert_events_created_at ON alert_events(created_at);
		
		-- Enable RLS
		ALTER TABLE alerts ENABLE ROW LEVEL SECURITY;
		ALTER TABLE alert_events ENABLE ROW LEVEL SECURITY;
		
		-- Create RLS policies
		CREATE POLICY alerts_project_policy ON alerts
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = alerts.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = alerts.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
		
		CREATE POLICY alert_events_project_policy ON alert_events
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = alert_events.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = alert_events.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
	`

	_, err := as.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create alert tables: %v", err)
	}

	return nil
}
