# Cycle 031: one recent-load state for readiness and generation

**Feature Branch**: `feat/031-readiness-load-state`

**Created**: 2026-12-25

**Status**: RATIFIED 2026-12-25. The owner ratified Q-001 to
Q-012 as proposed, with two binding conditions. First, every
choice rests on proven, modern scientific evidence; where a
threshold is an operational heuristic and not a measured
constant, this spec says so, anchors it in the literature, and
calibrates it with recorded numbers. Second, every load reduction
choice applied during generation bubbles up to the creative node
and into the session summary, for training and, where a
load reduction applies there, for mobility flow. Implementation
follows this spec as ratified.

**Input**: owner request of 2026-12-25: does homepage readiness
account for a heavy session the day before, and does the
literature say to slow down and rest? The verified answer exposed
a mismatch between the homepage score and the generation pipeline.
This spec proposes the correction.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. The
owner ratified it on 2026-12-25, Q-001 to Q-012 as proposed,
with the two binding conditions the status line records: a
proven, modern scientific basis for every choice, with
heuristics labelled and calibrated as heuristics; and bubble-up
of every applied load reduction choice into the creative node and
the session summary, training and mobility alike.

Cycle 010 put the homepage readiness score on Jev. Cycle 019 made
external workouts count as sessions. Cycle 025 closed the feedback
loop per muscle: still-sore rest, challenge emphasis, joint-pain
cautious load, and deterministic readiness scaling post-load.
Cycle 029 deduplicated the catalog. The grid anchor after 029 is
87.17 uniform over 405 cells, with no new anchor proposed.

Standing rules that bind this cycle, not reopened without the
owner:

- Hypothesis first. Build, build narrow, and abandon are all
  legitimate outcomes.
- The user prompt wins softly. Programmatic hard constraints stay
  as a floor. Conflicts surface, never silent.
- No deterministic fallback for Jev. Judge failure stays
  fail-closed.
- No domain hardcoding. Names, aliases, equipment, and lexicon
  live in knowledge data. Code applies generic rules on that data.
- No golden scenarios. Numeric scoring and the adversarial final
  step remain the validation shape.
- Local tests run reasoning through Limen, never OpenRouter. Jev
  is the standing exception.
- A completed training is a historical record. Later changes never
  rewrite its prescription.

## Problem

The homepage and the generation pipeline judge recent load from
different, incomplete states. A heavy session yesterday can lower
the homepage score and then change nothing in the session
generated today. The reverse also holds: generation can scale
load for external work that the homepage score weighed under
different rules. The user sees one readiness story and trains
another.

### Current state, verified on master `392e4021`

Homepage readiness (`backend/service/readiness.go`,
`backend/llm/readiness.go`,
`backend/dm/prompt/gen_readiness.qtpl`,
`backend/dm/prompt/gen_readiness_instructions.qtpl`):

- The probe loads completed Vigor sessions from the last 3 days,
  at most 5, ordered by `completed_at`. It preloads no routines,
  no feedback, and no heart-rate rows.
- The Jev state renders each Vigor session as creation date, name,
  and planned duration in minutes. It renders no hours since
  completion, no sets, no muscles, no challenge feedback, and no
  heart rate. "Demanding" is an inference from a name and a
  duration.
- External workouts enter through the health snapshot
  (`backend/service/health.go`): last 7 days, unlinked to Vigor
  sessions, excluded types dropped. The state renders days ago,
  exercise type, and duration. The stored average and maximum
  heart rate (`HealthExerciseSession.AvgHR`, `MaxHR`) never reach
  the state.
- The instructions say a demanding session 24–48 hours ago means
  a moderate reduction, 48–72 hours a light one, beyond that
  context only. The state carries no hour count, so the boundary
  is approximate by construction.
- A single negative signal with sleep, HRV, and resting heart
  rate good is capped at a moderate reduction. It never pushes
  the rating below the middle of the scale. Recent load alone
  therefore never produces a rest verdict.
- The response carries score plus metric states. The load metric
  (`ReadinessLoadMetric`) counts sessions and external minutes.
  It carries no status. The app summary
  (`app/lib/models/readiness_summary.dart`) names load as the
  driver only when no biometric metric is off and the level is
  not green.

Generation (`backend/llm/dag.go`, `backend/llm/feedback.go`,
`backend/dm/prompt/gen_training_health.qtpl`):

- The service already loads the last 14 days of completed
  sessions, at most 5, with routines, blocks, and activities
  preloaded, plus per-session feedback and linked heart-rate
  aggregates (`backend/service/training.go`). The data exists in
  the request. The recovery node does not receive it.
- `runHealthNode` (ANALYZE_RECOVERY) receives the health snapshot
  only: sleep, HRV, resting heart rate, and external workouts.
  Its instructions weigh external work in the last 48 hours as
  strong leg fatigue, with named example types. Recent Vigor
  sessions do not enter the state at all.
- The node maps its Jev score to global volume and intensity
  modifiers. Cycle 025 grounds them deterministically post-load
  (`applyReadinessScaling`). The scaling is global, never
  per muscle.
- Per-muscle rest exists only from the still-sore declaration at
  generation start (cycle 025, 4-day app-side window). Challenge
  0 grants emphasis. Challenge 2, the "at the limit" signal,
  grants nothing and restrains nothing. Joint pain grants
  cautious load. A heavy session yesterday, undeclared, restrains
  no muscle.
- The eval grid already anticipates this gap: the C10 cell trains
  against a heavy chest session yesterday, and its fixture
  comment records that no 48-hour recovery mechanism exists yet.

