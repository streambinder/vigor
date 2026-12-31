# Cycle 072: oracle work-type exemption

**Feature Branch**: `feat/072-oracle-work-type-exemption`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2026-12-31 («Ratifico
069/070/072/071, mergia bottom-up e deploya»). Defaults as
implemented below, including the oracle version bump to 3.

**Input**: lifecycle campaign 2026-12-31 on master `ad077a495`,
work-type audit in the campaign notes. Stacked on cycle 070
(`feat/070-lifecycle-actor-constraints`, itself stacked on 069
and 068); merge bottom-up. If the stack lands on master first,
rebase and declare the new base.

## Investigation outcome (hypothesis-first)

The hypothesis was a product defect: served work mixes types
against the requested type. The campaign evidence rejects it.
`work_type_mismatch` fired 49 times across the baseline runs
(experienced 34; woman-returning 3, older-maintenance 4,
young-novice 2, advanced 3, plan-user 1, new-parent 1,
postpartum 1) and the named exercises are the designed
exemptions of the type pool filter, not leaks:

- **Favorites** are retrieved outside the type pool and marked
  favorite in harness search. Experienced pull-up and push-up
  against free_weights and machines_cables are 16 of its 34.
- **Soft pins and the opener** survive the type filter by
  design (cycle 022 R4) and the survival is recorded as a
  conflict record with opponent `type filter` and winner
  `prompt` in the selection step. The experienced gym prompt
  opens on treadmill or stationary bike: 7 of its 34.
- **Coverage and survival fills** restore booked exercises
  after load programming; a survival append is recorded in the
  selection step. A fill can therefore carry a favorite or a
  pin of another type into the served work.

The oracle definition is the defect. `checkTypes` requires
every work activity to carry the actor-requested type, and the
oracle input carries only that requested type: no exemption
set, no record of what the product deliberately let through.
Changing the product to please the oracle would remove
favorites, openers and pins from sessions whose type differs,
which is the opposite of the ratified semantics. The fix is
in the measurement, lifecycle only; no product behaviour
changes.

Two boundary facts keep the fix narrow. A declared type is a
hard retrieval filter, so requested and effective type agree
when the actor declares one; cycle 068 drops only derived,
unservable types. When the actor declares none, pick-type
chooses and the oracle judges mixing, so no effective-type
input is needed: the same exemption set applies to the
mixed-type check. Cycle 070 re-plans already relax the
request before the oracle reads it, so a relaxed type never
reaches the check as requested.

## Design

- **Exemption set, generic.** A work activity is exempt from
  the type check when its exercise is a profile favorite
  (already on the oracle input profile) or when the adapter
  reports it in the new `TypeExemptExerciseIDs` set. The real
  adapter derives that set from the served trajectory
  selection step before dropping the trajectory: conflict
  records where the prompt beat the type filter, and survival
  records marked appended. No exercise, profile or type is
  hardcoded; the record vocabulary mirrors the backend
  selection record.
- **Plumbing.** `engine.Served` carries
  `TypeExemptExerciseIDs`; the engine passes it to
  `oracle.Input` unchanged. The fake adapter reports none, so
  hermetic runs keep the strict check apart from favorites.
- **Check semantics.** Non-exempt work activities must carry
  the requested type, or one shared type when none was
  requested. Exempt activities count in neither the mismatch
  anomalies nor the mixed-type judgement. Metrics gain
  `work_type_mismatch_count` and `work_type_exempt_count`;
  `work_type_count` counts the judged, non-exempt types.
- **Measurement change, declared.** Oracle version bumps
  2 to 3. `work_type_mismatch`, `mixed_work_type` and
  `work_type_count` counts under version 2 are not comparable
  with version 3 for this class; every other metric keeps its
  definition. History is not rewritten: recorded runs keep
  their version 2 counts and manifests.

## Regression

Single-generation replicable, per the standing rule. Oracle
fixture: a served session requesting free_weights with a
bodyweight favorite and a machines opener in the exemption
set counts no mismatch for either, while a non-exempt
cross-type exercise still counts one; the same set keeps a
no-requested-type session from reading as mixed. Adapter
fixture: a trajectory selection step carrying a type-filter
conflict win, a survival append, a lost conflict and a
refused survival yields exactly the first two exercise IDs.
Red before the fix: the favorite and opener count as
mismatches and the exemption input does not exist.

## Out of scope

No product change, no cycle 071 work, no product decision on
under-challenge, favorite retention or readiness. No lifecycle
rerun in this cycle: reanalysis of the recorded campaign runs
under the new definition is campaign evidence work, and any
rerun waits for merge bottom-up and a free model.
