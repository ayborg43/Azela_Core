package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// CustomMetricsService handles user-defined metrics and dashboards
type CustomMetricsService struct {
	dbPool   *pgxpool.Pool
	metrics  map[string]prometheus.Collector
	mu       sync.RWMutex
	registry *prometheus.Registry
}

// CustomMetric represents a user-defined metric
type CustomMetric struct {
	ID          uuid.UUID         `json:"id"`
	ProjectID   uuid.UUID         `json:"project_id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Type        string            `json:"type"` // counter, gauge, histogram, summary
	Labels      map[string]string `json:"labels"`
	Value       float64           `json:"value"`
	Timestamp   time.Time         `json:"timestamp"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	OwnerID     uuid.UUID         `json:"owner_id"`
	IsPublic    bool              `json:"is_public"`
	Tags        map[string]string `json:"tags"`
}

// MetricDashboard represents a dashboard containing multiple metrics
type MetricDashboard struct {
	ID          uuid.UUID         `json:"id"`
	ProjectID   uuid.UUID         `json:"project_id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Widgets     []MetricWidget    `json:"widgets"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	OwnerID     uuid.UUID         `json:"owner_id"`
	IsPublic    bool              `json:"is_public"`
	Filters     map[string]string `json:"filters"`
}

// MetricWidget represents a widget in a dashboard
type MetricWidget struct {
	ID          string                 `json:"id"`
	Title       string                 `json:"title"`
	Type        string                 `json:"type"` // chart, gauge, table, etc.
	MetricNames []string               `json:"metric_names"`
	Query       string                 `json:"query"`
	Dimensions  map[string]interface{} `json:"dimensions"`
	Filters     map[string]string      `json:"filters"`
	RefreshRate int                    `json:"refresh_rate"` // in seconds
}

// NewCustomMetricsService creates a new custom metrics service
func NewCustomMetricsService(dbPool *pgxpool.Pool) *CustomMetricsService {
	registry := prometheus.NewRegistry()

	return &CustomMetricsService{
		dbPool:   dbPool,
		metrics:  make(map[string]prometheus.Collector),
		registry: registry,
	}
}

// CreateCustomMetric creates a new custom metric
func (cms *CustomMetricsService) CreateCustomMetric(projectID, ownerID uuid.UUID, name, description, metricType string, labels map[string]string) (*CustomMetric, error) {
	// Validate metric type
	validTypes := map[string]bool{
		"counter":   true,
		"gauge":     true,
		"histogram": true,
		"summary":   true,
	}

	if !validTypes[metricType] {
		return nil, fmt.Errorf("invalid metric type: %s", metricType)
	}

	metricID := uuid.New()

	// Create the actual Prometheus metric based on type
	var collector prometheus.Collector
	switch metricType {
	case "counter":
		collector = prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: name,
				Help: description,
			},
			getLabelKeys(labels),
		)
	case "gauge":
		collector = prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: name,
				Help: description,
			},
			getLabelKeys(labels),
		)
	case "histogram":
		collector = prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: name,
				Help: description,
			},
			getLabelKeys(labels),
		)
	case "summary":
		collector = prometheus.NewSummaryVec(
			prometheus.SummaryOpts{
				Name: name,
				Help: description,
			},
			getLabelKeys(labels),
		)
	}

	// Register the metric with Prometheus
	err := cms.registry.Register(collector)
	if err != nil {
		return nil, fmt.Errorf("failed to register metric: %v", err)
	}

	// Store in our internal map
	cms.mu.Lock()
	cms.metrics[name] = collector
	cms.mu.Unlock()

	// Create database record
	query := `
		INSERT INTO custom_metrics (
			id, project_id, name, description, metric_type, labels, created_at, updated_at, owner_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, project_id, name, description, metric_type, labels, value, timestamp, created_at, updated_at, owner_id, is_public, tags
	`

	var metric CustomMetric
	var value *float64
	var timestamp *time.Time
	var tags map[string]string

	err = cms.dbPool.QueryRow(context.Background(), query,
		metricID, projectID, name, description, metricType, labels,
		time.Now(), time.Now(), ownerID).Scan(
		&metric.ID, &metric.ProjectID, &metric.Name, &metric.Description,
		&metric.Type, &metric.Labels, &value, &timestamp, &metric.CreatedAt,
		&metric.UpdatedAt, &metric.OwnerID, &metric.IsPublic, &tags,
	)
	if err != nil {
		// If database insertion fails, unregister the metric
		cms.registry.Unregister(collector)
		cms.mu.Lock()
		delete(cms.metrics, name)
		cms.mu.Unlock()
		return nil, fmt.Errorf("failed to create custom metric in database: %v", err)
	}

	if value != nil {
		metric.Value = *value
	}
	if timestamp != nil {
		metric.Timestamp = *timestamp
	}
	metric.Tags = tags

	return &metric, nil
}

