package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QueryAnalyticsService provides database query analytics and slow query detection
type QueryAnalyticsService struct {
	dbPool *pgxpool.Pool
}

// QueryRecord represents a recorded database query
type QueryRecord struct {
	ID           uuid.UUID `json:"id"`
	ProjectID    uuid.UUID `json:"project_id"`
	Query        string    `json:"query"`
	QueryType    string    `json:"query_type"` // SELECT, INSERT, UPDATE, DELETE, etc.
	DurationMs   int64     `json:"duration_ms"`
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time"`
	RowsAffected int       `json:"rows_affected"`
	ErrorMessage *string   `json:"error_message,omitempty"`
	Parameters   []string  `json:"parameters"`
	IsSlowQuery  bool      `json:"is_slow_query"`
	DatabaseName string    `json:"database_name"`
	UserName     string    `json:"user_name"`
	Application  string    `json:"application"`
}

// SlowQueryThreshold defines what constitutes a slow query
type SlowQueryThreshold struct {
	ThresholdMs int64 // Queries taking longer than this are considered slow
	ProjectID   uuid.UUID
}

// NewQueryAnalyticsService creates a new query analytics service
func NewQueryAnalyticsService(dbPool *pgxpool.Pool) *QueryAnalyticsService {
	return &QueryAnalyticsService{
		dbPool: dbPool,
	}
}

// LogQueryExecution logs a query execution for analytics
func (qa *QueryAnalyticsService) LogQueryExecution(projectID uuid.UUID, query string, queryType string, duration time.Duration, rowsAffected int, err error, params []interface{}) error {
	record := &QueryRecord{
		ID:           uuid.New(),
		ProjectID:    projectID,
		Query:        query,
		QueryType:    queryType,
		DurationMs:   duration.Milliseconds(),
		StartTime:    time.Now().Add(-duration),
		EndTime:      time.Now(),
		RowsAffected: rowsAffected,
		Parameters:   convertParamsToString(params),
		IsSlowQuery:  duration.Milliseconds() > 1000, // Consider queries over 1 second as slow by default
		DatabaseName: "postgres",                     // Would come from connection details in real implementation
		UserName:     "app_user",                     // Would come from connection details in real implementation
		Application:  "gospabase",
	}

	if err != nil {
		msg := err.Error()
		record.ErrorMessage = &msg
	}

	// Insert into database
	queryInsert := `
		INSERT INTO query_logs (
			id, project_id, query_text, query_type, duration_ms, start_time, end_time,
			rows_affected, error_message, parameters, is_slow_query, database_name, 
			user_name, application_name
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`

	paramsInsert := []interface{}{
		record.ID, record.ProjectID, record.Query, record.QueryType,
		record.DurationMs, record.StartTime, record.EndTime,
		record.RowsAffected, record.ErrorMessage, record.Parameters,
		record.IsSlowQuery, record.DatabaseName, record.UserName, record.Application,
	}

	_, err = qa.dbPool.Exec(context.Background(), queryInsert, paramsInsert...)
	if err != nil {
		return fmt.Errorf("failed to log query execution: %v", err)
	}

	return nil
}

// DetectSlowQueries identifies slow queries based on a threshold
func (qa *QueryAnalyticsService) DetectSlowQueries(projectID uuid.UUID, thresholdMs int64, since time.Time) ([]*QueryRecord, error) {
	query := `
		SELECT id, project_id, query_text, query_type, duration_ms, start_time, end_time,
		       rows_affected, error_message, parameters, is_slow_query, database_name, 
		       user_name, application_name
		FROM query_logs
		WHERE project_id = $1 
		  AND duration_ms > $2
		  AND start_time >= $3
		ORDER BY duration_ms DESC
		LIMIT 100
	`

	rows, err := qa.dbPool.Query(context.Background(), query, projectID, thresholdMs, since)
	if err != nil {
		return nil, fmt.Errorf("failed to detect slow queries: %v", err)
	}
	defer rows.Close()

	var slowQueries []*QueryRecord
	for rows.Next() {
		var record QueryRecord
		var errorMsg *string

		err := rows.Scan(
			&record.ID, &record.ProjectID, &record.Query, &record.QueryType,
			&record.DurationMs, &record.StartTime, &record.EndTime,
			&record.RowsAffected, &errorMsg, &record.Parameters,
			&record.IsSlowQuery, &record.DatabaseName, &record.UserName, &record.Application,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan slow query record: %v", err)
		}

		if errorMsg != nil {
			record.ErrorMessage = errorMsg
		}

		slowQueries = append(slowQueries, &record)
	}

	return slowQueries, nil
}

