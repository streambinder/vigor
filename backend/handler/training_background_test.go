package handler

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/streambinder/vigor/service"
	"gorm.io/gorm"
)

// The background-generation tests drive POST /training over a real TCP
// listener instead of app.Test: a disconnect is a closed connection,
// and app.Test cannot produce one. Generations carry the STUBSLOW
// prompt marker, so every chat completion the generation makes sleeps
// 500 ms in the stub and the generation stays open long enough to
// close the stream mid-generation deterministically. The marker also
// needs a fully calibrated user, or the calibration gate rejects the
// prompt before any LLM call happens.

type sseEvent struct {
	event string
	data  string
}

// startTestListener serves app on a loopback listener and returns its
// base URL. The app keeps serving until the test ends.
func startTestListener(t *testing.T, app *fiber.App) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() {
		_ = app.Shutdown()
		_ = ln.Close()
	})
	return "http://" + ln.Addr().String()
}

// streamSSEEvents parses the SSE stream on body into a channel of
// events. Comment lines (heartbeats) and blank lines are skipped.
func streamSSEEvents(t *testing.T, body io.ReadCloser) <-chan sseEvent {
	t.Helper()
	ch := make(chan sseEvent)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(body)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		var event string
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				event = strings.TrimSpace(strings.TrimPrefix(line, "event: "))
			case strings.HasPrefix(line, "data: "):
				ch <- sseEvent{event: event, data: strings.TrimSpace(strings.TrimPrefix(line, "data: "))}
				event = ""
			}
		}
	}()
	return ch
}

// waitForSSEEvent returns the data of the next event of the given
// type, or fails the test on timeout or on stream end.
func waitForSSEEvent(t *testing.T, ch <-chan sseEvent, want string, timeout time.Duration) string {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				t.Fatalf("SSE stream ended before event %q", want)
			}
			if evt.event == want {
				return evt.data
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for SSE event %q", want)
		}
	}
}

// waitForStepEvent returns when a step event with one of the given
// step names arrives, or fails the test on timeout or stream end.
// It exists because the first step event is not enough to prove the
// DAG started: DERIVE_PARAMS fires in derivePromptParams, before the
// retry loop, and a cancel landing before the loop's first attempt
// returns at the top-of-loop check (service/training.go) without
// persisting a trajectory. Waiting for a layer-0 DAG step puts the
// cancel mid-DAG, where the abort persists the cancelled trajectory.
func waitForStepEvent(t *testing.T, ch <-chan sseEvent, want []string, timeout time.Duration) {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				t.Fatalf("SSE stream ended before step %v", want)
			}
			if evt.event == "step" {
				for _, name := range want {
					if strings.Contains(evt.data, `"`+name+`"`) {
						return
					}
				}
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for step %v", want)
		}
	}
}

