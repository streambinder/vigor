# Cycle 020: catalog fields — movement pattern, mechanic, force

**Feature Branch**: `feat/020-catalog`

**Created**: 2026-12-17

**Status**: RATIFIED by Davide on 2026-12-17. Q-001–Q-008 ratified as
proposed, with one amendment to Q-006: the attribution file also
states what was derived and changed from each source (CC BY 4.0
requires it). Implementation may start.

**Input**: the ratified plan of 16/12/2026
(`~/workspace/vigor-research/piano-consolidato.md`, P1a), the
investigation `~/workspace/vigor-research/catalog-p1a-investigation.md`
(17/12/2026), and Davide's test rule of 16/12/2026: for every item of
the plan, more tests and integration tests of validation that prove two
things — that nothing breaks (no regression) and that the item really
solves or improves what it set out to solve or improve.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays a
draft until Davide ratifies it. No code changes in this step.

The catalog holds 1,489 exercises. None of them carries a movement
pattern, a mechanic, or a force. The soft coverage threshold ratified
on 15/12/2026 asks for at least 3 movement patterns at 20 minutes or
less. That clause is unmeasurable today. The preference for
multi-joint exercises with short time has no field to read. It lives
only as a text heuristic. The antagonist superset rule (Zhang 2025)
needs push/pull per exercise. It has no field either.

The machine-cardio gap is separate and smaller. The catalog holds 4
machine-cardio exercises. Two carry the wrong equipment (`leverage
machine` on the treadmill and on the stationary bike). The elliptical
is absent. Davide's gym (Anytime Fitness, Terni) has a treadmill, a
stationary bike, an elliptical machine, a stepmill and a rowing
machine. The equipment vocabulary already contains all five IDs. The
catalog does not use them.

Decisions of Davide that bind this spec:

- The soft threshold (15/12/2026): at 20 minutes or less, at least 5
  muscle groups of 7 and at least 3 movement patterns. At 25–40
  minutes, at least 6 groups of 7. Above 40 minutes, no group
  threshold. The threshold is a selection goal and an eval metric,
  never a hard constraint.
- The plan order (16/12/2026): P1a catalog comes before P1b (mechanical
  fixes + threshold). P1a is the prerequisite. P1b consumes the fields.
  This cycle adds fields. It does not change generation logic.
- The test rule (16/12/2026): see Input above. The Fase 0 baseline is
  the "before" for every later item.
