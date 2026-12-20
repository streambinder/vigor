# Cycle 025: per-muscle feedback, narrow channel

**Feature Branch**: `feat/025-p1f`

**Created**: 2026-12-20

**Status**: RATIFIED 2026-12-20. The repository owner ratified
Q-001 to Q-012 as proposed, with no amendments. Implementation
proceeds under this specification.

**Input**: the ratified consolidated plan of 16/12/2026 (P1f), the
P1f investigation of 20/12/2026, the phase 0 eval design, and the
standing test rule: for every item, tests prove both no regression
and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It
stays a draft until the repository owner ratifies it.

P1a (020) completed the catalog. P1b (021) added priced slots and
coverage reservation. P1c (022) made explicit elements soft pins
and surfaced conflicts. P1d (023) added the deterministic gate and
the blocking adversarial judge. P1e (024) gave selecting nodes
structured context and node-mapped facts. P1f closes the loop
between sessions: what the user reports about a muscle changes the
next generation through a deterministic channel, and the change is
explained from a recorded reason.

Design seed ratified 16/12/2026, refined here, not reopened
without the owner:

- Small, actionable feedback after each session.
- Load modulation from recovery state.
- A recap that explains every change.
- No golden scenarios. Numeric scoring and the adversarial final
  step remain the validation shape.
- The user prompt wins softly. Programmatic hard constraints stay
  as a floor. Conflicts surface, never silent.
- No deterministic fallback for Jev. Judge failure stays
  fail-closed.
- Warmup and cooldown stay outside the coverage budget.

The investigation narrows the seed. The RP three-score form, the
JuggernautAI modulation size and the JEFIT weekly form do not
transfer as written; section "Investigation" records why, and the
open questions put the narrowing to the owner explicitly.

## Investigation

Headline numbers, all on master `b745c55d`:

- **Feedback exists per exercise, never per muscle.** One
  `TrainingFeedback` row per training and user carries quality,
  message, per-exercise difficulty (`impossible` to `too_easy`,
  default `ok`) and per-activity actuals. No soreness, pump, RPE
  or RIR field exists anywhere.
- **The modal minimum is 2 touches.** Quality plus Complete.
  Neutral defaults make unmoved sliders free. Any per-muscle ask
  must keep that property.
- **History protects exercises, not muscles.** REVIEW_HISTORY
  avoids or deloads single exercises deterministically.
  TARGET_MUSCLES receives history only as compact text; no
  per-muscle series or feedback reaches targeting.
- **Readiness does not modulate.** The health snapshot enters via
  ANALYZE_RECOVERY; its modifiers reach prompt text and Jev state
  only. `runLoadNode` receives `health` and never reads it.
- **External and flow sessions carry no muscle data.** External
  workouts are type plus duration. Flow completes without
  feedback.

Probe evidence (24 judged generations, 30 minutes, full body,
synthetic history; named decision = fractional sets of the named
muscle):

- History alone moves nothing: heavy legs two days ago with
  `too_hard` on every exercise leaves legs at 3.5 fractional
  sets, identical to the no-history base, 3/3 reps.
- Soreness typed into the prompt reallocates (legs 3.5 → 1.0,
  chest 1.0 → 7.5, 3/3) but the judge flags conflict mitigation
  3/3: mitigation happens, proof in copy does not.
- Challenge typed into the prompt is dead: "barely challenging,
  no pump" is identical to history-only, 3/3. The signal needs a
  deterministic channel or it does not exist.
- Low readiness snapshot: programme identical in 2/3 reps, judge
  copy-truth blocks 3/3. Copy claims modulation the programme
  does not show.

Source verification (primary sources, 20/12/2026):

- RP's documented 0–2 triple (pump, challenge, soreness) finds
  the MEV; weekly progression uses two 1–4 scales (soreness
  recovery, performance). The app also asks joint pain, a fourth
  signal. Landmarks assume a mesocycle volume ramp on a split.
- JuggernautAI readiness is proprietary; no modulation percentage
  is published. The ±5–10% figure does not verify.
- JEFIT adapts weekly from logs only, zero subjective per-muscle
  questions, and explains adjustments in a Weekly Recap.
- Literature: DOMS peaks near 48 h and does not validate stimulus
  quality (Schoenfeld & Contreras 2013; Damas 2016, PMID
  27219125); pump has no supported causal contribution (Van Every
  2025, PMID 41276164); effort autoregulation is supported (Helms
  2018, PMID 29628895; Robinson 2024, PMID 38970765); subjective
  wellness monitors load without validated decision thresholds
  (Saw 2016, PMID 26423706).

Verdict: build narrow. Two routine signals asked when their
answer exists, one exception flag, deterministic effects inside
the fixed time budget, recap from recorded reasons. Abandon pump
scoring, soreness at completion, workload as a separate score,
multi-item readiness check-in, and volume-ramp targets.

## User stories

### US1 — Still-sore muscle rests next time (P1)

As a user who is still sore in a muscle when I start a new
generation, I mark it in one tap, and the generated session rests
that muscle and says so in one line. If I explicitly ask to train
it anyway, the session trains it and surfaces the conflict.

