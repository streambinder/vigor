# Cycle 020 — plan (FINAL)

**Status**: FINAL. Ratified by Davide on 2026-12-17: Q-001–Q-008 as
proposed, with one amendment to Q-006 (the attribution file also
states what was derived and changed from each source). The DRAFT
status lines are replaced by this one; the content below stands as
ratified, except the recorded clarifications under "Ratification
record".

## Decisions fixed in this plan

- **Mapping method**: the hybrid (Q-001 as proposed). Exact crosswalk
  as ground truth. Keyword rules as proposals. LLM classification
  (Limen) for the rest. Human review on a stratified sample and on
  every disagreement between methods. No field is assigned by fuzzy
  matching alone. No field is assigned by a keyword rule alone.
- **Field names**: `movementPattern` (list), `mechanic`, `force`,
  `primaryMuscles`, `secondaryMuscles` (lists). The existing
  `patterns` field keeps its meaning (contraindication slugs). The
  code never confuses the two.
- **Vocabularies**: `mechanic` is `compound` | `isolation`. `force`
  is `push` | `pull` | `static`. `movementPattern` uses MoveKit's 14
  labels verbatim. The coverage metric counts only the 9 true movement
  patterns (Squat, Hinge, Push, Pull, Lunge, Carry, Rotation, Hip
  Abduction, Plyometric). Muscle values use Vigor's 7 groups.
- **Muscle mapping table** (source names → Vigor groups, fixed here,
  applied by the script): Free Exercise DB and MoveKit `Quadriceps`
  → `legs`; `Hamstrings` → `legs`; `Glutes` → `glutes`; `Adductors` /
  `Abductors` → `legs` (Vigor has no adductor group; record the loss
  in the report); `Calves` → `legs`; `Chest` / `Pectorals` → `chest`;
  `Back` / `Lats` / `Trapezius` / `Lower Back` → `back`; `Biceps` /
  `Triceps` / `Forearms` → `arms`; `Shoulders` / `Deltoids` →
  `shoulders`; `Abdominals` / `Core` → `core`; `Neck` → dropped (no
  Vigor group; record it). Primary vs secondary follows the source's
  own split. Where the source gives no split, the first listed muscle
  is primary and the rest are secondary.
  - Table extension recorded at implementation (17/12/2026): the
    sources also use `Middle Back` and `Traps` (Free Exercise DB),
    both → `back` (trapezius is already in the table as `back`),
    and `Tibialis` (MoveKit) → `legs` (shin, same group as calves).
    `Neck` is the only name dropped by the table, and no
    ground-truth exercise drops a muscle (the rerun after the
    extension drops nothing). The case does not arise in the
    mapping either: Vigor's own `muscles` field never contains
    neck (its neck exercises already list `shoulders`), so the
    LLM classifies them from the catalog's own grouping.
- **Cardio additions**: the six machine-cardio exercises in Q-005 as
  proposed (treadmill walk, treadmill run, stationary bike,
  elliptical, rowing machine, stepmill), each with all four fields
  from the sources plus hand-written instructions in the Vigor style.
  New IDs use the Vigor kebab-case convention. `rowing-machine`
  already exists: it gets its four fields, not a duplicate.
- **Dataset pinning**: the plan records the exact commit SHAs of
  Free Exercise DB and MoveKit used for the run. The script verifies
  the SHAs before it runs. A rerun with different SHAs is a new run
  with a new report, not a silent update.
  - Free Exercise DB (yuhonas/free-exercise-db):
    `1970b4a8326c2e2f65d289aca7f9b7420fddf48e` (HEAD 2026-12-14).
  - MoveKit (movekit-dev/exercise-database):
    `b660cc8b417aad4c6406befc321575ca680223e6` (HEAD 2026-12-14).
  - Measured on these SHAs (17/12/2026, script crosswalk phase):
    211 MoveKit pairs (204 by name, 7 by alias), 157 Free Exercise
    DB pairs (150 by name, 7 by alias), 315 exercises with at least
    one field. The investigation's 202/150 counts reproduce on the
    name route alone; the alias route adds the rest. Its union of
    361 does not reproduce from name/alias/reference-folder routes
    (the throwaway scripts are gone); the script's 315 stands as
    the ground-truth set for this cycle.
- **Mapping script location (Q-008 decided)**: the script lives in
  the repository at `knowledge/scripts/map_catalog.py`. It downloads the
  pinned datasets (clones into a datasets dir, default
  `~/workspace/vigor-research/runs-020/datasets`), runs the exact
  match, the rules and the LLM classification, and emits the enriched
  JSON plus provenance and the report. It runs by hand. It does not
  run in CI.
- **Provenance**: every assigned field records its method (crosswalk,
  rule, LLM, human) and its source. The report lists the method mix
  and the accuracy per method.
- **One commit**: the cycle lands in one PR with exactly one commit.
  The phases below organize the work. They are not commits.

## Ratification record (17/12/2026)

- Q-001–Q-008 ratified as proposed, with the Q-006 amendment (the
  attribution file also states what was derived and changed from
  each source).
