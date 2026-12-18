# Cycle 021 — plan

**Status**: RATIFIED 18/12/2026 by Davide (Q-001–Q-010 as
proposed). Phases are work
organization, not commits: the cycle lands in one PR holding
exactly one signed commit.

## Decisions fixed in this plan

- **Baseline lock-in.** The fresh P1b baseline grid (label
  `p1b-baseline`, run 17/12/2026 on master `e9995452`, Limen
  runner) is the "before" for every item. It runs on the same
  runner and the same code as the 020-after grid, so its difference
  from that grid is pure runner variance. No generation-logic
  change lands before the baseline is recorded.
- **M1 is conditional on the fixture.** The M1 grid target is
  evaluable only after Phase 1 enriches the synthetic pool (R7).
  Until then the grid's M1 number is an artifact and is not
  reported as a product metric.
- **Budget first, selection second.** The priced-slot budget
  (Phase 2) lands before the reservation (Phase 3): the reservation
  spends slots, so the slots must exist first.
- **Compensation has two forms.** Same-pattern substitution when
  the muscle may train; budget reallocation when it must rest
  (Phase 4). The two are implemented and tested separately.
- **Fallback is recorded, never silent.** Every deterministic
  intervention (reservation fill, compensation, fallback, deload,
  cleanup) writes what it did into the step that applied it, so
  the trajectories stay reviewable.
- **No schema change is expected.** If a phase needs persisted
  state, it follows the migration rule (code-side canonical schema
  only).
- **Test rules (Davide, 16/12/2026).** Every item proves two
  things: no regression, and real improvement. Unit tests live
  next to the code they cover; integration tests live separately.
  Coverage stays ≥90% per package, measured with go1.26.1 (the
  `go.mod` toolchain). Local runs use the Limen runner only, never
  OpenRouter for reasoning; Jev stays on OpenRouter.

## Ratification record

- 2026-12-17: spec draft written (status DRAFT). Q-001–Q-010
  await Davide's ratification. No ratification yet.

## Phases

### Phase 0 — Anchor (before)

- Fresh P1b baseline grid: `TestTrainingEvalGrid` via the Limen
  runner on master `e9995452`, label `p1b-baseline`, JSONL in
  `~/workspace/vigor-research/runs-021/p1b-baseline.jsonl`.
- Anchor analysis: the §1 table of the investigation report,
  recomputed on the fresh grid; per-mechanism rates locked in.
- The 23-scenario suite anchor run (same runner, before any
  change).

### Phase 1 — Measurement preconditions

- Enrich the synthetic integration pool (R7): for every Type, at
  least one primary exercise per muscle group, same vocabulary as
  the real catalog. Fixture-only.
- Record the chosen methodology in the grid JSONL (R8): the
  scorer gains a methodology field per generation; the eval
  design's noted gap is closed.
- Prove the preconditions: the M1 guarantee fires on the enriched
  pool (injection count > 0 on the grid cells that failed before);
  the JSONL carries the methodology on every row.

### Phase 2 — Priced-slot budget (R1)

- PICK_STRATEGY receives the duration as priced slots (values per
  Q-001). The density band becomes a sanity floor (minimum 3 work
  exercises).
- At halved time the selection cuts exercises, not sets; at
  ≤20 min the strategy prefers compounds in superset (6–9 work
  sets).
- Unit tests on the slot table (boundary durations, margin rules);
  integration: the 20-minute strength cells and the targeting
  45-minute cells move first.

### Phase 3 — Coverage reservation (R2)

- Reserve slots per muscle (Jev primaries, calibration gaps,
  coverage) and per pattern (≥3 at ≤20 min), in the order of
  Q-002. The reservation runs before selection and the density
  cap cannot block a reserved slot.
- A slot that cannot be filled is reported in the step.
- The reservation honors the weekly MAV cap (Q-009).

### Phase 4 — Compensation and deload (R3, R5)

- Same-pattern substitution when CHECK_CONSTRAINTS removes
  exercises (tolerance per Q-005); budget reallocation to
  surviving groups when the muscle must rest.
- Single-exercise deload (trigger and numbers per Q-006).
- Integration: conflict cells C5/C8/C10 and the readiness cells;
  the compensated session's COP7 on surviving groups is measured.

### Phase 5 — Targeting fallback and cleanup (R4, R6)

- TARGET_MUSCLES fallback (rule per Q-003, threshold per Q-004),
  recorded in the step.
- Deterministic post-model cleanup + loud failure on zero usable
  exercises.
- Integration: the readiness overlay (low/high) and the conflict
  cells; `no_primary` rate and fallback records measured.

### Phase 6 — Verify

- Full grid via the Limen runner (380 generations, same shape);
  per-dimension targets from the spec test plan; gates on the
  weakest dimension.
- 23-scenario suite green; unit coverage ≥90% per package;
  gofumpt clean.
- Comparison report: fresh baseline vs verification grid, per
  mechanism, with the variance bound from the two pre-change
  grids (020-after vs P1b baseline).
