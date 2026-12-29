# Cycle 053: slider-only progression

**Feature Branch**: `feat/053-slider-progression`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29, defaults as
implemented. Twice-running challenge 0 stays on the easy path,
the tier discount caps challenge 0 at moderate, and the novel
prior drops the declared fraction only under a fresh
challenge 0.

**Input**: the one-month lifecycle pilot (experienced profile,
seed 42) served sessions far below the athlete's capability
for the whole month. The demand ratio averaged 0.41 with no
upward trajectory, the challenge rate stayed 0 in every
session, and the mean loaded weight decayed from 26 kg to
6.5 kg. Cycle 051 made the harness consume backend semantics
as-is, so the decay is product behavior to repair, not a
harness artifact. Cycle 044 removed the calibration phase and
assumed the progression channel would carry a new or returning
user upward; this cycle repairs that channel. No calibration
phase returns.

## Investigation outcome (hypothesis-first)

The pilot numbers have five confirmed causes in code. Each
cause breaks one link of the only upward path a user who
moves the per-muscle challenge slider, and leaves the
per-exercise rating unset, can produce.

1. **Load progression reads the per-exercise rating only.**
   `anchoredTarget` runs double progression for `ok` and
   `easy`, steps the load for `too_easy`, and repeats the
   executed dose for an unrated exercise. A fresh challenge 0
   on the primary muscle, the recorded "barely challenged"
   signal, never reaches the load target. The dose repeats
   forever at the first anchor.
2. **The load tier ignores challenge 0.** `loadTierOf`
   classifies at least 6 fractional sets as hard regardless
   of the recorded challenge. Volume alone therefore rests
   the muscle for 48 hours and marks it load-cautious after
   that, even when the user reported the work barely
   challenged them. The tier feeds rest, cautious scaling,
   the capacity state, and the readiness status from one
   derivation. The existing test case "challenge 0 hard dose
   still hard" encodes this behavior as intended; this cycle
   changes the behavior and the test with it, for the reason
   recorded here.
3. **The prompt note never names a barely challenged
   muscle.** `feedbackPromptNote` renders rest, joint-pain,
   and load-cautious lines only. Challenge-0 emphasis exists
   in targeting and reservation, but the load-cautious state
   that the volume itself creates vetoes the emphasis, and
   the selection and load nodes never hear that the muscle
   was under-challenged.
4. **The stalled deload fires without a rating.** The
   history node deloads an exercise whose last two performed
   sessions show no estimated-1RM progression, unless the
   latest rating is `easy` or `too_easy`. An unrated exercise
   that executed the proposed dose in full still deloads:
   the flat trajectory the repeated dose creates is read as
   a stall, and the load drops 10 percent with half the
   sets. Repetition manufactures its own decrease.
5. **The novel-exercise prior ratchets down.** A new
   exercise prices from a similar performed anchor scaled by
   the declared prior fraction (0.8 in every shipped class).
   Without a rating signal the next anchor is that discounted
   dose, and the next novel exercise discounts again. Absent
   progression, novelty alone decays the load.

Together the five causes form a closed loop: the dose
repeats, the volume rests and cautions the muscle, emphasis
is vetoed, the stall deload cuts the load, and each novel
exercise discounts the anchor further. The pilot decay is
the loop running as written.

## Design

The minimal form repairs each link with the signal that
already exists. No new signal, no new phase, no new
threshold. Steps, increments, fractions, and rounding stay
knowledge data; the code applies generic rules over the
canonical challenge values and muscle IDs.

- **Unrated progression from challenge.** An unrated
  performed exercise whose primary muscle carries a fresh
  challenge 0 takes the existing `easy` path: double
  progression with the declared easy rep increment, the
  class step percent at the rep-range top. A fresh
  challenge 2 on any primary muscle holds the executed
  dose and wins over a challenge 0 on another primary
  muscle. A rated exercise follows the rated path exactly
  as before; the challenge never overrides a rating. Twice
  running challenge 0 stays on the easy path; it does not
  escalate to the maximum step percent (ratified decision 1).
  Fresh means the latest recorded value in the recent
  window the feedback derivation already reads; no second
  freshness rule exists.