- One commit per PR (17/12/2026, unciae#238): this cycle lands in one
  PR holding exactly one commit, spec and implementation together.
  Work on the branch uses as many commits as needed. Squash to one
  signed commit before opening the PR.

## Investigation

Full report:
`~/workspace/vigor-research/catalog-p1a-investigation.md`.

Findings, all measured on 2026-12-17:

- The gap is total: `movementPattern`, `mechanic`, `force`,
  `primaryMuscles` and `secondaryMuscles` are present in 0 of 1,489
  records. The existing `patterns` field (56 of 1,489) holds
  contraindication slugs (`overhead-hanging`, `overhead-pressing`),
  not movement patterns. The new field must be named
  `movementPattern`.
- The sources are real and licensed. Free Exercise DB: 887 exercises,
  Unlicense, `force` and `mechanic` on 887 of 887 records. MoveKit:
  697 exercises, CC BY 4.0 (attribution required), `movementPattern`
  on 697 of 697 records, `mechanic` on 615 of 697.
- The pure crosswalk fails. Exact name matching covers 202 of 1,489
  exercises for the pattern (14%), 294 for the mechanic (20%) and 271
  for the force (18%). All three fields via exact routes: 168 of
  1,489 (11%). Vigor's catalog is larger than both sources and holds
  variants they lack.
- Fuzzy matching is unsafe. It proposes false friends (internal vs
  external rotation, decline vs incline bench, barbell vs dumbbell
  variants). It may propose candidates. It must never assign fields.
- Keyword rules on names reach 71.8% accuracy on the 202-pair
  ground truth and cover 1,210 of 1,489 names (81%). They fail on
  Mobility (0/8) and on the Isolation boundary. They are a first pass,
  not a ship decision.
- MoveKit's 14-pattern taxonomy contains non-patterns. `Isolation`
  is a mechanic. `Core`, `Mobility`, `Stretch` and `Cardio` are
  buckets. Only 9 are movement patterns in the strict sense.
- Both sources hold the missing cardio exercises with all four
  fields. Free Exercise DB lists Air Bike with equipment `body only`
  and force `pull`. Both are wrong. Source values need review even
  when they come from the crosswalk.
- Verdict: build it as a hybrid, not as the pure crosswalk. Exact
  crosswalk as ground truth, keyword rules as proposals, LLM
  classification (Limen, $0) for the rest, validated against the
  ground truth and checked by human review. The cardio fix is a
  separate, small, hand-written part.

## User Scenarios & Testing

### User Story 1 — the pattern threshold becomes measurable (Priority: P1)

Davide generates a 20-minute workout. The eval scorer reports how
many movement patterns the selection covers. Before this cycle the
scorer cannot compute that number: the field does not exist. After
this cycle it reports a number on every generation, and the soft
threshold (at least 3 patterns) is checkable.

Acceptance: the scorer computes pattern coverage on the Fase 0 grid
selections without errors, and the catalog coverage for
`movementPattern` is 100% of the work pool.

### User Story 2 — short time prefers multi-joint exercises (Priority: P1)

Davide generates a 20-minute workout. The selection prefers compound
exercises over isolation ones. Before this cycle the preference reads
only text heuristics. After this cycle it reads the `mechanic` field.

Acceptance: every exercise in the work pool carries `mechanic`
(compound or isolation), and the integration suite shows no regression
on coverage or duration.

### User Story 3 — antagonist supersets use push/pull (Priority: P2)

The supersets methodology pairs opposite exercises. Before this cycle
it has no push/pull field. After this cycle every exercise carries
`force` (push, pull or static).

Acceptance: every exercise in the work pool carries `force`, and the
field values match the crosswalk ground truth where it exists.

### User Story 4 — the elliptical exists (Priority: P1)

Davide selects his gym (Anytime Fitness, Terni) and generates a
workout. The pool contains an elliptical exercise. The treadmill and
stationary bike exercises carry their correct equipment. Before this
cycle the elliptical is absent and the other two carry `leverage
machine`.

Acceptance: the equipment filter at that gym admits the elliptical,
treadmill and stationary bike exercises, and the two corrected
exercises no longer claim `leverage machine`.

### Edge Cases

- An exercise with no clear pattern (for example a hybrid movement)
  gets its fields from the review queue, not from a guessed rule.
- A source value that contradicts the review (for example Air Bike as
  `pull`) loses to the review. The review is the authority, not the
  source.
- A future catalog addition without the new fields fails validation.
  The catalog cannot regress silently.
- The existing `patterns` field (contraindications) does not change.
  Nothing that reads it changes behavior.

## Requirements

### Functional Requirements

- **R1 — `movementPattern` on every exercise.** Add the field to
  `knowledge/features/exercises.json` and to the backend model. The
  vocabulary is decided by Q-002. Value: a list (an exercise may carry
  more than one pattern, as in MoveKit). Coverage: 100% of the work
  pool. Mobility-marked exercises (112) get their pattern too, from
  the same mapping.
- **R2 — `mechanic` on every exercise.** Add the field to the JSON and
  to the model. Vocabulary: `compound`, `isolation` (Free Exercise DB
  vocabulary, same as MoveKit). Coverage: 100% of the work pool.
- **R3 — `force` on every exercise.** Add the field to the JSON and to
  the model. Vocabulary: `push`, `pull`, `static` (Free Exercise DB
  vocabulary). MoveKit `forceType` values `hinge` and `other` do not
  map automatically. They go to the review queue (see Q-004).
  Coverage: 100% of the work pool.
- **R4 — `primaryMuscles` and `secondaryMuscles` (if Q-003 is ratified
  as proposed).** Add both fields to the JSON and to the model. Values
  are Vigor's 7 muscle groups (`chest`, `back`, `shoulders`, `arms`,
  `core`, `glutes`, `legs`). The mapping table from source muscle
  names to the 7 groups is part of the plan. The `muscles` field stays
  as it is. P1b fractional counting reads the new fields.
