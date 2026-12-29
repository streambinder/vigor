# Cycle 045: true exercise swap in the workout view

**Feature Branch**: `feat/045-workout-swap`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The owner
ordered the open queue worked one by one on 2026-12-29; this
is the first item. The design below is implemented as
written. The open decisions below are not settled by this
cycle.

**Input**: cycle 043 closed the feedback-time swap and left
the workout-view swap beside the random shuffle as its own
cycle. During a session the deliberate substitution still
has no route: shuffle picks a random same-primary-muscle
alternative, and the exact exercise the user wants can only
be recorded after the fact at feedback time.

## Investigation outcome (hypothesis-first)

Shuffle already changes the proposal before completion. It
rewrites the activity in place (exercise ID, localized name,
detail snapshot), preserves the dose untouched, records no
original, and is open to owner and partners on any routine
until completion; plan trainings shuffle owner-only inside
the snapshot slot alternatives and record a plan deviation.
The rating therefore anchors whatever exercise stands in the
program at feedback time, shuffled or generated.

The alternatives were challenged. Recording a workout-view
swap as a performed actual (cycle 043 identity in the
override draft) duplicates the feedback swap earlier in the
flow, leaves the program showing an exercise the user has
already replaced, and splits one intention across two
records. A new performed-identity table duplicates the
activity row. The smallest coherent form mirrors shuffle
exactly, with the catalog picker of cycle 043 choosing the
replacement instead of the random alternative query: the
proposal changes before completion, the rating anchors the
swapped exercise as the new proposal, and cycle 043 remains
the record for substitutions decided after the fact.

Dose derivation was challenged too. Recomputing a load
prior for the chosen exercise would need the generation
load engine outside generation; shuffle preserves the dose
across exercises today, and the override draft plus feedback
actuals already let the user correct reps, duration, and
weight in session. This cycle preserves the dose, adapts
only the dimension the chosen mode declares, clears
modifiers that belonged to the replaced exercise, and
zeroes weight for a non-loadable exercise. A prior-derived
dose stays an open decision.

Eligibility: an explicit catalog pick is the user speaking,
so equipment servability, the proficiency difficulty
ceiling, and generation exclusions do not filter it, the
same precedence an explicit prompt request already has.
Two hard rules stay: the exercise must exist in the
catalog, and a mobility exercise cannot enter a work
routine (cycle 042 phase rule; warmup and cooldown accept
it, as shuffle allows there today).

## Absolute principle

Knowledge stays in knowledge/features. The chosen identity
is a canonical catalog ID from the existing picker and
catalog endpoint; the backend validates it against the
knowledge catalog and fails loud on an unknown one. Code
routes declared fields only: mode, loadability, mobility.
No exercise, muscle, language, or methodology is named in
new code.

## Design

- Endpoint. `POST /activity/swap/:id` with the chosen
  canonical exercise ID returns the updated activity,
  mirroring `POST /activity/shuffle/:id`. Unknown activity,
  non-participant, completed training, and unknown exercise
  fail loud with the shuffle error shapes; a mobility
  exercise into a work routine is rejected. Swapping to the
  exercise already standing is a no-op returning the
  activity unchanged.
- Semantics. The activity proposal is replaced in place:
  exercise ID, localized name, and detail snapshot, exactly
  as shuffle writes them. Muscle labels, sharing, claim,
  and clone follow the new proposal because they derive
  from the activity. The generation rationale is not
  rewritten, the same limit shuffle already has. The
  original exercise is not recorded, the same limit shuffle
  already has; swapping back through the picker is the
  revert.
- Dose. Reps and duration follow the chosen mode: a reps
  exercise keeps the standing reps or takes the feedback
  default when the proposal carried only duration, and
  symmetrically for duration; an either-mode exercise keeps
  the standing dimension. Weight survives only on a
  loadable exercise. Modifiers clear. Rest and block shape
  are untouched.
- Participants and plan. Owner and partners may swap, as
  they may shuffle. A plan training swaps owner-only, as
  its shuffle does, and records a plan deviation of kind
  swap with reason user and the chosen replacement, even
  when the pick stands outside the slot alternatives: the
  deviation record already carries any replacement ID, and
  the explicit pick is the deviation. Re-swapping the same
  slot replaces its deviation instead of appending another.
- App. The activity row gains a swap action beside shuffle
  under the same not-completed gate, opening the cycle 043
  catalog picker. Picking the standing exercise or
  cancelling changes nothing. On success the row replaces
  in place, the activity override draft clears (its dose
  deviations belonged to the replaced proposal, the stale
  draft shuffle leaves today), and a notification confirms.
  New strings land in all ten locales; exercise names come
  from the catalog.

## Migration

None. The swap writes the existing activity columns and,
for plan trainings, the existing plan deviations JSON.

## Open decisions for the owner

- Spec ratification and merge.
- Prior-derived dose for the chosen exercise instead of
  dose preservation, if live use shows preserved weights
  landing wrong.
- Recording the replaced original for a one-tap revert,
  for swap and shuffle alike.
- Rationale copy reconciling against post-generation
  replacements, for swap and shuffle alike.

## Out of scope

Difficulty recalibration, neck-load audit, shuffle dose
changes, feedback-time swap changes.
