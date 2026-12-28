# Cycle 041: generation defect repairs

**Feature Branch**: `feat/041-generation-defects`

**Created**: 2026-12-28

**Status**: ratified by the owner on 2026-12-28. The owner
authorized the investigation and the prepared fix on 2026-12-28
and ratified this specification the same day. The open decisions
below are not settled by this cycle.

**Input**: three consecutive live generations of one 40-minute gym
session were validated against the account context. The first
served a superset block holding one activity repeated 17 rounds,
training one muscle group only, with warmup and cooldown the user
had standing instructions against, and copy claiming work the
program did not contain. The second, under an explicit balanced
full-body prompt with a four-set cap, served no leg strength and
no back pull, an isolation-heavy arm session at uniform light
loads, and a five-round first pair; its copy claimed a preselected
methodology the user had left on Auto, named an absent exercise as
present, and leaked internal English constraint text into Italian
copy. The third served exactly the named exercises prescribed, but
dropped the prescribed five-minute opener while the copy claimed
it opened the session, again named absent exercises as present,
and priced one exercise at four times its previous generation's
load.

## Investigation outcome (hypothesis-first)

Each defect was traced on the code before any change. The
mechanisms, with the alternatives that were challenged and
rejected:

1. **Repeat inflation.** The repeat guide already clamps to the
   declared range and cannot emit 17. The declared
   `activities_per_block` and `repeats` fields are read by no
   production path after the guide: the load node emits free JSON,
   the duration scaler raises repeats up to twice the emitted
   value per application and is applied twice (DAG, then service
   validation), re-snapshotting its cap each time, and the opener
   rebalance raises repeats toward the duration target with no
   cap at all. Duration validation then passes because the
   inflation filled the minutes. Slot pricing is not the cause:
   40 minutes buy the eight-slot cap.
2. **Coverage collapse.** The reservation books coverage slots,
   but a slot the selection already covers records no exercise
   ID, and load-survival re-adds only records that carry one.
   Booked coverage the load node drops therefore stays dropped;
   only the challenge-emphasis tier had the selection lookup.
   Per-muscle capacity percentages are not a generation input at
   all: targeting reads pool counts, goals, constraints and
   feedback effects, never a per-muscle recovery grade, so
   emphasis can land on any group. Whether capacities should
   drive emphasis is an open decision, not a bugfix.
3. **Copy falsehoods.** Conflict records are created before the
   final program exists and are never reconciled against it.
   The sentence renderer dispatches on opponent alone: an
   exclusion record falls into the default presence claim, the
   hard-floor branch interpolates the internal English reason
   verbatim, and the element renders under its canonical English
   name instead of the user's mention. The creative node reads
   the selection and the targeting focus, not the programmed
   activities, so selected-but-dropped work narrates as present.
   Methodology provenance is captured after the service
   derivation already filled the field, so a derived methodology
   narrates as user-preselected.
4. **Opener loss.** A formed opener pin cannot be dropped by the
   DAG; its absence proves no pin formed (extraction,
   correlation, servability, or explicit-program derivation).
   No gate check verifies a pin's presence, so the loss served
   silently while the copy claimed the opener from the request
   summary. The cardio opener belongs inside the generated
   session and inside the requested duration budget: the gym
   prompt's standing opener rule stays on, and an explicit
   prompt only picks which machine fills it. Tracing that
   composition found a second defect: the gym opener element
   resolves after today's explicit opener pick, and its first
   reading was demoted into the session as a named exercise, so
   the unpicked machine could serve as a second cardio exercise
   beside the pick. A lower-rank opener is satisfied by the
   higher-rank choice and must be absorbed, its reading marked
   unchosen.
5. **Warmup/cooldown toggle.** The preference exists as a
   device-local setting, default on. The generation modal reads
   it once and its toggle never writes it back, so switching off
   lasts one generation. During calibration the toggle stays
   visible while the send path silently discards it.
