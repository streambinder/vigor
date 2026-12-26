# Cycle 035: override and feedback semantics

**Feature Branch**: `feat/035-override-feedback`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner ratified the override, the
feedback text, and the double-penalty guard on 2026-12-26.

**Input**: owner notes from a performed workout. Weights and
reps can change only at feedback time, after the workout. The
difficulty rating does not say which dose it rates. The
investigation found the data model already right: the proposal
is immutable in `activities`, and the performed deviation is
the feedback actuals JSONB. It also found a semantic defect.
The history node folds actuals into the performed view and
reads the rating against that view. A user who lowers a
proposed 40 kg to a performed 30 kg and rates the proposal
impossible makes the system conclude that 30 kg was
impossible, avoid the exercise, and replace it. The user
already paid the correction once, in the gym; the system
charges it again.

## Absolute principle

Knowledge is defined only in the knowledge/features database.
The rest of the ecosystem uses canonical data from that
database directly, or through APIs exposing it to the app. No
custom logic in code, no volatile free-text strings: canonical
IDs, and textual logic lives in knowledge. Code determines
extraction logic only; extracted data references the knowledge
database. A methodology generating a strange workout is fixed
by making the prompt injected through the methodology
knowledge features unambiguous, not by deterministic backend
controls.

This cycle reformulates the earlier deterministic-guard
proposal under that principle. The rating semantics is
declared in the canonical knowledge surface that already
reaches the load prompt: every methodology record in
`knowledge/features/methodologies.json` states that a feedback
rating rates the proposed dose, never the performed dose, and
that a performed dose below the proposal with an impossible
or too-hard rating is the correction already applied, so the
performed dose stands and the exercise stays. The facts
surface is not used: facts are evidence claims with
references, and a product contract is not evidence. No new
feedback knowledge file is created, because no loader,
table, or injection path exists for one, and the methodology
description is the injected surface the load node already
reads.

Prompt text alone cannot close the defect. The avoid and
replace outcomes are deterministic folds in the history node,
before any model judgment: an impossible rating avoids and
replaces, two too-hard ratings avoid, and a too-hard rating
asks the decision model for a further decrease from the
performed load. The code change is therefore extraction
only, over canonical fields: proposed dose, actual dose, and
rating ID. It extracts whether the actual dose is below the
proposed dose with no dimension above it. That single
extracted fact gates the existing deterministic folds, so a
rating the user already corrected in the gym is not charged
again. No exercise, language, methodology, or dose value is
named in the extraction. The history state and the
progression signal transport proposed dose, actual dose, and
rating as separate labeled fields, so no downstream reader
can merge them again.

## Requirements

- R1. The workout view edits reps, duration, and weight per
  activity during the workout, before feedback. The edit is
  an anticipated actual: a local draft keyed by activity ID,
  holding only fields that deviate from the proposal.
- R2. The draft persists on the device per training, so it
  survives leaving the screen and restarting the app. It
  clears when the training completes and when every override
  reverts. The stored proposal never changes.
- R3. One activity reverts alone. All overrides revert
  together from the routines header. An overridden activity
  is visually distinct, and its tags show the draft values.
- R4. Feedback opens with the draft prefilled into the
  performed values. The submit contract is unchanged: the
  same actuals JSONB and the same rating IDs reach the
  backend. No backend contract change in this cycle.
- R5. The feedback text states, in all ten locales, that the
  difficulty rating refers to the initially proposed dose,
  not to the performed dose. Each rating row shows the
  proposed dose. A performed dose that differs shows
  distinctly on the same row.
- R6. The rating is anchored to the proposal everywhere
  downstream. The history state renders proposed dose,
  performed dose, and rating as separate labeled fields. The
  progression question states the same anchor.
- R7. When the actual dose is below the proposed dose and
  the rating is impossible or too hard, the performed dose
  is not penalized and the exercise is not discarded as if
  the actual were impossible. No avoid, no replace, no
  further decrease from the actual. The progression signal
  records the recalibration the user already performed:
  decrease from the proposed dose to the actual dose, with
  the rating as its signal, so the next proposal anchors at
  the performed dose instead of repeating the proposal.
- R8. A too-hard rating counts toward the two-strike avoid
  only when its session actual dose was not already below
  the proposal. An impossible or too-hard rating at or
  above the proposed dose keeps the existing behavior:
  avoid and replace for impossible, decision-model
  progression for too hard.
- R9. The semantics statement lives in every methodology
  knowledge record and reaches the load prompt through the
  injected description. Code holds only the generic
  extraction over proposed dose, actual dose, and rating ID.
- R10. No personal data in fixtures. Fake exercises, fake
  doses.

## Verification

Regression tests cover the draft set, revert one, revert
all, persistence round trip, feedback prefill, the proposed
dose on the rating row, the ten-locale strings, the history
rendering of proposed, actual, and rating, and the backend
signal: impossible with a reduced actual neither avoids nor
replaces, too hard with a reduced actual does not count
toward the avoid and does not decrease further, and the
unmitigated ratings keep their behavior. Coverage stays at
or above 90 percent in every touched Go package. Branch CI
is green on the exact head before the pull request opens.
The owner merges.
