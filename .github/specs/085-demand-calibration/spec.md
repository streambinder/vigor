# Cycle 085: demand calibration

**Feature Branch**: `feat/085-demand-calibration`

**Created**: 2027-01-01

**Status**: ratified by the owner on 2027-01-01: "Ratifico lo
stack: ribasa, rinumera, mergia bottom-up e deploya". The
parameters below are ratified as written. The cycle was
drafted as 080 and renumbered to 085 at ratification, because
080 and 081 landed in parallel; lifecycle rerun evidence keeps
its historical `_080` suffix.

**Input**: owner decision of 2027-01-01: push the
under-challenge, obviously yes. The cycle stacks on cycle 079
(anchor long window), after cycle 078 removed the workout
evaluation. Readiness acceleration is a separate cycle and
stays out of this one.

## Investigation outcome (hypothesis-first)

No product demand target exists. The lifecycle oracle demand
is directional, not a KPI. Intensity comes from the prior and
anchor dose the harness model prices; validate only warns on
a weight deviation from the priced target. No floor binds
reps, difficulty, volume, or load, and the judge carries no
intensity criterion.

The sweep under-challenges 72 of 230 sessions: advanced
demand 0.410 with easy 0.83, plan 0.429 with easy 0.956,
experienced 0.575, endurance 0.412 with easy 1.0. The
guardrail profiles sit near demand: shift 0.883, postpartum
0.822. Weighted profiles lose load at a factor of 0.55-0.59.
The large-compound prior prices 0.35 of bodyweight against a
latent 34-49 percent. Novel exercises are 62-97 percent of
served work. Challenge 0 adds only 2 reps at a fixed weight,
and emphasis excludes an explicitly requested muscle. The
advanced profile asks explicit doses of 180, 160, 130, and
230 kg and receives at most 32 kg: the explicit element
carries no dose, so `price_load` never sees it, and the judge
explicit criterion does not block. Scaling brakes write into
the anchor with no pre-scaling target recorded, so a cautious
serve ratchets the capability anchor down. Served difficulty
medians 40-45 against a capacity of 52-67, and proficiency
self-confirms.

The hypothesis holds on five mechanisms. One mechanism does
not: a cold prior with no signal must not rise blind, and a
difficulty floor relative to proficiency has no clean
mechanism while proficiency self-confirms. Both stay out,
declared below.

## Parameters for ratification

- Explicit dose: a kilogram dose stated for a named exercise
  is the priced target, kind `explicit`, provenance distinct
  from every engine kind. No numeric cap is invented: the
  stated dose serves as stated. A contraindicated pattern
  withholds the dose and records the conflict; the exercise
  stays at a prudent load. Joint-pain and readiness scaling
  may still brake the serve, with provenance, never silently.
- Validate enforcement: a draft weight below or above the
  priced target beyond half the class rounding unit is a
  violation, not a warning, unless a declared reason covers
  the exercise: joint pain, recent-load caution, a deload
  progression, or a health intensity modifier below 1. A
  bodyweight repetition target binds the same way. The model
  corrects through validate feedback; no deterministic guard
  invents a dose.
- Challenge actuator: a fresh challenge 0 twice running on a
  primary muscle steps the anchored load by the class minimum
  step and resets reps to the range floor, instead of a
  second 2-rep increment at a fixed weight. One challenge 0
  keeps the easy rep path; the rep ceiling already steps the
  load. A rated anchor never reads the signal, so an easy
  rating and a challenge 0 from one session never double the
  progression. Emphasis no longer excludes an explicitly
  requested muscle; rest, joint pain, and recent-load caution
  still exclude it.
- Anti-ratchet: a scaled serve records the pre-scaling weight
  and the scaling reason on the load target. The next anchor
  reads the pre-scaling weight as the capacity anchor when
  the scaled dose was performed as served and no too-hard or
  impossible rating followed. A user reduction below the
  served dose, or a hard rating, keeps the performed dose as
  the anchor: capability evidence wins over provenance.
- Novel prior: the challenge-0 fraction of 1.0 already
  prices a novel exercise at the similar anchor; it extends
  unchanged to the twice-running signal. A cold prior with no
  signal does not rise. The discarded alternative, raising
  the declared prior fractions blind, trades a measured
  under-challenge for an unmeasured over-challenge on the
  guardrail profiles.
- Difficulty floor: out of scope. Proficiency derives from
  served difficulty, so a floor relative to proficiency
  confirms itself. No clean mechanism exists in this cycle.
- Readiness: unchanged. Acceleration is the separate cycle.

## Scope

- Extraction: the explicit element gains a kilogram dose.
  The extraction prompt quotes it; code keeps it only when
  the stated number appears in the prompt part it claims,
  the same provenance rule the mention carries. No exercise
  or language data enters code.
- Pricing: `price_load` and every load-target extraction
  price an explicit dose as the target, over anchor and
  prior. A contraindicated pin prices no explicit dose.
- Validate: target deviation enforcement as ratified above,
  in the harness loop where the model can correct the draft.
- Feedback: the challenge streak per muscle rides beside the
  fresh challenge value; emphasis admits an explicit muscle.
- Scaling provenance: deload, joint-pain caution,
  recent-load caution, and readiness scaling annotate the
  load target they brake. Anchor extraction reads the
  recorded target from the session trajectory.
- Lifecycle report: each session records the mean
  served-to-target weight ratio and the priced target count,
  so demand attribution separates target error from serve
  error.
- Knowledge is untouched. No re-embed. Prompt text lives in
  the dedicated template, never in code strings.

## Acceptance

- Single-generation regressions: a pin with an explicit
  140 kg dose against a 32 kg prior prices 140 kg, kind
  `explicit`. A draft below its priced target without a
  declared reason draws a violation; with joint pain it
  warns only. Challenge 0 twice running steps the anchored
  load; once keeps the rep path. A cautious-scaled serve
  performed as served anchors next at the pre-scaling
  capacity, never ratcheted down. A contraindicated explicit
  dose is not forced and records the conflict.
- Lifecycle criteria, pre-registered before implementation:
  rerun advanced, plan, experienced, and endurance, plus
  guardrails shift and postpartum, 1 month, seed 42,
  challenge-only, suffix `_080`, against the sweep. Target
  profiles: second-half demand up at least 0.10, second-half
  easy down at least 0.15, under-challenged sessions halved
  in direction. Guardrails: demand up at most 0.05.
  Too-hard rate at most 0.10 and not increased. Every run
  complete, duration inside the band. A missed criterion is
  declared with the residual mechanism; no blind iterative
  tuning against the oracle. One correction iteration for a
  proven defect is admissible and declared.
- Unit coverage at least 90% on touched surfaces. Branch CI
  green on the exact head before the pull request opens.
