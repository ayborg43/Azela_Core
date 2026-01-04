package functions

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// FunctionMetrics represents metrics for a specific function execution
type FunctionMetrics struct {
	ID              uuid.UUID   `json:"id"`
	FunctionID      uuid.UUID   `json:"function_id"`
	FunctionName    string      `json:"function_name"`
	ExecutionTimeMs int64       `json:"execution_time_ms"`
	Status          string      `json:"status"` // success, error, timeout
	Error           string      `json:"error,omitempty"`
	ExecutedAt      time.Time   `json:"executed_at"`
	RequestPayload  interface{} `json:"request_payload,omitempty"`
	ResponsePayload interface{} `json:"response_payload,omitempty"`
}

// FunctionMonitoringService handles function monitoring and metrics collection
type FunctionMonitoringService struct {
	dbPool *pgxpool.Pool

	// Prometheus metrics
	functionExecutionCount    *prometheus.CounterVec
	functionExecutionDuration *prometheus.HistogramVec
	functionErrorCount        *prometheus.CounterVec
	activeFunctionExecutions  prometheus.Gauge
}

// NewFunctionMonitoringService creates a new function monitoring service
func NewFunctionMonitoringService(dbPool *pgxpool.Pool) *FunctionMonitoringService {
	service := &FunctionMonitoringService{
		dbPool: dbPool,
	}

	// Initialize Prometheus metrics
	service.functionExecutionCount = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "function_executions_total",
			Help: "Total number of function executions",
		},
		[]string{"function_id", "function_name", "status"},
	)

	service.functionExecutionDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "function_execution_duration_seconds",
			Help: "Function execution duration in seconds",
		},
		[]string{"function_id", "function_name"},
	)

	service.functionErrorCount = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "function_errors_total",
			Help: "Total number of function errors",
		},
		[]string{"function_id", "function_name", "error_type"},
	)

	service.activeFunctionExecutions = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "active_function_executions",
			Help: "Number of currently active function executions",
		},
	)

	return service
}

