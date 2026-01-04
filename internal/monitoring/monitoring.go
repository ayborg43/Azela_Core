package monitoring

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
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
	mutex           sync.RWMutex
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
		dbPool: dbPool,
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
				ms.apiCallCount.WithLabelValues(
					projectID.(string),
					c.FullPath(),
				).Inc()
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
		FROM project_usage 
		WHERE project_id = $1 AND resource = 'api_calls' 
		AND created_at >= NOW() - INTERVAL '24 hours'
	`
	
	err := ms.dbPool.QueryRow(context.Background(), query, projectID).Scan(&apiCalls)
	if err == nil {
		metrics["api_calls_last_24h"] = apiCalls
	}
	
	// Get average response time for the project
	var avgResponseTime float64
	responseTimeQuery := `
		SELECT AVG(value) 
		FROM project_usage 
		WHERE project_id = $1 AND resource = 'response_time_ms' 
		AND created_at >= NOW() - INTERVAL '24 hours'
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
		metrics["error_rate"] = float64(errorCount) / float64(totalCalls) * 100
		metrics["total_calls"] = totalCalls
		metrics["error_count"] = errorCount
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
		"alloc":     m.Alloc,
		"total_alloc": m.TotalAlloc,
		"sys":       m.Sys,
		"num_gc":    m.NumGC,
		"pause_total_ns": m.PauseTotalNs,
	}
	
	// Get database connection metrics
	if ms.dbPool != nil {
		stats := ms.dbPool.Stat()
		systemMetrics["database"] = map[string]interface{}{
			"acquired_conns": stats.AcquiredConns(),
			"available_conns": stats.MaxConns() - stats.AcquiredConns(),
			"total_conns":    stats.AcquiredConns(), // Total active connections
			"max_conns":      stats.MaxConns(),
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
		"file_count": 0,
		"bucket_count": 0,
	}, nil
}

// getDatabaseUsageForProject gets database usage for a project
func (ms *MetricsService) getDatabaseUsageForProject(projectID string) (map[string]interface{}, error) {
	// In a real implementation, you'd calculate database usage for the project
	// For now, we'll return a placeholder
	return map[string]interface{}{
		"table_count": 0,
		"row_count": 0,
		"data_size_bytes": 0,
	}, nil
}

// getSubscriptionForProject gets subscription information for a project
func (ms *MetricsService) getSubscriptionForProject(projectID string) (map[string]interface{}, error) {
	// In a real implementation, you'd query the subscription service
	// For now, we'll return a placeholder
	return map[string]interface{}{
		"tier": "free",
		"status": "active",
		"period_start": time.Now().AddDate(0, -1, 0),
		"period_end": time.Now().AddDate(0, 1, 0),
	}, nil
}

// startTime stores when the application started
var startTime = time.Now()