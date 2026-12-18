# Cycle 023 — tasks

Status: RATIFIED 18/12/2026 (Q-008 amended: blocking from day
one). Implementation in progress on feat/023-p1d.

## Phase 0 — Anchor (before)

- [x] Record before-numbers in the spec (grid anchor, probe cells
      S1–S5/P1–P3, generation latency)

## Phase 1 — Measurement repair (R1)

- [x] Scorer: composition cells scored truthfully (V2 artifact)
- [x] Non-regression anchor fixed and recorded in the spec
- [x] Conflict subset re-run; corrected before-numbers in spec

## Phase 2 — Deterministic gate completion (R2, R8)

- [x] Equipment-feasibility post-check, unit tests
- [x] Hard-constraint post-check, unit tests
- [x] Coverage metric recorded per generation (never a filter)
- [x] Gate results in the trajectory

## Phase 3 — Judge step, blocking (R3, R4, R5, R7, R8)

- [x] Judge state composition (request, program, copy, conflict
      records) with token budget
- [x] Criteria as binary questions, thresholds per Q-006
- [x] Judge call behind the gate, blocking from the first deploy
      (Q-008 as amended): structured findings into retry feedback,
      responsible step named, cap per Q-004
- [x] Judge-vs-pin conflict records the residual, pin wins
- [x] Judge-failure behaviour per Q-005, recorded either way
- [x] Probe cells S/P and conflict subset through the judge end
      to end, verdicts sanity-checked

## Phase 4 — κ validation (R6)

- [x] Labelling file generated from runs (failure-rich cells
      oversampled, dev/test split)
- [ ] Davide labels per-criterion binary verdicts (Q-007) —
      labelling file ready, labels pending at PR time
- [ ] Judge prompt and thresholds iterated on dev set — pending
      labels; probe/smoke calibration done, thresholds recorded
      in the spec converge
- [ ] κ measured once on held-out test set, per criterion and
      overall; model pin and prompt hash recorded — pending labels
- [ ] κ outcome recorded; κ < 0.80 reopens the paid-judge
      fallback question (Q-001); thresholds recalibrated —
      pending labels

## Phase 5 — Loop-back verification (R4, R7)

- [x] Best-attempt fallback at cap with residual recorded
- [x] Probe cells end-to-end: S2/S4/P1 intercepted, S1/S5/P3
      untouched
- [x] False-positive rate on clean generations measured

## Phase 6 — Verification and converge

- [x] Full grid vs R1 anchor, Q-006 floors, conflict cases green,
      silent wins zero
- [x] 23-scenario suite 23/23, coverage ≥ 90% per package
- [x] Latency and judge cost measured, worst case at cap
- [x] Converge section in spec: final numbers and deviations
- [ ] Squash to one signed commit, branch CI green on exact head,
      open PR (merge is Davide's)
