# Cycle 011: remove the mixed training type

Status: Ratified by Davide on 2026-12-12, as specified ("così com'è").
The proposals in the assumptions become decisions: A-001 (400 for
`type: "mixed"`), A-002 (the step runs for every auto request,
including guided requests with no free text), A-003 (the battery
keeps a no-preference answer, now called `auto`), A-004 (complex
training is no Type plus the `plyometric` Flag, behavior unchanged),
A-005 (`ExerciseType.RequestOnly` is removed with the entry), A-006
(the localizations regenerate with the key gone and
`trainingTypeAuto` added), A-007 (fail-fast on a Jev error), A-008
(top choice as-is, no confidence threshold), A-009 (recent Type
variety is not in the v1 state), A-010 (per-muscle proficiency is
not passed to the DAG), A-011 (the modal shows an `Auto` chip, no
extra explanatory text).

## Context

Davide decided on 2026-12-12 that the training Type is never
mixed. Mixed makes no sense as a type: nobody writes a session
with bench press, then push-ups, then rope skipping, then
dumbbells. The generation modal shows "Misto" as a selectable
chip, selected by default. This cycle removes it.

Davide decided on 2026-12-12 that the default is auto: when
no Type is set, an extra DAG step asks Jev to identify the
best training Type for the specific request. Removing the
Misto chip alone is not enough: an untyped request still
mixes modalities. The auto step closes that gap, so every
generated session trains with one modality. The step is one
Jev choice question, in the same pattern as the derivation
battery and the muscle targeting node.

`mixed` is not a modality today. It is a request-only entry in
the Type vocabulary (`knowledge/features/types.json`, ID
`mixed`, `request_only: true`, aliases `mixed`, `misto`,
`mixto`, `mixte`, `gemischt`, `смешанный`, `any`, `qualsiasi`,
`tutto`). It is seeded into the knowledge database
(`exercise_types` table) and marked on the model
(`backend/model/exercise_type.go`, `ExerciseType.RequestOnly`).
No exercise carries it: the bootstrap rejects an exercise
typed `mixed`, and each exercise carries exactly one of the
five Types (`free_weights`, `machines_cables`, `bodyweight`,
`bands`, `special`).

Everywhere in the code, `mixed` means the same as empty: no
preference, no Type filter.

- Request validation (`backend/service/training.go:213`):
  empty and `mixed` always pass.
- Retrieval (`backend/llm/rag/retrieval.go:669`): empty and
  `mixed` apply no Type filter.
- Availability (`backend/service/training.go:506`): the
  available-Types check is skipped for empty and `mixed`.
- Derivation (`backend/llm/dag.go:570,1235`): a derived Type
  of `mixed` is ignored, the request Type stays empty.
- Selection prompt
  (`backend/llm/prompt/gen_training_exercises.qtpl`): the
  Type reinforcement line appears only when the Type is set
  and is not `mixed`.
- Request DTO (`backend/handler/dto/training.go:20`): Type
  values are the five Types or `mixed` for no preference.
  Empty means `mixed`. An unknown value is a 400.