- **Barely-challenged prompt line.** `feedbackPromptNote`
  names each fresh challenge-0 muscle that is neither
  rested nor joint-pain flagged: the muscle was barely
  challenged in the last session, and its primary work
  progresses instead of repeating. Rested and joint-pain
  muscles keep their existing lines only. The note informs
  the selection and load nodes; the load target arithmetic
  above is the enforcement.
- **Tier discount for challenge 0.** `loadTierOf` caps the
  tier at moderate when the recorded challenge is 0,
  whatever the fractional sets. Challenge 2 and absent
  challenge classify exactly as before. The single
  derivation feeds rest, cautious scaling, capacity, and
  readiness, so all four read the discounted tier at once:
  a hard-volume, barely-challenged session 12 hours ago is
  moderate and cautious, at 36 hours it restrains nothing,
  at 48 hours it restrains nothing and the capacity state
  shows headroom. The emphasis veto by load-cautious stays;
  the discount removes the veto's cause instead of removing
  the veto (ratified decision 2).
- **Deload guard.** The stalled deload does not fire for
  an unrated exercise whose latest executed dose is at or
  above the proposed dose. Executing the proposal in full
  is compliance, not a stall. An unrated exercise executed
  below the proposal, and every rated exercise, keep the
  current deload behavior.
- **Novel prior without the discount.** A new exercise
  whose primary muscle carries a fresh challenge 0 (and no
  challenge 2) prices its similar-exercise prior at the
  anchor load, without the declared prior fraction. The
  user already reported the muscle under-challenged;
  discounting the entry dose repeats the cause. Without a
  fresh challenge 0 the declared prior fraction applies
  exactly as before (ratified decision 3).

Boundaries stay as they are. The plan resolution path
carries no challenge context and keeps its current targets.
Explicit programs stay literal. Partner generation derives
no load restraint, as today. Knowledge changes: none. The
easy increment, step percents, and prior fraction the rules
read are the declared values already shipped.

## Ratified decisions

1. Twice-running challenge 0 stays on the easy double
   progression path. It does not escalate to the class
   maximum step percent.
2. The tier discount caps challenge 0 at moderate. The
   emphasis veto by load-cautious stays.
3. The novel prior drops the declared fraction only under
   a fresh challenge 0. The declared fraction in knowledge
   stays for every other novel exercise.

## Acceptance

Fixture tests beside the code, on shipped knowledge data:

- Unrated with fresh challenge 0 progresses on the easy
  path, reps first and load step at the rep-range top.
  Challenge 2 holds the dose and wins over challenge 0.
  A rated exercise ignores the challenge both ways.
- Tier and headroom at 12, 36, and 48 hours for a
  hard-volume challenge-0 session: moderate tier, cautious
  only inside 24 hours, no rest, readiness never poor from
  this session alone. The changed existing case records
  the new behavior.
- The prompt note names a barely challenged muscle and
  excludes rested and joint-pain muscles.
- The stalled deload stays off for an unrated exercise
  executed at the proposal, and still fires executed below
  it and for a rated stall.
- The novel prior prices at the anchor under fresh
  challenge 0 and at the declared fraction without it.

Pilot acceptance, defined here and run only on the owner
order after merge, never in CI and never as a paid run in
this cycle: the same experienced profile, one month, seed
42, per-muscle challenge submitted and per-exercise ratings
left unset, knowledge from the prebuilt image at the launch
commit, never a local embedding bootstrap. The run passes
when the mean loaded weight rises toward the athlete anchor
instead of decaying, the demand ratio trajectory turns
upward across the month, the challenge rate is above 0 in
the late sessions, and `too_hard` ratings do not explode.
