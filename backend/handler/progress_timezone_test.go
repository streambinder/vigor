package handler

import (
	"net/http"
	"testing"
)

// Cycle 019, R8: GET /progress/weekly-target reads the X-Timezone header.
// Empty means UTC (current behavior); an invalid value is a 400.
func TestWeeklyTargetTimezoneHeader(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "tz@example.com", "")
	auth := authHeader(t, db, userID)

	// no header: UTC fallback, 200
	status, body := doReq(t, app, http.MethodGet, "/progress/weekly-target", nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// valid timezone: 200
	withTZ := map[string]string{
		"Authorization": auth["Authorization"],
		"X-Timezone":    "Europe/Rome",
	}
	status, body = doReq(t, app, http.MethodGet, "/progress/weekly-target", nil, withTZ)
	expectStatus(t, status, http.StatusOK, body)

	// invalid timezone: 400
	withBadTZ := map[string]string{
		"Authorization": auth["Authorization"],
		"X-Timezone":    "Invalid/Timezone",
	}
	status, body = doReq(t, app, http.MethodGet, "/progress/weekly-target", nil, withBadTZ)
	expectStatus(t, status, http.StatusBadRequest, body)
}
