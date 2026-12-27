# Cycle 028: scheda PT, builder and fixed-scheda generation

**Feature Branch**: `feat/028-scheda-pt`

**Created**: 2026-12-21. **Rewritten**: 2026-12-27.

**Status**: RATIFIED by the repository owner on 2026-12-27,
including the Q-001 to Q-010 proposals as written.

**Input**: owner queue addition of 20/12/2026, "scheda PT",
before the smartwatch companion; the 028 investigation of
21/12/2026 (`market-research.md`, `codebase-audit.md`); owner
design decisions of 27/12/2026, recorded in this document.
This rewrite supersedes the 21/12 draft whole. The plan and
tasks artifacts of this cycle are written fresh beside this
specification.

## Context

Vigor generates one session at a time. No scheda, plan or
multi-session object exists. Cycles 030-038 are merged and
deployed: email authentication, readiness load state, knowledge
trigger, equipment flat by canonical ID, registrations gate,
straight sets, load engine, dedicated-machine audit. The load
engine anchors loads to actuals and progresses them by double
progression. Equipment is flat: an exercise is executable only
by exact equipment ID.

The owner clarified the feature on 27/12/2026. The user
receives a scheda from the gym personal trainer and wants it
in the app. Schede often carry no loads and no progression.
Vigor supplies the missing numbers. Vigor does not act as the
trainer and does not emit a generated block.

The investigation supports this reading. The demonstrated
value of a scheda is measurable continuity, predictability and
external authority, not a physiological advantage over adaptive
generation at equal volume and effort. No competitor found
imports a real gym scheda and executes it with autoregulated
loads: coach platforms keep the scheda inside the platform,
template apps record routines without progression, and the
closest product imports pasted text and re-tares the numbers.
The division of work is clean: the trainer prescribes the
structure, Vigor provides loads, progression and daily
autoregulation.

## Owner decisions, 27/12/2026

These decisions are ratified input to this draft, not open
questions.

1. The scheda is the trainer's scheda, held in the app. It is
   distributed over multiple days in sequence.
2. First version is the builder only. Text import and photo or
   PDF import through OCR or vision, then text, then builder,
   are deferred to a later cycle on the same builder. Excel is
   not supported.
3. Catalog only, always. Free-text exercises are never
   supported, in any version.
4. The builder is basic: generic repeated-block tools with
   rest, no prebuilt schemes such as pyramid.
5. Rest between slots, that is between exercises, is required.
   The scheda structure mirrors the training object's
   routines and blocks structure.
6. A slot can prescribe alternatives in disjunction, for
   example bench press OR chest press. The builder represents
   the disjunction. The generator chooses the alternative.
7. At generation the user selects a named scheda OR uses the
   custom generation of today. Selecting a scheda blocks time
   selection and gym selection. A scheda is fixed.
8. Readiness scales load only, never sets.
9. No expiry. The user marks a scheda archived.
10. The builder allows modification. The scheda is not
    immutable. A workout generated from a scheda carries the
    scheda ID and is rooted at generation time in the scheda
    as it was then.
11. The builder day has three fixed areas in order: warmup,
    work, cooldown. The areas start empty. Warmup and
    cooldown are one area each. Work splits into multiple
    addable areas.

## Proposed design

### Object model

A scheda is a named, user-owned template. It carries a name,
an assigned gym, an archived flag and an ordered list of days.
A day carries a label from the trainer, for example "gambe",
and the three fixed areas. Each area holds blocks. The work
area holds one or more work sections; each section holds
blocks.

The structure mirrors the training object. A routine holds
blocks and a rest after the routine. A block holds activities,
a repeat count and a rest between repeats. An activity holds
an exercise ID, reps or duration, weight, a rest after the
activity and modifiers. The scheda template uses the same
shape with two extensions:

- An activity becomes a slot. A slot holds one or more
  alternatives in disjunction. Each alternative is an activity
  template: catalog exercise ID, reps or duration, optional
  prescribed weight, rest after the activity, modifiers. Dose
  can differ per alternative.
- Weight can be absent. The load engine fills it at
  generation.

Sets are not a slot field. The block repeat count is the set
count. A one-slot block repeated four times is straight sets.
A two-slot block repeated three times is a superset. Many
slots repeated is a circuit. No block type is special. A
pyramid is three blocks of the same exercise at different
reps, composed by hand.

Every exercise reference is a catalog ID. Knowledge stays in
knowledge/features. The scheda stores canonical IDs and user
prescription data only: no exercise names, no free text, no
domain logic in code.

### Builder

The builder lives in the profile. The user creates a scheda,
gives it a name, assigns a gym and builds days. Each day
shows the three fixed areas in order, empty at start. Work
areas are addable. Inside an area the user adds blocks, sets
the repeat count and the rest between repeats, adds slots,
picks exercises from the catalog by search, adds alternatives
to a slot, and sets reps or duration, rest after the exercise
and optional prescribed weight.

Before persistence, a recap shows the days side by side. Each
day column shows areas, blocks, slots, alternatives and dose.
The recap is editable. The scheda persists only on explicit
confirmation. The same recap surface serves the deferred
import paths later: import produces a builder state, never a
direct persistence.

The builder allows modification of a scheda in use. Edits
apply to future generations only. Generated and completed
workouts keep their generation-time snapshot and never
rewrite.

### Generation from a scheda

Generation offers a choice: a named scheda, or the custom
generation of today. The two modes do not mix. Selecting a
scheda blocks time, gym, type, methodology, day prompt,
sticky prompt and gym prompt. Duration derives from the
prescription. The gym is the scheda gym. The prompt-wins rule
is suspended inside scheda mode only, by the user's explicit
mode choice; deviation is available through custom generation.

