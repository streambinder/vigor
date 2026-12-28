# Cycle 043: true exercise swap at feedback time

**Feature Branch**: `feat/043-feedback-exercise-swap`

**Created**: 2026-12-28

**Status**: ratified by the owner on 2026-12-28. The owner
decided the direction on 2026-12-28: a true swap with a
catalog exercise selector, closing the first open decision of
cycle 042. The design below is implemented as written. The
open decisions below are not settled by this cycle.

**Input**: cycle 042 made the feedback exercise name
read-only, because live use showed the free-text rename
reading as exercise substitution while image, instructions,
muscle chips, and the rating anchor stayed on the generated
exercise. Substitution before completion went through the
random shuffle, and a deliberate substitution after the fact
had no record at all: the substitute's dose and rating
trained the generated exercise's progression.

## Investigation outcome (hypothesis-first)

The record today has no performed identity. The proposal is
immutable in `activities`; the feedback actuals JSONB carries
dose deviations, a display name no backend consumer reads,
and a skipped flag. The rating map keys the proposed
exercise ID and rates the proposed dose (cycle 035). Every
consumer resolves identity from the proposed ID and dose
from the actuals: history signals and load anchors,
progression and avoid folds, history lines, fractional sets
and load state, muscle impact, proficiency recording, and
the recent-exercise exclusion list. A substitute therefore
trains the wrong exercise on every surface, and the muscle
accounting charges muscles that were never trained.

The alternatives were challenged. Recording the swap by
rewriting the activity would destroy the immutable proposal
and the rating anchor with it. A new table would duplicate
the actuals record for one field. The actuals JSONB already
is the performed record: one additive canonical ID field
inside it carries the performed identity with no schema
change, because the column is JSONB, the field is
`omitempty`, and reads are tolerant. No migration is needed
and no live data is touched.

## Absolute principle

Knowledge stays in knowledge/features. The performed
identity is a canonical catalog ID, never free text: the
selector reads the catalog through the existing endpoint,
and the backend validates the ID against the knowledge
catalog and fails loud on an unknown one. The stored name
beside a swap is a localized display snapshot of that
catalog record, not an identity. Code extracts and routes
declared fields only: which identity a signal belongs to,
which dose belongs to which identity. No exercise, muscle,
language, or methodology is named in new code. A rename
stored by an earlier version, with no performed ID, keeps
displaying and preserving exactly as cycle 042 left it.

## Design

- Identity. `ActivityActual` gains `exerciseId`, the
  canonical performed exercise ID, present only when the
  performed exercise differs from the proposed one. When
  swapped, the app stores the catalog localized name as the
  display snapshot; identity is the ID. Reverting in the
  modal clears the ID and restores a rename stored before
  the swap in that editing session, else clears the name.
- Dose. A swapped actual carries an explicit performed
  dose: reps or duration by the performed mode, weight when
  loadable and positive. The backend rejects an unknown
  catalog ID, a swap combined with skipped, and a swap with
  neither reps nor duration. A swap to the proposed exercise
  itself normalizes away. When swapped, absent dose fields
  do not inherit the proposed dimensions; unswapped
  behavior is unchanged.
- Rating. The wire contract is unchanged: the rating keys
  the proposed exercise and rates the proposed dose (cycle
  035). The rating never transfers to the performed
  exercise.
- Consumer split. The performed identity learns the
  performed dose: load anchor, performed load, and deload
  sessions credit the performed exercise, with no rating
  attached, so its next target anchors at the performed
  dose. The proposed identity keeps the rating signal with
  the proposed dose. A swap away is a deviation, not a
  correction: an impossible or too-hard rating with a swap
  counts unmitigated for the proposed exercise, through the
  existing avoid folds; the mitigated reading of cycle 035
  applies only when the proposed exercise itself was
  performed below the proposal. An easy or too-easy rating
  with a swap progresses the proposed exercise from the
  proposed dose. When the same exercise is also performed
  unswapped in the session, that performance stands and the
  swap does not unmitigate the rating.
- History lines name both identities and both doses
  distinctly, with the rating attributed to the proposed
  exercise.
- Muscle accounting follows the performed exercise:
  fractional sets, load state, and the weekly series count
  the performed muscles; catalog resolution and the recent
  catalog include performed IDs. Muscle impact reads the
  feedback, excludes skipped activities, and counts the
  performed muscles. Proficiency records the performed
  difficulty and primary muscle at the actual weight,
  deduplicated by performed identity, skipped excluded;
  proposed modifiers do not transfer to a different
  exercise and drop for a swap. The recent-exercise
  exclusion list includes performed IDs; the proposed
  exercise swapped away stays recent, because it was
  proposed and the exclusion guards against re-proposing
  what the user just declined or did.
- Plan trainings record the feedback swap as a plan
  deviation of kind swap, derived from the owner's feedback
  on each save and replaced per slot, never appended blind:
  re-saving feedback cannot duplicate it, and removing the
  swap removes the deviation. Only the training owner's
  feedback writes deviations, mirroring the plan shuffle,
  which is owner-only because the plan is never shared.
- Sharing, claim, and clone expose the proposed exercise
  only, unchanged: a shared training is a proposal, not a
  performed record.
- App. The performed-values row gains a swap action opening
  the existing catalog picker; the selected exercise shows
  name, primary muscles, and thumbnail, and the dose fields
  re-derive from its mode and loadability, prefilled from
  the current values where the dimension exists. A revert
  action returns to the proposed exercise. The rating row
  is unchanged. After saving, the training detail shows the
  performed name, thumbnail, and muscles with the proposed
  exercise still identifiable, and the text summary uses
  the performed name and dose. New strings land in all ten
  locales; exercise names come from the catalog.

## Migration

None. The performed ID is an additive field inside the
existing JSONB actuals column. Historical records without
it read exactly as before.

## Open decisions for the owner

- Spec ratification and merge.
- Swap in the workout view beside the random shuffle: the
  feedback-time swap records what was done; a workout-view
  swap would change the proposal before completion and
  wants its own cycle.
- Difficulty data recalibration and the neck-load audit
  stay open from cycle 042.

## Out of scope

Workout-view swap, difficulty recalibration, neck-load
audit, sharing the performed record, backend rejection of
the stored rename field for older clients.
