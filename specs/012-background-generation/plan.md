# Cycle 012: background generation — plan

Status: Ratified 2026-12-12. One commit, one PR, no merge (Davide merges).

## A-004 resolution (the design question)

A training UUID does not exist mid-generation: it is created by the
service when the DAG finishes, in the same transaction as the
trajectory. So no reattach keyed by training UUID can work, and the
SSE stream carries no trajectory ID either (events are only
`step`/`done`/`error`). The smallest option the code actually
supports is the existing `GET /training` list:

- Before the first SSE POST, the client snapshots the IDs of the
  trainings it already knows (`GET /training` via the existing
  `getTrainings()`).
- On stream drop without a result, the client polls `GET /training`
  every 2 s (A-005) and returns the first training whose ID was not
  in the snapshot.
- Snapshot by ID, not by timestamp: it needs no clock agreement
  between phone and server.
- Fallback if the snapshot fetch failed: match a training whose
  `createdAt` is after the request start (client clock, best
  effort).
- Accepted edge: a training created concurrently by another path
  (copy/share/partner) inside the 120 s poll window would be
  mistaken for the generated one. The window is short, the user
  sits inside the generation modal, and the list refresh would
  surface it anyway.

No new status endpoint: the list is what the code already serves,
and a status endpoint would need the same snapshot logic plus a
registry that outlives the generation (the training ID only exists
after it ends).

## Backend (`backend/handler/`)

New file `generation_registry.go`: a mutex-guarded in-memory map,
user ID → `{cancel, startedAt}`.

- `start(userID)` creates the generation context (from
  `context.Background()`) and registers it; returns false if one is
  already in flight.
- `cancel(userID)` invokes the registered cancel func; returns
  whether one existed.
- `finish(userID)` removes the entry and cancels its context (the
  generation already returned, so this only releases it).

`postTrainingSSE` (`training.go:100`):

- After body/timezone parsing, `start(userID)`; if already in
  flight, return 409 `{"error": "generation_in_progress"}` before
  any SSE header is set.
- The generation context comes from the registry, not from a
  `WithCancel` owned by the writer. The writer's `defer cancel()`
  goes away: a failed write stops the writer only (a `dead` flag
  under the write mutex; further writes no-op, heartbeat included).
  The comment at `:127-132` is rewritten to the new contract: the
  stream reports progress, it does not own the generation.
- After `GenerateTraining` returns, `finish(userID)` runs before
  the terminal event is written, so a second POST arriving while
  the `done` event is being written is not 409'd by a finished
  generation.
- Heartbeat stays at 1 s as the writer-liveness probe.

New route `POST /training/cancel` (authorized, no body) in
`initTraining`: `cancel(userID)` → 200 when it cancelled one,
204 when nothing was in flight (A-002).

`generation_cancelled` is produced only by that endpoint's cancel
propagating through the service's existing `ctx.Err()` checks
(`service/training.go:748-749,761-763,857-859`). Nothing else
renames an error to it. The JSON path and the flow endpoint are
untouched (out of scope, see spec).

## Client (`app/`)

`ApiService.postSSE`: a non-200 response is surfaced as a single
`error` event instead of an empty stream, so the service can tell
a rejected POST from a dropped stream. 409 →
`{error: generation_in_progress, code: generation_in_progress}`;
any other non-2xx → `{error: HTTP <status>, code: http_error}`.
The response body is drained (never read for content). The 200
path is byte-identical to today, so the cancel-propagation
guarantee the `api_service_sse_test` pins is untouched.

`TrainingService.generateTraining`:

- Snapshot the known training IDs (one `GET /training`) before the
  first SSE attempt.
- The retry loop keeps today's shape but only for retryable SSE
  error events (`malformed_training`, empty code). A stream that
  ends without a result no longer retries with a new POST: it
  enters the poll phase (2 s interval, 120 s timeout, A-005).
  The poll interval/timeout are optional parameters defaulting to
  those values, so tests can use short ones.
- `generation_in_progress` error events are non-retryable and
  return `ApiResponse.error('generation_in_progress', 409)` with
  no retry and no poll. `cancelled` keeps today's path.
- `cancelGeneration()` additionally fires `POST /training/cancel`
  (fire-and-forget, errors ignored — the endpoint is idempotent)
  and still drops the stream. During the poll phase it sets the
  flag the poll loop checks, so the pending call returns the
  cancelled response.
- Poll abort cases: user cancel → cancelled response; `GET
/training` 401 → that error at once; other fetch failures →
  keep polling; timeout → 500 error, no new POST.

`training_generation_modal.dart`: on a 409 response the modal
shows the new localized `generationAlreadyInProgress` string
instead of the generic `failedToGenerateTraining`. `showError`
only renders `message` (`rawError` is log-only), so the
distinction has to happen here. New arb key in all 10 locales
plus regenerated localizations. `cancelGeneration` needs no
modal change (FR-006); the modal gains no lifecycle observer
(FR-008).

## Rollout (A-007)

Backend first, then app. Between the two, old apps lose cancel:
closing the stream no longer cancels, the generation completes
and the training lands in the list. Accepted by Davide.

## Verification

- Backend: `go test ./backend/handler/` (race detector as CI
  runs it) plus `gofmt`/`golangci-lint` on touched files.
  New tests in `training_background_test.go` (real TCP listener
  - `STUBSLOW` marker in the shared chat stub, see tasks):
    disconnect does not cancel (training persisted, no trajectory
    error); second POST while in flight → 409; cancel endpoint
    aborts a generation (`generation_cancelled`, no training) and
    is idempotent (204 with nothing in flight).
    Registry unit tests in `generation_registry_test.go`.
- App: `flutter test` on the touched suites; updated
  `training_service_cancel_test.dart` (explicit cancel calls the
  endpoint, no retry, no second attempt) and new
  `training_service_reattach_test.dart` (stream drop → exactly
  one SSE call, poll finds the training, no second POST; 409
  surfaces at once; cancel during poll aborts it; poll timeout
  errors without a new POST). `flutter gen-l10n` for the new key.
- CI green + mergeState CLEAN on the PR before reporting. No merge.

## Out of scope (unchanged from spec)

Flow endpoint, non-SSE JSON path, Limen metrics (separate spec),
grace period, background keep-alive, modal restore after kill.
