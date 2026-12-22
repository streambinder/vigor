package handler

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// generationHandle is one user's in-flight training generation: the
// cancel function for its context and when it started.
type generationHandle struct {
	cancel    context.CancelFunc
	startedAt time.Time
}

// generationRegistry tracks the in-flight training generation per
// user. It is the only cancellation channel since the SSE stream
// stopped owning the generation (cycle 012): a disconnect only
// stops the writer, while POST /training/cancel invokes the
// registered cancel function. The backend is a single instance, so
// process state is enough; a restart drops the registry with the
// in-flight generation, and the client poll timeout covers that.
type generationRegistry struct {
	mu       sync.Mutex
	inFlight map[uuid.UUID]*generationHandle
}

// trainingGenerations is the process-wide registry of in-flight
// training generations, keyed by user ID.
var trainingGenerations = &generationRegistry{
	inFlight: map[uuid.UUID]*generationHandle{},
}

// start registers a generation for userID and returns its context.
// It returns ok=false when one is already in flight: the caller
// must not start a second generation for that user.
func (r *generationRegistry) start(userID uuid.UUID) (context.Context, context.CancelFunc, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.inFlight[userID]; ok {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.inFlight[userID] = &generationHandle{cancel: cancel, startedAt: time.Now()}
	return ctx, cancel, true
}

// inProgress reports whether a generation is in flight for
// userID and when it started. The client reattach poll reads it
// after a dropped stream: while the backend declares the
// generation in progress, the client keeps waiting instead of
// declaring a failure the backend has not reached.
func (r *generationRegistry) inProgress(userID uuid.UUID) (bool, time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	handle, ok := r.inFlight[userID]
	if !ok {
		return false, time.Time{}
	}
	return true, handle.startedAt
}

// cancel aborts the in-flight generation for userID, if any. It
// only invokes the cancel function: the entry is removed by
// finish when the generation returns, so a cancel racing a natural
// finish cannot resurrect or drop the wrong entry. It reports
// whether a generation was in flight.
func (r *generationRegistry) cancel(userID uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	handle, ok := r.inFlight[userID]
	if !ok {
		return false
	}
	handle.cancel()
	return true
}

// finish removes the in-flight generation for userID, if any, and
// releases its context. It runs when the generation returns, by
// success, error, or explicit cancel.
func (r *generationRegistry) finish(userID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	handle, ok := r.inFlight[userID]
	if !ok {
		return
	}
	delete(r.inFlight, userID)
	handle.cancel()
}
