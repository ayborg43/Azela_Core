package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	pgxpgconn "github.com/jackc/pgx/v5/pgconn"
)

// Migration represents a database migration
type Migration struct {
	ID          int
	Name        string
	Description string
	UpSQL       string
	DownSQL     string
}

// RunMigrations executes pending migrations
func RunMigrations() error {
	// Create migrations table if it doesn't exist
	_, err := DB.Exec(context.Background(), `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) UNIQUE NOT NULL,
			description TEXT,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %v", err)
	}

	// Define migrations
	migrations := []Migration{
		{
			Name:        "users_table",
			Description: "Create users table for authentication",
			UpSQL: `
				CREATE TABLE users (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					email VARCHAR(255) UNIQUE NOT NULL,
					password_hash VARCHAR(255) NOT NULL,
					email_confirmed BOOLEAN DEFAULT FALSE,
					email_confirm_token VARCHAR(255),
					recovery_token VARCHAR(255),
					recovery_sent_at TIMESTAMP,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				CREATE INDEX idx_users_email ON users(email);
			`,
			DownSQL: "DROP TABLE IF EXISTS users;",
		},
		{
			Name:        "user_profiles_table",
			Description: "Create user profiles table",
			UpSQL: `
				CREATE TABLE user_profiles (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					user_id UUID REFERENCES users(id) ON DELETE CASCADE,
					first_name VARCHAR(100),
					last_name VARCHAR(100),
					avatar_url TEXT,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);
				
				CREATE INDEX idx_user_profiles_user_id ON user_profiles(user_id);
			`,
			DownSQL: "DROP TABLE IF EXISTS user_profiles;",
		},
		{
			Name:        "auth_schema",
			Description: "Create auth schema and helper functions",
			UpSQL: `
				CREATE SCHEMA IF NOT EXISTS auth;

				CREATE OR REPLACE FUNCTION auth.uid() RETURNS uuid AS $$
				  SELECT nullif(current_setting('request.jwt.claim.sub', true), '')::uuid;
				$$ LANGUAGE sql STABLE;
			`,
			DownSQL: `
				DROP FUNCTION IF EXISTS auth.uid();
				DROP SCHEMA IF EXISTS auth;
			`,
		},
		{
			Name:        "projects_table",
			Description: "Create projects table for multi-tenancy",
			UpSQL: `
				CREATE TABLE projects (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					name VARCHAR(255) NOT NULL,
					description TEXT,
					owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				CREATE INDEX idx_projects_owner_id ON projects(owner_id);
			`,
			DownSQL: "DROP TABLE IF EXISTS projects;",
		},
		{
			Name:        "project_members_table",
			Description: "Create project members table for team management",
			UpSQL: `
				CREATE TABLE project_members (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
					user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					role VARCHAR(50) DEFAULT 'member',
					joined_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					UNIQUE(project_id, user_id)
				);

				CREATE INDEX idx_project_members_project_id ON project_members(project_id);
				CREATE INDEX idx_project_members_user_id ON project_members(user_id);
			`,
			DownSQL: "DROP TABLE IF EXISTS project_members;",
		},
		{
			Name:        "api_keys_table",
			Description: "Create API keys table for project authentication",
			UpSQL: `
				CREATE TABLE api_keys (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
					name VARCHAR(255) NOT NULL,
					key_hash VARCHAR(255) NOT NULL,
					key_prefix VARCHAR(16) NOT NULL,
					permissions TEXT[] DEFAULT '{}',
					created_by UUID REFERENCES users(id),
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					expires_at TIMESTAMP
				);

				CREATE INDEX idx_api_keys_project_id ON api_keys(project_id);
				CREATE INDEX idx_api_keys_key_prefix ON api_keys(key_prefix);
			`,
			DownSQL: "DROP TABLE IF EXISTS api_keys;",
		},
		{
			Name:        "usage_tracking_table",
			Description: "Create table for tracking project usage",
			UpSQL: `
				CREATE TABLE project_usage (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
					resource VARCHAR(255) NOT NULL,
					value DECIMAL(15, 2) NOT NULL,
					period_start TIMESTAMP NOT NULL,
					period_end TIMESTAMP NOT NULL,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					UNIQUE(project_id, resource, period_start, period_end)
				);

				CREATE INDEX idx_project_usage_project_id ON project_usage(project_id);
				CREATE INDEX idx_project_usage_resource ON project_usage(resource);
				CREATE INDEX idx_project_usage_period ON project_usage(period_start, period_end);
			`,
			DownSQL: "DROP TABLE IF EXISTS project_usage;",
		},
		{
			Name:        "billing_tables",
			Description: "Create tables for billing and subscriptions",
			UpSQL: `
				-- Create subscription tiers table
				CREATE TABLE subscription_tiers (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					name VARCHAR(255) NOT NULL,
					description TEXT,
					monthly_fee DECIMAL(10, 2) NOT NULL DEFAULT 0.00,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				-- Create tier quotas table
				CREATE TABLE tier_quotas (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					tier_id UUID NOT NULL REFERENCES subscription_tiers(id) ON DELETE CASCADE,
					resource VARCHAR(255) NOT NULL,
					quota_value DECIMAL(15, 2) NOT NULL,
					UNIQUE(tier_id, resource)
				);

				-- Create subscriptions table
				CREATE TABLE subscriptions (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
					tier_id UUID NOT NULL REFERENCES subscription_tiers(id) ON DELETE CASCADE,
					status VARCHAR(50) NOT NULL DEFAULT 'active',
					current_period_start TIMESTAMP NOT NULL,
					current_period_end TIMESTAMP NOT NULL,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				CREATE INDEX idx_subscriptions_project_id ON subscriptions(project_id);
				CREATE INDEX idx_subscriptions_tier_id ON subscriptions(tier_id);
				CREATE INDEX idx_subscriptions_status ON subscriptions(status);

				-- Create invoices table
				CREATE TABLE invoices (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
					subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
					amount DECIMAL(10, 2) NOT NULL,
					currency VARCHAR(3) NOT NULL DEFAULT 'USD',
					status VARCHAR(50) NOT NULL DEFAULT 'draft',
					issue_date DATE NOT NULL,
					due_date DATE NOT NULL,
					paid_at TIMESTAMP,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				CREATE INDEX idx_invoices_project_id ON invoices(project_id);
				CREATE INDEX idx_invoices_subscription_id ON invoices(subscription_id);
				CREATE INDEX idx_invoices_status ON invoices(status);
				CREATE INDEX idx_invoices_issue_date ON invoices(issue_date);
			`,
			DownSQL: `
				DROP TABLE IF EXISTS invoices;
				DROP TABLE IF EXISTS subscriptions;
				DROP TABLE IF EXISTS tier_quotas;
				DROP TABLE IF EXISTS subscription_tiers;
			`,
		},
		{
			Name:        "rls_setup",
			Description: "Set up Row Level Security",
			UpSQL: `
				-- Enable RLS on users table
				ALTER TABLE users ENABLE ROW LEVEL SECURITY;
				ALTER TABLE user_profiles ENABLE ROW LEVEL SECURITY;
				ALTER TABLE projects ENABLE ROW LEVEL SECURITY;
				ALTER TABLE project_members ENABLE ROW LEVEL SECURITY;
				ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
				ALTER TABLE project_usage ENABLE ROW LEVEL SECURITY;
				ALTER TABLE subscription_tiers ENABLE ROW LEVEL SECURITY;
				ALTER TABLE tier_quotas ENABLE ROW LEVEL SECURITY;
				ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
				ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;

				-- Create policy to allow users to view their own data
				CREATE POLICY user_isolation_policy ON users
					FOR ALL TO public
					USING (auth.uid() = id);

				CREATE POLICY profile_isolation_policy ON user_profiles
					FOR ALL TO public
					USING (auth.uid() = user_id);

				-- Create policies for project access
				CREATE POLICY project_owner_policy ON projects
					FOR ALL TO public
					USING (auth.uid() = owner_id);

				CREATE POLICY project_member_policy ON project_members
					FOR ALL TO public
					USING (auth.uid() = user_id OR EXISTS (
						SELECT 1 FROM projects WHERE projects.id = project_members.project_id AND projects.owner_id = auth.uid()
					));

				CREATE POLICY api_key_project_policy ON api_keys
					FOR ALL TO public
					USING (EXISTS (
						SELECT 1 FROM projects WHERE projects.id = api_keys.project_id AND (
							projects.owner_id = auth.uid() OR
							EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = api_keys.project_id AND project_members.user_id = auth.uid())
						)
					));

				-- Policies for usage tracking
				CREATE POLICY project_usage_project_policy ON project_usage
					FOR ALL TO public
					USING (EXISTS (
						SELECT 1 FROM projects WHERE projects.id = project_usage.project_id AND (
							projects.owner_id = auth.uid() OR
							EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = project_usage.project_id AND project_members.user_id = auth.uid())
						)
					));

				-- Policies for billing
				CREATE POLICY subscription_project_policy ON subscriptions
					FOR ALL TO public
					USING (EXISTS (
						SELECT 1 FROM projects WHERE projects.id = subscriptions.project_id AND (
							projects.owner_id = auth.uid() OR
							EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = subscriptions.project_id AND project_members.user_id = auth.uid())
						)
					));

				CREATE POLICY invoice_project_policy ON invoices
					FOR ALL TO public
					USING (EXISTS (
						SELECT 1 FROM projects WHERE projects.id = invoices.project_id AND (
							projects.owner_id = auth.uid() OR
							EXISTS (SELECT 1 FROM project_members WHERE project_members.project_id = invoices.project_id AND project_members.user_id = auth.uid())
						)
					));
			`,
			DownSQL: `
				DROP POLICY IF EXISTS user_isolation_policy ON users;
				DROP POLICY IF EXISTS profile_isolation_policy ON user_profiles;
				DROP POLICY IF EXISTS project_owner_policy ON projects;
				DROP POLICY IF EXISTS project_member_policy ON project_members;
				DROP POLICY IF EXISTS api_key_project_policy ON api_keys;
				DROP POLICY IF EXISTS project_usage_project_policy ON project_usage;
				DROP POLICY IF EXISTS subscription_project_policy ON subscriptions;
				DROP POLICY IF EXISTS invoice_project_policy ON invoices;
				ALTER TABLE users DISABLE ROW LEVEL SECURITY;
				ALTER TABLE user_profiles DISABLE ROW LEVEL SECURITY;
				ALTER TABLE projects DISABLE ROW LEVEL SECURITY;
				ALTER TABLE project_members DISABLE ROW LEVEL SECURITY;
				ALTER TABLE api_keys DISABLE ROW LEVEL SECURITY;
				ALTER TABLE project_usage DISABLE ROW LEVEL SECURITY;
				ALTER TABLE subscription_tiers DISABLE ROW LEVEL SECURITY;
				ALTER TABLE tier_quotas DISABLE ROW LEVEL SECURITY;
				ALTER TABLE subscriptions DISABLE ROW LEVEL SECURITY;
				ALTER TABLE invoices DISABLE ROW LEVEL SECURITY;
			`,
		},
		{
			Name:        "edge_functions_table",
			Description: "Create edge functions table for serverless functions",
			UpSQL: `
				CREATE TABLE edge_functions (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					name VARCHAR(255) NOT NULL,
					slug VARCHAR(255) UNIQUE NOT NULL,
					content TEXT NOT NULL,
					language VARCHAR(20) NOT NULL DEFAULT 'ts',
					owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					enabled BOOLEAN DEFAULT TRUE,
					description TEXT
				);

				CREATE INDEX idx_edge_functions_owner_id ON edge_functions(owner_id);
				CREATE INDEX idx_edge_functions_slug ON edge_functions(slug);
				CREATE INDEX idx_edge_functions_enabled ON edge_functions(enabled);
			`,
			DownSQL: "DROP TABLE IF EXISTS edge_functions;",
		},
		{
			Name:        "function_versioning_tables",
			Description: "Create tables for function versioning system",
			UpSQL: `
				CREATE TABLE function_versions (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					function_id UUID NOT NULL REFERENCES edge_functions(id) ON DELETE CASCADE,
					version VARCHAR(50) NOT NULL,
					content TEXT NOT NULL,
					language VARCHAR(20) NOT NULL DEFAULT 'ts',
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					is_active BOOLEAN DEFAULT FALSE,
					description TEXT,
					size BIGINT DEFAULT 0,
					sha256_hash VARCHAR(64),
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
				);

				CREATE INDEX idx_function_versions_function_id ON function_versions(function_id);
				CREATE INDEX idx_function_versions_version ON function_versions(version);
				CREATE INDEX idx_function_versions_active ON function_versions(is_active);
				CREATE INDEX idx_function_versions_created_by ON function_versions(created_by);

				CREATE TABLE function_deployments (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					function_id UUID NOT NULL REFERENCES edge_functions(id) ON DELETE CASCADE,
					version_id UUID NOT NULL REFERENCES function_versions(id) ON DELETE CASCADE,
					deployed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					deployed_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					status VARCHAR(20) DEFAULT 'active',
					environment VARCHAR(20) DEFAULT 'production',
					description TEXT
				);

				CREATE INDEX idx_function_deployments_function_id ON function_deployments(function_id);
				CREATE INDEX idx_function_deployments_version_id ON function_deployments(version_id);
				CREATE INDEX idx_function_deployments_status ON function_deployments(status);
				CREATE INDEX idx_function_deployments_environment ON function_deployments(environment);
				CREATE INDEX idx_function_deployments_deployed_by ON function_deployments(deployed_by);
			`,
			DownSQL: `
				DROP TABLE IF EXISTS function_deployments;
				DROP TABLE IF EXISTS function_versions;
			`,
		},
		{
			Name:        "function_secrets_table",
			Description: "Create table for function secrets (secure environment variables)",
			UpSQL: `
				CREATE TABLE function_secrets (
					id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
					function_id UUID NOT NULL REFERENCES edge_functions(id) ON DELETE CASCADE,
					name VARCHAR(255) NOT NULL,
					encrypted_value TEXT NOT NULL,
					created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
					created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					is_active BOOLEAN DEFAULT TRUE,
					description TEXT,
					UNIQUE(function_id, name)
				);

				CREATE INDEX idx_function_secrets_function_id ON function_secrets(function_id);
				CREATE INDEX idx_function_secrets_name ON function_secrets(name);
				CREATE INDEX idx_function_secrets_active ON function_secrets(is_active);
				CREATE INDEX idx_function_secrets_created_by ON function_secrets(created_by);
			`,
			DownSQL: "DROP TABLE IF EXISTS function_secrets;",
		},
		{
			Name:        "seed_subscription_tiers",
			Description: "Seed default subscription tiers",
			UpSQL: `
				-- Insert default subscription tiers
				INSERT INTO subscription_tiers (id, name, description, monthly_fee) VALUES
				(gen_random_uuid(), 'Free', 'Basic tier with limited resources', 0.00),
				(gen_random_uuid(), 'Pro', 'Professional tier with higher limits', 29.00),
				(gen_random_uuid(), 'Team', 'Team tier with collaborative features', 99.00),
				(gen_random_uuid(), 'Enterprise', 'Enterprise tier with custom limits', 299.00);

				-- Get the IDs of the tiers we just inserted
				WITH tiers AS (
					SELECT id, name FROM subscription_tiers WHERE name IN ('Free', 'Pro', 'Team', 'Enterprise')
				)
				INSERT INTO tier_quotas (tier_id, resource, quota_value)
				SELECT t.id, 'api_calls',
					CASE t.name
						WHEN 'Free' THEN 10000
						WHEN 'Pro' THEN 100000
						WHEN 'Team' THEN 500000
						WHEN 'Enterprise' THEN 1000000
					END
				FROM tiers t;

				WITH tiers AS (
					SELECT id, name FROM subscription_tiers WHERE name IN ('Free', 'Pro', 'Team', 'Enterprise')
				)
				INSERT INTO tier_quotas (tier_id, resource, quota_value)
				SELECT t.id, 'storage_gb',
					CASE t.name
						WHEN 'Free' THEN 1
						WHEN 'Pro' THEN 10
						WHEN 'Team' THEN 100
						WHEN 'Enterprise' THEN 1000
					END
				FROM tiers t;

				WITH tiers AS (
					SELECT id, name FROM subscription_tiers WHERE name IN ('Free', 'Pro', 'Team', 'Enterprise')
				)
				INSERT INTO tier_quotas (tier_id, resource, quota_value)
				SELECT t.id, 'database_rows',
					CASE t.name
						WHEN 'Free' THEN 10000
						WHEN 'Pro' THEN 100000
						WHEN 'Team' THEN 1000000
						WHEN 'Enterprise' THEN 10000000
					END
				FROM tiers t;
			`,
			DownSQL: "",
		},
	}

	// Execute migrations
	for _, migration := range migrations {
		if err := runMigration(migration); err != nil {
			return fmt.Errorf("migration %s failed: %v", migration.Name, err)
		}
	}

	fmt.Println("All migrations completed successfully")
	return nil
}

// runMigration executes a single migration if it hasn't been applied yet
func runMigration(migration Migration) error {
	// Check if migration already exists
	var exists bool
	err := DB.QueryRow(context.Background(), 
		"SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name = $1)", 
		migration.Name).Scan(&exists)
	
	if err != nil {
		return err
	}
	
	if exists {
		fmt.Printf("Migration %s already applied, skipping\n", migration.Name)
		return nil
	}
	
	// Execute the migration in a transaction
	tx, err := DB.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	
	// Apply the migration
	_, err = tx.Exec(context.Background(), migration.UpSQL)
	if err != nil {
		return err
	}
	
	// Record the migration
	_, err = tx.Exec(context.Background(), 
		"INSERT INTO schema_migrations (name, description) VALUES ($1, $2)", 
		migration.Name, migration.Description)
	if err != nil {
		return err
	}
	
	// Commit the transaction
	if err = tx.Commit(context.Background()); err != nil {
		return err
	}
	
	fmt.Printf("Applied migration: %s - %s\n", migration.Name, migration.Description)
	return nil
}

// ExecuteQuery executes a query and returns the result
func ExecuteQuery(query string, args ...interface{}) (pgx.Rows, error) {
	return DB.Query(context.Background(), query, args...)
}

// ExecuteQueryRow executes a query that returns a single row
func ExecuteQueryRow(query string, args ...interface{}) pgx.Row {
	return DB.QueryRow(context.Background(), query, args...)
}

// Execute executes a query that doesn't return rows
func Execute(query string, args ...interface{}) (pgxpgconn.CommandTag, error) {
	return DB.Exec(context.Background(), query, args...)
}