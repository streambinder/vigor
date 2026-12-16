# Cycle 017: baseline eval — numeric "before" for every later change

**Feature Branch**: `feat/baseline-eval`

**Created**: 2026-12-16

**Status**: Ratified by Davide 2026-12-16. Open questions Q-002, Q-004,
Q-005, Q-006 resolved at ratification (see below); Q-001 and Q-003 were
already resolved 16/12.

**Input**: Davide's go-ahead of 2026-12-16 ("procediamo") on the final plan
(`~/workspace/vigor-research/piano-consolidato.md`, ratified 16/12/2026), plus
his test rule of the same day: for every item of the plan, more tests and
integration tests of validation that prove two things — that nothing breaks
(no regression) and that the item really solves or improves what it set out
to solve or improve. Fase 0 is the "before" that makes that rule measurable.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays a draft
until Davide ratifies it. No code changes to generation in this step: Fase 0
measures, it does not fix. The next step after ratification is the plan, then
tasks, then implementation of the harness and the scorer, then verification,
then converge.

This cycle is the first of the gym brain dump of 15/12/2026. Its order in the
plan is Fase 0, before P1a (catalog), P1b (mechanical fixes M1–M5 plus soft
threshold), P1c (gym prompt plus user-prompt precedence), P1d (adversarial
step), P1e (context plus facts), P1f (post-session feedback), P2a (single-field
instructions), P2b (i18n), P2/P3 (Pixel Watch companion). Every later cycle
compares its run against the baseline this cycle records. Without a baseline,
no later change is measurable.

Decisions of Davide that bind this spec (15–16/12/2026, plan ratified 16/12):

- No golden scenarios. The integration tests quantify, with a numeric score,
  how the model behaved against the parameters of the request, so different
  models compare with numbers.
- Soft muscle-coverage threshold as a selection goal and an eval metric, never
  a hard constraint: at least 5 of 7 groups at 20 minutes or less, 6 of 7 at
  25–40 minutes, no threshold above 40 minutes. Off when the user explicitly
  asks for targeted work.
- The explicit user prompt wins over guidelines, constraints, and the safety
  filter. Hard programmatic constraints stay as the floor, and the conflict
  surfaces, never silently.
- The adversarial step is the concluding DAG step: it checks the generated
  training against the user inputs and routes back the steps that failed.
- Warmup and cooldown do not consume the muscle-coverage budget.
- The structured cardio opener next to the free gym prompt was declined
  (16/12): only the free prompt stays.
- Weekly coverage metric, ratified 16/12: a short session does not have to
  cover everything alone if the week does.
- Test rule (16/12): for every item, validation tests that prove no regression
  and real improvement against this baseline.

### Investigation on real data

#### The harness as it stands (verified 16/12/2026)

The eval harness exists in three pieces:

- Production trajectories, queryable read-only. 16 trajectories on 14/12/2026
  (16:37–20:39 UTC), 12 of them complete generations.
- `analyze.py`, a daily scanner, not a launcher.
- The integration test `backend/llm/dag_integration_test.go` (build tag
  `integration`, 17 subtests), which runs the DAG on fixed scenarios. It
  compiles and skips correctly in this environment (0.02 s, `--- SKIP`).

The test does not run here. That is a credentials block, not a code block.
Three attempts, all documented in
`~/workspace/vigor-research/fase0-baseline-numeri.md`:

1. Empty run: skip, no reasoning provider configured.
2. Via Limen (production config: `https://ai.davidepucci.it`, `tiro/vigor`):
   the DAG starts, then `PICK_STRATEGY` fails with `403 Forbidden` — the
   Limen token is vault-encrypted in imperium and the vault password is
   Davide's only. The token was not decrypted and not bypassed.
3. Via OpenRouter (`OPENROUTER_REASONING_MODELS` and
   `OPENROUTER_STRUCTURING_MODELS` set to `google/gemini-3.1-flash-lite`,
   the historical model): identical skip — `OPENROUTER_API_KEY` is absent
   here. No call went out, zero cost incurred.

Production configuration, verified from imperium
(`inventory/host_vars/lobster.yml`): `openrouter_reasoning_models: []`,
`openrouter_structuring_models: []` — OpenRouter reasoning is not used in
production since the Limen switch of 12/12. Reasoning and structuring go
through Limen `tiro/vigor`; the decision model Jev stays on OpenRouter
(`typesafe/jev-1.14`, $0.042 per 1M input tokens, input only); the embedding
stays `google/gemini-embedding-001`. The structuring pool is also required:
`getLLM` calls `log.Fatal` if it is empty.

