# Cycle 018: flow as a DAG, single model

**Feature Branch**: `feat/flow-dag`

**Created**: 2026-12-16

**Status**: RATIFIED by Davide 16/12/2026, with decisions Q-001, Q-002, Q-005, Q-006
resolved below. Q-003, Q-004, Q-007 delegated to plan. Next step: plan → tasks →
implementation → verification → converge.

**Input**: Davide's decision of 2026-12-16 (plan P1g, ratified plan
`~/workspace/vigor-research/piano-consolidato.md`): rewrite GenFlow with
the same DAG approach as the training generation, drop the structuring
model variation, and converge on a single model. The old structuring
coverage of the previous GenFlow is superseded and is not done.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It was
ratified by Davide on 2026-12-16 (see Status). No code changes in this
step: this cycle specifies, it does not implement. The next step after
ratification is the plan, then tasks, then implementation, then
verification, then converge.

This cycle is P1g of the gym brain dump plan, after Fase 0 (baseline
eval, spec 017, still a draft) and before P2a (single-field
instructions). It depends on Fase 0 only for method: the test rule and
the baseline discipline of spec 017 apply here, but the flow has no
baseline of its own yet — that gap is User Story 4 of this spec.

Decisions of Davide that bind this spec (15–16/12/2026, plan ratified
16/12):

- The flow is rewritten as a DAG like the training generation, with a
  single model. The structuring model variation goes away.
- No golden scenarios. Tests quantify, with a numeric score, how the
  model behaved against the parameters of the request.
- The explicit user prompt wins over guidelines, constraints, and the
  safety filter. Hard programmatic constraints stay as the floor, and
  the conflict surfaces, never silently. (Applies to the flow too: the
  flow prompt is a free-text user prompt, same as the training one.)
- Warmup and cooldown do not consume the muscle-coverage budget.
- Test rule (16/12): for every item, validation tests that prove no
  regression and real improvement against a measured baseline.

### Investigation on real data

#### GenFlow today: two stages, two calls, no safety net

`backend/llm/provider.go:214-290` — `GenFlow(req FlowGenerationRequest)`:

