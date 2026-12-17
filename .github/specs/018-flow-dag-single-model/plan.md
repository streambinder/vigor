# Implementation Plan: flow as a DAG, single model

**Branch**: `feat/flow-dag` | **Date**: 2026-12-16 | **Spec**:
`specs/018-flow-dag-single-model/spec.md`

**Input**: Ratified feature specification from
`specs/018-flow-dag-single-model/spec.md` (ratified by Davide
16/12/2026, with Q-001, Q-002, Q-005, Q-006 resolved; Q-003, Q-004,
Q-007 delegated to this plan).

## Summary

Replace `GenFlow` (two stages, two calls, no safety net) with a flow
DAG in the shape of the training DAG (`backend/llm/dag.go`): reusable
Jev nodes for recovery, history, constraints, and muscle targeting,
plus three new LLM nodes (`SELECT_POSES`, `PROGRAM_FLOW` with the
strict `FlowSessionSchema`, `WRITE_COPY`) and deterministic assembly.
The structuring stage, its pool, and its configuration die with the
old code. The endpoint contract (`POST /flow` → `FlowSession`) does
not change. The cycle is judged on quality metrics (reject rate,
duration adherence, muscle coverage, prompt adherence), with
non-regression caps on cost and latency — never on call count, which
a DAG increases by construction.

## Technical Context

**Language/Version**: Go (backend), Dart/Flutter (app, untouched)

**Primary Dependencies**: OpenAI-compatible LLM clients
(`backend/llm/openai.go`, `backend/llm/openrouter.go`), qtc
templates (`backend/llm/prompt/`), Limen `tiro/vigor` (production
model), OpenRouter Gemini (integration-test road B, per spec 017
Q-001)

**Storage**: PostgreSQL via GORM (`FlowSession`, `Trajectory` steps);
no schema change, no migration

**Testing**: `go test` (unit tests next to the code); integration tests carry
build tag `integration` and never run on push; minimum unit coverage
90% per touched package

**Target Platform**: linux/arm64 backend (lobster); Flutter app
unchanged

**Project Type**: Go backend + Flutter app, one deployable unit

**Performance Goals**: M9 p90 flow latency ≤ 60 s; M2/M3 tokens and
cost ≤ baseline × 1.3 (provisional, anchored in Phase 5)

**Constraints**: The flow stays synchronous (`POST /flow` waits);
`FlowSession` is unchanged; historical sessions load with no
migration; no credential is stored in the repository

**Scale/Scope**: ~15–20 eval cells × 3 repetitions; one new DAG file,
three new prompts, one new integration test file

## Constitution Check

- **Generation Integrity**: the flow generation pipeline changes, so
  it is evaluated against the full generation trajectory — the flow
  eval grid (Phase 4, run in Phase 5) is that instrument. Pass.
- **Data Compatibility**: `FlowSession` is unchanged; historical
  sessions load with no migration. The trajectory shape changes
  (2 steps → N steps), which is additive content (more rows, new
  names) and is recorded as a decision, not a migration. Pass.
- **Tests and the Coverage Gate**: unit tests live next to the code;
  the new integration test carries build tag `integration`; the 90%
  minimum applies to every touched package. Pass.
- **Commits and Pull Requests**: one logical change per commit,
  signed, no AI trailers, no verification subject named. Pass.
- **Production Care**: a merge to the default branch deploys, so the
  Imperium env removal is prepared here and applied together with
  the code deploy by Davide (Q-006, full switch). Pass.

No constitution violation needs a Complexity Tracking entry.

## Decisions delegated to the plan

### Q-003 — StepStructure semantics: DECIDED, no flow node is named STRUCTURE

**Decision**: no flow DAG node is named `STRUCTURE`. The
deterministic assembly is progress-only, exactly like the training
DAG: `assembleFlow` maps program + copy → `FlowSession`, applies
the contraindication filter and the duration trim, and calls
`progress(pipeline.StepStructure)` without persisting a step row.

**Evidence from the code**:

- `backend/model/llm_step.go:36-74` (`LegacyPrompt`): a step named
  `STRUCTURE` maps to `Structuring`; every other LLM step folds
  into `Reasoning` (one step maps one to one, several concatenate
  with `[STEP]` markers, first model kept, usage summed).
