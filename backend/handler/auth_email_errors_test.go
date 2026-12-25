package handler

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"github.com/streambinder/vigor/token"
	"golang.org/x/crypto/bcrypt"
)

// Malformed bodies and outcome classes of the email routes.
func TestEmailRouteErrorClasses(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	t.Setenv("MAIL_KILL_SWITCH", "1")

	for _, path := range []string{
		"/register", "/auth/email/resend", "/auth/email/verify",
		"/auth/password/reset", "/auth/password/reset/confirm",
	} {
		status, body := doReq(t, app, http.MethodPost, path,
			[]byte(`{not json`), nil)
		expectStatus(t, status, http.StatusBadRequest, body)
	}

	// Invalid verification and reset tokens.
	status, body := doReq(t, app, http.MethodPost, "/auth/email/verify",
		[]byte(`{"token":"garbage"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/password/reset/confirm",
		[]byte(`{"token":"garbage","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)

	// Webhook without mail configuration fails loud.
	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("MAIL_PROVIDER", "")
	status, body = doReq(t, app, http.MethodPost, "/auth/email/webhook",
		[]byte(`{"type":"email.complained"}`), nil)
	expectStatus(t, status, http.StatusInternalServerError, body)
	// Restore the complete configuration: the authenticated
	// routes below exercise the open surface.
	t.Setenv("MAIL_PROVIDER", "resend")
	t.Setenv("MAIL_KILL_SWITCH", "1")

	// Authenticated routes reject anonymous calls.
	status, body = doReq(t, app, http.MethodGet, "/auth/identities", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"new_password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)

	// Set-password classes for a Google-only account: a stale
	// sign-in is refused, a fresh one succeeds.
	userID := seedHandlerUser(t, db, "setter@example.com", "")
	if err := db.Exec(
		`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		userID.String(),
	).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: userID,
		Provider: "google", ProviderUserID: "g-setter",
	}).Error; err != nil {
		t.Fatal(err)
	}
	stale := staleAuthHeader(t, userID)
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"new_password":"secret-password"}`), stale)
	expectStatus(t, status, http.StatusForbidden, body)

	fresh := authHeader(t, db, userID)
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"new_password":"short"}`), fresh)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"new_password":"secret-password"}`), fresh)
	expectStatus(t, status, http.StatusOK, body)

	// Change with the wrong current password.
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"current_password":"wrong-password","new_password":"other-password"}`),
		fresh)
	expectStatus(t, status, http.StatusUnauthorized, body)

	// Malformed body on the authenticated route.
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{not json`), fresh)
	expectStatus(t, status, http.StatusBadRequest, body)

	// Login with a legacy bcrypt hash still works through the
	// route and upgrades the stored hash.
	legacyID := seedHandlerUser(t, db, "legacy@example.com", "")
	if err := db.Exec(
		`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		legacyID.String(),
	).Error; err != nil {
		t.Fatal(err)
	}
	legacyHash, err := bcrypt.GenerateFromPassword(
		[]byte("secret-password"), bcrypt.DefaultCost,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: legacyID,
		Provider: "local", PasswordHash: string(legacyHash),
	}).Error; err != nil {
		t.Fatal(err)
	}
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"legacy@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	var identity model.Identity
	if err := db.Where("user_id = ? AND provider = ?", legacyID, "local").
		First(&identity).Error; err != nil {
		t.Fatal(err)
	}
	if len(identity.PasswordHash) < 10 ||
		identity.PasswordHash[:10] != "$argon2id$" {
		t.Fatal("legacy hash was not upgraded")
	}
}

// staleAuthHeader signs an access token whose sign-in time is
// an hour old.
func staleAuthHeader(t *testing.T, userID uuid.UUID) map[string]string {
	t.Helper()
	claims := token.Claims{
		UserID:   userID,
		AuthTime: time.Now().Add(-time.Hour).Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).
		SignedString([]byte(os.Getenv("JWT_SECRET")))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"Authorization": "Bearer " + signed}
}

// Invalid trusted-proxy entries are dropped loud; valid IP and
// CIDR entries keep the app serving.
func TestTrustedProxiesParsing(t *testing.T) {
	setupHandlerDB(t)
	t.Setenv("TRUSTED_PROXIES", "bogus-entry, 127.0.0.1, 10.0.0.0/8, ")
	app := Init()
	status, body := doReq(t, app, http.MethodGet, "/status", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
}