- **R5 — machine-cardio fix.** Correct the equipment of
  `walking-on-incline-treadmill` (`leverage machine` → `treadmill`)
  and of `stationary-bike-walk` (`leverage machine` →
  `stationary bike`). Set an equipment value on `air-bike`. Add the
  missing machine-cardio exercises for the gym (see Q-005), each with
  `movementPattern`, `mechanic`, `force`, `type`, `mode`, `muscles`,
  `instructions` and `equipment` filled in.
- **R6 — model, loader and migration.** Extend the backend `Exercise`
  model with the new fields. Extend the knowledge loader to read and
  validate them. Add the code-side migration for the canonical schema
  only (no ALTER, no rename, no value rewrite, per the migration
  rule). Reseed the catalog from the enriched JSON.
- **R7 — MoveKit attribution.** Add an attribution file to the repository
  (CC BY 4.0 requires attribution to MoveKit). Free Exercise DB needs
  no attribution (Unlicense). Cite both sources in the file.
- **R8 — reproducible mapping.** The mapping lives in a script in the
  repository. The script downloads the datasets, runs the exact match, the
  rules and the LLM classification, and emits the enriched JSON plus
  a report. The datasets are pinned by commit SHA, recorded in the
  plan. The script runs by hand. It does not run in CI.
- **R9 — validation bar.** The mapping passes the bar in Q-007 before
  the enriched JSON lands. A mapping that fails the bar does not land.
- **R10 — the pattern metric in the eval scorer.** The Fase 0 scorer
  reports movement-pattern coverage on selections. This cycle adds the
  metric. It does not change the threshold values and it does not
  change generation logic. That is P1b work.

### Key Entities

- **Exercise** (extended): `movementPattern` (list of pattern slugs),
  `mechanic` (`compound` | `isolation`), `force` (`push` | `pull` |
  `static`), `primaryMuscles` and `secondaryMuscles` (lists of the 7
  muscle groups, if Q-003 passes). Existing fields unchanged.
- **Movement pattern vocabulary**: decided by Q-002. Source:
  MoveKit's 14 labels.
- **Mapping script**: inputs are the two pinned datasets and the
  current catalog. Outputs are the enriched catalog JSON, a
  per-exercise provenance record (which method assigned each field),
  and a coverage/accuracy report.

## Non-requirements

- No change to generation logic. No DAG node changes. No prompt
  changes. P1b consumes the fields.
- No new exercises except the machine-cardio additions in R5.
- No change to the `patterns` contraindication field and nothing that
  reads it.
- No i18n work. No stills work. No facts work. Those are separate
  cycles (P2b, 017-stills, P1e).
- No images from Free Exercise DB or MoveKit. Free Exercise DB image
  copyright is unclear. MoveKit media are paid and excluded from the
  CC license.
- No nutrition facts. No change to `facts.json`.
- No CI job for the mapping. The script runs by hand.

## Test plan (provisional targets)

Per Davide's test rule of 16/12/2026, every item proves two things:
no regression, and real improvement.

- **Catalog coverage**: `movementPattern`, `mechanic` and `force`
  present on 100% of the work-pool exercises. `primaryMuscles` and
  `secondaryMuscles` present on 100% if Q-003 passes. A validation
  script fails the build on a missing field.
