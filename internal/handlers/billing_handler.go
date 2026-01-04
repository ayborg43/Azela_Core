package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/billing"
	"gospabase/internal/middleware"
)

// BillingHandler handles billing API requests
type BillingHandler struct {
	billingService *billing.BillingService
}

// NewBillingHandler creates a new billing handler
func NewBillingHandler() *BillingHandler {
	return &BillingHandler{
		billingService: billing.NewBillingService(),
	}
}

// GetSubscription handles getting the current subscription for a project
func (h *BillingHandler) GetSubscription(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	subscription, err := h.billingService.GetCurrentSubscription(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"subscription": subscription,
	})
}

// CreateSubscription handles creating a new subscription for a project
func (h *BillingHandler) CreateSubscription(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	var req struct {
		TierID uuid.UUID `json:"tier_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.billingService.CreateSubscription(projectID, req.TierID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription created successfully",
	})
}

// UpdateSubscription handles updating a project's subscription tier
func (h *BillingHandler) UpdateSubscription(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	var req struct {
		TierID uuid.UUID `json:"tier_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.billingService.UpdateSubscriptionTier(projectID, req.TierID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription updated successfully",
	})
}

// CancelSubscription handles cancelling a project's subscription
func (h *BillingHandler) CancelSubscription(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	err := h.billingService.CancelSubscription(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription cancelled successfully",
	})
}

// GetSubscriptionTier handles getting details about a subscription tier
func (h *BillingHandler) GetSubscriptionTier(c *gin.Context) {
	tierIDStr := c.Param("tier_id")
	tierID, err := uuid.Parse(tierIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid tier ID"})
		return
	}

	tier, err := h.billingService.GetSubscriptionTier(tierID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tier": tier,
	})
}

// GetProjectInvoices handles getting all invoices for a project
func (h *BillingHandler) GetProjectInvoices(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	invoices, err := h.billingService.GetProjectInvoices(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"invoices": invoices,
	})
}

// GetUsageStats handles getting usage statistics for a project
func (h *BillingHandler) GetUsageStats(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get query parameters for date range
	yearStr := c.Query("year")
	monthStr := c.Query("month")

	var year int
	var month int
	var err error

	if yearStr != "" {
		year, err = strconv.Atoi(yearStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid year"})
			return
		}
	} else {
		year = time.Now().Year()
	}

	if monthStr != "" {
		month, err = strconv.Atoi(monthStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid month"})
			return
		}
	} else {
		month = int(time.Now().Month())
	}

	usageSummary, err := h.billingService.GetMonthlyUsageSummary(projectID, year, month)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Check if usage limits are exceeded
	limitsOk, limitDetails, err := h.billingService.CheckUsageLimits(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"usage_summary": usageSummary,
		"limits_ok":     limitsOk,
		"limit_details": limitDetails,
	})
}

// GetSubscriptionLimits handles checking if a project has exceeded its subscription limits
func (h *BillingHandler) GetSubscriptionLimits(c *gin.Context) {
	// Get project ID from context
	projectID, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	limitsOk, limitDetails, err := h.billingService.CheckUsageLimits(projectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"limits_ok":     limitsOk,
		"limit_details": limitDetails,
	})
}