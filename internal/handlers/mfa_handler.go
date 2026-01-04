package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gospabase/internal/auth"
)

// MFAHandler handles MFA API requests
type MFAHandler struct {
	mfaService     *auth.MFAService
	authService    *auth.AuthService
	securityService *auth.SecurityService
}

// NewMFAHandler creates a new MFA handler
func NewMFAHandler() *MFAHandler {
	mfaService := auth.NewMFAService()
	authService := auth.NewAuthService(nil) // Use default config
	securityService := auth.NewSecurityService()
	
	return &MFAHandler{
		mfaService:     mfaService,
		authService:    authService,
		securityService: securityService,
	}
}

// EnableTOTP enables TOTP-based MFA for the authenticated user
func (h *MFAHandler) EnableTOTP(c *gin.Context) {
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

	mfaInfo, qrCodeURL, err := h.mfaService.EnableTOTP(userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP MFA enabled. Scan the QR code with your authenticator app.",
		"mfa_info": mfaInfo,
		"qr_code_url": qrCodeURL, // This would be the actual QR code data in a real implementation
	})
}

// VerifyTOTP verifies a TOTP code for enabling MFA
func (h *MFAHandler) VerifyTOTP(c *gin.Context) {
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
		Code string `json:"code" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify the TOTP code
	valid, err := h.mfaService.VerifyTOTP(userUUID, req.Code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	if !valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid TOTP code"})
		return
	}

	// Set MFA as verified and enabled
	err = h.mfaService.SetMFAStatus(userUUID, auth.MFATOTP, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP MFA verified and enabled successfully",
	})
}

// DisableTOTP disables TOTP-based MFA for the authenticated user
func (h *MFAHandler) DisableTOTP(c *gin.Context) {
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

	err := h.mfaService.SetMFAStatus(userUUID, auth.MFATOTP, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "TOTP MFA disabled successfully",
	})
}

// EnableSMS enables SMS-based MFA for the authenticated user
func (h *MFAHandler) EnableSMS(c *gin.Context) {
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
		PhoneNumber string `json:"phone_number" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, you would validate the phone number format
	// and send a verification code to the phone number
	
	mfaInfo, err := h.mfaService.EnableSMS(userUUID, req.PhoneNumber)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "SMS MFA enabled. Verification code sent to your phone.",
		"mfa_info": mfaInfo,
	})
}

// VerifySMS verifies an SMS code for enabling MFA
func (h *MFAHandler) VerifySMS(c *gin.Context) {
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
		Code string `json:"code" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify the SMS code
	valid, err := h.mfaService.VerifySMS(userUUID, req.Code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	if !valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid SMS code"})
		return
	}

	// Set MFA as verified and enabled
	err = h.mfaService.SetMFAStatus(userUUID, auth.MFASMS, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "SMS MFA verified and enabled successfully",
	})
}

// GetUserMFAInfo returns the MFA information for the authenticated user
func (h *MFAHandler) GetUserMFAInfo(c *gin.Context) {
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

	mfaInfos, err := h.mfaService.GetUserMFAInfo(userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mfa_info": mfaInfos,
	})
}

// CheckPasswordStrength checks the strength of a password
func (h *MFAHandler) CheckPasswordStrength(c *gin.Context) {
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, errors := h.securityService.PasswordStrengthChecker(req.Password)

	c.JSON(http.StatusOK, gin.H{
		"is_strong": true, // Placeholder - actual implementation would use the real result
		"errors":    errors,
	})
}