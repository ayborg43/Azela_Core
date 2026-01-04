package security

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SecurityScanner performs automated security vulnerability detection
type SecurityScanner struct {
	dbPool          *pgxpool.Pool
	httpClient      *http.Client
	vulnerabilityDB map[string]Vulnerability
}

// Vulnerability represents a security vulnerability
type Vulnerability struct {
	ID          uuid.UUID              `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Severity    string                 `json:"severity"` // low, medium, high, critical
	Type        string                 `json:"type"`     // sql_injection, xss, csrf, etc.
	Location    string                 `json:"location"`
	Details     map[string]interface{} `json:"details"`
	FoundAt     time.Time              `json:"found_at"`
	Status      string                 `json:"status"` // new, acknowledged, fixed, ignored
}

// ScanResult represents the result of a security scan
type ScanResult struct {
	ID          uuid.UUID       `json:"id"`
	ScanType    string          `json:"scan_type"`
	Target      string          `json:"target"`
	StartedAt   time.Time       `json:"started_at"`
	CompletedAt time.Time       `json:"completed_at"`
	Findings    []Vulnerability `json:"findings"`
	Status      string          `json:"status"`  // running, completed, failed
	Summary     map[string]int  `json:"summary"` // count by severity
}

// NewSecurityScanner creates a new security scanner
func NewSecurityScanner(dbPool *pgxpool.Pool) *SecurityScanner {
	// Create HTTP client with custom settings for security scanning
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // For testing purposes - verify certificates in production
		},
	}

	scanner := &SecurityScanner{
		dbPool: dbPool,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		vulnerabilityDB: make(map[string]Vulnerability),
	}

	// Initialize the vulnerability database with known vulnerabilities
	scanner.initializeVulnerabilityDB()

	return scanner
}

// initializeVulnerabilityDB initializes the vulnerability database with common security patterns
func (ss *SecurityScanner) initializeVulnerabilityDB() {
	// Common vulnerability patterns
	ss.vulnerabilityDB["sql_injection"] = Vulnerability{
		ID:          uuid.New(),
		Name:        "SQL Injection",
		Description: "Application is vulnerable to SQL injection attacks",
		Severity:    "high",
		Type:        "sql_injection",
		Details: map[string]interface{}{
			"pattern": "([';]+|(\b(ALTER|CREATE|DELETE|DROP|EXEC(UTE){0,1}|INSERT|MERGE|SELECT|UPDATE|UNION(\\s+ALL){0,1})\\b))",
		},
	}

	ss.vulnerabilityDB["xss"] = Vulnerability{
		ID:          uuid.New(),
		Name:        "Cross-Site Scripting (XSS)",
		Description: "Application is vulnerable to cross-site scripting attacks",
		Severity:    "high",
		Type:        "xss",
		Details: map[string]interface{}{
			"pattern": "(?i)(<script[^>]*>|javascript:|on\\w+\\s*=)",
		},
	}

	ss.vulnerabilityDB["open_redirect"] = Vulnerability{
		ID:          uuid.New(),
		Name:        "Open Redirect",
		Description: "Application allows open redirects",
		Severity:    "medium",
		Type:        "open_redirect",
		Details: map[string]interface{}{
			"pattern": "(?i)(^https?://[^/]+)",
		},
	}

	ss.vulnerabilityDB["path_traversal"] = Vulnerability{
		ID:          uuid.New(),
		Name:        "Path Traversal",
		Description: "Application is vulnerable to path traversal attacks",
		Severity:    "high",
		Type:        "path_traversal",
		Details: map[string]interface{}{
			"pattern": "(\\.\\.\\/|\\.\\.\\\\)",
		},
	}
}

// ScanEndpoint performs a security scan on a specific endpoint
func (ss *SecurityScanner) ScanEndpoint(endpointURL string) (*ScanResult, error) {
	result := &ScanResult{
		ID:        uuid.New(),
		ScanType:  "endpoint",
		Target:    endpointURL,
		StartedAt: time.Now(),
		Findings:  []Vulnerability{},
		Status:    "running",
		Summary:   make(map[string]int),
	}

	// Save initial scan record
	ss.saveScanResult(result)

	// Perform various security tests
	findings := []Vulnerability{}

	// 1. Test for common vulnerabilities by sending crafted requests
	endpointFindings, err := ss.testEndpointVulnerabilities(endpointURL)
	if err != nil {
		result.Status = "failed"
		result.CompletedAt = time.Now()
		ss.updateScanResult(result)
		return result, fmt.Errorf("failed to test endpoint vulnerabilities: %v", err)
	}

	findings = append(findings, endpointFindings...)

	// 2. Check for security headers
	headersFindings := ss.checkSecurityHeaders(endpointURL)
	findings = append(findings, headersFindings...)

	// 3. Test for common misconfigurations
	configFindings := ss.checkCommonMisconfigurations(endpointURL)
	findings = append(findings, configFindings...)

	result.Findings = findings
	result.Status = "completed"
	result.CompletedAt = time.Now()

	// Generate summary
	for _, finding := range findings {
		result.Summary[finding.Severity]++
	}

	ss.updateScanResult(result)

	return result, nil
}

// ScanCode performs a static code analysis for security vulnerabilities
func (ss *SecurityScanner) ScanCode(sourceCode, language string) (*ScanResult, error) {
	result := &ScanResult{
		ID:        uuid.New(),
		ScanType:  "code",
		Target:    language,
		StartedAt: time.Now(),
		Findings:  []Vulnerability{},
		Status:    "running",
		Summary:   make(map[string]int),
	}

	// Save initial scan record
	ss.saveScanResult(result)

	findings := ss.scanCodeForVulnerabilities(sourceCode, language)

	result.Findings = findings
	result.Status = "completed"
	result.CompletedAt = time.Now()

	// Generate summary
	for _, finding := range findings {
		result.Summary[finding.Severity]++
	}

	ss.updateScanResult(result)

	return result, nil
}

// ScanDatabase scans database configurations and queries for vulnerabilities
func (ss *SecurityScanner) ScanDatabase() (*ScanResult, error) {
	result := &ScanResult{
		ID:        uuid.New(),
		ScanType:  "database",
		Target:    "PostgreSQL",
		StartedAt: time.Now(),
		Findings:  []Vulnerability{},
		Status:    "running",
		Summary:   make(map[string]int),
	}

	// Save initial scan record
	ss.saveScanResult(result)

	findings := ss.scanDatabaseForVulnerabilities()

	result.Findings = findings
	result.Status = "completed"
	result.CompletedAt = time.Now()

	// Generate summary
	for _, finding := range findings {
		result.Summary[finding.Severity]++
	}

	ss.updateScanResult(result)

	return result, nil
}

// testEndpointVulnerabilities tests an endpoint for common vulnerabilities
func (ss *SecurityScanner) testEndpointVulnerabilities(endpointURL string) ([]Vulnerability, error) {
	var findings []Vulnerability

	// Test for SQL injection by appending common payloads
	sqlInjectionPayloads := []string{
		"' OR '1'='1",
		"'; DROP TABLE users; --",
		"admin'--",
	}

	for _, payload := range sqlInjectionPayloads {
		testURL := endpointURL + "?test=" + payload
		resp, err := ss.httpClient.Get(testURL)
		if err != nil {
			continue // Skip if request fails
		}
		defer resp.Body.Close()

		// Check response for signs of SQL injection vulnerability
		if ss.containsSQLInjectionSignatures(resp) {
			findings = append(findings, Vulnerability{
				ID:          uuid.New(),
				Name:        "Potential SQL Injection",
				Description: fmt.Sprintf("Endpoint may be vulnerable to SQL injection with payload: %s", payload),
				Severity:    "high",
				Type:        "sql_injection",
				Location:    endpointURL,
				Details: map[string]interface{}{
					"payload":     payload,
					"status_code": resp.StatusCode,
				},
				FoundAt: time.Now(),
				Status:  "new",
			})
		}
	}

	// Test for XSS by submitting script payloads
	xssPayloads := []string{
		"<script>alert('xss')</script>",
		"javascript:alert('xss')",
		"<img src=x onerror=alert('xss')>",
	}

	for _, payload := range xssPayloads {
		// For this example, we'll just check if the payload appears in the response
		// In a real implementation, you'd POST the payload and check the response
		testURL := endpointURL + "?input=" + payload
		resp, err := ss.httpClient.Get(testURL)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		// Check if the payload is reflected in the response (indicating potential XSS)
		// This is a simplified check - real XSS detection is more complex
	}

	return findings, nil
}

// checkSecurityHeaders checks for missing security headers
func (ss *SecurityScanner) checkSecurityHeaders(endpointURL string) []Vulnerability {
	var findings []Vulnerability

	resp, err := ss.httpClient.Get(endpointURL)
	if err != nil {
		return findings
	}
	defer resp.Body.Close()

	// Check for missing security headers
	requiredHeaders := map[string]string{
		"X-Frame-Options":           "Protects against clickjacking",
		"X-Content-Type-Options":    "Prevents MIME type sniffing",
		"X-XSS-Protection":          "Basic XSS protection",
		"Strict-Transport-Security": "Enforces HTTPS",
		"Content-Security-Policy":   "Controls resource loading",
	}

	for header, description := range requiredHeaders {
		if resp.Header.Get(header) == "" {
			findings = append(findings, Vulnerability{
				ID:          uuid.New(),
				Name:        fmt.Sprintf("Missing Security Header: %s", header),
				Description: description,
				Severity:    "medium",
				Type:        "misconfiguration",
				Location:    endpointURL,
				Details: map[string]interface{}{
					"header_name": header,
				},
				FoundAt: time.Now(),
				Status:  "new",
			})
		}
	}

	return findings
}

// checkCommonMisconfigurations checks for common security misconfigurations
func (ss *SecurityScanner) checkCommonMisconfigurations(endpointURL string) []Vulnerability {
	var findings []Vulnerability

	resp, err := ss.httpClient.Get(endpointURL)
	if err != nil {
		return findings
	}
	defer resp.Body.Close()

	// Check for information disclosure in headers
	// Check for version disclosures
	serverHeader := resp.Header.Get("Server")
	if strings.Contains(strings.ToLower(serverHeader), "debug") ||
		strings.Contains(strings.ToLower(serverHeader), "dev") {
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Information Disclosure in Server Header",
			Description: "Server header reveals sensitive information",
			Severity:    "low",
			Type:        "information_disclosure",
			Location:    endpointURL,
			Details: map[string]interface{}{
				"header_value": serverHeader,
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
	}

	return findings
}

// scanCodeForVulnerabilities scans source code for security vulnerabilities
func (ss *SecurityScanner) scanCodeForVulnerabilities(sourceCode, language string) []Vulnerability {
	var findings []Vulnerability

	// Look for common vulnerability patterns in the code
	lowerCode := strings.ToLower(sourceCode)

	// Check for unsafe eval usage
	evalRegex := regexp.MustCompile(`(?i)\beval\b|\bexec\b|\bexecfile\b`)
	if evalRegex.MatchString(sourceCode) {
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Unsafe Code Evaluation",
			Description: "Code contains unsafe evaluation functions (eval, exec)",
			Severity:    "high",
			Type:        "insecure_function",
			Location:    "source_code",
			Details: map[string]interface{}{
				"language": language,
				"pattern":  "eval/exec usage",
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
	}

	// Check for hardcoded credentials
	credentialPatterns := []string{
		`password\s*=\s*["'][^"']*["']`,
		`secret\s*=\s*["'][^"']*["']`,
		`key\s*=\s*["'][^"']*["']`,
		`token\s*=\s*["'][^"']*["']`,
	}

	for _, pattern := range credentialPatterns {
		credRegex := regexp.MustCompile(pattern)
		if credRegex.MatchString(sourceCode) {
			findings = append(findings, Vulnerability{
				ID:          uuid.New(),
				Name:        "Hardcoded Credentials",
				Description: "Source code contains hardcoded credentials",
				Severity:    "high",
				Type:        "hardcoded_credentials",
				Location:    "source_code",
				Details: map[string]interface{}{
					"language": language,
					"pattern":  pattern,
				},
				FoundAt: time.Now(),
				Status:  "new",
			})
		}
	}

	// Check for SQL query construction without parameterization
	if strings.Contains(lowerCode, "select") && strings.Contains(lowerCode, "+") && strings.Contains(lowerCode, "where") {
		// This is a very basic check - real detection would be more sophisticated
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Potential SQL Construction Vulnerability",
			Description: "Possible SQL query constructed with string concatenation",
			Severity:    "medium",
			Type:        "sql_construction",
			Location:    "source_code",
			Details: map[string]interface{}{
				"language": language,
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
	}

	return findings
}

// scanDatabaseForVulnerabilities scans database configurations for vulnerabilities
func (ss *SecurityScanner) scanDatabaseForVulnerabilities() []Vulnerability {
	var findings []Vulnerability

	// Check database settings for security misconfigurations
	query := `
		SELECT name, setting 
		FROM pg_settings 
		WHERE name IN (
			'log_statement', 
			'log_connections', 
			'log_disconnections',
			'password_encryption',
			'ssl',
			'log_min_error_statement'
		)
	`

	rows, err := ss.dbPool.Query(context.Background(), query)
	if err != nil {
		// If we can't query settings, that's itself a potential issue
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Database Access Issue",
			Description: "Could not access database security settings",
			Severity:    "medium",
			Type:        "access_control",
			Location:    "database_configuration",
			Details: map[string]interface{}{
				"error": err.Error(),
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
		return findings
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var name, setting string
		err := rows.Scan(&name, &setting)
		if err != nil {
			continue
		}
		settings[name] = setting
	}

	// Check for insecure settings
	if settings["log_statement"] == "none" || settings["log_statement"] == "ddl" {
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Insufficient Query Logging",
			Description: "Database query logging is insufficient for security monitoring",
			Severity:    "medium",
			Type:        "logging",
			Location:    "database_configuration",
			Details: map[string]interface{}{
				"setting": "log_statement",
				"value":   settings["log_statement"],
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
	}

	if settings["password_encryption"] != "scram-sha-256" && settings["password_encryption"] != "md5" {
		findings = append(findings, Vulnerability{
			ID:          uuid.New(),
			Name:        "Weak Password Encryption",
			Description: "Database is not using strong password encryption",
			Severity:    "high",
			Type:        "authentication",
			Location:    "database_configuration",
			Details: map[string]interface{}{
				"setting": "password_encryption",
				"value":   settings["password_encryption"],
			},
			FoundAt: time.Now(),
			Status:  "new",
		})
	}

	return findings
}

// containsSQLInjectionSignatures checks response for SQL injection indicators
func (ss *SecurityScanner) containsSQLInjectionSignatures(resp *http.Response) bool {
	// Common SQL error message signatures
	_ = []string{ // Using underscore to indicate this variable is intentionally not used
		"SQL syntax",
		"ORA-",
		"PostgreSQL",
		"MySQL",
		"sqlite",
		"driver",
		"ODBC",
		"unclosed quotation mark",
		"quoted string not properly terminated",
	}

	// In a real implementation, you'd read the response body and check for these signatures
	// For this example, we'll just return false
	return false
}

// saveScanResult saves a scan result to the database
func (ss *SecurityScanner) saveScanResult(result *ScanResult) error {
	query := `
		INSERT INTO security_scan_results (
			id, scan_type, target, started_at, completed_at, findings, status, summary
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	// In a real implementation, you'd serialize the findings and summary properly
	_, err := ss.dbPool.Exec(context.Background(), query,
		result.ID, result.ScanType, result.Target,
		result.StartedAt, result.CompletedAt, result.Findings, result.Status, result.Summary,
	)

	if err != nil {
		return fmt.Errorf("failed to save scan result: %v", err)
	}

	return nil
}

// updateScanResult updates an existing scan result
func (ss *SecurityScanner) updateScanResult(result *ScanResult) error {
	query := `
		UPDATE security_scan_results 
		SET completed_at = $1, findings = $2, status = $3, summary = $4
		WHERE id = $5
	`

	// In a real implementation, you'd serialize the findings and summary properly
	_, err := ss.dbPool.Exec(context.Background(), query,
		result.CompletedAt, result.Findings, result.Status, result.Summary, result.ID,
	)

	if err != nil {
		return fmt.Errorf("failed to update scan result: %v", err)
	}

	return nil
}

// GetScanResult retrieves a specific scan result
func (ss *SecurityScanner) GetScanResult(scanID uuid.UUID) (*ScanResult, error) {
	query := `
		SELECT id, scan_type, target, started_at, completed_at, findings, status, summary
		FROM security_scan_results
		WHERE id = $1
	`

	var result ScanResult
	err := ss.dbPool.QueryRow(context.Background(), query, scanID).Scan(
		&result.ID, &result.ScanType, &result.Target,
		&result.StartedAt, &result.CompletedAt, &result.Findings, &result.Status, &result.Summary,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get scan result: %v", err)
	}

	return &result, nil
}

// GetRecentScanResults gets recent scan results
func (ss *SecurityScanner) GetRecentScanResults(limit int) ([]*ScanResult, error) {
	query := `
		SELECT id, scan_type, target, started_at, completed_at, findings, status, summary
		FROM security_scan_results
		ORDER BY started_at DESC
		LIMIT $1
	`

	rows, err := ss.dbPool.Query(context.Background(), query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get scan results: %v", err)
	}
	defer rows.Close()

	var results []*ScanResult
	for rows.Next() {
		var result ScanResult
		err := rows.Scan(
			&result.ID, &result.ScanType, &result.Target,
			&result.StartedAt, &result.CompletedAt, &result.Findings, &result.Status, &result.Summary,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan scan result: %v", err)
		}
		results = append(results, &result)
	}

	return results, nil
}

// CreateSecurityScanTables creates the necessary tables for security scanning
func (ss *SecurityScanner) CreateSecurityScanTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS security_scan_results (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			scan_type VARCHAR(50) NOT NULL,
			target TEXT NOT NULL,
			started_at TIMESTAMP DEFAULT NOW(),
			completed_at TIMESTAMP,
			findings JSONB,
			status VARCHAR(20) NOT NULL DEFAULT 'running',
			summary JSONB
		);
		
		CREATE INDEX IF NOT EXISTS idx_security_scan_results_started_at ON security_scan_results(started_at);
		CREATE INDEX IF NOT EXISTS idx_security_scan_results_status ON security_scan_results(status);
		CREATE INDEX IF NOT EXISTS idx_security_scan_results_type ON security_scan_results(scan_type);
	`

	_, err := ss.dbPool.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create security scan tables: %v", err)
	}

	return nil
}

// RunAutomatedScans runs automated security scans on a schedule
func (ss *SecurityScanner) RunAutomatedScans() error {
	// In a real implementation, this would run scheduled scans
	// For now, we'll just return nil
	return nil
}
