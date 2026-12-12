# Cycle 011 plan: remove the mixed training type

## Shape

Docs and code in one pull request, in one commit. The spec is
ratified by Davide on 2026-12-12, as specified: the proposals in
the assumptions become decisions (A-001, A-002, A-003, A-004,
A-005, A-006, A-007, A-008, A-009, A-010, A-011), and no
deviation ships without being reported.

## Phase 1 — vocabulary and request validation

- Remove the `mixed` entry from
  `knowledge/features/types.json` (ID plus its nine aliases).
  The knowledge image rebuilds its database from scratch at
  build time, so the seed row in `exercise_types` goes with
  the entry: no live-database delete, no migration.
- Remove `ExerciseType.RequestOnly`
  (`backend/model/exercise_type.go`): it has no remaining
  value once `mixed` goes (A-005). The bootstrap guard in
  `knowledge/main.go` that excluded request-only Types from
  the valid exercise Types goes with it, and the comment
  that named `mixed` as the request-only value goes too.
  The bootstrap still rejects an exercise typed `mixed`,
  because `mixed` is then an unknown Type.
- `validateExerciseType` (`backend/service/training.go:213`):
  only the empty string means no preference. A request with
  `type: "mixed"` is rejected with 400, as any unknown Type
  is today (A-001). The DTO comment
  (`backend/handler/dto/training.go:20`) says so.
- Remove the `!= "mixed"` special cases. Empty alone means
  no Type filter: retrieval
  (`backend/llm/rag/retrieval.go:669`), the availability
  check (`backend/service/training.go:506`), the derived-Type
  guards (`backend/service/training.go:326`,
  `backend/llm/dag.go:1235`), and the selection-prompt
  condition (`gen_training_exercises.qtpl`). Update the
  comments that say "empty means mixed"
  (`backend/llm/provider.go:103`,
  `backend/llm/pipeline/types.go:45`), and the exercise
  model comment (`backend/model/exercise.go:46`).

## Phase 2 — derivation battery

