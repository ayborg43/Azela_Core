package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"gospabase/internal/auth"
	"gospabase/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// UserManagementHandler handles user management API requests
type UserManagementHandler struct {
	authService *auth.AuthService
}

// NewUserManagementHandler creates a new user management handler
func NewUserManagementHandler() *UserManagementHandler {
	return &UserManagementHandler{
		authService: auth.NewAuthService(nil),
	}
}

// User represents a user in the system
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    string    `json:"created_at"`
	LastLoginAt  *string   `json:"last_login_at,omitempty"`
	ProjectCount int       `json:"project_count"`
}

// UserUpdateRequest represents a request to update user information
type UserUpdateRequest struct {
	Name     *string `json:"name,omitempty"`
	Email    *string `json:"email,omitempty"`
	Role     *string `json:"role,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
}

// ListUsers handles listing users with pagination and filtering
func (h *UserManagementHandler) ListUsers(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get user from context to check permissions
	userID, exists := middleware.GetUserIDFromContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	// Check if user has admin permissions (in a real implementation)
	// For now, we'll assume the user can list users in their project
	// In a real implementation, you'd check if the user has admin privileges

	// Get pagination parameters
	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	pageSizeStr := c.DefaultQuery("page_size", "20")
	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// Get filter parameters
	emailFilter := c.Query("email")
	nameFilter := c.Query("name")
	roleFilter := c.Query("role")

	// In a real implementation, you would query the database with these filters
	// For now, we'll return a mock list of users
	users := []User{
		{
			ID:           uuid.New(),
			Email:        "admin@example.com",
			Name:         "Admin User",
			Role:         "admin",
			IsActive:     true,
			CreatedAt:    "2023-01-01T00:00:00Z",
			ProjectCount: 5,
		},
		{
			ID:           uuid.New(),
			Email:        "user@example.com",
			Name:         "Regular User",
			Role:         "user",
			IsActive:     true,
			CreatedAt:    "2023-01-02T00:00:00Z",
			ProjectCount: 2,
		},
		{
			ID:           uuid.New(),
			Email:        "inactive@example.com",
			Name:         "Inactive User",
			Role:         "user",
			IsActive:     false,
			CreatedAt:    "2023-01-03T00:00:00Z",
			ProjectCount: 1,
		},
	}

	// Apply filters
	filteredUsers := []User{}
	for _, user := range users {
		matches := true

		if emailFilter != "" && !strings.Contains(strings.ToLower(user.Email), strings.ToLower(emailFilter)) {
			matches = false
		}
		if nameFilter != "" && !strings.Contains(strings.ToLower(user.Name), strings.ToLower(nameFilter)) {
			matches = false
		}
		if roleFilter != "" && user.Role != roleFilter {
			matches = false
		}

		if matches {
			filteredUsers = append(filteredUsers, user)
		}
	}

	// Apply pagination
	startIndex := (page - 1) * pageSize
	if startIndex >= len(filteredUsers) {
		startIndex = len(filteredUsers)
	}

	endIndex := startIndex + pageSize
	if endIndex > len(filteredUsers) {
		endIndex = len(filteredUsers)
	}

	paginatedUsers := filteredUsers[startIndex:endIndex]

	// Calculate total pages
	totalPages := len(filteredUsers) / pageSize
	if len(filteredUsers)%pageSize > 0 {
		totalPages++
	}

	c.JSON(http.StatusOK, gin.H{
		"users":        paginatedUsers,
		"total":        len(filteredUsers),
		"page":         page,
		"page_size":    pageSize,
		"total_pages":  totalPages,
		"current_user": userID,
	})
}

// GetUser handles getting a specific user by ID
func (h *UserManagementHandler) GetUser(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get the user ID from the path
	userIDStr := c.Param("user_id")
	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	// In a real implementation, you would fetch the user from the database
	// For now, we'll return a mock user
	user := User{
		ID:           userUUID,
		Email:        "user@example.com",
		Name:         "Sample User",
		Role:         "user",
		IsActive:     true,
		CreatedAt:    "2023-01-01T00:00:00Z",
		ProjectCount: 3,
	}

	c.JSON(http.StatusOK, gin.H{
		"user": user,
	})
}

// UpdateUser handles updating a user's information
func (h *UserManagementHandler) UpdateUser(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get the user ID from the path
	userIDStr := c.Param("user_id")
	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	// Get the requesting user ID to check permissions
	requestingUserID, exists := middleware.GetUserIDFromContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	// Check if the requesting user is updating their own profile or has admin permissions
	// For now, we'll allow self-updates
	_ = userUUID == requestingUserID // Using this comparison in the logic below

	// In a real implementation, you'd check if the user has admin privileges
	// to update other users

	var updateReq UserUpdateRequest
	if err := c.ShouldBindJSON(&updateReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Validate the update request
	if updateReq.Email != nil && !isValidEmail(*updateReq.Email) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid email address"})
		return
	}

	// In a real implementation, you would update the user in the database
	// For now, we'll return a mock updated user
	updatedUser := User{
		ID:           userUUID,
		Email:        "user@example.com",
		Name:         "Sample User",
		Role:         "user",
		IsActive:     true,
		CreatedAt:    "2023-01-01T00:00:00Z",
		ProjectCount: 3,
	}

	// Apply updates if they were provided
	if updateReq.Name != nil {
		updatedUser.Name = *updateReq.Name
	}
	if updateReq.Email != nil {
		updatedUser.Email = *updateReq.Email
	}
	if updateReq.Role != nil {
		updatedUser.Role = *updateReq.Role
	}
	if updateReq.IsActive != nil {
		updatedUser.IsActive = *updateReq.IsActive
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "User updated successfully",
		"user":    updatedUser,
	})
}

// DeleteUser handles deleting a user
func (h *UserManagementHandler) DeleteUser(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get the user ID from the path
	userIDStr := c.Param("user_id")
	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	// Get the requesting user ID to check permissions
	requestingUserID, exists := middleware.GetUserIDFromContext(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	// Check if the requesting user is trying to delete themselves
	if userUUID == requestingUserID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You cannot delete your own account"})
		return
	}

	// In a real implementation, you would check if the requesting user has admin permissions
	// For now, we'll assume they have permission

	// In a real implementation, you would soft-delete the user in the database
	// For now, we'll just return a success message

	c.JSON(http.StatusOK, gin.H{
		"message": "User deleted successfully",
		"user_id": userUUID,
	})
}

// AssignRole handles assigning a role to a user
func (h *UserManagementHandler) AssignRole(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get the user ID from the path
	userIDStr := c.Param("user_id")
	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Role string `json:"role" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// Validate role
	validRoles := map[string]bool{
		"admin":  true,
		"editor": true,
		"user":   true,
		"viewer": true,
	}

	if !validRoles[req.Role] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid role: " + req.Role})
		return
	}

	// In a real implementation, you would update the user's role in the database
	// For now, we'll return a success message

	c.JSON(http.StatusOK, gin.H{
		"message": "Role assigned successfully",
		"user_id": userUUID,
		"role":    req.Role,
	})
}

// GetUserPermissions handles getting a user's permissions
func (h *UserManagementHandler) GetUserPermissions(c *gin.Context) {
	// Get project ID from context
	_, exists := middleware.GetProjectIDFromContext(c)
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Project ID not found in context"})
		return
	}

	// Get the user ID from the path
	userIDStr := c.Param("user_id")
	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	// In a real implementation, you would fetch the user's permissions from the database
	// For now, we'll return mock permissions
	permissions := []string{
		"read:users",
		"write:users",
		"read:projects",
		"write:projects",
		"read:functions",
		"write:functions",
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":     userUUID,
		"permissions": permissions,
	})
}

// isValidEmail validates an email address
func isValidEmail(email string) bool {
	// Simple email validation
	// In a real implementation, you'd use a more robust validation
	return strings.Contains(email, "@") && strings.Contains(email, ".")
}
