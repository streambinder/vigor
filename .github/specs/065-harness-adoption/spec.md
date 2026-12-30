# Cycle 065: agentic harness adoption for training generation

**Feature Branch**: `feat/065-harness-adoption`

**Created**: 2026-12-30

**Status**: ratified. Defaults ratified by the owner on
2026-12-30 ("Ratifico default, completa gate grid+lifecycle
a chunk"); decision 0015 ratified and merge plus deploy
ordered by the owner on 2026-12-31 ("Ratifico decisione
0015, mergia e deploya 065"), after the gate below passed.

**Input**: owner order of 2026-12-30: open the adoption cycle
for the agentic harness, with the full grid and the lifecycle
pilot as the gate. The decision is about the model, not the
provider. The production model stays whatever production runs;
the provider is irrelevant to the architecture decision. This
spec therefore says "production model" and "lite model", and
the code carries no provider-specific name, default, or branch.

## Evidence (cycle 062, hypothesis-first)

Cycle 062 measured four arms on the same 60 smoke cells, the
same deterministic scorer, and identical decision-model (Jev)
precompute and judge. Only two variables moved: architecture
(DAG nodes against one tool loop) and model strength.

| Arm | Architecture | Model      | Score | Rejects | Latency p50 |
| --- | ------------ | ---------- | ----- | ------: | ----------: |
| A   | DAG          | lite       | 79.91 |    4/60 |      30.5 s |
| B   | harness      | lite       | 37.72 |   34/60 |      49.9 s |
| C   | DAG          | production | 83.12 |    3/60 |      36.7 s |
| D   | harness      | production | 90.91 |    0/60 |      69.5 s |

Paired on the same rows, D against C is +7.79 mean points and
wins 49 of 60 rows. The result survives the week-term
sensitivity (+6.23). Zero silent wins, hallucinated IDs, and
forbidden exercises in every arm. Cost on the production model
is the decision model only, about $0.0005 per generation.

The hypothesis holds in conditional form. The tool loop is
superior with a strong model and collapses with a lite model:
22 of the 34 lite rejects are turn-cap loops that never
converge. Adoption is therefore a bet on the production model
staying strong. A future model downgrade reopens this decision
(decision register 0015).

Measured residues the adoption must carry, not hide:

- Premature text termination in 48 of 60 harness rows: the
  model answered with strategy text at turn 1 because the
  transport did not enforce a tool choice. Attempt retries
  absorbed every case, at 2.18 mean attempts and inflated
  latency. The production loop must not depend on an enforced
  tool choice.
- Latency about double the DAG (p50 69.5 s against 36.7 s in
  the smoke; both above historical production values, so the
  relative gap is the signal, not the absolute numbers).
- Progress steps name DAG nodes. The app must show the loop
  honestly instead of pretending nodes ran.

## Scope and defaults

1. **Standard training generation adopts the harness.** One
   tool loop replaces the strategy, selection, load, and
   creative LLM nodes. Derive, element resolution, feedback,
   reservation planning, deterministic repairs, the gate, and
   the judge stay the production code paths.
2. **Explicit programs, plan trainings, and flow stay on
   their current paths.** They were not measured in 062. The
   explicit-program path keeps the DAG; the plan path and the
   flow DAG do not change.
3. **The decision model is identical.** Health, history,
   constraints, pick-type, and muscle targeting precompute in
   parallel and inject as context with their why-trail. The
   adversarial judge runs after commit, unchanged. No new
   decision-model use inside the loop in this cycle.
4. **Tools are generic over knowledge data.** `search_exercises`
   returns only the servable pool, `price_load` prices exact
   targets, `validate` runs the deterministic gate on a draft,
   `commit` commits the last validated draft. Enforcement is
   tool-side: an ID outside the pool, an unpriced load, a
   block shape or duration outside the declared band cannot
   commit. No exercise, muscle, methodology, or language is
   special-cased. Knowledge stays in `knowledge/features`;
   the code extracts, the model interprets.
5. **Provider-agnostic transport.** The loop runs through the
   backend provider client: Responses primary, completions
   fallback, function tools on both surfaces, the generation
   conversation of cycle 058 reused. No provider-specific
   code, name, or default, as in cycle 063.
6. **Caps are declared and fail loud.** At most 12 model turns
   per attempt, a declared loop timeout, and a declared
   per-turn timeout. Text is never a commit: a text turn gets
   a bounded continuation inside the same attempt. Cap or
   timeout fails the attempt with a named error. There is no
   silent fallback to the DAG.
7. **Trajectory tells the truth.** The loop records its full
   tool trace. The strategy, selection, load, and copy steps
   carry the committed draft parts, so judge context, load
   targets, scorer, and why-trail keep reading recorded steps.
   Progress reports the loop as its own step; the app maps it
   to a localized label.
8. **Finalization loop-back reruns the loop, not a node.** A
   gate or judge rejection retries the harness attempt with
   the findings as feedback and the decision-model precompute
   reused. Restart-node ranking applies to the DAG path only.

## Gate before cutover (pre-registered)

Merge waits for both gates, run on the production model with
the decision model counted against the remaining experiment
budget. The grid runner defines the full grid; the smoke is
not the gate.

- **Grid.** The full training eval grid, harness path, chunked
  so the serial production model is never monopolized without
  yielding to real generations. Pass: mean score at or above
  the DAG smoke baseline arm C (83.12) on comparable terms,
  rejects at or below arm C's rate, zero contraindicated,
  hallucinated, forbidden, and silent-win rows. Latency and
  attempt counts are reported as the declared trade-off.
- **Lifecycle.** The identical pilot: experienced profile, one
  month, seed 42, oracle v2, provider actor, knowledge from
  the prebuilt image, never a local embedding bootstrap.
  Pass: zero generation failures, zero duration out-of-band
  sessions, demand mean not materially below the oracle-v2
  baseline (0.486), no new anomaly class. The pilot consumes
  the backend as-is; the harness is the backend under test.
- A gate that cannot complete in reasonable time without
  monopolizing the production model is declared incomplete,
  with the exact missing part and the completion form
  (chunked or overnight). An incomplete gate is not a passed
  gate, and the pull request says so.

## Defaults, ratified 2026-12-30

The owner ratified every default below on 2026-12-30
("Ratifico default, completa gate grid+lifecycle a chunk").

1. Loop timeout: 240 s per attempt, per-turn 90 s, inside the
   background generation budget. Ratified as stated; the gate
   latency report is the evidence to move it.
2. Continuations for text turns: at most 2 inside the turn
   cap, then the attempt fails loud. Ratified as stated.
3. Explicit programs: stay on the DAG in this cycle.
   Ratified.
4. Turn cap: keep the measured 12. Ratified.
5. Sampling: temperature 0.3 and a declared token cap per
   turn, as measured. Ratified as stated.

## Acceptance

Fixture tests beside the code:

- Tool enforcement: search returns only servable exercises;
  price returns exact targets and names unpriced work;
  validate reports pool, pin, contraindication, shape, rest,
  cap, load, and duration violations; commit refuses an
  unvalidated or violating draft.
- Loop: a scripted model commits through tools; a text turn
  continues inside the attempt; the continuation cap and the
  turn cap fail loud; a judge loop-back retries with feedback
  and reuses the precompute.
- Transport: Responses tool turns and completions fallback
  tool turns on fixture transports; tool results round-trip;
  no provider-specific name or default in the new code.
- Steps: the trajectory carries the tool trace and the draft
  steps; progress emits the loop step; the app label exists.
- Explicit program, plan, and flow paths are unchanged.

Gate acceptance is the grid and lifecycle criteria above,
reported with occupation time and decision-model spend.

## Gate status (2026-12-30/31, complete: passed after fix)

The gate ran chunked on the production model, head rebased on
master including cycle 066, CI green on the exact head. The
grid passes every criterion. The first lifecycle failed on
the validate/finalization divergence diagnosed below; after
the shared-finalization fix the identical lifecycle rerun
passes every criterion. The gate as a whole is therefore
**passed**. The owner ratified decision 0015 and ordered
merge and deploy on 2026-12-31.

Grid, 405 generations in six shards, three streams, pauses
between chunks, resumed after two VM restarts with no
duplicate rows:

- Mean score 90.35, median 91.93, against the arm C baseline
  83.12. The common week term recomputed from the week cells
  is 1.0, so provisional shard scores are final.
- Rejects 0 of 405, generation errors 0.
- Zero silent-win, hallucinated, forbidden, and
  contraindicated rows.
- Latency p50 129 s, p90 336 s under three parallel streams;
  mean attempts 1.71. Judge decision-model cost $0.0575,
  precompute on the same order, well inside the remaining
  experiment budget. Wall occupation about 6.5 hours.

Lifecycle, identical pilot (experienced, one month, seed 42,
oracle v2, provider actor, prebuilt knowledge):

- Outcome failed at day 18: 10 sessions served, 14 generation
  attempts, 4 failures, three of them exhausting day 18.
  The zero-failure criterion fails.
- Demand mean 0.44 over the 10 served sessions, below the
  0.486 baseline on an incomplete run. Zero duration
  out-of-band sessions served. Anomaly classes are the known
  work-type mismatch and under-challenge classes, no new
  class.
- Diagnosis: the failures are deterministic-gate block-shape
  rejections after commit (work blocks scaled to 1-2 repeats
  against a declared 3-4), plus one turn-cap loop. The draft
  validate tool reported the same drafts valid, so validate
  and finalization diverge: finalization quantizes rests,
  purges doses, and rescales duration a second time without
  opener protection, which can move repeats below the
  declared range after commit. The loop-back feedback then
  names a violation the model cannot reproduce through
  validate, and retries repeat it.

Minimal fix form: one shared finalization path for validate
and production, so the draft the model validates is
byte-for-byte the training the gate judges, with a regression
fixture reproducing the day-18 shape; then rerun the
lifecycle gate. The grid evidence stands and does not need a
rerun for that fix unless the fix changes served generation
beyond finalization parity.

## Shared finalization fix (owner order, 2026-12-31)

The owner ordered the shared-finalization fix and a
lifecycle-only rerun. Implemented on this branch, rebased on
master including cycle 067:

- One `finalizeDraft` path runs every deterministic
  post-commit transformation in production order: pool
  filtering, slot and reservation planning with muscle
  provenance, selection sanitize and cleanup, reservation
  fills, primary coverage, contraindication and rested
  filters, compensation, soft pins, targeted coverage, load
  targets and cleanup, survival, activity filters, deload,
  cautious and readiness scaling, rest quantization and the
  compound floor, feedback reasons, the conflict line in the
  copy, assembly, and the shared artifact normalization.
  Validate dry-runs it on cloned state (targeting scores
  included) and gates the finalized artifact; production
  calls the same path after commit and returns that artifact,
  recording the finalized strategy, selection, load, and copy
  steps. No second transform chain runs for the harness.
- One `FinalizeTrainingArtifact` normalization is shared by
  harness finalization and the service prepare: modifier
  canonicalization, weight-modifier attach, rest quantization,
  reps/duration purge, non-work strip, routine reorder, and
  duration scaling with the opener protected and restored.
  The service passes the opener and pin set from the recorded
  elements; a refine declares none and keeps its behavior.
  Preparing a finalized artifact is byte-idempotent.
- The day-18 regression fixture proves the divergence is
  closed: a draft leaving the reserved back and shoulders
  uncovered now fails validate with the block-shape repeats
  violation finalization creates, and the corrected draft
  validates and finalizes deterministically. Parity fixtures
  cover the protected opener, quantized rests, dose purge,
  modifier canonicalization and weight attach, routine
  reorder, AMRAP cap, and prepare byte-parity.
- Served-generation change beyond parity: none intended. The
  same transformations run in the same order on a committed
  draft; what changes is what validate sees, the opener
  protection in the service prepare (the second, unprotected
  rescale is gone), the recorded load and copy steps now
  mirror the judged artifact, and the AMRAP duration field
  carries the served work cap in the DAG return as it already
  did after prepare. The grid evidence therefore stands; the
  lifecycle rerun below is the remaining gate evidence.

Lifecycle rerun, identical pilot on the fixed head rebased
on master including cycle 067, prebuilt knowledge restored
from the catalog dump with no re-embedding, isolated
database verified free before the run:

- Outcome complete: 17 sessions served over 30 days, 17
  generation attempts, 0 failures. The zero-failure criterion
  passes, including day 18, which failed three times before
  the fix.
- Demand mean 0.492 over the 17 served sessions, at or above
  the 0.486 baseline (the baseline predates cycles 064, 066,
  and 067; the comparison carries that caveat). Zero served
  sessions outside the duration band (ratios 0.85-1.00).
- Anomaly classes are the known work-type mismatch,
  under-challenge, and muscle-imbalance classes, all present
  in the baseline pilots; no new class.
- Decision-model cost counted from the run log is $0.0057,
  inside the remaining cap. Runtime about 30 minutes.

Final gate verdict: the grid evidence above plus this
lifecycle rerun pass every pre-registered criterion.