// RecordMetricValue records a value for a custom metric
func (cms *CustomMetricsService) RecordMetricValue(metricName string, labels map[string]string, value float64) error {
	cms.mu.RLock()
	collector, exists := cms.metrics[metricName]
	cms.mu.RUnlock()

	if !exists {
		return fmt.Errorf("metric %s does not exist", metricName)
	}

	// Get label values in the same order as the label keys
	labelValues := getLabelValues(labels)

	switch v := collector.(type) {
	case *prometheus.CounterVec:
		counter, err := v.GetMetricWithLabelValues(labelValues...)
		if err != nil {
			return fmt.Errorf("failed to get counter with labels: %v", err)
		}
		counter.Add(value)
	case *prometheus.GaugeVec:
		gauge, err := v.GetMetricWithLabelValues(labelValues...)
		if err != nil {
			return fmt.Errorf("failed to get gauge with labels: %v", err)
		}
		gauge.Set(value)
	case *prometheus.HistogramVec:
		hist, err := v.GetMetricWithLabelValues(labelValues...)
		if err != nil {
			return fmt.Errorf("failed to get histogram with labels: %v", err)
		}
		hist.Observe(value)
	case *prometheus.SummaryVec:
		summary, err := v.GetMetricWithLabelValues(labelValues...)
		if err != nil {
			return fmt.Errorf("failed to get summary with labels: %v", err)
		}
		summary.Observe(value)
	default:
		return fmt.Errorf("unsupported metric type for recording")
	}

	// Also store in database for persistence
	insertQuery := `
		INSERT INTO metric_values (
			metric_name, labels, value, recorded_at
		) VALUES ($1, $2, $3, $4)
	`

	_, err := cms.dbPool.Exec(context.Background(), insertQuery, metricName, labels, value, time.Now())
	if err != nil {
		return fmt.Errorf("failed to store metric value in database: %v", err)
	}

	return nil
}

// GetMetricValues retrieves metric values for a specific metric
func (cms *CustomMetricsService) GetMetricValues(metricName string, start, end time.Time, labels map[string]string) ([]map[string]interface{}, error) {
	query := `
		SELECT value, recorded_at, labels
		FROM metric_values
		WHERE metric_name = $1 
		  AND recorded_at >= $2 
		  AND recorded_at <= $3
	`

	args := []interface{}{metricName, start, end}
	argCount := 3

	// Add label filtering if labels are provided
	if len(labels) > 0 {
		// Build a WHERE clause for labels
		for key, value := range labels {
			argCount++
			query += fmt.Sprintf(" AND labels->>$%d = $%d", argCount, argCount)
			args = append(args, key, value)
		}
	}

	query += " ORDER BY recorded_at DESC"

	rows, err := cms.dbPool.Query(context.Background(), query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric values: %v", err)
	}
	defer rows.Close()

	var values []map[string]interface{}
	for rows.Next() {
		var value float64
		var recordedAt time.Time
		var rowLabels map[string]string

		err := rows.Scan(&value, &recordedAt, &rowLabels)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric value: %v", err)
		}

		valueMap := map[string]interface{}{
			"value":     value,
			"timestamp": recordedAt,
			"labels":    rowLabels,
		}
		values = append(values, valueMap)
	}

	return values, nil
}

