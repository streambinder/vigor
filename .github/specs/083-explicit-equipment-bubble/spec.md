# Cycle 083: explicit choice wins over equipment, and bubbles up

**Feature Branch**: `feat/083-explicit-equipment-bubble`

**Created**: 2027-01-01

**Status**: ratified by the owner on 2027-01-01: "Ratifico lo
stack: ribasa, rinumera, mergia bottom-up e deploya". The scope
decision below is ratified as written. The cycle stacked on
cycle 082 readiness acceleration.

**Input**: owner decision of 2027-01-01: the explicit choice
wins over equipment. An exercise changed for missing equipment
from an explicit plan, or kept despite the absence, bubbles up
in the summary as a notified explicit choice, with engine
provenance distinct from the user's ask.

## Investigation outcome (hypothesis-first)

Explicit programs and plan days already ignore equipment: the
explicit retrieval applies no equipment filter, pin survival is
enforced, the deterministic gate exempts the explicit program,
and plan resolution never filters by the session gym. What is
missing is the bubble-up: no conflict record names the missing
equipment for a kept pin, the plan deviation vocabulary carries
an equipment reason the backend never emits, and the summary
copy for a substituted soft pin names neither the missing
equipment nor the replacement nor who chose it.

Soft pins split cleanly by source. A request-source element
(rank 2) is today's ask; a gym-source element (rank 1) is a
standing instruction. Today both hit the same hard floor when
the exercise is outside the servable pool: equipment silently
replaces the named exercise.

## Scope decision for ratification

"Allenamento specifico" is read as today's explicit ask. A
request-source soft pin is immune to equipment, like the
explicit program and the plan: the named exercise stays, the
missing equipment records as a conflict the prompt won, and
the summary says so. A gym-source standing instruction keeps
the hard-floor substitution, now with the missing equipment
and the replacement named and the choice attributed to the
engine on the gym prompt's standing instruction, never to
today's ask. An empty declared equipment list is unrestricted:
no missing-equipment claim is made anywhere.

## Requirements

- R1. Conflict records carry additive `missing_equipment`,
  `replacement_id` and `replacement_name`. A kept explicit
  exercise (explicit program pin, request soft pin) whose
  equipment is absent from the declared list records opponent
  `equipment`, winner `prompt`, with source and rank
  provenance. Equipment present records nothing.
- R2. A substituted gym-source pin enriches its existing
  hard-floor record with the missing equipment and the named
  replacement.
- R3. Summary copy is deterministic in both directions and
  appended verbatim when the model omits it, the existing
  conflict-line guarantee. Kept: the user asked explicitly
  for X, it stays even though Y is missing. Substituted: X
  is unavailable here because Y is missing, replaced by Z,
  an engine choice on the gym prompt's standing instruction.
  Italian and English follow the existing conflict-sentence
  pattern; other languages keep the English sentence.
- R4. Plan resolution compares each resolved slot exercise
  against the declared session gym equipment. A kept exercise
  with missing equipment emits a plan deviation of kind
  `kept`, reason `equipment`, with slot, exercise and missing
  equipment; the slot itself is unchanged. No gym, or an
  empty equipment list, emits nothing. The plan description
  carries the same deterministic sentence; the app renders
  the kept deviation from a localized string in all ten
  locales.
- R5. The deterministic gate exempts a request-rank pin from
  the equipment check, the same exemption the explicit
  program already has. The judge text states that a kept
  exercise with a recorded equipment conflict is adherence,
  not a violation, and that copy naming the missing equipment
  is true when the conflict records it.
- R6. The lifecycle oracle exempts the explicit class
  (explicit program, plan kept deviation, request pin) from
  the unservable-equipment anomaly and measures it separately
  as `unservable_explicit`. Oracle version 5: unservable
  counts are not comparable with version 4 for that class.

## Regression cells

Single-generation cells: explicit pin with missing equipment
served with conflict and sentence; plan day at a gym without
the equipment, slot unchanged, kept deviation and sentence;
request pin unservable here served with its record;
gym-source pin substituted with the replacement named;
equipment present, no false bubble.
