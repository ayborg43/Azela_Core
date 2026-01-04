package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"gospabase/internal/monitoring"
)

// MetricsHandler handles metrics API requests
type MetricsHandler struct {
	metricsService *monitoring.MetricsService
}

// NewMetricsHandler creates a new metrics handler
func NewMetricsHandler(metricsService *monitoring.MetricsService) *MetricsHandler {
	return &MetricsHandler{
		metricsService: metricsService,
	}
}

// Metrics serves Prometheus metrics
func (h *MetricsHandler) Metrics(c *gin.Context) {
	handler := promhttp.Handler()
	handler.ServeHTTP(c.Writer, c.Request)
}

// GetSystemMetrics returns system-level metrics
func (h *MetricsHandler) GetSystemMetrics(c *gin.Context) {
	metrics := h.metricsService.GetSystemMetrics()
	
	c.JSON(http.StatusOK, gin.H{
		"metrics": metrics,
	})
}

// GetProjectMetrics returns project-specific metrics
func (h *MetricsHandler) GetProjectMetrics(c *gin.Context) {
	// Get project ID from context
	projectID, exists := c.Get("project_id")
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	projectIDStr, ok := projectID.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid project ID"})
		return
	}

	metrics := h.metricsService.GetProjectMetrics(projectIDStr)
	
	c.JSON(http.StatusOK, gin.H{
		"metrics": metrics,
	})
}