package handler

import (
	"net/http"
	"strings"
	"testing"
)

func TestMuscleFeedbackRoutes(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "muscle-feedback@example.com", "")
	auth := withTZ(authHeader(t, db, userID), "UTC")
	trainingID := seedHandlerTraining(t, db, userID, false)
	doneID := seedHandlerTraining(t, db, userID, true)

	// Invalid challenge keys/values and joint-pain groups are 400s
	// on both completion and feedback update.
	for _, body := range []string{
		`{"muscleChallenge":{"quads":0}}`,
		`{"muscleChallenge":{"chest":3}}`,
		`{"muscleChallenge":{"chest":-1}}`,
		`{"jointPainMuscles":["quads"]}`,
	} {
		status, response := doReq(t, app, http.MethodPost,
			"/training/complete/"+trainingID.String(), []byte(body), auth)
		expectStatus(t, status, http.StatusBadRequest, response)
		if !strings.Contains(string(response), "invalid muscle feedback") {
			t.Fatalf("complete invalid body = %s", response)
		}
		status, response = doReq(t, app, http.MethodPut,
			"/training/feedback/"+doneID.String(), []byte(body), auth)
		expectStatus(t, status, http.StatusBadRequest, response)
		if !strings.Contains(string(response), "invalid muscle feedback") {
			t.Fatalf("feedback invalid body = %s", response)
		}
	}

	// Valid completion stores deviations only and deduplicates
	// joint pain; the feedback read exposes both fields.
	status, body := doReq(t, app, http.MethodPost,
		"/training/complete/"+trainingID.String(),
		[]byte(`{"quality":true,"muscleChallenge":{"chest":0,"back":1,"legs":2},"jointPainMuscles":["legs","chest","legs"]}`),
		auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet,
		"/training/feedback/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	for _, want := range []string{`"muscleChallenge":{"chest":0,"legs":2}`, `"jointPainMuscles":["chest","legs"]`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("feedback body %s misses %s", body, want)
		}
	}
	if strings.Contains(string(body), `"back":1`) {
		t.Fatalf("neutral challenge stored: %s", body)
	}

	// A feedback update without the fields leaves them untouched;
	// empty values clear them.
	status, body = doReq(t, app, http.MethodPut,
		"/training/feedback/"+trainingID.String(), []byte(`{"message":"note"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet,
		"/training/feedback/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"muscleChallenge":{"chest":0,"legs":2}`) {
		t.Fatalf("nil feedback update cleared challenge: %s", body)
	}
	status, body = doReq(t, app, http.MethodPut,
		"/training/feedback/"+trainingID.String(),
		[]byte(`{"muscleChallenge":{},"jointPainMuscles":[]}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet,
		"/training/feedback/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	if strings.Contains(string(body), `"chest":0`) || strings.Contains(string(body), `"jointPainMuscles":["chest"`) {
		t.Fatalf("empty feedback update did not clear muscle feedback: %s", body)
	}

	// Still-sore validation and persistence on generation. A
	// fresh user keeps the generation off the proficiency rows
	// the completion above recorded in the sqlite harness.
	genUserID := seedHandlerUser(t, db, "muscle-feedback-gen@example.com", "")
	auth = withTZ(authHeader(t, db, genUserID), "UTC")
	status, body = doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30,"stillSoreMuscles":["quads"]}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	if !strings.Contains(string(body), "invalid still-sore muscles") {
		t.Fatalf("invalid still-sore body = %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30,"stillSoreMuscles":["legs","chest","legs"]}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"still_sore_muscles":["chest","legs"]`) {
		t.Fatalf("generated training body misses persisted still-sore muscles: %s", body)
	}
}
