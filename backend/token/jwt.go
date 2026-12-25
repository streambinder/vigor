package token

import (
	"crypto/rand"
	"errors"
	"math/big"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

var jwtKey = []byte(os.Getenv("JWT_SECRET"))

// Claims represents JWT token claims with user identification.
type Claims struct {
	UserID uuid.UUID `json:"user_id"`
	// AuthTime is the sign-in time the session descends from.
	// Refresh rotation preserves it. Zero means the session
	// predates the claim and counts as not fresh.
	AuthTime int64 `json:"auth_time,omitempty"`
	jwt.RegisteredClaims
}

// GenerateTokens creates a new access and refresh token pair for a
// fresh sign-in.
func GenerateTokens(db *gorm.DB, userID uuid.UUID) (string, string, error) {
	return generateTokens(db, userID, time.Now())
}

func generateTokens(db *gorm.DB, userID uuid.UUID, authAt time.Time) (string, string, error) {
	now := time.Now()
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(2 * time.Hour)),
		},
	}
	var authenticatedAt *time.Time
	if !authAt.IsZero() {
		claims.AuthTime = authAt.Unix()
		at := authAt
		authenticatedAt = &at
	}
	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessStr, err := accessToken.SignedString(jwtKey)
	if err != nil {
		return "", "", err
	}

	refreshStr := GenerateRandomString(64)
	if err := db.Create(&model.RefreshToken{
		UserID:          userID,
		Token:           refreshStr,
		ExpiresAt:       now.Add(7 * 24 * time.Hour),
		AuthenticatedAt: authenticatedAt,
	}).Error; err != nil {
		return "", "", err
	}

	return accessStr, refreshStr, nil
}

// RefreshTokens generates new tokens using a valid refresh token.
func RefreshTokens(db *gorm.DB, oldRefresh string) (string, string, error) {
	var rt model.RefreshToken
	if err := db.First(&rt, "token = ? AND revoked = false", oldRefresh).Error; err != nil {
		return "", "", errors.New("invalid refresh token")
	}
	if time.Now().After(rt.ExpiresAt) {
		return "", "", errors.New("refresh token expired")
	}

	// revoke old token
	rt.Revoked = true
	if err := db.Save(&rt).Error; err != nil {
		return "", "", err
	}

	var authAt time.Time
	if rt.AuthenticatedAt != nil {
		authAt = *rt.AuthenticatedAt
	}
	return generateTokens(db, rt.UserID, authAt)
}

// RevokeToken marks a refresh token as revoked in the database.
func RevokeToken(db *gorm.DB, tokenStr string) error {
	return db.Model(&model.RefreshToken{}).Where("token = ?", tokenStr).Update("revoked", true).Error
}

// RevokeAllRefreshTokens revokes every refresh token of a user,
// except the named token when keepToken is not empty.
func RevokeAllRefreshTokens(db *gorm.DB, userID uuid.UUID, keepToken string) error {
	q := db.Model(&model.RefreshToken{}).
		Where("user_id = ? AND revoked = false", userID)
	if keepToken != "" {
		q = q.Where("token <> ?", keepToken)
	}
	return q.Update("revoked", true).Error
}

// VerifyAccessToken validates an access token and extracts its claims.
func VerifyAccessToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(_ *jwt.Token) (any, error) {
		return jwtKey, nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// GenerateRandomString produces a cryptographically random base62 string of length n.
// uses rejection-free big.Int sampling to avoid modulo bias.
func GenerateRandomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	max := big.NewInt(int64(len(letters)))
	b := make([]byte, n)
	for i := range b {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		b[i] = letters[idx.Int64()]
	}
	return string(b)
}