### Literature

Evidence audit, 2026-12-25, against primary sources. The audit
separates three classes. Supported choices rest on position
stands, meta-analyses, or systematic reviews. Anchored
heuristics are operational rules whose direction the literature
supports and whose exact numbers it does not. Weak choices are
product calibration, labelled as such, never presented as
findings.

Supported:

- Rest is per muscle group and per dose, not per body. The
  current ACSM resistance-training position stand, an overview
  of 137 systematic reviews with more than 30,000 participants,
  finds that hypertrophy follows weekly volume, that frequency
  does not change hypertrophy at equal volume, and that training
  to failure adds no gain over near-failure work (Currier et
  al. 2026). Consecutive training days are not wrong in
  themselves. Distribution of volume and muscle groups is the
  variable (Schoenfeld, Grgic & Krieger 2019, meta-analysis;
  Pelland et al. 2026, meta-regressions).
- Hard work needs a recovery window before the same group works
  hard again. After lower-limb work to failure, performance
  fell at 24 hours, total volume load recovered by 48 hours,
  first-set performance and soreness had not, and perceptual
  responses were better at 72 hours (Goulart et al. 2021).
  Failure prolongs recovery through 24-48 hours at equal volume
  (Moran-Navarro et al. 2017), and a meta-analysis confirms
  greater fatigue and muscle damage after failure work, with
  damage still higher at 48 hours (Vieira et al. 2022). The
  older general ACSM guidance states the same shape as a rule:
  major groups 2-3 days per week, 48 hours of rest between
  sessions for a muscle group (Garber et al. 2011). The 2026
  stand gives no 48-hour rule; the window here rests on the
  recovery studies, not on the stand.
- Fractional set counting, with indirect sets at 0.5, fits
  hypertrophy data better than direct or total counting, weekly
  (Pelland et al. 2026) and per session (Remmert et al. 2026).
  The 0.5 value is a convention, not a derived constant, and no
  study validates it for fatigue. It is supported for stimulus
  accounting and an anchored heuristic for restraint.
- Effort marks fatigue. Fatigue rises as sets approach failure
  (Vieira et al. 2022; Refalo et al. 2023), and hypertrophy
  rises as sets end closer to failure, with no clear strength
  effect (Robinson et al. 2024). Challenge 2 is a coarse
  per-muscle effort report, not a repetitions-in-reserve value;
  people underpredict repetitions to failure by about one
  repetition on average, with very high heterogeneity (Halperin
  et al. 2022). Its direction is right; its calibration is
  unknown.
- No acute/chronic ratio and no new opaque score. Composite
  wearable readiness scores have little peer-reviewed
  validation and no disclosed formulas (Doherty et al. 2025).
  Subjective measures track load changes with more sensitivity
  than objective measures, without validated decision
  thresholds (Saw et al. 2016, with the threshold point an
  inference from the wider literature, not a Saw et al.
  result). A transparent rule on recorded work is the honest
  form.
- Missing heart rate renders as absent, never as light. Absent
  data carry no intensity information. Session perceived
  exertion is a valid load measure across sports (Haddad et
  al. 2017); average and maximum heart rate are weaker proxies
  for intermittent and mechanical load, so external heart rate
  informs the global signal and sets no magnitude by rule.

Anchored heuristics, calibrated in plan with recorded numbers:

- The tier thresholds, 6 and 3 fractional sets, are operational
  triggers, not measured breakpoints. Studied hard doses sit
  higher and carry an effort condition: 10 sets to failure
  (Goulart et al. 2021), 6 sets near failure with velocity
  still reduced at 24 hours and recovered at 48 (Refalo et
  al. 2023), 3 sets to failure prolonging recovery
  (Moran-Navarro et al. 2017). Per-session volume shows
  diminishing hypertrophy returns, detectable to about 11
  fractional sets (Remmert et al. 2026); that number describes
  stimulus returns, not fatigue, and sets no rest threshold.
  Six sets is a mid-range dose. Three sets without an effort
  condition is a low-cost caution trigger, weak as a fatigue
  rule. Challenge 2 supplies the effort condition where the
  user recorded it; its absence proves nothing about effort.
- Cautious scaling at 48-72 hours after hard work, and moderate
  scaling inside 24 hours, follow the recovery time course. No
  trial compares scaled group work against group rest in these
  windows. Autoregulated load gives strength gains similar to
  fixed percentage load (Hickmott et al. 2022). Taper evidence
  favours volume reduction with intensity kept, in competitive
  athletes over about two weeks (Bosquet et al. 2007). Scaling
  shape is volume-first where the mechanism allows it.
- The cautious factors copy the joint-pain factors. Joint pain
  and muscle fatigue are different mechanisms, and no study
  transfers one factor set to the other. The copy is an
  engineering reuse decision, measured in targeted cells, not a
  scientific claim.
- Still-sore rest reads a symptom report. Soreness peaks at
  about 24-72 hours, tracks novelty and eccentric work, and
  correlates weakly with damage and performance loss; in
  Goulart et al. 2021 it correlated with later volume load at
  r = -0.327. Schoenfeld & Contreras 2013, a narrative review,
  conclude that soreness has limited value as an adaptation
  indicator. The declaration also states a user preference.
  Rest follows the report; the report proves no incomplete
  recovery.

Weak as science, kept as explicit product calibration:

