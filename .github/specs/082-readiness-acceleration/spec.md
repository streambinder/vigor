# Cycle 082: readiness acceleration

**Feature Branch**: `feat/082-readiness-acceleration`

**Created**: 2027-01-01

**Status**: ratified by the owner on 2027-01-01: "Ratifico lo
stack: ribasa, rinumera, mergia bottom-up e deploya". The
parameters below are ratified as written. The cycle stacked on
the demand calibration cycle, drafted as 080 and renumbered to
085 at ratification.

**Input**: owner decision of 2027-01-01, exact words:
«assolutamente si, quando uno è fresco è il momento di spingere.»
Readiness today only brakes. When the user is fresh, the load
pushes instead.

## Investigation outcome (hypothesis-first)

The homepage readiness score (Jev, 0-94) is not a generation
input. Generation reads the health recovery modifiers: volume
and intensity at most 1, applied post-load only below 1, so
scaling only ever goes down. The plan path maps its score to
postpone below 35, load times 0.9 below 50, times 0.95 from
50 to 69, and times 1 from 70: load only, never up.

The recovery rubric scores fully recovered at 0, and the
absence of negative signals also lands near 0. Accelerating
on score near 0 alone would double-count the demand push of
the stacked cycle: a quiet snapshot is not positive evidence
of freshness. The gate therefore requires positive evidence
beside the score, declared below. A missing snapshot earns
no bonus: absent data invents nothing, the same rule the
brakes already follow.

## Parameters for ratification

- Fresh gate (generation): recovery score at most 0.25 on
  the rubric scale, at least two positive signals, and a
  present snapshot with a reported recovery metric. The
  positive signals are: sleep at or above its baseline,
  HRV z-score at or above 0, resting heart rate at or below
  its baseline, and no moderate or hard load in the last
  48 hours. No minimum baseline length is invented; the
  baselines the snapshot already computes stand.
- Gradient: intensity factor linear from 1.00 at score 0.25
  to 1.05 at score 0. Volume stays 1.0; only the load
  moves. Sets, reps, and duration never change. The fresh
  path replaces the small volume brake the rubric table
  would apply at low scores: fresh means push, not brake.
- Cap: the bonus never exceeds +5 percent, and never the
  load class minimum step percent of the exercise. The
  served weight rounds to the class rounding unit without
  crossing the cap; a load too light to move one rounding
  unit inside the cap does not move and earns no claim.
- Skips: an exercise a brake already owns (deload,
  joint-pain caution, recent-load caution), the opener pin,
  a contraindicated pattern, and any exercise whose primary
  muscles carry still-sore, joint pain, or recent-load
  caution never accelerate. Other muscles in the same
  session still can. An explicit stated dose is a ceiling:
  the bonus never serves above the kilograms asked.
- Plan path: readiness score at least 85 scales load by
  1.05, 70 to 84 stays 1, and the bands below stay as they
  are. The same class-step cap, explicit-dose ceiling, and
  flagged-muscle skip apply; sets and reps never change.
- Provenance: an accelerated serve records the pre-scaling
  weight and the reason `readiness acceleration` on its
  load target, the cycle 085 provenance channel. The
  readiness reason line exists only when a weight actually
  moved; copy never claims a push the programme does not
  show.
- Anti-compounding: the bonus is not yet permanent
  capacity. A bonus serve performed as served anchors next
  at the pre-bonus weight, so the same fresh day pushes
  from the same base instead of ratcheting up by the bonus
  every session. A user reduction below the serve keeps
  the performed dose as the anchor. A too-hard rating
  corrects from the pre-bonus base through the existing
  decrease step. Progression mechanisms (rating, challenge
  streak) still convert evidence into permanent capacity.
- Health and contraindications stay hard constraints. The
  bonus overrides nothing: every brake, rest, and filter
  keeps its current precedence.

## Execution risk

Exact owner phrase: «assolutamente si, quando uno è fresco è
il momento di spingere.» The risk this cycle must not take
is pushing on absence of evidence: the gate above is the
whole defence, and it is not lowered to make lifecycle runs
trigger. If the lifecycle actor snapshot never passes the
gate, that is declared and the fixture regressions carry
the mechanism proof.

## Scope

- Pipeline: the health assessment carries the recovery
  score beside the modifiers, so finalization judges the
  gate on the judged state, not on a recomputation.
- Generation: one deterministic acceleration step in
  finalization, shared by the harness and DAG paths, in
  the readiness scaling slot. It reads the snapshot, the
  derived load state, the feedback muscle sets, the priced
  targets, and the declared load classes. No exercise or
  language data enters code.
- Scaling provenance: annotation records the acceleration
  beside the brakes; signal collection caps the anchor at
  the pre-bonus weight for a bonus serve performed as
  served.
- Plan: the readiness factor gains the fresh band; the
  slot resolution applies cap, ceiling, and skip, and the
  generated plan training records the accelerated targets
  on a load step so the next anchor reads the provenance.
  The plan history loader preloads trajectory steps, as
  the generation loader already does.
- Lifecycle report: each session records the fresh
  modifier (the largest served-to-target ratio among
  accelerated targets), the accelerated count, and the
  accelerated count on blocked muscles (still-sore or the
  joint pain submitted after the previous session), which
  must stay zero.
- Knowledge is untouched. No re-embed. No prompt change:
  the model programs the priced target exactly as today
  and the bonus lands deterministically post-load, like
  the brakes.

## Acceptance

- Single-generation regressions: fresh gate with a
  joint-pain primary muscle accelerates the other work at
  most +5 percent and leaves that muscle alone; a missing
  snapshot keeps factor 1.0; an explicit dose is never
  served above the stated kilograms; a fresh plan score
  scales load by 1.05 with sets unchanged; a performed
  bonus does not compound into the next anchor.
- Lifecycle criteria, pre-registered before implementation:
  rerun experienced, advanced, shift, and postpartum,
  1 month, seed 42, challenge-only, suffix `_082`, against
  the `_080` rerun. Demand gain counts only on sessions
  with a recorded fresh modifier above 1, expected
  +0.02 to +0.05 on those sessions. Too-hard rate
  unchanged. Zero acceleration on joint-pain or cautious
  muscles, asserted from the report. Every run complete,
  duration inside the band. If the actor snapshot never
  passes the fresh gate, declare it and cover by fixture;
  the gate is not lowered to trigger.
- Unit coverage at least 90% on touched surfaces. Branch CI
  green on the exact head before the pull request opens.
