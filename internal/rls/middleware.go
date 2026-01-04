package rls

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/auth"
)

// RLSMiddleware provides middleware for setting up RLS context
type RLSMiddleware struct {
	authService *auth.AuthService
	dbPool      *pgxpool.Pool
}

// NewRLSMiddleware creates a new RLS middleware
func NewRLSMiddleware(dbPool *pgxpool.Pool) *RLSMiddleware {
	return &RLSMiddleware{
		authService: auth.NewAuthService(nil),
		dbPool:      dbPool,
	}
}

// SetRLSContext sets the RLS context for database queries
func (m *RLSMiddleware) SetRLSContext(c *gin.Context) {
	// Get the authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		// No auth header, continue without RLS context
		c.Next()
		return
	}

	// Extract token from header (format: "Bearer <token>")
	tokenParts := c.GetHeader("Authorization")
	if len(tokenParts) < 7 || tokenParts[:7] != "Bearer " {
		// Invalid format, continue without RLS context
		c.Next()
		return
	}

	tokenString := tokenParts[7:]

	// Validate the token
	claims, err := m.authService.ValidateJWT(tokenString)
	if err != nil {
		// Invalid token, continue without RLS context
		c.Next()
		return
	}

	// Set the user ID in the PostgreSQL session so RLS can use it
	// This is done by setting the 'request.jwt.claim.sub' parameter
	ctx := context.Background()
	query := "SELECT set_config('request.jwt.claim.sub', $1, false)"
	_, err = m.dbPool.Exec(ctx, query, claims.UserID.String())
	if err != nil {
		// If we can't set the config, continue without RLS context
		c.Next()
		return
	}

	// Also set the user ID for other potential use
	c.Set("user_id", claims.UserID)
	c.Set("user_email", claims.Email)

	c.Next()
}

// SetRLSForRequest sets RLS context for a specific database connection
func SetRLSForRequest(dbPool *pgxpool.Pool, userID string) error {
	ctx := context.Background()
	query := "SELECT set_config('request.jwt.claim.sub', $1, false)"
	_, err := dbPool.Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("failed to set RLS context: %v", err)
	}
	return nil
}

// GetUserIDFromContext retrieves the user ID from the request context
func GetUserIDFromContext(c *gin.Context) (string, bool) {
	userID, exists := c.Get("user_id")
	if !exists {
		return "", false
	}

	if idStr, ok := userID.(string); ok {
		return idStr, true
	}

	return "", false
}

// GetUserIDFromClaims extracts user ID from JWT claims
func GetUserIDFromClaims(tokenString string) (string, error) {
	authService := auth.NewAuthService(nil)
	claims, err := authService.ValidateJWT(tokenString)
	if err != nil {
		return "", fmt.Errorf("invalid token: %v", err)
	}

	return claims.UserID.String(), nil
}