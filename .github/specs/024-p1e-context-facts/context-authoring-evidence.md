# Context authoring evidence — cycle 024

Authoring mode: LLM-only, per ratified Q-003 amendment. No human review.
Every factual context claim below is backed by a retained fact ID, a DOI in
the fact record, or an explicit product rule. Unsupported claims were
rejected or left as product rules; no citation was borrowed from a nearby
claim. `avoid_when` entries are trade-offs, never hard bans.

## Source-checked fact additions and completions

- Singer 2024 (10.3389/fspor.2024.1429789): small hypertrophy benefit for
  rest above 60 seconds; no appreciable difference beyond about 90 seconds.
  Credible intervals cross zero; mostly untrained participants. Written as
  a bounded claim, not a rest ceiling for strength.
- Androulakis-Korakakis 2020 (10.1007/s40279-019-01236-0): one set of
  6-12 repetitions at about 70-85 percent of 1RM, two to three times
  weekly, raised squat and bench strength in resistance-trained men.
  Deadlift, trained women and highly trained athletes remain unclear.
- Nunes 2021 (10.1080/17461391.2020.1733672): strength gains largest in
  exercises performed first; exercise order did not change hypertrophy.
- Remmert 2026 (PMID 43155272): detectable-benefit point near 11
  fractional sets per muscle per session for hypertrophy and about 2
  direct sets for strength. Written as a detectability point, not a
  proven ceiling, per the authors' caution.
- Pelland completion: fractional counting (indirect sets count 0.5),
  about 4 fractional weekly sets as smallest detectable hypertrophy dose,
  marginal costs about 6, 8.5 and 11 added sets across rising volume
  bands. Completed in place; no second Pelland fact added.
- Zhang completion: same-biomechanics superset pairing loses volume load;
  agonist-antagonist pairing gains completed repetitions. Completed in
  place and mirrored in supersets context.
- Simic correction: retained static-stretching content matches Simic 2013
  (smallest negative acute effects at 45 seconds or less); reference
  corrected to 10.1111/j.1600-0838.2012.01444.x.
- Fradkin duplicate merged into one warm-up fact. No Rosa or Fradkin
  duplicate added.

## Per-element record

### methodologies

- `strength` — evidence: rest-three-minutes-compound-strength, load-range-hypertrophy-vs-strength. Correction: Removed longer-rest evidence claim from description; rest bands stay as recipe. Rejected: strength as default for every goal.
- `supersets` — evidence: superset-pairing-subgroup-effects, supersets-attenuate-maximal-strength. Correction: Removed 30-40 percent time claim and same-muscle degradation claim from description; pairing rule now in context with Zhang subgroup evidence. Rejected: supersets equal traditional sets for maximal strength.
- `circuit` — evidence: time-efficient-training-structure, product_rule: circuit keeps medium intensity, below HIIT effort. Correction: Removed HIIT-distinction claim from description; intensity recipe retained. Rejected: circuit equals HIIT at lower load.
- `emom` — evidence: emom-vs-rounds-for-time-load, product_rule: work capped near forty seconds per minute. Correction: Description unchanged: all execution recipe. Rejected: EMOM as maximal-strength method.
- `amrap` — evidence: emom-vs-rounds-for-time-load, product_rule: rounds calibrated near sixty to ninety seconds. Correction: Removed self-paced intensity claim from description. Rejected: AMRAP dose precision comparable to prescribed sets.
- `hiit` — evidence: hiit-vo2max-gain, interval-training-time-efficiency-vo2max. Correction: Removed circuit-distinction and recovery-rationale claims from description. Rejected: HIIT suitable under poor recovery.
- `for_time` — evidence: emom-vs-rounds-for-time-load, product_rule: prescribed work completed as fast as possible. Correction: Removed competition-style intensity claim from description. Rejected: for-time preserves technique under fatigue.
- `endurance` — evidence: endurance-intensity-distribution-80-20, concurrent-training-hypertrophy-strength. Correction: Removed aerobic-base purpose and avoid-strength claim from description. Rejected: endurance work replaces resistance training.
- `mobility` — evidence: weekly-stretching-volume-rom, static-stretching-dose-cap, resistance-training-improves-rom. Correction: Removed stretch-intensity and loaded-stretching claims from description. Rejected: passive stretching builds hypertrophy.

### goals

- `hypertrophy` — evidence: weekly-volume-dose-response-fractional, proximity-to-failure-hypertrophy. Correction: Removed rep-range generality and progressive-overload claim from description; load recipe retained. Rejected: hypertrophy needs one narrow rep range.
- `fat loss` — evidence: interval-training-time-efficiency-vo2max, product_rule: resistance work retained to protect muscle. Correction: Removed favour-circuits and caloric-burn claims from description. Rejected: spot reduction or metabolic-finsher fat claims.
- `toning` — evidence: acsm-muscular-endurance-loading, product_rule: toning is endurance and definition, not spot reduction. Correction: Removed endurance-definition and mind-muscle claims from description. Rejected: toning as distinct physiological adaptation.
- `posture` — evidence: core-anti-movement-training, shoulder-prevention-programme-elements. Correction: Removed imbalance-diagnosis and alignment claims from description. Rejected: posture correction as medical treatment claim.
- `rehabilitation` — evidence: achilles-pain-monitoring-loading, patellar-isometric-pain-relief. Correction: Kept aggravation constraint in description as execution rule; context avoid_when worded as trade-off. Rejected: pain-free requirement as absolute for all tendon loading.
- `wellness` — evidence: positive-affect-predicts-adherence, product_rule: accessible exercises with low injury risk. Correction: Removed sustainability, stress and variety-engagement claims from description. Rejected: wellness as clinical mental-health treatment.
- `flexibility` — evidence: weekly-stretching-volume-rom, long-static-holds-flexibility-tradeoff. Correction: Description kept as dose recipe; trade-offs moved to context. Rejected: long holds before maximal efforts.
- `sports` — evidence: strength-specificity-transfer, plyometric-jump-performance. Correction: Removed power-purpose claim from description; plyometric recipe retained. Rejected: generic sport transfer without specific patterns.