The generator proposes the next day in sequence after the
last completed scheda day: B completed two days ago proposes
C. The rotation pointer advances only on a completed session
linked to a scheda day. Generating a day and not completing
it does not consume it. The user can force another day.

Resolution of the template is near-deterministic. The
selection, methodology and coverage steps do not run. Three
live decisions remain:

- The generator chooses one alternative per slot, from gym
  equipment by exact ID, history and readiness. The choice
  carries a declared reason. The user can swap the
  alternative in session.
- The load engine fills absent weights and progresses loads
  from actuals, as in custom generation. A prescribed weight
  is a starting anchor; progression continues from actuals
  (Q-003).
- Readiness and load state scale the load target only. Sets
  and reps are prescription and do not change. At very low
  readiness the generator proposes to postpone the scheda day
  and use custom generation or mobility; the pointer does not
  advance and the scheda is not cut in silence.

Empty areas produce no routine. A scheda day with empty
warmup and cooldown areas generates work only. Weekly goal
and coverage metrics count scheda sessions; they do not
modify the scheda. Profile goals and favourites do not
modify the scheda. The trainer decided.

The generated workout is a training object of the same shape
as a custom workout, plus the scheda ID, the day identity and
the generation-time snapshot of the prescription. Rendering,
logging, feedback and actuals reuse the existing surfaces.
No second execution surface exists.

### Deviations and safety

A fixed scheda does not force an exercise that hurts. The
programmatic hard floor stays code. Joint pain and still-sore
feedback substitute or skip the slot, with the deviation
recorded against the snapshot. "Cannot do it" in session
recalibrates the load and keeps the exercise, under the
ratified feedback semantics. An exercise that is impossible
on the day draws first from the slot alternatives, then from
a similar catalog exercise, with the deviation recorded.
Deviations are recorded, never absorbed. Completed sessions
are never rewritten.

### Lifecycle

A scheda has no expiry. The user marks it archived. Archived
schede leave the generation selector. History, snapshots and
deviations remain. Multiple schede can exist; generation
selects one by name. Editing follows the builder rule above:
future generations only, pointer follows day identity in the
current order, a deleted next day proposes the next existing
day.

## Validation bar

- Sequential targeted cells: rotation proposes the next day
  after a completed day and does not advance on generation
  alone; alternative choice respects exact equipment IDs of
  the scheda gym; readiness scaling changes load and leaves
  sets and reps unchanged; an edit after generation leaves
  the generated snapshot unchanged; an archived scheda is
  absent from the selector; empty warmup and cooldown areas
  produce no routine; dose adherence of the resolved workout
  against the snapshot is exact outside recorded deviations.
- Custom generation does not regress: grid non-regression
  against the current declared anchor, with the re-anchor
  caveat stated if the anchor is stale.
- No golden scenarios: parametric dataset and numeric scoring
  as ratified in cycle 017.
- Coverage at or above 90 percent per touched package.
  Branch CI green on the exact head before the pull request
  opens. One cycle, one pull request, one signed commit.
- Schema is additive only, canonical code-side schema, no
  manual live migration. Completed sessions never rewrite.

## Out of scope

- Text import, photo and PDF import, OCR and vision, LLM
  structuring into the builder: later cycle, same builder and
  recap. Excel: never.
- Free-text exercises: never. A future import maps an
  out-of-catalog exercise to the nearest catalog exercise at
  recap, or the user removes the slot. Catalog gaps close in
  knowledge through a normal cycle, not through user data.
- A generated persistent plan where Vigor acts as trainer.
- Prebuilt schemes such as pyramid, drop set and rest-pause.
- Calendar scheduling, expiry, planned deload and block
  review prompts.
- Sharing a scheda with another user or with the trainer.

## Ratified questions

Each proposal below is ratified as written on 2026-12-27.

- **Q-001. Gym assignment.** Proposal: gym assignment is
  mandatory at recap. A scheda without a gym cannot persist,
  because generation blocks gym selection on the scheda gym
  and alternative choice resolves against its equipment.
- **Q-002. Day override.** Proposal: the user can force any
  day at generation; completion of a forced day sets the
  pointer after that day. No warning, no penalty.
- **Q-003. Prescribed weight.** Proposal: a prescribed weight
  anchors the first generation; from then on the load engine
  progresses from actuals and the prescribed value stays as
  prescription record in the snapshot.
- **Q-004. Rest defaults.** Proposal: rest fields are
  optional in the builder. An absent rest fills from knowledge
  by exercise and dose at generation and shows in the recap
  as a Vigor value, distinct from trainer values.
- **Q-005. Deviation form.** Proposal: safety substitution
  and skip record a deviation with reason on the session;
  the session still counts as the scheda day completed and
  the pointer advances.
- **Q-006. Default scheda.** Proposal: no default. Generation
  starts in custom mode; selecting a scheda is an explicit
  act each time, until use data says otherwise.
- **Q-007. App surface.** Proposal: scheda library in the
  profile with builder and recap; scheda selector at
  generation beside custom mode, showing the proposed next
  day; deviation recap in the session. All ten languages.
- **Q-008. Calibration and partner.** Proposal: scheda state
  is owner-only, suppressed in calibration, never shared.
- **Q-009. Validation bar.** Proposal: sequential targeted
  cells plus grid non-regression as above.
- **Q-010. Rollout.** Proposal: direct after the bar, no
  signal-only phase, rollback by revert.
