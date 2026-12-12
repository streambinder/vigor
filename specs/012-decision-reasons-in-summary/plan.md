# Cycle 012 plan: decision reasons in the training summary

## Shape

Docs and code in one pull request, in one commit. The spec is
ratified by Davide on 2026-12-12, as specified: the proposals in
the assumptions become decisions (A-001, A-002, A-003, A-004,
A-005, A-006, A-007, A-008, A-009, A-010, A-011, A-012, A-013),
and no deviation ships without being reported.

One deviation from the letter of the ratified spec is designed
in here, not hidden: FR-003 asks one `pattern:<id>:why` per
pattern actually applied, but a single `decide()` call cannot
know which patterns apply until the answers return, and FR-009
forbids a second call for the why. So the constraints node asks
one why-question per pattern of the vocabulary in the same
battery (12 questions, 20 + 12 = 32, exactly the chunk cap, so
no spill), and the trail consumes the why-answer only for the
patterns actually applied. A pattern that was not applied
contributes no line.

A second design point, also stated here: a KindChoice question
needs at least two options (`dm.Question.validate`), so a node
asks its why-question only when at least two deciding factors
are present in its state. With fewer than two factors there is
nothing to choose between, and the trail renders the code fact
instead (FR-008): a single reported recovery metric, a single
condition category behind the constraints, a targeting state
with one factor, a pick-type state with one factor. No
why-question is asked in those cases, and no factor is
invented.

## Phase 1 — why-questions in the decision nodes

- Derive battery (`DeriveFreeTextParams`,
  `backend/llm/dag.go:484`): two KindChoice questions join the
  battery, in the same `decide()` call and on the same state.
  `methodology:why`, with options `explicit_request` (the
  request names a methodology), `goal` (the goal expressed in
  the request), and `article` (a linked article prescribes it,
  only when articles are present). `type:why`, asked only when
  the `type` question is asked, with options
  `explicit_request`, `goal`, `equipment` (equipment named in
  the request), and `article` (only when articles are
  present). The instructions live in
  `backend/dm/prompt/gen_training_derive.qtpl`
  (`DeriveMethodologyWhyInstructions`,
  `DeriveMethodologyWhyOptions`, `DeriveTypeWhyInstructions`,
  `DeriveTypeWhyOptions`), and the template regenerates with
  qtc. No why-question for the program choice, for individual
  noul claims, for `skip_warmup_cooldown`, or for
  `explicit_program`. The why-answers land in the trajectory
  DMStep payload next to the main answers: no new answer
  field, no new storage (A-011).
- Health node (`runHealthNode`, `backend/llm/dag.go:1878`):
  one KindChoice question `recovery:why` in the same call,
  with options built only from the metrics actually reported
  in the snapshot: `sleep`, `hrv`, `resting_hr`,
  `recent_load` (external workouts in the last 7 days). Each
  option description names the reported value, so the factor
  is a real factor of the state. With fewer than two metrics
  reported the question is skipped and the single metric is
  a code fact in the trail. `extend_warmup` gets no
  why-question: it is a consequence of the recovery
  judgment. Instructions and option builders live in
  `backend/dm/prompt/gen_training_health.qtpl`.
- Constraints node (`runConstraintsNode`,
  `backend/llm/dag.go:1767`): one KindChoice question per
  pattern of the vocabulary, `pattern:<id>:why`, in the same
  battery as the pattern and accommodation noul questions.
  Options are the condition categories present in the
  profile state — `injury`, `limitation`, `condition` — each
  described with the reported items, so a category absent
  from the state is never an option. With fewer than two
  categories present the questions are skipped. The trail
  consumes a why-answer only for a pattern the noul answers
  actually applied. Instructions and option builders live in
  `backend/dm/prompt/gen_training_constraints.qtpl`.
