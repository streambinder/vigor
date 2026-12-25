package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/model"
)

// Error and edge classes of the email flows: invalid input
// fails loud, unknown state stays generic.
func TestEmailAuthInvalidInputs(t *testing.T) {
	setupCoverageDB(t)
	setMailEnv(t)

	invalidEmails := []string{
		"", "no-at-sign", "@example.com", "a@", "a@example",
		"a b@example.com", ".a@example.com", "a.@example.com",
		"a..b@example.com", "a@-example.com", "a@example-.com",
		"a@example.c", "a@example.123", "a@exam_ple.com",
		"a@@example.com", strings.Repeat("a", 65) + "@example.com",
		"a@" + strings.Repeat("b", 64) + ".com",
	}
	for _, email := range invalidEmails {
		if err := Register(email, "secret-password", "en", "192.0.2.1"); !errors.Is(err, ErrInvalidEmail) {
			t.Fatalf("Register %q err = %v", email, err)
		}
	}
	if err := Register("ok@example.com", "short", "en", "192.0.2.1"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("short password err = %v", err)
	}
	if err := Register("ok@example.com", strings.Repeat("x", 129), "en", "192.0.2.1"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("long password err = %v", err)
	}
	// Password equal to the email name, padded to policy length
	// by the name itself.
	if err := Register("longlocalpart@example.com", "LongLocalPart", "en", "192.0.2.1"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("email-name password err = %v", err)
	}
	if err := ResendVerification("not-an-email", "192.0.2.1"); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("resend invalid err = %v", err)
	}
	if err := RequestPasswordReset("not-an-email", "192.0.2.1"); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("reset invalid err = %v", err)
	}
	if _, err := VerifyEmail("garbage-token"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("verify garbage err = %v", err)
	}
	if err := ConfirmPasswordReset("garbage-token", "secret-password"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reset garbage err = %v", err)
	}
	// Token validity answers before password policy, so a
	// garbage token learns nothing about the policy.
	if err := ConfirmPasswordReset("garbage-token", "short"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reset short err = %v", err)
	}
	if _, _, err := Login("not-an-email", "secret-password", "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login invalid email err = %v", err)
	}
	if err := SuppressAddress("not-an-email", "complaint"); err != nil {
		t.Fatalf("suppress invalid err = %v", err)
	}
	if _, err := GoogleSignIn("", "ok@example.com", true); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("google empty subject err = %v", err)
	}
	if _, err := GoogleSignIn("g-x", "not-an-email", true); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("google invalid email err = %v", err)
	}
	if err := LinkGoogle(uuid.New(), "", "ok@example.com", true, false); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("link empty subject err = %v", err)
	}
	if err := LinkGoogle(uuid.New(), "g-x", "ok@example.com", false, false); !errors.Is(err, ErrGoogleEmailUnverified) {
		t.Fatalf("link unverified err = %v", err)
	}
	if err := LinkGoogle(uuid.New(), "g-x", "ok@example.com", true, false); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("link unknown user err = %v", err)
	}
}

func TestSetPasswordErrorClasses(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	registerAndVerify(t, sent, "setter@example.com", "secret-password")
	user, found, _, err := findUserByEmail(db, "setter@example.com")
	if err != nil || !found {
		t.Fatalf("find user: %v %v", found, err)
	}

	// Change with the wrong current password.
	if err := SetPassword(user.ID, time.Now(), "wrong-password", "new-secret-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current err = %v", err)
	}
	// Change to an invalid new password.
	if err := SetPassword(user.ID, time.Now(), "secret-password", "short", ""); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("invalid new err = %v", err)
	}
	// Unknown user.
	if err := SetPassword(uuid.New(), time.Now(), "", "new-secret-password", ""); err == nil {
		t.Fatal("unknown user set password succeeded")
	}

	// First password from a Google-only account needs a fresh
	// sign-in; a stale one is refused, a fresh one works.
	googleUser, err := GoogleSignIn("g-setter", "googleonly@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-time.Hour)
	if err := SetPassword(googleUser.ID, stale, "", "new-secret-password", ""); !errors.Is(err, ErrFreshSignInRequired) {
		t.Fatalf("stale fresh err = %v", err)
	}
	if err := SetPassword(googleUser.ID, time.Time{}, "", "new-secret-password", ""); !errors.Is(err, ErrFreshSignInRequired) {
		t.Fatalf("zero fresh err = %v", err)
	}
	if err := SetPassword(googleUser.ID, time.Now(), "", "new-secret-password", ""); err != nil {
		t.Fatalf("fresh set: %v", err)
	}
	if _, _, err := Login("googleonly@example.com", "new-secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("login after set: %v", err)
	}
	identities, err := ListIdentities(googleUser.ID)
	if err != nil || len(identities) != 2 {
		t.Fatalf("identities = %+v, %v", identities, err)
	}
}

func TestVerifyArgon2idMalformedHashes(t *testing.T) {
	malformed := []string{
		"$argon2id$",
		"$argon2id$v=99$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2$c2FsdA$a2V5",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=0,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=999999999,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=99,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$!!",
		"$argon2id$v=19$m=19456,t=2,p=1$$a2V5",
		"not-a-hash",
		"$2a$broken-bcrypt",
	}
	for _, stored := range malformed {
		if ok, _ := verifyPassword(stored, "secret-password"); ok {
			t.Fatalf("malformed hash verified: %q", stored)
		}
	}
}

func TestPendingExpiryAndResendUnknown(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)

	// Resend for an unknown address: generic, no mail.
	if err := ResendVerification("ghost@example.com", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 0 {
		t.Fatalf("resend unknown sent %d", sent.count())
	}

	// Expired pending registration: resend sends nothing and
	// the row is cleaned on the next registration attempt.
	if err := Register("stale@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 1 {
		t.Fatalf("register sent %d", sent.count())
	}
	if err := db.Model(&model.PendingRegistration{}).
		Where("email = ?", "stale@example.com").
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := ResendVerification("stale@example.com", "192.0.2.2"); err != nil {
		t.Fatal(err)
	}
	if sent.count() != 1 {
		t.Fatalf("resend expired sent %d", sent.count())
	}
}