- Derivation battery (`backend/llm/dag.go:484`): the Type
  choice question offers the vocabulary Types plus a
  `mixed` fallback option
  (`DeriveTypeMixedOption`, `backend/dm/prompt/gen_training_derive.qtpl:27`:
  "No specific training type: the request does not point at
  one in particular"). A `mixed` answer leaves the Type
  empty. The question is skipped when the vocabulary holds
  only the `mixed` fallback.
- App modal (`app/lib/widgets/training_generation_modal.dart:738`):
  the `Misto` chip is selected when `_type` is null, and
  tapping it (or tapping a selected chip) sets `_type` to
  null. The five Types come from
  `KnowledgeLabels.trainingTypes`
  (`app/lib/utils/knowledge_labels.dart:72`). The label
  `trainingTypeMixed` ("Misto" / "Mixed") lives in the
  `.arb` files of ten languages. The app never sends
  `mixed`: `training_service.dart:108` omits the `type`
  field when the Type is null or `mixed`.
- Equipment change (`training_generation_modal.dart:192`):
  `_loadAvailableTypes` flushes the list and resets `_type`
  to null before the fresh availability lookup. The comment
  calls this "reset the Type to mixed".
- Availability (`backend/llm/rag/retrieval.go:189`,
  `GET /exercises/available-types`) returns only the five
  Types, never `mixed`.

Cycle 006 introduced `mixed` as the default that preserves
the behavior before Type existed. A request without Type
behaves exactly as a request with Type `mixed`. Cycle 006
also expresses complex training (a heavy lift paired with a
jump) as `mixed` with the `plyometric` Flag on the explosive
exercises.

Nothing durable stores `mixed` as a training Type. A
`Training` record carries no training-type column. The
derived Type is stored only through `DerivedParams`
(`backend/llm/pipeline/types.go:45`), and the derivation
node never sets it to `mixed` (`dag.go:570`). The app never
sends it. The only durable `mixed` rows are the vocabulary
entry itself and the seed row in `exercise_types`.

Unrelated names stay: the exercise `mixed-grip-chin-up`
and the `mixed_cardio` exercise-type label are not the
training Type.

## Type choice inputs (research 2026-12-12)

The DAG already knows almost everything the type choice
needs. Each input below names where it lives and whether
it reaches the DAG today. The proposed step state draws
only on inputs marked as reaching the DAG. See FR-008.

- User goal: the effective goals, request goals or
  profile goals as fallback, resolved to full records
  with descriptions (`rag.RetrieveGoals`,
  `backend/service/training.go:365,457`;
  `model.Goal.Description`, `backend/model/goal.go:14`).
  Reaches the DAG as `TrainingGenerationRequest.Goals`
  (`backend/llm/provider.go:68`). The derivation can
  also deduce goals from free text (battery,
  `backend/llm/dag.go:570`; applied by
  `applyDerivedParams`, `dag.go:1219`).
- Equipment available: request equipment, or the gym
  equipment when no equipment is given
  (`backend/service/training.go:395-410`). Reaches the
  DAG as `EquipmentIDs`, and the work pool is already
  equipment-filtered. The per-Type servable counts come
  from the pool itself in code (`model.Exercise.Type`,
  `backend/model/exercise.go:47`): the same data as
  `rag.AvailableExerciseTypes`
  (`backend/llm/rag/retrieval.go:189`).
- Modifiers available: equipment modifiers, filtered to
  the pool, weight modifier stripped for LLM input
  (`backend/service/training.go:563-576`). Reach the DAG
  as `Modifiers` and `ModifierVariants` (gym). They are
  load variants (parallettes, assist bands), not
  modality selectors: the state excludes them. See
  FR-008.
- Favorites: profile preferences, exercises and
  equipment (`Profile.FavoriteExercises`,
  `Profile.FavoriteEquipment`,
  `backend/model/profile.go:103-122`). Reach the DAG as
  `FavoriteExercises` (full records, so their Type is
  known) and `FavoriteEquipmentIDs`
  (`backend/service/training.go:466-478`). No stored
  preferred Type exists: favorites are the proxy for
  preference.
- Requested time: the requested duration in minutes,
  required, 10-180 (`backend/service/training.go:269`;
  app default from `prefs.defaultDuration`).
  Reaches the DAG as `Duration`. Short sessions favor
  minimal-setup Types; long sessions afford Types with
  setup time.
- Methodology: requested, or derived from free text.
  Reaches the DAG as `Methodology` and `Methodologies`.
  The resolved methodology (picked by the strategy
  node) is not available yet where the step runs: the
  step sits before layer 1, so it reads the requested
  or derived methodology only. See FR-008.
- Recovery: the health node output, volume and
  intensity modifiers, extend-warmup flag, rationale
  (`pipeline.HealthAssessment`,
  `backend/llm/pipeline/types.go:71`). Available where
  the step runs, as a layer 0 output. Low recovery
  favors low-load Types.
- History: the history node output, avoided exercises,
  recent issue, recent session names
  (`pipeline.HistoryAnalysis`,
  `backend/llm/pipeline/types.go:120`). Available where
  the step runs, as a layer 0 output. The state carries
  the digested facts, not the raw sessions.
- Constraints: the constraints node output,
  contraindicated patterns and accommodations
  (`pipeline.ConstraintExtraction`,
  `backend/llm/pipeline/types.go:129`). Available where
  the step runs, as a layer 0 output. Profiles
  (injuries, limitations, conditions) feed it.
- Flags: requested or derived transversal traits
  (`pipeline.DerivedParams.Flags`). Reach the DAG. A
  `plyometric` Flag, for example, points at explosive
  work and weighs against machine-only Types.
- Target muscles: user-selected muscles when given.
  Reach the DAG as `Muscles`.
- Request text: the user prompt, or the derived
  summary when the request is prompted
  (`applyDerivedParams`, `backend/llm/dag.go:1219`).
  Reaches the DAG as `UserPrompt`. It carries the
  soft hints the derivation did not turn into a Type.

Not available to the DAG today, and excluded from the
step state in v1:

- Recent Type variety: which Types the recent sessions
  used. `RecentTrainings` reach the DAG, but the Type
  of a past activity needs an exercise-catalog lookup
  the DAG does not do. The history node already avoids
  repeating recent exercises. See A-009.
- Per-muscle proficiency: used to filter the pool in
  retrieval (`GetAverageProficiencies`,
  `backend/service/training.go:412`), but not passed
  to the DAG. The pool the step sees is already
  proficiency-filtered. See A-010.
- Gym identity and location: no field reaches the DAG.
  Equipment is the proxy. Age, weight, height sit in
  `Profiles` but say nothing about modality: excluded.

## Hypothesis challenge

Hypothesis: removing `mixed` as a selectable value and
as a vocabulary entry, and letting an auto Jev step pick
one Type per request, removes the incoherent choice and
makes every generated session single-modality, without
changing generation for requests with an explicit Type.

Evidence for the hypothesis:

- The product rule is Davide's, stated with the example
  above: a session that mixes bench press, push-ups, rope
  skipping, and dumbbells is not a training type.
- `mixed` is not a modality. The taxonomy behind cycle
  006 lists five modalities; `mixed` is the absence of a
  choice, not a sixth one.
- The app already treats null as `mixed`. Replacing the
  chip with `Auto` changes no request the app sends
  today: null still means no Type in the request.
- No stored training carries `mixed`, so no data
  migration is needed. The removal touches the
  vocabulary, the request, the derivation battery, and
  the modal only.
- The DAG already holds the inputs the choice needs:
  goals, equipment, favorites, duration, methodology,
  recovery, history, constraints, flags, muscles, and
  the request text. No new data collection is needed.
- The pattern exists twice: the derivation battery
  already asks Jev a Type choice question, and the
  muscle targeting node already scores one decision
  per item against a rendered state. The new step
  reuses `decide()` and the `dm/prompt` templates.

Evidence against the hypothesis, and risks:

- The step adds one Jev call per auto generation.
  Cycle 010 measured Jev at 1.18 s mean latency and
  about $0.000027 per call. Generation gets slower by
  about a second.
- The pool is retrieved before the DAG runs, unfiltered
  for auto requests. The step filters the retrieved
  pool in code instead of at retrieval time. A Type
  the step picks is always servable, because the
  options come from the pool itself, but the service
  layer Type-availability check does not run for auto.
- Jev can pick a Type the user would not have picked.
  The choice is recorded in the trajectory step, so
  the pick is inspectable after the fact, but there is
  no user confirmation before generation.
- The derivation battery loses its no-preference
  answer. The `auto` option replaces it: choosing
  `auto` leaves the Type empty and the DAG step
  decides. Without the step, `auto` would mean no
  filter again. See A-003.

Alternatives considered:

- Rename `Misto` to "Nessuna preferenza" in the UI and
  keep the value. Rejected: Davide decided to remove
  the value, not to relabel it.
- Force a Type choice in the modal. Rejected: the field
  stays optional. A request without Type stays valid;
  auto decides instead of the user.
- Decide the Type in the derivation battery only, from
  free text. Rejected: the derivation state is the raw
  text and the linked articles only. Goals, equipment,
  favorites, recovery, history, and constraints are
  not in that state. The DAG step sees them all.

## Requirements

- **FR-001**: Remove the `mixed` entry from
  `knowledge/features/types.json`. Remove the seed row
  from the `exercise_types` table. The bootstrap still
  rejects an exercise typed `mixed`, because `mixed` is
  then an unknown Type. The five Types and the nine
  Flags are unchanged.
- **FR-002**: A request with `type: "mixed"` is rejected
  with 400, as any unknown Type is today. Update the
  DTO comment (`backend/handler/dto/training.go:20`)
  and `validateExerciseType`
  (`backend/service/training.go:213`): only the empty
  string means no preference. See A-001 for the
  alternative (equivalence in reading).
- **FR-003**: Remove the `!= "mixed"` special cases.
  Empty alone means no Type filter: retrieval
  (`backend/llm/rag/retrieval.go:669`), the
  availability check (`backend/service/training.go:506`),
  the derived-Type guards (`backend/service/training.go:326`,
  `backend/llm/dag.go:1235`), and the selection-prompt
  condition (`gen_training_exercises.qtpl`). Update the
  comments that say "empty means mixed"
  (`backend/llm/provider.go:103`,
  `backend/llm/pipeline/types.go:45`).
- **FR-004**: The derivation battery drops the `mixed`
  fallback option. Remove `DeriveTypeMixedOption`
  (`backend/dm/prompt/gen_training_derive.qtpl:27`) and
  the `typeOptions["mixed"]` assignment
  (`backend/llm/dag.go:484`). Add an `auto` option for
  the Type question, mirroring
  `DeriveMethodologyAutoOption`: "No specific training
  type: the request does not point at one in
  particular". Choosing `auto` leaves the Type empty,
  and the pick-type step (FR-008) decides it. The
  question is still skipped when the vocabulary holds
  no Type to offer. `normalizeDerivedParams`
  drops any `mixed` answer as unknown, because `mixed`
  is no longer in the vocabulary.
- **FR-005**: The app modal replaces the `Misto` chip
  with an `Auto` chip
  (`app/lib/widgets/training_generation_modal.dart:738`):
  `_typeChip('auto', _type == null, true, l10n)`, and
  the tap handler treats `'auto'` like `'mixed'` does
  today (tapping it, or tapping a selected chip, sets
  `_type` to null). No Type selected means auto. Remove
  the `trainingTypeMixed` key from the `.arb` files
  (ten languages) and add a `trainingTypeAuto` key
  ("Auto" / "Auto"), then regenerate the
  localizations. Replace the `'mixed'` branch in
  `KnowledgeLabels.typeLabel`
  (`app/lib/utils/knowledge_labels.dart:84`) with an
  `'auto'` branch. `_loadAvailableTypes` still flushes
  the list and resets `_type` to null on equipment or
  gym change: the reset goes to auto.
  `training_service.dart` keeps omitting the `type`
  field when the Type is null.
- **FR-006**: No stored-data migration. A `Training`
  record carries no training-type column, a derived
  Type is never `mixed`, and the app never sends
  `mixed`. The only durable row is the vocabulary seed,
  removed by FR-001.
- **FR-007**: Update the tests that encode `mixed`:
  `backend/service/training_type_test.go` (seed without
  `mixed`; `mixed` is now a 400),
  `backend/llm/dag_integration_test.go` (default no-type
  runs the pick-type step and yields a single-Type pool),
  `backend/llm/prompt/gen_training_exercises_test.go`
  (no reinforcement line for an unset Type),
  `knowledge/features_test.go` and
  `knowledge/main_test.go` (the request-only case goes
  away with the entry). Add tests for the pick-type
  node (FR-008): a choice from the full state, the
  deterministic single-Type pick with no Jev call, the
  skip cases, and the pool filtering.

- **FR-008**: Pick-type step. A new DAG node chooses
  the Type for auto requests, between layer 0 and
  layer 1 in `GenTrainingDAG`
  (`backend/llm/dag.go:80`), after health, history,
  and constraints, before strategy and muscle
  targeting. New step constant
  `pipeline.StepPickType = "PICK_TYPE"`
  (`backend/llm/pipeline/types.go:19`).
  - The step runs only when `req.Type` is empty and
    the request is not an explicit program. A set Type
    (user choice or derived from text) skips it. An
    explicit program skips it: the pinned movements own
    the session and no pool filtering may drop them.
  - One Jev choice question, ID `type`, kind
    `dm.KindChoice`, via `decide()` like the
    derivation battery. Instructions and criteria live
    in a new qtpl, `backend/dm/prompt/gen_training_type.qtpl`:
    `PickTypeInstructions()` (the question plus the
    choice criteria: goal fit, equipment fit, recovery,
    available time, favorites affinity, constraints,
    flags) and `PickTypeState(...)` (the rendered
    state). No prompt text in code.
  - Options are the Types present in the retrieved
    work pool, count above zero, in vocabulary order,
    described with `vocabLabel` as the derivation
    does. A Type with no servable exercise is never an
    option, so the step cannot pick an unservable Type.
  - With exactly one servable Type, the step picks it
    in code with no Jev call: a choice question needs
    at least two options (`dm.Question.validate`,
    `backend/dm/dm.go:63`). With no servable Type (an
    empty pool), the step skips and leaves the Type
    empty: the downstream selection fails as it does
    today, no new failure mode.
  - The state renders, in order: the request text
    (`UserPrompt`); the goals with descriptions; the
    requested duration; the equipment available with
    the per-Type servable counts from the pool; the
    favorite exercises (their Types) and favorite
    equipment; the requested or derived methodology
    when set; the health modifiers and rationale; the
    history facts (avoided exercises, recent issue,
    recent session names); the contraindicated patterns
    and accommodations; the flags; the user-selected
    muscles when set. The state excludes modifiers
    (load variants, not modality selectors), recent
    Type variety (not computable in the DAG, see
    A-009), per-muscle proficiency (not passed to the
    DAG, see A-010), gym identity and location, and
    profile age, weight, and height.
  - After the choice, code sets `req.Type` to the
    chosen Type and filters `req.WorkExercises` to
    exercises whose `Type` matches
    (`model.Exercise.Type`). Warmup and cooldown pools
    are untouched: the Type filter applies to work
    only, as in retrieval. Layer 1 then runs on the
    filtered pool: `methodologyCoverage` and
    `muscleCoverage` are computed at the layer 1 call
    sites from `req.WorkExercises`, so strategy and
    targeting see the filtered pool with no extra
    change. The selection node receives the chosen
    Type as `req.Type`, so its reinforcement line and
    the downstream prompts see it. The choice and its
    full distribution stay in the trajectory step.
  - The decide call runs under a 30 second timeout,
    as `GenReadiness` does
    (`backend/llm/readiness.go:54`). On a Jev error
    the node fails and the generation fails with it:
    decision nodes own no fallback (`decide`,
    `backend/llm/dm.go`). See A-007 for the
    alternative.
- **FR-009**: The new step reports progress like the
  other nodes (`progress(pipeline.StepPickType)`) and
  the app maps `PICK_TYPE` to a localized step
  message in `_stepMessage`
  (`app/lib/widgets/training_generation_modal.dart:373`),
  with a `generationStepPickType` key in the ten
  `.arb` files.

## Acceptance scenarios

- **SC-001**: The generation modal shows five Type
  chips only. No `Misto` chip appears, in any language.
- **SC-002**: A request with no Type, and a request
  with no Type after an equipment or gym change, both
  generate a single-modality pool: the pick-type step
  chooses one Type and the work pool holds exercises
  of that Type only. The reset goes to auto, not to a
  value.
- **SC-003**: A request with Type `free_weights`
  generates a work pool of `free_weights` exercises
  only. The other four Types behave as before. The
  pick-type step does not run.
- **SC-004**: Free text asking for weights only ("solo
  pesi", "only weights") still derives Type
  `free_weights`, and the pick-type step does not run.
  Free text that says nothing about Type derives no
  Type (the `auto` answer), and the pick-type step
  chooses one from the full state.
- **SC-005**: A request with `type: "mixed"` returns 400. An unknown Type still returns 400.
- **SC-006**: The available-Types endpoint still
  returns the five Types with counts, and the modal
  still disables Types the equipment cannot serve
  instead of hiding them.
- **SC-007**: The backend suite passes, including the
  updated validation, derivation, and retrieval tests,
  run the way CI runs it. The app suite passes,
  including the modal tests.
- **SC-008**: The pick-type step runs only for auto
  requests. It does not run when the Type is set by
  the user or derived from text, and it does not run
  for an explicit program: the pinned movements reach
  selection untouched.
- **SC-009**: When the pool serves exactly one Type,
  the step picks it with no Jev call. When the pool
  serves several, the step asks Jev once and the
  chosen Type is the one in the trajectory step.
- **SC-010**: During generation the app shows the
  pick-type step message. The trajectory records the
  step with its state, question, and full answer
  distribution.

## Assumptions and open points

- **A-001**: Default proposal for ratification: a
  request with `type: "mixed"` returns 400 (FR-002).
  The app never sends it and no stored data carries
  it, so nothing breaks. Alternative: equivalence in
  reading, where `mixed` is accepted as an alias for
  empty for one cycle, for old clients. Davide decides.
- **A-002**: The auto step is the answer to the old
  open point: removing the chip alone left untyped
  requests mixing modalities. With the step, every
  generated session trains with one modality, unless
  the user picks a Type or the derivation derives one.
  The proposal for ratification: the step runs for
  every auto request (FR-008), including guided
  requests with no free text. Davide decides.
- **A-003**: The derivation battery keeps a
  no-preference answer, now called `auto` (FR-004).
  Choosing it means "the DAG step decides", not "no
  filter". Alternative: skip the Type question unless
  the text hints at a Type, and let the step decide
  whenever no Type is derived. The battery question is
  cheap and keeps the text-hint path, so the proposal
  keeps it. Davide decides.
- **A-004**: Complex training was expressed as `mixed`
  plus the `plyometric` Flag in cycle 006. After this
  cycle the expression is "no Type plus the
  `plyometric` Flag". The Flag does the work, so
  generation behavior does not change.
- **A-005**: `ExerciseType.RequestOnly`
  (`backend/model/exercise_type.go:17`) has no
  remaining value after the `mixed` entry goes. The
  proposal removes the field with the entry. Keeping
  it for a future request-only value is the
  alternative. Davide decides.
- **A-006**: The `trainingTypeMixed` key leaves the
  `.arb` files of ten languages. The generated
  localizations regenerate with the key gone and the
  `trainingTypeAuto` key added.
- **A-007**: On a Jev error or timeout, the proposal is
  fail-fast: the node fails and the generation fails
  with it, as every other decision node does
  (`decide`, `backend/llm/dm.go`). Alternative: fall
  back to the unfiltered pool, which silently
  reintroduces a mixed workout on error. Davide
  decides.
- **A-008**: On a low-confidence choice, the proposal
  takes the top choice as-is, as the derivation
  battery does, and records the full distribution in
  the trajectory step. Alternative: a confidence
  threshold below which the step falls back (to what,
  decided with A-007). Davide decides.
- **A-009**: Recent Type variety is not in the v1
  state: the DAG cannot map recent activities to
  their Types without an exercise-catalog lookup it
  does not do today. The history node already avoids
  repeating recent exercises. A later refinement can
  add per-Type counts of recent sessions from a
  service-layer lookup. Davide decides whether v1
  ships without it.
- **A-010**: Per-muscle proficiency is not passed to
  the DAG: the pool the step sees is already
  proficiency-filtered in retrieval. Passing it
  would let the step weigh, for example, a beginner
  toward machines over free weights. Proposal: omit
  in v1. Davide decides.
- **A-011**: The modal shows an `Auto` chip in place
  of `Misto`, selected when no Type is set (FR-005).
  The chip label comes from the new `trainingTypeAuto`
  key. Tapping a selected Type returns to auto. No
  extra explanatory text is proposed. Davide decides.

## Out of scope

- Forcing a Type choice in the modal. The field stays
  optional; auto decides instead of the user.
- A Flags selector in the app. Flags still come from
  free text.
- Changes to the nine methodologies, to goal
  definitions, and to the weekly methodology mix.
- Changes to warmup and cooldown selection.
- Changes to the modifier system.
- New exercises.
- Changes to the availability endpoint shape. It still
  returns the five Types with counts.
- Recent Type variety in the step state (v1). See
  A-009.
- Per-muscle proficiency as a step input (v1). See
  A-010.