// GetQueryPerformanceStats gets performance statistics for queries
func (qa *QueryAnalyticsService) GetQueryPerformanceStats(projectID uuid.UUID, since time.Time) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Get average query duration
	avgDurationQuery := `
		SELECT AVG(duration_ms) as avg_duration, 
		       MIN(duration_ms) as min_duration,
		       MAX(duration_ms) as max_duration,
		       COUNT(*) as total_queries,
		       COUNT(CASE WHEN duration_ms > 1000 THEN 1 END) as slow_queries
		FROM query_logs
		WHERE project_id = $1 AND start_time >= $2
	`

	var avgDuration, minDuration, maxDuration *float64
	var totalQueries, slowQueries int64

	err := qa.dbPool.QueryRow(context.Background(), avgDurationQuery, projectID, since).Scan(
		&avgDuration, &minDuration, &maxDuration, &totalQueries, &slowQueries,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get query performance stats: %v", err)
	}

	stats["average_duration_ms"] = avgDuration
	stats["min_duration_ms"] = minDuration
	stats["max_duration_ms"] = maxDuration
	stats["total_queries"] = totalQueries
	stats["slow_queries"] = slowQueries
	if totalQueries > 0 {
		stats["slow_query_percentage"] = float64(slowQueries) / float64(totalQueries) * 100
	} else {
		stats["slow_query_percentage"] = 0.0
	}

	// Get most common query types
	typeStatsQuery := `
		SELECT query_type, COUNT(*) as count, AVG(duration_ms) as avg_duration
		FROM query_logs
		WHERE project_id = $1 AND start_time >= $2
		GROUP BY query_type
		ORDER BY count DESC
	`

	typeRows, err := qa.dbPool.Query(context.Background(), typeStatsQuery, projectID, since)
	if err != nil {
		return nil, fmt.Errorf("failed to get query type stats: %v", err)
	}
	defer typeRows.Close()

	var queryTypes []map[string]interface{}
	for typeRows.Next() {
		var queryType string
		var count int64
		var avgDur *float64

		err := typeRows.Scan(&queryType, &count, &avgDur)
		if err != nil {
			continue // Skip this row if there's an error
		}

		queryTypes = append(queryTypes, map[string]interface{}{
			"query_type":   queryType,
			"count":        count,
			"avg_duration": avgDur,
		})
	}
	stats["query_types"] = queryTypes

	// Get slowest queries
	slowestQuery := `
		SELECT query_text, duration_ms, query_type
		FROM query_logs
		WHERE project_id = $1 AND start_time >= $2
		ORDER BY duration_ms DESC
		LIMIT 5
	`

	slowestRows, err := qa.dbPool.Query(context.Background(), slowestQuery, projectID, since)
	if err != nil {
		return nil, fmt.Errorf("failed to get slowest queries: %v", err)
	}
	defer slowestRows.Close()

	var slowestQueries []map[string]interface{}
	for slowestRows.Next() {
		var queryText string
		var durationMs int64
		var queryType string

		err := slowestRows.Scan(&queryText, &durationMs, &queryType)
		if err != nil {
			continue // Skip this row if there's an error
		}

		slowestQueries = append(slowestQueries, map[string]interface{}{
			"query":      queryText,
			"duration":   durationMs,
			"query_type": queryType,
		})
	}
	stats["slowest_queries"] = slowestQueries

	return stats, nil
}

// GetFrequentQueryPatterns identifies frequently executed query patterns
func (qa *QueryAnalyticsService) GetFrequentQueryPatterns(projectID uuid.UUID, since time.Time) ([]map[string]interface{}, error) {
	query := `
		SELECT 
			LEFT(query_text, 100) as query_pattern,  -- Get beginning of query for pattern recognition
			COUNT(*) as execution_count,
			AVG(duration_ms) as avg_duration,
			MIN(start_time) as first_seen,
			MAX(start_time) as last_seen
		FROM query_logs
		WHERE project_id = $1 AND start_time >= $2
		GROUP BY LEFT(query_text, 100)  -- Group by query pattern
		ORDER BY execution_count DESC
		LIMIT 20
	`

	rows, err := qa.dbPool.Query(context.Background(), query, projectID, since)
	if err != nil {
		return nil, fmt.Errorf("failed to get frequent query patterns: %v", err)
	}
	defer rows.Close()

	var patterns []map[string]interface{}
	for rows.Next() {
		var queryPattern string
		var executionCount int64
		var avgDuration *float64
		var firstSeen, lastSeen time.Time

		err := rows.Scan(&queryPattern, &executionCount, &avgDuration, &firstSeen, &lastSeen)
		if err != nil {
			continue // Skip this row if there's an error
		}

		patterns = append(patterns, map[string]interface{}{
			"query_pattern":   queryPattern,
			"execution_count": executionCount,
			"avg_duration":    avgDuration,
			"first_seen":      firstSeen,
			"last_seen":       lastSeen,
		})
	}

	return patterns, nil
}