// CreateDashboard creates a new metric dashboard
func (cms *CustomMetricsService) CreateDashboard(projectID, ownerID uuid.UUID, name, description string, widgets []MetricWidget) (*MetricDashboard, error) {
	dashboardID := uuid.New()

	query := `
		INSERT INTO metric_dashboards (
			id, project_id, name, description, widgets, created_at, updated_at, owner_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, project_id, name, description, widgets, created_at, updated_at, owner_id, is_public, filters
	`

	widgetsJSON, err := json.Marshal(widgets)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal widgets: %v", err)
	}

	var dashboard MetricDashboard
	var filters map[string]string

	err = cms.dbPool.QueryRow(context.Background(), query,
		dashboardID, projectID, name, description, widgetsJSON,
		time.Now(), time.Now(), ownerID).Scan(
		&dashboard.ID, &dashboard.ProjectID, &dashboard.Name, &dashboard.Description,
		&dashboard.Widgets, &dashboard.CreatedAt, &dashboard.UpdatedAt,
		&dashboard.OwnerID, &dashboard.IsPublic, &filters,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create dashboard: %v", err)
	}

	dashboard.Filters = filters

	return &dashboard, nil
}

// GetDashboard retrieves a specific dashboard
func (cms *CustomMetricsService) GetDashboard(dashboardID uuid.UUID) (*MetricDashboard, error) {
	query := `
		SELECT id, project_id, name, description, widgets, created_at, updated_at, owner_id, is_public, filters
		FROM metric_dashboards
		WHERE id = $1
	`

	var dashboard MetricDashboard
	var widgetsJSON []byte
	var filters map[string]string

	err := cms.dbPool.QueryRow(context.Background(), query, dashboardID).Scan(
		&dashboard.ID, &dashboard.ProjectID, &dashboard.Name, &dashboard.Description,
		&widgetsJSON, &dashboard.CreatedAt, &dashboard.UpdatedAt, &dashboard.OwnerID,
		&dashboard.IsPublic, &filters,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get dashboard: %v", err)
	}

	err = json.Unmarshal(widgetsJSON, &dashboard.Widgets)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal dashboard widgets: %v", err)
	}

	dashboard.Filters = filters

	return &dashboard, nil
}

// GetProjectDashboards retrieves all dashboards for a project
func (cms *CustomMetricsService) GetProjectDashboards(projectID uuid.UUID) ([]*MetricDashboard, error) {
	query := `
		SELECT id, project_id, name, description, widgets, created_at, updated_at, owner_id, is_public, filters
		FROM metric_dashboards
		WHERE project_id = $1
		ORDER BY created_at DESC
	`

	rows, err := cms.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project dashboards: %v", err)
	}
	defer rows.Close()

	var dashboards []*MetricDashboard
	for rows.Next() {
		var dashboard MetricDashboard
		var widgetsJSON []byte
		var filters map[string]string

		err := rows.Scan(
			&dashboard.ID, &dashboard.ProjectID, &dashboard.Name, &dashboard.Description,
			&widgetsJSON, &dashboard.CreatedAt, &dashboard.UpdatedAt, &dashboard.OwnerID,
			&dashboard.IsPublic, &filters,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan dashboard: %v", err)
		}

		err = json.Unmarshal(widgetsJSON, &dashboard.Widgets)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal dashboard widgets: %v", err)
		}

		dashboard.Filters = filters
		dashboards = append(dashboards, &dashboard)
	}

	return dashboards, nil
}

