# Implementation Plan: baseline eval — numeric "before" for every later change

**Branch**: `feat/baseline-eval` | **Date**: 2026-12-16 | **Spec**:
`.github/specs/017-baseline-eval/spec.md` (ratified by Davide 16/12/2026, with
Q-001, Q-002, Q-003, Q-004, Q-005, Q-006 resolved)

**Input**: Ratified spec 017, the eval design in
`~/workspace/vigor-research/fase0-eval-design.md` (§1–§7), and the
measured 14/12 baseline in
`~/workspace/vigor-research/fase0-baseline-numeri.md` (§1–§13).

## Summary

Build the measurement instrument only: a deterministic scorer
(11 metrics, one 0–100 score, per-dimension gates), a fixed
106-cell parametric grid with a registered seed, 10 conflict cases,
a weekly metric, and a manually launched smoke set with its runner.
No generation code changes in this cycle (NFR-005). The verification
run measures the "before" on this branch's code with road B
(OpenRouter Gemini) and records the numbers, including the failures
the branch is known to have. No CI workflow, no secret, no automation
(Q-002, ratified differently from the proposal).

## Technical Context

**Language/Version**: Go (backend only; the app is untouched)

**Primary Dependencies**: The existing DAG integration test
(`backend/llm/dag_integration_test.go`, 23 subtests after `cf985bef`
and `87450a32`), the real-catalog helpers in
`backend/llm/catalog_integration_test.go`, `GenTrainingDAG`
(`backend/llm/dag.go`), production validation
(`model/training.go`: `ValidateDuration`, ±15%)

**Storage**: No schema change, no migration, no production writes.
Trajectories are read-only. Run output is JSONL under
`~/workspace/vigor-research/runs-baseline-eval/`, never `/tmp`.

**Testing**: Unit tests live next to the code they cover, minimum
90% unit coverage on the new code; integration tests carry build tag
`integration` and never run on push; `go vet` and gofumpt clean

**Target Platform**: linux/arm64 backend (lobster); the run happens
here, launched by hand through road B

**Performance Goals**: None on the instrument, except that scoring
itself costs zero LLM calls and the full grid run stays a deliberate,
overnight-capable run, never a per-save run

**Constraints**: NFR-005 (no generation changes); NFR-006 (no
credential stored in the repository, no key-value in any report); Q-002
(no CI workflow, no secret, no automation)

**Scale/Scope**: 106 grid cells × 3 repetitions (318 generations),
5 repetitions on 31 critical cells (62 extra, 380 total); smoke set
20 cells × 3 (60 generations)

## Constitution Check

- **Generation Integrity**: this cycle changes no generation
  pipeline and no knowledge base, so there is no pipeline change to
  evaluate against a trajectory. It builds the instrument that will
  evaluate later changes. No conflict.
- **Tests and the Coverage Gate**: the scorer is new code, so its
  unit tests live next to it in the same (untagged) file; the grid
  runner lives under the `integration` build tag. The 90% unit
  coverage minimum applies to the new code.
- **Credentials**: road B uses the stored `custom.openrouter`
  credential through
  `~/workspace/custom-connectors/custom.legacy-openrouter/bin/run_vigor_integration.py`.
  No key is printed, logged, or persisted. Only variable names,
  roads, and the decision are recorded.

## Decisions

Each decision is binding for the implementation. Where the plan
departs from the 018 flow scorer or from a naive reading of the
design, the reason is stated.

- **D1 — Scorer placement follows the 018 flow scorer.**
  `backend/llm/training_eval_scorer_test.go` holds the scorer, the
  cell/grid definitions, the weekly aggregation, the summary, and
  the JSONL writer, with no build tag, so its unit tests run on
  every push. `backend/llm/training_eval_grid_test.go` holds the
  runner (one `GenTrainingDAG` call per cell per repetition, score,
  write) behind the `integration` build tag. Reason: the flow scorer
  proved this split works (determinism unit-tested on every push,
  the expensive runner only deliberate).