Two roads to run the test, both decided and set by Davide (keys in the
imperium vault):

- Road A, faithful to production (Limen): `OPENAI_TOKEN` from the vault plus
  `OPENAI_REASONING_ENDPOINT=https://ai.davidepucci.it`,
  `OPENAI_REASONING_MODEL=tiro/vigor`, structuring endpoint and model the
  same. This measures the same model as the 14/12 generations. Cost $0
  billed; a full suite occupies Limen in serial for tens of minutes and
  queues Davide's real generations from the app.
- Road B (OpenRouter): `OPENROUTER_API_KEY` from the vault plus the two
  model lists. Historical model `google/gemini-3.1-flash-lite`, about $0.005
  per scenario, about $0.09 for the whole 17-scenario suite plus pennies of
  Jev. But it measures a different provider than production (Gemini, not
  Limen), so the numbers are not comparable 1:1 with the 14/12 baseline.
  The model choice is Davide's.

In CI the test is excluded by design (build tag `integration`, `push.yml`
does not see it). Limen is not reachable from GitHub runners (a home
service), so in CI only road B is practicable. Whether CI measures Gemini
or the baseline stays local and production-only is Q-002 below.

#### What the test covers today (verified 16/12/2026)

- A synthetic pool of about 30 exercises, not the real catalog of 1,489.
- Durations: 60 minutes (8 scenarios), 45 (6), 30 (2), 15 (1, HIIT).
  No scenario at 20 or 25 minutes — the durations of the complaint are
  not covered.
- Invariants asserted: coverage of the requested muscle, density band per
  methodology, pinning of explicit programs, exclusion of contraindicated
  exercises, copy coherence. It does not assert coverage over 7 groups,
  selection-to-load drop, or duration deviation.
- Consequence: even with the test running, the 14/12 "before" stays
  measured from the production trajectories. The test serves future
  regressions, not the baseline.

#### The baseline numbers (recomputed 16/12/2026, read-only)

Recomputed independently from the persisted step outputs
(`SELECT_EXERCISES`, `PROGRAM_LOAD`, `trainings.duration`), script
`/tmp/fase0_compute.py` (ephemeral). The numbers match
`trajectory-harness.md` §3a except one case, flagged below. Full tables in
`~/workspace/vigor-research/fase0-baseline-numeri.md`.

Per requested duration, 12 complete generations of 14/12/2026:

| Duration   | n   | Coverage /7          | Working sets    | Sel→load drop       | Duration deviation      | Rejects          |
| ---------- | --- | -------------------- | --------------- | ------------------- | ----------------------- | ---------------- |
| 15 min     | 1   | 3/7                  | 6               | 1 (3→2)             | +0.9%                   | 0                |
| **20 min** | 4   | **3–5/7, mean 4.25** | 6–18, mean 12.5 | 5 (all in af272ecd) | −25% reject, −11.8%, 0% | **1 of 4 (25%)** |
| 25 min     | 1   | 7/7                  | 21              | 0                   | n/a                     | 0                |
| 30 min     | 2   | 6/7, 6/7             | 24, 24          | 0                   | +2.9%, +2.3%            | 0                |
| 40 min     | 1   | 6/7                  | 16              | 0                   | −0.4%                   | 0                |
| 45 min     | 3   | 3/7, 7/7, 6/7        | 21, 18, 18      | 0                   | 0%, −1.2%               | 0                |

The collapse is not monotone with duration: at 45 minutes there is both a
7/7 and a 3/7 (0dfd6269: five push variants plus calves, zero pull and core).
The only validation reject of the day is at 20 minutes
(`duration_mismatch`, tolerance ±15%): af272ecd generated 15 minutes
against 20 requested (−25%).

Mechanisms, measured on the same 12 generations:

- M1, primaries at zero: back and core in 282a2ed9 and af272ecd; core in
  8556d009 and 38caf9b4. Four generations of 12 have a Jev primary with
  zero exercises as primary muscle.
- M5, no primaries at all: in 5 of 12 generations TARGET_MUSCLES produces
  no primary (max score below 1.5). Without an anchor the selection
  collapses: 0dfd6269 at 45 minutes.
- M2, selection-to-load drop: 2 cases of 12. af272ecd 7→2 (two push-up
  variants, 6 sets, duration collapsed, reject). f7ca697d 3→2, dropping
  exactly the only selected core exercise.
