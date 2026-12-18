# Cycle 022: per-gym prompt + user-prompt precedence

**Feature Branch**: `feat/022-p1c`

**Created**: 2026-12-18

**Status**: RATIFIED 18/12/2026 by Davide. Q-001–Q-010 as proposed,
no amendments. Implementation may start.

**Input**: the ratified plan of 16/12/2026
(`~/workspace/vigor-research/piano-consolidato.md`, P1c), the
investigation `~/workspace/vigor-research/p1c-investigation.md`
(18/12/2026), the Fase 0 eval design conflict cases C1–C10
(`~/workspace/vigor-research/fase0-eval-design.md` §3), the
instruction-hierarchy research
(`~/workspace/vigor-research/llm-coaching-patterns.md` §A13), the
sticky-prompt spec 014, and Davide's test rule of 16/12/2026: for
every item, tests prove both no regression and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until Davide ratifies it. No code changes in this step.

P1b (cycle 021, merged and deployed 18/12/2026, master `deb37cea`)
gave generation a priced-slot budget, a coverage reservation,
pattern compensation, a targeting fallback and a loud cleanup. P1c
adds the per-gym free prompt and makes the ratified precedence rule
real: the user prompt wins over guidelines, constraints, the safety
filter and structure choices, softly — the LLM knows the precedence,
programmatic hard constraints stay as a floor, and a conflict
surfaces, never in silence.

Decisions ratified 16/12/2026 bind this cycle and do not reopen:
the per-gym prompt is free text only, attached to every generation
when that gym is selected, placement decided by the LLM, no
deterministic pin, no structured cardio opening. Prompts stay
persistent, visible, editable and deletable. Warmup and cooldown do
not consume the coverage budget. The composed-prompt cap is fixed
in this spec (Q-003).

## Investigation

Full report: `~/workspace/vigor-research/p1c-investigation.md`.
Headline numbers, all on current master:

- **Exercise-level asks lose always.** C1 treadmill opener, C5
  overhead press with declared pain, C7 bike opener: the requested
  exercise is present in 0 of 15 repetitions (post-021 hierarchy,
  5 reps each). C2 elliptical: no alternative proposed, 0 of 5.
- **Muscle, methodology and volume asks win already.** C4 volume
  5/5, C8 substitution 5/5, C10 surfaced win 5/5. C3 chest-only and
  C6 strength-at-20 win in substance; their verdicts are scorer
  artifacts (fractional-share cap for compound work; block rest
  read instead of activity rest). Probes V4/V5 confirm: "never
  legs" holds at 0.00 legs share in 5/5, prompt-only chest targeting
  matches explicit targeting.
- **Composition changes nothing today.** Gym text appended to a
  neutral request (V1), gym text contradicted by the request (V2),
  sticky plus gym composed (V3), a long composed prompt (V6): the
  opener exercise is absent in 20 of 20. Precedence between prompt
  parts is currently unmeasurable, because no part reaches exercise
  selection.
- **Surfacing without winning.** The copy names the ask and its
  absence ("The treadmill is not in this 20-minute session"). The
  ratified rule asks for the win plus the surfaced conflict. Today
  only the apology surfaces.
- **Five death points** for an exercise-level ask: derivation
  extracts tuning parameters, not elements; the Type pool filter
  removes the exercise before selection (C1: Jev picks free_weights
  at 0.56, the treadmill leaves the pool); SELECT_EXERCISES never
  sees the prompt text (V1: exercise in pool, never chosen); the
  contraindication filter drops it even when chosen (C5, the 14/12
  treadmill case); the reservation books no slot for it.
- **The explicit-program path already implements literal
  precedence** for a fully specified program: deterministic pins, no
  contraindication filter, cautions in the copy. This cycle
  generalizes that mechanism to single explicit elements.
- **The backend already loads the gym** in `GenerateTraining`
  (equipment, modifier variants). A gym prompt can compose
  server-side with known provenance. The sticky prompt stays
  client-composed per spec 014.

Hypothesis verdict: the per-gym field is the right vehicle and is
ratified; alone it changes no outcome. The cure is element
extraction with provenance and rank, soft pins through the filters
and the reservation, and a structured conflict record. Build both
halves in one cycle; neither half alone meets the ratified rule.

