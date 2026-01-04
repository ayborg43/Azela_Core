package database

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UsageTracker tracks resource usage per project
type UsageTracker struct {
	dbPool *pgxpool.Pool
}

// NewUsageTracker creates a new usage tracker
func NewUsageTracker() *UsageTracker {
	return &UsageTracker{
		dbPool: DB, // Using the global database connection pool
	}
}

// UsageRecord represents a usage record for a project
type UsageRecord struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	Resource    string    `json:"resource"` // e.g., "api_calls", "storage_gb", "compute_hours"
	Value       float64   `json:"value"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	CreatedAt   time.Time `json:"created_at"`
}

// TrackAPIUsage records API usage for a project
func (ut *UsageTracker) TrackAPIUsage(projectID uuid.UUID, endpoint string, responseTimeMs int64) error {
	resource := fmt.Sprintf("api_call_%s", endpoint)
	value := 1.0 // Count each API call as 1 unit

	return ut.recordUsage(projectID, resource, value)
}

// TrackStorageUsage records storage usage for a project
func (ut *UsageTracker) TrackStorageUsage(projectID uuid.UUID, sizeInGB float64) error {
	return ut.recordUsage(projectID, "storage_gb", sizeInGB)
}

// TrackComputeUsage records compute usage for a project
func (ut *UsageTracker) TrackComputeUsage(projectID uuid.UUID, hours float64) error {
	return ut.recordUsage(projectID, "compute_hours", hours)
}

// recordUsage records a generic usage metric
func (ut *UsageTracker) recordUsage(projectID uuid.UUID, resource string, value float64) error {
	query := `
		INSERT INTO project_usage (project_id, resource, value, period_start, period_end)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (project_id, resource, period_start, period_end)
		DO UPDATE SET value = project_usage.value + $3
	`

	// Use the current month as the period
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endOfMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location()).Add(-time.Nanosecond)

	_, err := ut.dbPool.Exec(context.Background(), query, projectID, resource, value, startOfMonth, endOfMonth)
	if err != nil {
		return fmt.Errorf("failed to record usage: %v", err)
	}

	return nil
}

// GetProjectUsage gets usage statistics for a project in a given period
func (ut *UsageTracker) GetProjectUsage(projectID uuid.UUID, start, end time.Time) ([]*UsageRecord, error) {
	query := `
		SELECT id, project_id, resource, value, period_start, period_end, created_at
		FROM project_usage
		WHERE project_id = $1 AND period_start >= $2 AND period_end <= $3
		ORDER BY period_start DESC, resource
	`

	rows, err := ut.dbPool.Query(context.Background(), query, projectID, start, end)
	if err != nil {
		return nil, fmt.Errorf("failed to get project usage: %v", err)
	}
	defer rows.Close()

	var records []*UsageRecord
	for rows.Next() {
		var record UsageRecord
		err := rows.Scan(
			&record.ID,
			&record.ProjectID,
			&record.Resource,
			&record.Value,
			&record.PeriodStart,
			&record.PeriodEnd,
			&record.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan usage record: %v", err)
		}
		records = append(records, &record)
	}

	return records, nil
}

// GetResourceUsage gets specific resource usage for a project
func (ut *UsageTracker) GetResourceUsage(projectID uuid.UUID, resource string, start, end time.Time) (float64, error) {
	query := `
		SELECT COALESCE(SUM(value), 0)
		FROM project_usage
		WHERE project_id = $1 AND resource = $2 AND period_start >= $3 AND period_end <= $4
	`

	var total float64
	err := ut.dbPool.QueryRow(context.Background(), query, projectID, resource, start, end).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to get resource usage: %v", err)
	}

	return total, nil
}

// GetMonthlyUsageSummary gets a summary of usage for a project in a given month
func (ut *UsageTracker) GetMonthlyUsageSummary(projectID uuid.UUID, year, month int) (map[string]float64, error) {
	startDate := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Nanosecond)

	query := `
		SELECT resource, SUM(value) as total_value
		FROM project_usage
		WHERE project_id = $1 AND period_start >= $2 AND period_end <= $3
		GROUP BY resource
	`

	rows, err := ut.dbPool.Query(context.Background(), query, projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get monthly usage summary: %v", err)
	}
	defer rows.Close()

	summary := make(map[string]float64)
	for rows.Next() {
		var resource string
		var totalValue float64
		
		err := rows.Scan(&resource, &totalValue)
		if err != nil {
			return nil, fmt.Errorf("failed to scan usage summary: %v", err)
		}
		
		summary[resource] = totalValue
	}

	return summary, nil
}