package handler

import (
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