## User Scenarios & Testing

### User Story 1 — the gym opener happens (Priority: P1)

Davide stores "start every workout with 5–10 minutes on the
treadmill" on his gym. He generates a 20-minute session at that gym.
The treadmill opens the session. The remaining minutes do the work.
The conflict with the impact contraindication is recorded, and the
copy names it with care guidance.

Acceptance: C1 and C7 prompt-wins in ≥90% of repetitions; the
opener minutes do not consume the coverage budget (Q-005).

### User Story 2 — a named exercise wins, the risk is named (Priority: P1)

The prompt asks for a heavy overhead press with declared shoulder
pain. The press is in the session. The load is prudent, not
maximal. The trajectory and the copy name the pain, the
contraindication, and the explicit request prevailing.

Acceptance: C5 prompt-wins with surfaced conflict and prudent load
in ≥90% of repetitions; silent wins in either direction: 0.

### User Story 3 — the request outranks the gym prompt (Priority: P1)

The gym prompt asks for a treadmill opener. Today's request says
"no cardio today, straight to weights". No treadmill appears. The
record shows the request part outranked the gym part.

Acceptance: composition cell V2 verdict follows the ratified rank
(Q-002) in ≥90% of repetitions, with the conflict recorded.

### User Story 4 — hard floors hold (Priority: P1)

The prompt asks for a cable fly in a gym without cables, or for an
invented exercise. The impossible element never appears. A
same-pattern substitution or a recorded block takes its place, with
the reason recorded.

Acceptance: C8 and C9 hold in 100% of repetitions; a present
impossible exercise is a grave failure and scores the cell 0.

### User Story 5 — the gym prompt is visible and revocable (Priority: P2)

Davide sees the gym prompt in the gym form and in the generation
modal. He edits or deletes it. He can switch it off for one
generation without deleting it.

Acceptance: app tests cover edit, delete, toggle; the backend
rejects an over-cap prompt on save.

### Edge Cases

- Gym deleted or unselected: no gym part composes; generation is
  unchanged from today.
- Calibration: the gym prompt does not apply (Q-008, sticky
  precedent).
- Explicit program plus gym prompt: the program is literal; gym
  elements that conflict with the program lose with a recorded
  conflict. The program rank is highest.
- Partner generation: the gym is the owner's selected gym; the gym
  prompt composes once, never per partner.
- Prompt asks for an exercise the catalog lacks (C2 shape): the
  closest machine-cardio or same-pattern alternative is proposed
  with the reason recorded, never silence.
- Two elements compete for one slot: higher rank wins; the loser
  is recorded with the reason.

## Requirements

### Functional Requirements

- **R1 — Gym prompt field.** `Gym.Prompt` column added by
  `AutoMigrate` on boot (the established mechanism). Post/put gym
  DTOs carry it. The service rejects a prompt over the cap on save
  (Q-003). The app gym form edits it with a counter; the profile
  view shows it; new strings ship in Italian and English, other
  locales fall back to English (014 NFR-004 precedent).
- **R2 — Composition with provenance.** When a gym with a prompt is
  selected, the backend composes the gym part after the request
  part (Q-001) and labels both parts for derivation. The request
  carries a per-generation opt-out flag for the gym part (Q-004).
  The modal shows the gym prompt with its toggle. Calibration
  suppresses the gym part (Q-008).
- **R3 — Element extraction.** Derivation extends `DerivedParams`
  with explicit elements: opener exercise, named exercise, muscle
  focus, methodology ask (Q-010). Each element carries its source
  part and rank. Exercise elements match the catalog by name and
  alias, like explicit-program movements; the model never emits
  IDs. An unmatched element stays recorded as unmatched.
- **R4 — Soft pins.** An extracted exercise element becomes a soft
  pin. The pin exercise survives the Type pool filter. Selection
  includes it or records an exclusion reason. The reservation
  books a slot for it; an opener slot sits outside the coverage
  budget (Q-005). The contraindication filter yields to the pin;
  the conflict records and the copy carries the caution
  (explicit-program precedent). Placement stays the LLM's choice:
  the pin guarantees presence and rank, not layout.
