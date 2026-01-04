package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// JWTClaims represents the claims in a JWT token
type JWTClaims struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	jwt.RegisteredClaims
}

// GenerateJWT generates a JWT token for a user
func (a *AuthService) GenerateJWT(user *User) (string, error) {
	if user == nil {
		return "", errors.New("user is required")
	}
	
	// Define the expiration time
	expirationTime := time.Now().Add(a.config.SessionDuration)
	
	// Create the claims
	claims := &JWTClaims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "gospabase",
		},
	}
	
	// Create the token with the claims
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	
	// Sign the token with the secret key
	tokenString, err := token.SignedString([]byte(a.config.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %v", err)
	}
	
	return tokenString, nil
}

// ValidateJWT validates a JWT token and returns the user ID
func (a *AuthService) ValidateJWT(tokenString string) (*JWTClaims, error) {
	if tokenString == "" {
		return nil, errors.New("token is required")
	}
	
	// Parse the token
	claims := &JWTClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		// Validate the signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(a.config.JWTSecret), nil
	})
	
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %v", err)
	}
	
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	
	// Check if token is expired
	if time.Now().After(claims.ExpiresAt.Time) {
		return nil, errors.New("token has expired")
	}
	
	return claims, nil
}

// RefreshJWT refreshes an existing JWT token
func (a *AuthService) RefreshJWT(tokenString string) (string, error) {
	claims, err := a.ValidateJWT(tokenString)
	if err != nil {
		return "", err
	}
	
	// Check if the token is close to expiration (less than 30 minutes left)
	timeRemaining := time.Until(claims.ExpiresAt.Time)
	if timeRemaining > 30*time.Minute {
		// Token still has plenty of time, no need to refresh
		return "", errors.New("token is not close to expiration, refresh not needed")
	}
	
	// Generate a new token with updated expiration
	newExpirationTime := time.Now().Add(a.config.SessionDuration)
	claims.ExpiresAt = jwt.NewNumericDate(newExpirationTime)
	
	// Create the new token
	newToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	
	// Sign the new token
	newTokenString, err := newToken.SignedString([]byte(a.config.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("failed to sign new token: %v", err)
	}
	
	return newTokenString, nil
}