package rls

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/google/uuid"
)

// RLSManager handles Row Level Security policies
type RLSManager struct {
	db *pgxpool.Pool
}

// Policy represents an RLS policy
type Policy struct {
	Name        string
	TableName   string
	Operation   string // SELECT, INSERT, UPDATE, DELETE, ALL
	Expression  string // The policy expression
	Role        string // Role the policy applies to (empty means PUBLIC)
	Permissive  bool   // true for permissive, false for restrictive
}

// NewRLSManager creates a new RLS manager
func NewRLSManager(db *pgxpool.Pool) *RLSManager {
	return &RLSManager{
		db: db,
	}
}

// EnableRLS enables Row Level Security on a table
func (r *RLSManager) EnableRLS(tableName string) error {
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	query := fmt.Sprintf("ALTER TABLE %s ENABLE ROW LEVEL SECURITY", tableName)
	_, err := r.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to enable RLS on table %s: %v", tableName, err)
	}

	log.Printf("RLS enabled on table: %s", tableName)
	return nil
}

// DisableRLS disables Row Level Security on a table
func (r *RLSManager) DisableRLS(tableName string) error {
	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	query := fmt.Sprintf("ALTER TABLE %s DISABLE ROW LEVEL SECURITY", tableName)
	_, err := r.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to disable RLS on table %s: %v", tableName, err)
	}

	log.Printf("RLS disabled on table: %s", tableName)
	return nil
}

// CreatePolicy creates a new RLS policy
func (r *RLSManager) CreatePolicy(policy Policy) error {
	if !isValidTableName(policy.TableName) {
		return fmt.Errorf("invalid table name: %s", policy.TableName)
	}

	if !isValidPolicyName(policy.Name) {
		return fmt.Errorf("invalid policy name: %s", policy.Name)
	}

	// Validate operation
	operation := strings.ToUpper(policy.Operation)
	if operation != "SELECT" && operation != "INSERT" && operation != "UPDATE" && operation != "DELETE" && operation != "ALL" && operation != "" {
		return fmt.Errorf("invalid operation: %s", policy.Operation)
	}

	// Build the policy query
	query := fmt.Sprintf("CREATE POLICY %s ON %s", policy.Name, policy.TableName)

	if policy.Role != "" {
		if !isValidRoleName(policy.Role) {
			return fmt.Errorf("invalid role name: %s", policy.Role)
		}
		query += fmt.Sprintf(" TO %s", policy.Role)
	}

	if operation != "" && operation != "ALL" {
		query += fmt.Sprintf(" FOR %s", operation)
	}

	query += fmt.Sprintf(" USING (%s)", policy.Expression)

	_, err := r.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create policy %s on table %s: %v", policy.Name, policy.TableName, err)
	}

	log.Printf("Created RLS policy: %s on table: %s", policy.Name, policy.TableName)
	return nil
}

// DropPolicy removes an RLS policy
func (r *RLSManager) DropPolicy(policyName, tableName string) error {
	if !isValidPolicyName(policyName) {
		return fmt.Errorf("invalid policy name: %s", policyName)
	}

	if !isValidTableName(tableName) {
		return fmt.Errorf("invalid table name: %s", tableName)
	}

	query := fmt.Sprintf("DROP POLICY IF EXISTS %s ON %s", policyName, tableName)
	_, err := r.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to drop policy %s on table %s: %v", policyName, tableName, err)
	}

	log.Printf("Dropped RLS policy: %s on table: %s", policyName, tableName)
	return nil
}

// ListPolicies lists all policies for a table
func (r *RLSManager) ListPolicies(tableName string) ([]Policy, error) {
	if !isValidTableName(tableName) {
		return nil, fmt.Errorf("invalid table name: %s", tableName)
	}

	query := `
		SELECT policyname, tablename, permissive, roles, cmd, qual
		FROM pg_policies 
		WHERE schemaname = 'public' AND tablename = $1
		ORDER BY policyname
	`

	rows, err := r.db.Query(context.Background(), query, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to list policies for table %s: %v", tableName, err)
	}
	defer rows.Close()

	var policies []Policy
	for rows.Next() {
		var policy Policy
		var roles []string
		var cmd *string
		var qual *string

		err := rows.Scan(&policy.Name, &policy.TableName, &policy.Permissive, &roles, &cmd, &qual)
		if err != nil {
			return nil, fmt.Errorf("failed to scan policy: %v", err)
		}

		if cmd != nil {
			policy.Operation = *cmd
		}
		if qual != nil {
			policy.Expression = *qual
		}

		policies = append(policies, policy)
	}

	return policies, nil
}

