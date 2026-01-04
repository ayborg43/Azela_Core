//go:build tools
// +build tools

package main

import (
	"context"
	"fmt"
	"log"

	"gospabase/internal/database"
)

func main() {
	// Initialize database connection
	if err := database.InitDB(); err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer database.CloseDB()

	// Drop all tables in the correct order (reverse of creation)
	tables := []string{
		"project_usage",
		"tier_quotas",
		"subscription_tiers",
		"subscriptions",
		"invoices",
		"api_keys",
		"project_members",
		"projects",
		"user_profiles",
		"users",
		"schema_migrations",
	}

	for _, table := range tables {
		query := fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table)
		_, err := database.DB.Exec(context.Background(), query)
		if err != nil {
			fmt.Printf("Error dropping table %s: %v\n", table, err)
		} else {
			fmt.Printf("Successfully dropped table %s\n", table)
		}
	}

	fmt.Println("Tables dropped successfully. Run the application again to recreate them with the updated schema.")
}