- Pick-type node (`runPickTypeNode`,
  `backend/llm/dag.go:2184`): one KindChoice question
  `type:why` in the same `decide()` call as the `type`
  question, asked only when the Jev call runs (two or more
  servable Types). Options are the factors present in the
  pick-type state: `goal`, `equipment`, `duration`,
  `favorites`, `recovery`, `methodology`. Each option
  description names the state text behind it (goal
  descriptions, equipment names, requested duration,
  favorite exercises, recovery rationale, methodology
  name). With fewer than two factors present the question is
  skipped. The single-Type code pick and the skip cases ask
  no why-question. Instructions and option builders live in
  `backend/dm/prompt/gen_training_type.qtpl`.
- Muscle targeting node (`runMuscleTargetingNode`,
  `backend/llm/dag.go:1976`): one KindChoice question
  `targeting:why` in the same `decide()` call as the
  per-muscle score questions, asking which factor drove the
  primary set most. Options are the factors present in the
  targeting state: `muscles` (user-requested muscles),
  `goals`, `recovery`, `history`, `constraints`. With fewer
  than two factors present the question is skipped. No
  per-muscle why-question (A-008). Instructions and option
  builders live in
  `backend/dm/prompt/gen_muscle_targeting.qtpl`.
- History, strategy, exercises, load: no new question.
  History progressions already carry their signal, which is
  the why. Strategy enforces a methodology it did not choose,
  so its reason comes from the derive `methodology:why`
  answer (or a code fact when the user preselected the
  methodology). Exercises keep their existing LLM
  `Rationale`/`Reason` (A-006). Load keeps no rationale
  field: its motive is compositional (A-012).

## Phase 2 — the why-trail to the creative node

- New pipeline type `pipeline.DecisionReason`
  (`backend/llm/pipeline/types.go`): one reason line for the
  creative copy node — `Decision` (methodology, type,
  recovery, `pattern:<id>`, targeting, strategy),
  `Subject` (what was decided: methodology ID, Type ID,
  pattern phrase), `Factor` (the Jev-chosen factor ID, empty
  for a code fact), `Detail` (state text filling the fixed
  template: goal description, equipment names, requested
  duration, reported metric, condition text). The type is a
  plain data carrier for the prompt; it carries no rendering
  of its own.
- New builder `buildWhyTrail`
  (`backend/llm/why_trail.go`), called by `GenTrainingDAG`
  after the load node and before the creative node. It reads
  the why-answers out of the executed nodes' trajectory
  steps (`step.DM.Data().Answers`, keyed by question ID),
  never recomputing them, and emits one line per decision
  that ran, in DAG order:
  - DeriveParams: a methodology line from `methodology:why`
    when a methodology was derived; a type line from
    `type:why` when a Type was derived. No line when the
    answer was `auto`: nothing was decided. The program
    choice contributes no line: its segment text is already
    the trace, rendered as the requested program. Accepted
    noul claims contribute no line: they are themselves the
    trace, and downstream why-questions cite them as
    factors.
  - AnalyzeRecovery: a recovery line from `recovery:why`
    when a snapshot was judged and an adjustment was
    applied, or the single reported metric as a code fact
    when only one metric was reported. No line when no
    snapshot was reported or no adjustment was applied:
    the creative template already states that no recovery
    adjustment was applied.
  - ReviewHistory: no line in the trail. The progression
    signal is already the why, and the creative template
    already renders it per progression.
  - CheckConstraints: one line per pattern actually
    applied, from its `pattern:<id>:why` answer.
  - PickType: a type line from `type:why` when the Jev call
    ran. When the Type was set by the user or derived, the
    type line comes from the derive battery instead; when a
    single servable Type was picked in code, the line states
    that code fact as a fact. No second type line: exactly
    one line names the session Type.
  - PickStrategy: a strategy line carrying the methodology
    reason — the derive `methodology:why` factor and detail
    when the methodology came from the derivation, the code
    fact when the user preselected it, and the code fact
    that the strategy step chose it when neither applies
    (guided request, no derivation). The volume and
    intensity targets follow the health modifiers and the
    methodology rules, so their motive is already carried by
    the recovery and methodology lines.
  - TargetMuscles: one overall line from `targeting:why`,
    or the single deciding factor as a code fact when only
    one was present. No line when no factor was present.
  - SelectExercises: no line in the trail. The existing LLM
    rationale per selected exercise and reason per excluded
    exercise already reach the creative template.
  - ProgramLoad: no dedicated line (A-012). The scheme
    follows the methodology rules, the strategy targets and
    the progressions, and the load adjustment follows the
    recovery multipliers — all of which already have their
    lines in the trail.
  - WriteCopy and Structure contribute nothing: the first
    is the consumer of the trail, the second takes no
    decision.