// SetRLSForUserIsolation creates policies for user isolation
func (r *RLSManager) SetRLSForUserIsolation() error {
	// Policy for users table - users can only access their own data
	userPolicy := Policy{
		Name:       "user_isolation_policy",
		TableName:  "users",
		Operation:  "ALL",
		Expression: "auth.uid() = id",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(userPolicy); err != nil {
		return fmt.Errorf("failed to create user isolation policy: %v", err)
	}

	// Policy for user_profiles table
	profilePolicy := Policy{
		Name:       "profile_isolation_policy",
		TableName:  "user_profiles",
		Operation:  "ALL",
		Expression: "auth.uid() = user_id",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(profilePolicy); err != nil {
		return fmt.Errorf("failed to create profile isolation policy: %v", err)
	}

	// Policy for projects table - users can access projects they own
	projectPolicy := Policy{
		Name:       "project_owner_policy",
		TableName:  "projects",
		Operation:  "ALL",
		Expression: "auth.uid() = owner_id",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(projectPolicy); err != nil {
		return fmt.Errorf("failed to create project owner policy: %v", err)
	}

	// Policy for project_members table - users can access projects they're members of
	memberPolicy := Policy{
		Name:       "project_member_policy",
		TableName:  "project_members",
		Operation:  "ALL",
		Expression: "auth.uid() = user_id OR EXISTS (SELECT 1 FROM projects WHERE projects.id = project_members.project_id AND projects.owner_id = auth.uid())",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(memberPolicy); err != nil {
		return fmt.Errorf("failed to create project member policy: %v", err)
	}

	// Policy for api_keys table - users can access API keys for projects they have access to
	apiKeyPolicy := Policy{
		Name:       "api_key_project_policy",
		TableName:  "api_keys",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM projects WHERE projects.id = api_keys.project_id AND (projects.owner_id = auth.uid() OR EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = api_keys.project_id AND project_members.user_id = auth.uid())))",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(apiKeyPolicy); err != nil {
		return fmt.Errorf("failed to create API key project policy: %v", err)
	}

	// Policy for project_usage table
	usagePolicy := Policy{
		Name:       "project_usage_project_policy",
		TableName:  "project_usage",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM projects WHERE projects.id = project_usage.project_id AND (projects.owner_id = auth.uid() OR EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = project_usage.project_id AND project_members.user_id = auth.uid())))",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(usagePolicy); err != nil {
		return fmt.Errorf("failed to create project usage policy: %v", err)
	}

	// Policy for subscriptions table
	subscriptionPolicy := Policy{
		Name:       "subscription_project_policy",
		TableName:  "subscriptions",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM projects WHERE projects.id = subscriptions.project_id AND (projects.owner_id = auth.uid() OR EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = subscriptions.project_id AND project_members.user_id = auth.uid())))",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(subscriptionPolicy); err != nil {
		return fmt.Errorf("failed to create subscription policy: %v", err)
	}

	// Policy for invoices table
	invoicePolicy := Policy{
		Name:       "invoice_project_policy",
		TableName:  "invoices",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM projects WHERE projects.id = invoices.project_id AND (projects.owner_id = auth.uid() OR EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = invoices.project_id AND project_members.user_id = auth.uid())))",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(invoicePolicy); err != nil {
		return fmt.Errorf("failed to create invoice policy: %v", err)
	}

	// Policy for edge_functions table - users can access functions they own
	functionPolicy := Policy{
		Name:       "function_owner_policy",
		TableName:  "edge_functions",
		Operation:  "ALL",
		Expression: "auth.uid() = owner_id",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(functionPolicy); err != nil {
		return fmt.Errorf("failed to create function owner policy: %v", err)
	}

	// Policy for function_versions table - users can access versions of functions they own
	versionPolicy := Policy{
		Name:       "function_version_owner_policy",
		TableName:  "function_versions",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM edge_functions WHERE edge_functions.id = function_versions.function_id AND edge_functions.owner_id = auth.uid())",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(versionPolicy); err != nil {
		return fmt.Errorf("failed to create function version owner policy: %v", err)
	}

	// Policy for function_deployments table - users can access deployments of functions they own
	deploymentPolicy := Policy{
		Name:       "function_deployment_owner_policy",
		TableName:  "function_deployments",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM edge_functions WHERE edge_functions.id = function_deployments.function_id AND edge_functions.owner_id = auth.uid())",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(deploymentPolicy); err != nil {
		return fmt.Errorf("failed to create function deployment owner policy: %v", err)
	}

	// Policy for function_secrets table - users can access secrets of functions they own
	secretPolicy := Policy{
		Name:       "function_secret_owner_policy",
		TableName:  "function_secrets",
		Operation:  "ALL",
		Expression: "EXISTS (SELECT 1 FROM edge_functions WHERE edge_functions.id = function_secrets.function_id AND edge_functions.owner_id = auth.uid())",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(secretPolicy); err != nil {
		return fmt.Errorf("failed to create function secret owner policy: %v", err)
	}

	return nil
}