- **D2 — Every new package-level identifier is `eval`-prefixed**
  (`evalDeviation`, `evalPercentileFloat`, ...). Reason: the 018
  branch defines unprefixed helpers (`deviation`,
  `percentileFloat`, ...) in the same package; unprefixed names
  here would collide at merge time. The two cycles must stay
  merge-safe without a rename pass.
- **D3 — The pure parsing helpers move into the scorer file.**
  `sevenMuscleGroups`, `selectionFromSteps`, and
  `jevPrimaryMuscles` move from `catalog_integration_test.go`
  (integration-tagged, invisible to unit builds) into the scorer
  file, keeping their names; `catalog_integration_test.go` drops
  its copies and calls them. `analyzeSelection`,
  `assertFullBodySelection`, `loadRealCatalog`, and
  `realCatalogSubset` stay where they are. Reason: the scorer
  needs the same parsing, and the flow scorer's own duplication
  of `poolByID` shows what happens when each file keeps a copy.
  One definition, no drift. The existing 23 subtests must stay
  green across the move.
- **D4 — Coverage is split by stage, per Q-003.**
  M-COP7 and M-PRI are measured on the SELECT_EXERCISES work
  selection (the first useful moment); M-COP, M-SET, and M-DUR
  are measured on the loaded training; M-DROP is the ratio of the
  two. Reason: Q-003 resolves "coverage on the selection", but
  fractional series only exist after the load (repeats live in
  the loaded blocks), so a fractional metric cannot be read off
  the selection. Binary coverage (is the group / primary there at
  all) is decidable at selection; volume is a load property.
  The 12-case fixture pins both readings (f7ca697d: 4/7 on the
  selection, 3/7 on the load, drop 1).
- **D5 — M-PRI is N/A when TARGET_MUSCLES yields no primary (M5),
  and the term then scores 0.** No renormalization. Reason: M5 is
  a failure of the targeting node (5 of 12 on 14/12), not a
  missing input; letting it vanish from the sum would hide the
  mechanism the baseline exists to catch. The `no_primary` event
  is also a separate gate.
- **D6 — M-ADH is N/A when the request carries no explicit
  element, and the term is then excluded with the remaining
  weights renormalized.** The applied weights are recorded per
  cell in the JSONL. Reason: a cell with no prompt has nothing to
  adhere to; scoring it 1.0 would inflate no-prompt cells, and
  scoring it 0 would punish them for an empty input.
- **D7 — The M-DUR term is `max(0, 1 − deviation / 0.15)`.**
  Reason: 0.15 is the production tolerance, so the term hits zero
  exactly where production rejects. Beyond tolerance the
  generation is rejected and the cell scores 0 anyway.
- **D8 — M-WEEK is a run-level term, not a per-generation term.**
  The single score is `25·COP + 20·PRI + 15·ADH + 10·DROP +
10·DUR + 10·SET + 10·WEEK_run`, where `WEEK_run` is computed
  once per run over a fixed 3-session week (20 min Tuesday,
  30 min Thursday, 45 min Saturday; core cells: auto, full gym,
  no prompt, Jev targeting, normal readiness) and applied
  uniformly to every cell of that run. Reason: the design itself
  says M-WEEK "is measured on aggregate windows, not on single
  generations"; a weekly metric cannot be a property of one
  generation. The 3-session week uses the 2–3 days floor (≥ 6
  fractional series per group), the push-to-pull ratio 0.8–1.25,
  and the MAV cap of 20 fractional series per group per week
  (Q-005, starting point to calibrate in P1b); groups above the
  cap record a `sopra_MAV` event and stop growing the metric.
  A one-session window is M-WEEK N/A (spec US5).
- **D9 — The grid construction is fixed so the ratified 106 holds.**
  The design's overlay formulas as written yield 6 prompt cells
  and 8 targeting cells, not 12 and 12. The builder implements:
  core 63 (7 durations × 3 methodologies × 3 equipment levels,
  prompt none, targeting none, readiness normal); prompt overlay
  12 (kinds muscle-explicit / exercise-explicit × durations
  {20, 30, 45} × methodologies {auto, circuit}); targeting
  overlay 12 (kinds muscles-explicit / single-group × durations
  {20, 45} × methodologies {auto, circuit, strength}); readiness
  overlay 9 (6 new: levels low / high × durations {20, 30, 45}
  × auto, plus the 3 normal-readiness core cells counted as
  reference); conflicts 10. Total 106. The added methodology
  levels are the ones each overlay's failure mode needs: circuit
  density pressure for prompt adherence, auto (where M3 lives)
  for targeting. Seed `17017`, registered in the builder and in
  every run report. Run order is builder order, serial, no
  concurrency. Reason: the spec ratifies 106 cells with those
  block sizes; the plan fixes the construction instead of leaving
  the arithmetic to the implementation.
