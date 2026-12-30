# Cycle 066: bodyweight no-signal hold

**Feature Branch**: `feat/066-bodyweight-no-signal-hold`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30 with the
defaults below; the open questions stay open.

**Input**: the cycle 064 one-month lifecycle pilot shows the
bodyweight progression composing inside close re-exposures,
then resetting after an absence of about five sessions without
the primary muscle recorded. The anchor survives in the recent
window; the fresh challenge signal does not. Served repetitions
fall below the executed anchor, and the rest of the month
chases the peak already reached instead of passing it.

## Investigation outcome (hypothesis-first)

1. **The asymmetry is in the no-load channel.** An unrated
   loaded anchor without a fresh challenge signal repeats the
   executed weight and repetitions, kind `anchor` (cycle 053).
   The bodyweight target of cycle 064 prices nothing without a
   signal: challenge 0 progresses, challenge 2 holds, and the
   no-signal path keeps the behavior cycle 064 meant to remove.
   Without a target, no trace of the previous dose reaches the
   load prompt, and the dose is invented from the rep range.
2. **The evidence separates perfectly.** In the pilot run,
   every bodyweight re-exposure with a fresh signal serves at
   or above its anchor, and every re-exposure without one
   serves below it. The resets are exactly the no-signal
   cases: anchors of 15, 10, and 8 repetitions served as 8, 3,
   and 7. Dose context, soreness, readiness, and the request
   do not explain them; the reset is real, not a harder
   context.
3. **The signal evaporates by design.** Acceptable challenge
   values are omitted from the feedback channel, and the
   recent window reads the last five completed trainings
   inside fourteen days. About five sessions without the
   muscle recorded and the last barely-challenged verdict
   leaves the window, although nothing superseded it. The
   evaporation is the trigger; the missing hold is the defect.
   With a hold, evaporation is harmless.
4. **The anchor shares the same window.** A longer absence
   drops the anchor itself: loaded work falls back to a
   similar-exercise prior, bodyweight work to nothing. That
   threshold is farther away and is an open question here,
   not part of the smallest fix.

## Design

The smallest form aligns the two channels. No new rule, no
deterministic guard, no knowledge change: the bodyweight
target applies the loaded anchor semantics to repetitions.

- **No-signal hold.** An unrated, non-loadable,
  repetition-mode work exercise with a performed anchor and no
  fresh challenge signal receives an exact repetition target
  equal to the executed repetitions, kind `anchor`, weight
  zero, no class. Challenge 0 still progresses by the declared
  easy increment toward the declared ceiling, and challenge 2
  still holds and wins over challenge 0. Rated work still
  prices no bodyweight target.
- **Ceiling without a signal.** An anchor at the declared
  ceiling holds its executed ceiling repetitions. The harder
  variant note still requires a fresh challenge 0: without
  the barely-challenged verdict, nothing asks for a variant,
  and the dose repeats instead of resetting.
- **Nothing else moves.** The feedback channel still omits
  acceptable values. The recent window keeps its bounds. The
  selection continuity, favorite exemption, novel prior, and
  lifecycle evidence of cycle 064 are unchanged.

Knowledge changes: none. No re-embed, no local embedding
bootstrap, no paid run in this cycle.

## Ratified defaults

1. No-signal bodyweight work holds the executed repetitions,
   kind `anchor`, exactly as the loaded anchor does.
2. At the ceiling without a signal, the executed ceiling
   repetitions hold; the variant note still requires
   challenge 0.
3. Acceptable-as-hold and the anchor long window are recorded
   as open questions, not implemented in this cycle.

## Open questions

1. Acceptable challenge values: should the feedback channel
   record acceptable as a hold signal, so a trained muscle
   refreshes the verdict instead of letting it evaporate?
   Default: no, the hold makes evaporation harmless and the
   channel change is wider than this fix.
2. Anchor window: should an exercise with an executed dose
   keep its anchor beyond the recent five-training window,
   through a dedicated last-executed lookup or a wider anchor
   window than the feedback window? Default: separate cycle;
   the threshold is farther and the service surface is larger.
3. Ceiling without a signal: hold the ceiling repetitions, as
   implemented, or offer the harder variant note also without
   challenge 0? Default: hold only.

## Acceptance

Fixture tests beside the code reproduce the reset cases: an
unrated bodyweight anchor of 15, 10, and 8 repetitions with no
fresh signal targets the same repetitions, kind `anchor`,
weight zero, no class. The ceiling anchor holds without a
signal. Challenge 0 still progresses and caps with the
ceiling kind, challenge 2 still holds and wins, and rated and
duration-mode work still price no bodyweight target.

Pilot acceptance, defined here and run only on the owner order
after merge, never in CI and never as a paid run in this
cycle: the same profile, one month, seed 42, challenge-only
feedback, knowledge from the prebuilt image at the launch
commit, never a local embedding bootstrap. The run passes
when no bodyweight re-exposure serves below its executed
anchor, bodyweight favorite repetitions show no reset after
an absence of five or more sessions, the second-half easy
rate is below the cycle 064 run value of 0.927, and no new
`too_hard` ratings appear against that baseline.
