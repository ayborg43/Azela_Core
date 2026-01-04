package monitoring

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"gospabase/internal/database"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// MessageType defines the type of message
type MessageType string

const (
	MessageTypeBroadcast MessageType = "broadcast"
	MessageTypePresence  MessageType = "presence"
	MessageTypeDBChange  MessageType = "db_change"
	MessageTypeJoin      MessageType = "join"
	MessageTypeLeave     MessageType = "leave"
	MessageTypePing      MessageType = "ping"
	MessageTypePong      MessageType = "pong"
)

// Message represents a message sent over the realtime connection
type Message struct {
	Type      MessageType            `json:"type"`
	Event     string                 `json:"event"`
	Topic     string                 `json:"topic"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp time.Time              `json:"timestamp"`
	UserID    *uuid.UUID             `json:"user_id,omitempty"`
}

// Client represents a connected client
type Client struct {
	ID     uuid.UUID
	Conn   *websocket.Conn
	Send   chan []byte
	UserID *uuid.UUID
	Topics map[string]bool
	Mutex  sync.RWMutex
}

// Hub maintains the set of active clients and broadcasts messages to them
type Hub struct {
	// Registered clients
	clients map[*Client]bool

	// Inbound messages from the clients
	broadcast chan []byte

	// Register requests from the clients
	register chan *Client

	// Unregister requests from clients
	unregister chan *Client

	// Topic-based message routing
	topicClients map[string]map[*Client]bool

	// Database change listeners
	dbListeners map[string]map[*Client]bool

	// Presence tracking
	presence map[string]map[uuid.UUID]*Client

	// Mutex for thread safety
	mutex sync.RWMutex // Added mutex for thread safety
}

// RuleEvaluator evaluates a single alert rule
type RuleEvaluator struct {
	rule         *AlertRule
	evaluateFunc func(*AlertRule) (bool, float64, error)
	lastResult   bool
	lastValue    float64
	lastChecked  time.Time
}

// NewHub creates a new realtime hub
func NewHub() *Hub {
	dbTracker := NewDBChangeTracker(database.DB)

	// Set up change tracking for all tables
	if err := dbTracker.SetupChangeTracking(); err != nil {
		log.Printf("Warning: failed to set up change tracking function: %v", err)
	}

	if err := dbTracker.SetupAllTableChangeTracking(); err != nil {
		log.Printf("Warning: failed to set up change tracking for all tables: %v", err)
	}

	hub := &Hub{
		broadcast:    make(chan []byte),
		register:     make(chan *Client),
		unregister:   make(chan *Client),
		clients:      make(map[*Client]bool),
		topicClients: make(map[string]map[*Client]bool),
		dbListeners:  make(map[string]map[*Client]bool),
		presence:     make(map[string]map[uuid.UUID]*Client),
		db:           database.DB,
		dbTracker:    dbTracker,
	}

	return hub
}

// Start starts the hub and handles client connections
func (h *Hub) Start() {
	if h.running {
		return
	}

	h.running = true
	log.Println("Starting hub")

	// Load existing alert rules from database
	err := h.loadAlertRules()
	if err != nil {
		log.Printf("Warning: failed to load alert rules: %v", err)
	}

	// Start evaluation loop
	go h.evaluationLoop()
}

// Stop stops the hub
func (h *Hub) Stop() {
	if !h.running {
		return
	}

	close(h.stopCh)
	h.running = false
	log.Println("Stopped hub")
}

// evaluationLoop runs the main evaluation loop
func (h *Hub) evaluationLoop() {
	ticker := time.NewTicker(10 * time.Second) // Check every 10 seconds
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			h.evaluateAllRules()
		case <-h.stopCh:
			return
		}
	}
}

// evaluateAllRules evaluates all active alert rules
func (h *Hub) evaluateAllRules() {
	h.mutex.RLock()
	defer h.mutex.RUnlock()

	for _, evaluator := range h.evaluators {
		if !evaluator.rule.Enabled {
			continue
		}

		// Check if it's time to evaluate this rule based on its interval
		if time.Since(evaluator.lastChecked) >= evaluator.rule.EvaluationInterval {
			fire, value, err := evaluator.evaluateFunc(evaluator.rule)
			if err != nil {
				log.Printf("Error evaluating rule %s: %v", evaluator.rule.Name, err)
				h.updateRuleError(evaluator.rule.ID, err.Error())
				continue
			}

			// Update last checked time
			evaluator.lastChecked = time.Now()
			evaluator.lastValue = value

			// Check if the condition has changed
			if fire && !evaluator.lastResult {
				// Condition just became true - start the "for" duration timer
				h.createAlert(evaluator.rule, value)
			} else if !fire && evaluator.lastResult {
				// Condition just became false - resolve any active alerts
				h.resolveAlert(evaluator.rule.ID)
			}

			evaluator.lastResult = fire
		}
	}
}

// CreateAlertRule creates a new alert rule
func (h *Hub) CreateAlertRule(rule *AlertRule) error {
	rule.ID = uuid.New()
	rule.CreatedAt = time.Now()
	rule.UpdatedAt = time.Now()

	// Validate the rule
	if err := h.validateAlertRule(rule); err != nil {
		return fmt.Errorf("invalid alert rule: %v", err)
	}

	// Create database record
	query := `
		INSERT INTO alert_rules (
			id, name, description, project_id, conditions, channels, evaluation_interval, for_duration, 
			labels, annotations, created_at, updated_at, enabled
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`

	conditionsJSON, err := json.Marshal(rule.Conditions)
	if err != nil {
		return fmt.Errorf("failed to marshal conditions: %v", err)
	}

	channelsJSON, err := json.Marshal(rule.Channels)
	if err != nil {
		return fmt.Errorf("failed to marshal channels: %v", err)
	}

	labelsJSON, err := json.Marshal(rule.Labels)
	if err != nil {
		return fmt.Errorf("failed to marshal labels: %v", err)
	}

	annotationsJSON, err := json.Marshal(rule.Annotations)
	if err != nil {
		return fmt.Errorf("failed to marshal annotations: %v", err)
	}

	_, err = h.dbPool.Exec(context.Background(), query,
		rule.ID, rule.Name, rule.Description, rule.ProjectID,
		conditionsJSON, channelsJSON, rule.EvaluationInterval.Seconds(), rule.ForDuration.Seconds(),
		labelsJSON, annotationsJSON, rule.CreatedAt, rule.UpdatedAt, rule.Enabled,
	)
	if err != nil {
		return fmt.Errorf("failed to create alert rule in database: %v", err)
	}

	// Add to in-memory store
	h.mutex.Lock()
	defer h.mutex.Unlock()

	h.alertRules[rule.ID] = rule

	// Create evaluator for this rule
	evaluator := &RuleEvaluator{
		rule:         rule,
		evaluateFunc: h.createEvaluationFunction(rule),
		lastChecked:  time.Now(),
	}

	h.evaluators[rule.ID] = evaluator

	return nil
}

// UpdateAlertRule updates an existing alert rule
func (h *Hub) UpdateAlertRule(ruleID uuid.UUID, updates map[string]interface{}) error {
	// Get the existing rule
	rule, err := h.GetAlertRule(ruleID)
	if err != nil {
		return fmt.Errorf("failed to get alert rule: %v", err)
	}

	// Apply updates
	if name, exists := updates["name"]; exists {
		rule.Name = name.(string)
	}
	if desc, exists := updates["description"]; exists {
		rule.Description = desc.(string)
	}
	if conditions, exists := updates["conditions"]; exists {
		rule.Conditions = conditions.([]AlertCondition)
	}
	if channels, exists := updates["channels"]; exists {
		rule.Channels = channels.([]uuid.UUID)
	}
	if interval, exists := updates["evaluation_interval"]; exists {
		rule.EvaluationInterval = time.Duration(interval.(float64)) * time.Second
	}
	if forDuration, exists := updates["for_duration"]; exists {
		rule.ForDuration = time.Duration(forDuration.(float64)) * time.Second
	}
	if labels, exists := updates["labels"]; exists {
		rule.Labels = labels.(map[string]string)
	}
	if annotations, exists := updates["annotations"]; exists {
		rule.Annotations = annotations.(map[string]string)
	}
	if enabled, exists := updates["enabled"]; exists {
		rule.Enabled = enabled.(bool)
	}

	rule.UpdatedAt = time.Now()

	// Update database
	query := `
		UPDATE alert_rules
		SET name = $1, description = $2, conditions = $3, channels = $4, 
		    evaluation_interval = $5, for_duration = $6, labels = $7, 
		    annotations = $8, updated_at = $9, enabled = $10
		WHERE id = $11
	`

	conditionsJSON, err := json.Marshal(rule.Conditions)
	if err != nil {
		return fmt.Errorf("failed to marshal conditions: %v", err)
	}

	channelsJSON, err := json.Marshal(rule.Channels)
	if err != nil {
		return fmt.Errorf("failed to marshal channels: %v", err)
	}

	labelsJSON, err := json.Marshal(rule.Labels)
	if err != nil {
		return fmt.Errorf("failed to marshal labels: %v", err)
	}

	annotationsJSON, err := json.Marshal(rule.Annotations)
	if err != nil {
		return fmt.Errorf("failed to marshal annotations: %v", err)
	}

	_, err = h.dbPool.Exec(context.Background(), query,
		rule.Name, rule.Description, conditionsJSON, channelsJSON,
		rule.EvaluationInterval.Seconds(), rule.ForDuration.Seconds(),
		labelsJSON, annotationsJSON, rule.UpdatedAt, rule.Enabled, rule.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update alert rule in database: %v", err)
	}

	// Update in-memory store
	h.mutex.Lock()
	defer h.mutex.Unlock()

	h.alertRules[rule.ID] = rule

	// Update the evaluator function
	if evaluator, exists := h.evaluators[rule.ID]; exists {
		evaluator.evaluateFunc = h.createEvaluationFunction(rule)
	}

	return nil
}

// DeleteAlertRule deletes an alert rule
func (h *Hub) DeleteAlertRule(ruleID uuid.UUID) error {
	// Delete from database
	query := `DELETE FROM alert_rules WHERE id = $1`
	_, err := h.dbPool.Exec(context.Background(), query, ruleID)
	if err != nil {
		return fmt.Errorf("failed to delete alert rule from database: %v", err)
	}

	// Remove from in-memory store
	h.mutex.Lock()
	defer h.mutex.Unlock()

	delete(h.alertRules, ruleID)
	delete(h.evaluators, ruleID)

	// Resolve any active alerts for this rule
	h.resolveAlert(ruleID)

	return nil
}

// GetAlertRule retrieves an alert rule by ID
func (h *Hub) GetAlertRule(ruleID uuid.UUID) (*AlertRule, error) {
	query := `
		SELECT id, name, description, project_id, conditions, channels, 
		       evaluation_interval, for_duration, labels, annotations, 
		       created_at, updated_at, enabled
		FROM alert_rules
		WHERE id = $1
	`

	var rule AlertRule
	var conditionsJSON, channelsJSON, labelsJSON, annotationsJSON []byte

	err := h.dbPool.QueryRow(context.Background(), query, ruleID).Scan(
		&rule.ID, &rule.Name, &rule.Description, &rule.ProjectID,
		&conditionsJSON, &channelsJSON, &rule.EvaluationInterval, &rule.ForDuration,
		&labelsJSON, &annotationsJSON, &rule.CreatedAt, &rule.UpdatedAt, &rule.Enabled,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert rule: %v", err)
	}

	err = json.Unmarshal(conditionsJSON, &rule.Conditions)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal conditions: %v", err)
	}

	err = json.Unmarshal(channelsJSON, &rule.Channels)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal channels: %v", err)
	}

	err = json.Unmarshal(labelsJSON, &rule.Labels)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal labels: %v", err)
	}

	err = json.Unmarshal(annotationsJSON, &rule.Annotations)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal annotations: %v", err)
	}

	return &rule, nil
}

// GetProjectAlertRules retrieves all alert rules for a project
func (h *Hub) GetProjectAlertRules(projectID uuid.UUID) ([]*AlertRule, error) {
	query := `
		SELECT id, name, description, project_id, conditions, channels, 
		       evaluation_interval, for_duration, labels, annotations, 
		       created_at, updated_at, enabled
		FROM alert_rules
		WHERE project_id = $1
		ORDER BY created_at DESC
	`

	rows, err := h.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get project alert rules: %v", err)
	}
	defer rows.Close()

	var rules []*AlertRule
	for rows.Next() {
		var rule AlertRule
		var conditionsJSON, channelsJSON, labelsJSON, annotationsJSON []byte

		err := rows.Scan(
			&rule.ID, &rule.Name, &rule.Description, &rule.ProjectID,
			&conditionsJSON, &channelsJSON, &rule.EvaluationInterval, &rule.ForDuration,
			&labelsJSON, &annotationsJSON, &rule.CreatedAt, &rule.UpdatedAt, &rule.Enabled,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan alert rule: %v", err)
		}

		err = json.Unmarshal(conditionsJSON, &rule.Conditions)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal conditions: %v", err)
		}

		err = json.Unmarshal(channelsJSON, &rule.Channels)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal channels: %v", err)
		}

		err = json.Unmarshal(labelsJSON, &rule.Labels)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal labels: %v", err)
		}

		err = json.Unmarshal(annotationsJSON, &rule.Annotations)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal annotations: %v", err)
		}

		rules = append(rules, &rule)
	}

	return rules, nil
}

// GetActiveAlerts retrieves all active alerts
func (h *Hub) GetActiveAlerts() ([]*Alert, error) {
	query := `
		SELECT id, rule_id, name, state, labels, annotations, starts_at, ends_at, value, created_at, updated_at
		FROM alerts
		WHERE state IN ('pending', 'firing')
		ORDER BY starts_at DESC
	`

	rows, err := h.dbPool.Query(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("failed to get active alerts: %v", err)
	}
	defer rows.Close()

	var alerts []*Alert
	for rows.Next() {
		var alert Alert
		var labelsJSON, annotationsJSON []byte
		var endsAt *time.Time

		err := rows.Scan(
			&alert.ID, &alert.RuleID, &alert.Name, &alert.State,
			&labelsJSON, &annotationsJSON, &alert.StartsAt, &endsAt,
			&alert.Value, &alert.CreatedAt, &alert.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan alert: %v", err)
		}

		err = json.Unmarshal(labelsJSON, &alert.Labels)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal alert labels: %v", err)
		}

		err = json.Unmarshal(annotationsJSON, &alert.Annotations)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal alert annotations: %v", err)
		}

		alert.EndsAt = endsAt

		alerts = append(alerts, &alert)
	}

	return alerts, nil
}

// validateAlertRule validates an alert rule
func (h *Hub) validateAlertRule(rule *AlertRule) error {
	if rule.Name == "" {
		return fmt.Errorf("rule name is required")
	}

	if len(rule.Conditions) == 0 {
		return fmt.Errorf("at least one condition is required")
	}

	// Validate operators
	for _, condition := range rule.Conditions {
		switch condition.Operator {
		case "gt", "lt", "eq", "gte", "lte":
			// Valid operators
		default:
			return fmt.Errorf("invalid operator: %s", condition.Operator)
		}
	}

	// Validate evaluation interval
	if rule.EvaluationInterval <= 0 {
		rule.EvaluationInterval = 30 * time.Second // Default to 30 seconds
	}

	// Validate for duration
	if rule.ForDuration <= 0 {
		rule.ForDuration = 0 // No "for" duration
	}

	return nil
}

// createEvaluationFunction creates a function to evaluate an alert rule
func (h *Hub) createEvaluationFunction(rule *AlertRule) func(*AlertRule) (bool, float64, error) {
	return func(r *AlertRule) (bool, float64, error) {
		// Evaluate each condition in the rule
		for _, condition := range r.Conditions {
			value, err := h.getValueForField(condition.Field, r.ProjectID)
			if err != nil {
				return false, 0, fmt.Errorf("failed to get value for field %s: %v", condition.Field, err)
			}

			fire := false
			switch condition.Operator {
			case "gt":
				fire = value > condition.Threshold
			case "lt":
				fire = value < condition.Threshold
			case "eq":
				fire = value == condition.Threshold
			case "gte":
				fire = value >= condition.Threshold
			case "lte":
				fire = value <= condition.Threshold
			}

			if !fire {
				// If any condition is not met, the entire rule doesn't fire
				return false, value, nil
			}
		}

		// All conditions are met
		firstFieldValue, err := h.getValueForField(r.Conditions[0].Field, r.ProjectID)
		if err != nil {
			return true, 0, err
		}
		return true, firstFieldValue, nil
	}
}

// getValueForField gets the current value for a specific field
func (h *Hub) getValueForField(field string, projectID uuid.UUID) (float64, error) {
	switch field {
	case "api_response_time_avg":
		return h.getAvgResponseTime(projectID)
	case "api_error_rate":
		return h.getErrorRate(projectID)
	case "api_requests_per_minute":
		return h.getRequestsPerMinute(projectID)
	case "storage_usage_gb":
		return h.getStorageUsage(projectID)
	case "database_connections":
		return h.getDatabaseConnections(projectID)
	case "cpu_usage_percent":
		return h.getCPUUsagePercent()
	case "memory_usage_percent":
		return h.getMemoryUsagePercent()
	default:
		// Check if it's a custom metric
		return h.getCustomMetricValue(field, projectID)
	}
}

// getAvgResponseTime gets the average API response time for a project
func (h *Hub) getAvgResponseTime(projectID uuid.UUID) (float64, error) {
	query := `
		SELECT AVG(value) as avg_response_time
		FROM metric_values
		WHERE metric_name = 'api_response_time' 
		  AND labels->>'project_id' = $1
		  AND recorded_at >= NOW() - INTERVAL '5 minutes'
	`

	var avgResponseTime *float64
	err := h.dbPool.QueryRow(context.Background(), query, projectID.String()).Scan(&avgResponseTime)
	if err != nil {
		return 0, fmt.Errorf("failed to get avg response time: %v", err)
	}

	if avgResponseTime == nil {
		return 0, nil
	}

	return *avgResponseTime, nil
}

// getErrorRate gets the error rate for a project
func (h *Hub) getErrorRate(projectID uuid.UUID) (float64, error) {
	query := `
		SELECT 
			CASE 
				WHEN total_requests = 0 THEN 0
				ELSE (error_requests * 100.0 / total_requests)
			END as error_rate
		FROM (
			SELECT 
				COUNT(*) as total_requests,
				COUNT(CASE WHEN status_code >= 400 THEN 1 END) as error_requests
			FROM api_logs
			WHERE project_id = $1
			  AND created_at >= NOW() - INTERVAL '5 minutes'
		) as subquery
	`

	var errorRate float64
	err := h.dbPool.QueryRow(context.Background(), query, projectID).Scan(&errorRate)
	if err != nil {
		return 0, fmt.Errorf("failed to get error rate: %v", err)
	}

	return errorRate, nil
}

// getRequestsPerMinute gets the API requests per minute for a project
func (h *Hub) getRequestsPerMinute(projectID uuid.UUID) (float64, error) {
	query := `
		SELECT COUNT(*) * 60.0 / EXTRACT(EPOCH FROM (NOW() - INTERVAL '5 minutes')) as requests_per_minute
		FROM api_logs
		WHERE project_id = $1
		  AND created_at >= NOW() - INTERVAL '5 minutes'
	`

	var rpm float64
	err := h.dbPool.QueryRow(context.Background(), query, projectID).Scan(&rpm)
	if err != nil {
		return 0, fmt.Errorf("failed to get requests per minute: %v", err)
	}

	return rpm, nil
}

// getStorageUsage gets the storage usage in GB for a project
func (h *Hub) getStorageUsage(projectID uuid.UUID) (float64, error) {
	query := `
		SELECT SUM(file_size_bytes) / (1024.0 * 1024.0 * 1024.0) as storage_gb
		FROM storage_objects
		WHERE project_id = $1
	`

	var storageGB *float64
	err := h.dbPool.QueryRow(context.Background(), query, projectID).Scan(&storageGB)
	if err != nil {
		return 0, fmt.Errorf("failed to get storage usage: %v", err)
	}

	if storageGB == nil {
		return 0, nil
	}

	return *storageGB, nil
}

// getDatabaseConnections gets the current database connections
func (h *Hub) getDatabaseConnections(projectID uuid.UUID) (float64, error) {
	// This would normally query database connection statistics
	// For now, we'll return a placeholder value
	return 0, nil
}

// getCPUUsagePercent gets the current CPU usage percentage
func (h *Hub) getCPUUsagePercent() (float64, error) {
	// In a real implementation, you'd get this from system metrics
	// For now, we'll return a placeholder value
	return 0, nil
}

// getMemoryUsagePercent gets the current memory usage percentage
func (h *Hub) getMemoryUsagePercent() (float64, error) {
	// In a real implementation, you'd get this from system metrics
	// For now, we'll return a placeholder value
	return 0, nil
}

// getCustomMetricValue gets the value of a custom metric
func (h *Hub) getCustomMetricValue(metricName string, projectID uuid.UUID) (float64, error) {
	query := `
		SELECT value
		FROM metric_values
		WHERE metric_name = $1
		  AND labels->>'project_id' = $2
		ORDER BY recorded_at DESC
		LIMIT 1
	`

	var value *float64
	err := h.dbPool.QueryRow(context.Background(), query, metricName, projectID.String()).Scan(&value)
	if err != nil {
		return 0, fmt.Errorf("failed to get custom metric value: %v", err)
	}

	if value == nil {
		return 0, nil
	}

	return *value, nil
}

// createAlert creates a new alert
func (h *Hub) createAlert(rule *AlertRule, value float64) error {
	alert := &Alert{
		ID:          uuid.New(),
		RuleID:      rule.ID,
		Name:        rule.Name,
		State:       "pending", // Start in pending state, will become firing after for_duration
		Labels:      make(map[string]string),
		Annotations: make(map[string]string),
		StartsAt:    time.Now(),
		Value:       value,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Copy labels from rule
	for k, v := range rule.Labels {
		alert.Labels[k] = v
	}
	alert.Labels["project_id"] = rule.ProjectID.String()
	alert.Labels["rule_id"] = rule.ID.String()

	// Copy annotations from rule
	for k, v := range rule.Annotations {
		alert.Annotations[k] = v
	}

	// Add value to annotations
	alert.Annotations["value"] = fmt.Sprintf("%.2f", value)
	alert.Annotations["threshold"] = fmt.Sprintf("%.2f", rule.Conditions[0].Threshold)

	// Insert into database
	query := `
		INSERT INTO alerts (
			id, rule_id, name, state, labels, annotations, starts_at, value, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`

	labelsJSON, err := json.Marshal(alert.Labels)
	if err != nil {
		return fmt.Errorf("failed to marshal alert labels: %v", err)
	}

	annotationsJSON, err := json.Marshal(alert.Annotations)
	if err != nil {
		return fmt.Errorf("failed to marshal alert annotations: %v", err)
	}

	_, err = h.dbPool.Exec(context.Background(), query,
		alert.ID, alert.RuleID, alert.Name, alert.State,
		labelsJSON, annotationsJSON, alert.StartsAt, alert.Value,
		alert.CreatedAt, alert.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create alert in database: %v", err)
	}

	// If the rule doesn't have a for_duration, immediately fire the alert
	if rule.ForDuration == 0 {
		return h.fireAlert(alert)
	}

	// Otherwise, start a goroutine to fire the alert after the for_duration
	go func() {
		time.Sleep(rule.ForDuration)

		// Check if the condition is still true
		currentValue, err := h.getValueForField(rule.Conditions[0].Field, rule.ProjectID)
		if err != nil {
			log.Printf("Error checking alert condition after for_duration: %v", err)
			return
		}

		// Check if condition is still met
		conditionMet := false
		for _, condition := range rule.Conditions {
			switch condition.Operator {
			case "gt":
				conditionMet = currentValue > condition.Threshold
			case "lt":
				conditionMet = currentValue < condition.Threshold
			case "eq":
				conditionMet = currentValue == condition.Threshold
			case "gte":
				conditionMet = currentValue >= condition.Threshold
			case "lte":
				conditionMet = currentValue <= condition.Threshold
			}

			if !conditionMet {
				break // If any condition is not met, stop checking
			}
		}

		if conditionMet {
			// Update alert to firing state
			h.fireAlert(alert)
		}
	}()

	return nil
}

// fireAlert fires an alert (changes state to firing and sends notifications)
func (h *Hub) fireAlert(alert *Alert) error {
	// Update alert state to firing
	query := `
		UPDATE alerts
		SET state = 'firing', updated_at = $1
		WHERE id = $2
	`

	_, err := h.dbPool.Exec(context.Background(), query, time.Now(), alert.ID)
	if err != nil {
		return fmt.Errorf("failed to update alert state to firing: %v", err)
	}

	alert.State = "firing"
	alert.UpdatedAt = time.Now()

	// Get the rule to access notification channels
	rule, err := h.GetAlertRule(alert.RuleID)
	if err != nil {
		return fmt.Errorf("failed to get alert rule: %v", err)
	}

	// Send notifications to configured channels
	for _, channelID := range rule.Channels {
		channel, err := h.GetAlertChannel(channelID)
		if err != nil {
			log.Printf("Error getting alert channel %s: %v", channelID, err)
			continue
		}

		err = h.sendAlertNotification(alert, channel)
		if err != nil {
			log.Printf("Error sending alert notification to channel %s: %v", channel.Name, err)
		}
	}

	return nil
}

// resolveAlert resolves an alert
func (h *Hub) resolveAlert(ruleID uuid.UUID) error {
	// Update all firing alerts for this rule to resolved state
	query := `
		UPDATE alerts
		SET state = 'resolved', ends_at = $1, updated_at = $2
		WHERE rule_id = $3 AND state IN ('pending', 'firing')
	`

	_, err := h.dbPool.Exec(context.Background(), query, time.Now(), time.Now(), ruleID)
	if err != nil {
		return fmt.Errorf("failed to resolve alerts: %v", err)
	}

	return nil
}

// GetAlertChannel retrieves an alert channel by ID
func (h *Hub) GetAlertChannel(channelID uuid.UUID) (*AlertChannel, error) {
	query := `
		SELECT id, name, type, config, created_at, updated_at, enabled
		FROM alert_channels
		WHERE id = $1
	`

	var channel AlertChannel
	var configJSON []byte

	err := h.dbPool.QueryRow(context.Background(), query, channelID).Scan(
		&channel.ID, &channel.Name, &channel.Type, &configJSON,
		&channel.CreatedAt, &channel.UpdatedAt, &channel.Enabled,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get alert channel: %v", err)
	}

	err = json.Unmarshal(configJSON, &channel.Config)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal alert channel config: %v", err)
	}

	return &channel, nil
}

// sendAlertNotification sends an alert notification to a channel
func (h *Hub) sendAlertNotification(alert *Alert, channel *AlertChannel) error {
	switch channel.Type {
	case "webhook":
		return h.sendWebhookNotification(alert, channel)
	case "email":
		return h.sendEmailNotification(alert, channel)
	case "slack":
		return h.sendSlackNotification(alert, channel)
	case "pagerduty":
		return h.sendPagerDutyNotification(alert, channel)
	default:
		return fmt.Errorf("unsupported alert channel type: %s", channel.Type)
	}
}

// sendWebhookNotification sends an alert to a webhook
func (h *Hub) sendWebhookNotification(alert *Alert, channel *AlertChannel) error {
	// Get webhook URL from config
	webhookURL, ok := channel.Config["url"].(string)
	if !ok {
		return fmt.Errorf("webhook URL not found in channel config")
	}

	// Create payload
	payload := map[string]interface{}{
		"alert":       alert,
		"title":       fmt.Sprintf("Alert: %s", alert.Name),
		"message":     fmt.Sprintf("Alert fired for rule: %s", alert.Name),
		"labels":      alert.Labels,
		"annotations": alert.Annotations,
		"value":       alert.Value,
		"timestamp":   time.Now().Format(time.RFC3339),
	}

	// Send HTTP POST request to webhook
	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %v", err)
	}

	resp, err := http.Post(webhookURL, "application/json", bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to send webhook notification: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status code: %d", resp.StatusCode)
	}

	return nil
}

// sendEmailNotification sends an alert via email
func (h *Hub) sendEmailNotification(alert *Alert, channel *AlertChannel) error {
	// In a real implementation, this would send an email
	// For now, we'll just log it
	log.Printf("Email notification would be sent for alert: %s", alert.Name)
	return nil
}

// sendSlackNotification sends an alert to Slack
func (h *Hub) sendSlackNotification(alert *Alert, channel *AlertChannel) error {
	// Get Slack webhook URL from config
	slackURL, ok := channel.Config["webhook_url"].(string)
	if !ok {
		return fmt.Errorf("Slack webhook URL not found in channel config")
	}

	// Create Slack message payload
	payload := map[string]interface{}{
		"text": fmt.Sprintf("Alert: %s", alert.Name),
		"attachments": []map[string]interface{}{
			{
				"color": "danger",
				"fields": []map[string]interface{}{
					{
						"title": "Rule",
						"value": alert.Name,
						"short": true,
					},
					{
						"title": "Value",
						"value": fmt.Sprintf("%.2f", alert.Value),
						"short": true,
					},
					{
						"title": "Labels",
						"value": fmt.Sprintf("%v", alert.Labels),
					},
					{
						"title": "Annotations",
						"value": fmt.Sprintf("%v", alert.Annotations),
					},
				},
				"footer": "Gospabase Alerting System",
				"ts":     time.Now().Unix(),
			},
		},
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal Slack payload: %v", err)
	}

	resp, err := http.Post(slackURL, "application/json", bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to send Slack notification: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Slack webhook returned status code: %d", resp.StatusCode)
	}

	return nil
}

// sendPagerDutyNotification sends an alert to PagerDuty
func (h *Hub) sendPagerDutyNotification(alert *Alert, channel *AlertChannel) error {
	// Get PagerDuty integration key from config
	integrationKey, ok := channel.Config["integration_key"].(string)
	if !ok {
		return fmt.Errorf("PagerDuty integration key not found in channel config")
	}

	// Create PagerDuty event payload
	payload := map[string]interface{}{
		"routing_key":  integrationKey,
		"event_action": "trigger",
		"payload": map[string]interface{}{
			"summary":  fmt.Sprintf("Alert: %s", alert.Name),
			"source":   "gospabase",
			"severity": "critical",
			"custom_details": map[string]interface{}{
				"rule":        alert.Name,
				"value":       alert.Value,
				"labels":      alert.Labels,
				"annotations": alert.Annotations,
			},
		},
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal PagerDuty payload: %v", err)
	}

	resp, err := http.Post("https://events.pagerduty.com/v2/enqueue", "application/json", bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to send PagerDuty notification: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("PagerDuty API returned status code: %d", resp.StatusCode)
	}

	return nil
}

// updateRuleError updates the last error for a rule
func (h *Hub) updateRuleError(ruleID uuid.UUID, errorStr string) {
	query := `UPDATE alert_rules SET last_error = $1, updated_at = $2 WHERE id = $3`

	_, err := h.dbPool.Exec(context.Background(), query, errorStr, time.Now(), ruleID)
	if err != nil {
		log.Printf("Error updating rule error: %v", err)
	}
}

// loadAlertRules loads all alert rules from the database
func (h *Hub) loadAlertRules() error {
	query := `
		SELECT id, name, description, project_id, conditions, channels, 
		       evaluation_interval, for_duration, labels, annotations, 
		       created_at, updated_at, enabled
		FROM alert_rules
		WHERE enabled = true
		ORDER BY created_at DESC
	`

	rows, err := h.dbPool.Query(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to load alert rules: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var rule AlertRule
		var conditionsJSON, channelsJSON, labelsJSON, annotationsJSON []byte

		err := rows.Scan(
			&rule.ID, &rule.Name, &rule.Description, &rule.ProjectID,
			&conditionsJSON, &channelsJSON, &rule.EvaluationInterval, &rule.ForDuration,
			&labelsJSON, &annotationsJSON, &rule.CreatedAt, &rule.UpdatedAt, &rule.Enabled,
		)
		if err != nil {
			return fmt.Errorf("failed to scan alert rule: %v", err)
		}

		err = json.Unmarshal(conditionsJSON, &rule.Conditions)
		if err != nil {
			return fmt.Errorf("failed to unmarshal conditions: %v", err)
		}

		err = json.Unmarshal(channelsJSON, &rule.Channels)
		if err != nil {
			return fmt.Errorf("failed to unmarshal channels: %v", err)
		}

		err = json.Unmarshal(labelsJSON, &rule.Labels)
		if err != nil {
			return fmt.Errorf("failed to unmarshal labels: %v", err)
		}

		err = json.Unmarshal(annotationsJSON, &rule.Annotations)
		if err != nil {
			return fmt.Errorf("failed to unmarshal annotations: %v", err)
		}

		// Add to in-memory store
		h.mutex.Lock()
		h.alertRules[rule.ID] = &rule

		// Create evaluator for this rule
		evaluator := &RuleEvaluator{
			rule:         &rule,
			evaluateFunc: h.createEvaluationFunction(&rule),
			lastChecked:  time.Now(),
		}

		h.evaluators[rule.ID] = evaluator
		h.mutex.Unlock()
	}

	return nil
}

// CreateAlertChannelsTable creates the necessary tables for alert channels
func (h *Hub) CreateAlertChannelsTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS alert_channels (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name VARCHAR(255) NOT NULL,
			type VARCHAR(50) NOT NULL, -- webhook, email, slack, pagerduty
			config JSONB NOT NULL, -- Channel-specific configuration
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW(),
			enabled BOOLEAN DEFAULT TRUE
		);
		
		CREATE TABLE IF NOT EXISTS alert_rules (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name VARCHAR(255) NOT NULL,
			description TEXT,
			project_id UUID NOT NULL,
			conditions JSONB NOT NULL, -- Array of AlertCondition objects
			channels UUID[], -- Array of alert channel IDs
			evaluation_interval INTERVAL DEFAULT INTERVAL '30 seconds',
			for_duration INTERVAL DEFAULT INTERVAL '0 seconds',
			labels JSONB DEFAULT '{}',
			annotations JSONB DEFAULT '{}',
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW(),
			enabled BOOLEAN DEFAULT TRUE,
			last_error TEXT
		);
		
		CREATE TABLE IF NOT EXISTS alerts (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			rule_id UUID NOT NULL,
			name VARCHAR(255) NOT NULL,
			state VARCHAR(20) NOT NULL DEFAULT 'pending', -- pending, firing, resolved
			labels JSONB DEFAULT '{}',
			annotations JSONB DEFAULT '{}',
			starts_at TIMESTAMP NOT NULL,
			ends_at TIMESTAMP,
			value DOUBLE PRECISION,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE INDEX IF NOT EXISTS idx_alert_rules_project_id ON alert_rules(project_id);
		CREATE INDEX IF NOT EXISTS idx_alert_rules_enabled ON alert_rules(enabled);
		CREATE INDEX IF NOT EXISTS idx_alerts_rule_id ON alerts(rule_id);
		CREATE INDEX IF NOT EXISTS idx_alerts_state ON alerts(state);
		CREATE INDEX IF NOT EXISTS idx_alerts_starts_at ON alerts(starts_at);
		
		-- Enable RLS on these tables
		ALTER TABLE alert_rules ENABLE ROW LEVEL SECURITY;
		ALTER TABLE alerts ENABLE ROW LEVEL SECURITY;
		
		-- Create RLS policies
		CREATE POLICY alert_rules_project_policy ON alert_rules
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM projects 
				WHERE projects.id = alert_rules.project_id 
				AND (projects.owner_id = auth.uid() OR EXISTS (
					SELECT 1 FROM project_members 
					WHERE project_members.project_id = alert_rules.project_id 
					AND project_members.user_id = auth.uid()
				))
			));
		
		CREATE POLICY alerts_project_policy ON alerts
			FOR ALL TO public
			USING (EXISTS (
				SELECT 1 FROM alert_rules 
				WHERE alert_rules.id = alerts.rule_id 
				AND EXISTS (
					SELECT 1 FROM projects 
					WHERE projects.id = alert_rules.project_id 
					AND (projects.owner_id = auth.uid() OR EXISTS (
						SELECT 1 FROM project_members 
						WHERE project_members.project_id = alert_rules.project_id 
						AND project_members.user_id = auth.uid()
					))
				)
			));
	`

	_, err := h.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create alerting tables: %v", err)
	}

	return nil
}
