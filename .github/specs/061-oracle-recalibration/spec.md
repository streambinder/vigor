# Cycle 061: oracle recalibration

**Feature Branch**: `feat/061-oracle-recalibration`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, as implemented:
skill multiplier removal with declared capacity scaled by 0.8,
demand ratio directional and not a KPI until a post-ratification
run proves it, and the readiness gap as a separate product
decision. The owner ordered cycle C (oracle and readiness
recalibration) opened on 2026-12-30 and ordered the merge.

**Input**: the one-month lifecycle pilot, experienced profile,
seed 42, completed 30 days and 17 sessions with mean demand
ratio 0.33, challenge rate 0, easy rate 0.96, no load decay and
three `readiness_incoherent` anomalies. The diagnosis is oracle
miscalibration, not product behaviour: the latent demand scale
makes a correctly served session read as trivial, so adaptation,
soreness and still-sore reporting never trigger and every
challenge finding is a harness artifact.

## Investigation outcome (hypothesis-first)

The hypothesis holds, with two corrections to the first
diagnosis. Evidence is offline replay of the persisted served
structures at zero spend: the complete 17-session run and the
partial 7-session run of the same seed. The earlier baseline run
predates structure persistence (cycle 051), so it cannot replay;
its recorded mean demand ratio is 0.41. The replay reproduces
the recorded mean of the complete run (0.332 against 0.333
reported), so the replay is the same measurement.

First, the demand scale double-counts training. Knowledge
declares difficulty semantics: demand at a reference dose for a
trained reference user, technical, stability and skill demand
included. The athlete divided difficulty by latent capacity
(62-78 for the experienced profile) and multiplied capacity by
a skill factor of 1.14-1.18. Training entered twice. The
catalog mean difficulty is 40.7 (median 40, 1411 exercises);
the served mean difficulty is 39.8. At reference dose the
average catalog exercise scored about 0.5 for the experienced
profile and about 0.41 for a trained reference user, where the
adaptation band starts at 0.7. The acceptable ceiling was unreachable:
no served session can be hard, adaptation and soreness stay
dead, and the slider and challenge channels report easy
regardless of the product.

Second, the dose references price a maximal dose. Bodyweight
work referenced the declared maximum repetitions or hold, so a
served set at two thirds of maximum read as light. Loaded work
referenced ten repetitions. The load factor
`0.6 + 0.4 * kg/anchor` compressed load differences: half the
anchor load still scored 0.8.

Third, soreness has its own scale defect, independent of
demand. A hard session adds at most about 19 soreness points to
one muscle under the old gain; the still-sore threshold is 55
and decay halves soreness in about two days. The threshold is
unreachable at any demand ratio the scale can produce. The
fatigue sensation threshold has the same shape: a session adds
about 24 fatigue points to a worked muscle, the sensation
threshold is 65.

Fourth, `readiness_incoherent` compares two different
constructs. Product readiness is a homepage probe: an inference
over the health snapshot and recent load, persisted per day,
never a generation input. Generation recovery modifiers are
brake-only by construction (volume and intensity multipliers at
or below 1.0); high readiness never raises demand, and this
cycle invents no scaler above 1.0. The oracle expected
readiness near `100 - mean latent fatigue`, so a poor-sleep day
with fresh muscles (readiness 42-48, latent fatigue 9-15)
flagged as incoherent. The rule manufactures anomalies. The
engine also passed post-session fatigue against a pre-session
readiness value.

What replay does not support is calibrating until the served
sessions read as correctly hard. Under the recalibration below,
mean demand on the complete run rises from 0.33 to 0.50 and
the easy rate falls from 1.00 to 0.79; under-challenge still
fires. The remaining gap decomposes into served difficulty at
the catalog mean for an experienced profile, served load at a
median 0.48 of the declared anchor, and rest intervals above
the neutral point. Those are measurements about the product
and the declared anchors, now visible instead of masked. The
anchor point itself is calibrated: the average catalog
exercise at reference dose, load at anchor, scores 0.81 for a
trained reference user (effective capacity 50) and 0.73 for
the experienced profile (effective capacity about 56).

## Design

- Capacity is effective capacity on the difficulty scale. The
  skill multiplier leaves the demand formula; difficulty
  semantics already price skill demand for the trained
  reference user, and per-muscle capacity already encodes how
  trained the profile is. Skill has no other consumer, so the
  skill state, growth, detraining and the declared skill data
  leave with it. A concept that adds nothing is removed whole.