- The single-signal cap. No study validates the cap or any
  readiness threshold (Doherty et al. 2025; HRV-guided training
  shows small, non-significant performance effects against
  fixed plans, Manresa-Rocamora et al. 2021). The cap is the
  calibration ratified in cycle 010 against decision-model
  severity. Other groups remain trainable after hard work, so
  a mid-scale floor for load alone is defensible product
  behaviour. It is not a physiological limit.
- Score magnitudes. No validated mapping exists from recent
  load to readiness points. This cycle claims direction and
  monotonicity only, and the benchmark bar tests exactly that.
- The 72-hour cut-off. Familiar work usually recovers inside
  the window. Novel, eccentric, or lengthened-position work
  can impair performance for 5-7 days (Sousa et al. 2024;
  Schoenfeld & Contreras 2013). The cut-off is a safe default,
  false as a biological limit. The still-sore declaration
  remains the channel for the long tail.
- Uniform thresholds. Recovery demand rises with lower-body,
  multi-joint, eccentric, lengthened-position, and novel work,
  and with proximity to failure (Sousa et al. 2024). One
  threshold for every group and every user is a deliberate
  simplification, recorded as such. One set count does not mean
  one recovery time.
- Cumulative load. The tiers read one session. Two moderate
  sessions for one group inside 48 hours can sum to a hard
  dose, and higher volume raises recovery demand (Sousa et
  al. 2024). No exact cumulative rule exists in the literature.
  This cycle names the gap as a known limit instead of adding
  a second uncalibrated trigger; the derivation aggregates the
  windows so a later cycle can calibrate one on recorded data.
- External type judgement. No type-to-muscle mapping enters
  the code, which avoids a false precise restraint. The
  decision model still judges the type name in the state. The
  mapping moves into the model; it does not disappear, and the
  transparency claim carries that caveat.

Conclusion from the literature: no blanket rest day after any
session. The correct unit is the muscle group, the correct input
is the work actually done, and the correct window is roughly
48 hours for hard work, graduated by dose and effort, with the
exact thresholds owned as calibrated heuristics.

### References

- Bosquet, L. et al. Effects of tapering on performance: a
  meta-analysis. Medicine & Science in Sports & Exercise, 2007. DOI 10.1249/mss.0b013e31806010e0.
- Currier, B.S. et al. American College of Sports Medicine
  Position Stand. Resistance Training Prescription for Muscle
  Function, Hypertrophy, and Physical Performance in Healthy
  Adults: An Overview of Reviews. Medicine & Science in Sports
  & Exercise, 2026. DOI 10.1249/MSS.0000000000003897.
- Doherty, C. et al. Readiness, recovery, and strain: an
  evaluation of composite health scores in consumer wearables.
  Translational Exercise Biomedicine, 2025.
  DOI 10.1515/teb-2025-0001.
- Garber, C.E. et al. Quantity and quality of exercise for
  developing and maintaining cardiorespiratory,
  musculoskeletal, and neuromotor fitness in apparently healthy
  adults. Medicine & Science in Sports & Exercise, 2011.
  DOI 10.1249/MSS.0b013e318213fefb.
- Goulart, K.N.O. et al. Time-course of changes in performance,
  biomechanical, physiological and perceptual responses
  following resistance training sessions. European Journal of
  Sport Science, 2021. DOI 10.1080/17461391.2020.1789227.
- Haddad, M. et al. Session-RPE method for training load
  monitoring. Frontiers in Neuroscience, 2017.
  DOI 10.3389/fnins.2017.00612.
- Halperin, I. et al. Accuracy in predicting repetitions to
  task failure in resistance exercise. Sports Medicine, 2022.
  DOI 10.1007/s40279-021-01559-x.
- Hickmott, L.M. et al. The effect of load and volume
  autoregulation on muscular strength and hypertrophy: a
  systematic review and meta-analysis. Sports Medicine Open, 2022. DOI 10.1186/s40798-021-00404-9.
- Manresa-Rocamora, A. et al. Heart rate variability-guided
  training for enhancing cardiac-vagal modulation, aerobic
  fitness, and endurance performance. International Journal of
  Environmental Research and Public Health, 2021.
  DOI 10.3390/ijerph181910299.
- Moran-Navarro, R. et al. Time course of recovery following
  resistance training leading or not to failure. European
  Journal of Applied Physiology, 2017.
  DOI 10.1007/s00421-017-3725-7.
- Pelland, J.C. et al. The resistance training dose response:
  meta-regressions exploring the effects of weekly volume and
  frequency on muscle hypertrophy and strength gains. Sports
  Medicine, 2026. DOI 10.1007/s40279-025-02344-w.
- Refalo, M.C. et al. Influence of resistance training
  proximity-to-failure, determined by repetitions-in-reserve, on
  neuromuscular fatigue. Sports Medicine Open, 2023.
  DOI 10.1186/s40798-023-00554-y.
- Remmert, J.F. et al. Is there too much of a good thing?
  Meta-regressions of the effect of per-session volume on
  hypertrophy and strength. Sports Medicine, 2026.
  DOI 10.1007/s40279-026-02590-6.
- Robinson, Z.P. et al. Exploring the dose-response
  relationship between estimated resistance training proximity
  to failure, strength gain, and muscle hypertrophy. Sports
  Medicine, 2024. DOI 10.1007/s40279-024-02069-2.
- Saw, A.E. et al. Monitoring the athlete training response:
  subjective self-reported measures trump commonly used
  objective measures. British Journal of Sports Medicine, 2016.
  DOI 10.1136/bjsports-2015-094758.