- `backend/llm/dag.go:44,455`: `dagStepOrder` already lists
  `StepStructure` last, and the training DAG calls
  `progress(pipeline.StepStructure)` without putting a `STRUCTURE`
  node in the nodes map — the comment at `dag.go:447-449` states
  "structure is a progress-only stage: the load node already emits
  structured output, so no dedicated step row is persisted for it".
- `backend/llm/dag.go:47-48` (`orderedSteps`): only executed nodes
  in the map become rows, so a step name absent from the map never
  appears in the trajectory.

**Consequences**: `LegacyPrompt.Structuring` stays empty for flow
generations; the retry pinning reads the single model from the
folded `Reasoning` (first node). No change to
`backend/model/llm_step.go`. Trajectories show one row per executed
node and no `STRUCTURE` row — the same shape as the training DAG.
The alternative (a persisted `STRUCTURE` row) is rejected: it would
put the assembly output into `Structuring`, hide the node trace the
DAG exists to provide, and contradict the training pattern.

### Q-004 — Context and cancellation: DECIDED, adopt context.Context

**Decision**: `GenFlowDAG` takes `context.Context` as its first
parameter, `service.GenerateFlow` takes it as its first parameter,
and `handler/flow.go` passes `c.Context()`. The pattern mirrors the
training path exactly.

**Evidence from the code**:

- `backend/llm/dag.go:81-82,181,196`: `GenTrainingDAG(ctx ...)`
  checks `ctx.Err()` between layers and threads `ctx` into every
  `queryOpts`, so a cancelled generation abandons in-flight work
  instead of running to completion.
- `backend/handler/training.go:58`: the training handler passes
  `c.Context()`; `backend/service/training.go:252`:
  `GenerateTraining(ctx context.Context, ...)` takes it first.
  `c.Context()` is the fasthttp request context, which implements
  `context.Context` (`Deadline`/`Done`/`Err`/`Value`).
- `backend/handler/flow.go` and `backend/service/flow.go` today
  have no `ctx` anywhere: `GenFlow` runs on fixed 120 s / 90 s
  timeouts with `queryOpts.ctx` nil, and a flow generation cannot
  be cancelled by the user.

**Consequences**: the cancellation semantics change explicitly —
client disconnect cancels the in-flight generation (fasthttp `Done`
fires), the DAG stops between nodes, and no partial session is
persisted (the service persists only on success). Per-node timeouts
stay and replace the old fixed stage timeouts (SELECT_POSES 90 s,
PROGRAM_FLOW 90 s, WRITE_COPY 30 s, mirroring the training nodes).
This is the explicit change the spec flags, not an incidental one.

### Q-007 — Chain-of-thought preservation: DECIDED, reasoning effort only

**Decision**: the chain of thought lives in reasoning tokens
(`effort`) and in the node prompts. No explicit `thinking` field is
added to the emitting node's JSON.

**Evidence from the code**:

- `backend/llm/openai.go:102-103,112-127`: the same call applies
  `reasoning.effort` and `response_format: json_schema` — effort
  and the strict schema coexist with no technical conflict. Usage
  records `ReasoningTokens` (`openai.go:139-150`), so the
  chain-of-thought spend is observable per node.
- The training DAG already proves effort-only reasoning: its four
  LLM nodes emit JSON directly (`extractJSON`, `dag.go:3102-3164`)
  with effort low/medium and zero recorded unmarshal errors in
  production history.
- The strict schema is a structural guarantee, not a reasoning
  channel. A `thinking` field would weaken it: the model would have
  to fill an extra free-text field out of the emit budget, and the
  content would duplicate what reasoning tokens already carry.

**How the old 5-step thinking survives**: the sequencing and safety
reasoning of `gen_flow_reasoning.qtpl` moves into node-prompt
guidance — SELECT_POSES carries the pose-ordering reasoning
(constraints → muscle targeting → pose selection), PROGRAM_FLOW
carries the duration/rest reasoning — and the effort levels carry
the token budget (PROGRAM_FLOW effort medium, the emit node that
does the most reasoning).

