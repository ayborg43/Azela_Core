package pooling

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// ConnectionPoolConfig holds configuration for connection pooling
type ConnectionPoolConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Database        string
	SSLMode         string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	HealthCheckPeriod time.Duration
}

// ConnectionPoolManager manages database connection pools
type ConnectionPoolManager struct {
	config *ConnectionPoolConfig
	pool   *pgxpool.Pool
	mutex  sync.RWMutex

	// Metrics for monitoring
	totalConnections prometheus.Gauge
	acquiredConnections prometheus.Gauge
	maxConnections prometheus.Gauge
	connectionWaitTime prometheus.Histogram
	connectionErrors prometheus.Counter
}

// NewConnectionPoolManager creates a new connection pool manager
func NewConnectionPoolManager(config *ConnectionPoolConfig) *ConnectionPoolManager {
	return &ConnectionPoolManager{
		config: config,
	}
}

// InitializePool initializes the connection pool with the provided configuration
func (cpm *ConnectionPoolManager) InitializePool() error {
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s pool_max_conns=%d pool_min_conns=%d pool_max_conn_lifetime=%s pool_max_conn_idle_time=%s pool_health_check_period=%s",
		cpm.config.Host,
		cpm.config.Port,
		cpm.config.User,
		cpm.config.Password,
		cpm.config.Database,
		cpm.config.SSLMode,
		cpm.config.MaxConns,
		cpm.config.MinConns,
		cpm.config.MaxConnLifetime,
		cpm.config.MaxConnIdleTime,
		cpm.config.HealthCheckPeriod,
	)

	pool, err := pgxpool.New(context.Background(), connStr)
	if err != nil {
		return fmt.Errorf("failed to create connection pool: %v", err)
	}

	// Set the pool
	cpm.mutex.Lock()
	cpm.pool = pool
	cpm.mutex.Unlock()

	// Initialize metrics
	cpm.initializeMetrics()

	// Start monitoring goroutine
	go cpm.monitorPool()

	log.Printf("Connection pool initialized with max conns: %d, min conns: %d", cpm.config.MaxConns, cpm.config.MinConns)
	return nil
}

// initializeMetrics sets up Prometheus metrics for the connection pool
func (cpm *ConnectionPoolManager) initializeMetrics() {
	cpm.totalConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "db_pool_total_connections",
			Help: "Total number of connections in the pool",
		},
	)

	cpm.acquiredConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "db_pool_acquired_connections",
			Help: "Number of acquired connections in the pool",
		},
	)

	cpm.maxConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "db_pool_max_connections",
			Help: "Maximum number of connections in the pool",
		},
	)

	cpm.connectionWaitTime = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name: "db_pool_connection_wait_time_seconds",
			Help: "Time spent waiting for a connection from the pool",
		},
	)

	cpm.connectionErrors = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "db_pool_connection_errors_total",
			Help: "Total number of connection errors",
		},
	)
}

// GetPool returns the current connection pool
func (cpm *ConnectionPoolManager) GetPool() *pgxpool.Pool {
	cpm.mutex.RLock()
	defer cpm.mutex.RUnlock()
	return cpm.pool
}

// GetConnection gets a connection from the pool with monitoring
func (cpm *ConnectionPoolManager) GetConnection(ctx context.Context) (*pgxpool.Conn, error) {
	start := time.Now()
	
	conn, err := cpm.GetPool().Acquire(ctx)
	if err != nil {
		cpm.connectionErrors.Inc()
		return nil, fmt.Errorf("failed to acquire connection: %v", err)
	}

	waitTime := time.Since(start)
	cpm.connectionWaitTime.Observe(waitTime.Seconds())

	return conn, nil
}

// ExecuteWithConnection executes a function with a connection from the pool
func (cpm *ConnectionPoolManager) ExecuteWithConnection(ctx context.Context, fn func(*pgxpool.Conn) error) error {
	conn, err := cpm.GetConnection(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	return fn(conn)
}

// ExecuteWithTransaction executes a function within a transaction using a pooled connection
func (cpm *ConnectionPoolManager) ExecuteWithTransaction(ctx context.Context, fn func(context.Context) error) error {
	conn, err := cpm.GetConnection(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %v", err)
	}

	defer func() {
		if p := recover(); p != nil {
			// Rollback transaction if there's a panic
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				log.Printf("Failed to rollback transaction after panic: %v", rbErr)
			}
			panic(p)
		}
	}()

	err = fn(ctx)
	if err != nil {
		rbErr := tx.Rollback(ctx)
		if rbErr != nil {
			log.Printf("Failed to rollback transaction: %v", rbErr)
		}
		return err
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %v", err)
	}

	return nil
}

// GetPoolStats returns current pool statistics
func (cpm *ConnectionPoolManager) GetPoolStats() *pgxpool.Stat {
	if pool := cpm.GetPool(); pool != nil {
		return pool.Stat()
	}
	return nil
}