- `runCreativeNode` gains the trail as its last argument and
  passes it to `NodeCreativeUser`. `GenTrainingDAG` builds
  the trail from the `nodes` map, the request, and the node
  results, and hands it to the creative node. A skipped node
  carries an empty DMStep payload, so it contributes no
  line; a node whose step is missing (a derivation done
  upfront without its step) contributes no line either.
- A-007: `methodology_reason` leaves the strategy prompt
  (`backend/llm/prompt/gen_training_strategy.qtpl`): the
  output schema asks for methodology, volume and intensity
  targets only, and the one-sentence "why this methodology
  was chosen" summary ask goes with it, since the derive
  `methodology:why` is now the reason source. The
  `MethodologyReason` field stays on `pipeline.Strategy`
  (tolerated on unmarshal, no production reader), so no
  persisted shape changes.

## Phase 3 — the creative prompt

- `NodeCreativeUser`
  (`backend/llm/prompt/gen_training_creative.qtpl`) gains a
  `whyTrail []pipeline.DecisionReason` parameter and a "Why
  these choices" section, rendered after the structured
  facts and only when the trail is non-empty. Each line is
  rendered through one fixed template per (decision, factor)
  pair, `WhyReasonLine`, living in the same qtpl next to the
  text it produces, filled only with text already present in
  the state (`Detail`). A code fact (`Factor` empty) renders
  through its own fixed template ("preselected by the user",
  "the only type the exercise pool could serve", "chosen by
  the strategy step"). The section carries the instruction to
  weave each line as given: the copywriter does not choose
  the factor and does not reinterpret it.
- `NodeCreativeSystem` gains the weaving rule: read the
  "Why these choices" lines and weave each one into the
  3-5 sentence description (A-002), in the description
  language (A-010), never showing probabilities or
  confidence (A-003). The existing rule "Never invent
  reasons for a decision" stays, and now has inputs to work
  from. The seven-step coverage rule stays as it is.
- The existing sections stay untouched: progression
  decisions with their signal, exercise rationales and
  exclusion reasons, the requested program text, the
  recovery adjustment numbers. The template regenerates
  with qtc and the generated file is committed.

## Phase 4 — tests

- `backend/llm/dm_nodes_test.go`, with the fake decision
  client seam (`installFakeDecisionClient`): for each node
  with a why-question, a test with a fixed state and fixed
  recorded answers asserts that the why-answer names a
  factor present in the state and that every why option
  names a factor present in the state — derive
  (methodology and Type, with and without articles),
  health (full snapshot, single-metric snapshot asking no
  why), constraints (pattern applied with its why, pattern
  not applied contributing no why, single-category profile
  asking no why), pick-type (choice plus why, single-Type
  code pick asking no why), targeting (overall why, one
  factor asking no why). A test asserts that a skipped node
  asks no why-question. A test asserts the derive battery
  chunk case: with a vocabulary large enough to exceed 32
  questions, the battery chunks and the why-questions ride
  the chunks (A-005, FR-009).
- `backend/llm/prompt/gen_training_creative_test.go` and
  `backend/llm/prompt/coverage_test.go`: the new
  `whyTrail` argument on every `NodeCreativeUser` call;
  golden tests on the creative prompt with a fixed full
  trail (every influencing step ran) asserting that every
  one of those steps contributes its reason line to the
  creative inputs and that WriteCopy and Structure
  contribute none (FR-012); a second golden test with a
  partial trail (pick-type skipped for a single servable
  Type, no recovery snapshot) asserting that the skipped
  steps contribute no why-line and the code facts render as
  facts (FR-008, FR-012). A test asserts the fixed
  templates render each (decision, factor) pair literally
  and that no probability or confidence reaches the
  prompt. A test asserts the strategy prompt no longer asks
  for `methodology_reason` (A-007).
- `backend/llm/why_trail_test.go`: the builder over fixed
  trajectory steps — full trail (all lines, in DAG order,
  exactly one type line), partial trail (skipped steps
  contribute nothing, code facts render as facts), a
  missing derive step contributing nothing, a `methodology:why`
  answer for an `auto` methodology contributing nothing.
- `backend/dm/prompt/coverage_test.go`: the new why
  instruction and option functions render non-empty, in
  the Stream and Write variants too.
- Existing tests updated for the new questions: the derive
  test records `methodology:why`/`type:why` answers, the
  pick-type decision test expects two questions in the one
  call, the constraints test records pattern why-answers,
  the strategy fixture drops `methodology_reason` from its
  canned output.

## Phase 5 — verification

- `gofumpt -l` clean on the touched files.
- `go vet` and `golangci-lint` clean on the touched
  packages.
- `go test -race ./...` in `backend` and in `knowledge`
  green, run the way CI runs it.
- The prompt templates regenerate cleanly (`go generate`
  in `backend`); the generated files are committed, so the
  CI generate jobs stay green. No app change: the
  description already renders from `Training.Description`,
  so no Flutter work ships in this cycle.
- CI rollup fully checked: go-test `pass`, never `skipping`
  on a touched path. Merge state checked.
- Known pre-existing reds, out of scope for this cycle:
  `TestHealthSyncErrorAndLimitCoverage` and super-linter
  TRIVY on untouched dependencies; `go vet ./...` in
  `backend` fails on master too
  (`encoder/json_schema_test.go:39`, unexported field with a
  JSON tag): pre-existing, unrelated to this cycle. The
  touched packages vet clean.

## Tree

```text
specs/
└── 012-decision-reasons-in-summary/
    ├── spec.md  # Ratified by Davide 2026-12-12
    ├── plan.md  # this plan
    └── tasks.md # tasks of this cycle
backend/
├── llm/
│   ├── dag.go            # why-questions in derive, health,
│   │                     # constraints, pick-type, targeting;
│   │                     # trail built and handed to creative
│   ├── why_trail.go      # buildWhyTrail, dmAnswer lookup
│   ├── why_trail_test.go # builder tests: full, partial, missing
│   ├── dm_nodes_test.go  # why tests per node, chunk case
│   ├── coverage_test.go  # strategy fixture, creative calls
│   ├── pipeline/types.go # pipeline.DecisionReason
│   └── prompt/
│       ├── gen_training_creative.qtpl    # Why section, templates
│       ├── gen_training_creative.qtpl.go # regenerated
│       ├── gen_training_creative_test.go # golden full/partial
│       ├── gen_training_strategy.qtpl    # methodology_reason gone
│       ├── gen_training_strategy.qtpl.go # regenerated
│       └── coverage_test.go              # creative calls updated
└── dm/
    └── prompt/
        ├── gen_training_derive.qtpl       # methodology/type why
        ├── gen_training_derive.qtpl.go    # regenerated
        ├── gen_training_health.qtpl       # recovery why
        ├── gen_training_health.qtpl.go    # regenerated
        ├── gen_training_constraints.qtpl  # pattern why
        ├── gen_training_constraints.qtpl.go # regenerated
        ├── gen_training_type.qtpl         # pick-type why
        ├── gen_training_type.qtpl.go      # regenerated
        ├── gen_muscle_targeting.qtpl      # targeting why
        ├── gen_muscle_targeting.qtpl.go   # regenerated
        └── coverage_test.go               # why functions covered
```
