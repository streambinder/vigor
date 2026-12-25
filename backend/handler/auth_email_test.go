package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
	"golang.org/x/crypto/bcrypt"
)

func TestGenericMailResponsesIdentical(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	seedHandlerUser(t, db, "known@example.com", "")
	t.Setenv("MAIL_KILL_SWITCH", "1")

	var bodies [][]byte
	for _, email := range []string{"new@example.com", "known@example.com"} {
		for _, path := range []string{"/register", "/auth/email/resend", "/auth/password/reset"} {
			body := []byte(fmt.Sprintf(`{"email":%q,"password":"secret-password"}`, email))
			status, resp := doReq(t, app, http.MethodPost, path, body, nil)
			expectStatus(t, status, http.StatusOK, resp)
			bodies = append(bodies, resp)
		}
	}
	for _, body := range bodies[1:] {
		if string(body) != string(bodies[0]) {
			t.Fatalf("generic bodies differ: %s vs %s", bodies[0], body)
		}
	}

	// Invalid input is a non-generic answer; incomplete mail
	// configuration closes the surface entirely.
	status, body := doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"not-an-email","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"a@example.com","password":"short"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)

	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("MAIL_PROVIDER", "")
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"a@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusNotFound, body)
}

func seedPendingWithToken(t *testing.T, email, rawToken string) {
	t.Helper()
	db := database.DB
	pendingID := uuid.New()
	if err := db.Create(&model.PendingRegistration{
		ID: pendingID, Email: email, PasswordHash: "hash",
		Language: "en", ExpiresAt: time.Now().Add(24 * time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(rawToken))
	if err := db.Create(&model.EmailToken{
		Purpose: "verify", TokenHash: hex.EncodeToString(sum[:]),
		AddressKey: "key", PendingID: &pendingID,
		ExpiresAt: time.Now().Add(time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestVerifyAndResetEndpoints(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)

	// Verify consumes the seeded token exactly once. The seeded
	// hash is not a real password hash, so login stays closed;
	// the account row is the assertion.
	seedPendingWithToken(t, "verify@example.com", "raw-verify-token")
	status, body := doReq(t, app, http.MethodPost, "/auth/email/verify",
		[]byte(`{"token":"raw-verify-token"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"verified"`) {
		t.Fatalf("verify body = %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/email/verify",
		[]byte(`{"token":"raw-verify-token"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/email/verify",
		[]byte(`{`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)

	// Reset confirm with a seeded token sets the password.
	userID := seedHandlerUser(t, db, "reset@example.com", "")
	hash, _ := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.MinCost)
	if err := db.Create(&model.Identity{
		UserID: userID, Provider: "local", PasswordHash: string(hash),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("raw-reset-token"))
	if err := db.Create(&model.EmailToken{
		Purpose: "reset", TokenHash: hex.EncodeToString(sum[:]),
		AddressKey: "key", UserID: &userID,
		ExpiresAt: time.Now().Add(time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/password/reset/confirm",
		[]byte(`{"token":"raw-reset-token","password":"short"}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/password/reset/confirm",
		[]byte(`{"token":"raw-reset-token","password":"new-password-123"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"reset@example.com","password":"new-password-123"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
}

func TestIdentitiesAndSetPasswordEndpoints(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	userID := seedHandlerUser(t, db, "settings@example.com", "")
	if err := db.Create(&model.Identity{
		UserID: userID, Provider: "google", ProviderUserID: "g-settings",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		userID.String()).Error; err != nil {
		t.Fatal(err)
	}
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodGet, "/auth/identities", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	if strings.Contains(string(body), "g-settings") {
		t.Fatalf("identity listing leaks subject: %s", body)
	}
	if !strings.Contains(string(body), `"google"`) {
		t.Fatalf("identities body = %s", body)
	}
	status, body = doReq(t, app, http.MethodGet, "/auth/identities", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)

	// Fresh session sets the first password.
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"new_password":"secret-password"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	// Change needs the current password.
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"current_password":"wrong-password","new_password":"other-password-1"}`), auth)
	expectStatus(t, status, http.StatusUnauthorized, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/password",
		[]byte(`{"current_password":"secret-password","new_password":"other-password-1"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
}

func TestMailWebhookEndpoint(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	secret := "whsec_" + base64.StdEncoding.EncodeToString([]byte("webhook-secret"))
	t.Setenv("MAIL_PROVIDER", "resend")
	t.Setenv("MAIL_API_KEY", "test-key")
	t.Setenv("MAIL_FROM", "Vigor <no-reply@mail.example.com>")
	t.Setenv("MAIL_REPLY_TO", "support@example.com")
	t.Setenv("MAIL_WEBHOOK_SECRET", secret)
	t.Setenv("MAIL_HASH_KEY", strings.Repeat("a", 16))
	t.Setenv("FRONTEND_URL", "https://app.example.com")

	body := []byte(`{"type":"email.complained","data":{"to":["user@example.com"]}}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(fmt.Sprintf("msg-1.%s.%s", timestamp, body)))
	signature := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))

	headers := map[string]string{
		"svix-id": "msg-1", "svix-timestamp": timestamp, "svix-signature": signature,
	}
	status, resp := doReq(t, app, http.MethodPost, "/auth/email/webhook", body, headers)
	expectStatus(t, status, http.StatusOK, resp)
	var suppressions int64
	db.Model(&model.EmailSuppression{}).Count(&suppressions)
	if suppressions != 1 {
		t.Fatalf("suppressions = %d, want 1", suppressions)
	}

	headers["svix-signature"] = "v1,invalid"
	status, resp = doReq(t, app, http.MethodPost, "/auth/email/webhook", body, headers)
	expectStatus(t, status, http.StatusUnauthorized, resp)

	// Transient bounces do not suppress.
	transient := []byte(`{"type":"email.bounced","data":{"to":["other@example.com"],"bounce":{"type":"Transient"}}}`)
	mac = hmac.New(sha256.New, key)
	mac.Write([]byte(fmt.Sprintf("msg-2.%s.%s", timestamp, transient)))
	headers = map[string]string{
		"svix-id": "msg-2", "svix-timestamp": timestamp,
		"svix-signature": "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	}
	status, resp = doReq(t, app, http.MethodPost, "/auth/email/webhook", transient, headers)
	expectStatus(t, status, http.StatusOK, resp)
	db.Model(&model.EmailSuppression{}).Count(&suppressions)
	if suppressions != 1 {
		t.Fatalf("transient bounce suppressed: %d", suppressions)
	}
}

func TestTrustedProxyClientIP(t *testing.T) {
	db := setupHandlerDB(t)

	// Without trusted proxies a spoofed forwarding header is
	// ignored: the attempt records the peer address.
	t.Setenv("TRUSTED_PROXIES", "")
	app := Init()
	status, body := doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"ip@example.com","password":"secret-password"}`),
		map[string]string{"X-Forwarded-For": "203.0.113.9"})
	expectStatus(t, status, http.StatusUnauthorized, body)
	var attempt model.AuthAttempt
	if err := db.Order("created_at DESC").First(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if attempt.ClientIP == "203.0.113.9" {
		t.Fatal("spoofed forwarding header moved the IP bucket")
	}
	peerIP := attempt.ClientIP

	// With the peer configured as trusted, the forwarded
	// address is the client IP.
	t.Setenv("TRUSTED_PROXIES", peerIP+"/32")
	app = Init()
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"ip@example.com","password":"secret-password"}`),
		map[string]string{"X-Forwarded-For": "203.0.113.9"})
	expectStatus(t, status, http.StatusUnauthorized, body)
	var forwarded int64
	db.Model(&model.AuthAttempt{}).
		Where("client_ip = ?", "203.0.113.9").Count(&forwarded)
	if forwarded != 1 {
		t.Fatalf("trusted proxy attempts = %d", forwarded)
	}
}