- The Type choice question drops the `mixed` fallback
  option. Remove `DeriveTypeMixedOption`
  (`backend/dm/prompt/gen_training_derive.qtpl:27`) and the
  `typeOptions["mixed"]` assignment
  (`backend/llm/dag.go:484`). Add an `auto` option,
  mirroring `DeriveMethodologyAutoOption`, with the same
  text ("No specific training type: the request does not
  point at one in particular"). Choosing `auto` leaves the
  Type empty, and the pick-type step (phase 3) decides it.
  The question is still skipped when the vocabulary holds
  no Type to offer. `normalizeDerivedParams` drops any
  `mixed` answer as unknown, because `mixed` is no longer
  in the vocabulary — it already does, since it filters
  against the vocabulary. The two `!= "mixed"` guards in
  the derivation path (`dag.go:570,1235`) become
  `!= "auto"`.

## Phase 3 — pick-type step

- New step constant `pipeline.StepPickType = "PICK_TYPE"`
  (`backend/llm/pipeline/types.go:19`), added to
  `dagStepOrder` between `StepCheckConstraints` and
  `StepPickStrategy`. `GenTrainingDAG` runs it between
  layer 0 and layer 1, after health, history, and
  constraints, before strategy and muscle targeting.
- New node `runPickTypeNode` in `backend/llm/dag.go`. It
  runs only when `req.Type` is empty and the request is
  not an explicit program. A set Type (user choice or
  derived from text) skips it. An explicit program skips
  it: the pinned movements own the session and no pool
  filtering may drop them.
- Options are the Types present in the retrieved work
  pool, count above zero, in vocabulary order
  (`free_weights`, `machines_cables`, `bodyweight`,
  `bands`, `special`), described with `vocabLabel` as the
  derivation does (falling back to the Type ID when the
  vocabulary aliases do not reach the DAG, as on guided
  requests). A Type with no servable exercise is never an
  option. Exercises with an empty Type (legacy or test
  pools) count for no Type.
- With exactly one servable Type, the step picks it in
  code with no Jev call: a choice question needs at least
  two options (`dm.Question.validate`,
  `backend/dm/dm.go:63`). The state is still recorded in
  the trajectory step, through `decide()` with no
  questions. With no servable Type (an empty pool), the
  step skips and leaves the Type empty: the downstream
  selection fails as it does today, no new failure mode.
- With two or more servable Types, one Jev choice
  question, ID `type`, kind `dm.KindChoice`, via
  `decide()`, under a 30 second timeout, as `GenReadiness`
  does (`backend/llm/readiness.go:54`). Instructions and
  criteria live in a new qtpl,
  `backend/dm/prompt/gen_training_type.qtpl`:
  `PickTypeInstructions()` (the question plus the choice
  criteria: goal fit, equipment fit, recovery, available
  time, favorites affinity, constraints, flags) and
  `PickTypeState(...)` (the rendered state). No prompt
  text in code. The template file regenerates with qtc
  and the generated file is committed.
- The state renders, in order: the request text
  (`UserPrompt`); the goals with descriptions; the
  requested duration; the equipment available with the
  per-Type servable counts from the pool; the favorite
  exercises (their Types) and favorite equipment; the
  requested or derived methodology when set; the health
  modifiers and rationale; the history facts (avoided
  exercises, recent issue, recent session names); the
  contraindicated patterns and accommodations; the flags;
  the user-selected muscles when set. The state excludes
  modifiers, recent Type variety (A-009), per-muscle
  proficiency (A-010), gym identity and location, and
  profile age, weight, and height.
- After the choice, code sets `req.Type` to the chosen
  Type and filters `req.WorkExercises` to exercises whose
  `Type` matches. Warmup and cooldown pools are
  untouched. Layer 1 then runs on the filtered pool:
  `methodologyCoverage` and `muscleCoverage` are computed
  at the layer 1 call sites from `req.WorkExercises`, so
  strategy and targeting see the filtered pool with no
  extra change. The selection node receives the chosen
  Type as `req.Type`, so its reinforcement line and the
  downstream prompts see it. The choice and its full
  distribution stay in the trajectory step.
- On a Jev error the node fails and the generation fails
  with it: decision nodes own no fallback (`decide`,
  `backend/llm/dm.go`). Fail-fast (A-007). On a
  low-confidence choice the top choice is taken as-is, as
  the derivation battery does, and the full distribution
  is recorded in the trajectory step (A-008). An answer
  outside the offered options fails the node instead of
  picking blindly.
- The step reports progress like the other nodes
  (`progress(pipeline.StepPickType)`).

## Phase 4 — app

- The modal replaces the `Misto` chip with an `Auto` chip
  (`app/lib/widgets/training_generation_modal.dart:738`):
  `_typeChip('auto', _type == null, true, l10n)`, and the
  tap handler treats `'auto'` like `'mixed'` does today
  (tapping it, or tapping a selected chip, sets `_type`
  to null). No Type selected means auto. The reset in
  `_loadAvailableTypes` still flushes the list and resets
  `_type` to null on equipment or gym change: the reset
  goes to auto. `training_service.dart` keeps omitting
  the `type` field when the Type is null; the stale
  `!= 'mixed'` guard goes with the value.
- Remove the `trainingTypeMixed` key from the `.arb` files
  (ten languages) and add a `trainingTypeAuto` key
  ("Auto" / "Auto", with the localized auto word where the
  methodology key already localizes it), then regenerate
  the localizations with `flutter gen-l10n`. Replace the
  `'mixed'` branch in `KnowledgeLabels.typeLabel`
  (`app/lib/utils/knowledge_labels.dart:84`) with an
  `'auto'` branch.
- The app maps `PICK_TYPE` to a localized step message in
  `_stepMessage`
  (`app/lib/widgets/training_generation_modal.dart:373`),
  with a `generationStepPickType` key in the ten `.arb`
  files.
- Complex training is no Type plus the `plyometric` Flag
  (A-004): no app change, generation behavior unchanged.

## Phase 5 — tests

- `backend/service/training_type_test.go`: seed without
  `mixed`; `mixed` is now a 400. The derived-type test
  changes shape: the decision stub picks the first option
  alphabetically, which is now `auto`, so a prompted
  request derives no Type and the generation runs the
  pick-type step instead of failing the availability
  check; the test asserts the generation succeeds and the
  trajectory carries a `PICK_TYPE` step.
- `backend/llm/dag_integration_test.go` (integration tag,
  not run by CI): the default no-type trajectory now runs
  the pick-type step and yields a single-Type pool; the
  `mixed` filter helper drops its special case.
- `backend/llm/prompt/gen_training_exercises_test.go`:
  the no-reinforcement case is the empty Type now.
- `knowledge/features_test.go` and
  `knowledge/main_test.go`: the request-only case goes
  away with the entry; an exercise typed `mixed` still
  fails the bootstrap as an unknown Type.
- `backend/dm/prompt/coverage_test.go`: the removed
  `DeriveTypeMixedOption` entries go; the new `auto`
  option and the pick-type template entries arrive.
- New tests in `backend/llm/dm_nodes_test.go`, next to the
  code they cover, with the fake decision client seam
  (`installFakeDecisionClient`): a choice from the full
  state (the state renders goals, equipment with
  per-Type counts, favorites, duration, methodology,
  recovery, history, constraints, flags, muscles, and
  the request text; the chosen Type filters the work
  pool and sets `req.Type`); the deterministic single-Type
  pick with no Jev call; the skip cases (Type already
  set, explicit program, empty pool); fail-fast on a
  Jev error. A derive test asserts the `auto` answer
  leaves the Type empty.

## Phase 6 — verification

- `gofumpt -l` clean on the touched files.
- `go vet` and `golangci-lint` clean on the touched
  packages.
- `go test -race ./...` in `backend` and in `knowledge`
  green, run the way CI runs it (with the stub-provider
  environment).
- The prompt templates regenerate cleanly (`go generate`
  in `backend`); the generated files are committed, so
  the CI generate jobs stay green. The Dart model
  regenerates with the repository codegen (the
  `request_only` field leaves `exercise_type.dart`) and
  the localizations with `flutter gen-l10n`; both
  generated outputs are committed.
- `flutter analyze` and `flutter test` in `app` green.
- CI rollup fully checked: go-test and flutter-test
  `pass`, never `skipping` on a touched path. Merge state
  checked. `app-apk` is green since #344: if it turns red
  on this PR, the cause is investigated before the PR is
  declared ready.
- Known pre-existing reds, out of scope for this cycle:
  `TestHealthSyncErrorAndLimitCoverage` and super-linter
  TRIVY on untouched dependencies.

## Tree

```text
specs/
└── 011-remove-mixed-type/
    ├── spec.md  # Ratified by Davide 2026-12-12
    ├── plan.md  # this plan
    └── tasks.md # tasks of this cycle
knowledge/
└── features/
    └── types.json # mixed entry removed
backend/
├── model/
│   ├── exercise_type.go # RequestOnly removed
│   └── exercise.go      # mixed comment removed
├── handler/dto/
│   └── training.go      # DTO comment: empty means auto
├── service/
│   └── training.go      # validation, availability, derived guards
├── llm/
│   ├── dag.go           # pick-type node, derive auto option
│   ├── provider.go      # Type comment: empty means auto
│   ├── pipeline/types.go # StepPickType, DerivedParams comment
│   ├── prompt/
│   │   ├── gen_training_exercises.qtpl     # condition: Type set
│   │   └── gen_training_exercises.qtpl.go  # regenerated
│   └── rag/
│       └── retrieval.go # Type filter: empty means no filter
└── dm/
    └── prompt/
        ├── gen_training_derive.qtpl    # auto option, mixed gone
        ├── gen_training_derive.qtpl.go # regenerated
        ├── gen_training_type.qtpl      # pick-type instructions/state
        └── gen_training_type.qtpl.go   # generated
app/
├── lib/
│   ├── utils/knowledge_labels.dart
│   ├── widgets/training_generation_modal.dart
│   ├── services/training_service.dart
│   ├── models/exercise_type.dart # regenerated: requestOnly gone
│   └── generated/                 # regenerated: trainingTypeAuto,
│                                   # generationStepPickType
└── l10n/
    └── app_*.arb # trainingTypeMixed gone, trainingTypeAuto
                  # and generationStepPickType added (10 languages)
```
