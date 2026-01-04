package database

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/pooling"
)

// DB holds the database connection pool
var DB *pgxpool.Pool

// PoolManager manages the connection pool
var PoolManager *pooling.ConnectionPoolManager

// Config holds database configuration
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
	SSLMode  string
}

// InitDB initializes the database connection pool
func InitDB() error {
	config := Config{
		Host:     getEnv("DB_HOST", "localhost"),
		Port:     getEnv("DB_PORT", "5432"),
		User:     getEnv("DB_USER", "postgres"),
		Password: getEnv("DB_PASSWORD", "postgres"),
		Database: getEnv("DB_NAME", "gospabase"),
		SSLMode:  getEnv("DB_SSLMODE", "disable"),
	}

	// Create connection pool configuration
	poolConfig := &pooling.ConnectionPoolConfig{
		Host:                config.Host,
		Port:                config.Port,
		User:                config.User,
		Password:            config.Password,
		Database:            config.Database,
		SSLMode:             config.SSLMode,
		MaxConns:            20, // Default max connections
		MinConns:            5,  // Default min connections
		MaxConnLifetime:     30 * time.Minute,
		MaxConnIdleTime:     10 * time.Minute,
		HealthCheckPeriod:   1 * time.Minute,
	}

	// Initialize the connection pool manager
	PoolManager = pooling.NewConnectionPoolManager(poolConfig)

	// Initialize the pool
	if err := PoolManager.InitializePool(); err != nil {
		return fmt.Errorf("unable to initialize connection pool: %v", err)
	}

	// Get the underlying pool
	DB = PoolManager.GetPool()

	// Test the connection
	if err := DB.Ping(context.Background()); err != nil {
		return fmt.Errorf("unable to ping database: %v", err)
	}

	fmt.Println("Successfully connected to PostgreSQL database with connection pooling")
	return nil
}

// CloseDB closes the database connection pool
func CloseDB() {
	if PoolManager != nil {
		PoolManager.ClosePool()
	}
}

// getEnv retrieves environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}