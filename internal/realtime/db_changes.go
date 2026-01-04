package realtime

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DBChangeTracker handles database change tracking and notifications
type DBChangeTracker struct {
	db *pgxpool.Pool
}

// NewDBChangeTracker creates a new database change tracker
func NewDBChangeTracker(db *pgxpool.Pool) *DBChangeTracker {
	return &DBChangeTracker{
		db: db,
	}
}

// SetupChangeTracking sets up triggers and functions for database change tracking
func (dct *DBChangeTracker) SetupChangeTracking() error {
	// Create a function that sends notifications on table changes
	notificationFunction := `
		CREATE OR REPLACE FUNCTION notify_table_change()
		RETURNS TRIGGER AS $$
		DECLARE
			payload TEXT;
			table_name TEXT;
		BEGIN
			-- Get the table name
			table_name := TG_TABLE_NAME;
			
			-- Build the payload based on the operation
			CASE TG_OP
				WHEN 'INSERT' THEN
					payload := '{"operation":"INSERT","table":"' || table_name || '","new":' || row_to_json(NEW)::text || '}';
				WHEN 'UPDATE' THEN
					payload := '{"operation":"UPDATE","table":"' || table_name || '","old":' || row_to_json(OLD)::text || ',"new":' || row_to_json(NEW)::text || '}';
				WHEN 'DELETE' THEN
					payload := '{"operation":"DELETE","table":"' || table_name || '","old":' || row_to_json(OLD)::text || '}';
				WHEN 'TRUNCATE' THEN
					payload := '{"operation":"TRUNCATE","table":"' || table_name || '"}';
				ELSE
					payload := '{"operation":"' || TG_OP || '","table":"' || table_name || '"}';
			END CASE;
			
			-- Send notification
			PERFORM pg_notify(TG_TABLE_NAME || '_changes', payload);
			
			-- Return appropriate value based on operation
			IF TG_OP = 'DELETE' THEN
				RETURN OLD;
			ELSE
				RETURN NEW;
			END IF;
		END;
		$$ LANGUAGE plpgsql;
	`

	_, err := dct.db.Exec(context.Background(), notificationFunction)
	if err != nil {
		return fmt.Errorf("failed to create notification function: %v", err)
	}

	return nil
}

// SetupTableChangeTracking sets up change tracking for a specific table
func (dct *DBChangeTracker) SetupTableChangeTracking(tableName string) error {
	// Create triggers for INSERT, UPDATE, DELETE operations
	triggers := []string{
		fmt.Sprintf(`DROP TRIGGER IF EXISTS trigger_%s_change_insert ON %s;`, tableName, tableName),
		fmt.Sprintf(`CREATE TRIGGER trigger_%s_change_insert
			AFTER INSERT ON %s
			FOR EACH ROW
			EXECUTE FUNCTION notify_table_change();`, tableName, tableName),
		
		fmt.Sprintf(`DROP TRIGGER IF EXISTS trigger_%s_change_update ON %s;`, tableName, tableName),
		fmt.Sprintf(`CREATE TRIGGER trigger_%s_change_update
			AFTER UPDATE ON %s
			FOR EACH ROW
			EXECUTE FUNCTION notify_table_change();`, tableName, tableName),
		
		fmt.Sprintf(`DROP TRIGGER IF EXISTS trigger_%s_change_delete ON %s;`, tableName, tableName),
		fmt.Sprintf(`CREATE TRIGGER trigger_%s_change_delete
			AFTER DELETE ON %s
			FOR EACH ROW
			EXECUTE FUNCTION notify_table_change();`, tableName, tableName),
	}

	for _, triggerSQL := range triggers {
		_, err := dct.db.Exec(context.Background(), triggerSQL)
		if err != nil {
			log.Printf("Warning: failed to create trigger for table %s: %v", tableName, err)
			// Don't return error for individual trigger failures, just log them
		}
	}

	return nil
}

// SetupAllTableChangeTracking sets up change tracking for all existing tables
func (dct *DBChangeTracker) SetupAllTableChangeTracking() error {
	// Get all user tables
	tablesQuery := `
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		AND table_type = 'BASE TABLE'
		AND table_name != 'schema_migrations'
		ORDER BY table_name
	`

	rows, err := dct.db.Query(context.Background(), tablesQuery)
	if err != nil {
		return fmt.Errorf("failed to query tables: %v", err)
	}
	defer rows.Close()

	tableNames := []string{}
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return fmt.Errorf("failed to scan table name: %v", err)
		}
		tableNames = append(tableNames, tableName)
	}

	// Set up change tracking for each table
	for _, tableName := range tableNames {
		if err := dct.SetupTableChangeTracking(tableName); err != nil {
			log.Printf("Warning: failed to set up change tracking for table %s: %v", tableName, err)
		}
	}

	return nil
}

// ListenForTableChanges starts listening for changes on a specific table
func (dct *DBChangeTracker) ListenForTableChanges(tableName string) error {
	// This function would be called to start listening for changes
	// The actual listening is handled by the Hub's ListenForDBChanges method
	return nil
}