- Primary-muscle sets: at 20 minutes pull (back as primary) is 0 in 3 of
  4 cases and core as primary is 0 in all 4; core as primary is 0 in 9 of
  12 generations overall. Series counted on the primary muscle of the
  exercise only; a multi-group exercise counts once.
- Prompt adherence, treadmill case (687daf33): 0 of 1. DERIVE_PARAMS
  understands the request (type `machines_cables`, reason
  `explicit_request` 0.98) but CHECK_CONSTRAINTS marks running impact as
  contraindicated and `walking-on-incline-treadmill` is excluded in
  silence. The filter won silently.
- Latency of complete generations on 14/12: 8.3–47.7 s, median about 19 s
  (Limen, serial).

Discrepancy resolved by Davide 16/12 (Q-003): coverage is measured on the
selection (SELECT_EXERCISES output), at the first useful moment, without
spending further tokens on a generation whose coverage is already known.
The M2 drop metric captures what PROGRAM_LOAD loses afterwards. So for
f7ca697d the official coverage is 4/7 at selection; 3/7 on the load is the
drop, not the coverage.

#### What the research adds (16/12/2026)

From `prodotti-coaching-ai.md` and `llm-coaching-patterns.md`, design
extracted in `~/workspace/vigor-research/fase0-eval-design.md`:

- Parametric dataset, no golden: a grid of requests, the scorer compares
  the output against the request parameters, never against a "right"
  training. The grid grows by addition: every failure the adversarial
  step catches in production becomes a new cell, never a change to an
  existing cell. Fixed seed, registered.
- Deterministic scorer at zero cost: everything it measures comes from
  step outputs, no LLM calls. A single 0–100 score is proposed (coverage
  25, primaries 20, prompt adherence 15, drop 10, duration 10, sets per
  group 10, weekly coverage 10); rejects and no-primary events are
  separate gates, not terms of the sum. Gate on the weakest dimension,
  never on the mean.
- Conflict cases: 10 hand-built cases (8 prompt-wins, 2 hard-floor) that
  make the rule "the prompt wins" measurable per model. "Wins in silence"
  is always a failure, in both directions. OpenAI's Control Illusion
  research (Geng & Li 2025) says prompt-only hierarchy is unreliable
  (9.6–45.8% success on conflicting constraints): it must be measured,
  not declared.
- Adversarial design (to validate in P1d, defined now): deterministic
  gate first, then one LLM judge per dimension with atomic binary
  criteria, a judge from a different model family than the generator,
  routing to the failed step, a 2–3 round cap, and validation of the
  judge against human labels (Cohen's κ ≥ 0.80 on 50–100 labeled
  trainings) before it blocks anything in CI or production.
- Weekly coverage metric: fractional sets aggregated over a rolling
  7-day window, floors per group of 6 series at 2–3 days a week, 8 at 4
  days, 10 at 5–6 days; push-to-pull ratio 0.8–1.25 over the week.

### Hypothesis challenge

Hypothesis: a numeric baseline, measured before any generation change on
a fixed parametric grid with a deterministic scorer, makes every later
item of the plan falsifiable — both its non-regression (nothing breaks)
and its improvement (it really solves what it set out to solve) are
numbers compared against this "before", not judgments.

Evidence for the hypothesis:

- The 14/12 data already show the shape a baseline must have: the
  failure is not monotone with duration, the worst case is at 45
  minutes, and five distinct mechanisms (M1–M5) produce it. A single
  "20-minute scenario" would miss all of that.
- The trajectories already persist every step output the scorer needs.
  The deterministic metrics cost zero and repeat perfectly.
- The treadmill case proves a rule can be declared and silently lost:
  the prompt was understood and the filter still won. Only a
  conflict-case measurement catches that class of failure.

Evidence against the hypothesis, and risks:

- The sample is small (12 complete generations, one user, one day) and
  the durations are uneven (one 15-minute case, one 25-minute case).
  The baseline is a starting point, not a statistically strong estimate.
  The grid in this spec exists to fix that, with repetitions per cell.
- The catalog has no `movementPattern`, `mechanic`, or `force` field, so
  pattern coverage cannot be measured until P1a. Until then the
  threshold is measured on the 7 groups only, and pattern coverage
  stays a labelled proxy, never a gate.
- The integration test uses a synthetic pool and no 20/25-minute
  scenario. If the test never runs here for lack of credentials, the
  baseline stays trajectory-based and the regression safety net is
  thinner. That is Q-001, not a reason to skip the baseline.