// AnalyzeQueryPlan provides analysis of a specific query
func (qa *QueryAnalyticsService) AnalyzeQueryPlan(query string) (map[string]interface{}, error) {
	// In a real implementation, you would run EXPLAIN ANALYZE on the query
	// For this implementation, we'll return a mock analysis

	analysis := map[string]interface{}{
		"query":    query,
		"analysis": "This is a mock analysis. In a real implementation, this would run EXPLAIN ANALYZE on the query.",
		"suggestions": []string{
			"Consider adding indexes for frequently queried columns",
			"Optimize WHERE clauses to use indexed columns",
			"Limit result sets with LIMIT clause when possible",
		},
		"is_potentially_slow": strings.Contains(strings.ToUpper(query), "SELECT *"),
	}

	return analysis, nil
}

// convertParamsToString converts query parameters to strings for logging
func convertParamsToString(params []interface{}) []string {
	var stringParams []string
	for _, param := range params {
		if param == nil {
			stringParams = append(stringParams, "NULL")
		} else {
			stringParams = append(stringParams, fmt.Sprintf("%v", param))
		}
	}
	return stringParams
}

// CreateQueryLogsTable creates the table for storing query logs
func (qa *QueryAnalyticsService) CreateQueryLogsTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS query_logs (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			query_text TEXT NOT NULL,
			query_type VARCHAR(10) NOT NULL, -- SELECT, INSERT, etc.
			duration_ms BIGINT NOT NULL,
			start_time TIMESTAMP NOT NULL,
			end_time TIMESTAMP NOT NULL,
			rows_affected INTEGER DEFAULT 0,
			error_message TEXT,
			parameters TEXT[],
			is_slow_query BOOLEAN DEFAULT FALSE,
			database_name VARCHAR(64),
			user_name VARCHAR(64),
			application_name VARCHAR(64) DEFAULT 'gospabase',
			created_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE INDEX IF NOT EXISTS idx_query_logs_project_id ON query_logs(project_id);
		CREATE INDEX IF NOT EXISTS idx_query_logs_start_time ON query_logs(start_time);
		CREATE INDEX IF NOT EXISTS idx_query_logs_duration ON query_logs(duration_ms);
		CREATE INDEX IF NOT EXISTS idx_query_logs_type ON query_logs(query_type);
		CREATE INDEX IF NOT EXISTS idx_query_logs_slow_queries ON query_logs(is_slow_query) WHERE is_slow_query = TRUE;
	`

	_, err := qa.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create query logs table: %v", err)
	}

	return nil
}

// GetQueryRecommendations provides optimization recommendations based on query analysis
func (qa *QueryAnalyticsService) GetQueryRecommendations(projectID uuid.UUID, since time.Time) ([]map[string]interface{}, error) {
	recommendations := []map[string]interface{}{}

	// Find queries without proper indexing
	noIndexQuery := `
		SELECT DISTINCT query_text, AVG(duration_ms) as avg_duration, COUNT(*) as execution_count
		FROM query_logs
		WHERE project_id = $1 
		  AND start_time >= $2
		  AND (query_text ILIKE '%WHERE%' OR query_text ILIKE '%JOIN%')
		  AND duration_ms > 100
		GROUP BY query_text
		HAVING COUNT(*) > 10 OR AVG(duration_ms) > 500
		ORDER BY avg_duration DESC
		LIMIT 10
	`

	rows, err := qa.dbPool.Query(context.Background(), noIndexQuery, projectID, since)
	if err != nil {
		return nil, fmt.Errorf("failed to get query recommendations: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var queryText string
		var avgDuration float64
		var executionCount int64

		err := rows.Scan(&queryText, &avgDuration, &executionCount)
		if err != nil {
			continue // Skip this row if there's an error
		}

		recommendations = append(recommendations, map[string]interface{}{
			"query":           queryText,
			"avg_duration":    avgDuration,
			"execution_count": executionCount,
			"recommendation":  "Consider adding indexes to optimize this query",
			"severity":        "medium",
		})
	}

	return recommendations, nil
}

// MonitorQueryPerformance continuously monitors query performance
func (qa *QueryAnalyticsService) MonitorQueryPerformance(projectID uuid.UUID, interval time.Duration, thresholdMs int64) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		// Check for slow queries in the last interval
		since := time.Now().Add(-interval)
		slowQueries, err := qa.DetectSlowQueries(projectID, thresholdMs, since)
		if err != nil {
			// Log error but continue monitoring
			continue
		}

		// In a real implementation, you'd send alerts for slow queries
		// For now, we'll just log them
		if len(slowQueries) > 0 {
			// Process slow queries (send alerts, etc.)
		}
	}
}