- Declared capacities rescale once, in data, for all sixteen
  profiles: each value times 0.8, rounded to an integer. The
  trained reference effective capacity is about 50, the
  experienced profile about 56, the advanced profile about 67,
  the young novice about 35. Meaning migration: capacity values
  before this cycle are on the old scale and are not comparable
  with values after it. The alternative, capacity times 0.7
  with the skill multiplier kept, reaches the same experienced
  anchor but crushes the low end: the young novice effective
  capacity falls to about 29 and the average catalog exercise
  at reference dose scores 1.43, too-hard territory for work a
  novice program serves at reduced difficulty. Under the chosen
  form the same exercise scores 1.15 for the novice, and a stub
  novice session at difficulty 25-40, half anchor load, scores
  0.52-0.84. The choice is a ratification question.
- Reference dose: bodyweight work references 0.65 of the
  declared maximum repetitions or hold; loaded work references
  eight repetitions.
- Load factor steepens to `0.4 + 0.6 * kg/anchor`, clamped to
  0.4-1.8. At anchor load the factor is 1 under both forms;
  the steeper form discriminates sub-anchor load instead of
  forgiving it. Replay note: served load sits near half the
  anchor, so the steeper factor lowers measured demand on
  replayed sessions. That is the honest direction; the anchor
  disagreement stays visible.
- Challenge acceptable band aligns with adaptation: acceptable at ratio
  0.7-1.1, easy at 0.5-0.7, too easy below 0.5, hard at
  1.1-1.35, too hard above 1.35. The slider shares the scale.
  Completion over-performance aligns with the same bands.
- Soreness gain rescales from 3 to 10 per unit of
  ratio-squared sets, so one hard session can carry a muscle
  past the still-sore threshold of 55 the next day, and
  moderate work cannot. The fatigue sensation threshold moves
  from 65 to 40, inside the range a hard session reaches.
  Replay: adaptation triggers on 12 activity-muscle pairs
  (was 2), soreness accumulates to a peak of 63 (was 7), and
  still-sore reporting fires on four days of the complete run
  (was none). The loop is alive and not noisy.
- Readiness: the oracle drops the `readiness_incoherent`
  anomaly. Readiness and latent fatigue stay as metrics, so
  correlation remains measurable without an invented
  expectation. The engine passes pre-session fatigue. Product
  gap, reported separately and not fixed here: readiness is a
  homepage probe and generation recovery is brake-only, so no
  product path raises demand on a high-readiness day; whether
  one should exist is a product decision, not a harness
  calibration.
- Oracle versioning: the measurement scale is version 2 from
  this cycle (version 1 is every earlier run). The manifest and
  report carry `oracle_version`. Demand ratios, challenge
  rates and soreness values are not comparable across versions;
  a run without the field is version 1.

## Replay evidence

Complete run, 17 sessions, experienced profile, seed 42:

| measure             | before    | after             |
| ------------------- | --------- | ----------------- |
| mean demand ratio   | 0.33      | 0.50              |
| demand range        | 0.18-0.54 | 0.28-0.85         |
| challenge rate      | 0.00      | 0.05              |
| acceptable rate     | 0.00      | 0.16              |
| easy rate           | 1.00      | 0.79              |
| adaptation triggers | 2         | 12                |
| soreness peak       | 7         | 63                |
| still-sore days     | 0         | 4                 |
| readiness anomalies | 3         | 0 by construction |

Partial run, 7 sessions, same seed: mean demand 0.31 before,
0.46 after; easy rate 1.00 before, 0.89 after. The baseline
run has no persisted structures and does not replay.

## Absolute principle

The harness uses the backend as-is wherever possible, carries
no product logic of its own, and minimizes false positives.
The oracle measures outputs; it does not duplicate product
semantics. Lifecycle runs stay manual, never CI. Knowledge
comes from the prebuilt image, never a local embedding
bootstrap. This cycle changes no knowledge and spends nothing:
validation is offline replay plus fixture tests. No exercise,
muscle, language or methodology is named in lifecycle code;
canonical IDs and domain data stay in data.

## Open decisions for the owner

- Capacity rescale form: implemented as skill-multiplier
  removal plus capacity times 0.8 in declared data. The
  alternative, capacity times 0.7 with skill kept, matches the
  experienced anchor and breaks the novice end (evidence
  above). Ratify the implemented form or order the other.
- Demand ratio status: until a post-recalibration run shows
  the scale behaving over a simulated life, demand ratio is a
  directional measure, not a KPI with a target band. The
  under-challenge anomaly stays armed; its firing on replay is
  a candidate product finding (served difficulty and load for
  an experienced profile), not yet a verdict.
- Readiness product gap: no generation path raises demand on
  high readiness. Reported only; a product cycle decides.

## Out of scope

- Any product change: readiness scaler, load targets,
  difficulty selection.
- Anchor re-declaration per profile beyond the capacity
  rescale; served load at half the anchor is measured, not
  calibrated away.
- A paid or live lifecycle run. Acceptance is replay and
  fixtures; the next run follows ratification on owner order.
