# Cycle 020 — tasks (FINAL)

**Status**: FINAL. Ratified by Davide on 2026-12-17. Checkboxes mark
done work only when the work is verified.

## Phase 0 — Anchor (before)

- [x] Snapshot the catalog: counts per field on all 1,489 exercises.
      (anchor: all five fields 0/1,489; patterns 56; mobility 112.
      Recorded in ~/workspace/vigor-research/runs-020/anchor.md.)
- [x] Freeze the ground-truth sets (202 MoveKit pairs, 150 Free
      Exercise DB pairs) with per-field values.
      (Measured on the pinned SHAs: 211 MoveKit pairs, 157 Free
      Exercise DB pairs, 315 exercises with >= 1 field. The
      investigation's 202/150 reproduce on the name route alone;
      the alias route adds the rest. See plan.md.)
- [x] Run the 23-scenario integration suite. Record the result.
      (PASS 23/23, 495.27s, log runs-020/anchor-23scenarios.log.)

## Phase 1 — Cardio fix

- [x] Correct equipment on `walking-on-incline-treadmill`
      (`treadmill`) and `stationary-bike-walk` (`stationary bike`).
- [x] Set an equipment value on `air-bike`.
      (NOT set, by recorded deviation: Vigor's air-bike is a floor
      abdominal exercise, not the Assault Bike machine. It
      correctly carries no equipment. See plan.md ratification
      record; the review overrides its crosswalk fields.)
- [x] Add the six machine-cardio exercises (Q-005) with all four
      fields, instructions, type, mode and muscles.
      (Three existed: treadmill walk, stationary bike, rowing
      machine. Three added: running-on-treadmill,
      elliptical-trainer, stepmill. The four fields come from the
      Phase 3 mapping, like every other exercise.)
- [x] Test: equipment filter at the Anytime gym admits all six.
      No duplicate IDs. Validation script passes.
      (TestMachineCardioAtAnytimeGym passes; identifiers-unique
      passes. Field validation lands in Phase 4.)

## Phase 2 — Crosswalk ground truth

- [x] Pin both datasets by commit SHA. Record the SHAs in the plan.
      (Free Exercise DB 1970b4a8326c2e2f65d289aca7f9b7420fddf48e;
      MoveKit b660cc8b417aad4c6406befc321575ca680223e6.)
- [x] Run the exact match (name, alias, reference folder).
- [x] Emit the ground-truth set. No LLM in this phase.
      (runs-020/ground-truth.json; script
      knowledge/scripts/map_catalog.py crosswalk. Rules measured
      too: 1,212 proposals; rule vs ground truth pattern 89.7%,
      mechanic 88.7%, force 63.1%.)

## Phase 3 — Rules and LLM classification

- [x] Run the keyword rules as proposals. Record the proposal set.
      (1,212 proposals; rule-vs-GT pattern 89.7%, mechanic 88.7%,
      force 63.1%.)
- [x] Run the LLM classification (Limen) on the rest and on every
      rule disagreement. (v2 prompt, 1,492/1,492 classified; LLM-vs-GT
      diagnostic: pattern 91.9%, mechanic 86.0%, force 87.9%,
      primary 64.4%, secondary 25.4% exact-set.)
- [x] Human review: stratified sample of 100, plus every
      disagreement between methods. (Queue 259; overrides 67
      exercises, 114 fields; decisions in runs-020/review-decisions.md.)
- [x] Emit the enriched catalog with provenance per field, plus the
      accuracy report (per field, per method). (1,492/1,492 covered;
      diff +7,460/−0 lines; report in .github/specs/020-catalog/
      mapping-report.md.)

## Phase 4 — Model, loader, migration, reseed

- [x] Extend the backend `Exercise` model with the new fields.
      (commit 4e1e77a0.)
- [x] Extend the knowledge loader to read and validate them.
      (commit 4e1e77a0; rejection tests extended with 5 new-field cases.)
- [x] Add the code-side migration (canonical schema only).
      (AutoMigrate on the model; no ALTER/seed in code.)
- [x] Reseed from the enriched JSON. Validation fails the build on a
      missing field. (Local PG reseed 17/12: 1,492 rows, all five
      columns populated, sample values verified; cluster stopped after.)
- [x] Add the MoveKit attribution file. (knowledge/ATTRIBUTION.md,
      commit 4e1e77a0.)

## Phase 5 — Eval metric and verify

- [x] Add the pattern-coverage metric to the Fase 0 scorer.
      (commit 4e1e77a0; `m_pattern_coverage` + `patterns_covered`
      on every generation; PAT proxy untouched.)
- [x] Run the grid. Run the 23-scenario suite. Compare before/after.
      (Grid 17/12: test PASS 6717s, 380 runs; 23 scenarios 23/23
      PASS after one transient Limen 502, confirmed by retry.)
- [x] Check the Q-007 bar (95% agreement with ground truth).
      (Final-vs-GT exact set: pattern 96.2, mechanic 99.7, force
      97.5, primary 100, secondary 100 — passes per field and per
      set; see mapping-report.md.)
- [x] Verify: no regression, real improvement. Converge.
      (Grid mean 19.53 -> 70.63 is LLM-side variance, not a cycle
      win: duration_mismatch fell 271 -> 24 uniformly across cells
      with no generation-logic change; the run also took 112 min
      vs 67 min baseline. No new failures: the package FAIL is the
      pre-existing goleak leak, also present in the baseline run.
      Real improvement: the scorer now reports pattern coverage on
      every generation — mean 0.306, >0 on 334/380 rows; m_pat_proxy
      0.740 -> 0.733 and load_coverage 5.258 -> 5.261, no drop.)