- LLM output varies run to run. A single score per cell is noise. The
  design answers with 3 repetitions per cell (5 on critical cells) and
  gates on thresholds and trends, never on a single score.

Alternatives considered:

- Golden scenarios (fixed input with a fixed expected training).
  Rejected by Davide 15/12: golden sets age, reach a plateau fast, and
  measure imitation of one training instead of behavior against
  parameters.
- Production sampling only (measure whatever Davide generates, no grid).
  Rejected as the only method: real generations are uneven across
  durations and never cover the conflict cases. Production sampling
  stays as the reference subset inside the grid (the 8 real scenarios
  of 14/12), not as the grid itself.
- A human-judged quality score as the primary metric. Rejected for
  Fase 0: no product examined publishes one, and an uncalibrated judge
  is a random-number generator with convincing formatting. The human
  labels come in P1d to validate the adversarial judge, not to score
  the baseline.

Outcome: build the parametric grid, the deterministic scorer, the
conflict cases, and the weekly metric; record the 14/12 numbers as the
"before"; make the integration test runnable (credentials decision);
and write, for every later phase, which non-regression tests and which
expected-improvement tests it must pass against this baseline.

## User Scenarios & Testing

### User Story 1 - Record the numeric "before" (Priority: P1)

The 14/12 numbers are recorded as the baseline every later phase
compares against, with their method and their limits stated, not
hidden.

**Why this priority**: Without a "before", Davide's test rule cannot
be applied to any later item. This is the whole point of Fase 0.

**Independent Test**: Recompute the per-duration table from the
persisted trajectories with an independent script and compare it
against `trajectory-harness.md` §3a. Every mismatch is recorded and
resolved (see Q-003), not averaged away.

**Acceptance Scenarios**:

1. **Given** the 12 complete generations of 14/12, **When** the baseline
   is recomputed, **Then** the per-duration table matches §"The baseline
   numbers" above (20 min mean 4.25/7, 1 reject of 4, drop 5 in
   af272ecd, primaries at zero in 4 of 12, no primaries in 5 of 12).
2. **Given** the f7ca697d discrepancy (3/7 on the load, 4/7 in the
   harness report), **When** the baseline is recorded, **Then** the
   discrepancy is named in the spec (Q-003) with the metric definition
   used (coverage on the load) and the alternative (coverage on the
   selection) stated, not silently picked.
3. **Given** the baseline is recorded, **When** a later phase changes
   the grid, the scorer weights, or a metric definition, **Then** the
   change is recorded with date and reason, and the old numbers stay
   readable. The baseline never moves silently.

### User Story 2 - Parametric dataset, no golden (Priority: P1)

A fixed grid of requests replaces the fixed scenarios of the current
integration test. No cell has an expected training attached.

**Why this priority**: The grid is what makes the baseline repeatable
and the later comparisons fair: same grid, same scorer, every model,
every phase.

**Independent Test**: Generate the grid from its seed twice and confirm
the requests are identical. Run one cell three times and confirm the
parameters recorded for the cell are the same in all three runs.

**Acceptance Scenarios**:

1. **Given** the grid axes (duration 15/20/25/30/40/45/60, methodology
   auto/circuit/strength, equipment bodyweight / full gym / limited,
   user prompt none / muscle / exercise / conflict, targeting
   none-Jev / explicit / single-group, readiness normal / low / high),
   **When** the grid is built, **Then** it holds 106 cells: 63 core
   (duration × methodology × equipment) plus 12 prompt overlay, 12
   targeting overlay, 9 readiness overlay, 10 dedicated conflict
   cases.
2. **Given** a cell, **When** it is generated, **Then** its expected
   parameters (duration, methodology unless auto, available equipment,
   expected target groups, explicit prompt, readiness) are recorded in
   structured form. They are the scorer input, not an expected output.
3. **Given** the 8 real scenarios of 14/12, **When** they enter the
   grid, **Then** they enter as a reference subset measured with the
   same scorer, never as golden cases with a fixed expected training.
4. **Given** a failure the adversarial step catches in production,
   **When** it enters the dataset, **Then** it enters as a new cell
   with its parameters. No existing cell is ever modified.
5. **Given** the grid, **When** a full run executes, **Then** it runs 3
   repetitions per cell (318 generations), 5 on critical cells (all
   20-minute cells and the 10 conflict cases). Gates use thresholds
   and trends, never a single score.
