package service

import (
	"errors"
	"testing"
	"time"

	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

func TestRegistrationsEnabledParsing(t *testing.T) {
	cases := []struct {
		value   string
		enabled bool
		invalid bool
	}{
		{"", true, false},
		{"true", true, false},
		{"TRUE", true, false},
		{" true ", true, false},
		{"1", true, false},
		{"yes", true, false},
		{"Yes", true, false},
		{"false", false, false},
		{"FALSE", false, false},
		{" false ", false, false},
		{"0", false, false},
		{"no", false, false},
		{"No", false, false},
		{"maybe", false, true},
		{"enabled", false, true},
		{"2", false, true},
	}
	for _, tc := range cases {
		t.Setenv("REGISTRATIONS_ENABLED", tc.value)
		if got := RegistrationsEnabled(); got != tc.enabled {
			t.Fatalf("value %q enabled = %v, want %v", tc.value, got, tc.enabled)
		}
		if got := RegistrationsEnvInvalid(); got != tc.invalid {
			t.Fatalf("value %q invalid = %v, want %v", tc.value, got, tc.invalid)
		}
	}
}

func TestRegisterClosedUniformAndExistingLogin(t *testing.T) {
	db := setupCoverageDB(t)
	sent := setMailEnv(t)
	t.Setenv("REGISTRATIONS_ENABLED", "true")
	registerAndVerify(t, sent, "member@example.com", "secret-password")
	mails := sent.count()

	t.Setenv("REGISTRATIONS_ENABLED", "false")
	for _, email := range []string{
		"new@example.com",
		"member@example.com",
		"not-an-address",
	} {
		err := Register(email, "secret-password", "en", "192.0.2.1")
		if !errors.Is(err, ErrRegistrationsDisabled) {
			t.Fatalf("Register %q err = %v", email, err)
		}
	}
	if sent.count() != mails {
		t.Fatalf("closed register sent %d mails, want 0", sent.count()-mails)
	}
	var pending int64
	db.Model(&model.PendingRegistration{}).Count(&pending)
	if pending != 0 {
		t.Fatalf("pending rows = %d, want 0", pending)
	}
	// The registered user signs in as before.
	if _, _, err := Login("member@example.com", "secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("Login while closed: %v", err)
	}
}

func TestPendingVerificationWhileClosed(t *testing.T) {
	setupCoverageDB(t)
	sent := setMailEnv(t)
	t.Setenv("REGISTRATIONS_ENABLED", "true")
	if err := Register("pending@example.com", "secret-password", "en", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}

	// The closure is prospective: the pending registration
	// resends and verifies, then signs in.
	t.Setenv("REGISTRATIONS_ENABLED", "false")
	setNow(t, time.Now().Add(16*time.Minute))
	if err := ResendVerification("pending@example.com", "192.0.2.1"); err != nil {
		t.Fatalf("ResendVerification while closed: %v", err)
	}
	if sent.count() != 2 {
		t.Fatalf("mails = %d, want 2", sent.count())
	}
	status, err := VerifyEmail(tokenFromLink(t, sent.messages[1].Link))
	if err != nil || status != "verified" {
		t.Fatalf("VerifyEmail while closed = %q, %v", status, err)
	}
	if _, _, err := Login("pending@example.com", "secret-password", "192.0.2.1"); err != nil {
		t.Fatalf("Login after pending verification: %v", err)
	}
}

func countRows(t *testing.T, db *gorm.DB, modelValue any) int64 {
	t.Helper()
	var count int64
	if err := db.Model(modelValue).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestGoogleSignInClosedNewAgainstExisting(t *testing.T) {
	db := setupCoverageDB(t)
	setMailEnv(t)
	t.Setenv("REGISTRATIONS_ENABLED", "true")

	member, err := GoogleSignIn("g-member", "member@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	// An existing account without a Google identity, verified
	// by mail, for the auto-link path.
	existingID := seedCoverageUser(t, db, "linked@example.com", "")
	markVerified(t, db, existingID)
	users := countRows(t, db, &model.User{})
	identities := countRows(t, db, &model.Identity{})

	t.Setenv("REGISTRATIONS_ENABLED", "false")

	// A fully new Google account is refused and writes nothing.
	if _, err := GoogleSignIn("g-new", "new@example.com", true); !errors.Is(err, ErrRegistrationsDisabled) {
		t.Fatalf("new GoogleSignIn err = %v", err)
	}
	if got := countRows(t, db, &model.User{}); got != users {
		t.Fatalf("users = %d, want %d", got, users)
	}
	if got := countRows(t, db, &model.Identity{}); got != identities {
		t.Fatalf("identities = %d, want %d", got, identities)
	}
	// An unverified address keeps its current refusal.
	if _, err := GoogleSignIn("g-unverified", "other@example.com", false); !errors.Is(err, ErrGoogleEmailUnverified) {
		t.Fatalf("unverified GoogleSignIn err = %v", err)
	}

	// The existing identity signs in as before.
	again, err := GoogleSignIn("g-member", "member@example.com", true)
	if err != nil {
		t.Fatalf("existing GoogleSignIn while closed: %v", err)
	}
	if again.ID != member.ID {
		t.Fatalf("existing sign-in user = %s, want %s", again.ID, member.ID)
	}

	// A verified address matching an existing account
	// auto-links and signs in.
	linked, err := GoogleSignIn("g-linked", "linked@example.com", true)
	if err != nil {
		t.Fatalf("auto-link GoogleSignIn while closed: %v", err)
	}
	if linked.ID != existingID {
		t.Fatalf("auto-link user = %s, want %s", linked.ID, existingID)
	}
	if got := countRows(t, db, &model.Identity{}); got != identities+1 {
		t.Fatalf("identities after auto-link = %d, want %d", got, identities+1)
	}
}