// SetRLSForProjectIsolation creates policies for project-based isolation
func (r *RLSManager) SetRLSForProjectIsolation() error {
	// Projects table - users can only access projects they own or are members of
	projectPolicy := Policy{
		Name:       "project_access_policy",
		TableName:  "projects",
		Operation:  "ALL",
		Expression: "auth.uid() = owner_id OR EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = projects.id AND project_members.user_id = auth.uid())",
		Role:       "public",
		Permissive: true,
	}
	if err := r.CreatePolicy(projectPolicy); err != nil {
		return fmt.Errorf("failed to create project access policy: %v", err)
	}

	return nil
}

// SetRLSForAdminAccess creates policies that allow admin access to all records
func (r *RLSManager) SetRLSForAdminAccess(adminRole string) error {
	if adminRole == "" {
		adminRole = "admin"
	}

	// Admin policy for users table - admins can access all users
	adminUserPolicy := Policy{
		Name:       "admin_users_access_policy",
		TableName:  "users",
		Operation:  "ALL",
		Expression: "true", // Always true for admins
		Role:       adminRole,
		Permissive: true,
	}
	if err := r.CreatePolicy(adminUserPolicy); err != nil {
		return fmt.Errorf("failed to create admin users access policy: %v", err)
	}

	// Admin policy for projects table
	adminProjectPolicy := Policy{
		Name:       "admin_projects_access_policy",
		TableName:  "projects",
		Operation:  "ALL",
		Expression: "true", // Always true for admins
		Role:       adminRole,
		Permissive: true,
	}
	if err := r.CreatePolicy(adminProjectPolicy); err != nil {
		return fmt.Errorf("failed to create admin projects access policy: %v", err)
	}

	return nil
}

// CheckUserAccess checks if a user has access to a specific record
func (r *RLSManager) CheckUserAccess(userID uuid.UUID, tableName, recordIDColumn, recordID string) (bool, error) {
	if !isValidTableName(tableName) {
		return false, fmt.Errorf("invalid table name: %s", tableName)
	}

	// This is a simplified check - in a real implementation, you'd need to check
	// the actual RLS policies that are in place
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = $1", tableName, recordIDColumn)
	
	var count int
	err := r.db.QueryRow(context.Background(), query, recordID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check access: %v", err)
	}

	return count > 0, nil
}

// isValidTableName validates table name to prevent SQL injection
func isValidTableName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// isValidPolicyName validates policy name to prevent SQL injection
func isValidPolicyName(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// isValidRoleName validates role name to prevent SQL injection
func isValidRoleName(name string) bool {
	if name == "" {
		return true // Empty role means PUBLIC
	}

	if len(name) > 63 {
		return false
	}

	// Check if name contains only allowed characters
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// InitializeDefaultRLSPolicies sets up default RLS policies for all tables
func (r *RLSManager) InitializeDefaultRLSPolicies() error {
	tables := []string{
		"users",
		"user_profiles", 
		"projects",
		"project_members",
		"api_keys",
		"project_usage",
		"subscriptions",
		"invoices",
		"subscription_tiers",
		"tier_quotas",
		"edge_functions",
		"function_versions",
		"function_deployments",
		"function_secrets",
	}

	// Enable RLS on all tables
	for _, table := range tables {
		if err := r.EnableRLS(table); err != nil {
			log.Printf("Warning: failed to enable RLS on table %s: %v", table, err)
		}
	}

	// Set up user isolation policies
	if err := r.SetRLSForUserIsolation(); err != nil {
		return fmt.Errorf("failed to set up user isolation policies: %v", err)
	}

	return nil
}