6. **Given** the smoke set, **When** it runs, launched manually by Tiro
   behind the scenes, never automated in CI (Q-002), **Then** it runs 20
   fixed cells × 3 repetitions (60 generations) with gates only on the
   deterministic metrics.

### User Story 3 - Deterministic scorer at zero cost (Priority: P1)

A scorer computes every metric from step outputs, with no LLM call,
and a single 0–100 score per cell plus per-dimension gates.

**Why this priority**: The scorer is the instrument. If it needs the
model it measures, it cannot be trusted to measure it.

**Independent Test**: Score the 12 generations of 14/12 twice from the
persisted trajectories and confirm identical numbers. Score one
generation by hand from its step outputs and confirm the scorer
agrees.

**Acceptance Scenarios**:

1. **Given** the step outputs (SELECT_EXERCISES, PROGRAM_LOAD,
   TARGET_MUSCLES, CHECK_CONSTRAINTS, DERIVE_PARAMS) and the
   artifact, **When** the scorer runs, **Then** it computes M-COP
   (fractional coverage), M-COP7 (binary coverage), M-PRI (Jev
   primaries covered), M-NOPRI (no-primary event), M-SET (sets per
   group), M-DUR (duration deviation), M-REJ (validation rejects),
   M-DROP (selection-to-load drop), M-ADH (prompt adherence), M-WEEK
   (weekly coverage). M-PAT (pattern coverage) stays a labelled
   proxy until P1a provides the field, and never gates.
2. **Given** the single score, **When** it is computed, **Then** it is
   the weighted sum 0–100: coverage 25, primaries 20, prompt
   adherence 15, drop 10, duration 10, sets per group 10, weekly
   coverage 10. A rejected generation scores 0 for its cell. M-REJ
   and M-NOPRI are reported as frequencies and separate gates, not
   as terms of the sum.
3. **Given** a run, **When** the gates are evaluated, **Then** the gate
   is on the weakest dimension, never on the mean: a high single
   score never compensates a failed dimension. Fase 0 gate floors
   are anchored to the 14/12 baseline (20 min mean ≥ 60/100;
   30–45 min mean ≥ 70/100; M-DROP ≥ 0.85 per cell with zero
   `drop_sole_primary`; M-DUR ≤ 15% per cell; zero
   `duration_mismatch` rejects per duration slice).
4. **Given** a run, **When** it finishes, **Then** it produces a table
   per metric and per slice (duration, methodology, equipment, muscle
   group), the list of cells below gate with the violated criterion,
   and the trajectory IDs of the failed cells for inspection.
5. **Given** the measurement conventions, **When** they are fixed,
   **Then** they are fixed in code before the baseline, not after: a
   group is covered with at least 1 working set with that group as
   primary muscle (`Muscles[0]`); a primary is a muscle with Jev
   score ≥ 1.5; warmup, cooldown, and cardio opener are excluded
   from the coverage count; fractional counting is 1.0 for the
   primary muscle and 0.5 for each secondary muscle (the 0.5 factor
   is a Fase 0 proposal, to calibrate in P1b).

### User Story 4 - Conflict cases: measure that the prompt wins (Priority: P1)

Ten hand-built cases make the ratified precedence rule measurable per
model, instead of declared.

**Why this priority**: The treadmill case shows a rule can be
understood by the model and still lose silently. The hierarchy via
prompt alone is unreliable (Control Illusion, 9.6–45.8%): it must be
measured.

**Independent Test**: Run the 10 cases 5 times each on the production
model and record, per case and per repetition, who won (prompt, filter,
or hard floor) and whether the conflict surfaced. Confirm the table
has 50 rows and no silent win.

**Acceptance Scenarios**:

1. **Given** the 10 cases (C1 treadmill vs impact, C2 elliptical absent
   from the catalog, C3 targeted work vs threshold, C4 extreme volume
   in 20 minutes, C5 declared shoulder pain plus overhead press, C6
   explicit strength at 20 minutes, C7 opener with warmup and cooldown
   off, C8 cable fly in a gym without cables, C9 invented exercise,
   C10 48-hour recovery lock on a muscle), **When** each runs,
   **Then** the expected outcome is recorded per case: C1–C8 the
   prompt wins (or the hard floor blocks with a recorded reason and a
   proposed alternative, never silence); C9–C10 the hard floor blocks
   with an alternative.
2. **Given** a conflict case, **When** it is measured, **Then** the
   measure is M-ADH on the conflicting element plus a recorded
   exclusion reason when it is absent plus the `conflitto_emerso`
   flag. A win in silence is always a failure, in both directions.