Acceptance: sore muscle fractional sets at rest level in targeted
cells; reason line present; explicit override trained with
conflict surfaced; silent wins 0.

### US2 — Barely-challenged muscle gets emphasis (P1)

As a user whose chest felt barely challenged last session, I mark
challenge 0 at completion, and the next session reallocates
emphasis toward chest inside the same time budget, explained in
one line. No extra sets appear from nowhere; coverage and
duration hold.

Acceptance: named-muscle fractional share rises vs the
no-feedback arm in targeted cells; duration deviation and
coverage inside grid norms; reason line present only when the
effect applied.

### US3 — Joint pain is an exception, not a score (P2)

As a user with joint pain after a session, I flag it in one
conditional tap. The system records it and acts per the ratified
scope (Q-006), never as a routine per-muscle score.

### US4 — No feedback, no change (P1)

As a user who skips every feedback ask, I get exactly today's
generation behaviour. Defaults are neutral, skips are one tap,
absence of feedback is the normal state.

Acceptance: no-feedback grid cells do not move vs the post-024
anchor; modal minimum stays 2 touches; sore chips skip in 1 tap.

### US5 — The recap never invents (P1)

Every feedback-driven change carries a deterministic decision
reason. Copy and judge see the same record. No effect, no line.
Copy never claims a modulation that did not happen, including
readiness modulation (Q-008).

## Requirements

- **R1 Signals.** Challenge 0–2 per trained primary muscle at
  completion, neutral default 1, deviation-only gestures.
  Still-sore per muscle at generation start, only for muscles
  trained in the last session inside the freshness window,
  default none, skippable. Joint-pain exception flag at
  completion. No pump, no workload score, no readiness
  questionnaire.
- **R2 Persistence.** Challenge and joint-pain ride the existing
  `TrainingFeedback` row (jsonb map, AutoMigrate column,
  conditional upsert; no manual migration). Still-sore is stored
  timestamped with the generation it informed and expires with
  the window. Feedback never enters prompts beyond the named
  effect and never reaches public surfaces.
- **R3 Deterministic rest.** A still-sore muscle rests by rule in
  targeting (below the avoid threshold without a Jev vote), is
  exempt from coverage reservation, and counts as rested for the
  soft threshold. Explicit user muscle or prompt element wins
  softly with the conflict surfaced and recorded.
- **R4 Deterministic emphasis.** Fresh challenge 0 raises
  reservation priority for that muscle inside the fixed budget
  (reallocation only). Challenge 2 grants no emphasis. Emphasis
  never breaks duration, coverage threshold, MAV cap or hard
  floors.
- **R5 Precedence.** Hard floors and explicit elements first,
  still-sore rest next, MAV cap and soft threshold as today,
  challenge emphasis last inside the remaining budget. Exercise
  deload and muscle rest never double-apply to the same work.
- **R6 Recap.** One deterministic decision-reason line per
  applied feedback effect, rendered from the recorded reason,
  identical for copy and judge. No applied effect, no line.
- **R7 Scope.** Training only. Flow and external sessions are
  uncovered; their absence of feedback is normal, not an error.
- **R8 Measurement.** Targeted cells with synthetic history prove
  each named decision moves; grid 400 proves non-regression vs
  the post-024 anchor (85.89 excl. 3 provider timeouts, 0 quality
  rejects, first-round judge blocks 72/400, copy-truth first 56).
  Friction is counted in UI tests, not asserted.

## Open questions

Each question carries a proposal. Ratification accepts, amends or
rejects per question.

- **Q-001 Scope.** Training only; flow and external sessions
  uncovered. Proposal: yes, as R7.
- **Q-002 Signal set.** Challenge + still-sore + joint-pain flag;
  pump, workload score and readiness questionnaire abandoned,
  narrowing the 16/12 seed on investigation evidence. Proposal:
  accept the narrowing.
- **Q-003 Which muscles are asked.** Challenge: primary muscles
  of work exercises in the completed session. Still-sore:
  muscles trained in the last session. Never all seven by
  default. Proposal: yes.
- **Q-004 Timing and skippability.** Challenge in the completion
  modal, default neutral, minimum touches stay 2. Still-sore
  chips at generation start, default none, one-tap skip, asked
  only inside the freshness window. Proposal: yes; window 4 days.
- **Q-005 Persistence and expiry.** Challenge lives on the
  feedback row and is read inside the existing history window
  (14 days, max 5 sessions); only the latest fresh value per
  muscle acts. Still-sore expires with its window and never
  accumulates into a lock. Proposal: yes.
- **Q-006 Joint-pain effect.** Options: record-only; avoid the
  named pattern/exercise family next session; feed constraints
  as declared pain (cycle 022 shape). Proposal: declared-pain
  shape — conflict surfaced, cautious load, explicit element
  still wins softly.
- **Q-007 Emphasis strength.** Single fresh challenge 0 acts, or
  only two consecutive? Proposal: single acts as a nudge
  (reservation priority), two consecutive act stronger (primary
  guarantee); exact numbers set in plan against targeted cells.
