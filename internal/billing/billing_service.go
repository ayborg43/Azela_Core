package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/database"
)

// BillingService handles billing and subscription management
type BillingService struct {
	dbPool       *pgxpool.Pool
	usageTracker *database.UsageTracker
}

// SubscriptionTier represents a subscription tier
type SubscriptionTier struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	MonthlyFee  float64   `json:"monthly_fee"`
	Quotas      map[string]float64 `json:"quotas"` // Resource quotas (e.g., {"api_calls": 10000, "storage_gb": 10})
}

// Subscription represents a project's subscription
type Subscription struct {
	ID               uuid.UUID `json:"id"`
	ProjectID        uuid.UUID `json:"project_id"`
	TierID           uuid.UUID `json:"tier_id"`
	Status           string    `json:"status"` // active, inactive, cancelled
	CurrentPeriodStart time.Time `json:"current_period_start"`
	CurrentPeriodEnd   time.Time `json:"current_period_end"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Invoice represents a billing invoice
type Invoice struct {
	ID            uuid.UUID `json:"id"`
	ProjectID     uuid.UUID `json:"project_id"`
	SubscriptionID uuid.UUID `json:"subscription_id"`
	Amount        float64   `json:"amount"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"` // draft, issued, paid, unpaid, void
	IssueDate     time.Time `json:"issue_date"`
	DueDate       time.Time `json:"due_date"`
	CreatedAt     time.Time `json:"created_at"`
}

// NewBillingService creates a new billing service
func NewBillingService() *BillingService {
	return &BillingService{
		dbPool:       database.DB,
		usageTracker: database.NewUsageTracker(),
	}
}