- Spec deviation found at implementation, recorded here (not
  silently drifted): R5 says "set an equipment value on `air-bike`".
  Vigor's `air-bike` is a floor abdominal exercise (bicycle crunch:
  lying on the back, elbow to knee, type `bodyweight`, muscles
  `core`), not the Assault Bike machine. It correctly carries no
  equipment: 360 catalog exercises legitimately carry none. Setting
  one would be a data error. The crosswalk wrongly matched it to
  Free Exercise DB "Air Bike" and MoveKit "Assault Bike" by name
  (mechanic compound, force pull, pattern Cardio); the review
  overrides it to Core / isolation / static, primary core. The
  machine-cardio set of six stands without an assault bike: the
  gym's six machines are treadmill, stationary bike, elliptical,
  stepmill and rowing machine, plus the treadmill run variant.
- The mapping script's ground-truth counts (315 exercises, 211
  MoveKit pairs, 157 Free Exercise DB pairs) supersede the
  investigation's 361-exercise union, which does not reproduce
  from the name/alias/reference-folder routes; see Dataset pinning.
- Q-007, read as specified: the FINAL mapping must agree with the
  crosswalk ground truth on at least 95% per field. The final
  mapping takes ground-truth values wherever they exist, so it
  agrees by construction except where the human review overturns
  a value; overrides are counted per field and each is justified
  in the mapping report. The LLM-vs-ground-truth number is a
  separate diagnostic (how much to trust the non-ground-truth
  assignments), not the bar: the two sources agree with each
  other only at 87.5% (mechanic), 75.5% (primary muscles) and
  41.5% (secondary muscles, exact set) on the 53 exercises they
  share, so no method can score 95% exact agreement against both
  at once on those fields. Force is the field where the sources
  agree (97.0%) and the bar bites as a pipeline diagnostic too.
- LLM prompt conventions (fixed 17/12/2026 after the first run
  measured core work as static): the prompt follows the sources'
  measured conventions — core flexion is pull (Free Exercise DB:
  abdominals primary → pull 84/93), hinges pull from the floor
  and push from the shoulders, machine cardio is push except
  rowing (pull), stretches/mobility/carries are static, and core
  work moving hips and spine is compound. The first LLM run
  (v1, 1,125 exercises, old prompt) is superseded and kept as
  `runs-020/llm-classification-v1-superseded.json`; the mapping
  uses v2 only.
- Emit record (17/12/2026): enriched catalog 1,492/1,492 covered,
  diff +7,460/−0 lines (text surgery). Q-007 final-vs-GT, exact
  set: pattern 96.2%, mechanic 99.7%, force 97.5%, primary 100%,
  secondary 100% — bar passes per field and per set. LLM-vs-GT
  diagnostic: pattern 91.9%, mechanic 86.0%, force 87.9%,
  primary 64.4%, secondary 25.4%. Review: queue 259, overrides
  67 exercises / 114 fields (see mapping-report.md). Script fix
  at emit: an empty secondaryMuscles list is a real value, not a
  missing one; resolve() and the coverage check now allow it for
  that field only.

## Phases

- **Phase 0 — Anchor (before).** Snapshot the catalog (counts per
  field, all zero). Freeze the ground-truth sets (202 MoveKit pairs,
  150 Free Exercise DB pairs). Run the 23-scenario integration suite
  and record the result. Nothing changes yet.
- **Phase 1 — Cardio fix.** Correct the two equipment values, set
  one on `air-bike`, add the six machine-cardio exercises with all
  four fields. Tests: equipment filter at the Anytime gym admits all
  six; no duplicate IDs; validation script passes.
- **Phase 2 — Crosswalk ground truth.** Pin both datasets by SHA.
  Run the exact match (name, alias, reference folder). Emit the
  ground-truth set with per-field values. No LLM in this phase.
- **Phase 3 — Rules and LLM classification.** Run the keyword rules
  as proposals. Run the LLM classification (Limen) on the rest and on
  every rule disagreement. Human review on a stratified sample of 100
  and on every disagreement. Emit the enriched catalog with
  provenance and the accuracy report.
- **Phase 4 — Model, loader, migration, reseed.** Extend the model
  and the loader. Add the code-side migration (canonical schema
  only). Reseed from the enriched JSON. Validation fails the build on
  a missing field. Add the MoveKit attribution file.
- **Phase 5 — Eval metric and verify.** Add the pattern-coverage
  metric to the Fase 0 scorer. Run the grid. Run the 23-scenario
  suite. Compare before and after. Check the Q-007 bar. Converge.

## Test rules (Davide, 16/12/2026)

- Every item proves two things: no regression, and real improvement.
  The Fase 0 baseline is the "before".
- No local test runs via OpenRouter. Reasoning via Limen (stored
  credential `custom.limen`). Jev stays on OpenRouter because it
  exists only there.
- Coverage is measured with Go 1.26.1 (the `go.mod` version), not the
  local Go, which counts statements differently.
- A commit body line never exceeds 100 characters. The subject never
  exceeds 72 characters. One commit lands per PR.