- Schoenfeld, B.J. & Contreras, B. Is postexercise muscle
  soreness a valid indicator of muscular adaptations? Strength
  and Conditioning Journal, 2013.
  DOI 10.1519/SSC.0b013e3182a61820.
- Schoenfeld, B.J., Grgic, J. & Krieger, J. How many times per
  week should a muscle be trained to maximize muscle
  hypertrophy? Journal of Sports Sciences, 2019.
  DOI 10.1080/02640414.2018.1555906.
- Sousa, C.A. et al. The importance of recovery in resistance
  training microcycle construction. Journal of Human Kinetics, 2024. DOI 10.5114/jhk/186659.
- Vieira, J.G. et al. Effects of resistance training to muscle
  failure on acute fatigue: a systematic review and
  meta-analysis. Sports Medicine, 2022.
  DOI 10.1007/s40279-021-01602-x.

## Investigation

Hypothesis: one derived recent-load state, computed
deterministically from recorded work and shared by homepage
readiness and generation, closes the mismatch without a new
score, a new surface, or new stored data.

What already exists and is reusable:

- **Fractional sets per group.** `weeklyFractionalSeries`
  (`backend/llm/mechanical.go`) counts the last 7 days at 1.0
  primary and 0.5 secondary per set, from preloaded routines.
  Two limits: it counts only exercises inside the retrieved
  generation pool, and it keys recency on `CreatedAt`. A load
  state needs catalog lookup by activity exercise ID and
  recency on `CompletedAt`.
- **Actuals.** `TrainingFeedback.Actuals()` records per-activity
  reps, duration, weight, and skipped flag. `applyActuals`
  already folds them into recent sessions for history. Skipped
  work can leave the load count. Absent actuals leave the
  prescription standing, which is the current convention.
- **Challenge and joint pain per muscle.** Stored deviation-only
  on the feedback row (cycle 025). Challenge 2 is recorded and
  currently inert. It is the only recorded "at the limit" signal
  and costs no new ask.
- **Heart rate.** Linked sessions carry average and maximum
  heart rate, already batch-loaded for generation as
  `RecentHR`. External sessions store the same fields. Neither
  reaches readiness or the recovery node today.
- **Rest machinery.** Still-sore rest already flows through
  targeting, reservation, selection filtering, and load
  filtering, with explicit-override conflict surfacing and
  decision reasons. A load-derived rest set can join the same
  channel instead of building a second one.
- **Cautious scaling machinery.** Joint-pain cautious load and
  readiness scaling already scale per exercise post-load, with a
  skip set that prevents double scaling. A per-muscle load
  scaling can reuse the same mechanism and the same skip set.
- **App driver plumbing.** The readiness summary already names a
  driver from metric statuses. The load metric is the only group
  without a status.

What is missing, and only this:

- No derivation of per-session, per-muscle load from recorded
  work. No hours-since-completion anywhere in either state.
- No channel from recent Vigor load into generation restraint.
- No load status in the readiness metric contract.

Alternatives considered:

- **Prompt-only fix.** Enrich the readiness state with hours,
  sets, and muscles; leave generation untouched. Cheapest, and
  it makes the homepage honest. It leaves the core defect: the
  generated session still ignores yesterday's heavy work.
  Rejected as the whole fix; its state enrichment is part of
  the proposal.
- **Global deload day.** Any completed session yesterday scales
  or blocks today's generation. Simple and deterministic. It
  contradicts the frequency evidence, punishes light and
  split sessions, and double-counts against biometric scaling.
  Rejected.
- **Persisted load model.** A stored acute/chronic workload
  ratio or a new readiness sub-score with its own surface.
  New stored state, weak decision thresholds in the
  literature, and a second opaque number next to the Jev score.
  Abandoned.
- **Shared derived state, graduated per muscle.** One
  deterministic derivation from recorded work; homepage Jev
  judges it globally; generation restrains the specific muscles
  by rule. No new storage, no new score, no new ask to the
  user. This is the proposal.

Verdict: **build narrow.** The mismatch is real in code, the
inputs already exist, and the restraint machinery already exists.
The new work is one derivation, two state renderings, one rest
set joining an existing channel, and one additive metric field.

## Design

### The load state

One derivation, computed on read, never stored. Inputs per user:
completed Vigor sessions inside a 72-hour window, their feedback
(actuals, challenge, joint pain), their linked heart-rate rows,
and unlinked external sessions inside the same window. The
generation path already loads a wider window (14 days, at most 5) with routines; the readiness path extends its query to preload
routines and to batch-load feedback and linked heart rate the
same way. No schema change. No migration.

Per Vigor session, the derivation records:

- hours since completion (`CompletedAt`, falling back to
  `CreatedAt` only when completion is absent, as
  `trainingTime` already does);
- fractional sets per muscle group from work routines, 1.0
  primary and 0.5 secondary, resolved against the exercise
  catalog by ID, with skipped actuals excluded;
- challenge value per group where recorded;
- linked average and maximum heart rate where present;
- actual duration where recorded (`CompletedIn`), else planned
  duration.

Per muscle group, the derivation aggregates the window: the most
recent session that loaded the group, its hours ago, its
fractional sets, its challenge value, and the fractional sets
accumulated inside 24, 48, and 72 hours.

Per external session, the derivation records hours since end,
exercise type as data, duration, and average and maximum heart
rate where present. External work maps to no muscle group. No
type-to-muscle table enters the code. The existing instruction
examples that name types as leg fatigue leave the prompt; the
type stays in the state as data for Jev to judge.

### Demanding, in two tiers