// UpdateDashboard updates an existing dashboard
func (cms *CustomMetricsService) UpdateDashboard(dashboardID uuid.UUID, name, description string, widgets []MetricWidget) error {
	query := `
		UPDATE metric_dashboards
		SET name = $1, description = $2, widgets = $3, updated_at = $4
		WHERE id = $5
	`

	widgetsJSON, err := json.Marshal(widgets)
	if err != nil {
		return fmt.Errorf("failed to marshal widgets: %v", err)
	}

	_, err = cms.dbPool.Exec(context.Background(), query, name, description, widgetsJSON, time.Now(), dashboardID)
	if err != nil {
		return fmt.Errorf("failed to update dashboard: %v", err)
	}

	return nil
}

// DeleteDashboard deletes a dashboard
func (cms *CustomMetricsService) DeleteDashboard(dashboardID uuid.UUID) error {
	query := `DELETE FROM metric_dashboards WHERE id = $1`

	_, err := cms.dbPool.Exec(context.Background(), query, dashboardID)
	if err != nil {
		return fmt.Errorf("failed to delete dashboard: %v", err)
	}

	return nil
}

// GetMetricNames gets all custom metric names for a project
func (cms *CustomMetricsService) GetMetricNames(projectID uuid.UUID) ([]string, error) {
	query := `
		SELECT DISTINCT name
		FROM custom_metrics
		WHERE project_id = $1
	`

	rows, err := cms.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric names: %v", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		err := rows.Scan(&name)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric name: %v", err)
		}
		names = append(names, name)
	}

	return names, nil
}

// GetMetricMetadata gets metadata for a specific metric
func (cms *CustomMetricsService) GetMetricMetadata(metricName string) (*CustomMetric, error) {
	query := `
		SELECT id, project_id, name, description, metric_type, labels, created_at, updated_at, owner_id, is_public, tags
		FROM custom_metrics
		WHERE name = $1
	`

	var metric CustomMetric
	var tags map[string]string

	err := cms.dbPool.QueryRow(context.Background(), query, metricName).Scan(
		&metric.ID, &metric.ProjectID, &metric.Name, &metric.Description,
		&metric.Type, &metric.Labels, &metric.CreatedAt, &metric.UpdatedAt,
		&metric.OwnerID, &metric.IsPublic, &tags,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric metadata: %v", err)
	}

	metric.Tags = tags

	return &metric, nil
}

// getLabelKeys extracts the keys from a labels map
func getLabelKeys(labels map[string]string) []string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	return keys
}

// getLabelValues extracts the values from a labels map in the same order as keys
func getLabelValues(labels map[string]string) []string {
	// For consistency, we'll sort the keys alphabetically to ensure consistent ordering
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys) // Import "sort" package at the top

	values := make([]string, len(keys))
	for i, key := range keys {
		values[i] = labels[key]
	}
	return values
}

// GetPrometheusRegistry returns the Prometheus registry for the service
func (cms *CustomMetricsService) GetPrometheusRegistry() *prometheus.Registry {
	return cms.registry
}

