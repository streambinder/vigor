# Cycle 012: background generation

Status: Ratified by Davide, 2026-12-12.

## Ratified decisions (2026-12-12)

- **A-001**: second POST while one is in flight returns 409
  `generation_in_progress`, and the client renders a readable
  user-facing error (new localized string
  `generationAlreadyInProgress`), not a raw status.
- **A-002**: cancel with nothing in flight is idempotent: 204, no error.
- **A-003**: registry is an in-memory map in the handler.
- **A-004**: reattach polls the existing `GET /training`. Resolved
  in plan.md: a training UUID does not exist mid-generation, so
  nothing keyed by it can work. The client snapshots the known
  training IDs before the generation POST and the poll detects a
  training whose ID was not in the snapshot (fallback: created
  after the request started, if the snapshot fetch failed). No
  new status endpoint: the list is what the code already serves.
- **A-005**: poll every 2 s, timeout 120 s.
- **A-006**: app killed mid-generation: the training lands in the
  list on the next launch; no modal restore, no notification.
- **A-007**: rollout backend first, then the app. Old apps lose
  the ability to cancel in the meantime (accepted).

## Context

On 2026-12-12 Davide switched apps on his phone while a Vigor
training generation was running, keeping Vigor open in the
background. The generation was cancelled: trajectory
`0049a63d-3ff3-4752-bd30-adc27fd86f54` (16:06 UTC) ended with
error `generation_cancelled`, no training artifact, the last
step (`WRITE_COPY`) empty. The first three LLM steps had
already completed (about 24 s in). He expected the generation
to survive a background switch.

Davide decided on 2026-12-12 (Option A) to decouple the
generation from the event stream, over a grace period on
disconnect. A grace period would have covered the typical
case — measured generation times are 13–18 s (three
afternoon generations on 12/12: 12.6 s, 18.1 s, 18.0 s;
one morning outlier at 64 s) — but it delays the explicit
cancel by the same window and lets a training the user
cancelled land in the list if it completes inside the
window. Decoupling has neither defect.

