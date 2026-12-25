package service

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func seedLedger(t *testing.T, db *gorm.DB, email, ip string, at time.Time, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		if err := db.Create(&model.EmailSendLedger{
			ID: uuid.New(), AddressKey: addressKey(email),
			Purpose: "verify", ClientIP: ip, CreatedAt: at,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// Cap branches seeded directly in the ledger: per-address day,
// per-IP day, and the global cap with its hourly log throttle.
func TestMailCapBranchesSeeded(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	now := time.Now()
	setNow(t, now)

	// Three sends to the address today, past the cooldown.
	seedLedger(t, db, "capped@example.com", "192.0.2.1", now.Add(-time.Hour), 3)
	if err := Register("capped@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("address day cap sent %d", sent.count())
	}

	// Twenty sends from the IP today, none in the last hour.
	seedLedger(t, db, "other@example.com", "192.0.2.9", now.Add(-2*time.Hour), 20)
	if err := Register("fresh@example.com", "secret-password", "en", "192.0.2.9"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("IP day cap sent %d", sent.count())
	}

	// Global cap: 100 sends today across addresses. A second
	// request inside the hour takes the throttled-log branch.
	seedLedger(t, db, "bulk@example.com", "192.0.2.10", now.Add(-2*time.Hour), 80)
	for i := 0; i < 2; i++ {
		if err := Register("global@example.com", "secret-password", "en", "192.0.2.11"); err != nil {
			t.Fatal(err)
		}
	}
	if sent.count() != 0 {
		t.Fatalf("global cap sent %d", sent.count())
	}
}

// A duplicate registration after the cooldown replaces the
// pending password; only the newest link verifies.
func TestDuplicateRegistrationReplacesPending(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	now := time.Now()
	setNow(t, now)

	if err := Register("dup@example.com", "first-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	setNow(t, now.Add(16*time.Minute))
	if err := Register("dup@example.com", "second-password", "it", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 2 {
		t.Fatalf("sent %d, want 2", sent.count())
	}
	// The first link is dead; the second verifies.
	if _, err := VerifyEmail(tokenFromLink(t, sent.messages[0].Link)); err == nil {
		t.Fatal("superseded link verified")
	}
	status, err := VerifyEmail(tokenFromLink(t, sent.messages[1].Link))
	if err != nil || status != "verified" {
		t.Fatalf("verify = %q, %v", status, err)
	}
	if _, _, err := Login("dup@example.com", "second-password", "192.0.2.1"); err != nil {
		t.Fatalf("login with replaced password: %v", err)
	}
	if _, _, err := Login("dup@example.com", "first-password", "192.0.2.1"); err == nil {
		t.Fatal("replaced password still logs in")
	}
}

// The account appears between registration and verification:
// the planted password never arms.
func TestVerifyAlreadyRegistered(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)

	if err := Register("raced@example.com", "planted-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	seedCoverageUser(t, db, "raced@example.com", "")
	status, err := VerifyEmail(tokenFromLink(t, sent.messages[0].Link))
	if err != nil || status != "already_registered" {
		t.Fatalf("verify = %q, %v", status, err)
	}
	var pending int64
	db.Model(&model.PendingRegistration{}).Count(&pending)
	if pending != 0 {
		t.Fatalf("pending rows = %d", pending)
	}
	if _, _, err := Login("raced@example.com", "planted-password", "192.0.2.1"); err == nil {
		t.Fatal("planted password logs in")
	}
}

// Reset sends nothing for Google-only and unverified accounts.
func TestResetNoMailClasses(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)

	if _, err := GoogleSignIn("g-reset", "googleonly@example.com", true); err != nil {
		t.Fatal(err)
	}
	if err := RequestPasswordReset("googleonly@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	legacyID := seedCoverageUser(t, db, "legacy@example.com", "")
	hash, err := hashPassword("secret-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: legacyID, Provider: "local", PasswordHash: hash,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := RequestPasswordReset("legacy@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("reset sent %d mails", sent.count())
	}
}

// Explicit linking branches: idempotent owner, one Google per
// account, different address owned by another account.
func TestLinkGoogleBranches(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)

	owner, err := GoogleSignIn("g-owner", "owner@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	// Idempotent for the owner.
	if err := LinkGoogle(owner.ID, "g-owner", "owner@example.com", true, false); err != nil {
		t.Fatalf("idempotent link: %v", err)
	}
	// A second Google identity for the same account conflicts.
	if err := LinkGoogle(owner.ID, "g-second", "owner@example.com", true, false); err == nil {
		t.Fatal("second Google identity linked")
	}
	// Different address owned by another account conflicts
	// even with confirmation.
	otherID := seedCoverageUser(t, db, "other@example.com", "")
	if err := LinkGoogle(otherID, "g-third", "owner@example.com", true, true); err == nil {
		t.Fatal("link to owned address succeeded")
	}
}

// Kill switch and missing configuration answer every mail
// entry point the same way.
func TestMailKillSwitchAndMissingConfigAllEntries(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	t.Setenv("MAIL_KILL_SWITCH", "1")
	for _, call := range []func() error{
		func() error { return Register("a@example.com", "secret-password", "en", "192.0.2.1") },
		func() error { return ResendVerification("a@example.com", "192.0.2.1") },
		func() error { return RequestPasswordReset("a@example.com", "192.0.2.1") },
	} {
		if err := call(); err != nil {
			t.Fatalf("kill switch err = %v", err)
		}
	}
	if sent.count() != 0 {
		t.Fatalf("kill switch sent %d", sent.count())
	}

	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("MAIL_PROVIDER", "")
	for _, call := range []func() error{
		func() error { return ResendVerification("a@example.com", "192.0.2.1") },
		func() error { return RequestPasswordReset("a@example.com", "192.0.2.1") },
	} {
		if err := call(); err == nil {
			t.Fatal("missing config accepted")
		}
	}
}

// Token rows that point nowhere fail as invalid links.
func TestOrphanTokenRows(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	seedToken := func(purpose, raw string, pendingID, userID *uuid.UUID) {
		t.Helper()
		digest := sha256.Sum256([]byte(raw))
		sum := hex.EncodeToString(digest[:])
		if err := db.Create(&model.EmailToken{
			ID: uuid.New(), Purpose: purpose, TokenHash: sum,
			AddressKey: "key", PendingID: pendingID, UserID: userID,
			ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	seedToken("verify", "orphan-verify", nil, nil)
	if _, err := VerifyEmail("orphan-verify"); err == nil {
		t.Fatal("orphan verify token accepted")
	}
	missingPending := uuid.New()
	seedToken("verify", "missing-pending", &missingPending, nil)
	if _, err := VerifyEmail("missing-pending"); err == nil {
		t.Fatal("missing pending accepted")
	}
	seedToken("reset", "orphan-reset", nil, nil)
	if err := ConfirmPasswordReset("orphan-reset", "secret-password"); err == nil {
		t.Fatal("orphan reset token accepted")
	}
	missingUser := uuid.New()
	seedToken("reset", "missing-user", nil, &missingUser)
	if err := ConfirmPasswordReset("missing-user", "secret-password"); err == nil {
		t.Fatal("missing user reset accepted")
	}
}

// Suppression upserts: the second complaint updates the reason.
func TestSuppressAddressUpsert(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	if err := SuppressAddress("bounce@example.com", "hard_bounce"); err != nil {
		t.Fatal(err)
	}
	if err := SuppressAddress("Bounce@Example.com", "complaint"); err != nil {
		t.Fatal(err)
	}
	var rows []model.EmailSuppression
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Reason != "complaint" {
		t.Fatalf("suppressions = %+v", rows)
	}
}

// Subject wins over a changed Google email, and the identity
// verified stamp backfills on sign-in.
func TestGoogleSubjectWinsChangedEmail(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	userID := seedCoverageUser(t, db, "original@example.com", "")
	if err := db.Exec(
		`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		userID.String(),
	).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: userID,
		Provider: "google", ProviderUserID: "g-moved",
	}).Error; err != nil {
		t.Fatal(err)
	}
	user, err := GoogleSignIn("g-moved", "moved@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != userID || user.Email != "original@example.com" {
		t.Fatalf("user = %+v", user)
	}
	var identity model.Identity
	if err := db.Where("provider_user_id = ?", "g-moved").
		First(&identity).Error; err != nil {
		t.Fatal(err)
	}
	if identity.EmailVerifiedAt == nil {
		t.Fatal("identity verified stamp not backfilled")
	}
}

// Mixed-case duplicate rows fail closed on every entry point.
func TestMixedCaseAmbiguousAllEntries(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	seedCoverageUser(t, db, "Mixed@Example.com", "")
	seedCoverageUser(t, db, "mixed@example.COM", "")

	if err := Register("mixed@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := RequestPasswordReset("mixed@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("ambiguous sent %d", sent.count())
	}
	if _, _, err := Login("mixed@example.com", "secret-password", "192.0.2.1"); err == nil {
		t.Fatal("ambiguous login succeeded")
	}
	otherID := seedCoverageUser(t, db, "linker@example.com", "")
	if err := LinkGoogle(otherID, "g-amb", "mixed@example.com", true, true); err == nil {
		t.Fatal("ambiguous link succeeded")
	}
}

// A weak new password does not consume the reset token.
func TestResetWeakPasswordKeepsToken(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "weak@example.com", "secret-password")
	// Past the combined mail cooldown.
	now := time.Now().Add(16 * time.Minute)
	setNow(t, now)
	if err := RequestPasswordReset("weak@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 2 {
		t.Fatalf("sent %d, want 2", sent.count())
	}
	token := tokenFromLink(t, sent.messages[1].Link)
	if err := ConfirmPasswordReset(token, "short"); err == nil {
		t.Fatal("weak reset password accepted")
	}
	if err := ConfirmPasswordReset(token, "new-secret-password"); err != nil {
		t.Fatalf("reset after weak attempt: %v", err)
	}
}

// Address hashing falls back to the JWT secret when no mail
// hash key is configured, so login caps still key by address.
func TestAddressKeyFallbackAndUniqueHelper(t *testing.T) {
	t.Setenv("MAIL_HASH_KEY", "")
	t.Setenv("JWT_SECRET", "test-secret")
	if addressKey("a@example.com") == addressKey("b@example.com") {
		t.Fatal("address keys collide")
	}
	if addressKey("a@example.com") != addressKey("a@example.com") {
		t.Fatal("address key unstable")
	}
	if isUniqueViolation(nil) {
		t.Fatal("nil is a unique violation")
	}
}

// Idempotent link backfills the identity verified stamp.
func TestLinkGoogleIdempotentBackfill(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	userID := seedCoverageUser(t, db, "backfill@example.com", "")
	if err := db.Create(&model.Identity{
		ID: uuid.New(), UserID: userID,
		Provider: "google", ProviderUserID: "g-backfill",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := LinkGoogle(userID, "g-backfill", "backfill@example.com", true, false); err != nil {
		t.Fatal(err)
	}
	var identity model.Identity
	if err := db.Where("provider_user_id = ?", "g-backfill").
		First(&identity).Error; err != nil {
		t.Fatal(err)
	}
	if identity.EmailVerifiedAt == nil {
		t.Fatal("verified stamp not backfilled")
	}
}

// Database failures propagate as errors. They never collapse
// into the generic mail answer or a successful sign-in.
func TestEmailAuthDatabaseErrorsPropagate(t *testing.T) {
	drop := func(t *testing.T, table string) {
		t.Helper()
		db := setupCoverageDB(t)
		setMailEnv(t)
		if err := db.Exec("DROP TABLE " + table).Error; err != nil {
			t.Fatal(err)
		}
	}

	t.Run("register without users", func(t *testing.T) {
		drop(t, "users")
		if err := Register("a@example.com", "secret-password", "en", "192.0.2.1"); err == nil {
			t.Fatal("register succeeded without users table")
		}
	})
	t.Run("register without suppressions", func(t *testing.T) {
		drop(t, "email_suppressions")
		if err := Register("a@example.com", "secret-password", "en", "192.0.2.1"); err == nil {
			t.Fatal("register succeeded without suppressions table")
		}
	})
	t.Run("resend without pending", func(t *testing.T) {
		drop(t, "pending_registrations")
		if err := ResendVerification("a@example.com", "192.0.2.1"); err == nil {
			t.Fatal("resend succeeded without pending table")
		}
	})
	t.Run("verify without tokens", func(t *testing.T) {
		drop(t, "email_tokens")
		if _, err := VerifyEmail("some-token"); err == nil {
			t.Fatal("verify succeeded without tokens table")
		}
	})
	t.Run("reset confirm without tokens", func(t *testing.T) {
		drop(t, "email_tokens")
		if err := ConfirmPasswordReset("some-token", "secret-password"); err == nil {
			t.Fatal("reset succeeded without tokens table")
		}
	})
	t.Run("login without attempts", func(t *testing.T) {
		drop(t, "auth_attempts")
		if _, _, err := Login("a@example.com", "secret-password", "192.0.2.1"); err == nil {
			t.Fatal("login succeeded without attempts table")
		}
	})
	t.Run("identities without table", func(t *testing.T) {
		drop(t, "identities")
		if _, err := ListIdentities(uuid.New()); err == nil {
			t.Fatal("listing succeeded without identities table")
		}
	})
	t.Run("suppress without table", func(t *testing.T) {
		drop(t, "email_suppressions")
		if err := SuppressAddress("a@example.com", "complaint"); err == nil {
			t.Fatal("suppress succeeded without table")
		}
	})
	t.Run("google without identities", func(t *testing.T) {
		drop(t, "identities")
		if _, err := GoogleSignIn("g-x", "a@example.com", true); err == nil {
			t.Fatal("google sign-in succeeded without identities table")
		}
	})
	t.Run("reset request without users", func(t *testing.T) {
		drop(t, "users")
		if err := RequestPasswordReset("a@example.com", "192.0.2.1"); err == nil {
			t.Fatal("reset request succeeded without users table")
		}
	})
	t.Run("set password without identities", func(t *testing.T) {
		db := setupCoverageDB(t)
		setMailEnv(t)
		userID := seedCoverageUser(t, db, "setter@example.com", "")
		if err := db.Exec("DROP TABLE identities").Error; err != nil {
			t.Fatal(err)
		}
		if err := SetPassword(userID, time.Now(), "", "secret-password", ""); err == nil {
			t.Fatal("set password succeeded without identities table")
		}
	})
	t.Run("link google without identities", func(t *testing.T) {
		db := setupCoverageDB(t)
		setMailEnv(t)
		userID := seedCoverageUser(t, db, "linker@example.com", "")
		if err := db.Exec("DROP TABLE identities").Error; err != nil {
			t.Fatal(err)
		}
		if err := LinkGoogle(userID, "g-x", "linker@example.com", true, false); err == nil {
			t.Fatal("link succeeded without identities table")
		}
	})
}