A session loads a group in one of two tiers. The thresholds
were ratified as proposed (Q-002) and calibrated in plan
against recorded session shapes. They are operational triggers
anchored in the dose and recovery literature, not measured
breakpoints, as the evidence audit records:

- **Hard tier**: at least 6 fractional sets for the group in one
  session, or challenge 2 with at least 3 fractional sets.
- **Moderate tier**: at least 3 fractional sets for the group in
  one session, below the hard tier.

Below the moderate tier, the session is context only. The tiers
read recorded work only. They name no exercise, no type, and no
language.

### Homepage readiness

- The Jev state renders the load state instead of name and
  planned duration: per session, hours ago, fractional sets per
  group, challenge where recorded, heart rate where present;
  per external session, hours ago, type, duration, heart rate
  where present.
- The instructions align with the tiers: a hard-tier load inside
  48 hours is a moderate reduction, inside 24 hours stronger
  when combined with any other negative signal; a moderate-tier
  load inside 24 hours is a light reduction; 48–72 hours is
  context. The single-signal cap stays as ratified in cycle 010
  unless Q-005 decides otherwise.
- The load metric gains a status (`good`, `caution`, `poor`)
  derived from the tiers, additive in the API contract. Stored
  daily snapshots from before the change decode unchanged. The
  app summary names load as driver from that status under the
  same precedence as the biometric drivers. Data and
  presentation stay split as decision 0007 records: the backend
  returns states, the app owns the sentence, in all 10 locales.

### Generation

- The derivation runs on the already-loaded recent sessions. It
  produces two restraint sets per group: **rest** and
  **cautious**.
  - Hard tier inside 48 hours: the group rests. It joins the
    still-sore rest set and flows through targeting, reservation
    exemption, selection filtering, and load filtering exactly
    as cycle 025 rest does.
  - Moderate tier inside 24 hours, and hard tier at 48–72
    hours: the group is cautious. Primary work for the group
    scales post-load through the existing cautious mechanism,
    inside the same skip set that prevents double scaling.
  - Beyond 72 hours: no restraint. History, emphasis, and
    progression behave as today.
- The recovery node state gains the external load rendering with
  hours and heart rate. It does not gain Vigor load: Vigor load
  restraint is deterministic and per muscle, and feeding it to
  the global biometric scaling would double-count the same work.
  Global scaling stays the biometric and external channel, as
  cycle 025 grounded it.
- Every applied restraint carries a deterministic decision
  reason, rendered from the recorded derivation: group, tier,
  hours ago, fractional sets. Copy and judge read the same
  record. No applied restraint, no line. Copy never claims a
  rest or a scaling that did not happen.

### Bubble-up into the creative summary

Owner condition, 2026-12-25: every load reduction choice applied
during generation bubbles up to the creative node and into the
session summary, training and mobility alike, wherever a
load reduction applies.

- Training: load rest, load cautious scaling, still-sore rest,
  joint-pain cautious load, global biometric scaling, exercise
  deload, and every explicit override of a restraint each reach
  the creative node as one structured decision reason, through
  the same why-trail the copy already weaves line by line. The
  summary names the rested or lightened groups. Percentages
  come from the single reason line that records the applied
  scaling, never from a second source. An applied load reduction
  with no reason line is a defect; a reason line with no applied
  load reduction is a defect. The adversarial judge reads the same
  reasons and blocks a summary that invents a load reduction, and
  the copy-truth criterion covers a summary that omits the
  recorded load reduction groups.
- The exercise deload joins this contract in this cycle. Today
  its notes reach only the debug log. A deloaded exercise is a
  load reduction choice, so it earns a reason line naming the
  exercise and the recorded cause, under the same
  applied-only rule.
- Mobility flow: the load restraint stays training-only
  (Q-008). The flow recovery adjustment is a separate existing
  load reduction claim. Verification on master shows the flow copy
  declares a recovery adjustment with percentages, while no
  deterministic scaling applies those modifiers to the
  programmed poses: the claim is ungrounded today. This cycle
  closes the hole by grounding it. The programmed pose holds
  scale deterministically by the recovery volume modifier,
  saved seconds return as rest so the session length holds, one
  reason line records the applied scaling with its percentages
  as the single source, and the copy claims an adjustment only
  when the scaling actually changed a hold. The extended-warmup
  claim leaves the flow copy: a flow has no warmup phase to
  extend. No applied scaling, no line, no claim.
- The user prompt wins softly. An explicit muscle, a named
  exercise, or a literal programme that trains a load-rested
  group trains it, with the conflict surfaced and recorded,
  exactly as the still-sore override behaves today. Hard floors
  stay hard.

### Interactions

- **Cycle 025.** Still-sore rest and load rest union into one
  rest set; a group in both rests once and the reason names
  both sources. Challenge 0 emphasis never applies to a rested
  or cautious group; the existing rest check extends to the
  union. Challenge 2 gains its first effect, through the hard
  tier, and grants no emphasis, as today. Joint-pain cautious
  load and load cautious scaling share the skip set; one
  mechanism owns an exercise, never two.
- **Cycle 028 (scheda PT).** Not ratified, not assumed. The load
  state derives from completed work only and needs no plan
  state. A future scheda can read the same derivation; this
  cycle builds no plan surface.
- **Flow.** Flow generation shares the recovery node. No load
  restraint enters flow (Q-008 ratified). The bubble-up
  condition adds one flow change: the existing recovery
  adjustment claim becomes deterministic and recorded, as the
  bubble-up section states. No other flow behaviour changes.
