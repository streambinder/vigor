package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/mail"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

type captureSender struct {
	mu       sync.Mutex
	messages []mail.Message
	err      error
}

func (s *captureSender) Send(_ context.Context, msg mail.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.messages = append(s.messages, msg)
	return nil
}

// VerifyWebhook and ParseWebhookEvent complete the generic
// provider interface; the service tests never receive events.
func (s *captureSender) VerifyWebhook(_ map[string][]string, _ []byte) error {
	return nil
}

func (s *captureSender) ParseWebhookEvent(_ []byte) (mail.WebhookEvent, error) {
	return mail.WebhookEvent{}, nil
}

func (s *captureSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

// setMailEnv installs a valid mail configuration and a fake
// generic provider for one test.
func setMailEnv(t *testing.T) *captureSender {
	t.Helper()
	t.Setenv("MAIL_PROVIDER", "resend")
	t.Setenv("MAIL_API_KEY", "test-key")
	t.Setenv("MAIL_FROM", "Vigor <no-reply@mail.example.com>")
	t.Setenv("MAIL_REPLY_TO", "support@example.com")
	t.Setenv("MAIL_WEBHOOK_SECRET", "whsec_"+base64.StdEncoding.EncodeToString([]byte("webhook-secret")))
	t.Setenv("MAIL_HASH_KEY", strings.Repeat("a", 16))
	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("FRONTEND_URL", "https://app.example.com")
	sent := &captureSender{}
	mailProviderOverride = sent
	t.Cleanup(func() { mailProviderOverride = nil })
	return sent
}

func tokenFromLink(t *testing.T, link string) string {
	t.Helper()
	_, fragment, found := strings.Cut(link, "#token=")
	if !found || fragment == "" {
		t.Fatalf("link carries no fragment token: %q", link)
	}
	return fragment
}

func markVerified(t *testing.T, db *gorm.DB, userID uuid.UUID) {
	t.Helper()
	if err := db.Exec(`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		userID.String()).Error; err != nil {
		t.Fatal(err)
	}
}

func setNow(t *testing.T, now time.Time) {
	t.Helper()
	previous := nowFunc
	nowFunc = func() time.Time { return now }
	t.Cleanup(func() { nowFunc = previous })
}

// registerAndVerify drives one address to a verified account.
func registerAndVerify(t *testing.T, sent *captureSender, email, password string) {
	t.Helper()
	before := sent.count()
	if err := Register(email, password, "en", "192.0.2.10"); err != nil {
		t.Fatalf("Register %s: %v", email, err)
	}
	if sent.count() != before+1 {
		t.Fatalf("Register %s sent %d mails, want 1", email, sent.count()-before)
	}
	status, err := VerifyEmail(tokenFromLink(t, sent.messages[before].Link))
	if err != nil || status != "verified" {
		t.Fatalf("VerifyEmail %s = %q, %v", email, status, err)
	}
}

func TestPasswordPolicyAndHashing(t *testing.T) {
	if err := validatePassword("user@example.com", "short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("short password err = %v", err)
	}
	if err := validatePassword("user@example.com", strings.Repeat("a", 129)); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("long password err = %v", err)
	}
	if err := validatePassword("longlocalpart@example.com", "LongLocalPart"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("local-part password err = %v", err)
	}
	if err := validatePassword("user@example.com", "correct horse battery"); err != nil {
		t.Fatalf("valid password: %v", err)
	}

	hash, err := hashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash shape = %q", hash)
	}
	if ok, legacy := verifyPassword(hash, "correct horse battery"); !ok || legacy {
		t.Fatalf("verify argon2id = %v, %v", ok, legacy)
	}
	if ok, _ := verifyPassword(hash, "wrong horse battery"); ok {
		t.Fatal("wrong password verified")
	}
	if ok, _ := verifyPassword("garbage-hash", "correct horse battery"); ok {
		t.Fatal("garbage hash verified")
	}
	if ok, _ := verifyPassword("$argon2id$broken", "correct horse battery"); ok {
		t.Fatal("broken argon2id hash verified")
	}
}

func TestRegisterVerifyLoginNormalization(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)

	if err := Register("  Mixed.Case@Example.COM ", "secret-password", "it", "192.0.2.1"); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if sent.messages[0].To != "mixed.case@example.com" {
		t.Fatalf("mail to = %q", sent.messages[0].To)
	}
	if sent.messages[0].Language != "it" {
		t.Fatalf("mail language = %q", sent.messages[0].Language)
	}
	if !strings.Contains(sent.messages[0].Link, "/auth/verify#token=") {
		t.Fatalf("link = %q", sent.messages[0].Link)
	}
	// The database holds no clear-text token.
	raw := tokenFromLink(t, sent.messages[0].Link)
	var clear int64
	setupDBCount(t, &clear, raw)
	if clear != 0 {
		t.Fatal("clear-text token stored")
	}

	status, err := VerifyEmail(raw)
	if err != nil || status != "verified" {
		t.Fatalf("VerifyEmail = %q, %v", status, err)
	}
	// Single use: the same token never works twice.
	if _, err := VerifyEmail(raw); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token reuse err = %v", err)
	}
	if _, _, err := Login("MIXED.CASE@example.com", "secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("Login normalized: %v", err)
	}
}

func setupDBCount(t *testing.T, count *int64, rawToken string) {
	t.Helper()
	var rows []model.EmailToken
	if err := database.DB.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.TokenHash == rawToken {
			*count++
		}
	}
}

func TestPreHijackingPendingThenGoogle(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)

	// Attacker plants a pending registration for the victim.
	if err := Register("victim@example.com", "attacker-password", "en", "192.0.2.66"); err != nil {
		t.Fatal(err)
	}
	planted := tokenFromLink(t, sent.messages[0].Link)

	// The victim signs in with Google and gets a clean account.
	user, err := GoogleSignIn("g-victim", "victim@example.com", true)
	if err != nil {
		t.Fatalf("GoogleSignIn: %v", err)
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("google account must start verified")
	}
	// The planted password never works.
	if _, _, err := Login("victim@example.com", "attacker-password", "192.0.2.66"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("planted password login err = %v", err)
	}
	// The planted token sets no password on the Google account.
	status, err := VerifyEmail(planted)
	if err != nil || status != "already_registered" {
		t.Fatalf("VerifyEmail planted = %q, %v", status, err)
	}
	if _, _, err := Login("victim@example.com", "attacker-password", "192.0.2.66"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("planted password after verify err = %v", err)
	}
	var pending int64
	db.Model(&model.PendingRegistration{}).Count(&pending)
	if pending != 0 {
		t.Fatalf("pending rows = %d, want 0", pending)
	}
}

func TestLegacyUnverifiedClaimByGoogle(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)

	// Legacy account: unverified, local password possibly planted.
	userID := seedCoverageUser(t, db, "legacy@example.com", "")
	hash, err := hashPassword("planted-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		UserID: userID, Provider: "local", PasswordHash: hash,
	}).Error; err != nil {
		t.Fatal(err)
	}
	// Password login is gated before verification.
	if _, _, err := Login("legacy@example.com", "planted-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("legacy login err = %v", err)
	}
	// Public registration sends no mail for the existing row.
	sent := mailProviderOverride.(*captureSender)
	if err := Register("legacy@example.com", "new-password-123", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("legacy register sent %d mails", sent.count())
	}

	user, err := GoogleSignIn("g-legacy", "legacy@example.com", true)
	if err != nil {
		t.Fatalf("GoogleSignIn claim: %v", err)
	}
	if user.ID != userID {
		t.Fatal("claim must keep the account and its data")
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("claim must mark the email verified")
	}
	// The planted password retired with the claim.
	if _, _, err := Login("legacy@example.com", "planted-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("retired password login err = %v", err)
	}
	identities, err := ListIdentities(userID)
	if err != nil || len(identities) != 1 || identities[0].Provider != "google" || !identities[0].Verified {
		t.Fatalf("identities = %+v, %v", identities, err)
	}
}

func TestReconciliationBothDirections(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)

	// Email first, Google second: one account, both methods work.
	registerAndVerify(t, sent, "both@example.com", "secret-password")
	user, err := GoogleSignIn("g-both", "both@example.com", true)
	if err != nil {
		t.Fatalf("GoogleSignIn link: %v", err)
	}
	if _, _, err := Login("both@example.com", "secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("password login after link: %v", err)
	}
	identities, err := ListIdentities(user.ID)
	if err != nil || len(identities) != 2 {
		t.Fatalf("identities = %+v, %v", identities, err)
	}

	// Google first, password second from a fresh session.
	googleUser, err := GoogleSignIn("g-first", "first@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	// Public registration for the Google address sends no mail.
	before := sent.count()
	if err := Register("first@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != before {
		t.Fatal("register for google address sent mail")
	}
	// A stale session cannot set the first password.
	stale := nowFunc().Add(-time.Hour)
	if err := SetPassword(googleUser.ID, stale, "", "secret-password", ""); !errors.Is(err, ErrFreshSignInRequired) {
		t.Fatalf("stale set password err = %v", err)
	}
	if err := SetPassword(googleUser.ID, nowFunc(), "", "secret-password", ""); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if _, _, err := Login("first@example.com", "secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("login with set password: %v", err)
	}
}

func TestGoogleUnverifiedAndChangedEmail(t *testing.T) {
	setupCoverageDB(t)
	setMailEnv(t)

	if _, err := GoogleSignIn("g-x", "x@example.com", false); !errors.Is(err, ErrGoogleEmailUnverified) {
		t.Fatalf("unverified google err = %v", err)
	}
	user, err := GoogleSignIn("g-x", "x@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	// Subject wins: a changed Google email keeps the account.
	again, err := GoogleSignIn("g-x", "moved@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != user.ID || again.Email != "x@example.com" {
		t.Fatalf("changed email resolved to %+v", again)
	}
	// The new address never auto-links a second account: it is
	// free for its own registration.
	sent := mailProviderOverride.(*captureSender)
	if err := Register("moved@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 1 {
		t.Fatalf("moved register mails = %d", sent.count())
	}
}

func TestExplicitLinkGoogle(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "link@example.com", "secret-password")
	user, _, _, err := findUserByEmail(mustDB(t), "link@example.com")
	if err != nil {
		t.Fatal(err)
	}

	// Same address links directly.
	if err := LinkGoogle(user.ID, "g-link", "link@example.com", true, false); err != nil {
		t.Fatalf("LinkGoogle same address: %v", err)
	}
	// Idempotent for the owner.
	if err := LinkGoogle(user.ID, "g-link", "link@example.com", true, false); err != nil {
		t.Fatalf("LinkGoogle again: %v", err)
	}
	// A second Google identity for one account fails closed.
	if err := LinkGoogle(user.ID, "g-other", "link@example.com", true, true); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("second google err = %v", err)
	}

	// Another account cannot take the subject.
	registerAndVerify(t, sent, "second@example.com", "secret-password")
	second, _, _, _ := findUserByEmail(mustDB(t), "second@example.com")
	if err := LinkGoogle(second.ID, "g-link", "link@example.com", true, true); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("subject takeover err = %v", err)
	}
	// A different address needs confirmation, then links.
	if err := LinkGoogle(second.ID, "g-second", "elsewhere@example.com", true, false); !errors.Is(err, ErrLinkConfirmationRequired) {
		t.Fatalf("different address err = %v", err)
	}
	if err := LinkGoogle(second.ID, "g-second", "elsewhere@example.com", true, true); err != nil {
		t.Fatalf("confirmed different address: %v", err)
	}
	// An address owned by another account fails closed even
	// with confirmation.
	registerAndVerify(t, sent, "third@example.com", "secret-password")
	third, _, _, _ := findUserByEmail(mustDB(t), "third@example.com")
	if err := LinkGoogle(third.ID, "g-third", "second@example.com", true, true); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("owned address err = %v", err)
	}
	// Unverified Google email never links.
	if err := LinkGoogle(third.ID, "g-third", "third@example.com", false, true); !errors.Is(err, ErrGoogleEmailUnverified) {
		t.Fatalf("unverified link err = %v", err)
	}
}

func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	return database.DB
}

func TestAntiBombardmentCaps(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	base := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	setNow(t, base)

	if err := Register("cap@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	// Cooldown: resend and re-register send nothing.
	if err := ResendVerification("cap@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 1 {
		t.Fatalf("cooldown mails = %d, want 1", sent.count())
	}
	firstToken := tokenFromLink(t, sent.messages[0].Link)

	// Past the cooldown a resend sends and invalidates the
	// earlier token. One live link is the maximum.
	setNow(t, base.Add(16*time.Minute))
	if err := ResendVerification("cap@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 2 {
		t.Fatalf("resend mails = %d, want 2", sent.count())
	}
	if _, err := VerifyEmail(firstToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("invalidated token err = %v", err)
	}

	// Third mail inside 24 hours sends; the fourth does not.
	setNow(t, base.Add(32*time.Minute))
	if err := ResendVerification("cap@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	setNow(t, base.Add(48*time.Minute))
	if err := ResendVerification("cap@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 3 {
		t.Fatalf("per-address cap mails = %d, want 3", sent.count())
	}
	// Caps live in the ledger, so they survive a restart: a
	// fresh sender changes nothing.
	mailProviderOverride = &captureSender{}
	if err := ResendVerification("cap@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if mailProviderOverride.(*captureSender).count() != 0 {
		t.Fatal("cap reset across sender restart")
	}
	mailProviderOverride = sent

	// Per-IP cap: five sends an hour from one address.
	for i := 0; i < 6; i++ {
		email := "ip" + string(rune('a'+i)) + "@example.com"
		if err := Register(email, "secret-password", "en", "198.51.100.7"); err != nil {
			t.Fatal(err)
		}
	}
	if sent.count() != 3+5 {
		t.Fatalf("per-IP cap mails = %d, want 8", sent.count())
	}

	// Global cap: seed the ledger to the ceiling.
	for i := 0; i < mailGlobalDay; i++ {
		if err := db.Create(&model.EmailSendLedger{
			AddressKey: addressKey("seed" + string(rune(i)) + "@example.com"),
			Purpose:    "verify",
			ClientIP:   "203.0.113.1",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := Register("global@example.com", "secret-password", "en", "192.0.2.99"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 8 {
		t.Fatalf("global cap mails = %d, want 8", sent.count())
	}
}

func TestKillSwitchSuppressionAndProviderError(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)

	// Kill switch: generic answer, no mail, no pending row.
	t.Setenv("MAIL_KILL_SWITCH", "1")
	if err := Register("kill@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatal("kill switch sent mail")
	}
	var pending int64
	db.Model(&model.PendingRegistration{}).Count(&pending)
	if pending != 0 {
		t.Fatalf("kill switch pending rows = %d", pending)
	}
	t.Setenv("MAIL_KILL_SWITCH", "")

	// Suppressed address receives nothing.
	if err := SuppressAddress("suppressed@example.com", "complaint"); err != nil {
		t.Fatal(err)
	}
	if err := Register("suppressed@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatal("suppressed address received mail")
	}

	// Provider error: generic answer, no ledger send, dead token.
	sent.err = errors.New("provider down")
	if err := Register("down@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatalf("provider error must stay generic: %v", err)
	}
	var ledger int64
	db.Model(&model.EmailSendLedger{}).Count(&ledger)
	if ledger != 0 {
		t.Fatalf("ledger sends after provider error = %d", ledger)
	}
	var live int64
	db.Model(&model.EmailToken{}).Where("consumed_at IS NULL").Count(&live)
	if live != 0 {
		t.Fatalf("live tokens after provider error = %d", live)
	}
	sent.err = nil

	// Missing configuration fails loud.
	t.Setenv("MAIL_PROVIDER", "")
	if err := Register("loud@example.com", "secret-password", "en", "192.0.2.1"); !errors.Is(err, ErrMailNotConfigured) {
		t.Fatalf("missing config err = %v", err)
	}
	if err := RequestPasswordReset("loud@example.com", "192.0.2.1"); !errors.Is(err, ErrMailNotConfigured) {
		t.Fatalf("missing config reset err = %v", err)
	}
}

func TestEnumerationSafety(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "known@example.com", "secret-password")
	if _, err := GoogleSignIn("g-known", "googleonly@example.com", true); err != nil {
		t.Fatal(err)
	}
	if err := SuppressAddress("suppressed@example.com", "hard_bounce"); err != nil {
		t.Fatal(err)
	}

	// Registration, resend, and reset answer identically (nil
	// error here; the handler renders one generic body) for
	// new, pending, registered, Google-only, and suppressed
	// addresses.
	for _, email := range []string{
		"new@example.com", "known@example.com",
		"googleonly@example.com", "suppressed@example.com",
	} {
		if err := Register(email, "secret-password", "en", "192.0.2.5"); err != nil {
			t.Fatalf("Register %s: %v", email, err)
		}
		if err := ResendVerification(email, "192.0.2.5"); err != nil {
			t.Fatalf("Resend %s: %v", email, err)
		}
		if err := RequestPasswordReset(email, "192.0.2.5"); err != nil {
			t.Fatalf("Reset %s: %v", email, err)
		}
	}

	// Every login failure path runs exactly one hash comparison.
	for _, attempt := range []struct{ email, password string }{
		{"ghost@example.com", "secret-password"},
		{"googleonly@example.com", "secret-password"},
		{"known@example.com", "wrong-password"},
		{"not-an-email", "secret-password"},
	} {
		before := hashCompareCount.Load()
		if _, _, err := Login(attempt.email, attempt.password, "192.0.2.6"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login %s err = %v", attempt.email, err)
		}
		if got := hashCompareCount.Load() - before; got != 1 {
			t.Fatalf("Login %s ran %d hash comparisons, want 1", attempt.email, got)
		}
	}
}

func TestPasswordResetFlow(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "reset@example.com", "old-password-123")
	_, refresh, err := Login("reset@example.com", "old-password-123", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}

	// Google-only and unknown addresses receive no reset mail.
	if _, err := GoogleSignIn("g-reset", "googleonly@example.com", true); err != nil {
		t.Fatal(err)
	}
	before := sent.count()
	if err := RequestPasswordReset("googleonly@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := RequestPasswordReset("ghost@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != before {
		t.Fatal("reset mail sent to google-only or unknown address")
	}

	// The per-address cooldown covers verification and reset
	// combined, so the reset mail waits it out.
	setNow(t, nowFunc().Add(16*time.Minute))
	if err := RequestPasswordReset("reset@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != before+1 {
		t.Fatal("reset mail not sent")
	}
	resetToken := tokenFromLink(t, sent.messages[before].Link)
	if !strings.Contains(sent.messages[before].Link, "/auth/reset#token=") {
		t.Fatalf("reset link = %q", sent.messages[before].Link)
	}
	// A weak new password does not burn the token.
	if err := ConfirmPasswordReset(resetToken, "short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("weak reset password err = %v", err)
	}
	if err := ConfirmPasswordReset(resetToken, "new-password-123"); err != nil {
		t.Fatalf("ConfirmPasswordReset: %v", err)
	}
	// Single use, old password dead, new password works, and
	// every refresh token is revoked.
	if err := ConfirmPasswordReset(resetToken, "third-password-1"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reset token reuse err = %v", err)
	}
	if _, _, err := Login("reset@example.com", "old-password-123", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password err = %v", err)
	}
	if _, _, err := Login("reset@example.com", "new-password-123", "192.0.2.1"); err != nil {
		t.Fatalf("new password login: %v", err)
	}
	if _, _, err := RefreshTokens(refresh); err == nil {
		t.Fatal("refresh token survived reset")
	}
}

func TestTokenExpiry(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	base := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	setNow(t, base)

	if err := Register("expire@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	verifyToken := tokenFromLink(t, sent.messages[0].Link)
	setNow(t, base.Add(25*time.Hour))
	if _, err := VerifyEmail(verifyToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired verify token err = %v", err)
	}
	// The pending row outlives the token; resend past the
	// cooldown issues a fresh link.
	if err := ResendVerification("expire@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 2 {
		t.Fatalf("resend after expiry mails = %d", sent.count())
	}
	// Past seven days the pending row is gone and resend is a
	// generic no-op.
	setNow(t, base.Add(8*24*time.Hour))
	if err := ResendVerification("expire@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 2 {
		t.Fatalf("expired pending resend mails = %d", sent.count())
	}
}

func TestSetPasswordChangeRevokesOthers(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "change@example.com", "old-password-123")
	user, _, _, _ := findUserByEmail(mustDB(t), "change@example.com")
	_, keepRefresh, err := Login("change@example.com", "old-password-123", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	_, otherRefresh, err := Login("change@example.com", "old-password-123", "192.0.2.2")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetPassword(user.ID, nowFunc(), "wrong-password", "new-password-123", keepRefresh); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current err = %v", err)
	}
	if err := SetPassword(user.ID, nowFunc(), "old-password-123", "new-password-123", keepRefresh); err != nil {
		t.Fatalf("SetPassword change: %v", err)
	}
	if _, _, err := RefreshTokens(otherRefresh); err == nil {
		t.Fatal("other refresh token survived password change")
	}
	if _, _, err := RefreshTokens(keepRefresh); err != nil {
		t.Fatalf("current session must survive: %v", err)
	}
}

func TestLoginAttemptCap(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "capped@example.com", "secret-password")
	for i := 0; i < loginAttemptsPerPair; i++ {
		if _, _, err := Login("capped@example.com", "wrong-password", "192.0.2.7"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d err = %v", i, err)
		}
	}
	// Past the cap even the right password answers generically,
	// and no account lockout follows the victim to another IP.
	if _, _, err := Login("capped@example.com", "secret-password", "192.0.2.7"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("capped login err = %v", err)
	}
	if _, _, err := Login("capped@example.com", "secret-password", "192.0.2.8"); err != nil {
		t.Fatalf("login from another IP: %v", err)
	}
}

func TestMixedCaseDuplicatesFailClosed(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	seedCoverageUser(t, db, "Dup@Example.com", "")
	seedCoverageUser(t, db, "dup@example.com", "")

	if err := Register("dup@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatal("ambiguous address received mail")
	}
	if _, err := GoogleSignIn("g-dup", "dup@example.com", true); !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("ambiguous google err = %v", err)
	}
	if _, _, err := Login("dup@example.com", "secret-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("ambiguous login err = %v", err)
	}
}

func TestAuthRaces(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	// Parallel registrations leave one pending row, one mail.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = Register("race@example.com", "secret-password", "en", "192.0.2.1")
		}()
	}
	wg.Wait()
	var pending int64
	db.Model(&model.PendingRegistration{}).Where("email = ?", "race@example.com").Count(&pending)
	if pending != 1 {
		t.Fatalf("pending rows = %d, want 1", pending)
	}
	if sent.count() != 1 {
		t.Fatalf("race mails = %d, want 1", sent.count())
	}

	// Parallel verification taps create one user.
	verifyToken := tokenFromLink(t, sent.messages[0].Link)
	results := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := VerifyEmail(verifyToken)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("verify successes = %d, want 1", successes)
	}
	var users int64
	db.Model(&model.User{}).Where("lower(email) = ?", "race@example.com").Count(&users)
	if users != 1 {
		t.Fatalf("users = %d, want 1", users)
	}

	// Parallel Google sign-ins leave one user, one identity.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = GoogleSignIn("g-race", "grace@example.com", true)
		}()
	}
	wg.Wait()
	db.Model(&model.User{}).Where("lower(email) = ?", "grace@example.com").Count(&users)
	if users != 1 {
		t.Fatalf("google users = %d, want 1", users)
	}
	var identities int64
	db.Model(&model.Identity{}).
		Where("provider = ? AND provider_user_id = ?", "google", "g-race").
		Count(&identities)
	if identities != 1 {
		t.Fatalf("google identities = %d, want 1", identities)
	}
}

func TestUnregisterCoversAuthRows(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "bye-auth@example.com", "secret-password")
	user, _, _, _ := findUserByEmail(db, "bye-auth@example.com")
	if err := RequestPasswordReset("bye-auth@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	// A pending registration for the same address cannot exist
	// through the public flow; seed one to prove deletion.
	if err := db.Create(&model.PendingRegistration{
		Email: "bye-auth@example.com", PasswordHash: "x",
		Language: "en", ExpiresAt: nowFunc().Add(time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := Unregister(user.ID); err != nil {
		t.Fatalf("Unregister: %v", err)
	}
	var pending, tokens int64
	db.Model(&model.PendingRegistration{}).Count(&pending)
	db.Model(&model.EmailToken{}).Where("user_id = ?", user.ID).Count(&tokens)
	if pending != 0 || tokens != 0 {
		t.Fatalf("auth rows remain: pending=%d tokens=%d", pending, tokens)
	}
	// The ledger keeps only hashed addresses, so caps survive.
	var ledger int64
	db.Model(&model.EmailSendLedger{}).Count(&ledger)
	if ledger == 0 {
		t.Fatal("ledger must survive deletion")
	}
}

func TestLegacyClaimRetiresPasswordOnEveryGooglePath(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	hash, err := hashPassword("planted-password")
	if err != nil {
		t.Fatal(err)
	}

	// Subject already linked, account still unverified, local
	// password present: Google sign-in verifies and retires it.
	subjectUser := seedCoverageUser(t, db, "subject@example.com", "")
	for _, identity := range []model.Identity{
		{UserID: subjectUser, Provider: "local", PasswordHash: hash},
		{UserID: subjectUser, Provider: "google", ProviderUserID: "g-subject"},
	} {
		if err := db.Create(&identity).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := GoogleSignIn("g-subject", "subject@example.com", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Login("subject@example.com", "planted-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("subject path kept planted password: %v", err)
	}

	// Explicit link from an old session, same address: same rule.
	linkUser := seedCoverageUser(t, db, "linkclaim@example.com", "")
	if err := db.Create(&model.Identity{
		UserID: linkUser, Provider: "local", PasswordHash: hash,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := LinkGoogle(linkUser, "g-linkclaim", "linkclaim@example.com", true, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Login("linkclaim@example.com", "planted-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("link path kept planted password: %v", err)
	}
	identities, err := ListIdentities(linkUser)
	if err != nil || len(identities) != 1 || identities[0].Provider != "google" {
		t.Fatalf("identities = %+v, %v", identities, err)
	}
}
