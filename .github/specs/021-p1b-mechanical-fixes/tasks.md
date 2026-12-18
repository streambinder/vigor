# Cycle 021 — tasks

**Status**: RATIFIED by Davide on 18/12/2026 (Q-001–Q-010 as
proposed, no amendments). Implementation complete; verification
complete; converge numbers in spec.md.

## Phase 0 — Anchor (before)

- [x] Fresh P1b baseline grid run via the Limen runner
      (`TestTrainingEvalGrid`, label `p1b-baseline`, master `e9995452`)
- [x] Anchor analysis: §1 table recomputed on the fresh grid,
      per-mechanism rates locked in, investigation report §11 filled in
- [x] 23-scenario suite anchor run (same runner, before any change)

## Phase 1 — Measurement preconditions

- [x] Enrich the synthetic integration pool: one primary exercise
      per muscle group per Type (R7, Q-007)
- [x] Record the chosen methodology in the grid JSONL (R8)
- [x] Prove the preconditions: M1 guarantee fires on the enriched
      pool; methodology present on every JSONL row

## Phase 2 — Priced-slot budget (R1)

- [x] Priced-slot table in PICK_STRATEGY (values per Q-001)
- [x] Density band as sanity floor (minimum 3 work exercises)
- [x] Cut exercises, not sets, at halved time; compounds in
      superset at ≤20 min
- [x] Unit tests on the slot table (boundaries, margins)

## Phase 3 — Coverage reservation (R2)

- [x] Reserve slots per muscle (Jev primaries, calibration gaps,
      coverage) and per pattern (Q-002)
- [x] Reservation runs before selection; cap cannot block a
      reserved slot
- [x] Unfillable slots reported in the step; MAV cap honored (Q-009)

## Phase 4 — Compensation and deload (R3, R5)

- [x] Same-pattern substitution (tolerance per Q-005)
- [x] Budget reallocation when the muscle must rest (Q-005)
- [x] Single-exercise deload (trigger and numbers per Q-006)
- [x] Integration: conflict cells C5/C8/C10, readiness cells

## Phase 5 — Targeting fallback and cleanup (R4, R6)

- [x] TARGET_MUSCLES fallback (rule per Q-003, threshold per Q-004),
      recorded in the step
- [x] Deterministic post-model cleanup + loud failure on zero usable
      exercises
- [x] Integration: readiness overlay, conflict cells

## Phase 6 — Verify

- [x] Full grid via the Limen runner (380 generations, same shape)
- [x] Per-dimension targets from the spec test plan (M1 conditional
      on Phase 1; M2–M5, threshold, targeting block, Q-006 floors)
- [x] Unit coverage ≥90% per package; gofumpt clean
- [x] 23-scenario suite green
- [x] Comparison report: baseline vs verification grid, per
      mechanism, with the variance bound
