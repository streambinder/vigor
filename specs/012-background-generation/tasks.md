# Cycle 012: background generation — tasks

- [x] Spec 012 drafted, ratified 2026-12-12 (A-001…A-007 recorded in spec.md)
- [x] Plan written (A-004 resolved: poll GET /training by ID snapshot)
- [x] Backend: `generation_registry.go` (start/cancel/finish, mutex-guarded)
- [x] Backend: `postTrainingSSE` decoupled (registry context, 409 guard, dead-writer, finish before terminal event, comment rewritten)
- [x] Backend: `POST /training/cancel` route (200 cancelled, 204 nothing in flight)
- [x] Backend tests: registry unit tests
- [x] Backend tests: `STUBSLOW` marker in the shared chat stub (TestMain)
- [x] Backend tests: `training_background_test.go` — real TCP listener: disconnect does not cancel; second POST → 409; explicit cancel aborts + idempotent 204
- [x] Client: `ApiService.postSSE` surfaces non-200 as an error event (409 → generation_in_progress, else http_error)
- [x] Client: `TrainingService.generateTraining` — ID snapshot, poll phase (2 s / 120 s, injectable for tests), no retry on dropped stream, 409 → error 409, cancel fires POST /training/cancel and aborts the poll
- [x] Client: modal shows `generationAlreadyInProgress` on 409 (new arb key, all locales, gen-l10n)
- [x] Client tests: update `training_service_cancel_test.dart`; new `training_service_reattach_test.dart`; retry-code assertion for generation_in_progress
- [x] Verify: gofmt, go vet / golangci-lint, `go test ./backend/...` (race), `flutter test`, `flutter analyze`
- [x] Single signed commit on branch `feat/background-generation`, PR opened, CI green + CLEAN, no merge
