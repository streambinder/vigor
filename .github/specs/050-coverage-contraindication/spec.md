# Cycle 050: coverage enforcement validity

**Feature Branch**: `feat/050-coverage-contraindication`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29, including the
recorded-degradation choice as built. The owner ordered the
merge and the lifecycle pilot relaunch.

**Input**: a manual lifecycle simulation run aborted on day 18.
Every generation attempt failed with a malformed training. The
named validation error was a missing weight on an exercise that
deterministic coverage enforcement had appended. The owner
ordered this cycle before any relaunch.

## Investigation outcome (hypothesis-first)

The first hypothesis was wrong in one half. Selection-time
coverage does not bypass contraindications. Every deterministic
pick filters the contraindicated patterns, the avoid-list, the
recent list and the deprioritized readings. Reservation and
compensation picks share one candidate filter. Gap, targeted
and Jev-primary picks hand-roll the same checks. A post-load
filter drops contraindicated and avoid-listed activities again,
after load-time enforcement. The run artifacts do not prove
that the contraindicated pattern was extracted on the failing
attempt. Pattern extraction is a per-attempt judgment over the
profile conditions. The artifacts hold no pattern list.

The second half is proven from code. Three load-time survival
appends restore a booked exercise that load programming
dropped: muscle coverage, emphasis and soft-pin survival. Each
append built an activity with fixed reps or duration, fixed
rest and no weight. For a loadable exercise that activity is
invalid by construction. Final validation requires a positive
weight for every loadable work exercise. The retry feedback
cannot repair a deterministic append. The next attempt appends
the same invalid block. That is the three-attempt abort.

Two smaller gaps share the same surface. Gap, targeted and
Jev-primary picks had no still-sore rest filter, unlike
reservation and compensation picks. A rested muscle could be
injected at selection and dropped at load, silently. Every
survival append and every silent coverage loss was recorded
only in a debug log. The trajectory showed neither.

The dose source already exists. Load targets price every
selected weighted exercise from declared load classes, history
anchors and priors. The targets render into the load prompt.
No code retained them for the survival appends. The weight
modifier attaches downstream when the weight is positive. A
fix needs the weight and the reps, never a modifier invention.

## Design

- One survival-append helper serves all three append sites.
  Muscle coverage, emphasis and soft-pin survival share it.
- The helper takes a guard: contraindicated patterns, the
  avoid-list, rested muscles, retained load targets and the
  soft-pin exemption set.
- A contraindicated, avoid-listed or rested exercise is not
  appended. The soft-pin exemption keeps its precedence over
  the contraindication. Dose validity applies to pins too.
- A loadable exercise appends with its load target weight and
  reps. A loadable exercise without a target is not appended.
  No load is invented. Duration and reps defaults stay for
  exercises that need no weight.
- Every append and every refusal writes a survival record.
  The record names the muscle, the exercise and the reason.
  Records ride the selection step payload. A refused muscle
  stays uncovered and reaches the copy report as before.
- Gap, targeted and Jev-primary picks take the rested set.
  A rested primary exercise is never injected. The muscle
  stays uncovered when no valid candidate exists.
- Explicit programs keep their precedence. Patterns stay off.
  Dose validity still applies to a restored pin.

## Absolute principle

Knowledge stays in `knowledge/features`. Code reads canonical
metadata only: pattern tags, the loadable trait, load classes
and load targets. No exercise, muscle, language or methodology
is named in code. The repair extracts a declared dose. It does
not invent one, and it does not duplicate model judgment.

## Open decisions for the owner

- A loadable exercise without a load target degrades with a
  recorded refusal. The alternative is a loud generation
  failure. This cycle builds the recorded degradation, as
  reservation and compensation records already do.
- Pattern extraction reliability per attempt stays open. The
  failing run does not prove an extraction miss. A trajectory
  with the constraint step payload settles it.
- Block-shape conformity of the appended block stays open.
  The append is one standalone block. Methodology shape is
  not repaired here.

## Out of scope

- Resume or extension of simulation runs.
- Under-challenge and duration findings from the same run.
- Judge severity and copy wording.
- Any change to selection-time ranking or pool construction.