The cancellation chain today, verified on master `c67f356`
(which includes the merged spec 011, PR #345):

- App: the only caller of `cancelGeneration()` in `app/lib`
  is the Annulla button
  (`app/lib/widgets/training_generation_modal.dart:1628`,
  via `_cancelGeneration` at `:1226`). The modal has no
  lifecycle observer and `dispose()` (`:242`) does not
  cancel. The only `didChangeAppLifecycleState` handlers
  (`app/lib/screens/home_screen.dart:35`,
  `app/lib/screens/home_page.dart:114`) refresh profile and
  readiness on resume and never touch the training service.
  `PopScope(canPop: !_isGenerating)` (`:1388`) blocks
  closing the modal mid-generation. Nothing in the app
  decides to cancel on backgrounding.
- Transport: `postSSE`
  (`app/lib/services/api_service.dart:192`) opens a plain
  `http` POST with `Accept: text/event-stream` on a shared
  `http.Client`, no timeout. When the OS suspends the
  backgrounded app, the TCP connection drops or stalls.
  The comment at `:181-190` records that the transformer
  chain exists so a subscription cancel reaches the socket
  at once.
- Backend: `postTrainingSSE`
  (`backend/handler/training.go:100`) creates the
  generation context with
  `context.WithCancel(context.Background())` (`:133`) and
  a 1 s heartbeat (`sseHeartbeatInterval`, `:77-82`) as
  the disconnect probe. Any failed stream write calls
  `cancel()` (`:146`, `:150`); the comment at `:127-132`
  states it: "a client that cancels (or goes away)
  abandons the in-flight generation server-side". The
  generation itself runs synchronously inside the stream
  writer (`service.GenerateTraining`, `:168-176`), and
  the writer's `defer cancel()` (`:136`) cancels the
  generation when the writer returns.
- Service: `GenerateTraining`
  (`backend/service/training.go:252`) checks `ctx.Err()`
  before each attempt (`:748-749`), after a DAG error
  (`:761-763`), and after the final attempt (`:857-859`).
  Every path persists the failed trajectory and returns
  `ErrGenerationCancelled` (`:45`). The DAG checks the
  context between layers and passes it into every model
  call (`backend/llm/dag.go:81-82,171,186`).
- There is no explicit cancel endpoint: `initTraining`
  (`backend/handler/training.go:24-38`) registers no
  cancel route. Cancelling is only "close the SSE stream".
  The 499 for a cancelled generation is in `trainingError`
  (`:200`); the SSE error code `cancelled` is in
  `trainingErrorCode` (`:259`).
- Client retry: `generateTraining`
  (`app/lib/services/training_service.dart:112-150`)
  treats a stream that ends without a result as
  transient and retries with a new POST. With a
  decoupled generation that retry would start a second,
  duplicate generation.

History of the design: `ba03f38` (cancel from the app:
close the SSE stream, the server abandons the request),
`cfdc615` (disconnects must cancel promptly: 1 s
heartbeat, cancel propagation to the socket),
`67819e1` (proxy buffering disabled on the generation
stream, so a disconnect surfaces here as a failed write
instead of letting a cancelled generation run to
completion).

The trajectory analyzer reads `generation_cancelled` as
a known failure, not a defect. After this cycle the class
means "the user explicitly cancelled" only.

## Hypothesis challenge

Hypothesis: running the generation under a context
independent of the SSE stream, with an explicit cancel
endpoint as the only cancellation channel, removes the
background-switch cancellation while keeping the
explicit cancel immediate and auditable, without
changing what a generation produces.

Evidence for the hypothesis:

- The disconnect is the only trigger. No app code
  cancels on backgrounding; the failed write is the
  single link between "app in background" and
  "generation aborted". Cutting that link removes the
  failure mode at its root.
- The generation needs no client while it runs: the
  DAG takes a context, a request, and a progress
  callback. The callback can drop events when nobody
  listens.
- The reattach window is short: typical generations
  take 13–18 s, so the client usually reconnects to a
  finished training, not to a long-running one.
- The change is local: one handler, one registry, one
  endpoint, and the client retry loop. The service
  layer and the DAG do not change shape — they already
  take a context and already return
  `ErrGenerationCancelled` on it.

Evidence against the hypothesis, and risks:

- The stream was the only cancel channel. Explicit
  cancel now needs a new endpoint and a client call.
  If the call is missed, a generation runs to
  completion with no way to stop it from that client.
- Rollout: old app versions close the stream to
  cancel. After the backend ships and before the app
  updates, that gesture stops cancelling: the
  generation completes and the training lands in the
  list. See A-007 for the rollout order.
- The in-flight registry is process state. A backend
  restart drops it: a generation running across a
  restart dies with the process, and a client polling
  for it must surface that instead of hanging. See
  FR-007.
- A second POST for the same user while one generation
  runs must not start a second generation. The guard
  (FR-002) is load-bearing: without it, the reattach
  path and an impatient second tap both duplicate
  work on the shared serial Limen session.

Alternatives considered:

- Grace period on disconnect (Option C). Rejected by
  Davide on 2026-12-12: it covers only short switches
  and delays the explicit cancel by the same window.
- Keep the socket alive in background (background
  task / foreground service). Rejected: iOS grants
  about 30 s of background execution and Android Doze
  closes the network anyway; it does not cover the app
  being killed.
- Poll the training list from the app with no backend
  change. Rejected on its own: without decoupling, the
  generation is already dead by the time the client
  polls. Polling is the reattach half of this cycle
  (FR-007), not an alternative to it.

## Requirements

- **FR-001**: The generation runs under a context
  independent of the stream. In `postTrainingSSE`
  (`backend/handler/training.go:100`) the context
  passed to `service.GenerateTraining` is derived from
  `context.Background()` and is cancelled only by the
  explicit cancel endpoint (FR-003) or by the
  generation ending. A failed SSE write stops the
  writer only: it stops the heartbeat, stops writing
  events, and returns. The writer's `defer cancel()`
  (`:136`) no longer cancels the generation. The
  comment at `:127-132` is rewritten to the new
  contract: the stream reports progress, it does not
  own the generation.
- **FR-002**: Per-user in-flight registry. The handler
  keeps a registry of the in-flight generation per
  user: user ID to the generation's cancel function
  (plus the time it started). The entry is registered
  before the DAG starts and removed when the
  generation ends, by success, error, or explicit
  cancel. A second `POST /training` for the same user
  while one is in flight returns 409
  `generation_in_progress` instead of starting a
  second generation. See A-001 for the alternative
  (attach to the in-flight generation).
- **FR-003**: Explicit cancel endpoint. New
  `POST /training/cancel`, authorized
  (`middleware.Authorized()`, as the other training
  routes), no body. It looks the caller's in-flight
  generation up in the registry and cancels it. The
  service path is unchanged: the cancelled context
  makes `GenerateTraining` persist the failed
  trajectory with `generation_cancelled`
  (`backend/service/training.go:761-763,857-859`) and
  return `ErrGenerationCancelled`. The endpoint
  returns 200 when it cancelled a generation. Its
  behavior when nothing is in flight is A-002.
- **FR-004**: `generation_cancelled` comes only from
  the explicit cancel path. A disconnect never writes
  it, and no other error path is renamed to it. The
  trajectory analyzer keeps reading the class as
  "the user cancelled".
- **FR-005**: Writer behavior on disconnect. When the
  client goes away mid-generation, the writer stops
  and the generation continues detached. If it then
  completes, the training is persisted exactly as a
  normal generation; if it fails, the failed
  trajectory is persisted exactly as today. The 1 s
  heartbeat stays as the writer-liveness probe: a
  failed heartbeat write stops the writer, not the
  generation.
- **FR-006**: App cancel calls the endpoint.
  `cancelGeneration()`
  (`app/lib/services/training_service.dart:66`) calls
  `POST /training/cancel` and still closes the SSE
  subscription, which is now harmless. The pending
  `generateTraining` call returns the cancelled
  response with no retry, as today. The modal's
  Annulla button (`training_generation_modal.dart:1628`)
  needs no change beyond what the service does.
- **FR-007**: Client reattach. When the SSE stream
  ends without a `done` or `error` event,
  `generateTraining` (`training_service.dart:112-150`)
  does NOT retry with a new POST. It enters a poll
  phase (A-004, A-005) until the training appears or
  the timeout expires. While polling, the modal keeps
  showing the last step received; no new localized
  string is added in v1. On timeout the service
  returns an error the modal surfaces, with no
  automatic new POST: a fresh generation attempt from
  the user goes through the 409 guard while the old
  one still runs. A backend restart during the poll
  ends the generation server-side; the poll times out
  the same way and surfaces the same error.
- **FR-008**: No new lifecycle handling in the modal.
  The modal gains no `WidgetsBindingObserver`: the
  service owns the generation state and the reattach,
  the modal only renders it. On resume the modal finds
  the generation in progress (live stream or poll
  phase) instead of failing. If the app was killed
  mid-generation, there is no modal to restore: the
  training lands in the list on the next launch
  (A-006).
- **FR-009**: Retry semantics. Error events keep
  today's classification (`trainingErrorCode`,
  `backend/handler/training.go:228-247`): retryable
  codes retry with a new POST as today, the
  `cancelled` code is returned only for an explicit
  cancel and is never retried. A bare stream drop is
  never a retry trigger.
