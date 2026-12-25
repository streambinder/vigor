package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/streambinder/vigor/model"
)

// Google sign-in and explicit linking routes, driven through a
// fake token validator: no network, every outcome class.
func TestGoogleSignInAndLinkRoutes(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)

	identity := googleIdentity{
		subject: "g-1", email: "person@example.com", verified: true,
	}
	previous := validateGoogleToken
	validateGoogleToken = func(string) (googleIdentity, error) {
		return identity, nil
	}
	t.Cleanup(func() { validateGoogleToken = previous })

	// Sign-in creates the verified account.
	status, body := doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "access_token") {
		t.Fatalf("sign-in body: %s", body)
	}

	// Unverified Google email never signs in.
	identity.verified = false
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	identity.verified = true

	// A second account links the same subject: conflict, the
	// subject belongs to the first account.
	otherID := seedHandlerUser(t, db, "other@example.com", "")
	headers := authHeader(t, db, otherID)
	status, body = doReq(t, app, http.MethodPost, "/auth/google/link",
		[]byte(`{"id_token":"fake"}`), headers)
	expectStatus(t, status, http.StatusConflict, body)

	// Different unowned address needs confirmation first, and
	// the answer names the address the user just proved.
	identity = googleIdentity{
		subject: "g-2", email: "elsewhere@example.com", verified: true,
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google/link",
		[]byte(`{"id_token":"fake"}`), headers)
	expectStatus(t, status, http.StatusConflict, body)
	if !strings.Contains(string(body), "confirmation_required") ||
		!strings.Contains(string(body), "elsewhere@example.com") {
		t.Fatalf("confirmation body: %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google/link",
		[]byte(`{"id_token":"fake","confirm_different":true}`), headers)
	expectStatus(t, status, http.StatusOK, body)
	var linked int64
	db.Model(&model.Identity{}).
		Where("user_id = ? AND provider = ?", otherID, "google").
		Count(&linked)
	if linked != 1 {
		t.Fatalf("linked identities = %d", linked)
	}

	// Missing token and invalid token classes.
	status, body = doReq(t, app, http.MethodPost, "/auth/google/link",
		[]byte(`{}`), headers)
	expectStatus(t, status, http.StatusBadRequest, body)
	validateGoogleToken = func(string) (googleIdentity, error) {
		return googleIdentity{}, errGoogleInvalidToken
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
	validateGoogleToken = func(string) (googleIdentity, error) {
		return googleIdentity{}, errGoogleNotConfigured
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google",
		[]byte(`{"id_token":"fake"}`), nil)
	expectStatus(t, status, http.StatusInternalServerError, body)
	validateGoogleToken = func(string) (googleIdentity, error) {
		return googleIdentity{}, errGoogleUpstream
	}
	status, body = doReq(t, app, http.MethodPost, "/auth/google/link",
		[]byte(`{"id_token":"fake"}`), headers)
	expectStatus(t, status, http.StatusInternalServerError, body)
}
