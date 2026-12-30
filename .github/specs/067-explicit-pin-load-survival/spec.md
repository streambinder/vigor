# Cycle 067: explicit pin load survival

**Feature Branch**: `feat/067-explicit-pin-load-survival`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, defaults as
implemented. The open questions below stay recorded for a
later cycle.

**Input**: a lifecycle pilot explicit program requested five
movements with declared sets and minutes, a 55-minute strength
schema. The served session held two of the requested movements
and one substitute, 27.9 minutes. The requested movements were
lost after the selection, and nothing recorded or corrected
the loss.

## Investigation outcome (hypothesis-first)

1. **Explicit pins are guaranteed only in the selection.**
   `enforceExplicitPins` restores a pin the selection node
   swapped for a pool neighbor. No mechanism restores a pin
   the load node drops: load survival covers targeted,
   booked, emphasis, and soft pins (`enforceSoftPinLoad`),
   never the explicit program pins.
2. **The gate does not check explicit pin presence.** The
   deterministic gate verifies soft-pin presence and exempts
   an explicit program from the prompt constraints. A served
   session missing half the requested schema passes the gate,
   so no retry corrects it.
3. **The duration exemption amplifies, and stands.** An
   explicit program owns its length: duration enforcement is
   off by design, because the schema declares the dose. The
   exemption is not the defect and does not change here. It
   only makes a lost movement silent in the total minutes.
4. **The schema dose is not structured data.** The derived
   program carries movement names; sets, repetitions, and
   minutes live in the request text, the prompt constraint
   caps, and the load targets. A restored pin can read its
   dose from those records, not from a parsed schema.

## Design

The smallest form aligns explicit pins with the soft pins. No
new guard, no knowledge change, no duration policy change.

- **Survival in the load.** After the load node and the
  contraindication and rest filters, each explicit pin absent
  from the work program is re-added through the guarded
  survival append (cycle 050): a loadable pin carries its
  load target weight and repetitions, and a pin that cannot
  be restored with a valid dose is refused and recorded,
  never appended weightless. The repair and the refusal both
  record a conflict and a survival record, the soft-pin form.
- **Dose.** Repeats come from the requested schema when the
  prompt constraints declare a sets or rounds cap, else from
  the methodology declared repeat range minimum, else the
  soft-pin default of two. A declared repetitions cap clamps
  the restored repetitions. Weight and repetitions come from
  the load target. A duration pin is one continuous bout.
- **Opener pin.** The first pin restores like every other
  pin, appended as its own block. It does not take the soft
  opener position treatment.
- **Exceptions.** The avoid-list is the only grounded
  exception, as in the selection: the append refuses, the
  refusal records the exception, and the substitution stands.
  Rest yields to the literal program, as it does in the
  selection. Contraindicated patterns already never reshape
  an explicit program.
- **Gate presence.** The deterministic gate verifies every
  explicit pin is present in the work program, in the
  soft-pin presence form. An absent pin violates and routes
  to correction, unless its recorded survival refusal names
  the avoid-list. A refusal for a missing load target still
  violates: the retry corrects instead of serving half the
  schema.

Knowledge changes: none. No re-embed, no local embedding
bootstrap, no paid run in this cycle.

## Defaults chosen

1. Dose: schema caps first, then the methodology repeat
   range minimum, then two; weight and repetitions from the
   load target; a duration pin is one bout at the survival
   append duration.
2. Opener pin: restored like the other pins, appended, not
   placed first.
3. Rest yields to the literal program; the avoid-list does
   not.
4. Duration policy unchanged: a complete but short schema
   serves short.

## Open questions

1. Schema dose: should extraction parse the requested sets,
   repetitions, and minutes per movement into structured
   data, so a restored pin carries the exact schema dose,
   including a duration opener at its asked minutes?
   Default: no, the caps and load targets declare what code
   can read today; the parse is a wider cycle.
2. Opener position: should a restored opener pin open the
   work program, the soft opener treatment, instead of
   appending like the other pins? Default: append, the
   schema order is the load node work and the asked minutes
   are not structured data.
3. Complete but short schema: when every requested movement
   serves and the total still falls short of the requested
   duration, should the copy note that the schema itself is
   short? Default: no new copy claim in this cycle; the
   duration exemption stands as designed.
4. Methodology dose: the repeat range minimum, as
   implemented, or the soft-pin default of two for every
   restored pin? Default: the declared minimum.

## Acceptance

Fixture tests beside the code: a loadable pin the load
dropped returns at its load target weight and repetitions
with the methodology repeats; schema caps declare the
restored repeats and clamp the repetitions; an opener pin
returns appended as one duration bout; an avoid-listed pin
and a loadable pin without a target refuse with records and
serve nothing invalid; present pins are a no-op. The gate
violates on an absent explicit pin, passes on present pins
and on the recorded avoid-list refusal, and still violates
on a missing-target refusal.

Pilot acceptance, defined here and run only on the owner
order after merge, never in CI and never as a paid run in
this cycle: the same profile, one month, same seed,
challenge-only feedback, knowledge from the prebuilt image
at the launch commit, never a local embedding bootstrap.
The run passes when no explicit session is missing a
requested movement, the recorded avoid-list exception
aside, and a duration out of band occurs only when the
requested schema itself is complete but short.