- **Classification accuracy**: the mapping agrees with the
  crosswalk ground truth (202 MoveKit pairs, 150 Free Exercise DB
  pairs) at or above the bar in Q-007. The report shows accuracy per
  field and per method.
- **No regression**: the 23-scenario integration suite stays green
  (same anchor as the 018 cycle). The Fase 0 grid runs without new
  failures. Coverage on selections does not drop.
- **Real improvement**: the scorer reports pattern coverage on grid
  selections (before: not computable). The Anytime gym equipment
  filter admits the elliptical, treadmill and stationary bike
  exercises. The two corrected exercises no longer claim `leverage
machine`.
- **Cost rule**: no local test runs via OpenRouter. Reasoning via
  Limen (stored credential `custom.limen`). Jev stays on OpenRouter
  because it exists only there.

## Open questions — for ratification

- **Q-001 — mapping method.** Proposal: the hybrid (exact crosswalk
  as ground truth + keyword rules as proposals + LLM classification
  for the rest, with human review). The pure crosswalk covers 11%
  fully and is rejected as a complete solution. Recommend: hybrid.
- **Q-002 — pattern vocabulary.** Proposal: store MoveKit's 14 labels
  verbatim for traceability, and count only the 9 true movement
  patterns (Squat, Hinge, Push, Pull, Lunge, Carry, Rotation, Hip
  Abduction, Plyometric) in the coverage metric. `Isolation`,
  `Cardio`, `Core`, `Mobility` and `Stretch` stay stored but do not
  count as movement patterns. Recommend: as proposed.
- **Q-003 — primary/secondary muscle split in this cycle.** Proposal:
  include it. Same sources, same review pass, zero marginal data
  cost. P1b fractional counting needs it. The alternative is to defer
  it to P1e. Recommend: include.
- **Q-004 — `force` values from MoveKit.** Proposal: vocabulary
  `push`, `pull`, `static`. MoveKit `forceType` `hinge` and `other`
  do not map automatically. They go to the review queue. Recommend:
  as proposed.
- **Q-005 — which cardio exercises to add.** Proposal: add the six
  machine-cardio exercises the gym has (treadmill walk, treadmill
  run, stationary bike, elliptical, rowing machine, stepmill),
  sourced from Free Exercise DB or MoveKit with all four fields
  filled. Correct the two wrong equipment values and set one on
  `air-bike`. The alternative is to add only the elliptical and fix
  the two values. Recommend: the six, since the sources already hold
  them and the gym already has the machines.
- **Q-006 — MoveKit attribution.** Proposal: a repository attribution file
  naming MoveKit (CC BY 4.0) and Free Exercise DB (Unlicense).
  Recommend: yes.
- **Q-006 amendment (ratified 17/12/2026).** The attribution file
  also states what was derived and changed from each source. CC BY
  4.0 requires it, next to credit and the license link.
- **Q-007 — validation bar.** Proposal: the mapping must agree with
  the crosswalk ground truth on at least 95% of the 202-pair
  MoveKit set and the 150-pair Free Exercise DB set, per field.
  Human review covers a stratified sample of 100 exercises and every
  disagreement between methods. Below the bar, the mapping does not
  land. Recommend: as proposed.
- **Q-008 — mapping script location and dataset pinning.** Proposal:
  the script lives under `knowledge/` (or `scripts/`, decided in
  plan), and the plan records the exact commit SHAs of both datasets
  used for the run. Recommend: as proposed.

## Conflicts and decisions to open in plan

- The migration rule: code-side migrations create only the canonical
  schema. The new columns come from a code-side migration. The data
  comes from the reseed. No manual value rewrite runs from code.
- The one-commit rule: the cycle lands in one PR with exactly one
  commit. The plan phases are work organization, not commits.
- If Q-003 is rejected, R4 and the mapping table drop out of scope
  and P1b must schedule the split separately.
- If Q-005 is reduced to the elliptical only, R5 shrinks to one
  addition plus three corrections.