- **FR-010**: Tests. Backend: a disconnect (failed
  stream write) does not cancel the generation and
  the training is persisted; a second POST while one
  is in flight returns 409; the cancel endpoint
  cancels and persists `generation_cancelled`;
  cancel with nothing in flight behaves as decided
  in A-002. App: update
  `app/test/training_service_cancel_test.dart`
  (explicit cancel still cancels, no retry, no second
  attempt, and now calls the cancel endpoint); new
  test for stream drop without result (exactly one
  SSE call, poll phase entered, training delivered
  when it appears, no second POST).

## Acceptance scenarios

- **SC-001**: A generation is running. The app goes to
  the background for 30 s and returns. The generation
  completes and the training appears in the modal as a
  normal generation, with no error and no retry.
- **SC-002**: A generation is running. The user taps
  Annulla. The generation stops promptly, the modal
  returns to the form without an error notification,
  and the trajectory is persisted with
  `generation_cancelled` and no training row.
- **SC-003**: A generation is running for a user. A
  second `POST /training` for the same user returns
  409 `generation_in_progress` and starts nothing.
  After the first generation ends, a new POST works.
- **SC-004**: The stream drops without a `done` or
  `error` event. The client issues no second POST
  (exactly one SSE call) and polls until the training
  appears.
- **SC-005**: The app is killed mid-generation and
  relaunched. The generation completes server-side and
  the training is in the list. No modal is restored,
  no error is shown.
