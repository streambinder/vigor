package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The per-gym prompt rides the gym DTOs (cycle 022, R1): stored on
// create, editable and deletable on update, rejected over the cap.
func TestGymPromptRoutes(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "gym-prompt@example.com", "")
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodPost, "/gym",
		[]byte(`{"name":"Home","equipment":["dumbbell"],"prompt":"start on the treadmill"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "start on the treadmill") {
		t.Fatalf("create body = %s, want the stored prompt", body)
	}

	overCap := strings.Repeat("a", 501)
	status, body = doReq(t, app, http.MethodPost, "/gym",
		[]byte(`{"name":"Over","equipment":[],"prompt":"`+overCap+`"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)

	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment, prompt) VALUES (?, ?, 'Office', '{dumbbell}', 'old prompt')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatalf("seed gym: %v", err)
	}
	gymPath := "/gym/" + gymID.String()
	status, body = doReq(t, app, http.MethodPut, gymPath,
		[]byte(`{"prompt":"only chest and back"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "only chest and back") {
		t.Fatalf("update body = %s, want the new prompt", body)
	}
	status, body = doReq(t, app, http.MethodPut, gymPath,
		[]byte(`{"prompt":""}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	if strings.Contains(string(body), "only chest and back") {
		t.Fatalf("clear body = %s, want the prompt deleted", body)
	}
	status, body = doReq(t, app, http.MethodPut, gymPath,
		[]byte(`{"prompt":"`+overCap+`"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
}