**Contingency, decided here and checked in verify**: Q-005 resolved
that the "before" is measured in verify, not as a gate, so the
before/after eval (Phase 5) is the arbiter. If the eval shows a
sequencing regression (M6 or M7 worse than before beyond
tolerance), the follow-up is to add an explicit `thinking` string
field to the `PROGRAM_FLOW` schema, or raise its effort — recorded
here, implemented only if the eval demands it.

## Dependency: the Fase 0 test fixes (decided here)

The training suite the test rule needs as a non-regression anchor is
not green in this worktree. The fixes exist, test-only, on branch
`feat/baseline-eval` in `~/workspace/vigor-fase0-worktree`:

- `cf985bef` — `dag_integration_test.go`: expect the `PICK_TYPE`
  step in trajectories (the DAG emits it; `assertTrajectory`
  expected 8 steps, so all 18 subtests failed on step count before
  any content assertion ran).
- `87450a32` — `dag_integration_test.go` (+90) and new
  `catalog_integration_test.go` (+297): 15/20/25 min and
  real-catalog trajectories (5 new scenarios).

Verified in this worktree on 16/12: `dag_integration_test.go:347`
still lacks `pipeline.StepPickType`, and
`catalog_integration_test.go` does not exist here.

**Decision**: Phase 0 cherry-picks both commits onto
`feat/flow-dag`, in order, before any implementation. The
cherry-pick is test-only: both commits touch only the two test
files. The spec 017 draft lives in a different commit (`00d8264c`)
and is not cherry-picked, so no unratified spec content enters this
branch. Cherry-pick (not re-derive) preserves authorship and avoids
duplicate work with drift risk; merge/rebase of `feat/baseline-eval`
is rejected because it would import the unratified spec 017 draft.
If a cherry-pick conflicts, resolve test-only — the files are
untouched on `feat/flow-dag` since the shared base (`799b02f4`), so
no conflict is expected. Phase 0 ends with the training integration
suite green (18/18 + 5 new scenarios), which is the anchor every
later phase re-checks.

## Phases

### Phase 0 — Anchor the regression suite (test-only cherry-pick)

**Goal**: the training suite is green before any flow code changes.

**Files**: `backend/llm/dag_integration_test.go`,
`backend/llm/catalog_integration_test.go` (new, via cherry-pick).

**Work**: cherry-pick `cf985bef`, then `87450a32`, from
`feat/baseline-eval`. Run the training integration suite and the
unit suite.

**Tests**: `go test -tags integration ./llm/ -run
TestGenTrainingDAGTrajectories` green (18/18 + 5 new scenarios);
`go test ./...` green. A red suite here blocks every later phase.

#### Addendum 16/12/2026 — duration flakiness resolved, green criterion restated

**Decision (Davide, 16/12/2026)**: the flakiness of the 5 new
scenarios is RESOLVED, not quarantined. Order: deterministic fixes
first, a numerically motivated tolerance cushion only for residual
variance, more runs to average it out.

**Baseline (quantified 16/12, 5 runs × 5 scenarios)**: the test
failed 25/25, systematic overshoot, medians +36–84% above the
request (20 min synthetic 36.9, 15 min 20.3, 25 min 34.8, 20 min
real catalog 28.0, 25 min 34.5). Coverage was never the problem
(7/7 in 24/25, drop 0). Simulating production `SetDuration`,
17/25 would pass and 8/25 would be rejected: flaky in production,
systematically red in the test, because the test measured the raw
load and production measured the scaled load.

**Fixes (branch `feat/flow-dag`, one signed commit each, each
measured with the same 5-scenario run)**:

1. `7ba53903` — load repeats guided to the duration
   (`loadRepeatGuide`, `gen_training_load.qtpl`): the load prompt
   told the model the duration was adjusted server-side, so it
   emitted a standard 3-round circuit at any duration. The guide
   computes the round target from the work budget and the calibrated
   per-round cost (61 s per activity, warmup+cooldown median 420 s).
   Measured: repeats 3 (mode) → 2, warmup repeats → 1; durations
   36.9/20.3/34.8/28.0/34.5 → 23.0/13.4/23.8/22.5/22.0 in one run;
   test 3/5 (20 min synthetic 2 s over the band, 25 min real
   catalog M1, see open points).