6. **Load discontinuity.** No five-kilogram floor exists in code,
   prompts, or knowledge. Exercises receive an exact target only
   when every pricing input is present; everything else is
   model-invented, and emitted loads are never compared with
   targets, by the ratified cycle 037 design. The silent
   degradation paths are the defect: a load-class read failure
   degrades to zero targets without an error, and the target
   catalog omits the element and pinned catalogs the judge pool
   already includes.

7. **Impacted-muscle labels.** The labels already derive from
   the served work exercises, not from targeting intent: the
   union of each exercise's catalogued muscles. The observed
   extra label is catalogued as the third muscle of a served
   hinge exercise, but the exercise card renders only the first
   two muscles, so the label set and the visible cards disagree.
   The muscle map also covered only the retrieved work pool, so
   a pinned exercise outside it would drop its muscles from the
   labels. Cards render every catalogued muscle; the label
   derivation reads every pool a served exercise can come from.

## Absolute principle

Knowledge stays in knowledge/features. This cycle changes no
knowledge data and adds no domain logic: code extracts fields the
methodology record already declares (`activities_per_block`,
`repeats`) the same way it already extracts the rest step, the
compound rest floor, and cardio admission, and reconciles copy
records against canonical exercise IDs and muscles in the final
program, the same precedent as applied-progressions and
uncovered-primary extraction. No exercise, muscle, language, or
methodology is named in new code. A strange load remains fixed by
the prompt, never by a backend rewrite (cycle 037 stands).

## Requirements

- A served work block stays inside the methodology's declared
  activity-count and repeat ranges. The deterministic gate
  verifies the final program, after every scaler, and routes a
  violation to the existing loop-back correction. Explicit
  programs and undeclared ranges are exempt; a block holding
  only a pinned opener or finisher is exempt.
- The duration scalers never raise work repeats past the
  declared repeat maximum, so scaling cannot manufacture the
  violation the gate retries on, and repeated scaling converges.
- Booked reservation coverage survives the load node: every
  filled slot, however it was covered, re-adds its primary
  exercise when the load drops the muscle.
- Copy claims reconcile against the final program: a presence
  record survives only when its exercise or muscle is in the
  programmed work; an exclusion renders as staying out; the
  hard-floor sentence carries no internal reason text; elements
  render under the user's own mention when one exists.
- The creative node reads only programmed exercises and covered
  targeting primaries.
- A pinned exercise absent from the final program, or an opener
  pin not opening the work at its asked minutes, fails the
  deterministic gate instead of serving silently. The opener
  lands inside the session and inside the requested duration:
  the gym opener rule stays on, an explicit prompt picks the
  machine, and the lower-rank gym opener is absorbed by that
  pick instead of demoting its reading into the session.
- Methodology and type provenance distinguish user-declared from
  derived: Auto never narrates as preselected.
- The generation modal persists the warmup/cooldown choice to
  the same preference Settings owns, and the toggle is not
  offered while calibration would discard it.
- Load-class resolution fails loud instead of degrading to zero
  targets, and the load-target catalog covers the element and
  pinned catalogs.
- Impacted-muscle labels equal the union of the served work
  exercises' catalogued muscles, and exercise cards render
  every catalogued muscle, so labels and cards agree.

## Open decisions for the owner

- Per-muscle capacity or load state as a targeting input, and
  its semantics (emphasis versus rest). Not implemented here.
- Whether a derived muscle subset should disable the soft
  coverage threshold, and structured derivation of numeric
  prompt constraints (set caps, coverage scope) beyond the
  declared methodology ranges the gate now enforces.
- Whether calibration generations should honor the
  warmup/cooldown preference instead of locking it.
- Load rules in knowledge for the methodologies that declare
  none, if weighted stations there must be priced.
- Similar-exercise prior ranking (equipment first) if trajectory
  evidence shows it priced the observed load jump.

## Out of scope

Capacity-driven targeting, deterministic load rewriting or
emitted-versus-target guards (cycle 037), knowledge data
changes, profile-level preference sync across devices.