// CreateSubscription creates a new subscription for a project
func (bs *BillingService) CreateSubscription(projectID, tierID uuid.UUID) error {
	subscriptionID := uuid.New()
	now := time.Now()
	nextMonth := now.AddDate(0, 1, 0)

	query := `
		INSERT INTO subscriptions (
			id, project_id, tier_id, status,
			current_period_start, current_period_end, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	_, err := bs.dbPool.Exec(context.Background(), query,
		subscriptionID, projectID, tierID, "active",
		now, nextMonth, now, now,
	)
	if err != nil {
		return fmt.Errorf("failed to create subscription: %v", err)
	}

	return nil
}

// GetMonthlyUsageSummary gets a summary of usage for a project in a given month
func (bs *BillingService) GetMonthlyUsageSummary(projectID uuid.UUID, year, month int) (map[string]float64, error) {
	startDate := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Nanosecond)

	query := `
		SELECT resource, SUM(value) as total_value
		FROM project_usage
		WHERE project_id = $1 AND period_start >= $2 AND period_end <= $3
		GROUP BY resource
	`

	rows, err := bs.dbPool.Query(context.Background(), query, projectID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get monthly usage summary: %v", err)
	}
	defer rows.Close()

	summary := make(map[string]float64)
	for rows.Next() {
		var resource string
		var totalValue float64

		err := rows.Scan(&resource, &totalValue)
		if err != nil {
			return nil, fmt.Errorf("failed to scan usage summary: %v", err)
		}

		summary[resource] = totalValue
	}

	return summary, nil
}

// UpdateSubscriptionTier updates a project's subscription tier
func (bs *BillingService) UpdateSubscriptionTier(projectID, newTierID uuid.UUID) error {
	query := `
		UPDATE subscriptions
		SET tier_id = $1, updated_at = $2
		WHERE project_id = $3 AND status = 'active'
	`

	now := time.Now()
	_, err := bs.dbPool.Exec(context.Background(), query, newTierID, now, projectID)
	if err != nil {
		return fmt.Errorf("failed to update subscription tier: %v", err)
	}

	return nil
}

// CancelSubscription cancels a project's subscription
func (bs *BillingService) CancelSubscription(projectID uuid.UUID) error {
	query := `
		UPDATE subscriptions
		SET status = 'cancelled', updated_at = $1
		WHERE project_id = $2 AND status = 'active'
	`

	now := time.Now()
	_, err := bs.dbPool.Exec(context.Background(), query, now, projectID)
	if err != nil {
		return fmt.Errorf("failed to cancel subscription: %v", err)
	}

	return nil
}

// GetCurrentSubscription gets the current active subscription for a project
func (bs *BillingService) GetCurrentSubscription(projectID uuid.UUID) (*Subscription, error) {
	query := `
		SELECT id, project_id, tier_id, status, current_period_start, current_period_end, created_at, updated_at
		FROM subscriptions
		WHERE project_id = $1 AND status = 'active'
		LIMIT 1
	`

	var sub Subscription
	err := bs.dbPool.QueryRow(context.Background(), query, projectID).Scan(
		&sub.ID, &sub.ProjectID, &sub.TierID, &sub.Status,
		&sub.CurrentPeriodStart, &sub.CurrentPeriodEnd, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get subscription: %v", err)
	}

	return &sub, nil
}

// GetSubscriptionTier gets details about a subscription tier
func (bs *BillingService) GetSubscriptionTier(tierID uuid.UUID) (*SubscriptionTier, error) {
	query := `
		SELECT id, name, description, monthly_fee
		FROM subscription_tiers
		WHERE id = $1
	`

	var tier SubscriptionTier
	err := bs.dbPool.QueryRow(context.Background(), query, tierID).Scan(
		&tier.ID, &tier.Name, &tier.Description, &tier.MonthlyFee,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get subscription tier: %v", err)
	}

	// Get quotas for this tier
	quotas, err := bs.getTierQuotas(tierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tier quotas: %v", err)
	}
	tier.Quotas = quotas

	return &tier, nil
}

// getTierQuotas gets the quotas for a subscription tier
func (bs *BillingService) getTierQuotas(tierID uuid.UUID) (map[string]float64, error) {
	query := `
		SELECT resource, quota_value
		FROM tier_quotas
		WHERE tier_id = $1
	`

	rows, err := bs.dbPool.Query(context.Background(), query, tierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tier quotas: %v", err)
	}
	defer rows.Close()

	quotas := make(map[string]float64)
	for rows.Next() {
		var resource string
		var quotaValue float64
		
		err := rows.Scan(&resource, &quotaValue)
		if err != nil {
			return nil, fmt.Errorf("failed to scan quota: %v", err)
		}
		
		quotas[resource] = quotaValue
	}

	return quotas, nil
}

// CalculateInvoice calculates charges for a subscription period
func (bs *BillingService) CalculateInvoice(subscriptionID uuid.UUID) (*Invoice, error) {
	// Get subscription details
	sub, err := bs.GetCurrentSubscription(subscriptionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get subscription: %v", err)
	}

	// Get subscription tier details
	tier, err := bs.GetSubscriptionTier(sub.TierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get subscription tier: %v", err)
	}

	// Calculate usage-based charges
	usageCharges, err := bs.calculateUsageCharges(sub.ProjectID, sub.CurrentPeriodStart, sub.CurrentPeriodEnd, tier.Quotas)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate usage charges: %v", err)
	}

	// Calculate total amount (monthly fee + usage charges)
	totalAmount := tier.MonthlyFee + usageCharges

	// Create invoice
	invoiceID := uuid.New()
	now := time.Now()
	
	invoice := &Invoice{
		ID:            invoiceID,
		ProjectID:     sub.ProjectID,
		SubscriptionID: subscriptionID,
		Amount:        totalAmount,
		Currency:      "USD",
		Status:        "draft",
		IssueDate:     now,
		DueDate:       now.AddDate(0, 0, 30), // Due in 30 days
		CreatedAt:     now,
	}

	// Save invoice to database
	err = bs.saveInvoice(invoice)
	if err != nil {
		return nil, fmt.Errorf("failed to save invoice: %v", err)
	}

	return invoice, nil
}

// calculateUsageCharges calculates charges based on usage exceeding quotas
func (bs *BillingService) calculateUsageCharges(projectID uuid.UUID, periodStart, periodEnd time.Time, quotas map[string]float64) (float64, error) {
	// Get usage for the period
	usageRecords, err := bs.usageTracker.GetProjectUsage(projectID, periodStart, periodEnd)
	if err != nil {
		return 0, fmt.Errorf("failed to get usage records: %v", err)
	}

	var totalCharges float64

	// Calculate charges for each resource that exceeds quota
	for _, record := range usageRecords {
		quota, hasQuota := quotas[record.Resource]
		if hasQuota && record.Value > quota {
			// Charge for usage above quota
			// For simplicity, we'll charge $0.10 per unit above quota
			excess := record.Value - quota
			charge := excess * 0.10
			totalCharges += charge
		} else if !hasQuota {
			// If resource doesn't have a quota, charge for all usage
			// For simplicity, we'll charge $0.05 per unit
			charge := record.Value * 0.05
			totalCharges += charge
		}
	}

	return totalCharges, nil
}

// saveInvoice saves an invoice to the database
func (bs *BillingService) saveInvoice(invoice *Invoice) error {
	query := `
		INSERT INTO invoices (
			id, project_id, subscription_id, amount, currency, 
			status, issue_date, due_date, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := bs.dbPool.Exec(context.Background(), query,
		invoice.ID, invoice.ProjectID, invoice.SubscriptionID,
		invoice.Amount, invoice.Currency, invoice.Status,
		invoice.IssueDate, invoice.DueDate, invoice.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to save invoice: %v", err)
	}

	return nil
}

// ProcessPayment processes a payment for an invoice
func (bs *BillingService) ProcessPayment(invoiceID uuid.UUID, paymentMethodID string) error {
	// In a real implementation, you would integrate with a payment processor
	// For now, we'll just mark the invoice as paid
	
	query := `
		UPDATE invoices
		SET status = 'paid', updated_at = $1
		WHERE id = $2 AND status = 'unpaid'
	`

	now := time.Now()
	_, err := bs.dbPool.Exec(context.Background(), query, now, invoiceID)
	if err != nil {
		return fmt.Errorf("failed to process payment: %v", err)
	}

	return nil
}

// GetProjectInvoices gets all invoices for a project
func (bs *BillingService) GetProjectInvoices(projectID uuid.UUID) ([]*Invoice, error) {
	query := `
		SELECT id, project_id, subscription_id, amount, currency, 
		       status, issue_date, due_date, created_at
		FROM invoices
		WHERE project_id = $1
		ORDER BY issue_date DESC
	`

	rows, err := bs.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get invoices: %v", err)
	}
	defer rows.Close()

	var invoices []*Invoice
	for rows.Next() {
		var invoice Invoice
		err := rows.Scan(
			&invoice.ID, &invoice.ProjectID, &invoice.SubscriptionID,
			&invoice.Amount, &invoice.Currency, &invoice.Status,
			&invoice.IssueDate, &invoice.DueDate, &invoice.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan invoice: %v", err)
		}
		
		invoices = append(invoices, &invoice)
	}

	return invoices, nil
}

