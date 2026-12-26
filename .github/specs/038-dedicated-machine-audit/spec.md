# Cycle 038: dedicated machine audit

**Feature Branch**: `feat/038-dedicated-machine-audit`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner ratified the dedicated-machine
audit on 2026-12-26, after two machine records were found to
describe the wrong machine with stills faithful to the wrong
text. The suspicion is systemic: a shared seated template
describes machines the exercise does not use.

**Input**: the catalog holds 110 exercises whose equipment is
a dedicated machine, over 54 dedicated equipment records.
Each exercise names exactly one dedicated equipment ID. The
audit reads every one of the 110 records: instructions
against the real machine, primary muscle against the text,
and the still pair against the instructions and the real
machine. Every exercise receives one verdict: correct,
correct the data, or uncertain. An uncertain machine form is
never corrected by invention; it is listed for the owner.

## Absolute principle

Knowledge is defined only in the knowledge/features database.
The rest of the ecosystem uses canonical data from that
database directly, or through APIs exposing it to the app.
No custom logic in code, no volatile free-text strings:
canonical IDs, and textual logic lives in knowledge. Code
determines extraction logic only; extracted data references
the knowledge database. Equipment is flat, with no parent:
an exercise mentions zero or more canonical equipment IDs,
and a gym derives its exercises by exact ID. No domain
hardcoding of exercises or languages exists in code.

This cycle is therefore knowledge-only, with one exception:
a generic validation test over the shipped knowledge data.
The test reads the dedicated flag from the equipment data
and asserts that every dedicated-machine exercise ships
both still variants and complete instruction overlays. The
test names no exercise and no language; it extracts its
scope from the canonical data.

## Audit outcome

- 110 exercises audited.
- 68 correct as shipped.
- 36 corrected: 32 instruction records in 10 locales, 1
  primary muscle, 19 still pairs regenerated or created.
  The counts overlap; one exercise can carry two corrections.
- 6 uncertain, unchanged, listed below for the owner.

The wrong records share the suspected template shapes: a
seated lean-back text on a crunch machine, a dead hang on
an assisted pull-up machine, a front pulldown text on rear
pulldown records, a bent-over row text on a chest-supported
row, a seated text on a lying leg flexion, a standing dip text
on a seated dip machine, and calf texts that move the pad
instead of the heels. Two cardio records ship no still pair
at all.

Uncertain machine forms, no data changed:

- `cable-cross-over-lateral-pulldown`: standing crossed
  cables against a seated crossed-handle form.
- `lever-seated-leg-raise-crunch`: a dual-pad abdominal
  machine against a single-pad crunch machine.
- `lever-kneeling-leg-curl`: a dual kneeling flexion against
  a single-leg kneeling flexion.
- `lever-one-arm-lateral-wide-pulldown`: a diagonal pull
  to the opposite hip against a pull to the same-side hip.
- `cable-decline-seated-wide-grip-row`: the decline bench
  form against a plain seated row form.
- `lever-triceps-extension`: an overhead extension form
  against an elbow-pad press-down form.

## Requirements

- FR-001: every corrected instruction record describes the
  real machine: body position, pad contact, grip, movement
  direction, and peak contraction, in 10 locales with the
  same step count per locale.
- FR-002: the primary muscle of a corrected record matches
  the movement the instructions describe.
- FR-003: every regenerated still pair follows the stills
  readme in the exercises folder: female variant first,
  male variant from the female still, peak moment from the
  corrected instructions, transparent WebP at 256 px.
- FR-004: no exercise, equipment, or language identifier is
  hardcoded in code; the validation test derives its scope
  from the dedicated flag in the equipment data.
- FR-005: uncertain records ship unchanged and stay listed
  for the owner decision.

## Cost note

The change touches knowledge/features, so the knowledge
image rebuilds and re-embeds on merge, as designed in
cycle 032. No backend, app, or cockpit image changes.