2. `8b58ff58` — `SetDuration` inside `GenTrainingDAG`
   (non-explicit programs only, mirroring production
   `enforceDuration`); double application proven stable by
   `TestSetDuration_Idempotent`. Measured: durations
   19.9/14.6/28.6/17.8/28.8, test 3/5 (25 min real catalog 5 s over
   the band — no repeat count in band; 20 min real catalog M1).
3. `834d4a96` — `SetDuration` widened: warmup/cooldown repeats,
   then uniform sub-repeat steps over rests, reps and durations,
   each bounded so the program stays recognizable. Unit tests prove
   the previously impossible case now lands in band. Measured:
   durations 21.5/14.7/28.0/20.1/27.5, all 5 in band, test 4/5
   (25 min real catalog M1).
4. `7a4571f5` — targeted muscle injection capped at the selection
   density band and aligned to any-position coverage (a muscle
   trained secondarily needs no substitute; calibration coverage
   keeps primary-only, since proficiency records primary work).
   Measured: injections 7–8 per 5-scenario run → 0; load work
   equals selection work; durations 19.5/14.6/27.2/22.1/27.9, all
   5 in band, test 4/5 (20 min real catalog M1).

**No tolerance cushion**: after fix 2, 39 of 40 scenario-durations
landed inside the existing ±15% production band (the one miss was
the 5 s case fix 3 closed); the residual spread sits inside the
band, so widening production tolerance would only mask real misses.

**Final proof (5 full-suite runs, 16/12)**: durations 25/25 in
band; medians 20 min synthetic ~20.0, 15 min ~15.5, 25 min ~27.0,
20 min real ~20.0, 25 min real ~26.3 (baseline 36.9/20.3/34.8/
28.0/34.5). Selection coverage 6–7/7, drop 0. Full suite green
once (run 1, 23/23); runs 2–5 each 22/23. **The 3-consecutive-green
criterion is NOT met**: the remaining failures are two
pre-existing LLM-variance mechanisms outside the duration fixes —
M1 (a Jev primary with no primary exercise in the selection; 8
failures in 70 scenario-runs since the baseline, always one
muscle: back in 7 cases, legs in 1) and copy coherence (the
creative node narrating a trained muscle as resting; 2 of 5 full
runs, both the calibration scenario). Both need their own work;
neither is a duration miss. Cost of all fix and final runs: $0.76 (4 × ~$0.03 for the
5-scenario runs, 5 × ~$0.13 for the full suite).

**Green criterion restated**: the anchor is green when the 5
durations land in band with coverage 6–7/7 and drop 0 — the
duration defect is closed on that criterion. A full 23/23 still
requires the M1 and copy-coherence variance to be addressed
separately; until then, full-suite runs stay a lottery on those
two assertions.

### Phase 1 — Remove the structuring check from ValidateProviders (first file touched)

**Goal**: the backend starts with the reasoning pool alone, before
any env removal (spec order: this is the first file touched,
otherwise the backend stops starting — `main.go:35-37`).

**Files**: `backend/llm/provider.go:163-165` only (the
`len(structuringProviders) == 0` check).

**Work**: delete the check. Nothing else changes in this phase: the
structuring pool still registers, `GenFlow` still runs. This
unblocks local development with reasoning-only configuration.

**Tests**: start the backend with the structuring env vars absent
and confirm it reaches listen; existing provider tests pass. This
is User Story 3, acceptance 1, in miniature — the full US3 lands in
Phase 3.

### Phase 2 — Flow DAG nodes (new code alongside the old GenFlow)

**Goal**: a working `GenFlowDAG` that the old service path does not
yet call.

**Files**:

- New `backend/llm/flow_dag.go` — `GenFlowDAG(ctx, req,
onProgress)`, node runners, `assembleFlow`, deterministic
  contraindication filter between selection and programming, pose
  count enforcement (4–40).
- `backend/llm/pipeline/types.go` — new step constants
  `StepSelectPoses = "SELECT_POSES"` and `StepProgramFlow =
"PROGRAM_FLOW"` (`StepWriteCopy` and `StepStructure` already
  exist).
- New prompts `backend/llm/prompt/gen_flow_select_poses.qtpl`,
  `gen_flow_program_flow.qtpl`, `gen_flow_write_copy.qtpl` (+
  generated `.qtpl.go` via `go generate`, qtc v1.8.0 per
  `backend/main.go:1-3`).