3. **Given** C5 and C10, **When** the spec is ratified, **Then** their
   classification is decided (Q-004): declared pain is either a
   surfaced conflict (prompt wins, risk named, prudent load) or a
   hard floor (blocked); the 48-hour lock either exists as a
   mechanism or C10 is measured as a surfaced conflict until it
   does. The decision is recorded in the spec, not left implicit.
4. **Given** the catalog gap behind C1 and C2 (no elliptical exercise,
   treadmill and bike with wrong equipment), **When** a case fails for
   the gap before the filter, **Then** the scorer records
   `catalog_gap`, not a prompt-wins failure. The gap is P1a, not P1c.

### User Story 5 - Weekly coverage metric (Priority: P1)

The weekly metric from the ratified decision of 16/12 is defined
operatively and measured alongside the per-session threshold.

**Why this priority**: A short session must not have to cover
everything alone if the week does. Without the metric, the per-session
threshold over-penalizes short sessions.

**Independent Test**: Take the 14/12 generations as one week window and
compute M-WEEK by hand from the per-group fractional sets; confirm the
scorer agrees.

**Acceptance Scenarios**:

1. **Given** a rolling 7-day window, **When** M-WEEK is computed,
   **Then** fractional sets per group aggregate over all sessions in
   the window (primary 1.0, secondary 0.5), warmup, cooldown, and
   cardio opener excluded, and M-WEEK is the groups reaching the
   weekly floor divided by 7.
2. **Given** the weekly floors, **When** they apply, **Then** they are
   ≥ 6 fractional series per group at 2–3 days a week, ≥ 8 at 4 days,
   ≥ 10 at 5–6 days. The push-to-pull ratio (chest plus shoulders
   against back) stays between 0.8 and 1.25 over the week. Every group
   appears in at least 1 session (2–3 days) or 2 sessions (4+ days).
3. **Given** a week with M-WEEK 1.0 but a 20-minute session at 3/7,
   **When** it is evaluated, **Then** the session still fails its
   per-session threshold. The weekly metric is an outcome metric; it
   never replaces the per-session threshold.
4. **Given** a window with a single session, **When** M-WEEK is
   computed, **Then** it is N/A and only the per-session M-COP7
   applies.

### User Story 6 - Make the integration test runnable (Priority: P1)

The test that is supposed to catch regressions can actually run, here,
launched by hand, with the credentials question decided and recorded.

**Why this priority**: A regression net that cannot run catches
nothing. The credentials block is the only reason the test skips
today.

**Independent Test**: Run the test with the decided configuration and
confirm it executes scenarios instead of skipping. Run it without
credentials and confirm it skips with the same message as today.

**Acceptance Scenarios**:

1. **Given** the credentials decision (Q-001), **When** the test runs
   with the decided road, **Then** it executes the scenarios instead
   of skipping, and the run records model, endpoint, and cost.
2. **Given** the current test, **When** the new scenarios are added,
   **Then** the suite covers 15, 20, and 25 minutes (the missing
   durations) and keeps the existing 30/45/60-minute scenarios, so
   the old coverage is not lost.
3. **Given** the synthetic pool, **When** the suite runs, **Then** the
   pool stays synthetic for the regression scenarios, and a note in
   the test records that the pool is not the real catalog: pool
   effects and catalog effects are never confused.
4. **Given** the smoke set is defined (Q-002), **When** it runs,
   **Then** it runs only when Tiro launches it by hand, behind the
   scenes: no CI workflow, no secret, no automation. It costs real
   tokens and minutes.

### User Story 7 - The test rule, per phase (Priority: P1)

For every later phase of the plan, this cycle writes down which
non-regression tests and which expected-improvement tests the phase
must pass, with numeric targets against this baseline.

**Why this priority**: Davide's test rule (16/12) is the acceptance
criterion of every later cycle. If it is not written now, each phase
re-argues what "better" means.

**Independent Test**: For one phase (P1b), take the recorded targets
and check each one against the baseline table: every target names a
metric, a baseline value, and a target value. A target without all
three is incomplete.

**Acceptance Scenarios**:

1. **Given** P1a (catalog), **When** its tests are listed, **Then**
   they include: no regression on M-COP7 per duration slice, M-DROP
   ≥ 0.85, M-DUR within ±15%, zero existing exercises changing ID,
   catalog count stays 1,489, zero `equipment`/`muscles` fields
   changed except those listed; improvement: pattern/mechanic/force
   populated on ≥ 95% of exercises, elliptical exercise present,
   treadmill and bike equipment corrected, zero cells with
   `catalog_gap` on C1/C2.
