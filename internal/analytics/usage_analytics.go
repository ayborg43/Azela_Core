package analytics

import (
	"context"
	"fmt"
	"math"
	"time"

	"gospabase/internal/database"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UsageAnalyticsService provides detailed usage analytics and reporting
type UsageAnalyticsService struct {
	dbPool       *pgxpool.Pool
	usageTracker *database.UsageTracker
}

// UsageSummary represents a summary of usage for a specific period
type UsageSummary struct {
	PeriodStart      time.Time              `json:"period_start"`
	PeriodEnd        time.Time              `json:"period_end"`
	Resources        map[string]float64     `json:"resources"`
	Quotas           map[string]float64     `json:"quotas"`
	QuotaUtilization map[string]float64     `json:"quota_utilization"` // Percentage
	Anomalies        []UsageAnomaly         `json:"anomalies"`
	Trends           map[string][]TimePoint `json:"trends"`
}

// TimePoint represents a data point at a specific time
type TimePoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

// UsageAnomaly represents an anomalous usage pattern
type UsageAnomaly struct {
	Resource    string    `json:"resource"`
	Timestamp   time.Time `json:"timestamp"`
	Value       float64   `json:"value"`
	Expected    float64   `json:"expected"`
	Deviation   float64   `json:"deviation"`  // Actual - Expected
	Percentage  float64   `json:"percentage"` // Deviation as percentage of expected
	Description string    `json:"description"`
	Severity    string    `json:"severity"` // low, medium, high, critical
}

// UsageReport represents a comprehensive usage report
type UsageReport struct {
	ID              uuid.UUID              `json:"id"`
	ProjectID       uuid.UUID              `json:"project_id"`
	ReportType      string                 `json:"report_type"` // daily, weekly, monthly, custom
	StartDate       time.Time              `json:"start_date"`
	EndDate         time.Time              `json:"end_date"`
	CreatedAt       time.Time              `json:"created_at"`
	Summary         *UsageSummary          `json:"summary"`
	Comparisons     map[string]interface{} `json:"comparisons"` // Comparison with previous periods
	Recommendations []string               `json:"recommendations"`
	Alerts          []UsageAnomaly         `json:"alerts"`
}

// NewUsageAnalyticsService creates a new usage analytics service
func NewUsageAnalyticsService(dbPool *pgxpool.Pool) *UsageAnalyticsService {
	return &UsageAnalyticsService{
		dbPool:       dbPool,
		usageTracker: database.NewUsageTracker(),
	}
}

// GenerateUsageReport generates a comprehensive usage report
func (ua *UsageAnalyticsService) GenerateUsageReport(projectID uuid.UUID, reportType string, startDate, endDate time.Time) (*UsageReport, error) {
	report := &UsageReport{
		ID:              uuid.New(),
		ProjectID:       projectID,
		ReportType:      reportType,
		StartDate:       startDate,
		EndDate:         endDate,
		CreatedAt:       time.Now(),
		Summary:         &UsageSummary{},
		Comparisons:     make(map[string]interface{}),
		Recommendations: []string{},
		Alerts:          []UsageAnomaly{},
	}

	// Get resource usage for the period
	usageRecords, err := ua.usageTracker.GetProjectUsage(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get project usage: %v", err)
	}

	// Aggregate usage by resource
	resources := make(map[string]float64)
	for _, record := range usageRecords {
		resources[record.Resource] += record.Value
	}

	// Get quotas for the project
	quotas, err := ua.getProjectQuotas(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project quotas: %v", err)
	}

	// Calculate quota utilization
	quotaUtilization := make(map[string]float64)
	for resource, usage := range resources {
		if quota, exists := quotas[resource]; exists && quota > 0 {
			quotaUtilization[resource] = (usage / quota) * 100
		} else {
			// If no quota is set, we'll consider it unlimited (0% utilization)
			quotaUtilization[resource] = 0
		}
	}

	// Detect anomalies in usage
	anomalies, err := ua.detectUsageAnomalies(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to detect usage anomalies: %v", err)
	}

	// Calculate trends
	trends, err := ua.calculateTrends(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate trends: %v", err)
	}

	// Generate recommendations
	recommendations := ua.generateRecommendations(resources, quotas, quotaUtilization)

	// Set summary
	report.Summary = &UsageSummary{
		PeriodStart:      startDate,
		PeriodEnd:        endDate,
		Resources:        resources,
		Quotas:           quotas,
		QuotaUtilization: quotaUtilization,
		Anomalies:        anomalies,
		Trends:           trends,
	}

	report.Recommendations = recommendations

	// Save report to database
	err = ua.saveUsageReport(report)
	if err != nil {
		return nil, fmt.Errorf("failed to save usage report: %v", err)
	}

	return report, nil
}

// GetUsageSummary gets a summary of usage for a specific period
func (ua *UsageAnalyticsService) GetUsageSummary(projectID uuid.UUID, startDate, endDate time.Time) (*UsageSummary, error) {
	usageRecords, err := ua.usageTracker.GetProjectUsage(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get project usage: %v", err)
	}

	// Aggregate usage by resource
	resources := make(map[string]float64)
	for _, record := range usageRecords {
		resources[record.Resource] += record.Value
	}

	// Get quotas for the project
	quotas, err := ua.getProjectQuotas(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project quotas: %v", err)
	}

	// Calculate quota utilization
	quotaUtilization := make(map[string]float64)
	for resource, usage := range resources {
		if quota, exists := quotas[resource]; exists && quota > 0 {
			quotaUtilization[resource] = (usage / quota) * 100
		} else {
			// If no quota is set, we'll consider it unlimited (0% utilization)
			quotaUtilization[resource] = 0
		}
	}

	// Detect anomalies
	anomalies, err := ua.detectUsageAnomalies(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to detect usage anomalies: %v", err)
	}

	// Calculate trends
	trends, err := ua.calculateTrends(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate trends: %v", err)
	}

	summary := &UsageSummary{
		PeriodStart:      startDate,
		PeriodEnd:        endDate,
		Resources:        resources,
		Quotas:           quotas,
		QuotaUtilization: quotaUtilization,
		Anomalies:        anomalies,
		Trends:           trends,
	}

	return summary, nil
}

// GetResourceUsageTrend gets the trend of a specific resource usage over time
func (ua *UsageAnalyticsService) GetResourceUsageTrend(projectID uuid.UUID, resource string, startDate, endDate time.Time, interval string) ([]TimePoint, error) {
	var timePoints []TimePoint

	// Define the interval for querying
	var intervalDuration time.Duration
	switch interval {
	case "hourly":
		intervalDuration = time.Hour
	case "daily":
		intervalDuration = 24 * time.Hour
	case "weekly":
		intervalDuration = 7 * 24 * time.Hour
	case "monthly":
		// Monthly intervals are more complex, so we'll use 30 days as an approximation
		intervalDuration = 30 * 24 * time.Hour
	default:
		intervalDuration = 24 * time.Hour // Default to daily
	}

	// Query usage data for each interval
	currentTime := startDate
	for currentTime.Before(endDate) {
		intervalEnd := currentTime.Add(intervalDuration)
		if intervalEnd.After(endDate) {
			intervalEnd = endDate
		}

		// Get usage for this interval
		usage, err := ua.usageTracker.GetResourceUsage(projectID, resource, currentTime, intervalEnd)
		if err != nil {
			return nil, fmt.Errorf("failed to get resource usage: %v", err)
		}

		timePoints = append(timePoints, TimePoint{
			Timestamp: currentTime,
			Value:     usage,
		})

		currentTime = intervalEnd
	}

	return timePoints, nil
}

// detectUsageAnomalies detects unusual usage patterns
func (ua *UsageAnalyticsService) detectUsageAnomalies(projectID uuid.UUID, startDate, endDate time.Time) ([]UsageAnomaly, error) {
	var anomalies []UsageAnomaly

	// Get usage for the period
	usageRecords, err := ua.usageTracker.GetProjectUsage(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get usage records: %v", err)
	}

	// Group by resource and date for anomaly detection
	usageByDay := make(map[string]map[time.Time]float64)
	for _, record := range usageRecords {
		date := time.Date(record.PeriodStart.Year(), record.PeriodStart.Month(), record.PeriodStart.Day(), 0, 0, 0, 0, time.UTC)
		if usageByDay[record.Resource] == nil {
			usageByDay[record.Resource] = make(map[time.Time]float64)
		}
		usageByDay[record.Resource][date] += record.Value
	}

	// Check each resource for anomalies
	for resource, dailyUsage := range usageByDay {
		anomalyList := ua.analyzeDailyUsage(resource, dailyUsage, startDate, endDate)
		anomalies = append(anomalies, anomalyList...)
	}

	return anomalies, nil
}

// analyzeDailyUsage analyzes daily usage for anomalies
func (ua *UsageAnalyticsService) analyzeDailyUsage(resource string, dailyUsage map[time.Time]float64, startDate, endDate time.Time) []UsageAnomaly {
	var anomalies []UsageAnomaly

	// Calculate mean and standard deviation for this resource
	var values []float64
	for _, value := range dailyUsage {
		values = append(values, value)
	}

	if len(values) < 2 {
		// Not enough data points to detect anomalies
		return anomalies
	}

	mean := calculateMean(values)
	stdDev := calculateStdDev(values, mean)

	// Check each day for anomalies (using 2 standard deviations as threshold)
	for date, value := range dailyUsage {
		deviation := math.Abs(value - mean)
		if stdDev > 0 && deviation > 2*stdDev {
			// This is an anomaly
			percentage := (deviation / mean) * 100
			severity := "medium"
			if deviation > 3*stdDev {
				severity = "high"
			}
			if deviation > 4*stdDev {
				severity = "critical"
			}

			anomalies = append(anomalies, UsageAnomaly{
				Resource:    resource,
				Timestamp:   date,
				Value:       value,
				Expected:    mean,
				Deviation:   deviation,
				Percentage:  percentage,
				Description: fmt.Sprintf("Usage deviates significantly from average (mean: %.2f, std dev: %.2f)", mean, stdDev),
				Severity:    severity,
			})
		}
	}

	return anomalies
}

// calculateMean calculates the mean of a slice of floats
func calculateMean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}

