package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
	"gospabase/internal/auth"
)

// OAuthHandler handles OAuth API requests
type OAuthHandler struct {
	oauthService *auth.OAuthService
	authService  *auth.AuthService
}

// NewOAuthHandler creates a new OAuth handler
func NewOAuthHandler() *OAuthHandler {
	// Initialize OAuth config
	oauthConfig := &auth.OAuthConfig{
		Google: &oauth2.Config{
			ClientID:     "your-google-client-id",
			ClientSecret: "your-google-client-secret",
			RedirectURL:  "http://localhost:8080/api/v1/auth/oauth/callback/google",
			Scopes:       []string{"https://www.googleapis.com/auth/userinfo.email", "https://www.googleapis.com/auth/userinfo.profile"},
			Endpoint:     google.Endpoint,
		},
		Github: &oauth2.Config{
			ClientID:     "your-github-client-id",
			ClientSecret: "your-github-client-secret",
			RedirectURL:  "http://localhost:8080/api/v1/auth/oauth/callback/github",
			Scopes:       []string{"user:email"},
			Endpoint:     github.Endpoint,
		},
		// Facebook config would go here
	}
	
	oauthService := auth.NewOAuthService(oauthConfig)
	authService := auth.NewAuthService(nil) // Use default config
	
	return &OAuthHandler{
		oauthService: oauthService,
		authService:  authService,
	}
}

// GoogleAuth redirects to Google's OAuth consent page
func (h *OAuthHandler) GoogleAuth(c *gin.Context) {
	// Generate a random state parameter to prevent CSRF
	state := generateRandomState()
	
	authURL, err := h.oauthService.GetAuthURL(auth.GoogleOAuth, state)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	// Store state in session or temporary storage for validation later
	// For simplicity, we'll pass it as a query parameter (not recommended for production)
	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// GithubAuth redirects to GitHub's OAuth consent page
func (h *OAuthHandler) GithubAuth(c *gin.Context) {
	// Generate a random state parameter to prevent CSRF
	state := generateRandomState()
	
	authURL, err := h.oauthService.GetAuthURL(auth.GithubOAuth, state)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// OAuthCallback handles the OAuth callback from providers
func (h *OAuthHandler) OAuthCallback(c *gin.Context) {
	provider := c.Param("provider")
	code := c.Query("code")
	_ = c.Query("state") // In a real app, validate this against stored state

	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Authorization code not provided"})
		return
	}
	
	// Exchange code for token
	oauthProvider := auth.OAuthProvider(provider)
	token, err := h.oauthService.ExchangeCode(oauthProvider, code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	// Get user info from provider
	oauthUser, err := h.oauthService.GetUserInfo(oauthProvider, token)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	// Get or create user from OAuth info
	user, err := h.oauthService.GetOrCreateUserFromOAuth(oauthUser)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	
	// Generate JWT token
	jwtToken, err := h.authService.GenerateJWT(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	
	// In a real application, you would redirect to a frontend page with the token
	// For this API, we'll return the token directly
	c.JSON(http.StatusOK, gin.H{
		"message": "OAuth login successful",
		"token":   jwtToken,
		"user":    user,
		"provider": provider,
	})
}

// generateRandomState generates a random state parameter for OAuth
func generateRandomState() string {
	// In a real implementation, you would use a cryptographically secure random generator
	// and store the state in a session or temporary storage for validation
	return "random_state_string" // Placeholder
}