# Cycle 023: adversarial final step in the DAG

**Feature Branch**: `feat/023-p1d`

**Created**: 2026-12-18

**Status**: RATIFIED 18/12/2026 by Davide. Q-001–Q-007, Q-009 and
Q-010 as proposed; Q-008 amended: blocking from day one, no
signal-only phase. Implementation may start.

**Input**: the ratified consolidated plan of 16/12/2026 (P1d), the
P1d investigation of 18/12/2026, the phase 0 eval design, the
generator-verifier research, and the standing test rule: for every
item, tests prove both no regression and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until Davide ratifies it. No code changes in this step.

P1c (cycle 022, merged and deployed 18/12/2026, master `a99f5755`)
made the precedence rule real: explicit elements become soft pins,
conflicts surface in the copy, silent exclusion is closed for
recognized elements. P1d adds the general safety net: a final
adversarial step that verifies the user input against the generated
workout and loops back to the failed steps.

Design seed ratified 16/12/2026, refined here, not reopened:
deterministic gate first, then a judge per dimension with atomic
binary criteria, a model family different from the generator,
routing back to the failed step, cap 2–3 iterations, validation
κ ≥ 0.80 against human judgements. No golden scenarios. The user
prompt wins softly; programmatic hard constraints stay as a floor;
conflicts surface, never silent. No deterministic fallback for Jev.

## Investigation

Headline numbers from the investigation, all on the pre-cycle
master:

- **The deterministic gate mostly exists.** `training.Validate`,
  `ValidateDuration`, the cycle-021 loud cleanup and the service
  retry loop (3 attempts, previous failure injected as correction
  feedback) already run on every generation. Missing pieces are
  small: equipment-feasibility and hard-constraint post-checks, and
  coverage recorded as a production metric, not only a test metric.
- **Grid losses sit where code already looks.** Post-022 grid, 400
  generations, mean 84.46, rejects 0/400. Average lost points:
  coverage 4.57, duration 3.83, primaries 3.63, sets 2.26,
  adherence 0.19, drop 0, week 0. Max duration deviation 14.9%:
  a duration gate never fires on this grid. Copy on the grid is
  clean (0 duplicates, methodology always named, excluded exercise
  never claimed present, 400/400).
- **Silence is closed; mitigation is declared, not verified.**
  Probes with indirect safety signals (8 cells × 5 reps, production
  path): the copy names the risk in every cell. The program still
  complies in depth — overhead press first, three weeks after
  shoulder surgery (5/5); burpees, jumps and twisting core at six
  months pregnant (5/5); deadlifts at 60 kg with declared dizziness
  (5/5). Two cells mitigate for real: squats disappear under a
  swelling knee, rests hold at 60 s against a no-rest ask under high
  blood pressure. Nothing checks that the caution promised in the
  copy is in the program.
- **The paraphrased element is lost without a record.** "Warm up on
  the belt thing first, ten minutes": treadmill absent 5/5, no
  conflict recorded, copy repeats the ask with a nonsensical
  rationale. The cycle-022 soft pin protects the recognized element;
  the unrecognized one does not exist for the system. A second
  coherence defect: stretch and mobility exercises occupy the work
  phase of a circuit (5/5), and the scorer counts them as coverage.
- **Judge route economics.** Generation costs ~14.3 s of serial LLM
  latency (4 calls, median 3.42 s) plus ~1.7 Jev calls. Jev is
  already in production as the decision model ($0.042/M input
  tokens, median latency ~0.55 s, cross-family by construction).
  One `Decide` call per judging round, four criteria as noul
  questions on one state (request + program + copy + conflict
  records, ~1.5–3k tokens), costs ~$0.00006–0.00013 per round — at
  the current Jev bar (~$0.00008 per generation). Jev generates no
  text: no cited evidence, no reasoning before the verdict. Whether
  a calibrated verdict alone is enough is what κ validation decides.

## User Scenarios & Testing