// CheckUsageLimits checks if a project has exceeded its usage limits
func (bs *BillingService) CheckUsageLimits(projectID uuid.UUID) (bool, map[string]map[string]interface{}, error) {
	sub, err := bs.GetCurrentSubscription(projectID)
	if err != nil {
		// If no subscription, assume unlimited usage
		return true, nil, nil
	}

	tier, err := bs.GetSubscriptionTier(sub.TierID)
	if err != nil {
		return false, nil, fmt.Errorf("failed to get subscription tier: %v", err)
	}

	// Get current usage
	currentUsage, err := bs.usageTracker.GetMonthlyUsageSummary(projectID, sub.CurrentPeriodStart.Year(), int(sub.CurrentPeriodStart.Month()))
	if err != nil {
		return false, nil, fmt.Errorf("failed to get current usage: %v", err)
	}

	limitsExceeded := false
	details := make(map[string]map[string]interface{})

	// Check each quota
	for resource, quota := range tier.Quotas {
		usage, hasUsage := currentUsage[resource]
		if hasUsage && usage > quota {
			limitsExceeded = true
			
			details[resource] = map[string]interface{}{
				"quota":       quota,
				"used":        usage,
				"percentage":  (usage / quota) * 100,
				"exceeded_by": usage - quota,
			}
		} else if hasUsage {
			details[resource] = map[string]interface{}{
				"quota":      quota,
				"used":       usage,
				"percentage": (usage / quota) * 100,
			}
		} else {
			details[resource] = map[string]interface{}{
				"quota": quota,
				"used":  0.0,
				"percentage": 0.0,
			}
		}
	}

	return !limitsExceeded, details, nil
}