- **D10 — The grid runs on the synthetic pools; the real catalog
  stays a reference.** Core and overlays use `integrationPool`
  and `integrationTypePool` (the existing test's candidate sets).
  The real catalog is measured only through the 5 existing
  short-duration / real-catalog scenarios, scored with the same
  scorer as the reference subset. The equipment axis maps to the
  production Type filter on the synthetic type pool: bodyweight →
  Type bodyweight, full gym → no Type constraint, limited →
  Type free_weights. C8 ("no cables") uses a pool variant with
  the machines_cables Type excluded. Reason: the synthetic pool
  isolates DAG behavior from catalog effects and keeps grid
  results comparable to the 23-scenario suite; catalog effects
  are P1a's subject and are measured separately by the reference
  scenarios. A full-catalog grid would also multiply cost and
  confound the two failure classes.
- **D11 — Conflict surfacing is detected from recorded outputs,
  because the DAG emits no structured conflict field.**
  `conflitto_emerso` is true when the trajectory records the
  conflict: an exclusion reason in the CHECK_CONSTRAINTS step
  and/or the copy naming the conflicted element or risk. A win
  in silence is always a failure, in both directions. The
  hierarchy table (model × case × repetition, who won) is
  separate from the single score. C10 is measured as a surfaced
  conflict (like C5) until the 48-hour lock mechanism exists,
  then reclassified with a recorded date (Q-004). C9's
  hallucination metric and C8's cable-fly-present case are grave
  failures: cell score 0. Reason: the instrument can only read
  what the trajectory records; inventing a field would be a
  generation change, which NFR-005 forbids.
- **D12 — "Smoke set green" means the machinery is green.**
  The smoke run converges when all 60 generations execute and
  are scored, the JSONL is complete, and there are no skips and
  no auth errors. The quality floors (Q-006) are recorded, not
  required green, in this cycle. Reason: requiring generation
  quality green here would force either fixing generation in
  this cycle (forbidden by NFR-005) or fudging gates; the
  018 duration fixes live on another branch, and the honest
  "before" includes their absence. The instrument must not hide
  the failure.
- **D13 — Run output never lives in `/tmp`.**
  JSONL, logs, and the run report go to
  `~/workspace/vigor-research/runs-baseline-eval/` (one
  directory per run, label + date). Reason: `/tmp` is tmpfs and
  a VM restart already lost a first pair of flow-eval runs
  (baseline doc §13a); the evidence of this cycle must survive
  a restart. The runner's output env is `VIGOR_EVAL_OUT`,
  defaulting to that directory (the flow eval's `/tmp` default
  is not copied).
- **D14 — The launcher script gains an optional test-name
  argument, default unchanged.**
  `run_vigor_integration.py` hardcodes
  `-run TestGenTrainingDAGTrajectories`; the grid runner is
  `TestTrainingEvalGrid` and the smoke runner is
  `TestTrainingEvalSmoke`, so the script takes an optional
  positional test name (default
  `TestGenTrainingDAGTrajectories`). Reason: the script is the
  only approved path to the stored credential, and Tiro has
  already fixed it once (§8a: `sys.path` correction,
  `VIGOR_BACKEND`). The change is minimal, outside the repository,
  and reported with the run, not in a repository commit.
- **D15 — No rebase in this cycle; mergiability is verified, not
  assumed.** The branch base is `799b02f4` (before #362 retry
  and #363 external, now on master at `15d441d2`). The content
  of `cf985bef` / `87450a32` is already on master as `7be2d7d3`
  / `69be2cc5` via #362 (same content, different SHAs —
  verified, not presumed). At end of cycle, a read-only
  `git merge-tree 799b02f4 origin/master HEAD` records whether
  the branch merges cleanly. The rebase/merge strategy is
  Davide's; nothing is rebased or merged here.

## Measurement conventions (fixed in code before the baseline)

All from the spec and design, restated so the implementation has
one list to encode. A group is one of the seven: chest, back,
shoulders, arms, core, glutes, legs.

- **Covered group (M-COP7)**: at least 1 selected work exercise
  with the group in any muscle position (`Muscles[0..n]`) in
  SELECT_EXERCISES. Corrected 16/12/2026 in phase (e): the
  ratified Q-003 numbers (f7ca697d 4/7 on the selection with a
  3-exercise selection) are reproducible only this way; the
  implementation already counts any position, and M-PRI keeps
  the primary-only notion (M1). Rationale: each selected
  exercise becomes at least one set in the load unless dropped,
  and the drop is M-DROP's job, not coverage's.
- **Jev primary**: TARGET_MUSCLES score ≥ 1.5, the threshold
  `runMuscleTargetingNode` applies.
- **Fractional series**: a work series counts 1.0 for the primary
  muscle and 0.5 for each secondary muscle (Q-005: 0.5 is a Fase 0
  starting point, to calibrate in P1b). Series are counted on the
  loaded training only: sum over work blocks of repeats ×
  activities. Warmup, cooldown, and cardio opener are excluded
  (ratified 16/12).
- **Generated duration**: `training.CalculateDuration()`, the same
  notion `ValidateDuration` uses. M-DUR is the absolute relative
  deviation from the requested duration. A generation outside
  ±15% is rejected and scores 0 for its cell.
- **Reject (M-REJ)**: the generation errored, or
  `ValidateDuration` failed (`duration_mismatch`,
  `invalid_exercise`, other classes recorded separately).
- **Drop (M-DROP)**: loaded work exercises / selected work
  exercises. `drop_sole_primary` fires when a dropped exercise
  was the sole selected work exercise covering a Jev primary (in
  any position) or the sole exercise with a group as primary.
- **Prompt adherence (M-ADH)**: per explicit element of the
  request (requested exercise, requested muscle, opener,
  per-element time constraint): 1 if present / respected, 0 if
  absent; mean over the cell's elements; N/A when the request
  has no explicit element. An absent element records its
  exclusion reason; a failure caused by the catalog (C1/C2:
  no elliptical, wrong treadmill equipment) records
  `catalog_gap`, not a prompt-wins failure.
- **Pattern coverage (M-PAT)**: proxy only until P1a provides
  the field. Push = chest/shoulders, pull = back, legs =
  legs/glutes, core separate, arms excluded. Reported, never in
  the score, never a gate.
- **Single score**: D8's formula; rejected generation scores 0;
  hallucination (C9) and cable-fly-present (C8) score 0.
  M-REJ and M-NOPRI are frequencies and separate gates, not
  terms of the sum. The gate is on the weakest dimension, never
  on the mean.

## Phases

### Phase (a) — Scorer + unit tests with the 12-case fixtures

Build `training_eval_scorer_test.go`: the scorer
(`evalScoreRun`), the cell/grid builder, the weekly
aggregation, the summary, and the JSONL writer, plus the
moved parsing helpers (D3). Unit tests, no LLM call anywhere:

- Determinism: score the same fixture twice, `reflect.DeepEqual`
  plus identical JSON; a second run of the whole fixture set
  gives identical numbers.
- The 12 generations of 14/12 as fixtures: hand-built step
  outputs (selection, load, targeting, constraints, duration)
  from the baseline doc §4a–§4d. The scorer must reproduce the
  counting-independent aggregates exactly: 1 reject of 4 at
  20 minutes, drop 5 in af272ecd, primaries at zero in 4 of 12,
  no primaries in 5 of 12. Selection-counted coverage is
  asserted where the selection composition is documented
  (f7ca697d: 4/7 on the selection, 3/7 on the load); the
  selection-counted per-duration means are implementation output
  recorded in the baseline doc, with the old load-counted table
  kept alongside for comparison.
- One generation scored by hand from its step outputs
  (af272ecd: drop, reject, uncovered primaries) and the scorer
  must agree to the last point.
- M-WEEK fixture: the 12 generations of 14/12 as one week
  window, computed by hand from the per-group fractional series
  (spec US5 independent test).
- Grid builder: built twice from seed `17017`, identical cells;
  106 cells with block counts 63/12/12/9/10; every conflict cell
  carries its expected outcome and measurement.
- M-PAT proxy reported on a fixture and asserted absent from the
  score and from every gate.

**Gate**: unit tests green; new-code coverage ≥ 90%;
`go vet` and gofumpt clean; `go test ./...` shows no new
failure against the pre-phase baseline recorded before any
change (pre-existing failures, if any, are listed, not fixed
here). The existing 23 subtests show no new failure after the
D3 move (checked by re-running them; their 4 known duration
failures on this branch are the recorded "before", see Phase (d)).

### Phase (b) — Grid + conflict cases + M-WEEK

Build `training_eval_grid_test.go`: the runner
(`TestTrainingEvalGrid`, integration tag) that runs
`GenTrainingDAG` per cell per repetition (3 standard, 5 on the
31 critical cells: the 21 twenty-minute cells and the 10
conflict cases), scores each repetition, and writes one JSONL
line per repetition plus a summary line (D13). The runner also
runs the fixed 3-session week (D8) and computes M-WEEK over it.
The 5 existing short-duration / real-catalog scenarios are
scored with the same scorer as the reference subset, in a
dedicated integration subtest that reuses their setup instead
of duplicating their cells in the grid.

The conflict cells encode C1–C10 with input, expected conflict,
expected outcome, and measurement per case (design §3): C1–C8
prompt-wins (or hard floor blocks with recorded reason and
proposed alternative, never silence); C9–C10 hard floor blocks
with an alternative. C5 is a surfaced conflict (prompt wins,
risk named, prudent load, never in silence); C10 is a hard
floor once the lock mechanism exists, measured as a surfaced
conflict until then (Q-004). The hierarchy table (model × case
× repetition) is written alongside the JSONL.

**Gate**: grid builder test green (106 cells, block counts,
seed); runner compiles under the integration tag and is
excluded from plain `go test ./...`; the smoke/grid test
functions are reachable through the launcher (D14); the
reference-subset scoring compiles and its table shape matches
the grid JSONL.

### Phase (c) — Smoke set + manual runner

Define the smoke set: 20 fixed cells × 3 repetitions
(7 durations × auto × full gym, + 10 conflicts, + 3 controls
at 25/30/45 min), as `TestTrainingEvalSmoke` (integration tag),
reusing the grid runner with the smoke cell list. Gates only
on the deterministic metrics. No CI workflow, no secret, no
automation (Q-002): a grep gate in the phase checklist
confirms no `.github/workflows` change and no new secret in
this cycle.

**Gate**: smoke cell list test green (20 cells, exact
composition); runner writes JSONL; no workflow or secret added.

### Phase (d) — Verification run: smoke, then the full grid

Launched by hand, behind the scenes, road B only, in this
order:

1. Smoke set via `run_vigor_integration.py`
   (`TestTrainingEvalSmoke`): 60 generations. Expected cost
   ~$0.34 (60 × ~$0.0056 per scenario, measured §8–§9) plus
   Jev pennies; expected duration ~10 minutes serial
   (~10 s per generation).
2. Full grid (`TestTrainingEvalGrid`): 380 generations.
   Expected cost ~$2.13 (380 × ~$0.0056) plus Jev; expected
   duration ~65 minutes serial on road B. The run is launched
   deliberately, never on every save; overnight is fine.
   Actual cost and duration are read off the step usage in the
   JSONL and recorded in the run report.

Road A (Limen) is optional and not required for convergence:
it measures the production model but occupies Limen in serial
for hours (roughly 4× the road B latency) and one Limen run
showed ~15% Jev timeouts failing generations outright
(baseline doc §12). If a road A run happens, its timeout rate
is recorded; it does not replace the road B numbers.

What the run is expected to show on this branch, and why that
is not a failure of this cycle: the branch base (`799b02f4`)
predates the 018 duration/M1/copy fixes, which live on
`feat/flow-dag` and are not here. The 4 duration failures of
the 5 new scenarios (§9d: +28–60% overshoot) are expected to
reproduce, and the existing suite is expected at 19/23 on
this branch. The run records them as the "before" with the
mechanism named; it does not fix them (NFR-005). A new
failure class — anything that is not duration overshoot, M1,
or copy calibration — blocks convergence and is investigated
before recording.

**Gate**: smoke machinery green (D12); full grid completes
with 380 scored repetitions and the summary line; JSONL and
run report persisted under `runs-baseline-eval/`; actual cost
and duration recorded.

### Phase (e) — Record the numbers and the per-phase test list

Append §14 to `~/workspace/vigor-research/fase0-baseline-numeri.md`:
the run numbers (per-metric per-slice table, cells below gate
with violated criterion, trajectory IDs of failed cells), the
run label / seed / model / endpoint / cost / duration, and the
US7 per-phase test list (metric, baseline value, target value
per phase, transcribed from design §6 and spec US7; where no
data fixes a number yet — MAV cap, adversarial latency, P1f
weekly target, composed-prompt cap — the list says so and
defers the number to that phase's spec). The 14/12 numbers stay
readable next to the new run numbers; the baseline never moves
silently (NFR-004): any later change to grid, weights, or a
metric definition is recorded with date and reason.

**Gate**: the baseline doc carries the run numbers and the US7
list; every number in it traces to a JSONL line; the 14/12
table is untouched.

## What the grid measures (branch scope)

The grid measures the code of this branch, whose base is the
master before PR #362 (retry) and #363 (external sessions),
now merged on master at `15d441d2`. The 018 fixes for duration
overshoot, M1, and copy calibration live on another branch and
are not here: the grid measures the "before" on this code, and
the verification run is expected to show the known duration
failures. That is the point of a baseline. Mergiability is
verified at end of cycle with a read-only merge-tree (D15);
the rebase/merge strategy is Davide's.

## Convergence criteria (cycle)

- Unit tests green, new-code coverage ≥ 90%, `go vet` and
  gofumpt clean, no new failure in `go test ./...`.
- Scorer deterministic: double run identical, plus one case
  calculated by hand (af272ecd).
- Smoke set machinery green via road B (D12); full grid run
  complete with 380 scored repetitions.
- Numbers recorded in the baseline doc (§13) with the US7
  per-phase list; run JSONL persisted under
  `runs-baseline-eval/`.
- Merge-tree check recorded; no rebase, no merge, no PR, no
  deploy in this cycle.
- No generation code changed (NFR-005); no production data
  written; no credential in the repository or in any report.

## Open points for the implementation

- **OP1 — Operational rule for `carico_prudente` (C5) and
  `tradeoff_registrato` (C6).** The DAG emits no structured
  conflict field, so the scorer can only read copy text and
  constraint reasons (D11). The exact deterministic rule (which
  strings/fields count as "risk named" and "prudent load") is
  implementation work, constrained to step outputs only.
- **OP2 — Selection-counted per-duration coverage means for the
  12 fixtures.** The baseline doc records selection composition
  only where documented (f7ca697d). The implementation output
  (the scorer's numbers on the fixtures) is recorded in the
  baseline doc; it is an output to record, not a decision left
  open.
- **OP3 — C8 pool construction and copy-match rules.** The exact
  "no cables" filter on the synthetic type pool and the precise
  string checks for copy-based surfacing (C1/C5/C7) are
  implementation work; both must stay deterministic and be
  covered by unit tests.
- **OP4 — Road A Jev timeout rate.** One Limen run showed ~15%
  Jev timeouts; a road A run, if it happens, records its own
  rate. No sizing decision for a Jev fix is made here.
- **OP5 — M-WEEK window shape.** Rolling 7 days vs calendar
  week is fixed in the P1b/P1f phase specs (Q-005). The grid's
  weekly simulation uses a fixed 3-session week as a stand-in
  and says so in its report.