- **Stage 1 — reasoning** (`provider.go:238-256`): one call to the
  reasoning pool. Prompt `GenFlowReasoning`
  (`backend/llm/prompt/gen_flow_reasoning.qtpl`): asks for explicit
  thinking in free text in 5 steps (constraints → muscle targeting →
  pose selection → flow structure → creative title), with the exercise
  list, facts, profile, and duration. System prompt
  `FlowReasoningSystem()` (`backend/llm/prompt/system_flow.qtpl:3-26`):
  safety rules ("never program poses contraindicated by user injuries
  — strict safety rule"), holds 10–60 s, rest 5–15 s, 4–40 poses,
  title of 3–4 words. Parameters: **temperature 0.8, maxTokens 10000,
  topP 0.9, effort low, timeout 120 s**. No JSON schema: the expected
  output is free text.
- **Stage 2 — structuring** (`provider.go:258-278`): a second call, to
  the structuring pool, with `GenFlowStructuring(reasoningOutput)`
  (`backend/llm/prompt/gen_flow_structuring.qtpl`: "Extract the flow
  session from the reasoning below into the provided JSON schema…
  copy IDs verbatim… Map [FN] markers to fact_indices"). Parameters:
  **temperature 0.0, maxTokens 3000, schema `FlowSessionSchema`
  strict, timeout 90 s, no effort** (comment in code: "2.5-flash-lite
  has thinking off by default and this stage only transcribes… keep
  it deterministic"). The schema (`backend/model/flow_session.go:19-33`)
  is generated from `encoder.JSONSchema(flowSessionLLMOutput{})`,
  `Strict: true`: `name`, `description`, `fact_indices`, `poses[]`
  (`exercise_id`, `duration`, `rest`).
- The output is unmarshalled into `flowLLMOutput`
  (`provider.go:210-217`) and mapped into a `FlowSession` with poses
  in JSONB (`provider.go:280-288`).

Numbers per flow attempt: **2 LLM calls** (1 reasoning + 1
structuring). The structuring input is the whole reasoning output (up
to ~10,000 tokens) plus its system prompt: the second stage re-pays
in input almost everything the first stage generated.

Retry: none _inside_ `GenFlow`. A reasoning failure (error/empty), a
structuring failure (error), or invalid JSON fails the whole `GenFlow`
(`provider.go:247-278`, errors `ErrLLMQuery` / `ErrLLMUnmarshal`).
The retry is at service level (`backend/service/flow.go:119-141`,
`maxFlowRetries = 2`): **up to 3 full attempts = up to 6 LLM calls**,
each attempt with a `CorrectionHint` ("LLM query failed: …") and
reuse of the same model (`LastReasoningModel` /
`LastStructuringModel`, `provider.go:194-200`).

Dead constant: `maxStructuringRetries = 1` is declared
(`provider.go:60`) but **never used** anywhere in the backend. There
is no targeted retry of the structuring stage.

No context: `GenFlow` takes no `context.Context` (unlike
`GenTrainingDAG`): a flow generation cannot be cancelled by the user;
`queryOpts.ctx` is nil.

Validation happens service-side, _after_ both LLM calls
(`service/flow.go:144-250`): 4–40 poses; `duration > 0`; every
`exercise_id` in the retrieved pool (with canonical hyphen/underscore
normalization); total duration within ±25% of the target — if under,
retry with CorrectionHint; if over, **deterministic proportional
reduction** of the holds (clamp ≥ 10 s), and retry only if still over.
Then hydration of names/details from the knowledge DB, `fact_indices`
→ `references`, actual muscles from the poses.

Callers: a single synchronous path, `POST /flow` →
`service.GenerateFlow` (`backend/handler/flow.go:27`). **No
background generation for the flow** (spec 012 covers the training
only). On `ErrMalformedFlow` the handler answers 503 with
`Retry-After: 3`. Persistence: `database.DB.Create(session)` with a
`Trajectory{Steps}` attached (`service/flow.go:262-273`); the two
steps are named `REASONING` and `STRUCTURE`
(`model/llm_step.go:11-12`).

Tests today: `backend/llm/coverage_test.go:205-265` (`TestGenFlow`
with stubbed reasoning + structuring, asserts 2 steps and the name;
`TestGenFlowFailures`, 4 stubbed sub-cases: reasoning error, empty
reasoning, structuring error, invalid JSON — all must fail). They
verify only error propagation, **no real failure rate**. Prompt
coverage only checks the templates differ between rich and thin
input. Service tests use HTTP stubs routed on system-prompt strings
(`service/main_test.go:255-292`, `handler/main_test.go:252-290`).
**There is no integration test for the flow**: `dag_integration_test.go`
covers only `GenTrainingDAG`.

#### The training DAG: what the flow would reuse

`backend/llm/dag.go:33-46` (`dagStepOrder`), `GenTrainingDAG` at
`dag.go:81-460`. **STRUCTURE is deterministic and costs zero calls**:
"structure is a progress-only stage: the load node already emits
structured output, so no dedicated step row is persisted for it"
(`dag.go:447-449`); assembly is `assembleTraining`
(`dag.go:3070-3102`), a pure mapping of load + creative + strategy →
`model.Training`.

| Node (step)                        | Type                                                                                        | Calls   | Output                            |
| ---------------------------------- | ------------------------------------------------------------------------------------------- | ------- | --------------------------------- |
| `DERIVE_PARAMS` (free prompt only) | **Jev** (`dag.go:621`) + deterministic                                                      | 1 Jev   | `DerivedParams`                   |
| `ANALYZE_RECOVERY`                 | **Jev** (`dag.go:2048`) or deterministic short-circuit                                      | 0–1 Jev | `HealthAssessment`                |
| `REVIEW_HISTORY`                   | **Jev** (`dag.go:1690`) + deterministic signal extraction                                   | 1 Jev   | `HistoryAnalysis`                 |
| `CHECK_CONSTRAINTS`                | **Jev** (`dag.go:1900`) over fixed vocabularies                                             | 1 Jev   | `ConstraintExtraction`            |
| `PICK_TYPE`                        | **Jev** (`dag.go:2453`) or deterministic                                                    | 0–1 Jev | sets `req.Type`, filters the pool |
| `PICK_STRATEGY`                    | **LLM reasoning** (`dag.go:2093`: temp 0.3, maxTokens 3000, effort low, 60 s)               | 1 LLM   | `Strategy`                        |
| `TARGET_MUSCLES`                   | **Jev** (`dag.go:2172`) + deterministic mapping                                             | 1 Jev   | `MuscleTargeting`                 |
| `SELECT_EXERCISES`                 | **LLM reasoning** (`dag.go:2578`: temp 0.5, maxTokens 4000, topP 0.9, effort low, 90 s)     | 1 LLM   | `ExerciseSelection`               |
| `PROGRAM_LOAD`                     | **LLM reasoning** (`dag.go:2999`: temp 0.2, maxTokens 6000 / 12000, effort medium, 90 s)    | 1 LLM   | `LoadProgramming`                 |
| `WRITE_COPY`                       | **LLM reasoning** (`dag.go:3056`: temp 0.8, maxTokens 1500, topP 0.9, effort minimal, 30 s) | 1 LLM   | `CreativeCopy`                    |
| `STRUCTURE`                        | **Deterministic**                                                                           | 0       | `assembleTraining`                |

Per training generation (auto, no free text): **4 LLM + up to 5 Jev**
(+1 Jev with derivation). Jev nodes have no fallback: "an
unreachable or incoherent decision model fails the node, and with it
the generation" (`dm.go:40-45`).

What matters for the flow:

- **The DAG's LLM nodes already emit JSON directly**, with no
  structuring and no strict schema: `extractJSON` (strip code-fence +
  matching bracket, `dag.go:3102-3164`) + `json.Unmarshal`; an error
  fails the node (`"strategy/exercises/load/creative unmarshal"`,
  `dag.go:2103, 2586, 3007, 3064`).
- **Deterministic safety nets between nodes**, absent in the flow:
  `filterContraindicatedExercises`, `enforceExplicitPins`,
  `ensureMuscleCoverage`, `ensureTargetedMuscleCoverage`,
  `enforceMuscleCoverage`, `filterContraindicatedActivities`,
  `normalizeBlockActivityOrder` (`dag.go:271-460`). The flow has **no
  deterministic contraindication filter**: safety lives only in the
  prompt text ("never program poses contraindicated by injuries").
- **Per-step validation and targeted retry**: every node fails with
  its own error; the training service passes `RetryFeedback` only to
  the selection/load nodes (`dag.go:66-77`). The flow regenerates
  everything from scratch instead.
- **Why-trail**: `buildWhyTrail` reads the reasons from the recorded
  trajectory steps, never recomputed (`pipeline/types.go`,
  `dag.go:399-413`); the flow has nothing of the kind.

#### Production evidence: the structuring stage buys nothing measurable

Production trajectories, queried read-only 16/12/2026:

- **`flow_sessions`: 1 single row in the whole history** — the only
  flow generation ever recorded, **22/03/2026**, duration 510 s,
  models `google/gemini-2.0-flash-001` (reasoning) and
  `google/gemini-2.0-flash-lite-001` (structure), **empty usage
  fields** (old schema, no tokens/costs/latencies). Zero flow
  generations since March, zero with the current model (Limen
  `tiro/vigor`), zero with the current strict schema.
- **Errors over 161 trajectories: 8** — 5 `generation cancelled`, 3
  `validation_error` (1 duration_mismatch, 1 invalid_exercise, 1
  mode_mismatch). **Zero LLM query errors, zero unmarshal errors,
  zero structuring errors** in the whole production history. The 37
  existing `STRUCTURE` steps are almost all from the old monolithic
  `GenTraining`.
- In production today **the two pools are already the same model**:
  `inventory/host_vars/lobster.yml:485-492` —
  `openrouter_reasoning_models: []`, `openrouter_structuring_models:
[]`, `openai_reasoning_model: tiro/vigor`,
  `openai_structuring_model: tiro/vigor` (Limen). The "model
  variation" P1g drops is already zero in production: only the extra
  call remains.

So: **the structuring failure/reject rate for the flow is not
measurable (n=1, success)**. There is no evidence the second pass
ever saved a flow. Against that, there is evidence the single pass
works: the DAG nodes (load/strategy/exercises/creative) emit JSON
directly for months with no recorded unmarshal error — without a
strict schema, with `extractJSON` alone.

Caveat on the sample: 161 trajectories are few and almost all
training; the absence of JSON failures does not prove none will
happen on the flow. It is the only available evidence and it all
points the same way.

### Hypothesis challenge

Hypothesis: rewriting GenFlow as a DAG with a single model improves
safety (deterministic contraindication filter), observability
(trajectories per node, targeted retry, why-trail), and
maintainability (one model pool, one pipeline shape) without losing
generation quality — and the structuring pass buys nothing the DAG
cannot provide otherwise.

Evidence for the hypothesis:

- Zero structuring/unmarshal errors in production history; one flow
  generation ever; both stages already the same model in production.
  The pass to remove has no measured value.
- The DAG already proves direct JSON emission works at scale, and it
  proves the deterministic contraindication filter works — the flow's
  missing safety net is the one real qualitative gain, on safety.
- The node structure (per-step validation, targeted retry, why-trail)
  is strictly superior to the 2 opaque steps today: today a single
  wrong ID regenerates everything from scratch.

Evidence against the hypothesis, and risks:

- **There is no flow baseline to not regress against**: 1 generation
  in 9 months, no eval, no quality metric. The rewrite does not fix a
  measured flow problem; it is an architectural investment, and
  qualitative parity (especially the explicit chain-of-thought on
  sequencing and safety) must be **demonstrated with a new eval
  before/after**, not assumed. Without an eval, the main risk (loss
  of explicit reasoning) is invisible.
- The strict schema must move to the single emitting call, not be
  thrown away with structuring: it is the only strong structural
  guarantee the flow has today, and moving it costs zero.
- The economic gain is nil in production (Limen $0) and the latency
  gain is real but modest (the flow is almost unused: 1 generation in
  9 months). The real priority of the work is safety (contraindication
  filter) and observability, not saving calls.
- A DAG has structurally **more** calls than 2 stages. Selling the
  rewrite as "fewer calls" is false; the expected improvement is
  quality (reject rate, duration adherence, muscle coverage, prompt
  adherence), with non-regression caps on cost and latency. The spec
  says so explicitly, or its target is unreachable by construction.

Alternatives considered:

- Keep the two stages but force a single model on both (drop only the
  model variation, keep the structuring call). Rejected as the
  end state: it keeps the extra call and its re-input of ~10k tokens
  for a pass with no measured value, and it keeps the opaque 2-step
  shape. It stays valid as a **measurement control**: the flow
  "before" baseline must be measured already at a single model (same
  model on both stages), so the before/after comparison isolates the
  DAG effect from the model change.
- Keep structuring as a verification pass (reasoning emits JSON,
  structuring checks it). Rejected: it reintroduces the second call
  for a check the service-side validation already performs (IDs in
  pool, 4–40 poses, duration ±25%), and no production evidence shows
  the check catching anything.
- Minimal change: drop structuring only, single reasoning call
  emitting JSON directly, no DAG. Rejected: it would keep the flow
  without a contraindication filter, without per-node trajectories,
  and without targeted retry — the three gains the DAG exists to
  provide. The single-call shape is the fallback if the DAG proves
  too heavy in plan, not the design.

Outcome: build the flow DAG as designed below; measure the flow
"before" first (User Story 4); keep the strict schema on the emitting
call; preserve the creative high-temperature node; and judge the
rewrite on the metrics of User Story 6, not on call count.

## Proposed design (to ratify, not decided here)

### Flow DAG node list

The flow DAG reuses the training DAG's Jev nodes where the input
exists, and adds flow-specific LLM nodes. Proposed order (final order
is plan's, not spec's):

| #   | Node (step)         | Type                                          | Reuse / new                                                                                                                                                                                   |
| --- | ------------------- | --------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `ANALYZE_RECOVERY`  | **Jev**                                       | Reuse from training; skipped (deterministic short-circuit, modifier 1.0) when no health snapshot                                                                                              |
| 2   | `REVIEW_HISTORY`    | **Jev**                                       | Reuse; reads recent flows and trainings (today the flow resolves recent muscles with a raw 72h query, `service/flow.go:52-72`)                                                                |
| 3   | `CHECK_CONSTRAINTS` | **Jev**                                       | Reuse; contraindicated patterns over the fixed vocabularies — the safety input the flow lacks today                                                                                           |
| 4   | `TARGET_MUSCLES`    | **Jev**                                       | Reuse; target muscles from the request + history                                                                                                                                              |
| 5   | `SELECT_POSES`      | **LLM reasoning**                             | New; pose IDs + order, from the filtered pool, low temperature                                                                                                                                |
| 6   | `PROGRAM_FLOW`      | **LLM reasoning, `FlowSessionSchema` strict** | New; durations and rest per pose + `fact_indices`; this is the call that emits the final JSON — the strict schema moves here from the deleted structuring stage                               |
| 7   | `WRITE_COPY`        | **LLM reasoning, temp 0.8**                   | Reuse of the training pattern (`dag.go:3056`); name (3–4 words) + description — the creative high-temperature node is preserved, not flattened into the low-temperature emit                  |
| 8   | `STRUCTURE`         | **Deterministic**                             | Same semantics as training: progress-only, no persisted step row; `assembleFlow` maps program + copy → `FlowSession`, applies the deterministic contraindication filter and the duration trim |

Deterministic safety nets, applied between nodes (training pattern,
`dag.go:271-460`): filter contraindicated poses out of the selection
before programming (the flow's new safety guarantee); enforce the
explicit muscles/prompt pins; enforce the 4–40 pose count. The
service-side validation (`service/flow.go:144-250`: 4–40 poses, IDs in
pool, total duration ±25%, proportional trim when over) **stays as
the rejection gate** after the DAG, unchanged.

Chain-of-thought: the current reasoning prompt asks for explicit
5-step thinking _in the output_. In the DAG that thinking moves into
the reasoning tokens (effort) of the SELECT_POSES / PROGRAM_FLOW
calls and into the node prompts — not into a free-text field the
emitting call must also produce. If a node must emit JSON, its
thinking stays in reasoning tokens, never in the JSON. (How the CoT
is preserved is Q-007.)

CorrectionHint routing: the service retry loop (`maxFlowRetries = 2`)
stays, but the hint goes to the **failed node only** (training
pattern: `RetryFeedback` to selection/load), not to a full
regeneration. The retry pins the single model (or no model), since
`LastReasoningModel` / `LastStructuringModel` lose their meaning.

Context: `GenFlow` gains a `context.Context` parameter, aligned with
`GenTrainingDAG`, so a flow generation becomes cancellable (Q-004).
That changes cancellation semantics from today (fixed 120 s / 90 s
timeouts, no cancellation); the change is explicit, not incidental.

### What dies

- `StageStructuring`, `structuringProviders`, `maxStructuringRetries`
  (already dead), the `StageStructuring` branch of `getLLM`
  (`provider.go:57-65, 157-191`).
- `ValidateProviders` structuring check (`provider.go:163-165`): the
  backend must start with the reasoning pool alone. **Order matters:
  this is the first file touched**, before any env removal — otherwise
  the backend stops starting (`main.go:35-37`).
- Registration: `openrouter.go:41-53`
  (`OPENROUTER_STRUCTURING_MODELS`), `openai.go:35-43`
  (`OPENAI_STRUCTURING_ENDPOINT` / `OPENAI_STRUCTURING_MODEL`).
- `FlowGenerationRequest.LastStructuringModel` (`provider.go:201`) and
  its uses in `service/flow.go` (retry pinning).
- Prompt: `gen_flow_structuring.qtpl` + generated `.qtpl.go`, and
  `FlowSystem()` (`system_flow.qtpl:28`). The `.qtpl` files are
  generated by `qtc`: deleting the `.qtpl` requires regenerating the
  `.qtpl.go`, or the orphaned generated file stays compiled.
- The schema application moves, not dies: `openai.go:112-127`
  (`response_format: json_schema`) applies to the PROGRAM_FLOW node
  instead of the structuring stage.

### Config removal

- In-repo: `docker-compose.yml:88-89, 96` (commented
  `OPENAI_STRUCTURING_*`, live `OPENROUTER_STRUCTURING_MODELS`),
  `.github/workflows/push.yml:159-160, 173-174` (structuring env in
  two job envs), `backend/main_test.go:40-42, 97-100` (stage 3/4),
  `knowledge/main_subprocess_test.go:27-28` (controlled-vars list).
- Imperium (to verify there, not read here): `openrouter_structuring_models`
  and the `OPENAI_STRUCTURING_ENDPOINT` / `OPENAI_STRUCTURING_MODEL`
  pair in `inventory/host_vars/lobster.yml` and the vigor role. In
  production both stages are already the same host and model
  (`https://ai.davidepucci.it`, `tiro/vigor`): removing the structuring
  pair removes a duplicate, not a distinct endpoint. Deploy order is
  Q-006: code first (tolerates missing structuring envs), env removal
  after.

### Compatibility

- `model.FlowSession` **unchanged**: `Poses` JSONB, `Trajectory`,
  `AfterFind` → `Summarize()` sums usage over any loaded step,
  regardless of name. Historical flow sessions stay valid with no
  migration; their 2-step trajectories stay readable.
- HTTP/app: **nothing changes**. `POST /flow` returns the whole
  `FlowSession` and exposes neither steps nor models
  (`handler/flow.go`, `handler/dto/flow.go`, `app/lib/services/
flow_service.dart`). No app code branches on step names (verified:
  no `"REASONING"` / `"STRUCTURE"` branch in `app/lib`).
- Trajectories: 2 fixed steps → N variable steps (training pattern:
  compact positions over executed nodes only). Anyone asserting
  `len(steps) == 2` breaks (see test rewrites below). The "same two
  steps" illusion is **not** preserved: an explicit fold would hide
  the traceability the DAG exists to provide.
- `model.LegacyPrompt` (`model/llm_step.go:36-74`): with all new nodes
  as non-STRUCTURE LLM steps, it concatenates them into `Reasoning`
  and leaves `Structuring` empty. The retry pinning reads
  `LastReasoningModel` from the first node. If a flow DAG node were
  named `STRUCTURE`, it would be excluded from the reasoning fold
  (Q-003): the proposal is that **no flow DAG node is named
  STRUCTURE** — the deterministic assembly step is progress-only,
  exactly like the training DAG.
- Errors: the `(structuring stage)` and structuring `ErrLLMUnmarshal`
  classes disappear; per-node errors arrive (`"<nodo> node: %w"`,
  training pattern). `service/flow.go` maps LLM errors only into a
  generic `CorrectionHint` and then `ErrMalformedFlow` — no handler
  changes downstream.
- `service/training.go` events carry `StructuringModel` from
  `legacy.Structuring.Model`; it is already empty for the training
  DAG, and the flow emits no such events. No change.

## User Scenarios & Testing

### User Story 1 - A flow generated by the DAG, same FlowSession out (Priority: P1)

The user asks for a flow (duration, muscles, free prompt) and gets a
valid `FlowSession` back, generated by DAG nodes instead of two
opaque stages, through the same `POST /flow` endpoint.

**Why this priority**: This is the rewrite. If the endpoint contract
changes, the app breaks.

**Independent Test**: Generate the same request with the old GenFlow
and the new flow DAG (same single model) and compare the returned
`FlowSession` shape: same fields, valid poses, valid JSON. The
contents differ (LLM output varies); the contract does not.

**Acceptance Scenarios**:

1. **Given** a flow request (duration 20, muscles, free prompt),
   **When** it is generated, **Then** `POST /flow` returns a
   `FlowSession` with 4–40 poses, every `exercise_id` in the pool,
   total duration within ±25% of the target, name and description
   present.
2. **Given** a flow request, **When** it is generated, **Then** the
   persisted trajectory has one step row per executed DAG node (no
   `REASONING`/`STRUCTURE` 2-step shape), positions compact, each
   step with model, usage, and latency.
3. **Given** a flow request, **When** generation fails at one node,
   **Then** the error names the node, the service retries with the
   CorrectionHint routed to that node only, and a failure of the
   emit node does not re-run the Jev nodes.
4. **Given** the historical flow session (22/03/2026), **When** it is
   read after the rewrite, **Then** it loads unchanged, with its
   2-step trajectory readable.

### User Story 2 - Safety: contraindicated poses excluded by construction (Priority: P1)

A user with a declared injury or limitation gets a flow that never
contains a contraindicated pose — not because the model remembered
the prompt, but because a deterministic filter removed it.

**Why this priority**: This is the one real qualitative gain of the
rewrite. Today safety lives only in prompt text; the DAG makes it
structural.

**Independent Test**: Request a flow with a declared contraindication
covering poses in the pool, run it 3 times, and check no generated
flow contains a contraindicated pose in any repetition.

**Acceptance Scenarios**:

1. **Given** a declared shoulder injury, **When** a flow is
   generated, **Then** no pose with a contraindicated shoulder
   pattern appears in the emitted flow, in any of 3 repetitions.
2. **Given** a contraindicated pose that the selection node picks
   anyway, **When** the deterministic filter runs, **Then** the pose
   is removed before programming and the flow is re-balanced (pose
   count and duration still within bounds), never silently short.
3. **Given** a request where every candidate pose for a muscle is
   contraindicated, **When** the flow is generated, **Then** the
   generation fails loudly with a recorded reason instead of
   returning a flow that violates the constraint or an empty flow.
4. **Given** the old GenFlow, **When** the same contraindication
   request runs, **Then** the comparison is recorded (baseline of
   User Story 4): how often the old prompt-only safety let a
   contraindicated pose through, if ever.

### User Story 3 - Single model, no structuring pool (Priority: P1)

The backend starts and generates flows with the structuring pool
gone — no env, no check, no stage, no second call.

**Why this priority**: This is the convergence Davide decided. A
leftover reference kills the process (`log.Fatal`) or blocks startup
(`ValidateProviders`).

**Independent Test**: Start the backend with the structuring env vars
absent and generate a flow and a training; confirm startup succeeds
and both generate. Grep the backend for `StageStructuring`: zero
occurrences (excluding historical specs).

**Acceptance Scenarios**:

1. **Given** the structuring env vars absent,
   **When** the backend starts, **Then** `ValidateProviders`
   succeeds and the process reaches listen.
2. **Given** the rewritten code, **When** it is searched for
   `StageStructuring`, `structuringProviders`,
   `OPENROUTER_STRUCTURING_MODELS`, `OPENAI_STRUCTURING_ENDPOINT`,
   **Then** there are zero occurrences in `backend/` (code, config,
   and tests), except a recorded note if a historical test name
   must keep the word.
3. **Given** a flow generation, **When** its trajectory is inspected,
   **Then** every LLM step names the single model; no step names a
   structuring model.
4. **Given** the CI workflow, **When** it runs, **Then** no job sets
   structuring env vars, and the backend test stage passes with
   reasoning-only configuration.

### User Story 4 - The flow "before" is measured first (Priority: P1)

Before implementation, the current GenFlow is measured on a fixed
mini-eval, so the rewrite has a "before" to not regress against and
to improve upon.

**Why this priority**: The investigation found n=1 in production and
no flow eval at all. Without this story, Davide's test rule cannot
be applied to this cycle — the targets would be guesses.

**Independent Test**: Run the mini-eval grid (below) against the
current GenFlow forced to a single model on both stages, record the
metrics, and confirm the numbers are reproducible across two runs
within the stated tolerance.

**Acceptance Scenarios**:

1. **Given** the mini-eval grid (durations 10/20/30/45/60 × muscles
   none / 1 / 2 × prompt none / free / conflict, ~15–20 cells × 3
   repetitions), **When** it runs against the current GenFlow,
   **Then** it records per cell: LLM calls, total tokens, validation
   reject rate, final failures, duration adherence, muscle coverage,
   prompt adherence, latency.
2. **Given** the "before" measurement, **When** it is taken,
   **Then** it is taken already at a single model (same model on
   both stages), so the before/after comparison isolates the DAG
   effect from the model change. A "before" measured with two
   different models is not comparable with the single-model "after".
3. **Given** the "before" numbers, **When** they are recorded,
   **Then** the provisional targets of User Story 6 are replaced by
   anchored targets (metric, baseline value, target value) before
   implementation starts. A target without all three is incomplete.
4. **Given** production usage, **When** the flow is used in the 30
   days after deploy, **Then** the same metrics are read from
   trajectories and logs and compared with the eval "after".

### User Story 5 - Trajectories per node, targeted retry, why-trail (Priority: P2)

Each flow generation leaves a per-node trajectory a human can
inspect, retries only the failed node, and explains itself from the
recorded steps.

**Why this priority**: Observability is the second gain of the DAG,
after safety. It is P2 because it serves debugging and the why-trail,
not the generated flow itself.

**Independent Test**: Generate a flow, open its trajectory, and trace
every pose back to the node that chose it and every decision back to
the Jev node that made it, without re-reading the model output.

**Acceptance Scenarios**:

1. **Given** a generated flow, **When** its trajectory is read,
   **Then** every node that ran has a step row with input summary,
   output, model, usage, and latency.
2. **Given** a node failure mid-generation, **When** the service
   retries, **Then** only the failed node re-runs; Jev nodes and
   completed LLM nodes are not re-executed.
3. **Given** a generated flow, **When** the why-trail is built,
   **Then** it reads the reasons from the recorded steps (never
   recomputed) and names the deciding factor per pose group.
4. **Given** a flow generation, **When** the user cancels it,
   **Then** the generation stops (Q-004: only if ctx is adopted)
   and no partial session is persisted.

### User Story 6 - The test rule, with numbers (Priority: P1)

The cycle defines, before implementation, which non-regression tests
and which expected-improvement tests it must pass, with numeric
targets anchored to the User Story 4 baseline.

**Why this priority**: Davide's test rule (16/12) is the acceptance
criterion of this cycle. The targets below are provisional until
User Story 4 anchors them — the spec says so instead of inventing
numbers.

**Independent Test**: Take each target and check it names a metric, a
baseline value, and a target value. A target without all three is
incomplete and blocks implementation.

**Acceptance Scenarios**:

1. **Given** the training suite (18/18 green on 16/12),
   **When** this cycle lands, **Then** it stays 18/18: no
   regression on any training invariant (pins, exclusions,
   type/flag pool limits, article programs, recovery/history
   shaping, density band).
2. **Given** the flow service tests (5 existing tests),
   **When** this cycle lands, **Then** they pass with the updated
   stubs (new node system prompts): success, validation, failure
   modes, fallback muscles, failure branches; `ErrMalformedFlow`
   still maps to 503 + `Retry-After: 3`.
3. **Given** the flow integration grid (new, build tag
   `integration`, durations 10/20/30 × muscles × prompt,
   12 cells × 3 repetitions — recalibrated from 10/20/30/45/60 by
   the duration follow-up of 17/12/2026, the 45/60 cells are unreal
   under the 10–30 minute flow cap), **When** it runs after the
   rewrite, **Then** it records M1–M9 below per cell, with
   deterministic asserts (4–40 poses, IDs in pool, duration,
   muscle coverage, valid JSON).
4. **Given** the metrics, **When** before and after are compared on
   the same grid, **Then** the non-regression caps hold (M2 tokens
   ≤ baseline × 1.3, M3 cost ≤ baseline × 1.3, M9 p90 latency ≤
   60 s) and the improvements hold (M4 validation reject rate ≤
   50% of before, M5 zero final `ErrMalformedFlow` in the eval
   set, M6 p90 duration deviation ≤ 15% with ≥ 80% within ±15%
   without trim, M7 ≥ 95% of flows covering all requested muscles,
   M8 ≥ 90% prompt-wins or surfaced conflict with zero silent
   wins). M2/M3 hold only on a provider that reports token usage:
   on a provider that reports none (Limen reports 0 tokens on
   every step) they read 0 by construction and the caps do not
   apply. M1 (calls per flow) is reported, never gated on "fewer
   than before": a DAG has more calls than 2 stages by
   construction.
5. **Given** the unit coverage gate (90% minimum), **When** this
   cycle lands, **Then** every touched package (`llm`, `service`,
   `model`) stays ≥ 90%, and every new DAG node has a fake-LLM
   unit test (happy path + bad JSON + provider error).

### Edge Cases

- What happens when every candidate pose for a requested muscle is
  contraindicated? Loud failure with a recorded reason (User Story
  2.3), never an empty or violating flow.
- What happens when the emit node returns invalid JSON? The node
  fails with its own error and only that node retries (up to the
  service retry cap); the Jev nodes do not re-run.
- What happens when the user cancels mid-generation? Depends on
  Q-004: with ctx, the generation stops and nothing partial is
  persisted; without ctx, the current fixed-timeout behavior stays.
- What happens to a flow requested with a duration outside 5–90
  minutes? Service validation rejects it before any LLM call, as
  today (`ErrDurationOutOfRange`).
- What happens when the pool has no pose for a requested muscle?
  Same as today: fallback to the full catalog muscles
  (`misc_coverage_test.go` behavior), recorded in the trajectory.
- What happens to `LegacyPrompt` when the flow DAG has N steps?
  Non-STRUCTURE steps concatenate into `Reasoning`, `Structuring`
  stays empty; the retry pins the first node's model (Q-003).

## Requirements

### Functional Requirements

- **FR-001**: `GenFlow` is replaced by a flow DAG with the node list
  of §"Proposed design", reusing the training Jev nodes
  (`ANALYZE_RECOVERY`, `REVIEW_HISTORY`, `CHECK_CONSTRAINTS`,
  `TARGET_MUSCLES`) and adding flow LLM nodes (`SELECT_POSES`,
  `PROGRAM_FLOW` with `FlowSessionSchema` strict, `WRITE_COPY`) plus
  deterministic `STRUCTURE` assembly.
- **FR-002**: The flow DAG emits a `FlowSession` identical in shape
  to today's (`Name`, `Description`, `FactIndices`, `Poses` JSONB)
  through the unchanged `POST /flow` endpoint.
- **FR-003**: A deterministic contraindication filter removes
  contraindicated poses between selection and programming; a
  contraindicated pose never reaches the emitted flow.
- **FR-004**: The strict schema (`FlowSessionSchema`, `Strict: true`)
  is applied to the emitting node call (`PROGRAM_FLOW`), not dropped
  with the structuring stage.
- **FR-005**: `StageStructuring` and the structuring pool are removed
  from code, config, and tests: zero occurrences in `backend/` after
  the change (excluding historical specs); the backend starts with
  the reasoning pool alone.
- **FR-006**: The service retry loop retries the failed node only,
  with the CorrectionHint routed to it, pinning the single model;
  up to 3 attempts total, as today.
- **FR-007**: The service-side validation gate (4–40 poses, IDs in
  pool, total duration ±25% with proportional trim when over)
  stays unchanged after the DAG.
- **FR-008**: A new flow integration test (build tag `integration`,
  same pattern as `dag_integration_test.go`) runs the mini-eval grid
  (durations 10/20/30/45/60 × muscles × prompt, ~15–20 cells × 3
  repetitions) against a real model and records M1–M9 per cell.
- **FR-009**: The flow "before" baseline (User Story 4) is measured
  before implementation, already at a single model, and the
  provisional targets of User Story 6 are anchored to it (metric,
  baseline value, target value) before implementation starts.
- **FR-010**: Historical flow sessions load unchanged; their 2-step
  trajectories stay readable; no migration.

### Key Entities

- **FlowSession**: A generated yoga/mobility session (`Name`,
  `Description`, `FactIndices`, `Poses` JSONB with `exercise_id`,
  `duration`, `rest`). Unchanged by this cycle.
- **Flow DAG trajectory**: One step row per executed node (Jev
  decision, LLM reasoning, deterministic assembly), with model,
  usage, latency. Replaces the 2-step `REASONING`/`STRUCTURE` shape.
- **Flow eval cell**: A grid request (duration × muscles × prompt)
  with structured expected parameters and recorded M1–M9 metrics.
  No expected flow attached (no golden).

### Non-Functional Requirements

- **NFR-001**: No generation code for the training DAG changes in
  this cycle except shared helpers the flow DAG reuses; the 18/18
  training suite stays green.
- **NFR-002**: The scorer for the flow eval is deterministic: the
  same trajectories scored twice give identical numbers. No LLM
  call inside the scorer.
- **NFR-003**: The full flow eval grid runs deliberately or
  overnight, never on every push; CI runs unit tests only (the
  integration grid is `workflow_dispatch`, as spec 017 Q-002).
- **NFR-004**: No credential is stored in the repository and no secret
  value appears in any report. Test credentials follow spec 017
  Q-001 (road B OpenRouter for CI, road A Limen only local).
- **NFR-005**: The single model is one model for all flow nodes; no
  per-node model variation is introduced by this cycle.

## Success Criteria

### Measurable Outcomes

- **SC-001**: A flow generated by the DAG returns a valid
  `FlowSession` through the unchanged `POST /flow` endpoint
  (User Story 1).
- **SC-002**: Zero contraindicated poses in any generated flow of
  the eval set, across 3 repetitions per cell (User Story 2).
- **SC-003**: The backend starts and generates flows and trainings
  with zero structuring references in `backend/` (User Story 3).
- **SC-004**: The flow "before" baseline is recorded with metric,
  baseline value, and target value per metric before implementation
  (User Story 4).
- **SC-005**: The training suite stays 18/18 and the flow service
  tests pass with updated stubs (User Story 6.1–6.2).
- **SC-006**: On the same eval grid, validation reject rate is at
  most half the "before", zero final `ErrMalformedFlow`, p90
  duration deviation ≤ 15%, ≥ 95% of flows cover all requested
  muscles, ≥ 90% prompt-wins or surfaced conflict with zero silent
  wins (User Story 6.4, targets anchored by User Story 4).
- **SC-007**: Unit coverage stays ≥ 90% on every touched package
  (User Story 6.5).

## Assumptions

- The single model is the production model (Limen `tiro/vigor`)
  for the flow DAG nodes; tests use road B (OpenRouter Gemini)
  per spec 017 Q-001. Davide confirms the model identity (Q-001).
- The Jev nodes are reused as-is from the training DAG, with the
  same question batteries and thresholds; no new Jev battery is
  designed in this cycle.
- The flow stays synchronous (`POST /flow` waits for completion);
  no background generation is introduced for the flow in this cycle.
- The service-side validation (4–40 poses, ±25% duration, ID in
  pool) is the correct rejection gate and does not change.
- The flow eval grid (~15–20 cells × 3 repetitions) is small enough
  to run deliberately; it is not the 106-cell training grid of spec 017.
- Imperium-side env removal (lobster.yml, vigor role) is a separate
  deploy step after the code tolerates missing structuring envs;
  Davide or the deployer confirms the sequencing (Q-006).

## Open questions (to ratify, not decided here)

RESOLVED by Davide 16/12/2026 (ratification):

- Q-001 RESOLVED: single model only, the production one (Limen `tiro/vigor`) for
  all flow DAG nodes; road B (OpenRouter Gemini) for the integration tests per
  spec 017 Q-001.
- Q-002 RESOLVED: as many nodes as possible — separation of concerns, focused
  model attention per node. Pose selection (`SELECT_POSES`) and programming
  (`PROGRAM_FLOW`) stay separate nodes, and further splits follow the same rule.
- Q-005 RESOLVED: no baseline pre-step as a gate. Implementation starts with
  the provisional targets; the flow "before" is measured as part of verify,
  not as a hold. Full on, no reservations.
- Q-006 RESOLVED: ignore deploy phasing and temporary retro-compatibility.
  Full switch to the new code: structuring envs removed together with the code
  deploy, no tolerance-first step, no temporary fallback.
- Q-003 (delegated to plan): `StepStructure` semantics. Proposal: no flow DAG node is
  named `STRUCTURE` — deterministic assembly is progress-only, like
  the training DAG — so `LegacyPrompt` folds all LLM steps into
  `Reasoning` and `Structuring` stays empty. Alternative: keep a
  persisted `STRUCTURE` step row for the assembly. The choice
  changes `LegacyPrompt` behavior and the trajectory shape.
- Q-004 (delegated to plan): Context and cancellation. Proposal: `GenFlow` gains a
  `context.Context` parameter, aligned with `GenTrainingDAG`, so a
  flow generation becomes cancellable. That changes cancellation
  semantics from today (fixed timeouts, no cancellation).
- Q-007 (delegated to plan): Chain-of-thought preservation. The current reasoning prompt
  asks for explicit 5-step thinking in the output. In the DAG the
  thinking moves into reasoning tokens (effort) and node prompts.
  Is that sufficient, or does the emit node need an explicit
  thinking field in its JSON? Plan decides with the baseline eval;
  if the eval shows sequencing regressions, the thinking field is
  added.

## Conflicts and decisions to open in plan

1. **Constitution, Generation Integrity.** A change to the generation
   pipeline is evaluated against the full generation trajectory, not
   a single node or output. This cycle changes the flow generation
   pipeline; the flow eval grid (User Story 6) is the instrument for
   that evaluation. No conflict: the cycle adds the instrument before
   changing the pipeline.
2. **Constitution, Data Compatibility.** Production data is a
   contract. `FlowSession` is unchanged and historical sessions load
   with no migration. The trajectory shape changes (2 steps → N
   steps), which is additive in content (more rows, new names) and
   is recorded here as a decision, not a migration.
3. **Constitution, Tests and the Coverage Gate.** Unit tests live next
   to the code they cover; integration tests live separately and carry
   their build tag. The new flow integration test follows
   `dag_integration_test.go` (build tag `integration`, never on every
   push). The 90% unit coverage minimum still applies to the new
   code.
4. **The flow has no baseline.** Spec 017 measures only the training.
   This cycle measures its own "before" (User Story 4) instead of
   borrowing the training baseline: flow numbers and training numbers
   are different instruments and are never compared with each other.
5. **Credentials.** No credential is stored in the repository and no secret
   value appears in any report. Test credentials follow spec 017
   Q-001 (road B OpenRouter, road A Limen only local with the vault
   token).
6. **"Fewer calls" is not the goal.** A DAG has structurally more
   calls than 2 stages. The cycle is judged on quality metrics
   (reject rate, duration adherence, muscle coverage, prompt
   adherence) with non-regression caps on cost and latency — not on
   call count. If Davide wants call count as a goal, the design
   (Q-002, single emit node) must change.

## Follow-up: duration-scaled pose selection (17/12/2026)

Davide's decision on the non-converging eval: fix the duration
first, then decide whether to merge. The eval showed the new DAG
rejects 61% of flows (35% before), all for duration emitted short:
`SELECT_POSES` picks 12–24 poses almost regardless of duration,
the program node emits about 74s per pose, and with 18 poses the
30-minute target is unreachable by construction (18×60s holds +
17×15s rests = 1335s, below even the low band).

The fix, on this branch, in two parts. First, the pose count scales
with the duration: `flowTargetPoses` computes ceil(duration / 70s)
per pose, clamped to the enforced 4–40, and both selection prompts
tell the model the exact count instead of "enough poses to reach the
target". Second, `assembleFlow` gains a deterministic stretch, the
mirror of the existing trim: when the programmed total lands below
the low band it lengthens holds toward 60s first, then rests toward
15s, and fails loudly only if the target stays unreachable even
maxed out. Targeted retry (FR-006) and the why-trail stay out of
scope and open.

The eval grid is recalibrated from 10/20/30/45/60 to 10/20/30: the
flow cap (10–30 minutes, merged as #365) makes the 45 and 60 minute
cells unreal. The grid is now 12 cells × 3 repetitions, same scorer.
Local eval runs use Limen, never OpenRouter (cost rule 17/12/2026);
Jev still uses the stored OpenRouter credential, it exists only
there.

## Follow-up: usage assertion on providers that report no usage (17/12/2026)

The duration follow-up eval ran green on the numbers but exited 1:
`assertFlowEvalRun` required token usage on every LLM step, and
Limen reports 0 tokens on every step, so all 36 repetitions failed
the assert with identical errors despite complete and valid output.
The assert is relaxed: usage is required per step only when the run
reports any usage at all; when no step reports usage the check is
skipped and M2/M3 stay 0 by construction. The M2/M3 caps in US6
apply only on a provider that reports usage.

## Follow-up: targeted retry (FR-006) (17/12/2026)

The service retry loop re-ran the whole DAG on every attempt, Jev
nodes included. `GenFlowDAG` now takes a `Resume` carrying the
completed node results of the previous attempt: a retry re-runs
only the failed node and the nodes downstream of it, whose inputs
changed, and reuses everything upstream, so Jev nodes and
completed LLM nodes never re-execute on an LLM-node failure. The
service owns one resume per generation and passes the same pointer
on every attempt; the DAG fills it in as nodes complete, including
on failure. The copy node never resumes: it runs only after the
program node, so any resume that reaches it changed its input, and
a stored copy would be stale by construction. A failure with no
named node (context cancellation) still re-runs the whole DAG.

## Follow-up: flow why-trail (US5.3) (17/12/2026)

`buildWhyTrail` was called only by the training DAG. The flow now
builds its own trail from the same shared lines — recovery,
pattern, targeting — read out of the recorded trajectory steps,
never recomputed; methodology, type and strategy never apply to a
flow, and pose selection contributes no line of its own, the same
principle as exercises and load in training. The trail reaches the
flow copy node through `GenFlowWriteCopy`, rendered with the same
`WhyReasonLine` templates as training, so the description can only
report motives stated in the pipeline inputs.

## Follow-up: model env rename (17/12/2026)

With the structuring stage gone there is no reason to qualify the
model variables: the "reasoning" qualifier is dropped and the
structuring variable is removed. `OPENAI_REASONING_ENDPOINT` is
`OPENAI_ENDPOINT`, `OPENAI_REASONING_MODEL` is `OPENAI_MODEL`,
`OPENROUTER_REASONING_MODELS` is `OPENROUTER_MODELS`;
`OPENAI_TOKEN`, `OPENROUTER_API_KEY`,
`OPENROUTER_PROVIDER_ORDER` and `OPENROUTER_EMBEDDING_MODELS`
are unchanged. The rename covers code, tests, comments, the CI
stub env and the local compose file. Internal identifiers are
untouched: `StageReasoning`, `StepReasoning` and the reasoning
pool stay, the rename is about env and config keys only.

Deploy order matters: the new code reads only the new names, and
`init()` registers no provider when the endpoint is empty, so a
Vigor deploy before Imperium sets the new names breaks
generation. The Imperium change ships in two stages, both
prepared and neither applied here. Stage 1 adds the new names
while keeping the old ones and applies before the Vigor merge and
deploy. Stage 2 removes the old names, reasoning and structuring
alike, and applies after the deploy.
