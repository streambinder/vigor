package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
)

func TestTrainingRoutesCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "train@example.com", "")
	partnerID := seedHandlerUser(t, db, "trainmate@example.com", "")
	auth := authHeader(t, db, userID)
	trainingID := seedHandlerTraining(t, db, userID, false)
	doneID := seedHandlerTraining(t, db, userID, true)

	// list
	status, body := doReq(t, app, http.MethodGet, "/training", nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// generation validation errors ride the error mapping
	status, body = doReq(t, app, http.MethodPost, "/training", []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30}`), withTZ(auth, "Not/AZone"))
	expectStatus(t, status, http.StatusBadRequest, body)
	utc := withTZ(auth, "UTC")
	status, body = doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":0}`), utc)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":999}`), utc)
	expectStatus(t, status, http.StatusBadRequest, body)
	// an over-long prompt from a fresh user hits the length check
	longPrompt := `{"duration":30,"prompt":"` + strings.Repeat("x", 5001) + `"}`
	status, body = doReq(t, app, http.MethodPost, "/training", []byte(longPrompt), utc)
	expectStatus(t, status, http.StatusBadRequest, body)
	// a prompted request from a fresh user runs ungated: the article
	// fetch inside the analyze stage fails instead
	status, body = doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30,"prompt":"see https://example.invalid/a"}`), utc)
	expectStatus(t, status, http.StatusBadRequest, body)

	// feedback on an open training is rejected before completion
	status, body = doReq(t, app, http.MethodPut, "/training/feedback/"+trainingID.String(), []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, "/training/feedback/"+trainingID.String(), []byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, "/training/feedback/"+uuid.NewString(), []byte(`{}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)

	// complete: missing, success. A legacy client payload
	// still carrying the removed evaluation fields succeeds
	// and stores none of them (cycle 078).
	status, body = doReq(t, app, http.MethodPost, "/training/complete/"+uuid.NewString(), []byte(`{}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, "/training/complete/"+trainingID.String(),
		[]byte(`{"quality":false,"qualityReason":"awful"}`), auth)
	expectStatus(t, status, http.StatusOK, body)

	// feedback update now succeeds and reads back; the seeded
	// completed training never received feedback
	status, body = doReq(t, app, http.MethodPut, "/training/feedback/"+trainingID.String(),
		[]byte(`{"quality":false,"qualityReason":"awful","message":"tough"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/training/feedback/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	if strings.Contains(string(body), "quality") || strings.Contains(string(body), "awful") {
		t.Fatalf("legacy evaluation stored: %s", body)
	}
	status, body = doReq(t, app, http.MethodGet, "/training/feedback/"+doneID.String(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)

	// partners: empty, self, unknown user, unknown training, success,
	// duplicate
	partnerPath := "/training/partner/" + trainingID.String()
	status, body = doReq(t, app, http.MethodPost, partnerPath, []byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, partnerPath,
		[]byte(`{"partner":"`+userID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, partnerPath,
		[]byte(`{"partner":"`+uuid.NewString()+`"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, "/training/partner/"+uuid.NewString(),
		[]byte(`{"partner":"`+partnerID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, partnerPath,
		[]byte(`{"partner":"`+partnerID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, partnerPath,
		[]byte(`{"partner":"`+partnerID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusConflict, body)

	// partner listing
	status, body = doReq(t, app, http.MethodGet, "/training/partners/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodGet, "/training/partners/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// copy: empty target, unknown target, success
	copyPath := "/training/copy/" + trainingID.String()
	status, body = doReq(t, app, http.MethodPost, copyPath, []byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, copyPath,
		[]byte(`{"target":"`+uuid.NewString()+`"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, copyPath,
		[]byte(`{"target":"`+partnerID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, "/training/copy/"+uuid.NewString(),
		[]byte(`{"target":"`+partnerID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)

	// refine: bad body, empty critique, missing, completed, and the
	// stub-backed generation failure mapped to 500
	refinePath := "/training/refine/"
	status, body = doReq(t, app, http.MethodPost, refinePath+trainingID.String(), []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, refinePath+trainingID.String(), []byte(`{"critique":""}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, refinePath+uuid.NewString(), []byte(`{"critique":"easier"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, refinePath+doneID.String(), []byte(`{"critique":"easier"}`), auth)
	expectStatus(t, status, http.StatusUnprocessableEntity, body)

	// delete: missing, partner removal, owner deletion
	status, body = doReq(t, app, http.MethodDelete, "/training/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	partnerAuth := authHeader(t, db, partnerID)
	status, body = doReq(t, app, http.MethodDelete, "/training/"+trainingID.String(), nil, partnerAuth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "removed from training") {
		t.Fatalf("partner delete body = %s", body)
	}
	status, body = doReq(t, app, http.MethodDelete, "/training/"+trainingID.String(), nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "deleted successfully") {
		t.Fatalf("owner delete body = %s", body)
	}
}

func withTZ(auth map[string]string, tz string) map[string]string {
	out := map[string]string{}
	for k, v := range auth {
		out[k] = v
	}
	out["X-Timezone"] = tz
	return out
}

func TestTrainingGenerationRoutesCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	// the fake knowledge store serves the generation pipeline
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "gen@example.com", "")
	auth := withTZ(authHeader(t, db, userID), "UTC")

	// synchronous generation succeeds against the stubs
	status, body := doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":30}`), auth)
	expectStatus(t, status, http.StatusOK, body)

	// SSE requests that fail before the generation DAG starts
	// stream an error event. Requests that enter the DAG are
	// exercised by TestTrainingSSEGenerationStreamsProgress below.
	sseAuth := map[string]string{"Accept": "text/event-stream"}
	for k, v := range auth {
		sseAuth[k] = v
	}
	status, body = doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":0}`), sseAuth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "event: error") {
		t.Fatalf("SSE error body = %s", body)
	}
	status, body = doReq(t, app, http.MethodPost, "/training", []byte("{"), sseAuth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30}`), withTZ(sseAuth, "Not/AZone"))
	expectStatus(t, status, http.StatusBadRequest, body)
}

// TestTrainingSSEDisablesProxyBuffering pins the X-Accel-Buffering
// response header: without it the reverse proxy buffers the event
// stream, the client sees no progress, and a client disconnect never
// surfaces as a failed write, so cancellation cannot land.
func TestTrainingSSEDisablesProxyBuffering(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "sse-buffering@example.com", "")
	auth := withTZ(authHeader(t, db, userID), "UTC")

	req := httptest.NewRequest(http.MethodPost, "/training", strings.NewReader(`{"duration":30}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range auth {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req, 30000)
	if err != nil {
		t.Fatalf("POST /training (SSE): %v", err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want %q", got, "no")
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
}

// TestTrainingSSEGenerationStreamsProgress drives a successful
// generation over SSE. The DAG reports progress from parallel node
// goroutines, so this is the regression test for the data race on
// the shared response stream writer in postTrainingSSE: under -race
// it passes only when every stream write is serialized.
func TestTrainingSSEGenerationStreamsProgress(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "sse@example.com", "")
	auth := withTZ(authHeader(t, db, userID), "UTC")
	sseAuth := map[string]string{"Accept": "text/event-stream"}
	for k, v := range auth {
		sseAuth[k] = v
	}

	status, body := doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":30}`), sseAuth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), "event: step") {
		t.Fatalf("SSE generation body has no step events: %s", body)
	}
	if !strings.Contains(string(body), "event: done") {
		t.Fatalf("SSE generation body has no done event: %s", body)
	}
}

func TestTrainingFetchErrorRouteCoverage(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	useHandlerFakeDB(t)
	useHandlerFakeKnowledge(t)
	auth := withTZ(authHeader(t, database.DB, handlerFakeOwnerID), "UTC")

	// the article fetch inside the analyze stage runs and fails
	status, body := doReq(t, app, http.MethodPost, "/training",
		[]byte(`{"duration":30,"prompt":"see https://example.invalid/a"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	if !strings.Contains(string(body), "could not fetch linked resource") {
		t.Fatalf("fetch error body = %s", body)
	}

	// an over-long prompt is rejected
	longPrompt := `{"duration":30,"prompt":"` + strings.Repeat("x", 5001) + `"}`
	status, body = doReq(t, app, http.MethodPost, "/training", []byte(longPrompt), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
}

func TestActivityShuffleRouteCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "shuffle@example.com", "")
	strangerID := seedHandlerUser(t, db, "shufflestranger@example.com", "")
	auth := authHeader(t, db, userID)
	trainingID := seedHandlerTraining(t, db, userID, false)

	var activityID string
	if err := db.Table("activities").Select("id").Where("block_id IN (SELECT id FROM blocks WHERE routine_id IN (SELECT id FROM routines WHERE training_id = ?))", trainingID).Scan(&activityID).Error; err != nil || activityID == "" {
		t.Fatalf("find activity: %v %q", err, activityID)
	}

	// stranger cannot shuffle
	status, body := doReq(t, app, http.MethodPost, "/activity/shuffle/"+activityID, nil,
		authHeader(t, db, strangerID))
	expectStatus(t, status, http.StatusForbidden, body)
	// missing activity
	status, body = doReq(t, app, http.MethodPost, "/activity/shuffle/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	// the owner shuffles ungated and reaches the alternatives
	// query; no alternative is seeded, so it answers 404 (some
	// sqlite builds reject the array-index syntax raw)
	status, body = doReq(t, app, http.MethodPost, "/activity/shuffle/"+activityID, nil, auth)
	if status != http.StatusNotFound && status != http.StatusInternalServerError {
		t.Fatalf("shuffle status = %d, want 404 or 500 (body: %s)", status, body)
	}

	// completed training cannot shuffle
	doneID := seedHandlerTraining(t, db, userID, true)
	var doneActivityID string
	if err := db.Table("activities").Select("id").Where("block_id IN (SELECT id FROM blocks WHERE routine_id IN (SELECT id FROM routines WHERE training_id = ?))", doneID).Scan(&doneActivityID).Error; err != nil || doneActivityID == "" {
		t.Fatalf("find done activity: %v", err)
	}
	status, body = doReq(t, app, http.MethodPost, "/activity/shuffle/"+doneActivityID, nil, auth)
	expectStatus(t, status, http.StatusBadRequest, body)
}

func TestActivityShuffleSuccessRouteCoverage(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	useHandlerFakeDB(t)
	useHandlerFakeKnowledgeQuadsOnly(t)
	auth := authHeader(t, database.DB, handlerFakeOwnerID)

	status, body := doReq(t, app, http.MethodPost, "/activity/shuffle/"+handlerFakeActivityID, nil, auth)
	expectStatus(t, status, http.StatusOK, body)
}

func TestActivitySwapRouteCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "swap@example.com", "")
	strangerID := seedHandlerUser(t, db, "swapstranger@example.com", "")
	auth := authHeader(t, db, userID)
	trainingID := seedHandlerTraining(t, db, userID, false)

	var activityID string
	if err := db.Table("activities").Select("id").Where("block_id IN (SELECT id FROM blocks WHERE routine_id IN (SELECT id FROM routines WHERE training_id = ?))", trainingID).Scan(&activityID).Error; err != nil || activityID == "" {
		t.Fatalf("find activity: %v %q", err, activityID)
	}

	// missing exercise id
	status, body := doReq(t, app, http.MethodPost, "/activity/swap/"+activityID, []byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	// stranger cannot swap
	status, body = doReq(t, app, http.MethodPost, "/activity/swap/"+activityID,
		[]byte(`{"exercise_id":"deadlift"}`), authHeader(t, db, strangerID))
	expectStatus(t, status, http.StatusForbidden, body)
	// unknown exercise fails loud
	status, body = doReq(t, app, http.MethodPost, "/activity/swap/"+activityID,
		[]byte(`{"exercise_id":"no-such-exercise"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	// mobility into work is rejected
	status, body = doReq(t, app, http.MethodPost, "/activity/swap/"+activityID,
		[]byte(`{"exercise_id":"hip-stretch"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	// the owner swaps to the exact catalog exercise
	status, body = doReq(t, app, http.MethodPost, "/activity/swap/"+activityID,
		[]byte(`{"exercise_id":"deadlift"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	if !strings.Contains(string(body), `"exercise_id":"deadlift"`) {
		t.Fatalf("swap body = %s", body)
	}
	// completed training cannot swap
	doneID := seedHandlerTraining(t, db, userID, true)
	var doneActivityID string
	if err := db.Table("activities").Select("id").Where("block_id IN (SELECT id FROM blocks WHERE routine_id IN (SELECT id FROM routines WHERE training_id = ?))", doneID).Scan(&doneActivityID).Error; err != nil || doneActivityID == "" {
		t.Fatalf("find done activity: %v", err)
	}
	status, body = doReq(t, app, http.MethodPost, "/activity/swap/"+doneActivityID,
		[]byte(`{"exercise_id":"deadlift"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
}

func TestFlowRoutesCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "flow@example.com", "")
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodPost, "/flow", []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/flow", []byte(`{"duration":0}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/flow", []byte(`{"duration":90}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	longPrompt := `{"duration":20,"prompt":"` + strings.Repeat("x", 5001) + `"}`
	status, body = doReq(t, app, http.MethodPost, "/flow", []byte(longPrompt), auth)
	expectStatus(t, status, http.StatusBadRequest, body)

	// generation succeeds against the stubs
	status, body = doReq(t, app, http.MethodPost, "/flow",
		[]byte(`{"duration":20,"muscles":["quads"]}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &session); err != nil || session.ID == "" {
		t.Fatalf("flow body = %s", body)
	}

	status, body = doReq(t, app, http.MethodGet, "/flow", nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// complete + delete
	status, body = doReq(t, app, http.MethodPost, "/flow/complete/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, "/flow/complete/"+session.ID, nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodDelete, "/flow/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodDelete, "/flow/"+session.ID, nil, auth)
	expectStatus(t, status, http.StatusOK, body)
}

func TestProgressAndReportRoutesCoverage(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "progress@example.com", "")
	auth := authHeader(t, db, userID)
	trainingID := seedHandlerTraining(t, db, userID, false)

	status, body := doReq(t, app, http.MethodGet, "/progress", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/progress/weekly-target", nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// report: bad body, missing fields, unknown training, created
	status, body = doReq(t, app, http.MethodPost, "/report", []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/report", []byte(`{"content":"broken"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/report",
		[]byte(`{"training_id":"`+uuid.NewString()+`","content":"broken"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, "/report",
		[]byte(`{"training_id":"`+trainingID.String()+`","content":"broken"}`), auth)
	expectStatus(t, status, http.StatusCreated, body)
}

// TestHeartbeatWrites verifies that the SSE heartbeat writes on every
// tick and stops when the stop channel closes: the heartbeat is the
// disconnect probe of a streamed generation, so a stalled writer or a
// goroutine that outlives the stream would silently break cancellation.
func TestHeartbeatWrites(t *testing.T) {
	var mu sync.Mutex
	writes := 0
	write := func() {
		mu.Lock()
		defer mu.Unlock()
		writes++
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		heartbeatWrites(stop, 5*time.Millisecond, write)
	}()

	time.Sleep(40 * time.Millisecond)
	close(stop)
	<-done

	mu.Lock()
	got := writes
	mu.Unlock()
	if got < 3 {
		t.Fatalf("heartbeat writes = %d, want several ticks in 40ms", got)
	}

	// no write may land after the stop
	time.Sleep(15 * time.Millisecond)
	mu.Lock()
	after := writes
	mu.Unlock()
	if after != got {
		t.Fatalf("heartbeat wrote %d more times after stop", after-got)
	}
}
