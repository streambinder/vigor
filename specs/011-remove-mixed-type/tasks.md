# Cycle 011 tasks

- [x] T001 Docs: spec status to Ratified (Davide 2026-12-12,
      "così com'è"), plan and tasks for cycle 011, in the
      style of cycles 007–010. The assumptions become
      decisions: A-001 (400), A-002 (step for every auto
      request), A-003 (`auto` battery option), A-004 (no
      Type plus `plyometric` Flag), A-005 (`RequestOnly`
      removed), A-006 (localizations regenerate), A-007
      (fail-fast), A-008 (top choice), A-009/A-010
      (excluded in v1), A-011 (`Auto` chip, no extra
      text).
- [x] T002 Backend vocabulary: `mixed` leaves
      `knowledge/features/types.json`; `RequestOnly`
      leaves `backend/model/exercise_type.go` and the
      bootstrap guard in `knowledge/main.go`; the seed
      row goes with the entry (the knowledge image
      rebuilds its database from scratch). Validation
      (`backend/service/training.go:213`) rejects
      `type: "mixed"` with 400; the DTO comment follows.
      The `!= "mixed"` special cases go (retrieval,
      availability check, derived-Type guards, selection
      prompt); the "empty means mixed" comments go
      (provider, pipeline types, exercise model).
- [x] T003 Derivation battery: the `mixed` fallback
      option leaves `gen_training_derive.qtpl` and
      `dag.go:484`; an `auto` option replaces it,
      mirroring `DeriveMethodologyAutoOption`. The
      `!= "mixed"` guards in the derivation path become
      `!= "auto"`. The template regenerates with qtc.
- [x] T004 Pick-type step: `pipeline.StepPickType`,
      `runPickTypeNode` between layer 0 and layer 1,
      with the new qtpl `backend/dm/prompt/
gen_training_type.qtpl` (`PickTypeInstructions`,
      `PickTypeState`), 30 s timeout, fail-fast on a
      Jev error (A-007), top choice as-is (A-008).
      Options from the pool in vocabulary order; single
      Type picked in code with no Jev call; empty pool
      skips; Type set or explicit program skips. The
      chosen Type sets `req.Type` and filters
      `req.WorkExercises`. Progress reports the step.
- [x] T005 App: the `Misto` chip becomes the `Auto`
      chip; `trainingTypeMixed` leaves the ten `.arb`
      files, `trainingTypeAuto` and
      `generationStepPickType` arrive; `KnowledgeLabels.
typeLabel` gains the `'auto'` branch; the modal
      maps `PICK_TYPE` in `_stepMessage`; the reset on
      equipment or gym change goes to auto; the stale
      `!= 'mixed'` guard leaves `training_service.dart`.
      Localizations regenerate with `flutter gen-l10n`;
      the Dart model regenerates with the repository
      codegen (`request_only` leaves
      `exercise_type.dart`).
- [x] T006 Tests: validation, derivation, retrieval,
      and knowledge tests updated for the removal; new
      pick-type node tests (choice from the full state,
      single-Type pick with no Jev call, skip cases,
      fail-fast on a Jev error) and a derive test for
      the `auto` answer; the integration default
      trajectory asserts a single-Type pool.
- [x] T007 Verification: `gofumpt`, `go vet`,
      `golangci-lint` clean; `go test -race ./...`
      green in `backend` and `knowledge`; `flutter
analyze` and `flutter test` green; generated
      files committed (`go generate`, `flutter
gen-l10n`, codegen); CI rollup fully verified
      (go-test and flutter-test `pass`, never
      `skipping` on a touched path); `app-apk`
      investigated if red. Merge state checked.
- [x] T008 PR: one signed commit, pushed with an
      explicit lease, PR opened with the ratified
      decisions (A-001/A-004/A-005/A-007/A-008) and any
      deviation from the ratified spec. No merge, no
      deploy: the merge stays Davide's.

## Convergence notes

- Implementation ships in one pull request, one commit.
  Every file appears in exactly one commit.
- No stored-data migration: no record carries `mixed`
  as a training Type, and the knowledge database is
  rebuilt from the vocabulary files at image build
  time.
- Known pre-existing reds, out of scope for this
  cycle: `TestHealthSyncErrorAndLimitCoverage` and
  super-linter TRIVY on untouched dependencies.
- `go vet ./...` in `backend` fails on master too
  (`encoder/json_schema_test.go:39`, unexported field
  with a JSON tag): pre-existing, unrelated to this
  cycle. The touched packages vet clean.
- Fixture limits found while testing this cycle: a
  prompted generation cannot run against the SQLite
  knowledge fixture (the fact search is Postgres-only
  SQL), and proficiency rows cannot seed a calibrated
  user there (SQLite cannot scan `MAX(created_at)`
  back into `time.Time`). The service-level auto test
  runs on the fake knowledge connector instead, whose
  exercise rows now carry a Type.
