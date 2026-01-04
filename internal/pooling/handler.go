package pooling

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// PoolHandler handles HTTP requests for connection pool operations
type PoolHandler struct {
	manager *ConnectionPoolManager
}

// NewPoolHandler creates a new pool handler
func NewPoolHandler(manager *ConnectionPoolManager) *PoolHandler {
	return &PoolHandler{
		manager: manager,
	}
}

// GetPoolStats handles getting connection pool statistics
func (h *PoolHandler) GetPoolStats(c *gin.Context) {
	stats := h.manager.GetConnectionPoolMetrics()

	c.JSON(http.StatusOK, gin.H{
		"pool_stats": stats,
		"timestamp":  time.Now(),
	})
}

// GetPoolConfiguration handles getting the current pool configuration
func (h *PoolHandler) GetPoolConfiguration(c *gin.Context) {
	config := h.manager.GetPoolConfiguration()

	c.JSON(http.StatusOK, gin.H{
		"configuration": config,
		"timestamp":     time.Now(),
	})
}

// UpdatePoolConfiguration handles updating the pool configuration
func (h *PoolHandler) UpdatePoolConfiguration(c *gin.Context) {
	var config ConnectionPoolConfig
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid configuration: " + err.Error()})
		return
	}

	h.manager.SetPoolConfiguration(config)

	c.JSON(http.StatusOK, gin.H{
		"message":     "Pool configuration updated successfully",
		"configuration": config,
		"timestamp":   time.Now(),
	})
}

// ResizePool handles resizing the connection pool
func (h *PoolHandler) ResizePool(c *gin.Context) {
	var req struct {
		MaxConns int32 `json:"max_conns" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	if req.MaxConns <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Max connections must be greater than 0"})
		return
	}

	err := h.manager.ResizePool(req.MaxConns)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resize pool: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Pool resized successfully",
		"max_conns": req.MaxConns,
		"timestamp": time.Now(),
	})
}

// HealthCheck handles performing a health check on the connection pool
func (h *PoolHandler) HealthCheck(c *gin.Context) {
	ctx := c.Request.Context()
	healthy, err := h.manager.HealthCheck(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"healthy": false,
			"error":   err.Error(),
			"timestamp": time.Now(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"healthy":   healthy,
		"timestamp": time.Now(),
	})
}

// GetPoolUtilization handles getting pool utilization metrics
func (h *PoolHandler) GetPoolUtilization(c *gin.Context) {
	utilization := h.manager.GetPoolUtilization()
	total, acquired, max := h.manager.GetPoolSize()

	c.JSON(http.StatusOK, gin.H{
		"utilization_percentage": utilization,
		"total_connections":      total,
		"acquired_connections":   acquired,
		"max_connections":        max,
		"timestamp":              time.Now(),
	})
}

// GetDetailedPoolStats handles getting detailed pool statistics
func (h *PoolHandler) GetDetailedPoolStats(c *gin.Context) {
	stats := h.manager.GetPoolStats()
	if stats == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Pool not initialized",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total_connections":      stats.TotalConns(),
		"acquired_connections":   stats.AcquiredConns(),
		"constructing_connections": stats.ConstructingConns(),
		"empty_acquire_count":    stats.EmptyAcquireCount(),
		"max_connections":        stats.MaxConns(),
		"acquire_count":          stats.AcquireCount(),
		"canceled_acquire_count": stats.CanceledAcquireCount(),
		"acquire_duration":       stats.AcquireDuration().String(),
		"timestamp":              time.Now(),
	})
}

// InitializePool handles initializing the connection pool
func (h *PoolHandler) InitializePool(c *gin.Context) {
	var config ConnectionPoolConfig
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid configuration: " + err.Error()})
		return
	}

	// Set defaults if not provided
	if config.MaxConns == 0 {
		config.MaxConns = 20
	}
	if config.MinConns == 0 {
		config.MinConns = 5
	}
	if config.MaxConnLifetime == 0 {
		config.MaxConnLifetime = 30 * time.Minute
	}
	if config.MaxConnIdleTime == 0 {
		config.MaxConnIdleTime = 10 * time.Minute
	}
	if config.HealthCheckPeriod == 0 {
		config.HealthCheckPeriod = 1 * time.Minute
	}

	h.manager.SetPoolConfiguration(config)

	err := h.manager.InitializePool()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to initialize pool: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Connection pool initialized successfully",
		"configuration": config,
		"timestamp": time.Now(),
	})
}

// ClosePool handles closing the connection pool
func (h *PoolHandler) ClosePool(c *gin.Context) {
	h.manager.ClosePool()

	c.JSON(http.StatusOK, gin.H{
		"message": "Connection pool closed successfully",
		"timestamp": time.Now(),
	})
}

// ExecuteWithConnection handles executing a query with a connection from the pool
func (h *PoolHandler) ExecuteWithConnection(c *gin.Context) {
	var req struct {
		Query string                 `json:"query" binding:"required"`
		Args  map[string]interface{} `json:"args"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// For security reasons, we won't execute arbitrary SQL queries via API
	// This is just a demonstration of how the connection would be used
	c.JSON(http.StatusOK, gin.H{
		"message": "Query would be executed with connection pooling",
		"query":   req.Query,
		"timestamp": time.Now(),
	})
}