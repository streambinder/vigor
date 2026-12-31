# Cycle 068: derived tuning parameters never empty the pool

**Feature Branch**: `feat/068-derived-flag-pool`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2026-12-31 («procedi»,
after the PR explanation). Defaults as implemented below.

**Input**: lifecycle campaign 2026-12-31 on master `ad077a495`,
all sixteen seed profiles, one month, seed 42. Five profiles
died on an empty exercise pool caused by a derived exercise
flag; a sixth died on a declared flag combination with the
same opaque error.

## Investigation outcome (hypothesis-first)

1. **A derived flag is a hard retrieval filter.** When the
   user declares no flags, prompt derivation fills them
   (`backend/service/training.go`), and retrieval requires
   every flag on every work exercise
   (`exercises.flags @> flags`). Nothing checks that the
   derived combination is servable with the declared type,
   equipment, and methodology work scope.
2. **The derivation vocabulary contains flags no exercise
   carries.** `variable_resistance` and `bfr` exist in
   `knowledge/features/flags.json`; zero catalog exercises
   carry either. A prompt mentioning a band derives
   `variable_resistance` (its context says "bands or chains
   available"), and the pool is empty by construction,
   whatever the type. Woman-returning day 7, new-parent
   day 9, and manual-worker day 0 died exactly this way,
   proved from the `DERIVE_PARAMS` trajectory notes.
3. **Servable flags empty the pool in combination.**
   Endurance-runner day 0 derived `plyometric` with declared
   free weights at home equipment; menopause day 2 derived
   `unilateral` with machines/cables. Five and zero servable
   exercises respectively. Removing the two zero-catalog
   flags from the vocabulary would not fix the class.
4. **Declared flags fail opaquely.** Desk-worker day 0
   declared `isometric` with machines/cables: pool empty,
   error `no trainable muscles in the exercise pool` after
   the decision-model precompute. The declared type already
   has a fail-fast availability error with the available
   types; declared flags have no equivalent.
5. **Provenance decides the remedy.** A derived parameter is
   the engine's inference, never the user's request
   (cycle 060 principle): it must not make generation
   impossible. A declared parameter is the user's choice:
   an unservable declared combination is a client error,
   named with the alternatives, before expensive work.
6. **Knowledge tagging is not the fix here.** Tagging band
   exercises `variable_resistance` may be correct knowledge
   work, but a free-weights session would still pool-empty,
   and it needs a re-embed. Recorded as an open question,
   not this cycle.

## Design

The smallest form reuses the type-availability predicate:
one servable-count query over the same scopes the work pool
uses (methodology admission, equipment, type, flags).

- **Derived flags drop when unservable.** If the flags came
  from derivation and no work exercise is servable with
  them, the derived flags are dropped whole and generation
  proceeds on the declared parameters. The drop is logged
  with the flag names; the derived summary is sanitized
  against the effective parameters as today, so the copy
  never claims the dropped flag.
- **Derived type drops when unservable.** Same rule for a
  derived training type with no servable exercise: the type
  is dropped instead of raising the type-unavailable error.
  A declared type keeps the existing error.
- **Declared flags fail fast.** If declared flags make the
  pool empty, generation returns a typed flag-unavailable
  error naming the requested flags and type and the types
  available for the equipment, mapped like the type error.
  No decision-model precompute runs first.
- **No other parameter changes.** Muscles, methodology,
  goals, and equipment keep today's semantics. No knowledge
  change, no re-embed, no domain hardcoding: the check is
  a count over catalog data.

## Regression test (standing lifecycle rule)

Single-generation replicable: yes. One integration test
reproduces the observed shape — declared type and equipment,
derived flag absent from the catalog — and asserts the pool
is non-empty and the flag dropped; a declared-flag case
asserts the typed error. Fixture data is generalised, no
exercise or language hardcoding. Red before, green after.

## Acceptance

- Unit tests beside the code, coverage of touched surfaces at
  least 90%, CI green on the exact head.
- Lifecycle rerun of the affected profiles (woman-returning,
  endurance-runner, new-parent-short-session, manual-worker,
  menopause-bone-strength) on the fix base, same seed:
  no pool-empty failure from a derived flag. Desk-worker
  keeps failing fast, now with the actionable error; its
  lifecycle completion belongs to the actor-constraint
  cycle, declared there.

## Open questions

- Tag band exercises `variable_resistance` in knowledge,
  and audit `bfr` tagging, with the re-embed that implies.
- Whether a derived methodology that empties the pool with
  a declared type (bands plus mobility, three profiles)
  should drop the same way; that combination is declared
  on both sides in the campaign evidence, so it is a
  separate decision.
