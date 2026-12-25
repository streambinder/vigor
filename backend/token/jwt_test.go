package token

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	for _, ddl := range []string{
		`CREATE TABLE users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			email_verified_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE profiles (
			user_id TEXT PRIMARY KEY,
			first_name TEXT,
			last_name TEXT,
			birthdate DATETIME,
			gender TEXT,
			language TEXT DEFAULT 'english',
			height REAL,
			weight REAL,
			prompt TEXT,
			health_disconnected INTEGER DEFAULT 0,
			data TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token TEXT NOT NULL UNIQUE,
			expires_at DATETIME NOT NULL,
			revoked INTEGER DEFAULT 0,
			authenticated_at DATETIME,
			created_at DATETIME,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("Failed to create table: %v", err)
		}
	}

	return db
}

func TestGenerateTokens_Success(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create the profile separately
	profile := model.Profile{
		UserID: userID,
	}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("Failed to create test profile: %v", err)
	}

	accessToken, refreshToken, err := GenerateTokens(db, userID)
	if err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}

	if accessToken == "" {
		t.Error("Expected access token to be generated")
	}

	if refreshToken == "" {
		t.Error("Expected refresh token to be generated")
	}

	// Verify refresh token was stored in DB
	var rt model.RefreshToken
	if err := db.First(&rt, "user_id = ?", userID).Error; err != nil {
		t.Errorf("Expected refresh token to be stored in DB, got error: %v", err)
	}

	if rt.Token != refreshToken {
		t.Errorf("Expected stored refresh token %s, got: %s", refreshToken, rt.Token)
	}
}

func TestRefreshTokens_Success(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create the profile separately
	profile := model.Profile{
		UserID: userID,
	}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("Failed to create test profile: %v", err)
	}

	// Create a valid refresh token
	oldRefresh := "old_refresh_token"
	db.Create(&model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		Token:     oldRefresh,
		ExpiresAt: time.Now().Add(1 * time.Hour),
		Revoked:   false,
	})

	newAccess, newRefresh, err := RefreshTokens(db, oldRefresh)
	if err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}

	if newAccess == "" {
		t.Error("Expected new access token to be generated")
	}

	if newRefresh == "" {
		t.Error("Expected new refresh token to be generated")
	}

	// Verify old refresh token was revoked
	var rt model.RefreshToken
	db.First(&rt, "token = ?", oldRefresh)
	if !rt.Revoked {
		t.Error("Expected old refresh token to be revoked")
	}
}

func TestRefreshTokens_InvalidToken(t *testing.T) {
	db := setupTestDB(t)

	_, _, err := RefreshTokens(db, "invalid_token")
	if err == nil {
		t.Error("Expected error for invalid refresh token")
	}

	if err.Error() != "invalid refresh token" {
		t.Errorf("Expected 'invalid refresh token' error, got: %s", err.Error())
	}
}

func TestRefreshTokens_ExpiredToken(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create an expired refresh token
	expiredRefresh := "expired_refresh_token"
	db.Create(&model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		Token:     expiredRefresh,
		ExpiresAt: time.Now().Add(-1 * time.Hour),
		Revoked:   false,
	})

	_, _, err := RefreshTokens(db, expiredRefresh)
	if err == nil {
		t.Error("Expected error for expired refresh token")
	}

	if err.Error() != "refresh token expired" {
		t.Errorf("Expected 'refresh token expired' error, got: %s", err.Error())
	}
}

func TestRefreshTokens_RevokedToken(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create a revoked refresh token
	revokedRefresh := "revoked_refresh_token"
	db.Create(&model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		Token:     revokedRefresh,
		ExpiresAt: time.Now().Add(1 * time.Hour),
		Revoked:   true,
	})

	_, _, err := RefreshTokens(db, revokedRefresh)
	if err == nil {
		t.Error("Expected error for revoked refresh token")
	}
}

func TestRevokeToken_Success(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create a refresh token
	tokenStr := "test_refresh_token"
	db.Create(&model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		Token:     tokenStr,
		ExpiresAt: time.Now().Add(1 * time.Hour),
		Revoked:   false,
	})

	err := RevokeToken(db, tokenStr)
	if err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}

	// Verify token was revoked
	var rt model.RefreshToken
	db.First(&rt, "token = ?", tokenStr)
	if !rt.Revoked {
		t.Error("Expected token to be revoked")
	}
}

func TestVerifyAccessToken_Success(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()

	// Create a user
	user := model.User{
		ID:    userID,
		Email: "test@example.com",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Create the profile separately
	profile := model.Profile{
		UserID: userID,
	}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("Failed to create test profile: %v", err)
	}

	// Generate a valid token
	accessToken, _, err := GenerateTokens(db, userID)
	if err != nil {
		t.Fatalf("Failed to generate tokens: %v", err)
	}

	// Verify the token
	claims, err := VerifyAccessToken(accessToken)
	if err != nil {
		t.Errorf("Expected no error, got: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("Expected userID %s, got: %s", userID, claims.UserID)
	}
}

func TestVerifyAccessToken_InvalidToken(t *testing.T) {
	_, err := VerifyAccessToken("invalid_token")
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}

func TestVerifyAccessToken_ExpiredToken(t *testing.T) {
	userID := uuid.New()

	// Create an expired token
	accessClaims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
		},
	}
	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessStr, err := accessToken.SignedString(jwtKey)
	if err != nil {
		t.Fatalf("Failed to create expired token: %v", err)
	}

	_, err = VerifyAccessToken(accessStr)
	if err == nil {
		t.Error("Expected error for expired token")
	}
}

func TestVerifyAccessToken_InvalidClaims(t *testing.T) {
	// Create a token with wrong signing method to make it invalid
	token := jwt.New(jwt.SigningMethodNone)
	token.Claims = &Claims{
		UserID: uuid.New(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}
	tokenStr, err := token.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("Failed to create test token: %v", err)
	}

	_, err = VerifyAccessToken(tokenStr)
	if err == nil {
		t.Error("Expected error for token with invalid signature")
	}
}

func TestGenerateRandomString(t *testing.T) {
	// Test that it generates strings of the correct length
	str1 := GenerateRandomString(32)
	if len(str1) != 32 {
		t.Errorf("Expected string length 32, got: %d", len(str1))
	}

	str2 := GenerateRandomString(64)
	if len(str2) != 64 {
		t.Errorf("Expected string length 64, got: %d", len(str2))
	}

	// Test that it only contains valid characters
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	for _, c := range str1 {
		found := false
		for _, l := range letters {
			if c == l {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Found invalid character in generated string: %c", c)
		}
	}
}

func TestRevokeAllRefreshTokens(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()
	otherID := uuid.New()
	_, keep, err := GenerateTokens(db, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, drop, err := GenerateTokens(db, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := GenerateTokens(db, otherID)
	if err != nil {
		t.Fatal(err)
	}

	if err := RevokeAllRefreshTokens(db, userID, keep); err != nil {
		t.Fatal(err)
	}
	revoked := func(tokenStr string) bool {
		var rt model.RefreshToken
		if err := db.First(&rt, "token = ?", tokenStr).Error; err != nil {
			t.Fatal(err)
		}
		return rt.Revoked
	}
	if revoked(keep) || !revoked(drop) || revoked(other) {
		t.Fatal("revoke-all kept the wrong tokens")
	}

	// Empty keep token revokes everything of the user.
	if err := RevokeAllRefreshTokens(db, userID, ""); err != nil {
		t.Fatal(err)
	}
	if !revoked(keep) || revoked(other) {
		t.Fatal("revoke-all without keep failed")
	}
}

func TestRefreshPreservesAuthTime(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()
	access, refresh, err := GenerateTokens(db, userID)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyAccessToken(access)
	if err != nil {
		t.Fatal(err)
	}
	if claims.AuthTime == 0 {
		t.Fatal("fresh sign-in carries no auth_time")
	}

	// Backdate the stored authentication time: rotation must
	// preserve it, never refresh it.
	old := time.Now().Add(-time.Hour)
	// The harness table has no uuid default; give the row an
	// ID so rotation updates instead of inserting.
	if err := db.Model(&model.RefreshToken{}).
		Where("token = ?", refresh).
		Updates(map[string]any{
			"id": uuid.New(), "authenticated_at": old,
		}).Error; err != nil {
		t.Fatal(err)
	}
	access2, _, err := RefreshTokens(db, refresh)
	if err != nil {
		t.Fatal(err)
	}
	claims2, err := VerifyAccessToken(access2)
	if err != nil {
		t.Fatal(err)
	}
	if claims2.AuthTime != old.Unix() {
		t.Fatalf("auth_time = %d, want %d", claims2.AuthTime, old.Unix())
	}
}

func TestRefreshLegacyTokenHasNoAuthTime(t *testing.T) {
	db := setupTestDB(t)
	userID := uuid.New()
	legacy := model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		Token:     "legacy-refresh-token",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	access, _, err := RefreshTokens(db, "legacy-refresh-token")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyAccessToken(access)
	if err != nil {
		t.Fatal(err)
	}
	if claims.AuthTime != 0 {
		t.Fatalf("legacy auth_time = %d, want 0", claims.AuthTime)
	}
}

func TestGenerateTokensStoreError(t *testing.T) {
	db := setupTestDB(t)
	if err := db.Exec(`DROP TABLE tokens`).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := GenerateTokens(db, uuid.New()); err == nil {
		t.Fatal("generate with missing table succeeded")
	}
}
