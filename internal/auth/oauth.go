package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"gospabase/internal/database"
)

// OAuthProvider represents an OAuth provider
type OAuthProvider string

const (
	GoogleOAuth   OAuthProvider = "google"
	GithubOAuth   OAuthProvider = "github"
	FacebookOAuth OAuthProvider = "facebook"
)

// OAuthConfig holds OAuth configuration for different providers
type OAuthConfig struct {
	Google   *oauth2.Config
	Github   *oauth2.Config
	Facebook *oauth2.Config
}

// OAuthUser represents a user from an OAuth provider
type OAuthUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	AvatarURL     string `json:"avatar_url"`
	Provider      string `json:"provider"`
	ProviderID    string `json:"provider_id"`
	VerifiedEmail bool   `json:"verified_email"`
}

// OAuthService provides OAuth services
type OAuthService struct {
	config *OAuthConfig
	db     *pgxpool.Pool
}

// NewOAuthService creates a new OAuth service
func NewOAuthService(config *OAuthConfig) *OAuthService {
	return &OAuthService{
		config: config,
		db:     database.DB,
	}
}

// GetAuthURL returns the authentication URL for a provider
func (o *OAuthService) GetAuthURL(provider OAuthProvider, state string) (string, error) {
	var config *oauth2.Config
	
	switch provider {
	case GoogleOAuth:
		config = o.config.Google
	case GithubOAuth:
		config = o.config.Github
	case FacebookOAuth:
		config = o.config.Facebook
	default:
		return "", fmt.Errorf("unsupported OAuth provider: %s", provider)
	}
	
	if config == nil {
		return "", fmt.Errorf("OAuth configuration not found for provider: %s", provider)
	}
	
	return config.AuthCodeURL(state, oauth2.AccessTypeOnline), nil
}

// ExchangeCode exchanges an authorization code for an access token
func (o *OAuthService) ExchangeCode(provider OAuthProvider, code string) (*oauth2.Token, error) {
	var config *oauth2.Config
	
	switch provider {
	case GoogleOAuth:
		config = o.config.Google
	case GithubOAuth:
		config = o.config.Github
	case FacebookOAuth:
		config = o.config.Facebook
	default:
		return nil, fmt.Errorf("unsupported OAuth provider: %s", provider)
	}
	
	if config == nil {
		return nil, fmt.Errorf("OAuth configuration not found for provider: %s", provider)
	}
	
	ctx := context.Background()
	token, err := config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange code for token: %v", err)
	}
	
	return token, nil
}

// GetUserInfo retrieves user information from the OAuth provider
func (o *OAuthService) GetUserInfo(provider OAuthProvider, token *oauth2.Token) (*OAuthUser, error) {
	client := o.config.Google.Client(context.Background(), token)
	
	var userInfo *OAuthUser
	var err error
	
	switch provider {
	case GoogleOAuth:
		userInfo, err = o.getGoogleUserInfo(client)
	case GithubOAuth:
		userInfo, err = o.getGithubUserInfo(client)
	case FacebookOAuth:
		userInfo, err = o.getFacebookUserInfo(client)
	default:
		return nil, fmt.Errorf("unsupported OAuth provider: %s", provider)
	}
	
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from %s: %v", provider, err)
	}
	
	userInfo.Provider = string(provider)
	
	return userInfo, nil
}

