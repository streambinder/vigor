# Cycle 080: one edit modal, every change an override

**Feature Branch**: `feat/080-exercise-edit-modal`

**Created**: 2027-01-01

**Status**: ordered by the owner on 2027-01-01 with the design
below: one edit button on the activity row, one modal with
reps, weight, and rest boxes, a random button below them, and
the catalog selection below that; every change revertable the
way the override already is, with the random selection doing
an override instead of a replace. Stacked on cycle 079.
Merge approved by the owner on 2027-01-01.

## Investigation outcome (hypothesis-first)

The row carries three gestures with two semantics. Shuffle
(random) and swap (catalog, cycle 045) rewrite the stored
proposal in place on the backend: the original exercise is
not recorded, neither change reverts, and the rating anchors
the replacement as the new proposal. Edit writes the local
override draft (cycle 035): dose deviations only, revertable
per activity and all together, proposal untouched, feedback
prefilled from the draft. Rest is editable nowhere: the
activity rest is a display tag, the block rest drives the
timer, and no actual field carries a performed rest.

The override record already carries a performed exercise
identity: cycle 043 records a feedback-time catalog swap as
`exerciseId` plus name snapshot plus explicit performed dose
in the same actuals the draft prefills, the workout row
already renders a swapped draft (performed name, thumbnail,
muscles, proposed exercise named beside it, deviating tags),
feedback already opens with the swapped draft and can revert
it there, and plan deviations already derive at feedback
from swapped actuals. A workout-view exercise change as an
override therefore needs no new record: it is the cycle 043
record decided earlier, and revert is clearing the draft
entry, exactly like a dose override.

The random selection is the one piece that cannot move to
the client: its pool rules (same primary muscle, phase pool,
equipment servability, proficiency difficulty ceiling,
training exclusions, plan slot alternatives) live on the
backend over knowledge data. It stays a backend query and
stops writing: the endpoint proposes one random alternative
and the client records it as an override. The catalog pick
needs no endpoint at all once it is an override, so the
swap endpoint and the replace semantics leave with it. An
explicit catalog pick into work loses the mobility guard
the replace enforced; the feedback swap never had that
guard, and one semantics means one rule.

Consequences, stated plainly. The proposal never changes in
session, so the rating keeps anchoring the generated dose
(cycle 035) and a substituted exercise rates as performed
against that proposal, as cycle 043 already records. A
partner's override is their own performed record; the shared
program no longer changes under the other participants. A
plan deviation records at feedback from the swapped actual,
reason feedback, and a revert before completion records
nothing. Warmup and cooldown overrides display in session
and, like dose overrides there today, do not enter the
work-only feedback actuals.

## Absolute principle

Knowledge stays in knowledge/features. The performed
identity is a canonical catalog ID from the existing picker
or the random alternative query; code routes declared fields
only: mode, loadability, mobility, primary muscles,
equipment. No exercise, muscle, language, or methodology is
named in new code.

## Design

- Row. One edit button on the right of the activity row,
  indigo when the activity carries an override. Shuffle,
  swap, and the row revert leave the row; revert lives in
  the modal.
- Modal. One dialog per activity. Boxes for reps or
  duration by the performed mode, weight when the performed
  exercise is loadable, and rest in seconds. Below the
  boxes, a random button. Below that, the catalog selection:
  search plus the catalog list, embedded in the same modal.
  Picking from the catalog or tapping random sets the
  performed exercise in the modal and adapts the boxes to
  its mode and loadability, preserving the standing dose
  where the dimension exists and starting a missing
  dimension from the feedback defaults (10 reps, 30 s).
  Save records the override draft; cancel discards the
  modal state. Nothing reaches the backend from the modal
  except the random query.
- Revert. Each change reverts inside the modal before save:
  dose and rest boxes edited back to the proposal record no
  deviation; a revert beside the performed exercise returns
  to the proposed exercise keeping dose deviations; revert
  all returns every box and the exercise to the proposal,
  and saving then clears the draft entry. The routines
  header revert-all stands.
- Draft. One entry per activity, deviation-only as today,
  extended with the performed exercise identity, its name
  snapshot, and a rest deviation. A swapped entry carries
  the explicit performed dose its mode declares, as cycle
  043 requires. The draft persists per training on the
  device and prefills feedback unchanged in shape.
- Rest. `ActivityActual` gains a rest field, seconds,
  present only when the performed rest deviates from the
  proposal. Feedback carries the draft rest through to the
  stored actual; the backend validates it non-negative like
  the other dose fields. The row rest tag shows the
  effective rest, deviating in indigo.
- Random endpoint. `POST /activity/alternative/:id` with an
  optional excluded exercise ID (the performed exercise
  standing in the modal, so a second tap moves on) returns
  one random alternative as a catalog item, plus the slot
  dose on a plan training. It writes nothing: no activity
  update, no muscle labels, no plan deviation. Pool rules
  and authorization are the shuffle rules unchanged: owner
  or partners, not completed, plan owner-only inside the
  slot alternatives, advancing from the excluded exercise
  when it stands in the slot. `POST /activity/shuffle/:id`
  and `POST /activity/swap/:id` are removed; an old app
  build fails loud on those buttons until it updates.
- Strings. New keys land in all ten locales; the dead
  shuffled and swapped confirmations leave. Exercise names
  come from the catalog.

## Migration

None. The rest field rides the existing actuals JSONB; the
draft is device-local; no schema change.