// RecordFunctionExecution records metrics for a function execution
func (fms *FunctionMonitoringService) RecordFunctionExecution(functionID uuid.UUID, functionName string, executionTime time.Duration, status string, err error, requestPayload, responsePayload interface{}) error {
	// Create metrics record
	metrics := &FunctionMetrics{
		ID:              uuid.New(),
		FunctionID:      functionID,
		FunctionName:    functionName,
		ExecutionTimeMs: executionTime.Milliseconds(),
		Status:          status,
		ExecutedAt:      time.Now(),
		RequestPayload:  requestPayload,
		ResponsePayload: responsePayload,
	}

	if err != nil {
		metrics.Error = err.Error()
	}

	// Insert into database
	query := `
		INSERT INTO function_metrics (
			id, function_id, function_name, execution_time_ms, 
			status, error_message, executed_at, request_payload, response_payload
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	
	_, dbErr := fms.dbPool.Exec(context.Background(), query,
		metrics.ID, metrics.FunctionID, metrics.FunctionName,
		metrics.ExecutionTimeMs, metrics.Status, metrics.Error,
		metrics.ExecutedAt, metrics.RequestPayload, metrics.ResponsePayload,
	)
	
	if dbErr != nil {
		// Log the error but don't fail the recording
		fmt.Printf("Failed to record function metrics in database: %v\n", dbErr)
	}

	// Update Prometheus metrics
	fms.functionExecutionCount.WithLabelValues(functionID.String(), functionName, status).Inc()
	fms.functionExecutionDuration.WithLabelValues(functionID.String(), functionName).Observe(executionTime.Seconds())

	if status == "error" && err != nil {
		fms.functionErrorCount.WithLabelValues(functionID.String(), functionName, getErrorType(err)).Inc()
	}

	return nil
}

// GetFunctionMetrics retrieves metrics for a specific function
func (fms *FunctionMonitoringService) GetFunctionMetrics(functionID uuid.UUID, limit int, fromTime *time.Time) ([]*FunctionMetrics, error) {
	query := `
		SELECT id, function_id, function_name, execution_time_ms, status, 
		       error_message, executed_at, request_payload, response_payload
		FROM function_metrics
		WHERE function_id = $1
	`
	
	args := []interface{}{functionID}
	argCount := 2
	
	if fromTime != nil {
		query += fmt.Sprintf(" AND executed_at >= $%d", argCount)
		args = append(args, fromTime)
		argCount++
	}
	
	query += fmt.Sprintf(" ORDER BY executed_at DESC LIMIT $%d", argCount)
	args = append(args, limit)
	
	rows, err := fms.dbPool.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query function metrics: %v", err)
	}
	defer rows.Close()
	
	var metricsList []*FunctionMetrics
	for rows.Next() {
		var metric FunctionMetrics
		var errorMessage *string
		
		err := rows.Scan(
			&metric.ID,
			&metric.FunctionID,
			&metric.FunctionName,
			&metric.ExecutionTimeMs,
			&metric.Status,
			&errorMessage,
			&metric.ExecutedAt,
			&metric.RequestPayload,
			&metric.ResponsePayload,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function metric: %v", err)
		}
		
		if errorMessage != nil {
			metric.Error = *errorMessage
		}
		
		metricsList = append(metricsList, &metric)
	}
	
	return metricsList, nil
}

// GetFunctionSummaryMetrics gets summary metrics for a function
func (fms *FunctionMonitoringService) GetFunctionSummaryMetrics(functionID uuid.UUID, fromTime *time.Time) (map[string]interface{}, error) {
	query := `
		SELECT 
			COUNT(*) as total_executions,
			COUNT(CASE WHEN status = 'error' THEN 1 END) as error_count,
			COUNT(CASE WHEN status = 'success' THEN 1 END) as success_count,
			AVG(execution_time_ms) as avg_execution_time_ms,
			MAX(execution_time_ms) as max_execution_time_ms,
			MIN(execution_time_ms) as min_execution_time_ms
		FROM function_metrics
		WHERE function_id = $1
	`
	
	args := []interface{}{functionID}
	
	if fromTime != nil {
		query += " AND executed_at >= $2"
		args = append(args, fromTime)
	}
	
	var totalExecutions, errorCount, successCount int64
	var avgExecutionTime, maxExecutionTime, minExecutionTime *float64
	
	err := fms.dbPool.QueryRow(context.Background(), query, args...).Scan(
		&totalExecutions,
		&errorCount,
		&successCount,
		&avgExecutionTime,
		&maxExecutionTime,
		&minExecutionTime,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query function summary metrics: %v", err)
	}
	
	// Convert to map for response
	summary := map[string]interface{}{
		"total_executions":      totalExecutions,
		"error_count":           errorCount,
		"success_count":         successCount,
		"error_rate_percentage": 0.0,
		"avg_execution_time_ms": 0.0,
		"max_execution_time_ms": 0.0,
		"min_execution_time_ms": 0.0,
	}
	
	if totalExecutions > 0 {
		summary["error_rate_percentage"] = float64(errorCount) / float64(totalExecutions) * 100
	}
	
	if avgExecutionTime != nil {
		summary["avg_execution_time_ms"] = *avgExecutionTime
	}
	if maxExecutionTime != nil {
		summary["max_execution_time_ms"] = *maxExecutionTime
	}
	if minExecutionTime != nil {
		summary["min_execution_time_ms"] = *minExecutionTime
	}
	
	return summary, nil
}

// getErrorType extracts a simplified error type from an error
func getErrorType(err error) string {
	if err == nil {
		return ""
	}
	
	errStr := err.Error()
	
	// Common error types
	if contains(errStr, []string{"timeout", "Timeout", "TIMEOUT"}) {
		return "timeout"
	}
	if contains(errStr, []string{"connection", "Connection", "connect", "Connect"}) {
		return "connection"
	}
	if contains(errStr, []string{"database", "Database", "DB", "db"}) {
		return "database"
	}
	if contains(errStr, []string{"permission", "Permission", "unauthorized", "Unauthorized", "auth", "Auth"}) {
		return "authorization"
	}
	
	return "other"
}

// contains checks if any of the substrings exist in the string
func contains(str string, substrs []string) bool {
	for _, substr := range substrs {
		if len(substr) > 0 && len(str) >= len(substr) {
			for i := 0; i <= len(str)-len(substr); i++ {
				if str[i:i+len(substr)] == substr {
					return true
				}
			}
		}
	}
	return false
}

// IncrementActiveExecutions increments the active function executions counter
func (fms *FunctionMonitoringService) IncrementActiveExecutions() {
	fms.activeFunctionExecutions.Inc()
}

// DecrementActiveExecutions decrements the active function executions counter
func (fms *FunctionMonitoringService) DecrementActiveExecutions() {
	fms.activeFunctionExecutions.Dec()
}