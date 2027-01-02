# Cycle 089: lifecycle generation variants

**Feature Branch**: `feat/089-lifecycle-generation-variants`

**Created**: 2027-01-02

**Status**: draft, ratification by the owner pending. Stacked
on cycle 088 (`feat/088-lifecycle-actor-state`). The owner
ordered the campaign on 2027-01-02: every app feature with
actor fit is exercised in lifecycle tests, and every Vigor
change censuses its lifecycle coverage impact before the
cycle closes.

**Input**: the 087 registry rows closing in 089: flow
session generate, complete, delete and list; refine with
critique; alternative random and catalog swap edit; edit
override dose, rest, skipped and performed-exercise
actuals; copy or clone of an own training; partner in
generation across more profiles and partner add after
generation; plan create across more profiles, plan edit,
archive and restore mid-run, plan day choice and gym
context, plan postpone at low readiness as an outcome, plan
slot modifiers, plan deviations fidelity; session goals
override; weekly-target recommended duration with progress
and history read; pending feedback recovery read; delete
training. Favorite modifier does not exist in the product.
Pin and avoid have no app surface and stay declared.
Workout evaluation and issue reporting stay removed
(cycles 078 and 086).

## Investigation outcome (hypothesis-first)

The census gaps are real and mechanical. The actor schema
has no generation-variant action: the engine only generates
standard or plan trainings for the one plan profile, the
partner exists only for that same profile, `Generate` sends
no session goals, and the weekly target, progress and
pending feedback surfaces are never read. The profile
traits `RefinePropensity` and `SwapPropensity` exist on
every seed profile and nothing consumes them. A postponed
plan session is mapped onto the retryable generation
failure, so a designed product outcome burns retries and
fails the run instead of resting the day. The plan fixture
carries no slot modifiers, so the modifier prescription
path is never served. Every surface in scope already
exists in the backend service layer (`GenerateFlow`,
`RefineTraining`, `RandomAlternativeFor`, `CopyTraining`,
`AddTrainingPartner`, `CreatePlan`, `UpdatePlan`,
`GeneratePlanTraining`, `GetWeeklyTarget`, `GetProgress`,
`DeleteTraining`): the gap is lifecycle wiring, not product
logic, and no product logic is duplicated to close it.

## Scope

- Closed variant-action schema on the day intention: flow,
  refine, alternative random, alternative catalog, edit
  override, copy training, partner add, delete training,
  plan create, plan edit, plan archive, plan restore, plan
  day choice, progress read, plus session goals on the
  intention. Vocabularies (goals, exercises, muscles) come
  from knowledge; no domain or language list is hardcoded.
- The engine disposes: actor-proposed variants apply on
  their day, and seeded guarantee slots schedule every
  variant in a run of at least 30 days, framed by the
  actor's week, so coverage never depends on actor whim.
  Session variants queue on train days in a declared order
  (session goals, partner generation, refine, alternative
  and edit overrides, partner add, plan, plan day choice
  at a gym context, copy, plan after restore, weekly-target
  duration); standalone variants (flow, progress read, plan
  create, edit, archive, restore) land on fixed simulated
  days. `RefinePropensity` and `SwapPropensity` drive
  repeat refine and swap sessions after the guarantee, as
  seeded draws.
- The real adapter consumes the backend service layer
  as-is for every variant; the fake adapter mirrors the
  same outcomes for hermetic proofs. A social seed partner
  user exists for every profile, declared here: partner
  generation and partner add exercise the pair paths across
  all profiles, and the partner's own life is not simulated.
- A plan is created mid-run for profiles without one, from
  the same favorite-derived fixture the seed uses, with
  slot modifiers chosen from the knowledge modifier
  vocabulary by pattern match; plan sessions then generate
  from it, the plan is edited, archived and restored
  mid-run, and a created plan archives again after the
  guarantee queue so standard generation resumes. The seed
  plan profile keeps its plan cadence after the queue.
- Plan postpone is an outcome, not a failure: the day
  records a postpone, no retry burns, the rotation pointer
  does not advance, and the diary names it. The exercise is
  readiness-conditional by-product design: the score is a
  model probe over health data, so no guarantee slot can
  force it without faking readiness. The row stays
  unenforced with that declaration, the counter increments
  whenever a postpone occurs, and a unit regression proves
  the outcome path. Every other 089 row flips to enforced
  in the same change; the sweep gate fails at zero
  exercises.
- Edit overrides ride the completion actuals the app
  collects: performed exercise, explicit dose, rest and
  skipped. The latent execution stays the prescribed-dose
  approximation, declared; the persisted actuals are exact.
- The weekly target read records the recommended duration
  range, sessions per week, current-week progress and
  history; the guarantee duration session trains at the
  recommended midpoint. The progress read records training
  counts and the pending feedback count the backend
  serves, zero included: the read is the exercise, the
  count is the backend's.
- Oracle version 8: session-goals adherence, plan slot
  modifier count, flow duration and pose checks, variant
  outcome metrics. Applied variant actions and their
  metrics persist in `sessions.jsonl`; feature counters
  derive from that evidence alone.

## Out of scope, declared pending

- 090: vocabulary guarantee slots (methodologies, type
  special, flags), mobility guarantee, bodyweight location,
  health external sessions, steps, sync delay, disconnect,
  feedback update and clear, message always, actor prompt
  language. Explicit-program, soft-pin and mobility
  assertions from 087 stay unenforced until 090.
- Share and claim links stay no-fit: a second real user.
  Copy of an own training and the social seed partner cover
  the pair paths with lifecycle fit.

## Rules

The actor schema stays closed. The engine consumes the
backend as-is and duplicates no product logic. A defect the
rerun finds on one generation gets a single-generation
regression test, per the standing lifecycle rule; a product
fix is declared as its own cycle unless it is
lifecycle-side.
