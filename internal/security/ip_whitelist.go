package security

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IPWhitelistService manages IP whitelisting functionality
type IPWhitelistService struct {
	dbPool    *pgxpool.Pool
	whitelist map[uuid.UUID][]string // projectID -> list of allowed IPs
	mutex     sync.RWMutex
}

// NewIPWhitelistService creates a new IP whitelist service
func NewIPWhitelistService(dbPool *pgxpool.Pool) *IPWhitelistService {
	service := &IPWhitelistService{
		dbPool:    dbPool,
		whitelist: make(map[uuid.UUID][]string),
	}

	// Load existing whitelists from database
	service.loadWhitelists()

	return service
}

// IPWhitelistEntry represents an IP whitelist entry
type IPWhitelistEntry struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	IP        string    `json:"ip"`
	Note      string    `json:"note"`
	CreatedAt string    `json:"created_at"`
}

// AddIPToWhitelist adds an IP address to the whitelist for a project
func (iw *IPWhitelistService) AddIPToWhitelist(projectID uuid.UUID, ip, note string) error {
	// Validate IP address
	if !isValidIP(ip) {
		return fmt.Errorf("invalid IP address: %s", ip)
	}

	// Add to database
	query := `
		INSERT INTO ip_whitelist (id, project_id, ip, note)
		VALUES ($1, $2, $3, $4)
	`

	id := uuid.New()
	_, err := iw.dbPool.Exec(context.Background(), query, id, projectID, ip, note)
	if err != nil {
		return fmt.Errorf("failed to add IP to whitelist: %v", err)
	}

	// Update in-memory cache
	iw.mutex.Lock()
	if iw.whitelist[projectID] == nil {
		iw.whitelist[projectID] = []string{}
	}
	iw.whitelist[projectID] = append(iw.whitelist[projectID], ip)
	iw.mutex.Unlock()

	return nil
}

// RemoveIPFromWhitelist removes an IP address from the whitelist for a project
func (iw *IPWhitelistService) RemoveIPFromWhitelist(projectID uuid.UUID, ip string) error {
	// Remove from database
	query := `DELETE FROM ip_whitelist WHERE project_id = $1 AND ip = $2`
	_, err := iw.dbPool.Exec(context.Background(), query, projectID, ip)
	if err != nil {
		return fmt.Errorf("failed to remove IP from whitelist: %v", err)
	}

	// Update in-memory cache
	iw.mutex.Lock()
	if ips, exists := iw.whitelist[projectID]; exists {
		// Filter out the IP to remove
		updatedIPs := []string{}
		for _, existingIP := range ips {
			if existingIP != ip {
				updatedIPs = append(updatedIPs, existingIP)
			}
		}
		iw.whitelist[projectID] = updatedIPs
	}
	iw.mutex.Unlock()

	return nil
}

// IsIPAllowed checks if an IP address is allowed for a project
func (iw *IPWhitelistService) IsIPAllowed(projectID uuid.UUID, ip string) (bool, error) {
	// Get whitelist for project
	iw.mutex.RLock()
	allowedIPs, exists := iw.whitelist[projectID]
	iw.mutex.RUnlock()

	if !exists {
		// If no whitelist exists for this project, allow all IPs (default behavior)
		return true, nil
	}

	// Check if IP is in the whitelist
	for _, allowedIP := range allowedIPs {
		if matchIP(ip, allowedIP) {
			return true, nil
		}
	}

	return false, nil
}

// GetWhitelistForProject returns all whitelisted IPs for a project
func (iw *IPWhitelistService) GetWhitelistForProject(projectID uuid.UUID) ([]IPWhitelistEntry, error) {
	query := `
		SELECT id, project_id, ip, note, created_at
		FROM ip_whitelist
		WHERE project_id = $1
		ORDER BY created_at DESC
	`

	rows, err := iw.dbPool.Query(context.Background(), query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get whitelist for project: %v", err)
	}
	defer rows.Close()

	var entries []IPWhitelistEntry
	for rows.Next() {
		var entry IPWhitelistEntry
		err := rows.Scan(&entry.ID, &entry.ProjectID, &entry.IP, &entry.Note, &entry.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan whitelist entry: %v", err)
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

// loadWhitelists loads all whitelists from the database into memory
func (iw *IPWhitelistService) loadWhitelists() error {
	query := `SELECT project_id, ip FROM ip_whitelist ORDER BY project_id, ip`

	rows, err := iw.dbPool.Query(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to load whitelists: %v", err)
	}
	defer rows.Close()

	iw.mutex.Lock()
	defer iw.mutex.Unlock()

	for rows.Next() {
		var projectID uuid.UUID
		var ip string
		err := rows.Scan(&projectID, &ip)
		if err != nil {
			return fmt.Errorf("failed to scan whitelist row: %v", err)
		}

		if iw.whitelist[projectID] == nil {
			iw.whitelist[projectID] = []string{}
		}
		iw.whitelist[projectID] = append(iw.whitelist[projectID], ip)
	}

	return nil
}

// isValidIP checks if an IP address is valid
func isValidIP(ip string) bool {
	// Handle CIDR notation
	if strings.Contains(ip, "/") {
		_, _, err := net.ParseCIDR(ip)
		return err == nil
	}

	// Handle single IP address
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil
}

// matchIP checks if an IP matches an allowed IP (which could be a CIDR block)
func matchIP(clientIP, allowedIP string) bool {
	// If allowed IP contains CIDR notation, parse it
	if strings.Contains(allowedIP, "/") {
		_, ipNet, err := net.ParseCIDR(allowedIP)
		if err != nil {
			return false
		}
		clientIPAddr := net.ParseIP(clientIP)
		return ipNet.Contains(clientIPAddr)
	}

	// Direct IP match
	return clientIP == allowedIP
}

// ClearWhitelistForProject removes all whitelisted IPs for a project
func (iw *IPWhitelistService) ClearWhitelistForProject(projectID uuid.UUID) error {
	query := `DELETE FROM ip_whitelist WHERE project_id = $1`
	_, err := iw.dbPool.Exec(context.Background(), query, projectID)
	if err != nil {
		return fmt.Errorf("failed to clear whitelist for project: %v", err)
	}

	// Update in-memory cache
	iw.mutex.Lock()
	delete(iw.whitelist, projectID)
	iw.mutex.Unlock()

	return nil
}

// CreateIPWhitelistTable creates the IP whitelist table in the database
func (iw *IPWhitelistService) CreateIPWhitelistTable() error {
	query := `
		CREATE TABLE IF NOT EXISTS ip_whitelist (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			project_id UUID NOT NULL,
			ip TEXT NOT NULL,
			note TEXT,
			created_at TIMESTAMP DEFAULT NOW(),
			UNIQUE(project_id, ip)
		);
		
		CREATE INDEX IF NOT EXISTS idx_ip_whitelist_project_id ON ip_whitelist(project_id);
	`

	_, err := iw.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create IP whitelist table: %v", err)
	}

	return nil
}