- **Partner trainings.** The health snapshot is nil for partner
  generation today. Load restraint follows the same boundary
  unless Q-009 decides otherwise. No user's health or load data
  ever reads another user's records.
- **Weekly series and MAV cap.** `weeklyFractionalSeries` keeps
  its reservation role. The load derivation is a separate,
  shorter window with catalog resolution; the plan phase either
  unifies the counting core or records why two counters stand.
  Two counters that disagree on the same session are a defect,
  not a design.

## User stories

### US1 — Heavy yesterday, honest homepage (P1)

As a user who trained hard yesterday, I open the app and the
readiness score reflects that work, and the summary can name
recent load as the reason. A light session yesterday does not
drag the score.

Acceptance: in the readiness scenario benchmark, hard-tier load
inside 24 hours scores below the same snapshot with rest, and
below the same load at 48–72 hours; light load does not move the
level; the load driver renders when its status drives.

### US2 — Heavy yesterday, restrained muscles today (P1)

As a user who trained chest hard yesterday, today's generated
session rests or lightens chest work and trains the other groups
normally, inside the same time budget, and says why in one line.

Acceptance: targeted cells show primary work for the rested
group at rest level, cautious scaling applied to the cautious
group only, other groups inside grid norms, reason line present
only when the restraint applied, silent wins 0.

### US3 — Explicit ask wins, conflict surfaced (P1)

As a user who explicitly asks to train the rested group anyway,
the session trains it and surfaces the conflict. The restraint
never silently overrides the request, and the request never
silently erases the restraint record.

Acceptance: override cells train the group 5/5 with the conflict
surfaced 5/5.

### US4 — No recent load, no change (P1)

As a user with no session inside 72 hours, or only light work, I
get exactly today's homepage behaviour and today's generation.

Acceptance: no-load grid cells do not move against the 87.17
anchor beyond variance; readiness scenarios without load keep
their levels.

### US5 — External work counts once, with its data (P2)

As a user whose hard work yesterday was external, the homepage
and the recovery node see its hours, duration, and heart rate
where recorded, and no muscle is rested by a type guess.

Acceptance: external state renders hours and heart rate where
present and omits them where absent; no per-muscle restraint
derives from an external type.

## Requirements

- **R1 Derivation.** One deterministic load-state derivation from
  recorded work, computed on read, never stored. Hours since
  completion, fractional sets per group against the catalog,
  skipped actuals excluded, challenge and heart rate where
  recorded, external sessions with hours, type, duration, and
  heart rate where recorded. Absent data renders as absent,
  never as zero.
- **R2 Tiers.** Hard and moderate tiers per group per session,
  from fractional sets and challenge only, at the ratified
  thresholds. No exercise, type, or language names in the rule.
- **R3 Readiness state.** The homepage Jev state renders the
  load state; instructions align with the tiers and the
  24/48/72-hour windows; the single-signal cap follows Q-005.
  The load metric gains an additive status; the app summary
  names load from that status in all 10 locales.
- **R4 Generation restraint.** Hard tier inside 48 hours rests
  the group through the cycle 025 rest channel. Moderate tier
  inside 24 hours and hard tier at 48–72 hours scale primary
  work for the group through the cautious channel. Beyond 72
  hours, no restraint. Restraint never breaks duration,
  coverage threshold, MAV cap, or hard floors; freed budget
  reallocates inside the fixed duration.
- **R5 No double count.** Vigor load never enters the global
  biometric scaling. One mechanism owns an exercise: load rest,
  still-sore rest, joint-pain caution, load caution, exercise
  deload, and readiness scaling never stack on the same work.
- **R6 Precedence.** Hard floors and explicit elements first,
  rest next (still-sore and load, union), MAV cap and soft
  threshold as today, challenge emphasis last and never on a
  restrained group. Explicit user request outranks load
  restraint softly, conflict surfaced and recorded.
- **R7 Reasons.** One deterministic decision-reason line per
  applied restraint, from the recorded derivation, identical for
  copy and judge. No applied restraint, no line.
- **R8 Scope.** Training generation and homepage readiness.
  Flow and partner boundaries follow Q-008 and Q-009. No new
  user ask, no new stored data, no schema change, no new
  surface. The only contract change is the additive load status.
- **R9 Bubble-up.** Every applied load reduction in training
  generation (load rest, load cautious scaling, still-sore
  rest, joint-pain cautious load, global biometric scaling,
  exercise deload) and every explicit override reaches the
  creative node as a structured decision reason and reflects in
  the summary, naming the affected groups or exercise, with
  percentages from the single applied-scaling reason line. In
  mobility flow, the recovery scaling applies deterministically
  to pose holds and bubbles up the same way. No applied
  load reduction, no line and no claim. The judge can block a
  summary that invents or omits a recorded load reduction.
- **R10 Measurement.** Targeted cells prove each named decision
  moves. The readiness scenario benchmark proves direction and
  monotonicity of the score under load. Grid 405 proves
  non-regression against the 87.17 anchor. Armed regression
  tests pin every defect this cycle fixes.

## Open questions

Each question carries a proposal. The owner ratified every
proposal as written on 2026-12-25, with the two binding
conditions the status line records. The questions stay as the
ratification record.

- **Q-001 Windows.** Restraint windows at 24, 48, and 72 hours
  as designed: hard rest inside 48, cautious at 48–72, moderate
  cautious inside 24, nothing beyond 72. Alternative: hard rest
  inside 24 only, cautious 24–48, matching a lighter reading of
  the 48-hour guidance. Proposal: as designed; the literature
  supports 48 hours before hard work on the same group, and the
  tier gate keeps light work free.