- **SC-006**: The cancel endpoint with no generation
  in flight behaves as decided in A-002.
- **SC-007**: The backend suite passes, including the
  new disconnect, 409, and explicit-cancel tests, run
  the way CI runs it. The app suite passes, including
  the updated cancel test and the new reattach test.
- **SC-008**: A generation that fails on its own
  (validation error, malformed training) behaves as
  today: the error event reaches the client, the
  failed trajectory is persisted, and retryable codes
  still retry with a new POST.

## Assumptions and open points

- **A-001**: Duplicate guard response. Proposal for
  ratification: a second POST while one is in flight
  returns 409 `generation_in_progress` (FR-002).
  Alternative: attach the second request to the
  in-flight generation and stream its progress. That
  reuses one generation for two taps, but the second
  request may carry different parameters, and the
  attach path needs the handler to fan progress out
  to two writers. The 409 is simpler and the client
  already shows an error for a failed POST. Davide
  decides.
- **A-002**: Cancel with nothing in flight. Proposal:
  404 `no_generation_in_progress`. The call is then
  visibly a no-op the client can log, and a stale
  cancel (generation just finished) is distinguishable
  from a real one. Alternative: 204, idempotent — the
  client treats "cancelled" and "nothing to cancel"
  the same. Davide decides.
- **A-003**: Registry storage. Proposal: an in-memory
  map in the handler, user ID to cancel function,
  guarded by a mutex, entry removed when the
  generation ends. The backend is a single instance,
  so no shared store is needed; a restart drops the
  registry with the in-flight generation, and FR-007
  covers that case in the client. Alternative: a
  database-backed registry, which survives restarts
  but adds a table and a cleanup path for a case the
  poll timeout already handles. Davide decides.
- **A-004**: Reattach polling source. Proposal: poll
  the existing `GET /training` and take the newest
  training created after the request started. No new
  endpoint, and the list is what the modal shows
  anyway. Alternative: a new
  `GET /training/generation/status` returning
  in-flight state plus the training ID when done,
  which answers "still running" precisely instead of
  inferring it from the absence of a new row. Davide
  decides.
- **A-005**: Poll cadence and timeout. Proposal: poll
  every 2 s, timeout 120 s. Measured generations run
  13–18 s typically with a 64 s worst case observed,
  so 120 s covers the observed range with margin
  while bounding a stuck poll. On expiry the service
  returns an error the modal surfaces, with no
  automatic new POST. Davide decides the numbers.
- **A-006**: App killed mid-generation. Proposal: the
  training lands in the list on the next launch, no
  modal restore, no notification in v1. The user asked
  for the generation to survive the background switch;
  restoring the modal across a process death is a
  separate piece of work. Davide decides.
- **A-007**: Rollout order. Proposal: backend first,
  then the app. Between the two, old app versions
  lose the ability to cancel: closing the stream no
  longer cancels, so a generation started from an old
  app runs to completion and the training lands in
  the list. The window is the time until the new APK
  is installed. Alternative: ship both together and
  accept that a backend deploy without the app update
  has the same gap, with no mitigation either way.
  Davide decides, and owns the APK install.

## Out of scope

- The flow endpoint (`backend/handler/flow.go`, 100
  lines, no `SetBodyStreamWriter` / `WithCancel`):
  it has no SSE stream to decouple from, and no
  reported background-cancellation incident. Known
  limitation, not this cycle.
- The non-SSE JSON path (`postTrainingJSON`,
  `backend/handler/training.go:42`): it runs the
  generation under the Fiber request context, so a
  client disconnect cancels it the same way. The app
  always uses SSE, so the path is not exercised by
  the client. Known limitation, not this cycle.
- The metrics work on Limen (per-step `LatencyMs`,
  fixed $0 cost): a separate spec, not this one.
- A grace period on disconnect: decided against by
  Davide on 2026-12-12 (see Context).
- Background execution keep-alive in the app: the
  OS limits make it unreliable (see Hypothesis
  challenge).
- Restoring the generation modal after the app is
  killed: see A-006.
- Changes to generation output, to the DAG, to the
  PICK_TYPE step (cycle 011), or to the trajectory
  analyzer, beyond FR-004.
