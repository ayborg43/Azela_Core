package monitoring

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrorTracker handles centralized error tracking
type ErrorTracker struct {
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

// NewErrorTracker creates a new error tracker
func NewErrorTracker(dbPool *pgxpool.Pool) *ErrorTracker {
	return &ErrorTracker{
		dbPool: dbPool,
	}
}

// CaptureError captures an error for tracking
func (et *ErrorTracker) CaptureError(err error, context map[string]interface{}) error {
	return et.CaptureErrorWithProject(nil, err, context)
}

// CaptureErrorWithProject captures an error associated with a specific project
func (et *ErrorTracker) CaptureErrorWithProject(projectID *uuid.UUID, err error, context map[string]interface{}) error {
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
	err = et.storeErrorEvent(event)
	if err != nil {
		return fmt.Errorf("failed to store error event: %v", err)
	}

	return nil
}

// storeErrorEvent stores an error event in the database
func (et *ErrorTracker) storeErrorEvent(event *ErrorEvent) error {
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

	err := et.dbPool.QueryRow(context.Background(), queryCheck, event.Fingerprint).Scan(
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

		_, err = et.dbPool.Exec(context.Background(), queryUpdate,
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

		_, err = et.dbPool.Exec(context.Background(), queryInsert,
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

// GetErrorClass extracts the error class from an error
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
func (et *ErrorTracker) CreateErrorTrackingTable() error {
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

	_, err := et.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create error tracking table: %v", err)
	}

	return nil
}

// GetProjectErrors retrieves errors for a specific project
func (et *ErrorTracker) GetProjectErrors(projectID uuid.UUID, limit int, offset int) ([]*ErrorEvent, error) {
	query := `
		SELECT id, project_id, service, error_class, message, stack_trace, context,
		       environment, severity, tags, fingerprint, count, first_seen, last_seen,
		       resolved, resolved_at, user_id, request_id, url, user_agent, ip_address, created_at
		FROM error_events
		WHERE project_id = $1
		ORDER BY last_seen DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := et.dbPool.Query(context.Background(), query, projectID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get project errors: %v", err)
	}
	defer rows.Close()

	var errors []*ErrorEvent
	for rows.Next() {
		var event ErrorEvent
		var contextData map[string]interface{}
		var tags []string
		var resolvedAt *time.Time
		var userID *uuid.UUID
		var requestID *string
		var url *string
		var userAgent *string
		var ipAddress *string

		err := rows.Scan(
			&event.ID, &event.ProjectID, &event.Service, &event.ErrorClass,
			&event.Message, &event.StackTrace, &contextData, &event.Environment,
			&event.Severity, &tags, &event.Fingerprint, &event.Count,
			&event.FirstSeen, &event.LastSeen, &event.Resolved, &resolvedAt,
			&userID, &requestID, &url, &userAgent, &ipAddress, &event.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan error event: %v", err)
		}

		event.Context = contextData
		event.Tags = tags
		event.ResolvedAt = resolvedAt
		event.UserID = userID
		event.RequestID = requestID
		event.URL = url
		event.UserAgent = userAgent
		event.IPAddress = ipAddress

		errors = append(errors, &event)
	}

	return errors, nil
}

// GetErrorStats gets statistics about errors
func (et *ErrorTracker) GetErrorStats(projectID *uuid.UUID, days int) (map[string]interface{}, error) {
	query := `
		SELECT 
			COUNT(*) as total_errors,
			COUNT(CASE WHEN severity = 'critical' THEN 1 END) as critical_errors,
			COUNT(CASE WHEN severity = 'error' THEN 1 END) as error_errors,
			COUNT(CASE WHEN severity = 'warning' THEN 1 END) as warning_errors,
			COUNT(CASE WHEN severity = 'info' THEN 1 END) as info_errors,
			COUNT(CASE WHEN resolved = false THEN 1 END) as unresolved_errors
		FROM error_events
		WHERE ($1::UUID IS NULL OR project_id = $1)
		  AND created_at >= NOW() - INTERVAL '1 day' * $2
	`

	var totalErrors, criticalErrors, errorErrors, warningErrors, infoErrors, unresolvedErrors int64

	err := et.dbPool.QueryRow(context.Background(), query, projectID, days).Scan(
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

// ResolveError marks an error as resolved
func (et *ErrorTracker) ResolveError(errorID uuid.UUID) error {
	query := `
		UPDATE error_events
		SET resolved = true, resolved_at = $1
		WHERE id = $2
	`

	_, err := et.dbPool.Exec(context.Background(), query, time.Now(), errorID)
	if err != nil {
		return fmt.Errorf("failed to resolve error: %v", err)
	}

	return nil
}

// GetTopErrorClasses gets the most frequent error classes
func (et *ErrorTracker) GetTopErrorClasses(projectID *uuid.UUID, days int, limit int) ([]map[string]interface{}, error) {
	query := `
		SELECT error_class, COUNT(*) as count, MAX(last_seen) as last_seen
		FROM error_events
		WHERE ($1::UUID IS NULL OR project_id = $1)
		  AND created_at >= NOW() - INTERVAL '1 day' * $2
		GROUP BY error_class
		ORDER BY count DESC
		LIMIT $3
	`

	rows, err := et.dbPool.Query(context.Background(), query, projectID, days, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get top error classes: %v", err)
	}
	defer rows.Close()

	var topErrors []map[string]interface{}
	for rows.Next() {
		var errorClass string
		var count int64
		var lastSeen time.Time

		err := rows.Scan(&errorClass, &count, &lastSeen)
		if err != nil {
			return nil, fmt.Errorf("failed to scan top error class: %v", err)
		}

		topErrors = append(topErrors, map[string]interface{}{
			"error_class": errorClass,
			"count":       count,
			"last_seen":   lastSeen,
		})
	}

	return topErrors, nil
}