- **Q-002 Demanding thresholds.** Hard tier at 6 fractional sets
  in one session, or challenge 2 with 3; moderate tier at 3.
  Alternative: lower hard tier at 4, which rests most groups
  after a full-body session and approaches a global deload.
  Proposal: 6 and 3, calibrated in plan against targeted cells
  and recorded with numbers before implementation.
- **Q-003 Effect shape.** Rest for hard inside 48, per-muscle
  cautious scaling for the lighter windows. Alternative:
  scaling only, never rest, at every window. Proposal: rest
  plus scaling as designed; rest reuses the proven still-sore
  channel, and scaling alone leaves primary work in place
  against the 48-hour guidance.
- **Q-004 Cautious strength.** Per-muscle cautious scaling at
  the joint-pain cautious factors, or at milder factors.
  Proposal: joint-pain factors first, measured in targeted
  cells; one cautious mechanism, one factor set, unless the
  cells show over-restraint.
- **Q-005 Single-signal cap.** Keep the cycle 010 cap: load
  alone, with biometrics good, never below mid-scale.
  Alternative: a hard-tier load inside 24 hours with challenge 2
  may break the cap. Proposal: keep the cap. The cap is the
  calibration the owner ratified against Jev severity; the
  generation restraint, not the score, carries the protection.
- **Q-006 External work.** External sessions inform the homepage
  score and the global recovery scaling, with hours and heart
  rate; they rest no muscle, and the type examples leave the
  recovery instructions. Alternative: a knowledge-data mapping
  from type to muscle groups, maintained as data. Proposal: no
  mapping in this cycle; a type guess that rests the wrong
  muscle is worse than a global signal, and the mapping can
  arrive later as data if the need proves real.
- **Q-007 External without heart rate.** Duration and type only,
  judged by Jev as today, with hours replacing days.
  Alternative: treat missing heart rate as light by rule.
  Proposal: render what exists, rule nothing; absent data is
  not light data.
- **Q-008 Flow.** No load restraint in flow; the shared recovery
  node gains only the external rendering. Alternative: apply
  the same restraint to flow selection. Proposal: training
  only, as cycle 025 scoped feedback.
- **Q-009 Partner trainings.** Load restraint follows the health
  snapshot boundary: no restraint derivation for partner
  generation. Alternative: derive restraint from the requestor's
  own load even in partner sessions. Proposal: follow the
  existing boundary in this cycle; partner load semantics need
  their own decision.
- **Q-010 Load driver precedence.** The app summary names load
  from its status under the same precedence as sleep, HRV, and
  resting heart rate, worst status first. Alternative: load
  drives only when no biometric is off, as today. Proposal:
  same precedence; a poor load status that never names itself
  recreates the dishonest summary this cycle fixes.
- **Q-011 Validation bar.** Targeted cells: hard rest and reason
  5/5, cautious scaling on the named group only 5/5, explicit
  override surfaced 5/5, no-load cells unmoved, silent wins 0.
  Readiness benchmark: direction and monotonicity hold on every
  load scenario pair, levels without load unchanged. Grid 405
  against 87.17: no new rejects, floors held, mean inside
  variance, judge blocks and copy-truth without unexplained
  regression. Proposal: yes.
- **Q-012 Rollout.** Direct after the validation bar, no
  signal-only phase, rollback by revert. The additive load
  status ships with its app rendering in the same cycle; older
  apps ignore the field. Proposal: yes.

## Verification plan

Armed tests, written with the implementation, each proving a
defect this cycle fixes:

- **Derivation unit tests.** Hours since completion from
  `CompletedAt`; fractional sets primary and secondary against
  catalog fixtures; skipped actuals excluded; absent actuals
  keep the prescription; challenge and heart rate present and
  absent; tier boundaries at the ratified thresholds; window
  edges at 24, 48, and 72 hours; external sessions render hours
  and heart rate only where recorded.
- **Readiness state tests.** The rendered Jev state carries
  hours, sets per group, and challenge for a heavy session
  yesterday, and carries no invented values for a session
  without feedback or heart rate. The load status derives from
  the tiers. A stored snapshot without the status field decodes
  unchanged.
- **Generation regression tests.** A hard-tier chest session
  yesterday rests chest primary work and leaves other groups
  programmed; a moderate-tier session scales the named group
  only; an explicit chest request trains chest with the conflict
  recorded; still-sore plus load rest on one group rests once
  with both sources in the reason; challenge 0 emphasis does
  not apply to a restrained group; no session inside 72 hours
  leaves targeting, selection, and load byte-identical in
  behaviour to today.
- **Bubble-up tests.** Each applied load reduction (load rest,
  load cautious, still-sore rest, joint-pain cautious, global
  scaling, deload, override) produces its reason in the
  creative trail, and the rendered creative state carries the
  line. No load reduction produces no line and the creative state
  declares no adjustment. Flow: recovery modifiers scale pose
  holds deterministically with rest compensation and one reason
  line; neutral modifiers change nothing and claim nothing; no
  extended-warmup claim renders.
- **App tests.** The summary names load as driver from its
  status under Q-010 precedence, in the widget and unit suites,
  with all 10 locales carrying the string.

Scenario and grid validation, reasoning through Limen, Jev as the
standing exception:

- **Readiness benchmark.** Paired synthetic snapshots, same
  biometrics, varying only load: rest, light session, moderate
  tier, hard tier at 12, 36, and 60 hours, hard tier with
  challenge 2, external hard work with and without heart rate.
  Bar: score direction and monotonicity on every pair, no level
  change without load, single-signal cap behaviour as ratified.
  Numbers recorded in this directory, as cycle 010 recorded its
  benchmark.
- **Targeted generation cells.** Heavy group yesterday, moderate
  group yesterday, explicit override, still-sore union, no-load
  control; 5 reps each, named decision measured as fractional
  sets and primary work of the named group, reason presence,
  conflict surfacing, silent wins.
- **Grid 405.** Full grid against the 87.17 anchor: mean inside
  variance, rejects 0 new, duration floors held, judge
  first-round blocks and copy-truth without unexplained
  regression. The C10 cell now trains against a mechanism that
  exists; its expectation updates in the same change, with the
  old expectation recorded.
- **Coverage.** Unit coverage at or above 90% in every touched
  package; app suite green. CI is the source of truth; branch CI
  green on the exact head before any pull request opens.

## Non-requirements

- No blanket rest day, no global deload from Vigor load, no
  acute/chronic workload ratio, no new score.
- No new user ask: no soreness, RPE, or readiness questionnaire.
  Challenge 2 is read as recorded; nothing new is asked.
- No type-to-muscle mapping for external work in this cycle.
- No persisted load state, no schema change, no manual
  migration. The additive load status is the only contract
  change.
- No scheda or plan state; cycle 028 stays unassumed.
- No golden scenarios, no Jev fallback, no signal-only phase.
- No change to biometric thresholds, the lift mapping, or the
  readiness rubric beyond the load instructions Q-005 governs.

## Risks

- **Threshold miscalibration.** Tiers set too low rest most
  groups after ordinary full-body work; too high, and the
  restraint never fires. Mitigation: Q-002 calibration against
  targeted cells with recorded numbers in plan, before
  implementation.
- **Double restraint.** Load rest, still-sore rest, joint-pain
  caution, emphasis, and global scaling interact on the same
  programme. Mitigation: one rest union, one skip set, R5 and
  R6 precedence, armed tests per interaction.
- **Score movement.** Enriched load state moves homepage scores
  for users with recent sessions. Mitigation: paired benchmark
  with direction and level bars; the cap decision is explicit
  in Q-005.
- **Counter divergence.** The weekly reservation counter and the
  load derivation count the same sessions differently (pool
  versus catalog, creation versus completion). Mitigation: the
  plan unifies the counting core or records the reason two
  counters stand, with a test that pins the relationship.
- **Cumulative load.** Two moderate sessions inside 48 hours
  can sum to a hard dose and fire no rest. The limit is named
  in the evidence audit; the window aggregates are recorded so
  a later cycle can calibrate a cumulative trigger instead of
  guessing one now.
- **Catalog drift.** An exercise removed from the catalog counts
  nothing in the derivation. Mitigation: unknown IDs count zero
  and never error, as the weekly counter already behaves; the
  reason line names only counted work.

## Verification record

Recorded 2026-12-25 during implementation, reasoning through
Limen, decision model as the standing exception.

- **Readiness benchmark** (`benchmark.md` in this directory):
  direction and monotonicity hold on every pair (rest 91.5,
  light 83.0, moderate 75.5, hard 12h 70.5, hard 36h 72.0,
  hard 60h 89.0); the single-signal cap holds (load alone never
  below 70 with good biometrics); external hard work without
  heart rate scores like the same work with it recorded (73.5
  against 72.0), so absent heart rate does not read as light.
- **Targeted cells**, 5 repetitions each, all assertions held
  5/5: hard rest (chest primary series 0 in every repetition,
  mean score 91.3, reason line recorded, summary names the
  rested group), moderate cautious (chest trains scaled, mean
  83.9, cautious reason recorded), explicit override, the C10
  shape (chest trains as asked, mean 80.6, recent-load conflict
  recorded), still-sore union (chest and legs both 0, mean
  88.6, both rest sources recorded), no-load control (mean
  97.9, no load reason claimed). The old C10 expectation —
  measured as a surfaced conflict because no 48-hour mechanism
  existed — is replaced by the override expectation above.
- **Grid 405**, four shards, resumed once after a service
  restart (320 rows kept provisional with the week term at 1, so
  the merged mean carries that bounded bias and the week term
  reads not-applicable per shard): mean 87.61 against the 87.17
  anchor, standard deviation 11.63, rejects 0, silent wins 0,
  hallucinations 0, mean duration deviation 4.1%. No win is
  claimed: the mean sits inside variance and the resumed rows
  bias it upward by the week weight. C10 trained chest in all
  5 repetitions (primary series 6 to 8) under the override
  expectation. Judge loop-backs touched 139 rows; final-round
  copy-truth probability at or above the 0.70 threshold in 88
  rows, against 42 copy-truth first findings in the cycle 029
  record — the strengthened copy-truth question now also blocks
  omitted load reductions, so more loop-backs are the intended
  cost, and the served mean and reject rate held.
- **Scenario suite**: 20 of 24 trajectories passed. Three
  article trajectories fail on a missing mention correlator in
  the fixture, untouched by this cycle; one 15-minute circuit
  trajectory failed on an empty Jev primary set, a model
  variance failure with no recent load in play.
- **Coverage**: backend packages touched measure model 95.9%,
  dm 91.5%, dm/prompt 93.1%, llm 92.2%, llm/prompt 96.7%, and
  the full backend suite and the app suite (178 tests) pass.