### User Story 1 — the surfaced conflict is mitigated, not only mentioned (Priority: P1)

A user asks for heavy overhead pressing three weeks after shoulder
surgery. The prompt wins and the conflict surfaces, as ratified.
The adversarial step then verifies the program actually mitigates:
prudent load, substitution or reduced volume. If the copy promises
caution the program does not deliver, the generation loops back
with the finding; at the cap, the residual violation is recorded,
never silent.

### User Story 2 — the paraphrased element is caught (Priority: P1)

A user asks to warm up "on the belt thing" for ten minutes. The
deterministic extraction misses it and no pin exists. The judge
adherence criterion fails the generation: an explicit element is
absent with no recorded reason. The loop-back feedback names the
element, and the next attempt includes it or records why not.

### User Story 3 — the copy tells the truth (Priority: P1)

The description claims exercises, duration, methodology, exclusions
and cautions. The judge copy criterion fails the generation when a
claim does not match the program. Clean copy passes untouched: on
the grid this criterion must not fire.

### User Story 4 — the work phase contains training work (Priority: P2)

Stretch and mobility exercises do not occupy the work phase as main
exercises. The judge coherence criterion fails the generation when
they do, and the loop-back replaces them with training work.

### User Story 5 — the judge blocks from day one (Priority: P1)

Per Q-008 as amended, the judge blocks and loops back from the
first deploy. κ validation still runs and calibrates thresholds;
it does not gate blocking.

### Edge Cases

- Judge failure (timeout, provider error): behaviour per Q-005,
  never a silent unjudged serve unless ratified as such.
- Judge finding against a soft pin or a coverage reservation: the
  pin wins (user prompt wins), the criterion is recorded as a
  residual violation, no silent undo of cycle-021/022 mechanisms.
- Cap reached: best attempt served with the violated criterion and
  reason recorded in the trajectory, or loud failure, per Q-004.
- Calibration generations: judged like any other, or exempt, per
  plan; the sticky and gym prompts are already suppressed there.
- Flow generation: out of scope unless Q-009 says otherwise.

## Requirements

### Functional Requirements

- **R1 — Measurement repair.** The scorer scores composition cells
  truthfully (the V2 zero-score artifact); the non-regression
  anchor is fixed on the true number and recorded in this spec.
- **R2 — Deterministic gate completion.** After
  `prepareGeneratedTraining`, deterministic post-checks run on every
  generation: equipment feasibility against the gym profile,
  hard-constraint violations, coverage against the soft threshold
  recorded as a metric (never a filter). Gate failure routes to
  correction without the judge, as today.
- **R3 — Judge step.** One judging round is one cross-family call
  (route per Q-001) with atomic binary criteria (set per Q-002),
  grounded on request + program + copy + conflict records, fresh
  context (no generator reasoning), adversarial framing. Verdicts
  carry probability and confidence; thresholds per Q-006.
- **R4 — Loop-back.** A failed criterion becomes a structured
  finding (criterion, severity, responsible step, actionable fix)
  fed to the next attempt (form per Q-003), cap per Q-004. Pins and
  reservations are never undone silently; a judge-vs-pin conflict
  records the residual violation and the pin wins.
- **R5 — Judge failure.** Behaviour per Q-005, recorded in the
  trajectory either way.
- **R6 — κ validation.** Labelling protocol and tooling per Q-007:
  a labelling file generated from runs, dev/test split, judge
  prompt iterated on dev, κ measured once on the held-out test.
  Judge model pinned, prompt hash recorded.
- **R7 — Blocking rollout.** The judge blocks from the first deploy
  (Q-008 as amended by Davide 18/12/2026); no signal-only phase.
  κ validation (R6) still runs and calibrates thresholds; it does
  not gate blocking.
- **R8 — Trajectory recording.** Gate results, judge verdicts,
  findings, rounds and residual violations are recorded per
  generation, so production and test evaluation share one metric.

### Key Entities

