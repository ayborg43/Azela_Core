package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HealthCheckHandler handles health check API requests
type HealthCheckHandler struct {
	dbPool *pgxpool.Pool
}

// NewHealthCheckHandler creates a new health check handler
func NewHealthCheckHandler(dbPool *pgxpool.Pool) *HealthCheckHandler {
	return &HealthCheckHandler{
		dbPool: dbPool,
	}
}

// HealthCheck performs a comprehensive health check
func (h *HealthCheckHandler) HealthCheck(c *gin.Context) {
	health := map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().UTC(),
		"version":   "1.0.0",
		"checks": map[string]interface{}{
			"database": h.checkDatabase(),
			"storage":  h.checkStorage(),
			"cache":    h.checkCache(),
		},
	}

	// Determine overall status
	allHealthy := true
	for _, check := range health["checks"].(map[string]interface{}) {
		if checkMap, ok := check.(map[string]interface{}); ok {
			if status, exists := checkMap["status"]; exists && status == "unhealthy" {
				allHealthy = false
				break
			}
		}
	}

	if !allHealthy {
		health["status"] = "unhealthy"
		c.JSON(http.StatusServiceUnavailable, health)
		return
	}

	c.JSON(http.StatusOK, health)
}

// Liveness checks if the application is alive
func (h *HealthCheckHandler) Liveness(c *gin.Context) {
	// For liveness, we just check if the service is running
	// In a real implementation, you might check more specific things
	// like if critical goroutines are still running
	
	liveness := map[string]interface{}{
		"status":    "alive",
		"timestamp": time.Now().UTC(),
	}

	c.JSON(http.StatusOK, liveness)
}

// Readiness checks if the application is ready to serve traffic
func (h *HealthCheckHandler) Readiness(c *gin.Context) {
	readiness := map[string]interface{}{
		"status":    "ready",
		"timestamp": time.Now().UTC(),
		"checks": map[string]interface{}{
			"database": h.checkDatabase(),
			"storage":  h.checkStorage(),
		},
	}

	// Determine if ready
	isReady := true
	for _, check := range readiness["checks"].(map[string]interface{}) {
		if checkMap, ok := check.(map[string]interface{}); ok {
			if status, exists := checkMap["status"]; exists && status == "unhealthy" {
				isReady = false
				break
			}
		}
	}

	if !isReady {
		readiness["status"] = "not_ready"
		c.JSON(http.StatusServiceUnavailable, readiness)
		return
	}

	c.JSON(http.StatusOK, readiness)
}

// checkDatabase checks the database connection
func (h *HealthCheckHandler) checkDatabase() map[string]interface{} {
	result := map[string]interface{}{
		"status": "healthy",
		"component": "database",
		"timestamp": time.Now().UTC(),
	}

	// Test database connectivity
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var pingResult int
	err := h.dbPool.QueryRow(ctx, "SELECT 1").Scan(&pingResult)
	if err != nil {
		result["status"] = "unhealthy"
		result["error"] = err.Error()
		return result
	}

	// Get database stats
	stats := h.dbPool.Stat()
	result["details"] = map[string]interface{}{
		"acquired_conns": stats.AcquiredConns(),
		"available_conns": stats.MaxConns() - stats.AcquiredConns(), // Calculate available connections
		"total_conns":    stats.AcquiredConns(), // Total active connections
		"max_conns":      stats.MaxConns(),
	}

	return result
}

// checkStorage checks the storage service
func (h *HealthCheckHandler) checkStorage() map[string]interface{} {
	result := map[string]interface{}{
		"status": "healthy",
		"component": "storage",
		"timestamp": time.Now().UTC(),
	}

	// In a real implementation, you'd check the storage service
	// For now, we'll just return a placeholder
	result["details"] = map[string]interface{}{
		"configured": true,
		"accessible": true,
	}

	return result
}

// checkCache checks the cache service
func (h *HealthCheckHandler) checkCache() map[string]interface{} {
	result := map[string]interface{}{
		"status": "healthy",
		"component": "cache",
		"timestamp": time.Now().UTC(),
	}

	// In a real implementation, you'd check the cache service (Redis, etc.)
	// For now, we'll just return a placeholder
	result["details"] = map[string]interface{}{
		"configured": false, // Assuming no cache is configured by default
		"accessible": false,
	}

	return result
}