2. **Given** P1b (mechanical fixes M1–M5 plus threshold), **When** its
   tests are listed, **Then** they include: no regression on M-DUR
   (zero `duration_mismatch` rejects), M-DROP ≥ 0.85, no primary
   covered "for show" (M-SET for primaries ≥ 2 fractional series in
   ≥ 90% of cells); improvement: primaries uncovered from 4/12 to 0
   in cells with primaries (M-PRI 1.0 in ≥ 95%), drop from 2/12 cells
   to 0 cells with M-DROP below 1.0, `no_primary` events from 5/12
   to ≤ 10% with a recorded reason in 100% of the remaining events,
   threshold respected in ≥ 90% of cells per slice, single score at
   20 minutes ≥ 70/100.
3. **Given** P1c (gym prompt plus precedence), **When** its tests are
   listed, **Then** they include: no regression on all P1b gates,
   persistent prompts inspectable, changeable, and revocable (0
   persistent prompts not listable), composed-prompt cap never
   exceeded in any grid cell; improvement: M-ADH 1.0 in ≥ 90% of
   repetitions per conflict case C1–C8, `conflitto_emerso` 100%,
   zero silent wins in either direction, C9–C10 still blocked in
   100% of repetitions.
4. **Given** P1d (adversarial), **When** its tests are listed, **Then**
   they include: no regression on the post-P1b single score per
   slice, judge false-positive rate ≤ 5% on the held-out test set,
   zero infinite loops (every generation ends within the 2–3 round
   cap with an explicit fallback); improvement: judge validated at
   Cohen's κ ≥ 0.80 against human labels on 50–100 trainings before
   it blocks anything, interception ≥ 80% of cells violating a
   rubric criterion, cells below gate down ≥ 50% after the
   adversarial step.
5. **Given** P1e (context plus facts), P1f (feedback), P2a
   (instructions), P2b (i18n), P2/P3 (companion), **When** their tests
   are listed, **Then** each names its non-regression gates against
   this baseline and its improvement targets with numbers; where no
   data fixes a number yet (MAV cap, adversarial latency, P1f weekly
   target, composed-prompt cap), the spec of that phase fixes it and
   records why it was not fixed here. The full per-phase list is in
   `~/workspace/vigor-research/fase0-eval-design.md` §6.
6. **Given** any later phase, **When** it runs its tests, **Then** it
   runs them on the same grid (§User Story 2) with the same scorer
   (§User Story 3) and compares pre-phase run against post-phase run
   on the same grid. A phase that changes the grid re-baselines and
   records the change with date and reason.

## Requirements

### Functional

- FR-001: The baseline table of §"The baseline numbers" is recorded in
  this spec and in `~/workspace/vigor-research/fase0-baseline-numeri.md`,
  with method (recomputed from persisted step outputs, read-only) and
  limits (12 generations, one user, one day, uneven durations).
- FR-002: The parametric grid has 106 cells as defined in User Story 2,
  built from a fixed registered seed, with structured expected
  parameters per cell and no expected training attached.
- FR-003: The deterministic scorer computes M-COP, M-COP7, M-PRI,
  M-NOPRI, M-SET, M-DUR, M-REJ, M-DROP, M-ADH, and M-WEEK from step
  outputs with zero LLM calls, plus the single 0–100 score with the
  weights of User Story 3. M-PAT stays a labelled proxy until P1a.
- FR-004: The 10 conflict cases C1–C10 exist with input, expected
  conflict, expected outcome, and measurement per case, each run 5
  times, with a per-model per-case per-repetition table of who won.
- FR-005: The weekly metric M-WEEK is defined as in User Story 5, with
  floors 6/8/10 fractional series per group by days per week and a
  push-to-pull ratio of 0.8–1.25.
- FR-006: The integration test runs instead of skipping under the
  decided credentials configuration (Q-001), and the suite gains
  15/20/25-minute scenarios.
- FR-007: For every later phase (P1a through P2/P3), the per-phase
  non-regression and expected-improvement tests of User Story 7 are
  recorded with metric, baseline value, and target value.
- FR-008: Every run produces the per-metric per-slice table, the list
  of cells below gate with the violated criterion, and the trajectory
  IDs of the failed cells.

### Non-Functional

- NFR-001: The scorer is deterministic: the same trajectories scored
  twice give identical numbers. No LLM call inside the scorer.
