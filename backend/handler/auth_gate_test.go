package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// gatedRoutes is the whole email surface the derived mail
// state closes.
var gatedRoutes = []struct {
	method string
	path   string
}{
	{http.MethodPost, "/register"},
	{http.MethodPost, "/login"},
	{http.MethodPost, "/auth/email/resend"},
	{http.MethodPost, "/auth/email/verify"},
	{http.MethodPost, "/auth/password/reset"},
	{http.MethodPost, "/auth/password/reset/confirm"},
	{http.MethodGet, "/auth/identities"},
	{http.MethodPost, "/auth/password"},
	{http.MethodPost, "/auth/google/link"},
}

// clearMailEnv removes every mandatory mail variable, leaving
// only FRONTEND_URL, which exists for other features.
func clearMailEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"MAIL_PROVIDER", "MAIL_API_KEY", "MAIL_FROM",
		"MAIL_REPLY_TO", "MAIL_WEBHOOK_SECRET", "MAIL_HASH_KEY",
	} {
		t.Setenv(name, "")
	}
}

func expectSurfaceClosed(t *testing.T, app *fiber.App) {
	t.Helper()
	for _, route := range gatedRoutes {
		status, body := doReq(t, app, route.method, route.path,
			[]byte(`{"email":"user@example.com","password":"secret-password"}`), nil)
		expectStatus(t, status, http.StatusNotFound, body)
	}
	status, body := doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"email_auth_enabled":false`) {
		t.Fatalf("config body = %s", body)
	}
}

func TestEmailSurfaceClosedWithoutMailConfig(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	// The harness installs a complete configuration; clear it
	// the way a fresh deploy before mail configuration does.
	// FRONTEND_URL stays, as on the real instance.
	clearMailEnv(t)
	expectSurfaceClosed(t, app)

	// Google sign-in, session refresh, and status stay outside
	// the gate. The webhook cannot verify signatures without
	// configuration and fails loud, as before.
	status, body := doReq(t, app, http.MethodPost, "/auth/google", []byte(`{}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/refresh",
		[]byte(`{"refresh_token":"missing"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	status, body = doReq(t, app, http.MethodGet, "/status", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/email/webhook",
		[]byte(`{"type":"email.complained"}`), nil)
	expectStatus(t, status, http.StatusInternalServerError, body)
}

func TestEmailSurfaceClosedOnPartialMailConfig(t *testing.T) {
	app := Init()

	// Partial and invalid configurations close the surface the
	// same way absent configuration does.
	cases := map[string]map[string]string{
		"provider only": {"MAIL_API_KEY": ""},
		"unsupported":   {"MAIL_PROVIDER": "unsupported"},
		"invalid from":  {"MAIL_FROM": "not-an-address"},
		"short hash":    {"MAIL_HASH_KEY": "short"},
		"no frontend":   {"FRONTEND_URL": ""},
	}
	for name, env := range cases {
		// Restore the complete harness configuration, then
		// break one class. setupHandlerDB re-installs it.
		setupHandlerDB(t)
		for key, value := range env {
			t.Setenv(key, value)
		}
		status, body := doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
		expectStatus(t, status, http.StatusOK, body)
		if !strings.Contains(string(body), `"email_auth_enabled":false`) {
			t.Fatalf("%s config body = %s", name, body)
		}
		status, body = doReq(t, app, http.MethodPost, "/register",
			[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
		expectStatus(t, status, http.StatusNotFound, body)
		status, body = doReq(t, app, http.MethodPost, "/login",
			[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
		expectStatus(t, status, http.StatusNotFound, body)
		// Google sign-in never breaks on mail configuration.
		status, body = doReq(t, app, http.MethodPost, "/auth/google", []byte(`{}`), nil)
		expectStatus(t, status, http.StatusBadRequest, body)
	}
}

func TestEmailSurfaceOpenWithCompleteMailConfig(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	// The harness configuration is complete and the kill
	// switch is on: the surface is open, mail routes answer
	// generically, and nothing reaches the network. The kill
	// switch does not close the surface.
	status, body := doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"email_auth_enabled":true`) {
		t.Fatalf("config body = %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	// Password login answers credentials, not the gate.
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	// Authenticated email routes ask for a session, not 404.
	status, body = doReq(t, app, http.MethodGet, "/auth/identities", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}

func TestInvalidKillSwitchKeepsSurfaceOpenAndFailsLoud(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	t.Setenv("MAIL_KILL_SWITCH", "maybe")

	// The kill switch is not part of the enabled state.
	status, body := doReq(t, app, http.MethodGet, "/auth/config", nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"email_auth_enabled":true`) {
		t.Fatalf("config body = %s", body)
	}
	// Mail-sending routes fail loud and send nothing.
	status, body = doReq(t, app, http.MethodPost, "/register",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusInternalServerError, body)
	// Password login and Google sign-in keep working.
	status, body = doReq(t, app, http.MethodPost, "/login",
		[]byte(`{"email":"new@example.com","password":"secret-password"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	status, body = doReq(t, app, http.MethodPost, "/auth/google", []byte(`{}`), nil)
	expectStatus(t, status, http.StatusBadRequest, body)
}