// getGoogleUserInfo retrieves user information from Google
func (o *OAuthService) getGoogleUserInfo(client *http.Client) (*OAuthUser, error) {
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from Google: %v", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %v", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google API returned status %d: %s", resp.StatusCode, string(body))
	}
	
	var googleUser struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		VerifiedEmail bool   `json:"verified_email"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	
	if err := json.Unmarshal(body, &googleUser); err != nil {
		return nil, fmt.Errorf("failed to unmarshal Google user info: %v", err)
	}
	
	return &OAuthUser{
		ID:            googleUser.ID,
		Email:         googleUser.Email,
		Name:          googleUser.Name,
		AvatarURL:     googleUser.Picture,
		ProviderID:    googleUser.ID,
		VerifiedEmail: googleUser.VerifiedEmail,
	}, nil
}

// getGithubUserInfo retrieves user information from GitHub
func (o *OAuthService) getGithubUserInfo(client *http.Client) (*OAuthUser, error) {
	resp, err := client.Get("https://api.github.com/user")
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from GitHub: %v", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %v", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, string(body))
	}
	
	var githubUser struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
		Login string `json:"login"` // GitHub username
		AvatarURL string `json:"avatar_url"`
	}
	
	if err := json.Unmarshal(body, &githubUser); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GitHub user info: %v", err)
	}
	
	// If name is empty, use the login name
	name := githubUser.Name
	if name == "" {
		name = githubUser.Login
	}
	
	// If email is empty, try to get it from GitHub's emails endpoint
	if githubUser.Email == "" {
		email, err := o.getGithubEmail(client)
		if err == nil {
			githubUser.Email = email
		}
	}
	
	return &OAuthUser{
		ID:            fmt.Sprintf("%d", githubUser.ID),
		Email:         githubUser.Email,
		Name:          name,
		AvatarURL:     githubUser.AvatarURL,
		ProviderID:    fmt.Sprintf("%d", githubUser.ID),
		VerifiedEmail: true, // GitHub emails are verified
	}, nil
}

// getGithubEmail retrieves the primary email from GitHub
func (o *OAuthService) getGithubEmail(client *http.Client) (string, error) {
	resp, err := client.Get("https://api.github.com/user/emails")
	if err != nil {
		return "", fmt.Errorf("failed to get user emails from GitHub: %v", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %v", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, string(body))
	}
	
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	
	if err := json.Unmarshal(body, &emails); err != nil {
		return "", fmt.Errorf("failed to unmarshal GitHub emails: %v", err)
	}
	
	for _, email := range emails {
		if email.Primary && email.Verified {
			return email.Email, nil
		}
	}
	
	return "", errors.New("no verified primary email found")
}

// getFacebookUserInfo retrieves user information from Facebook
func (o *OAuthService) getFacebookUserInfo(client *http.Client) (*OAuthUser, error) {
	// Facebook Graph API endpoint for user info
	resp, err := client.Get("https://graph.facebook.com/me?fields=id,name,email,picture")
	if err != nil {
		return nil, fmt.Errorf("failed to get user info from Facebook: %v", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %v", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Facebook API returned status %d: %s", resp.StatusCode, string(body))
	}
	
	var fbUser struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
		Picture struct {
			Data struct {
				URL string `json:"url"`
			} `json:"data"`
		} `json:"picture"`
	}
	
	if err := json.Unmarshal(body, &fbUser); err != nil {
		return nil, fmt.Errorf("failed to unmarshal Facebook user info: %v", err)
	}
	
	return &OAuthUser{
		ID:            fbUser.ID,
		Email:         fbUser.Email,
		Name:          fbUser.Name,
		AvatarURL:     fbUser.Picture.Data.URL,
		ProviderID:    fbUser.ID,
		VerifiedEmail: fbUser.Email != "", // Facebook emails are generally verified
	}, nil
}

// LinkOAuthAccount links an OAuth account to an existing user
func (o *OAuthService) LinkOAuthAccount(userID uuid.UUID, provider OAuthProvider, providerUserID string) error {
	if userID == uuid.Nil || providerUserID == "" {
		return errors.New("user ID and provider user ID are required")
	}
	
	query := `
		INSERT INTO user_oauth_providers (user_id, provider, provider_user_id, linked_at) 
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, provider_user_id) 
		DO UPDATE SET user_id = $1, linked_at = $4
	`
	
	_, err := o.db.Exec(context.Background(), query, userID, string(provider), providerUserID, time.Now())
	if err != nil {
		return fmt.Errorf("failed to link OAuth account: %v", err)
	}
	
	return nil
}

// GetOrCreateUserFromOAuth creates or gets a user from OAuth information
func (o *OAuthService) GetOrCreateUserFromOAuth(oauthUser *OAuthUser) (*User, error) {
	if oauthUser == nil || oauthUser.ProviderID == "" {
		return nil, errors.New("OAuth user info and provider ID are required")
	}
	
	// First, try to find an existing user linked to this OAuth account
	var userID uuid.UUID
	query := `
		SELECT user_id 
		FROM user_oauth_providers 
		WHERE provider = $1 AND provider_user_id = $2
	`
	
	err := o.db.QueryRow(context.Background(), query, oauthUser.Provider, oauthUser.ProviderID).Scan(&userID)
	if err != nil {
		if err == sql.ErrNoRows {
			// User doesn't exist, create a new one
			return o.createOAuthUser(oauthUser)
		}
		return nil, fmt.Errorf("failed to find existing OAuth user: %v", err)
	}
	
	// User exists, get user details
	authService := NewAuthService(nil) // Use default config
	return authService.GetUserByID(userID)
}

// createOAuthUser creates a new user from OAuth information
func (o *OAuthService) createOAuthUser(oauthUser *OAuthUser) (*User, error) {
	// Check if a user with this email already exists
	var existingUser *User
	if oauthUser.Email != "" {
		authService := NewAuthService(nil) // Use default config
		var err error
		existingUser, err = authService.GetUserByEmail(oauthUser.Email)
		if err != nil && err.Error() != "user not found" {
			return nil, fmt.Errorf("failed to check for existing user: %v", err)
		}
	}
	
	var userID uuid.UUID
	if existingUser != nil {
		// Link the OAuth account to the existing user
		userID = existingUser.ID
	} else {
		// Create a new user
		userID = uuid.New()
		
		query := `
			INSERT INTO users (id, email, email_confirmed) 
			VALUES ($1, $2, $3)
			RETURNING id, email, email_confirmed, created_at, updated_at
		`
		
		var user User
		err := o.db.QueryRow(context.Background(), query, 
			userID, oauthUser.Email, true).Scan( // OAuth emails are considered confirmed
			&user.ID, &user.Email, &user.EmailConfirmed, &user.CreatedAt, &user.UpdatedAt)
		
		if err != nil {
			return nil, fmt.Errorf("failed to create user: %v", err)
		}
		
		existingUser = &user
	}
	
	// Link the OAuth account
	err := o.LinkOAuthAccount(userID, OAuthProvider(oauthUser.Provider), oauthUser.ProviderID)
	if err != nil {
		return nil, fmt.Errorf("failed to link OAuth account: %v", err)
	}
	
	// Update user profile with OAuth info if it doesn't exist
	if existingUser != nil {
		// Update profile with name and avatar if they don't exist
		updateQuery := `
			INSERT INTO user_profiles (user_id, first_name, avatar_url) 
			SELECT $1, $2, $3
			WHERE NOT EXISTS (
				SELECT 1 FROM user_profiles WHERE user_id = $1
			)
			ON CONFLICT (user_id) DO UPDATE 
			SET first_name = COALESCE(NULLIF(user_profiles.first_name, ''), $2),
				avatar_url = COALESCE(NULLIF(user_profiles.avatar_url, ''), $3)
		`
		
		_, err := o.db.Exec(context.Background(), updateQuery, userID, oauthUser.Name, oauthUser.AvatarURL)
		if err != nil {
			// Log the error but don't fail the login
			fmt.Printf("Warning: failed to update user profile: %v\n", err)
		}
	}
	
	return existingUser, nil
}

// CreateOAuthTables creates the necessary tables for OAuth functionality
func (o *OAuthService) CreateOAuthTables() error {
	query := `
		CREATE TABLE IF NOT EXISTS user_oauth_providers (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			provider VARCHAR(50) NOT NULL,
			provider_user_id VARCHAR(255) NOT NULL,
			linked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(provider, provider_user_id),
			INDEX idx_user_id (user_id),
			INDEX idx_provider (provider),
			INDEX idx_provider_user_id (provider_user_id)
		);
	`
	
	_, err := o.db.Exec(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to create OAuth tables: %v", err)
	}
	
	return nil
}