// calculateStdDev calculates the standard deviation
func calculateStdDev(values []float64, mean float64) float64 {
	if len(values) < 2 {
		return 0
	}

	sumSquares := 0.0
	for _, value := range values {
		diff := value - mean
		sumSquares += diff * diff
	}
	variance := sumSquares / float64(len(values)-1)
	return math.Sqrt(variance)
}

// calculateTrends calculates usage trends
func (ua *UsageAnalyticsService) calculateTrends(projectID uuid.UUID, startDate, endDate time.Time) (map[string][]TimePoint, error) {
	trends := make(map[string][]TimePoint)

	// Get all usage records for the period
	usageRecords, err := ua.usageTracker.GetProjectUsage(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get usage records: %v", err)
	}

	// Group by resource
	resourceUsage := make(map[string][]TimePoint)
	for _, record := range usageRecords {
		resourceUsage[record.Resource] = append(resourceUsage[record.Resource], TimePoint{
			Timestamp: record.PeriodStart,
			Value:     record.Value,
		})
	}

	// For each resource, sort the time points and add to trends
	for resource, points := range resourceUsage {
		// Sort by timestamp
		for i := 0; i < len(points); i++ {
			for j := i + 1; j < len(points); j++ {
				if points[i].Timestamp.After(points[j].Timestamp) {
					points[i], points[j] = points[j], points[i]
				}
			}
		}
		trends[resource] = points
	}

	return trends, nil
}