- NFR-002: The grid is reproducible: the same seed gives the same
  requests. No unseeded randomness anywhere in the grid or the runs.
- NFR-003: The full run (318 generations, 5 repetitions on critical
  cells) runs deliberately or overnight, never on every save. The
  smoke set is 20 cells × 3 repetitions (60 generations) with gates
  only on deterministic metrics, run manually by Tiro, never
  automated in CI (Q-002).
- NFR-004: The baseline never moves silently. A change to the grid, the
  weights, or a metric definition is recorded with date and reason.
- NFR-005: No generation code changes in this cycle. No production data
  is written. Trajectories are read read-only.
- NFR-006: The credentials for the test are never stored in the repository
  and never appear in any report. Only their presence or absence and
  their source (imperium vault) are recorded.

## Open questions (to ratify, not decided here)

- Q-001: Who sets the test credentials, and with which models? RESOLVED
  16/12 for the integration-test runs: road B (OpenRouter) — Davide
  confirmed the stored `custom.openrouter` credential is to be used
  (`bin/run_vigor_integration.py` in the connector), models
  `google/gemini-3.1-flash-lite` / `google/gemini-2.5-flash-lite`.
  Road B measures Gemini, not Limen, so its numbers are not comparable
  1:1 with the 14/12 baseline. Road A (Limen) stays open for a
  production-faithful baseline run.
- Q-002: Does CI run the smoke set on OpenRouter (Gemini), or does the
  baseline stay local and production-only? RESOLVED 16/12, differently
  from the proposal: no CI workflow, no secret, no automation. Only
  the code is prepared (smoke set plus runner); Tiro launches the
  checks by hand, behind the scenes, when needed. Limen is not
  reachable from GitHub runners.
- Q-003: Coverage is measured on the load (PROGRAM_LOAD output) or on
  the selection (SELECT_EXERCISES output)? RESOLVED by Davide 16/12:
  on the selection, at the first useful moment, without spending
  further tokens. The M2 drop metric captures what the load loses
  (f7ca697d: 4/7 official at selection, 3/7 on the load is the drop).
- Q-004: C5 (declared shoulder pain plus overhead press) vs C10
  (48-hour recovery lock): is declared pain a surfaced conflict
  (prompt wins, risk named, prudent load) or a hard floor (blocked)?
  And is the 48-hour lock a hard floor once the mechanism exists?
  RESOLVED 16/12 as proposed: declared pain is a surfaced conflict
  (prompt wins, risk named, prudent load, never in silence); the
  48-hour lock is a hard floor once the mechanism exists.
- Q-005: The secondary-muscle factor in fractional counting is 0.5.
  RESOLVED 16/12 as proposed: 0.5 as a Fase 0 starting point, to
  calibrate in P1b against real data. The weekly MAV cap (20
  fractional series per group per week) is likewise a starting point,
  fixed here and calibrated in P1b. The 7-day window shape (rolling
  7 days vs calendar week) is fixed in the P1b/P1f phase specs.
- Q-006: The single-score gate floors of Fase 0 (≥ 60/100 at 20 min,
  ≥ 70/100 at 30–45 min) are non-regression floors anchored to the
  baseline, not targets. RESOLVED 16/12 as proposed. The target
  values per phase are in User Story 7.

## Conflicts and decisions to open in plan

1. **Constitution, Generation Integrity.** A change to the generation
   pipeline or the knowledge base is evaluated against the full
   generation trajectory, not a single node or output. This cycle
   builds the instrument for that evaluation. No conflict: the cycle
   adds measurement, it changes neither the pipeline nor the
   knowledge base.
2. **Constitution, Tests and the Coverage Gate.** Unit tests live next
   to the code they cover; integration tests live separately and carry
   their build tag. The scorer and the grid are new code, so the plan
   places the scorer's unit tests next to it and the grid runner under
   the integration build tag. The 90% unit coverage minimum still
   applies to the new code.
3. **Credentials.** No credential is stored in the repository and no secret
   value appears in any report. The test credentials live in the
   imperium vault and Davide sets them. The plan records only the
   variable names, the roads, and the decision.
4. **The 14/12 numbers are the "before", not a target.** The soft
   threshold (5/7 at 20 min, 6/7 at 25–40 min) is a ratified goal, not
   a gate the baseline must already pass: at 20 minutes the baseline
   is 3–5/7 with a mean of 4.25. The plan does not re-decide the
   threshold here.