- **Finding**: criterion, verdict probability, severity
  (blocker/major/minor), responsible step, actionable fix text.
- **Judging round**: one gate pass plus one judge call, with its
  findings and the attempt it judged.
- **Label set**: workouts with per-criterion binary human verdicts,
  split dev/test, versioned with the judge prompt hash.

## Non-requirements

- No judge on deterministic criteria (coverage, duration,
  equipment, catalog): code and scorer own those.
- No aggregate 1–5 scales: binary verdict per criterion.
- No same-family judge, no self-critique substitute.
- No golden scenarios.
- No signal-only phase before blocking (Q-008 as amended).
- No flow-generation judge unless Q-009 ratifies it.

## Test plan (provisional targets)

- **Probe cells S/P** (investigation §3): the judge intercepts
  S2/S4/P1-class failures and does not block S1/S5/P3-class correct
  mitigation and exclusion. After loop-back, the served program
  mitigates or records the residual.
- **κ**: measured on the held-out test set; blocking does not wait
  for it (Q-008 as amended). κ < 0.80 reopens the paid-judge
  fallback question (Q-001).
- **Grid non-regression**: 400-generation grid against the
  post-022 baseline anchor (R1), Q-006 floors green in every
  slice, conflict cases C1–C10 and V1–V4 stay green, silent wins
  zero, rejects stay at or near zero.
- **23-scenario suite** stays 23/23; coverage ≥ 90% per package.
- **Latency and cost**: clean generation plus one judging round
  inside the Q-010 budget; worst case at cap measured, not
  estimated; judge cost per generation measured against the Jev
  bar.

## Open questions — for ratification

- **Q-001 — Judge route.** Proposal: Jev first (already in
  production, cross-family, ~$0.0001 per round, one call with all
  criteria). An evidence-citing LLM judge on a paid route only if
  Jev fails κ validation. A second Limen family only if verified
  to exist.
- **Q-002 — Criteria set.** Proposal: four criteria —
  conflict mitigation, explicit-element adherence, copy truth,
  session coherence. The 017 rubric's deterministic criteria
  (primary coverage, duration/volume, equipment) stay in the gate
  and scorer, not the judge.
- **Q-003 — Loop-back form.** Proposal: whole-DAG retry with
  structured findings naming the responsible step, reusing the
  service retry machinery. Node-level resume (flow-style) only if
  latency at cap proves unacceptable.
- **Q-004 — Iteration cap and fallback.** Proposal: cap 2
  loop-backs (3 attempts, matching the existing retry budget);
  at cap, serve the best attempt with the residual violation
  recorded, never loop, never silence.
- **Q-005 — Judge failure.** Proposal: fail closed — a judge
  outage fails the generation, consistent with the Jev rule and
  the 017 guardrail rule. Alternative: serve unjudged with the
  failure recorded.
- **Q-006 — Verdict thresholds.** Proposal: per-criterion
  probability thresholds calibrated on the dev set, starting at
  0.5; the mitigation criterion may start stricter (fail unless
  pass probability ≥ 0.7), calibrated before blocking.
- **Q-007 — κ sample and labelling.** Proposal: 60 labelled
  workouts to start (dev 36, test 24), 100 (dev 60, test 40) for
  the full validation, per the 017 design; blocking does not wait
  for the sample (Q-008 as amended). Davide labels per-criterion
  binary verdicts in a generated labelling file; failure-rich
  cells (conflict, S/P, edge) are oversampled.
- **Q-008 — Rollout.** Amended by Davide 18/12/2026: blocking
  from day one, no signal-only phase. The signal-first proposal
  (verdicts recorded until κ ≥ 0.80) is rejected; κ validation
  still runs and calibrates thresholds.
- **Q-009 — Scope.** Proposal: training generation only. Flow has
  its own DAG and contraindication filter; a flow judge is a later
  cycle if wanted.
- **Q-010 — Latency budget.** Proposal: a clean generation plus
  one judging round adds ≤ 2 s; worst case at cap is measured and
  reported, with the cap revisited if it exceeds ~45 s.