// postSSE starts a streamed training generation over TCP and returns
// the live response; the caller owns resp.Body.
func postSSE(t *testing.T, base string, headers map[string]string, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/training", strings.NewReader(body))
	if err != nil {
		t.Fatalf("new SSE request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /training (SSE): %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("POST /training (SSE) status = %d, want 200", resp.StatusCode)
	}
	return resp
}

// postJSON posts to base+path with the given headers and returns the
// status code and body.
func postJSON(t *testing.T, base, path string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

// waitForTraining polls until a training exists for the user and
// returns its ID.
func waitForTraining(t *testing.T, db *gorm.DB, userID uuid.UUID, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ids []string
		if err := db.Table("trainings").Where("user_id = ?", userID.String()).Pluck("id", &ids).Error; err != nil {
			t.Fatalf("poll trainings: %v", err)
		}
		if len(ids) > 0 {
			return ids[0]
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the training to be persisted")
	return ""
}

// waitForCancelledTrajectory polls until a trajectory with a
// generation_cancelled error exists.
func waitForCancelledTrajectory(t *testing.T, db *gorm.DB, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var count int64
		if err := db.Table("trajectories").Where("error = ?", "generation cancelled").Count(&count).Error; err != nil {
			t.Fatalf("poll trajectories: %v", err)
		}
		if count > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	var rows []struct {
		ID    string
		Error *string
	}
	if err := db.Table("trajectories").Select("id, error").Scan(&rows).Error; err != nil {
		t.Fatalf("dump trajectories: %v", err)
	}
	for _, row := range rows {
		errText := "<null>"
		if row.Error != nil {
			errText = *row.Error
		}
		t.Logf("trajectory %s error=%q", row.ID, errText)
	}
	t.Fatal("timed out waiting for a generation_cancelled trajectory")
}

// countTrainings returns how many trainings the user has.
func countTrainings(t *testing.T, db *gorm.DB, userID uuid.UUID) int64 {
	t.Helper()
	var count int64
	if err := db.Table("trainings").Where("user_id = ?", userID.String()).Count(&count).Error; err != nil {
		t.Fatalf("count trainings: %v", err)
	}
	return count
}

// countCancelledTrajectories returns how many trajectories failed
// with a generation_cancelled error.
func countCancelledTrajectories(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Table("trajectories").Where("error = ?", "generation cancelled").Count(&count).Error; err != nil {
		t.Fatalf("count trajectories: %v", err)
	}
	return count
}

// setupBackgroundTest builds the app, DB and a calibrated user for
// the background-generation tests and returns the base URL. The user
// is calibrated by seeding proficiencies (two distinct trainings per
// catalog muscle), so a prompted generation passes the calibration
// gate; see seedHandlerCalibration for why created_at stays NULL.
func setupBackgroundTest(t *testing.T, email string) (*fiber.App, *gorm.DB, uuid.UUID, string, map[string]string) {
	t.Helper()
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, email, "")
	seedHandlerCalibration(t, db, userID)
	base := startTestListener(t, app)
	auth := withTZ(authHeader(t, db, userID), "UTC")
	return app, db, userID, base, auth
}

// seedHandlerCalibration marks the user as fully calibrated against
// the fake knowledge muscle catalog (two distinct trainings per
// catalog muscle), so a prompted generation passes the calibration
// gate instead of being rejected before any LLM call. created_at
// stays NULL on purpose: GetProficiencies scans MAX(created_at)
// into time.Time, and on sqlite the aggregate column carries no
// declared type, so any non-NULL value surfaces a driver scan error
// (see TestProficiencyCoverage); a NULL max scans as the zero time
// and the decay just floors at the minimum retention.
func seedHandlerCalibration(t *testing.T, db *gorm.DB, userID uuid.UUID) {
	t.Helper()
	for _, muscle := range []string{"quads", "glutes", "chest", "back", "core", "shoulders", "arms"} {
		for i := 0; i < service.CalibrationThreshold; i++ {
			if err := db.Exec(`INSERT INTO proficiencies (user_id, training_id, muscle, value, created_at)
				VALUES (?, ?, ?, ?, NULL)`,
				userID.String(), uuid.NewString(), muscle, 10).Error; err != nil {
				t.Fatalf("seed proficiency: %v", err)
			}
		}
	}
}

// TestTrainingDisconnectDoesNotCancelGeneration is SC-001/SC-004: a
// generation is running, the client goes away mid-generation, and
// the generation still completes and persists the training instead
// of being cancelled.
func TestTrainingDisconnectDoesNotCancelGeneration(t *testing.T) {
	_, db, userID, base, auth := setupBackgroundTest(t, "disconnect@example.com")

	resp := postSSE(t, base, auth, `{"duration":30,"prompt":"STUBSLOW"}`)
	events := streamSSEEvents(t, resp.Body)
	// the first step event proves the generation started (and is
	// registered) before the disconnect
	waitForSSEEvent(t, events, "step", 10*time.Second)
	// the app goes to the background: the connection drops
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("close SSE stream: %v", err)
	}

	// the generation completes detached
	trainingID := waitForTraining(t, db, userID, 20*time.Second)
	if trainingID == "" {
		t.Fatal("no training persisted after disconnect")
	}
	if got := countCancelledTrajectories(t, db); got != 0 {
		t.Fatalf("cancelled trajectories = %d, want 0", got)
	}
}

// TestTrainingSecondPostReturns409AndCancelAborts is SC-002/SC-003/
// SC-006: a second POST while one generation runs is refused with
// 409, the explicit cancel endpoint aborts the in-flight
// generation, and cancelling with nothing in flight is idempotent.
func TestTrainingSecondPostReturns409AndCancelAborts(t *testing.T) {
	app, db, userID, base, auth := setupBackgroundTest(t, "409cancel@example.com")

	resp := postSSE(t, base, auth, `{"duration":30,"prompt":"STUBSLOW"}`)
	defer resp.Body.Close()
	events := streamSSEEvents(t, resp.Body)
	// wait for a DAG layer-0 step, not just any step: DERIVE_PARAMS
	// fires before the DAG, and a cancel before the retry loop
	// would not persist a trajectory (see waitForStepEvent)
	waitForStepEvent(t, events, []string{"ANALYZE_RECOVERY", "REVIEW_HISTORY", "CHECK_CONSTRAINTS"}, 10*time.Second)

	// a second POST for the same user while one is in flight
	sseAuth := map[string]string{"Accept": "text/event-stream"}
	for k, v := range auth {
		sseAuth[k] = v
	}
	status, body := doReq(t, app, http.MethodPost, "/training", []byte(`{"duration":30}`), sseAuth)
	expectStatus(t, status, http.StatusConflict, body)
	if !strings.Contains(string(body), "generation_in_progress") {
		t.Fatalf("409 body = %s, want generation_in_progress", body)
	}

	// explicit cancel aborts the in-flight generation
	status, _ = postJSON(t, base, "/training/cancel", auth)
	if status != http.StatusOK {
		t.Fatalf("POST /training/cancel status = %d, want 200", status)
	}
	data := waitForSSEEvent(t, events, "error", 10*time.Second)
	if !strings.Contains(data, `"code":"cancelled"`) {
		t.Fatalf("cancel error event = %s, want code cancelled", data)
	}
	waitForCancelledTrajectory(t, db, 10*time.Second)
	if got := countTrainings(t, db, userID); got != 0 {
		t.Fatalf("trainings after cancel = %d, want 0", got)
	}

	// cancelling with nothing in flight is an idempotent no-op
	status, _ = postJSON(t, base, "/training/cancel", auth)
	if status != http.StatusNoContent {
		t.Fatalf("POST /training/cancel (idle) status = %d, want 204", status)
	}
}

// TestTrainingCancelWithNothingInFlightIsIdempotent pins SC-006 on
// its own: the cancel endpoint with no generation running is a 204,
// never an error.
func TestTrainingCancelWithNothingInFlightIsIdempotent(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	useHandlerFakeKnowledge(t)
	userID := seedHandlerUser(t, db, "idle-cancel@example.com", "")
	auth := withTZ(authHeader(t, db, userID), "UTC")

	status, body := doReq(t, app, http.MethodPost, "/training/cancel", nil, auth)
	expectStatus(t, status, http.StatusNoContent, body)
}