### types

- `free_weights` — evidence: free-weights-vs-machines. Correction: No description existed; context authored from modality synthesis. Rejected: free weights superior for hypertrophy.
- `machines_cables` — evidence: free-weights-vs-machines, single-joint-vs-multi-joint-hypertrophy. Correction: No description existed; context authored from modality synthesis. Rejected: machines inferior for muscle growth.
- `bodyweight` — evidence: daily-bodyweight-eccentric-minimum, product_rule: progress by leverage, range, tempo. Correction: Context from minimum-dose bodyweight trial plus progression product rule. Rejected: bodyweight equals loaded training at all levels.
- `bands` — evidence: elastic-bands-strength-gains, accommodating-resistance-strength-power. Correction: Context from elastic-resistance synthesis. Rejected: band load quantification equals free weights.
- `special` — evidence: suspension-training-core-activation, kettlebell-evidence-quality. Correction: Context marks weak kettlebell evidence; suspension claim bounded to activation. Rejected: special tools as proven superior methods.

### flags

- `plyometric` — evidence: plyometric-jump-performance, neuromuscular-training-acl-risk. Correction: Context bounded to jump outcome actually supported. Rejected: plyometrics improve every jump variant equally.
- `ballistic` — evidence: product_rule: throws and jumps with full acceleration intent. Correction: No direct fact retained; product rule only, no borrowed citation. Rejected: ballistic superiority claim without source.
- `isometric` — evidence: isometric-angle-specificity, patellar-isometric-pain-relief, isometric-training-blood-pressure. Correction: Context separates angle, tendon-pain and blood-pressure claims. Rejected: isometric gains transfer across all angles.
- `eccentric_emphasis` — evidence: nordic-hamstring-injury-prevention, eccentric-vs-concentric-hypertrophy. Correction: Context separates prevention claim from hypertrophy equivalence. Rejected: eccentric-only work superior for hypertrophy.
- `olympic_weightlifting` — evidence: product_rule: technical lifts need coaching and fresh state. Correction: No direct fact retained; product rule only. Rejected: Olympic lifts suitable without technique coaching.
- `bfr` — evidence: bfr-low-load-strength-size, bfr-rehabilitation-strength. Correction: Context requires screening and setup; no default use. Rejected: BFR as unrestricted substitute for loading.
- `variable_resistance` — evidence: accommodating-resistance-strength-power. Correction: Context from accommodating-resistance synthesis. Rejected: bands or chains help every exercise equally.
- `unstable_surface` — evidence: unstable-surface-no-advantage, balance-training-ankle-sprain. Correction: Context states null advantage for healthy adults. Rejected: unstable surfaces improve strength or balance generally.
- `unilateral` — evidence: unilateral-training-reduces-asymmetry. Correction: Context bounded to asymmetry reduction. Rejected: unilateral work replaces bilateral maximal loading.

### muscles

- `chest` — evidence: weekly-volume-dose-response-fractional, product_rule: count indirect triceps sets fractionally. Correction: Fractional triceps counting stated as product application of Pelland model. Rejected: chest isolation required for growth.
- `back` — evidence: lat-pulldown-grip-width, weekly-volume-dose-response-fractional. Correction: Grip claim bounded to lat pull-down evidence. Rejected: wide grip required for lat activation.
- `shoulders` — evidence: shoulder-prevention-programme-elements, product_rule: balance pressing with external-rotation work. Correction: Prevention elements from handball cohort, population limit retained in fact. Rejected: overhead pressing alone balances shoulder health.
- `arms` — evidence: single-joint-vs-multi-joint-hypertrophy, weekly-volume-dose-response-fractional. Correction: Direct work framed as finisher; indirect sets counted fractionally. Rejected: arms need isolation because compounds miss them.
- `core` — evidence: core-anti-movement-training. Correction: Anti-movement emphasis from core-training review. Rejected: core training as maximal-strength work.
- `glutes` — evidence: hip-thrust-vs-squat-glute-growth. Correction: Hip thrust versus squat bounded to nine-week MRI trial. Rejected: hip thrust superior for glute growth.
- `legs` — evidence: standing-calf-raise-gastrocnemius, seated-leg-curl-hamstrings. Correction: Variant claims from within-person calf and leg-curl trials. Rejected: foot placement steers quadriceps activation.

## Rejected claim classes

- Nutrition and supplement advice in any area, including recovery and
  physiology records.
- Recovery modalities the product does not prescribe (cold water,
  massage, compression, contrast therapy, foam-rolling protocols).
- Test protocols the product does not run (jump, grip, velocity,
  body-composition and return-to-sport batteries).
- Sport-specific transfer claims with no represented selection decision.
- Mechanism-only physiology without a decision threshold.