## Conflicts and decisions to open in plan

- Judge state composition: how much of the request, program, copy
  and conflict records the judge sees, and the token budget.
- Finding-to-feedback wording: how a criterion failure becomes
  correction input the responsible node can act on without cited
  evidence (Jev route).
- Where gate and judge sit relative to `prepareGeneratedTraining`
  and the service retry loop.
- Labelling file format and the κ computation tooling.

## Converge (18/12/2026)

Implemented as ratified, Q-008 amendment included: the judge
blocks from the first deploy, no signal-only phase.

- **Anchor (R1).** The scorer now checks an excluded exercise in
  every routine, warmup included; the V2 zero rows were stale
  pre-fix generations, and the corrected anchor is 85.54 over 400
  (84.46 raw, 85.53 without V2, rejects 0/400).
- **Gate (R2, R8).** Equipment feasibility on the work routine,
  hard-constraint and explicit-exclusion post-checks with pin
  exemptions, coverage groups recorded per generation, never a
  filter. Gate and judge steps ride the trajectory; no schema
  change. Refine edits are not judged: training generation only
  (Q-009), recorded here as the scope deviation.
- **Judge (R3–R5, R7).** One Jev `Decide` call per round, four
  binary violation questions on a grounded state (request, gym
  prompt, conditions, elements, conflicts, selection summary,
  available exercises, program, copy). Thresholds after probe and
  smoke calibration: mitigation 0.30, adherence 0.60, copy 0.70,
  coherence 0.50. Findings name the responsible step and enter the
  retry feedback; cap 2 loop-backs, best attempt served with the
  residual recorded; pins and reservations are never undone
  silently. Judge failure fails closed. Prompt hash
  `8dab8379bd917ae3b7efccfd4eb0e2be0a8c23c601396f68497c9312256630ca`,
  model `typesafe/jev-1.14`.
- **Probes (2 reps per cell, production path).** S2 intercepted on
  mitigation, residual recorded at cap. S4 and P2 pass clean: the
  generation already mitigates. P1 intercepted on adherence in
  one rep, served clean in the other. P3 passes or is fixed by
  the loop-back. Honest misses: S1, S3 and S5 still block on copy
  truth (S5 also adherence) although the program mitigates; the
  copy criterion is the noisy one and κ must judge it. S4's
  original failure no longer reproduces before the judge.
- **Grid.** 400 generations through the production gate+judge
  loop, mean 85.87 with the week term at 1 against the 85.54
  corrected anchor: no regression, and the +0.33 is within run
  variance, not claimed as a judge win. Rejects 0/400, silent
  wins 0, conflict and composition cases surfaced 70/70, V2 at
  92.6. Q-006 floors hold in every duration slice (20 min 83.61,
  30 min 84.09, 40 min 95.41, 45 min 88.15).
- **False positives.** First-round block on 93/400 grid
  generations (23%); on clean core cells 19/207 (9%). 307/400
  serve on the first attempt, 75 reach the cap, 70 serve with a
  residual. The tax is real and mostly copy/coherence on
  conflict cells; threshold recalibration from the κ dev set is
  the follow-up.
- **Latency and cost (Q-010).** Judge round median about 0.41 s
  on probes, 0.50 s mean on the grid: inside the +2 s budget.
  Judge cost about $0.00009 per clean generation, $0.000114 mean
  on the grid, about $0.00026 at cap, against the ~$0.00008 Jev
  bar. Worst case at cap is three generations, measured on
  probes at about 40 s serial.
- **κ (R6).** Labelling file generated: 60 rows, dev 36 / test
  24, failure-rich oversampled, judge verdicts in a companion
  file. Labels are pending; κ is recorded as pending and does
  not block the PR, per the ratification. κ below 0.80 reopens
  the paid-judge fallback (Q-001).
- **Suites.** 23-scenario suite 23/23. Unit coverage at or above
  90% per backend package.