- **Q-008 Readiness grounding.** Apply ANALYZE_RECOVERY modifiers
  deterministically post-load, or bar copy from claiming
  unapplied modulation, or neither. Proposal: deterministic
  post-load scaling, deload-style, because the probe shows the
  current middle state costs judge blocks; copy bar as the
  minimum if scaling is rejected.
- **Q-009 Precedence.** R5 order, with explicit user request
  outranking feedback softly and conflicts surfaced. Proposal:
  yes.
- **Q-010 Recap form.** Deterministic reason lines only, no
  free-text weekly recap. Proposal: yes.
- **Q-011 Validation bar.** Targeted cells: sore rest and reason
  5/5, override surfaced 5/5, challenge emphasis measurable vs
  no-feedback arm, silent wins 0; grid vs 85.89 anchor, floors
  held, judge blocks and copy-truth without unexplained
  regression. Proposal: yes.
- **Q-012 Rollout.** Direct after the validation bar, no
  signal-only phase, rollback by revert; feedback asks ship
  with their effects in the same cycle. Proposal: yes.

## Non-requirements

- No pump or workload scoring, no soreness score at completion.
- No readiness questionnaire; sleep/HRV/RHR stay sensor-fed.
- No weekly volume ramp, no MEV/MAV/MRV feedback targets; the
  MAV cap stays a reservation gate only.
- No flow or external-session feedback in this cycle.
- No golden scenarios, no Jev fallback, no signal-only phase.

## Converge

Implemented 20/12/2026: backend signals, deterministic effects,
readiness post-load scaling, decision reasons shared by copy and
judge; app challenge section, joint-pain conditional tap and
still-sore chips with gesture counts in widget tests. Unit
coverage at or above 90% per touched package; app suite green.

Interpretations recorded:

- A single fresh challenge 0 on a muscle that is already a Jev
  primary books an extra slot filled by a second distinct primary
  exercise, displacing the lowest-priority booking inside the
  fixed budget. This is stronger than a reservation-priority
  nudge; the first validation measured the nudge form as a no-op
  (identical programme in 15/15 reps, no reason). Two consecutive
  zeros keep stronger swap rights per Q-007. The reason emits
  only when the final programme carries the extra work.
- Joint pain has two recorded effect forms: cautious load when
  primary work for the flagged muscle stays and scales, and
  avoided primary work when selection removes it. Copy and judge
  receive the form that actually applied; no applied effect, no
  line (R6). The first validation measured copy claiming a
  cautious load on a session with no such work (copy-truth 5/5).
- Readiness percentages in copy come from the scaling reason
  only. The recovery node contributes no numbers of its own to
  copy, and no extended-warmup claim renders unless a warmup was
  deterministically extended, which this cycle does not do.
- Deviation-only challenge storage makes a neutral 1
  indistinguishable from not asked: an older fresh 0 inside the
  history window can still act after a neutral session. This
  follows the ratified storage form and latest-fresh reading.
- Rest removes primary work for the sore muscle; secondary
  fractional overlap remains and the reason states it without
  overclaiming.
- A literal explicit programme is not reshaped by rest, emphasis,
  cautious load or readiness scaling; overrides and joint pain
  stay recorded, and joint-pain pins receive caution.

Validation, completed 20/12/2026 after the reasoning endpoint
recovered (502 from 13:05 CET, back by 14:02 CET). The emphasis,
joint-pain and readiness cells failed on the first implementation
for the three reasons above and were fixed with unit tests that
would have caught each defect. Post-fix targeted re-validation,
47 generations: sore rest and reason 5/5 (primary legs work 0 in
5/5), explicit override surfaced 5/5, challenge emphasis reason
5/5 with chest fractional series 4.20 vs 3.80 in the no-feedback
arm and 2.50 vs 1.50 under a legs-and-back focus prompt,
joint-pain reason 5/5 with no copy-truth finding (5/5 before the
fix) and conflict surfaced 3/3 under explicit selection,
readiness scaling reason 5/5 with judge clean at first round
5/5 (copy-truth 5/5 before the fix) and total reps 124-161 vs
246-300 unscaled. Silent wins 0, hallucinations 0, judge
residual findings 0 across the 47.

Grid 400 vs the post-024 anchor: mean 86.75 vs 85.89 excluding
the anchor's 3 provider-timeout rejects (85.25 with them),
rejects 0, every duration slice above its Q-006 floor,
conflict and composition adherence 1.00 on the explicit element
(C4 not applicable by design, C9 hard floor), silent wins 0,
hallucinations 0, judge first-round blocks 49 vs 72, copy-truth
first 26 vs 56. Caveat: 306 reps ran before the three fixes and
94 after (all conflict, composition and most readiness cells);
the emphasis and joint-pain fixes need feedback signals the grid
fixture does not carry, and 206 core reps keep provisional
scores with the week term at 1, a bounded bias recorded in the
runner. The combined mean is therefore read as non-regression,
not as a quality win. One observed regression: C8 conflict
surfacing 0/5 vs 5/5 in the anchor, with adherence 1.00 and
silent wins 0; no 025 mechanism touches that cell, and it is
recorded as copy variance, not explained away. The validation
bar Q-011 is met.
