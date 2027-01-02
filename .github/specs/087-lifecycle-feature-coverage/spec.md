# Cycle 087: lifecycle feature coverage matrix, gate and oracle

**Feature Branch**: `feat/087-lifecycle-feature-coverage`

**Created**: 2027-01-02

**Status**: draft, ratification by the owner pending. The owner
ordered the campaign on 2027-01-02: every app feature with actor
fit is exercised in lifecycle tests, and every Vigor change
censuses its lifecycle coverage impact before the cycle closes.

**Input**: feature census of 2027-01-02: 124 user-facing app
features, 79 with lifecycle fit, 45 without fit declared with
reason and alternative coverage. Favorite modifier, a pin
surface and an explicit avoid control do not exist in the
product and are declared, never invented. Workout evaluation
and issue reporting stay removed (cycles 078 and 086).

## Investigation outcome (hypothesis-first)

The census confirms the gap is evidence, not only exercise.
The actor intention is not persisted, so type, methodology,
prompt and partner coverage cannot be audited after a run.
The oracle asserts none of methodology served, requested
muscles or flags, prompt adherence, exclusion adherence,
partner presence, plan fidelity or favorite equipment. The
actor never sees readiness: the request field exists and
stays unpopulated, and the readiness-obedience trait is
unused. No deterministic gate stops a feature from silently
ceasing to be exercised.

Building the matrix, the gate, intention persistence and the
oracle assertions first is the correct order: cycles 088 to
090 add actor actions and guarantee slots, and each of those
cycles flips its features to enforced in the same registry.

## Scope

- `lifecycle/coverage`: the feature registry (every census row
  with fit, status, closing cycle, assertion or no-fit reason
  and alternative coverage), feature counters derived from
  persisted session evidence, and the sweep gate. The gate
  fails when an enforced fit feature has zero exercises across
  a complete sweep. A fit feature whose closing cycle has not
  landed is pending, declared with its cycle, never silently
  omitted and never faked as covered.
- Intention persistence: every session record carries the
  actor day intention as proposed, so coverage is auditable
  from `sessions.jsonl` alone.
- Oracle version 6: methodology served against requested,
  requested muscles and flags present, explicit-element
  adherence by prompt source (session and sticky prompts ride
  the request source, the gym prompt its own; a bound element
  missing without a recorded conflict loss is a silent loss),
  excluded exercises never served, partner presence, plan
  fidelity against the snapshot with deviation accounting,
  favorite-equipment metrics. Anomaly counts are not
  comparable with version 5 for the new classes.
- Actor readiness: the engine populates the actor request
  readiness at week start, and the readiness-obedience trait
  disposes deterministically: below the product plan-postpone
  score, an obedient draw rests the first planned train day.
- Manifest feature counters and enforced-missing list per
  run; `-coverage-check` on the lifecycle command gates a
  complete sweep of run directories.
- Lifecycle readme carries the permanent census rule where
  the next cycle finds it.

## Out of scope, declared pending

- 088: gym create/edit/delete/default, modifier variants,
  prompt and favorite edits, profile edits, aversions seeded,
  events with effect, per-session skip toggle.
- 089: flow, refine, alternative/edit, copy, partner add,
  plan edit/archive/day/postpone outcome, session goals,
  weekly-target duration, progress read, delete training.
- 090: vocabulary guarantee slots (methodologies, type,
  flags, mobility, bodyweight location), health external
  sessions, steps, sync delay, disconnect, feedback update,
  message always, actor prompt language. Flags the catalog
  cannot serve stay declared with typed re-plan coverage.

## Rules

The actor schema stays closed. The engine consumes the
backend as-is and duplicates no product logic. Vocabularies
come from knowledge or the backend record, never from a
hardcoded domain or language list. A defect the new oracle
finds on one generation gets a single-generation regression
test, per the standing lifecycle rule.
