# Cycle 070: lifecycle actor constraints, vocabulary, plan fixture

**Feature Branch**: `feat/070-lifecycle-actor-constraints`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2026-12-31 («Ratifico
069/070/072/071, mergia bottom-up e deploya»). Defaults as
implemented below.

**Input**: lifecycle campaign 2026-12-31 on master `ad077a495`,
issues I3, I9, I10. Stacked on cycle 069
(`feat/069-opener-missing-weight`, itself stacked on 068); merge
bottom-up. If 068/069 land on master first, rebase and declare the
new base.

## Investigation outcome (hypothesis-first)

1. **Type plus methodology the app would not offer (I3/I10).**
   Older-maintenance day 18, postpartum day 2, musician day 0 died
   on `training type "bands" has no exercise for this equipment;
available types: bodyweight`. Availability under the mobility
   work scope at home equipment serves bodyweight only. The product
   error is correct and typed (`TypeUnavailableError`, and
   `FlagUnavailableError` from cycle 068 for declared flags); the
   lifecycle engine treated it as fatal. A real user corrects the
   combination in the app; the simulated user never got the chance.
2. **Actor vocabulary is open (I9).** Plan-user day 4 died on
   `unknown training flag`: the actor invented `flags=[partner]`,
   and a later plan carried `default-prompt-disabled` as a flag.
   `actor.Validate` checked action, event, gym, duration and
   muscles only; the system prompt enumerated no type, methodology
   or flag vocabulary. `GenerateRequest` already carries
   `DisableDefault` and `DisableGym`, but `DayIntention` had no
   fields for them, and the engine derived partner from the
   calendar instead of the intention.
3. **Plan fixture is not a trainer plan (I9).** `planDays` built
   three identical days: one block, repeats 3, one slot per
   favorite at 10 reps, no warmup, no cooldown, no alternatives,
   despite the brief promising OR alternatives. Served plan
   sessions ran 10–17 minutes against 60–65 requested, easy rate
   1.0. The product serves a plan as written; the fixture volume
   was the defect, not the oracle duration expectation.

## Design

- **Closed vocabulary from knowledge.** The engine loads the
  catalog from the features directory it already receives
  (`profiles.LoadCatalog`) and passes the type, methodology and
  flag ID sets to the actor as a `Vocabulary` on the request. No
  vocabulary list is hardcoded in lifecycle code. `actor.Validate`
  rejects unknown type, methodology and flag values, naming the
  valid set so the provider correction loop (two corrections,
  fail loud, cycle 046) can repair the reply. The provider system
  prompt enumerates the same vocabulary and the boolean fields.
  Declared fallback: a run without a features directory passes an
  empty vocabulary and the three dimensions go unchecked, as
  before; the lifecycle command always sets the directory.
- **Partner and prompt switches are booleans.** `DayIntention`
  gains `with_partner`, `disable_default` and `disable_gym`.
  Flags stay exercise flags only. The engine passes the booleans
  to `GenerateRequest`; partner applies only when the profile has
  a partner available, and asking without one records an event
  instead of silently training alone. The engine no longer
  invents a partner day from the calendar; the stub actor sets
  `with_partner` on one train day when a partner is available.
- **Availability errors re-plan like a user.** The real adapter
  maps the typed service errors to engine sentinels
  (`ErrTypeUnavailable`, `ErrFlagUnavailable`) with `errors.As`,
  never string matching. On such an error the engine simulates
  the user correction: it records a `re-plan` event and a diary
  note the actor reads in later weeks, relaxes one declared
  dimension, and retries. Order: a type error drops the type
  first, keeping the methodology, then drops the methodology; a
  flag error drops the flags first, then the type, then the
  methodology. At most two re-plans per session, then the error
  is fatal as today. The identical-request retry for
  `ErrGeneration` is unchanged and separate.
- **Realistic plan fixture.** `planDays` derives volume from the
  profile duration band: it builds main, accessory and finisher
  sections over the favorite exercises and picks the repeat count
  whose estimated duration (backend work and rest semantics)
  lands closest to the band midpoint. Slots carry an OR
  alternative from the knowledge catalog: same primary muscle,
  equipment inside the profile gym bundles, deterministic order,
  rotated by day. Warmup and cooldown blocks appear unless the
  profile skips them, drawn from duration-mode catalog exercises
  sharing a primary muscle with the day, with a favorite-exercise
  fallback when the catalog offers none. The oracle duration
  check stays the judge.

## Regression rule

Single-generation replicable, so each mechanism gets one
integration regression, red before and green after:

- Actor validation: a plan with `flags=[partner]` is rejected
  against the knowledge vocabulary; the same intent expressed
  with the boolean fields and a valid exercise flag is accepted.
- Engine re-plan: a fake adapter returning the typed
  type-unavailable error once, then serving, yields a served
  session whose second request carries no type and keeps the
  methodology, with the correction in events and diary.
- Plan fixture: the plan-user fixture day estimate lands inside
  the requested duration band, with warmup, cooldown and OR
  alternatives present.

## Out of scope

- No product change: availability errors, plan serving and flag
  validation in the backend are correct as they stand.
- No lifecycle rerun in this cycle; the parent reruns affected
  profiles after merge bottom-up.
- Oracle definition changes (work-type mismatch class) stay a
  separate measurement decision.