// generateRecommendations generates recommendations based on usage patterns
func (ua *UsageAnalyticsService) generateRecommendations(resources, quotas, quotaUtilization map[string]float64) []string {
	var recommendations []string

	// Check for high quota utilization
	for resource, utilization := range quotaUtilization {
		if utilization > 90 {
			recommendations = append(recommendations, fmt.Sprintf("High utilization (%.1f%%) for %s - consider increasing quota", utilization, resource))
		} else if utilization > 75 {
			recommendations = append(recommendations, fmt.Sprintf("Moderate-high utilization (%.1f%%) for %s - monitor closely", utilization, resource))
		}
	}

	// Check for resources with no quotas set but significant usage
	for resource, usage := range resources {
		if _, hasQuota := quotas[resource]; !hasQuota && usage > 0 {
			recommendations = append(recommendations, fmt.Sprintf("Resource %s has significant usage (%.2f) but no quota set - consider setting a quota", resource, usage))
		}
	}

	// If no recommendations, add a general one
	if len(recommendations) == 0 {
		recommendations = append(recommendations, "Usage patterns appear stable and within expected ranges")
	}

	return recommendations
}

// getProjectQuotas gets the quotas for a project
func (ua *UsageAnalyticsService) getProjectQuotas(projectID uuid.UUID) (map[string]float64, error) {
	// In a real implementation, this would query the database to get quotas for a specific project
	// For now, we'll return a default set of quotas

	// Get the current subscription to determine quotas
	query := `
		SELECT st.name, st.monthly_fee, tq.resource, tq.quota_value
		FROM subscriptions s
		JOIN subscription_tiers st ON s.tier_id = st.id
		LEFT JOIN tier_quotas tq ON st.id = tq.tier_id
		WHERE s.project_id = $1 AND s.status = 'active'
	`

	rows, err := ua.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project quotas: %v", err)
	}
	defer rows.Close()

	quotas := make(map[string]float64)
	for rows.Next() {
		var tierName string
		var monthlyFee float64
		var resource *string
		var quotaValue *float64

		err := rows.Scan(&tierName, &monthlyFee, &resource, &quotaValue)
		if err != nil {
			continue // Skip this row if there's an error
		}

		if resource != nil && quotaValue != nil {
			quotas[*resource] = *quotaValue
		}
	}

	return quotas, nil
}

