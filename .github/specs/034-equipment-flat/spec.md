# Cycle 034: flat equipment

**Feature Branch**: `feat/034-equipment-flat`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner decided the model on
2026-12-26.

**Input**: a generated session served a pullover machine the
gym does not have. Investigation traced it to the cycle 029
parent expansion: declaring the generic leverage machine
served all 45 dedicated children, and declaring cable also
served two dedicated cable stations. The owner rejected the
model: there is no equipment parent, equipment is flat only,
and an exercise mentions zero or more equipment IDs it needs.
This cycle supersedes cycle 029 Q-002.

## Decision

Equipment is flat. The knowledge database in
`knowledge/features` is the only definition: equipment records
carry no parent field, and the pure categories leverage
machine and sled machine, which no exercise mentions, leave
the vocabulary. Every other record is one specific equipment
with a canonical ID and structured names; translation is
display only. An exercise mentions zero or more equipment IDs
it needs. A gym declares equipment IDs selected from the
knowledge vocabulary through the API. An exercise is servable
exactly when every ID it mentions is declared. Cable serves
cable exercises only, never the dedicated cable stations.
Excluding an equipment ID bans exactly the exercises that
mention it. Favorite equipment is exact IDs, with no
expansion. Code holds extraction logic only; the data is
canonical knowledge IDs.

Declared IDs validate server-side against the canonical
equipment and modifier vocabulary on gym save and on favorite
equipment save. An unknown ID, including a removed generic
category, is an explicit error, never silently dropped at
generation time. The partner and weight system IDs are not
user-declarable.

## Requirements

- R1. No equipment parent exists in knowledge data, backend
  model, API, or app model. The knowledge loader rejects an
  unknown equipment field, so a parent cannot return silently.
- R2. Leverage machine and sled machine are absent from the
  vocabulary. No exercise references them.
- R3. Servability is exact ID matching everywhere: work pool,
  type availability, activity alternative, element injection,
  judge equipment check, selected-equipment merge.
- R4. Exclusion by equipment ID bans exactly the exercises
  mentioning that ID.
- R5. The equipment selector is one flat list from the
  knowledge API, sorted by ID, labels from catalog names.
  Modifiers stay a separate concept in the same list, as
  before; they are not equipment parents.
- R6. Gym create and update and favorite equipment save
  reject unknown equipment IDs explicitly.
- R7. No exercise, equipment, or language is named in the
  flat extraction or validation code.

## Migration and sequence

Production gyms may still declare leverage machine, sled
machine, or cable with its stations granted by expansion.
The manual migration script materializes the granted
dedicated machines as explicit IDs, removes the pure
categories, keeps cable exact, and applies the same transform
to favorite equipment. Sequence: backup, run the migration
while cycle 029 code is still in production, then merge and
deploy this cycle immediately after. Flat code or flat
knowledge never deploys before the migration, or a gym
declaring a generic category loses its machine pool. The
migration runs by hand by the owner; this cycle executes no
production data change. Old parent and equipment-parents
columns may remain in the databases; canonical schema no
longer reads or writes them.

## Verification

Regression tests cover exact servability, cable not granting
its stations, exact exclusion, unknown ID rejection on gym
and favorite save, removed categories rejected, flat
selector parsing, and knowledge validation rejecting a
parent field. Branch CI is green on the exact head before
the pull request opens. The owner merges, after running the
migration in the sequence above.