// monitorPool continuously monitors the pool and updates metrics
func (cpm *ConnectionPoolManager) monitorPool() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		stats := cpm.GetPoolStats()
		if stats != nil {
			cpm.totalConnections.Set(float64(stats.TotalConns()))
			cpm.acquiredConnections.Set(float64(stats.AcquiredConns()))
			cpm.maxConnections.Set(float64(stats.MaxConns()))
		}
	}
}

// ClosePool closes the connection pool
func (cpm *ConnectionPoolManager) ClosePool() {
	cpm.mutex.Lock()
	defer cpm.mutex.Unlock()

	if cpm.pool != nil {
		cpm.pool.Close()
		cpm.pool = nil
		log.Println("Connection pool closed")
	}
}

// ResizePool dynamically resizes the connection pool
func (cpm *ConnectionPoolManager) ResizePool(maxConns int32) error {
	pool := cpm.GetPool()
	if pool == nil {
		return fmt.Errorf("connection pool not initialized")
	}

	// Note: pgxpool doesn't support dynamic resizing directly
	// We would need to create a new pool, but this is a simplified implementation
	// In a real scenario, you'd need to handle this more carefully
	log.Printf("Resizing pool to %d connections (note: actual resize requires pool recreation)", maxConns)
	
	// Update config
	cpm.mutex.Lock()
	cpm.config.MaxConns = maxConns
	cpm.mutex.Unlock()

	return nil
}

// GetPoolConfiguration returns the current pool configuration
func (cpm *ConnectionPoolManager) GetPoolConfiguration() ConnectionPoolConfig {
	cpm.mutex.RLock()
	defer cpm.mutex.RUnlock()
	
	// Return a copy of the config
	config := *cpm.config
	return config
}

// SetPoolConfiguration updates the pool configuration
func (cpm *ConnectionPoolManager) SetPoolConfiguration(config ConnectionPoolConfig) {
	cpm.mutex.Lock()
	defer cpm.mutex.Unlock()
	
	cpm.config = &config
}

// HealthCheck performs a health check on the connection pool
func (cpm *ConnectionPoolManager) HealthCheck(ctx context.Context) (bool, error) {
	pool := cpm.GetPool()
	if pool == nil {
		return false, fmt.Errorf("connection pool not initialized")
	}

	// Try to acquire a connection and ping the database
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to acquire connection for health check: %v", err)
	}
	defer conn.Release()

	// Ping the database
	_, err = conn.Exec(ctx, "SELECT 1")
	if err != nil {
		return false, fmt.Errorf("health check failed: %v", err)
	}

	return true, nil
}

// GetConnectionPoolMetrics returns metrics about the connection pool
func (cpm *ConnectionPoolManager) GetConnectionPoolMetrics() map[string]interface{} {
	stats := cpm.GetPoolStats()
	if stats == nil {
		return map[string]interface{}{
			"error": "pool not initialized",
		}
	}

	return map[string]interface{}{
		"total_connections":      stats.TotalConns(),
		"acquired_connections":   stats.AcquiredConns(),
		"constructing_connections": stats.ConstructingConns(),
		"empty_acquire_count":    stats.EmptyAcquireCount(),
		"max_connections":        stats.MaxConns(),
		"acquire_count":          stats.AcquireCount(),
		"canceled_acquire_count": stats.CanceledAcquireCount(),
		"acquire_duration":       stats.AcquireDuration().String(),
	}
}

// CreateProjectSpecificPool creates a connection pool for a specific project
func (cpm *ConnectionPoolManager) CreateProjectSpecificPool(projectID string, config *ConnectionPoolConfig) (*pgxpool.Pool, error) {
	// In a real implementation, this would create a pool with project-specific settings
	// For now, we'll just return a pool with the same configuration
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s pool_max_conns=%d pool_min_conns=%d pool_max_conn_lifetime=%s pool_max_conn_idle_time=%s pool_health_check_period=%s",
		config.Host,
		config.Port,
		config.User,
		config.Password,
		config.Database,
		config.SSLMode,
		config.MaxConns,
		config.MinConns,
		config.MaxConnLifetime,
		config.MaxConnIdleTime,
		config.HealthCheckPeriod,
	)

	pool, err := pgxpool.New(context.Background(), connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to create project-specific connection pool for project %s: %v", projectID, err)
	}

	return pool, nil
}

// GetPoolSize returns the current size of the pool
func (cpm *ConnectionPoolManager) GetPoolSize() (int32, int32, int32) {
	stats := cpm.GetPoolStats()
	if stats == nil {
		return 0, 0, 0
	}
	
	return stats.TotalConns(), stats.AcquiredConns(), stats.MaxConns()
}

// GetPoolUtilization returns the utilization percentage of the pool
func (cpm *ConnectionPoolManager) GetPoolUtilization() float64 {
	stats := cpm.GetPoolStats()
	if stats == nil || stats.MaxConns() == 0 {
		return 0
	}
	
	utilization := float64(stats.AcquiredConns()) / float64(stats.MaxConns()) * 100
	return utilization
}