// saveUsageReport saves a usage report to the database
func (ua *UsageAnalyticsService) saveUsageReport(report *UsageReport) error {
	// In a real implementation, this would save the report to the database
	// For now, we'll just return nil
	return nil
}

// GetTopUsageResources gets the top N resources by usage
func (ua *UsageAnalyticsService) GetTopUsageResources(projectID uuid.UUID, startDate, endDate time.Time, limit int) (map[string]float64, error) {
	usageRecords, err := ua.usageTracker.GetProjectUsage(projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get project usage: %v", err)
	}

	// Aggregate usage by resource
	resources := make(map[string]float64)
	for _, record := range usageRecords {
		resources[record.Resource] += record.Value
	}

	// Sort and return top N resources
	sortedResources := make(map[string]float64)
	count := 0
	for count < limit {
		maxResource := ""
		maxValue := 0.0
		for resource, value := range resources {
			if value > maxValue {
				// Check if this resource is already in the result
				found := false
				for r := range sortedResources {
					if r == resource {
						found = true
						break
					}
				}
				if !found {
					maxResource = resource
					maxValue = value
				}
			}
		}
		if maxResource == "" {
			break // No more resources to add
		}
		sortedResources[maxResource] = maxValue
		count++
	}

	return sortedResources, nil
}

// GetUsageForecast predicts future usage based on historical data
func (ua *UsageAnalyticsService) GetUsageForecast(projectID uuid.UUID, resource string, days int) ([]TimePoint, error) {
	var forecast []TimePoint

	// Get historical data for the past 30 days
	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -30)

	historicalData, err := ua.GetResourceUsageTrend(projectID, resource, startDate, endDate, "daily")
	if err != nil {
		return nil, fmt.Errorf("failed to get historical data: %v", err)
	}

	if len(historicalData) < 7 {
		// Not enough data for forecasting
		return forecast, nil
	}

	// Simple linear regression for forecasting
	// In a real implementation, you'd use more sophisticated forecasting algorithms
	slope, intercept := ua.linearRegression(historicalData)

	// Generate forecast points
	currentTime := endDate
	for i := 0; i < days; i++ {
		currentTime = currentTime.AddDate(0, 0, 1) // Next day
		forecastValue := slope*float64(i+1) + intercept
		forecast = append(forecast, TimePoint{
			Timestamp: currentTime,
			Value:     forecastValue,
		})
	}

	return forecast, nil
}

// linearRegression performs simple linear regression
func (ua *UsageAnalyticsService) linearRegression(data []TimePoint) (slope, intercept float64) {
	if len(data) == 0 {
		return 0, 0
	}

	n := float64(len(data))
	var sumX, sumY, sumXY, sumX2 float64

	for i, point := range data {
		x := float64(i)
		y := point.Value

		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
	}

	slope = (n*sumXY - sumX*sumY) / (n*sumX2 - sumX*sumX)
	intercept = (sumY - slope*sumX) / n

	return slope, intercept
}
