package realtime

import (
	"context"
	"fmt"
	"strings"

	"gospabase/internal/rls"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RealtimePermissions manages permissions for real-time data access
type RealtimePermissions struct {
	rlsManager *rls.RLSManager
	dbPool     *pgxpool.Pool
}

// NewRealtimePermissions creates a new real-time permissions manager
func NewRealtimePermissions(dbPool *pgxpool.Pool) *RealtimePermissions {
	return &RealtimePermissions{
		rlsManager: rls.NewRLSManager(dbPool),
		dbPool:     dbPool,
	}
}

// CheckTopicAccess checks if a user has access to subscribe to a specific topic
func (rp *RealtimePermissions) CheckTopicAccess(userID uuid.UUID, topic string) (bool, error) {
	// Parse the topic to determine what kind of access is being requested
	if strings.HasPrefix(topic, "db:") {
		// Database change subscription
		tableName := strings.TrimPrefix(topic, "db:")
		return rp.checkDatabaseAccess(userID, tableName, "SELECT")
	} else if strings.HasPrefix(topic, "user:") {
		// User-specific topic
		targetUserIDStr := strings.TrimPrefix(topic, "user:")
		targetUserID, err := uuid.Parse(targetUserIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid user ID in topic: %v", err)
		}
		return userID == targetUserID, nil
	} else if strings.HasPrefix(topic, "project:") {
		// Project-specific topic
		projectIDStr := strings.TrimPrefix(topic, "project:")
		projectID, err := uuid.Parse(projectIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid project ID in topic: %v", err)
		}
		return rp.checkProjectAccess(userID, projectID)
	} else if strings.HasPrefix(topic, "function:") {
		// Function-specific topic
		functionIDStr := strings.TrimPrefix(topic, "function:")
		functionID, err := uuid.Parse(functionIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid function ID in topic: %v", err)
		}
		return rp.checkFunctionAccess(userID, functionID)
	} else {
		// Default topics like "presence", "global", etc. may have different rules
		return true, nil // For now, allow access to general topics
	}
}

// CheckMessageAccess checks if a user has permission to send a message to a topic
func (rp *RealtimePermissions) CheckMessageAccess(userID uuid.UUID, topic string, payload map[string]interface{}) (bool, error) {
	// For database change topics, users typically can't send messages directly
	if strings.HasPrefix(topic, "db:") {
		return false, fmt.Errorf("users cannot send messages to database change topics directly")
	}

	// For user-specific topics, only the user themselves can send messages
	if strings.HasPrefix(topic, "user:") {
		targetUserIDStr := strings.TrimPrefix(topic, "user:")
		targetUserID, err := uuid.Parse(targetUserIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid user ID in topic: %v", err)
		}
		return userID == targetUserID, nil
	}

	// For project topics, check if user has access to the project
	if strings.HasPrefix(topic, "project:") {
		projectIDStr := strings.TrimPrefix(topic, "project:")
		projectID, err := uuid.Parse(projectIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid project ID in topic: %v", err)
		}
		return rp.checkProjectAccess(userID, projectID)
	}

	// For function topics
	if strings.HasPrefix(topic, "function:") {
		functionIDStr := strings.TrimPrefix(topic, "function:")
		functionID, err := uuid.Parse(functionIDStr)
		if err != nil {
			return false, fmt.Errorf("invalid function ID in topic: %v", err)
		}
		return rp.checkFunctionAccess(userID, functionID)
	}

	// Default case - allow access
	return true, nil
}

// CheckDatabaseAccess checks if a user has access to a specific database table
func (rp *RealtimePermissions) CheckDatabaseAccess(userID uuid.UUID, tableName, operation string) (bool, error) {
	return rp.checkDatabaseAccess(userID, tableName, operation)
}

// checkDatabaseAccess is the internal implementation for database access checks
func (rp *RealtimePermissions) checkDatabaseAccess(userID uuid.UUID, tableName, operation string) (bool, error) {
	// First check if RLS is enabled for this table
	query := `
		SELECT row_level_security 
		FROM information_schema.tables 
		WHERE table_name = $1 AND table_schema = 'public'
	`

	var rlsEnabled bool
	err := rp.dbPool.QueryRow(context.Background(), query, tableName).Scan(&rlsEnabled)
	if err != nil {
		// If we can't determine RLS status, be conservative and deny access
		return false, fmt.Errorf("failed to check table RLS status: %v", err)
	}

	if !rlsEnabled {
		// If RLS is not enabled, we might still want to apply some checks
		// For now, we'll allow access if RLS is disabled
		return true, nil
	}

	// If RLS is enabled, we need to verify the user can access the table
	// This is a simplified check - in a real implementation, you'd need to
	// check if the user can actually access any records in the table
	testQuery := fmt.Sprintf("SELECT 1 FROM %s WHERE false LIMIT 1", tableName)

	// Set the RLS context for this user
	ctx := context.Background()
	rlsQuery := "SELECT set_config('request.jwt.claim.sub', $1, false)"
	_, err = rp.dbPool.Exec(ctx, rlsQuery, userID.String())
	if err != nil {
		return false, fmt.Errorf("failed to set RLS context: %v", err)
	}

	// Try to execute the test query
	rows, err := rp.dbPool.Query(ctx, testQuery)
	if err != nil {
		// If the query fails, it might be due to RLS restrictions
		return false, nil
	}
	rows.Close()

	// If we got here, the user has at least basic access to the table
	return true, nil
}

// checkProjectAccess checks if a user has access to a specific project
func (rp *RealtimePermissions) checkProjectAccess(userID uuid.UUID, projectID uuid.UUID) (bool, error) {
	// Check if the user is the owner of the project or a member
	query := `
		SELECT COUNT(*) 
		FROM projects 
		WHERE id = $1 AND owner_id = $2
		UNION ALL
		SELECT COUNT(*) 
		FROM project_members 
		WHERE project_id = $1 AND user_id = $2
	`

	var ownerCount, memberCount int
	err := rp.dbPool.QueryRow(context.Background(), query, projectID, userID).Scan(&ownerCount, &memberCount)
	if err != nil {
		return false, fmt.Errorf("failed to check project access: %v", err)
	}

	return ownerCount > 0 || memberCount > 0, nil
}

// checkFunctionAccess checks if a user has access to a specific function
func (rp *RealtimePermissions) checkFunctionAccess(userID uuid.UUID, functionID uuid.UUID) (bool, error) {
	// Check if the user is the owner of the function
	query := `
		SELECT COUNT(*) 
		FROM edge_functions 
		WHERE id = $1 AND owner_id = $2
	`

	var count int
	err := rp.dbPool.QueryRow(context.Background(), query, functionID, userID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check function access: %v", err)
	}

	return count > 0, nil
}

// GetAccessibleTopicsForUser returns all topics a user has access to
func (rp *RealtimePermissions) GetAccessibleTopicsForUser(userID uuid.UUID) ([]string, error) {
	var accessibleTopics []string

	// Add general topics
	accessibleTopics = append(accessibleTopics, "presence", "global")

	// Add user-specific topic
	accessibleTopics = append(accessibleTopics, fmt.Sprintf("user:%s", userID.String()))

	// Get user's projects
	projects, err := rp.getUserProjects(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user projects: %v", err)
	}

	for _, projectID := range projects {
		accessibleTopics = append(accessibleTopics, fmt.Sprintf("project:%s", projectID.String()))
	}

	// Get user's functions
	functions, err := rp.getUserFunctions(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user functions: %v", err)
	}

	for _, functionID := range functions {
		accessibleTopics = append(accessibleTopics, fmt.Sprintf("function:%s", functionID.String()))
	}

	return accessibleTopics, nil
}

// getUserProjects gets all projects a user has access to
func (rp *RealtimePermissions) getUserProjects(userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT id FROM projects WHERE owner_id = $1
		UNION
		SELECT project_id FROM project_members WHERE user_id = $1
	`

	rows, err := rp.dbPool.Query(context.Background(), query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query user projects: %v", err)
	}
	defer rows.Close()

	var projectIDs []uuid.UUID
	for rows.Next() {
		var projectID uuid.UUID
		err := rows.Scan(&projectID)
		if err != nil {
			return nil, fmt.Errorf("failed to scan project ID: %v", err)
		}
		projectIDs = append(projectIDs, projectID)
	}

	return projectIDs, nil
}

// getUserFunctions gets all functions a user owns
func (rp *RealtimePermissions) getUserFunctions(userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT id FROM edge_functions WHERE owner_id = $1
	`

	rows, err := rp.dbPool.Query(context.Background(), query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query user functions: %v", err)
	}
	defer rows.Close()

	var functionIDs []uuid.UUID
	for rows.Next() {
		var functionID uuid.UUID
		err := rows.Scan(&functionID)
		if err != nil {
			return nil, fmt.Errorf("failed to scan function ID: %v", err)
		}
		functionIDs = append(functionIDs, functionID)
	}

	return functionIDs, nil
}

// ValidateDBChangePermission validates if a user can receive a specific database change
func (rp *RealtimePermissions) ValidateDBChangePermission(userID uuid.UUID, tableName string, operation string, recordData map[string]interface{}) (bool, error) {
	// This is a more granular check that validates if a user should receive
	// a specific database change notification based on RLS policies

	// For now, we'll return true if the user has general access to the table
	// In a real implementation, you'd need to check if the specific record
	// would be accessible to the user based on RLS policies
	return rp.checkDatabaseAccess(userID, tableName, operation)
}
