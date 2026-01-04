package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/auth"
)

// AuthHandler handles authentication API requests
type AuthHandler struct {
	authService *auth.AuthService
	otpService  *auth.OTPService
}

// NewAuthHandler creates a new authentication handler
func NewAuthHandler() *AuthHandler {
	authService := auth.NewAuthService(nil) // Use default config
	otpService := auth.NewOTPService()
	
	return &AuthHandler{
		authService: authService,
		otpService:  otpService,
	}
}

// Register handles user registration
func (h *AuthHandler) Register(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=6"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, err := h.authService.RegisterUser(req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "User registered successfully. Please check your email to confirm your account.",
		"user":    user,
	})
}

// Login handles user login
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get client IP for security tracking
	ipAddr := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")

	// Check if account is locked
	user, err := h.authService.GetUserByEmail(req.Email)
	if err != nil {
		// Even if user doesn't exist, we still want to check if the IP is locked
		// For now, we'll just proceed to the login attempt
	} else {
		locked, err := h.authService.IsAccountLocked(user.ID, ipAddr)
		if err != nil {
			log.Printf("Error checking account lock status: %v", err)
			// Continue with login attempt despite error
		} else if locked {
			c.JSON(http.StatusForbidden, gin.H{"error": "Account temporarily locked due to too many failed login attempts"})
			return
		}
	}

	// Attempt to login
	user, err = h.authService.LoginUser(req.Email, req.Password)
	if err != nil {
		// Record failed login attempt for security
		if user != nil {
			// If we found the user, record with user ID
			h.authService.RecordFailedLogin(user.ID, ipAddr, userAgent)
		} else {
			// If user doesn't exist, record with a dummy UUID
			h.authService.RecordFailedLogin(uuid.Nil, ipAddr, userAgent)
		}

		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}

	// Clear any previous failed login attempts for this user
	h.authService.ClearFailedLogins(user.ID, ipAddr)

	// Generate JWT token
	token, err := h.authService.GenerateJWT(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Login successful",
		"token":   token,
		"user":    user,
	})
}

// ConfirmEmail handles email confirmation
func (h *AuthHandler) ConfirmEmail(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.authService.ConfirmEmail(req.Token)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Email confirmed successfully",
	})
}

// SendPasswordReset handles sending password reset email
func (h *AuthHandler) SendPasswordReset(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := h.authService.SendPasswordReset(req.Email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you would send an email with the token
	// For now, we'll just return a success message
	c.JSON(http.StatusOK, gin.H{
		"message": "Password reset email sent",
		// Note: In a real implementation, you wouldn't return the token here
		// This is just for demonstration purposes
	})
}

// ResetPassword handles password reset
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req struct {
		Token       string `json:"token" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.authService.ResetPassword(req.Token, req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Password reset successfully",
	})
}

// ChangePassword handles password change for authenticated users
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	
	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := h.authService.ChangePassword(userUUID, req.OldPassword, req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Password changed successfully",
	})
}

// GetUserProfile returns the authenticated user's profile
func (h *AuthHandler) GetUserProfile(c *gin.Context) {
	// Get user from context (assumes middleware sets this)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	
	userUUID, ok := userID.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID"})
		return
	}

	user, err := h.authService.GetUserByID(userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": user,
	})
}

// GenerateOTP handles generating an OTP for phone/email authentication
func (h *AuthHandler) GenerateOTP(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
		Type  string `json:"type" binding:"required,oneof=email sms"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user by email
	user, err := h.authService.GetUserByEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "User not found"})
		return
	}

	otpType := auth.OTPType(req.Type)
	_, err = h.otpService.GenerateOTP(user.ID, otpType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you would send the OTP via email/SMS
	// For now, we'll just return a success message
	c.JSON(http.StatusOK, gin.H{
		"message": "OTP sent successfully",
		// Note: In a real implementation, you wouldn't return the code here
		// This is just for demonstration purposes
	})
}

// VerifyOTP handles verifying an OTP
func (h *AuthHandler) VerifyOTP(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
		Code  string `json:"code" binding:"required"`
		Type  string `json:"type" binding:"required,oneof=email sms"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user by email
	user, err := h.authService.GetUserByEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "User not found"})
		return
	}

	otpType := auth.OTPType(req.Type)
	err = h.otpService.VerifyOTP(user.ID, req.Code, otpType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Generate JWT token after successful OTP verification
	token, err := h.authService.GenerateJWT(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "OTP verified successfully",
		"token":   token,
		"user":    user,
	})
}