// CreateCustomMetricsTables creates the necessary tables for custom metrics
func (cms *CustomMetricsService) CreateCustomMetricsTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS custom_metrics (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			name VARCHAR(255) NOT NULL,
			description TEXT,
			metric_type VARCHAR(20) NOT NULL, -- counter, gauge, histogram, summary
			labels JSONB DEFAULT '{}',
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW(),
			owner_id UUID,
			is_public BOOLEAN DEFAULT FALSE,
			tags JSONB DEFAULT '{}'
		);
		
		CREATE TABLE IF NOT EXISTS metric_values (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			metric_name VARCHAR(255) NOT NULL,
			labels JSONB DEFAULT '{}',
			value DOUBLE PRECISION NOT NULL,
			recorded_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE TABLE IF NOT EXISTS metric_dashboards (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			name VARCHAR(255) NOT NULL,
			description TEXT,
			widgets JSONB DEFAULT '[]',
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW(),
			owner_id UUID,
			is_public BOOLEAN DEFAULT FALSE,
			filters JSONB DEFAULT '{}'
		);
		
		CREATE INDEX IF NOT EXISTS idx_custom_metrics_project_id ON custom_metrics(project_id);
		CREATE INDEX IF NOT EXISTS idx_custom_metrics_name ON custom_metrics(name);
		CREATE INDEX IF NOT EXISTS idx_metric_values_metric_name ON metric_values(metric_name);
		CREATE INDEX IF NOT EXISTS idx_metric_values_recorded_at ON metric_values(recorded_at);
		CREATE INDEX IF NOT EXISTS idx_metric_dashboards_project_id ON metric_dashboards(project_id);
		
		-- Enable RLS on these tables
		ALTER TABLE custom_metrics ENABLE ROW LEVEL SECURITY;
		ALTER TABLE metric_values ENABLE ROW LEVEL SECURITY;
		ALTER TABLE metric_dashboards ENABLE ROW LEVEL SECURITY;
		
		-- Create RLS policies
		CREATE POLICY custom_metrics_project_policy ON custom_metrics
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = custom_metrics.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = custom_metrics.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
		
		CREATE POLICY metric_values_project_policy ON metric_values
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM custom_metrics 
				WHERE custom_metrics.name = metric_values.metric_name 
				AND EXISTS (
					SELECT 1 FROM projects 
					WHERE projects.id = custom_metrics.project_id 
					AND (projects.owner_id = auth.uid() OR EXISTS (
						SELECT 1 FROM project_members 
						WHERE project_members.project_id = custom_metrics.project_id 
						AND project_members.user_id = auth.uid()
					))
				)
			));
		
		CREATE POLICY metric_dashboards_project_policy ON metric_dashboards
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = metric_dashboards.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = metric_dashboards.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
	`

	_, err := cms.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create custom metrics tables: %v", err)
	}

	return nil
}

// GetMetricStatistics gets statistical information for a metric
func (cms *CustomMetricsService) GetMetricStatistics(metricName string, start, end time.Time) (map[string]interface{}, error) {
	query := `
		SELECT 
			COUNT(*) as count,
			AVG(value) as average,
			MIN(value) as minimum,
			MAX(value) as maximum,
			SUM(value) as total
		FROM metric_values
		WHERE metric_name = $1 
		  AND recorded_at >= $2 
		  AND recorded_at <= $3
	`

	var count int64
	var avg, min, max, total *float64

	err := cms.dbPool.QueryRow(context.Background(), query, metricName, start, end).Scan(
		&count, &avg, &min, &max, &total,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric statistics: %v", err)
	}

	stats := map[string]interface{}{
		"count":   count,
		"average": avg,
		"minimum": min,
		"maximum": max,
		"total":   total,
	}

	return stats, nil
}

// ExportMetricData exports metric data in various formats
func (cms *CustomMetricsService) ExportMetricData(metricName string, start, end time.Time, format string) ([]byte, error) {
	// Get raw metric data
	data, err := cms.GetMetricValues(metricName, start, end, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric data: %v", err)
	}

	switch format {
	case "json":
		jsonData, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal JSON: %v", err)
		}
		return jsonData, nil
	case "csv":
		return cms.convertToCSV(data), nil
	default:
		return nil, fmt.Errorf("unsupported export format: %s", format)
	}
}

// convertToCSV converts metric data to CSV format
func (cms *CustomMetricsService) convertToCSV(data []map[string]interface{}) []byte {
	var csvData []byte
	csvData = append(csvData, []byte("timestamp,value,labels\n")...)

	for _, record := range data {
		timestamp := record["timestamp"].(time.Time).Format(time.RFC3339)
		value := fmt.Sprintf("%v", record["value"])
		labels := fmt.Sprintf("%v", record["labels"])

		line := fmt.Sprintf("%s,%s,%s\n", timestamp, value, labels)
		csvData = append(csvData, []byte(line)...)
	}

	return csvData
}