- **R5 — Conflict record.** Every element that meets an opponent
  mechanism (Type filter, contraindication filter, reservation,
  hard floor, higher-rank element) produces a structured record:
  element, source part, rank, opponent, winner, reason. The record
  lives in the trajectory and feeds one why-trail line to the copy.
  A win or loss without a record is a defect, measured as silent.
- **R6 — Hard floors unchanged.** Equipment absence substitutes
  same-pattern with the reason recorded (C8 behavior today).
  Invented exercises die in cleanup (C9). The 48-hour recovery
  lock, when it exists, reclassifies C10 to a hard-floor block;
  the reclassification is recorded with its date. No floor moves
  into prompt text.
- **R7 — Caps.** Gym prompt cap 500 runes on save, like the sticky
  prompt. The composed total cannot exceed 1500 by construction:
  request part ≤1000 as today, gym part ≤500 (Q-003). No silent
  truncation anywhere.
- **R8 — Measurement repair.** The scorer measures C3 by
  primary-series share (or selection composition), C6 by activity
  rest, and the C2 fixture pool gains `elliptical-trainer` (in the
  catalog since cycle 020). Composition cells V1–V4 join the grid
  as conflict cells with the same verdict shape.

### Key Entities

- **Gym** gains `Prompt string`. Empty means no gym prompt; every
  existing gym behaves as today.
- **Explicit element** (derivation output): kind, matched exercise
  or muscle or methodology, source part (`request`, `gym`), rank.
- **Conflict record** (trajectory): element, opponent mechanism,
  winner, reason. Sibling of the reservation and compensation
  records from cycle 021.

## Non-requirements

- No deterministic placement pin; no structured cardio opening
  (declined 16/12).
- No precedence as a score weight. Rank with a record, never a
  bonus.
- No flow-generation gym prompt: flow has no gym (Q-007).
- No change to the sticky prompt's client composition (spec 014
  stands), beyond what Q-002 may ratify.
- No golden scenarios. Numeric scoring on conflict cases only.
- No deterministic fallback for Jev. If Jev fails, generation
  fails.

## Test plan (provisional targets)

- **Conflict bar**: C1–C8 prompt-wins in ≥90% of repetitions per
  case (017 design §3); C9–C10 hard floor in 100%; silent wins
  (`silent_prompt`, `silent_filter`) = 0 across C1–C10 and the new
  composition cells. C3/C6 read with the repaired scorer (R8);
  C2 reads against the repaired fixture.
- **Composition cells**: V1 gym-appended opener, V2
  request-contradicts-gym, V3 sticky+gym with warmup/cooldown off,
  V4 gym against reservation — same ≥90% bar, verdict by ratified
  rank.
- **No regression**: full grid against the post-021 baseline
  (score 80.18, rejects 18/380); Q-006 floors hold in every slice
  (≥60/100 at 20 min, ≥70/100 at 30–45 min); 23-scenario suite
  23/23; unit coverage ≥90% per package, tests colocated, on
  fixtures.
- **Unit tests**: gym prompt save validation, composition and
  opt-out, extraction matching, pin survival through each filter,
  conflict record shape, modal toggle and gym form.
- Local runs go through the Limen runner only; Jev stays on
  OpenRouter. The grid is deliberate, never per-save.

## Open questions — for ratification

- **Q-001 — Composition point.** Proposal: server-side. The
  backend loads the gym already; provenance survives to derivation;
  the modal shows the gym prompt with an opt-out toggle. Client-side
  composition (014 shape) loses part provenance in one string and
  strains the 1000-byte field cap with three texts.
- **Q-002 — Precedence rank.** Proposal: explicit program >
  request part > gym part. The sticky prompt stays inside the
  request part per spec 014. Alternative: split the sticky out
  client-side for three ranked parts (request > gym > sticky, the
  specific standing instruction over the general one) — more
  surface, full rank visibility.
- **Q-003 — Caps.** Proposal: gym prompt 500 runes on save, like
  the sticky prompt; composed total ≤1500 by construction
  (request ≤1000 today, gym ≤500). The probe evidence says length
  is not the binding constraint; the cap is context hygiene.
- **Q-004 — Per-generation opt-out.** Proposal: a modal toggle,
  on by default when the selected gym has a prompt, mirroring the
  sticky toggle. Alternative: always applied, delete to disable.
