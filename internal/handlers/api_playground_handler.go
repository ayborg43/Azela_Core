package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gospabase/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// APIPlaygroundHandler handles API playground requests
type APIPlaygroundHandler struct {
	// No additional services needed - this handler makes requests to our own API
}

// NewAPIPlaygroundHandler creates a new API playground handler
func NewAPIPlaygroundHandler() *APIPlaygroundHandler {
	return &APIPlaygroundHandler{}
}

// APITestRequest represents a request to test an API endpoint
type APITestRequest struct {
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers"`
	QueryParams map[string]string `json:"query_params"`
	Body        interface{}       `json:"body"`
	ProjectID   string            `json:"project_id"`
}

// APITestResponse represents the response from testing an API endpoint
type APITestResponse struct {
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers"`
	Body       interface{}         `json:"body"`
	Duration   time.Duration       `json:"duration"`
	Error      string              `json:"error,omitempty"`
}

// TestAPIEndpoint handles testing an API endpoint
func (h *APIPlaygroundHandler) TestAPIEndpoint(c *gin.Context) {
	var req APITestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Validate the request
	if req.Method == "" {
		req.Method = "GET"
	}

	if req.URL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "URL is required"})
		return
	}

	// Get project ID from context if not provided in request
	if req.ProjectID == "" {
		projectID, exists := middleware.GetProjectIDFromContext(c)
		if exists {
			req.ProjectID = projectID.String()
		}
	}

	// Create the full URL by combining base URL with the provided path
	baseURL := c.Request.URL.Scheme + "://" + c.Request.Host
	if !strings.HasPrefix(req.URL, "http") {
		// If it's a relative path, make it absolute
		if !strings.HasPrefix(req.URL, "/") {
			req.URL = "/" + req.URL
		}
		req.URL = baseURL + req.URL
	}

	// Create the request body
	var body io.Reader
	if req.Body != nil {
		bodyBytes, err := json.Marshal(req.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body: " + err.Error()})
			return
		}
		body = bytes.NewBuffer(bodyBytes)
	}

	// Create HTTP request
	httpReq, err := http.NewRequest(req.Method, req.URL, body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create request: " + err.Error()})
		return
	}

	// Set headers
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}

	// Add default headers if not already set
	if httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	// Add query parameters
	query := httpReq.URL.Query()
	for key, value := range req.QueryParams {
		query.Set(key, value)
	}
	httpReq.URL.RawQuery = query.Encode()

	// Add authentication if available
	userID, exists := c.Get("user_id")
	if exists {
		userUUID, ok := userID.(uuid.UUID)
		if ok {
			// In a real implementation, you'd generate a valid JWT
			// For this playground, we'll simulate authentication
			httpReq.Header.Set("Authorization", "Bearer mock-token-for-"+userUUID.String())
		}
	}

	// Add project ID header if available
	if req.ProjectID != "" {
		httpReq.Header.Set("X-Project-ID", req.ProjectID)
	}

	// Make the request
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	startTime := time.Now()
	httpResp, err := client.Do(httpReq)
	duration := time.Since(startTime)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": fmt.Sprintf("Failed to execute request: %v", err),
		})
		return
	}
	defer httpResp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": fmt.Sprintf("Failed to read response: %v", err),
		})
		return
	}

	// Try to parse response body as JSON
	var parsedBody interface{}
	if len(respBody) > 0 {
		if err := json.Unmarshal(respBody, &parsedBody); err != nil {
			// If it's not JSON, return as string
			parsedBody = string(respBody)
		}
	} else {
		parsedBody = nil
	}

	// Prepare response
	resp := APITestResponse{
		StatusCode: httpResp.StatusCode,
		Headers:    httpResp.Header,
		Body:       parsedBody,
		Duration:   duration,
	}

	c.JSON(http.StatusOK, gin.H{
		"request":  req,
		"response": resp,
	})
}

// GetAPIEndpoints returns a list of available API endpoints
func (h *APIPlaygroundHandler) GetAPIEndpoints(c *gin.Context) {
	// In a real implementation, you might scan the router to get all endpoints
	// For now, we'll return a static list of known endpoints
	endpoints := []map[string]interface{}{
		{
			"method":      "GET",
			"path":        "/api/v1/users",
			"description": "Get all users",
		},
		{
			"method":      "POST",
			"path":        "/api/v1/users",
			"description": "Create a new user",
		},
		{
			"method":      "GET",
			"path":        "/api/v1/users/:id",
			"description": "Get a specific user",
		},
		{
			"method":      "PUT",
			"path":        "/api/v1/users/:id",
			"description": "Update a specific user",
		},
		{
			"method":      "DELETE",
			"path":        "/api/v1/users/:id",
			"description": "Delete a specific user",
		},
		{
			"method":      "GET",
			"path":        "/api/v1/projects",
			"description": "Get all projects",
		},
		{
			"method":      "POST",
			"path":        "/api/v1/projects",
			"description": "Create a new project",
		},
		{
			"method":      "GET",
			"path":        "/api/v1/functions",
			"description": "Get all edge functions",
		},
		{
			"method":      "POST",
			"path":        "/api/v1/functions",
			"description": "Create a new edge function",
		},
		{
			"method":      "GET",
			"path":        "/api/v1/storage/buckets",
			"description": "Get all storage buckets",
		},
		{
			"method":      "POST",
			"path":        "/api/v1/storage/buckets",
			"description": "Create a new storage bucket",
		},
	}

	c.JSON(http.StatusOK, gin.H{
		"endpoints": endpoints,
	})
}

// GetRequestHistory returns the history of API requests made in the playground
func (h *APIPlaygroundHandler) GetRequestHistory(c *gin.Context) {
	// In a real implementation, you'd store request history in a database
	// For now, we'll return an empty list
	c.JSON(http.StatusOK, gin.H{
		"history": []interface{}{},
	})
}

// SaveRequest saves a request for future use
func (h *APIPlaygroundHandler) SaveRequest(c *gin.Context) {
	var req APITestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// In a real implementation, you'd save the request to a database
	// For now, we'll just acknowledge the save
	c.JSON(http.StatusOK, gin.H{
		"message": "Request saved successfully",
		"request": req,
	})
}

// GetSavedRequests returns saved requests
func (h *APIPlaygroundHandler) GetSavedRequests(c *gin.Context) {
	// In a real implementation, you'd retrieve saved requests from a database
	// For now, we'll return an empty list
	c.JSON(http.StatusOK, gin.H{
		"saved_requests": []interface{}{},
	})
}
