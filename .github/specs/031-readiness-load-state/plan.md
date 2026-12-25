# Cycle 031 plan: one recent-load state for readiness and generation

Status: ratified 2026-12-25, Q-001 to Q-012 as proposed, with
two binding owner conditions: proven modern scientific basis
with heuristics labelled and calibrated, and bubble-up of every
applied load reduction into the creative summary, training and
mobility alike.

## Evidence audit outcome

The audit (spec, Literature) finds no contradiction that stops
the ratified design. Direction is supported: rest per group,
48-hour window after hard work, effort as fatigue marker,
fractional counting for stimulus accounting. Exact numbers are
operational heuristics: tier thresholds 6 and 3, the 72-hour
cut-off, cautious factors, the single-signal cap, and score
magnitudes. The spec labels each one and cites primary sources.
Two audit corrections land in the spec: Currier et al. 2026 is
the current ACSM resistance-training stand and gives no
48-hour rule, so the window rests on recovery studies; and
cumulative load across sessions is a named known limit, with
window aggregates recorded for a later calibration.

## Threshold calibration

Numbers from the cycle 025 final grid, 400 generations,
fractional sets per group as the scorer counts them (1.0
primary, 0.5 secondary, block repeats as sets):

- Core full-body 20 minutes: median group 3 fractional sets,
  median 0 groups at or above 6, median 4 groups at or above 3.
- Core full-body 30 minutes: median 0 groups at or above 6,
  median 5 groups at or above 3.
- Core full-body 45 minutes: median 4 groups at or above 6,
  median 7 groups at or above 3. A long full-body session at
  this volume rests several groups the next day. That is a
  rotation, not a defect: the same volume repeated daily is
  exactly what the frequency evidence does not support.
- Targeted and prompt cells: the named group sits far above 6
  (median session maximum 7.5 to 16.5 by cell family), so a
  hard targeted session rests its group, as designed.
- The C10 fixture, 4 repeats of two chest-primary exercises,
  counts 8 fractional chest sets: hard tier, inside the
  studied dose range when effort is high.

Calibration verdict: keep 6 and 3. Short and medium full-body
work rarely rests a group. Long or targeted work does. Moderate
caution fires often at 0.9 factor, a mild cut with rest
compensation. Targeted cells measure over-restraint directly;
a cell failure on coverage or duration reopens the threshold
with numbers, before any merge.

## Approach

One pure derivation in the model package, computed on read,
never stored. It reads completed sessions, feedback, linked
heart rate, external sessions, and catalog exercises resolved
by ID. Homepage readiness and training generation consume the
same state. Generation restraint joins the cycle 025 rest and
cautious channels. Every applied load reduction earns one
structured decision reason in the creative why-trail; the judge
reads the same record. Mobility flow grounds its existing
recovery claim in deterministic pose-hold scaling with its own
reason line. No schema change, no migration, one additive API
field.

## Steps

1. Load-state derivation: hours since completion, fractional
   sets per group against the catalog, skipped actuals
   excluded, challenge and heart rate where recorded, external
   sessions with hours and heart rate, tiers, window
   aggregates, rest and cautious sets, load status. Unit tests
   pin every boundary.
2. External summary carries hours since end and average and
   maximum heart rate where recorded. Recovery instructions
   drop the named type examples. Why-options render hours and
   heart rate.
3. Homepage readiness: preload routines, batch-load feedback
   and linked heart rate, resolve catalog exercises, render the
   load state in the Jev prompt, align instructions with tiers
   and windows, derive load status. App summary driver follows
   the same precedence as biometric drivers; load status
   renders in the metric row. Codegen regenerates Dart models.
4. Generation restraint: derive from the already-loaded recent
   sessions and catalog resolution passed by the service; rest
   set unions with still-sore rest; cautious set scales through
   the existing cautious mechanism and skip set; emphasis never
   applies to a restrained group; explicit override records a
   conflict per restraint source; partner boundary follows the
   health snapshot boundary through an explicit request flag.
5. Bubble-up: load rest, load cautious, and deload reasons join
   the feedback reasons in the creative why-trail; creative
   prompt weaves every load reduction line and names the groups;
   judge copy-truth covers invented and omitted load reductions;
   percentages stay single-sourced from the applied scaling
   reason. Flow pose holds scale by the recovery volume
   modifier with rest compensation, one reason line, copy
   claims only an applied scaling, extended-warmup claim
   removed.
6. Weekly counter relationship: the load derivation and
   `weeklyFractionalSeries` share one counting core, or the
   difference is recorded with a test pinning the relationship.
   Pool versus catalog and creation versus completion are the
   two known divergences.
7. Verification: unit and regression suites, app suite,
   readiness scenario benchmark against Jev, targeted cells at
   5 reps including updated C10, grid 405 against the 87.17
   anchor, coverage at or above 90% in touched packages,
   branch CI green on the exact head before the pull request.

## Risks

- Threshold miscalibration after long full-body work rests
  several groups. Calibration numbers above accept the
  rotation; targeted cells and the grid measure the cost.
- Double restraint across rest union, cautious skip set, global
  scaling, and deload. One mechanism owns an exercise; armed
  tests pin each interaction.
- Homepage score movement from the enriched state. Paired
  benchmark bars direction, monotonicity, and unchanged levels
  without load.
- Flow scaling changes pose holds under low recovery. Neutral
  modifiers change nothing; duration holds by rest
  compensation; tests pin both.
- Catalog drift counts removed exercises as zero, never an
  error, as the weekly counter already behaves.
