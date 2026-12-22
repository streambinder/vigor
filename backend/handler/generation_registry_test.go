package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestGenerationRegistryStartCancelFinish(t *testing.T) {
	registry := &generationRegistry{inFlight: map[uuid.UUID]*generationHandle{}}
	userID := uuid.New()
	otherID := uuid.New()

	// a fresh user can start a generation
	ctx, _, ok := registry.start(userID)
	if !ok {
		t.Fatal("start on a free user returned false")
	}
	if ctx == nil {
		t.Fatal("start returned a nil context")
	}

	// a second start for the same user is refused...
	if _, _, ok := registry.start(userID); ok {
		t.Fatal("second start for the same user returned true")
	}
	// ...but another user is unaffected
	if _, _, ok := registry.start(otherID); !ok {
		t.Fatal("start for another user returned false")
	}
	registry.finish(otherID)

	// cancel aborts the registered context
	if !registry.cancel(userID) {
		t.Fatal("cancel with a generation in flight returned false")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("cancel did not cancel the generation context")
	}

	// cancelling twice still reports the generation: the entry is
	// removed by finish, not by cancel, so a cancel racing a
	// natural finish cannot drop the wrong entry
	if !registry.cancel(userID) {
		t.Fatal("second cancel with the generation still registered returned false")
	}

	// finishing removes the entry: a new generation can start
	registry.finish(userID)
	if _, _, ok := registry.start(userID); !ok {
		t.Fatal("start after finish returned false")
	}
	registry.finish(userID)

	// cancel and finish with nothing in flight are no-ops
	if registry.cancel(userID) {
		t.Fatal("cancel with nothing in flight returned true")
	}
	registry.finish(userID)
}

// TestTrainingGenerationStatusRoute arms the reattach-poll
// contract: the status endpoint declares a generation in
// progress while the registry holds it, and not in progress
// once it finishes, so the client waits on the backend instead
// of declaring a premature failure.
func TestTrainingGenerationStatusRoute(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	userID := seedHandlerUser(t, db, "genstatus@example.com", "")
	auth := authHeader(t, db, userID)

	status := func() map[string]any {
		t.Helper()
		code, body := doReq(t, app, http.MethodGet, "/training/generation-status", nil, auth)
		expectStatus(t, code, http.StatusOK, body)
		var decoded map[string]any
		if err := json.Unmarshal(body, &decoded); err != nil {
			t.Fatalf("decode status body %s: %v", body, err)
		}
		return decoded
	}

	if got := status()["in_progress"]; got != false {
		t.Fatalf("in_progress before start = %v, want false", got)
	}
	if _, _, ok := trainingGenerations.start(userID); !ok {
		t.Fatal("start on a free user returned false")
	}
	defer trainingGenerations.finish(userID)
	running := status()
	if running["in_progress"] != true {
		t.Fatalf("in_progress while running = %v, want true", running["in_progress"])
	}
	if _, ok := running["started_at"].(string); !ok {
		t.Fatalf("started_at while running = %v, want an RFC3339 string", running["started_at"])
	}
	trainingGenerations.finish(userID)
	if got := status()["in_progress"]; got != false {
		t.Fatalf("in_progress after finish = %v, want false", got)
	}

	// the registry accessor agrees, per user
	otherID := uuid.New()
	if inProgress, _ := trainingGenerations.inProgress(otherID); inProgress {
		t.Fatal("inProgress for a user with no generation returned true")
	}
}