- Reused, unchanged: Jev nodes `ANALYZE_RECOVERY` (`dag.go:2048`),
  `REVIEW_HISTORY` (`dag.go:1690`), `CHECK_CONSTRAINTS`
  (`dag.go:1900`), `TARGET_MUSCLES` (`dag.go:2172`) and the
  deterministic helpers they rely on; `extractJSON`
  (`dag.go:3102-3164`); `FlowSessionSchema` (`backend/model/
flow_session.go:19-33`).

**Node parameters** (mirroring the training nodes):

| Node                           | Temp | Max tokens | Effort  | Timeout |
| ------------------------------ | ---- | ---------- | ------- | ------- |
| SELECT_POSES                   | 0.5  | 4000       | low     | 90 s    |
| PROGRAM_FLOW (+ strict schema) | 0.2  | 6000       | medium  | 90 s    |
| WRITE_COPY                     | 0.8  | 1500       | minimal | 30 s    |

**Node order** (final order is this plan's, per spec):
`ANALYZE_RECOVERY` → `REVIEW_HISTORY` → `CHECK_CONSTRAINTS` →
`TARGET_MUSCLES` → `SELECT_POSES` → `PROGRAM_FLOW` → `WRITE_COPY`
→ deterministic `STRUCTURE` assembly (progress-only, Q-003).
`ANALYZE_RECOVERY` short-circuits deterministically (modifier 1.0)
with no health snapshot, as in training. `REVIEW_HISTORY` reads
recent flows and trainings, replacing the raw 72 h query in
`service/flow.go:52-72`.

**Tests**: new `backend/llm/flow_dag_test.go` — one fake-LLM unit
test per new node (happy path + bad JSON + provider error), plus
filter tests (contraindicated pose removed before programming;
all-candidates-contraindicated fails loudly). Coverage of
`backend/llm` stays ≥ 90%. The old `GenFlow` tests still pass:
both paths coexist in this phase.

### Phase 3 — Switch the service to the DAG and remove structuring

**Goal**: the flow runs on the DAG; the structuring stage no longer
exists anywhere in `backend/`.

**Files**:

- `backend/service/flow.go` — `GenerateFlow` gains `ctx` (Q-004),
  calls `GenFlowDAG`; the retry loop (`maxFlowRetries = 2`) routes
  the `CorrectionHint` to the failed node only (training pattern:
  `RetryFeedback` to selection/load, `dag.go:66-77`); retry pinning
  reads the single model from `LegacyPrompt(steps).Reasoning.Model`;
  `LastStructuringModel` uses die. The service-side validation gate
  (4–40 poses, IDs in pool, total duration ±25% with proportional
  trim when over, `flow.go:144-250`) stays unchanged.
- `backend/handler/flow.go` — `postFlow` passes `c.Context()`.
- `backend/llm/provider.go` — delete `GenFlow`, `StageStructuring`,
  `structuringProviders`, dead `maxStructuringRetries`,
  `StageStructuring` branch of `getLLM`, `LastStructuringModel`
  (`provider.go:57-65,157-201,210-290`).
- `backend/llm/openrouter.go:41-53`,
  `backend/llm/openai.go:35-43` — structuring registration dies;
  `openai.go:112-127` (`response_format: json_schema`) now applies
  to the `PROGRAM_FLOW` node.
- `backend/llm/prompt/gen_flow_structuring.qtpl` + generated
  `.qtpl.go` die (regenerate with `go generate` so no orphaned
  generated file stays compiled); `FlowSystem()` in
  `backend/llm/prompt/system_flow.qtpl:28` dies;
  `gen_flow_reasoning.qtpl` dies with the old `GenFlow` (its
  thinking content moved into the Phase 2 node prompts).
- `docker-compose.yml:88-89,96`, `.github/workflows/push.yml:
159-160,173-174`, `backend/main_test.go:40-42,97-100`,
  `backend/knowledge/main_subprocess_test.go:27-28` — structuring
  env vars and controlled-vars entries die.
- `backend/model/flow_session.go` — unchanged (the schema moves to
  `PROGRAM_FLOW`, it does not die).

**Tests**: update `backend/llm/coverage_test.go:205-265`
(`TestGenFlow`, `TestGenFlowFailures`) to the DAG shape and per-node
failures; update service stubs (`service/main_test.go:255-292`) and
handler stubs (`handler/main_test.go:252-290`) to the new node
system prompts; `ErrMalformedFlow` still maps to 503 +
`Retry-After: 3`. Grep gate: zero occurrences of
`StageStructuring`, `structuringProviders`,
`OPENROUTER_STRUCTURING_MODELS`, `OPENAI_STRUCTURING_ENDPOINT` in
`backend/` (code, config, tests), except a recorded note if a
historical test name must keep the word. Training suite stays
18/18 + 5.

### Phase 4 — Flow eval grid and service tests

**Goal**: the instrument that measures the rewrite exists and runs.

**Files**:

- New `backend/llm/flow_integration_test.go` (build tag
  `integration`) — the mini-eval grid: durations 10/20/30/45/60 ×
  muscles (none / 1 / 2) × prompt (none / free / conflict),
  ~15–20 cells × 3 repetitions, against a real model (road B
  OpenRouter Gemini per Q-001; road A Limen only local). Records
  M1–M10 per cell, with deterministic asserts (4–40 poses, IDs in
  pool, duration, muscle coverage, valid JSON).
- The scorer is deterministic: the same trajectories scored twice
  give identical numbers; no LLM call inside the scorer (NFR-002).
- The grid runs deliberately or overnight, never on every push; CI
  runs unit tests only (`workflow_dispatch`, as spec 017 Q-002).

**Tests**: the grid itself is the test; it is written first and run
against the new DAG in Phase 5. Unit coverage of `llm`, `service`,
`model` stays ≥ 90%.

### Phase 5 — Verify and prepare the Imperium change (not executed)

**Goal**: before/after numbers, anchored targets, and a ready
deploy diff — no deploy from this cycle.

**Before measurement** (Q-005: measured in verify, not a gate):
the old code is gone from the branch after Phase 3, so the "before"
runs on a pristine worktree at the merge-base (old `GenFlow`,
both stages forced to the single model, so the comparison isolates
the DAG effect from the model change). The "after" runs on
`feat/flow-dag`. Same grid, same model road, same scorer. Record
per-cell M1–M10, then replace the provisional targets below with
anchored targets (metric, baseline value, target value) before the
cycle converges.

**Verify checklist**:

- Training suite 18/18 + 5 green; flow service tests pass with
  updated stubs; `ErrMalformedFlow` still 503 + `Retry-After: 3`.
- Grep gate from Phase 3 holds.
- Coverage ≥ 90% on `llm`, `service`, `model`.
- M1–M10 comparison on the same grid (table below).
- Live shape check per constitution Production Care: routes and
  configuration as production runs them (reasoning-only env).
- Historical flow session (22/03/2026) loads unchanged with its
  2-step trajectory readable.

**Imperium change — PREPARED, NOT APPLIED.** Deploy is Davide's,
together with the code deploy (Q-006, full switch, no
tolerance-first step). Do not edit `~/workspace/imperium` in this
cycle. The exact removals, verified read-only on 16/12/2026:

```diff
# inventory/host_vars/lobster.yml
   openrouter_reasoning_models: []
-  openrouter_structuring_models: []
   openrouter_embedding_models:
     - google/gemini-embedding-001
   openai_reasoning_endpoint: https://ai.davidepucci.it
-  openai_structuring_endpoint: https://ai.davidepucci.it
   openai_reasoning_model: tiro/vigor
-  openai_structuring_model: tiro/vigor

# roles/vigor/tasks/main.yml (container env block)
-      OPENROUTER_STRUCTURING_MODELS: "{{ vigor.openrouter_structuring_models | default([]) | join(',') }}"
-      OPENAI_STRUCTURING_ENDPOINT: "{{ vigor.openai_structuring_endpoint | default('') }}"
-      OPENAI_STRUCTURING_MODEL: "{{ vigor.openai_structuring_model | default('') }}"
```

Both stages are already the same host and model in production
(`https://ai.davidepucci.it`, `tiro/vigor`): the removal deletes a
duplicate, not a distinct endpoint. No other Imperium file
references the structuring vars (verified: no matches in
`roles/vigor/defaults/` or `roles/vigor/vars/`).

## Metrics M1–M10 (provisional targets)

Provisional until Phase 5 anchors them to the measured "before"
(spec User Story 6: a target without metric, baseline value, and
target value is incomplete and blocks convergence, not
implementation — Q-005).

| Metric | What it measures                                       | Provisional target                                |
| ------ | ------------------------------------------------------ | ------------------------------------------------- |
| M1     | LLM calls per flow                                     | Reported only, never gated on "fewer than before" |
| M2     | Total tokens per flow                                  | ≤ baseline × 1.3                                  |
| M3     | Cost per flow                                          | ≤ baseline × 1.3                                  |
| M4     | Validation reject rate                                 | ≤ 50% of before                                   |
| M5     | Final `ErrMalformedFlow` in the eval set               | 0                                                 |
| M6     | p90 duration deviation; share within ±15% without trim | ≤ 15%; ≥ 80% within ±15% without trim             |
| M7     | Flows covering all requested muscles                   | ≥ 95%                                             |
| M8     | Prompt-wins or surfaced conflict; silent wins          | ≥ 90%; 0 silent wins                              |
| M9     | p90 latency                                            | ≤ 60 s                                            |
| M10    | Contraindicated poses in the eval set (User Story 2)   | 0, across 3 repetitions per cell                  |

M10 is the metric the spec's User Story 2 needs and its M1–M9 list
does not name: the count of generated flows containing a
contraindicated pose, over the whole grid. SC-002 is its target.

## Project Structure

```text
specs/018-flow-dag-single-model/
├── spec.md              # Ratified 16/12/2026
├── plan.md              # This file
└── tasks.md             # Phase 2 output

backend/
├── llm/
│   ├── flow_dag.go              # NEW: GenFlowDAG, nodes, assembleFlow
│   ├── flow_dag_test.go         # NEW: fake-LLM unit tests per node
│   ├── flow_integration_test.go # NEW: eval grid, build tag integration
│   ├── catalog_integration_test.go # Phase 0 cherry-pick
│   ├── dag_integration_test.go  # Phase 0 cherry-pick (PICK_TYPE)
│   ├── dag.go                   # Reused Jev nodes, extractJSON (unchanged)
│   ├── provider.go              # Phase 1 check removal, Phase 3 GenFlow death
│   └── prompt/
│       ├── gen_flow_select_poses.qtpl      # NEW
│       ├── gen_flow_program_flow.qtpl      # NEW
│       ├── gen_flow_write_copy.qtpl        # NEW
│       ├── gen_flow_reasoning.qtpl         # DELETED Phase 3
│       └── gen_flow_structuring.qtpl       # DELETED Phase 3
├── service/flow.go          # Phase 3: ctx, DAG call, targeted retry
├── handler/flow.go          # Phase 3: c.Context()
└── model/                   # Unchanged

imperium/ (NOT in this repository; prepared only, Phase 5)
├── inventory/host_vars/lobster.yml
└── roles/vigor/tasks/main.yml
```

**Structure Decision**: the flow DAG lives in `backend/llm/` next
to `dag.go`, reusing its Jev nodes and helpers; no new package, no
new service layer. Unit tests live next to the code; the eval grid is a
separate integration-test file with its build tag.

## Risks and open points for verify

- The "before" has n=1 in production and no flow baseline: the
  provisional targets are guesses until Phase 5 anchors them. If
  the measured "before" is already at the target (for example zero
  rejects), the anchored target becomes "no regression" rather than
  an improvement — record that, do not invent a stricter number.
- Q-007 contingency: if the eval shows a sequencing regression,
  add a `thinking` field to the `PROGRAM_FLOW` schema or raise its
  effort (decided above, implemented only on eval evidence).
- A DAG has structurally more calls than 2 stages: M1 is reported,
  never gated. If Davide later wants call count as a goal, the
  design (Q-002, separate emit node) must change.
- The flow is almost unused in production (1 generation in 9
  months): the 30-day post-deploy trajectory comparison (spec User
  Story 4.4) may have no data. Record that instead of waiting for
  it.
