package handler

import (
	"net/http"
	"strings"
	"testing"
)

const registrationsDisabledBody = `{"error":"registrations are disabled"}`

func expectRegistrationsDisabled(t *testing.T, status int, body []byte) {
	t.Helper()
	expectStatus(t, status, http.StatusForbidden, body)
	if strings.TrimSpace(string(body)) != registrationsDisabledBody {
		t.Fatalf("body = %s, want %s", body, registrationsDisabledBody)
	}
}

func TestRegisterRouteRegistrationsGateCombinations(t *testing.T) {
	app := Init()
	setupHandlerDB(t)

	// Closed registrations, open mail surface: the uniform
	// 403 for a new address, a registered address, and
	// invalid input alike.
	t.Setenv("REGISTRATIONS_ENABLED", "false")
	status, body := doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"email_auth_enabled":true`) ||
		!strings.Contains(string(body), `"registrations_enabled":false`) {
		t.Fatalf("config body = %s", body)
	}
	for _, payload := range []string{
		`{"email":"new@example.com","password":"secret-password"}`,
		`{"email":"member@example.com","password":"secret-password"}`,
		`{"email":"not-an-address","password":"x"}`,
	} {
		status, body = doReq(t, app, http.MethodPost, "/register",
			[]byte(payload), nil)
		expectRegistrationsDisabled(t, status, body)
	}

	// Closed registrations, closed mail surface: the
	// registrations answer still wins on the register route,
	// while the rest of the email surface keeps its 404.
	clearMailEnv(t)
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectRegistrationsDisabled(t, status, body)
	status, body = doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"email_auth_enabled":false`) ||
		!strings.Contains(string(body), `"registrations_enabled":false`) {
		t.Fatalf("config body = %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"member@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusNotFound, body)

	// Open registrations, closed mail surface: the current
	// mail gate 404 stands.
	t.Setenv("REGISTRATIONS_ENABLED", "true")
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"registrations_enabled":true`) {
		t.Fatalf("config body = %s", body)
	}
}

func TestGoogleRouteRegistrationsGate(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)

	identity := googleIdentity{
		subject: "g-member", email: "member@example.com", verified: true,
	}
	previous := validateGoogleToken
	validateGoogleToken = func(string) (googleIdentity, error) {
		return identity, nil
	}
	t.Cleanup(func() { validateGoogleToken = previous })

	// Open registrations create the account.
	t.Setenv("REGISTRATIONS_ENABLED", "true")
	status, body := doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusOK, body)

	// An existing account without a Google identity, for the
	// auto-link path.
	linkedID := seedHandlerUser(t, db, "linked@example.com", "")
	if err := db.Exec(
		`UPDATE users SET email_verified_at = CURRENT_TIMESTAMP WHERE id = ?`,
		linkedID.String()).Error; err != nil {
		t.Fatal(err)
	}

	t.Setenv("REGISTRATIONS_ENABLED", "false")

	// The existing identity signs in as before.
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "access_token") {
		t.Fatalf("existing sign-in body: %s", body)
	}

	// A fully new Google account answers the uniform 403.
	identity = googleIdentity{
		subject: "g-new", email: "new@example.com", verified: true,
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectRegistrationsDisabled(t, status, body)

	// A verified address matching an existing account
	// auto-links and signs in.
	identity = googleIdentity{
		subject: "g-linked", email: "linked@example.com", verified: true,
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "access_token") {
		t.Fatalf("auto-link sign-in body: %s", body)
	}
}