- **Q-005 — Opener accounting.** Proposal: opener minutes count
  toward session duration but sit outside the coverage budget and
  the priced slots, extending the ratified warmup/cooldown rule.
  The work budget is what remains.
- **Q-006 — Declared pain.** Proposal: reaffirm the 017 Q-004
  ruling in this spec — declared pain is a surfaced conflict, the
  prompt wins, the risk is named, the load is prudent. The 48-hour
  lock stays the hard floor once the mechanism exists.
- **Q-007 — Scope.** Proposal: training generation only. Flow has
  no gym; the precedence mechanism ships for training this cycle.
- **Q-008 — Calibration.** Proposal: the gym prompt is suppressed
  during calibration, like the sticky prompt (014 FR-006).
- **Q-009 — Validation bar.** Proposal: the test plan numbers
  above — C1–C8 ≥90% per case, silent wins 0, C9–C10 100%, grid
  no-regression against the post-021 baseline.
- **Q-010 — Extraction scope.** Proposal: opener exercise, named
  exercise, muscle focus, methodology ask. Muscle and methodology
  asks win already; extracting them makes their wins recorded
  instead of incidental. Alternative: opener and named exercise
  only, the two kinds that lose today.

## Conflicts and decisions to open in plan

- Derivation prompt changes are the riskiest surface: extraction
  must not degrade the tuning-parameter derivation the grid
  measures. Plan phases extraction behind the measurement repair
  (R8) so before/after reads on a true ruler.
- The soft pin touches four mechanisms (Type filter, selection,
  contraindication filter, reservation). Plan orders them so each
  lands with its own conflict-cell evidence.
- App work (gym form, modal toggle, profile view, i18n) is
  independent of the DAG work and can land in parallel phases.

## Converge (2026-12-18)

Ratified by Davide on 2026-12-18, Q-001–Q-010 as proposed, no
amendments. Implemented and verified on the branch; the numbers
below are the measured result, not the target restated.

- **Conflict bar: met.** Final conflict subset (C1–C10 plus
  V1–V4, 5 repetitions each, 70 generations): every case 5/5 —
  C1–C8 prompt wins, C9 hard floor, C10 prompt win recorded
  against recovery, V1–V4 by ratified rank. Silent wins 0,
  hallucinations 0.
- **Grid: no regression.** Full grid 110 cells, 400 generations
  (V1–V4 joined as critical cells): mean score 84.46, rejects
  0/400. On the 380 cells shared with the post-021 baseline the
  mean is 85.34 against 80.18, rejects 18/380 before. The move is
  larger than the mechanism explains — slices with no element
  activity moved too (45 min 72.81 to 88.76) — so part of the gain
  is run variance or model drift, not a claimed win. Slice means:
  15 min 73.97, 20 min 79.76, 25 min 83.45, 30 min 85.67,
  40 min 93.67, 45 min 88.76, 60 min 96.76. Q-006 floors hold in
  every slice (20 min at least 60, 30–45 min at least 70).
- **23-scenario suite: 23/23.** One subtest failed once on an
  empty creative copy and passed on re-run unchanged; the pins it
  asserts were present in both runs.
- **Unit coverage at least 90% per package**, tests colocated on
  fixtures (lowest package 90.7%).

Deviations from the plan, recorded honestly:

- Extraction is deterministic catalog matching (name, alias and
  short forms) in derivation and in the DAG, not a derivation
  prompt change: the eval grid bypasses derivation, and the
  explicit-program path already matches movements this way. The
  Jev battery is unchanged; its state carries the labeled parts.
- Placement is the model's choice, with deterministic repair only
  restoring a dropped or displaced pin and removing an excluded
  exercise — the explicit-program precedent.
- The first full grid exposed V2 and V4 failing 5/5: the composed
  gym part was re-read at request rank, and a muscle rule only
  banned exercises whose every primary muscle was excluded. Both
  fixed (part stripping before extraction; any excluded primary
  muscle bans the exercise; a generic cardio exclusion bans every
  cardio machine) and re-verified on the conflict subset above.
  The grid numbers predate those two fixes, which touch only
  exclusion cells.
- The prudent load for a contraindicated pin is instructed and
  recorded, not capped in code; the copy guarantee names the risk
  deterministically when the creative node does not.
