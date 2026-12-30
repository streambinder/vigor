# Cycle 057: audit-uncertain machine forms

**Feature Branch**: `feat/057-audit-uncertain`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30.

**Input**: cycle 038 audited the dedicated-machine records
and left six uncertain forms unchanged for the owner. The
owner accepted the recommended disposition for all six.
This cycle applies them. Knowledge-only: instruction
records in 10 locales, equipment and flag corrections, and
regenerated still pairs. No code change, no migration.

## Decisions applied

- `cable-cross-over-lateral-pulldown`: standing form kept.
  Instructions now state high pulleys, crossed grip, and
  elbows pulled down to the hips. Equipment changes from
  the dedicated lat pulldown machine to the generic cable
  station the form needs. Still pair regenerated.
- `lever-seated-leg-raise-crunch`: dual-action form kept.
  Instructions name the foot and shin pads and the handles
  beside the head. Still pair regenerated so torso flexion
  and raised knees read together.
- `lever-kneeling-leg-curl`: corrected to the canonical
  single-leg form. The unilateral flag is added and the
  instructions end with the side switch. Still pair
  regenerated with one working leg.
- `lever-one-arm-lateral-wide-pulldown`: instructions
  corrected to the same-side pull with a thigh pad; the
  chest pad and opposite-hip diagonal are removed. Still
  pair regenerated with the machine visible.
- `cable-decline-seated-wide-grip-row`: decline bench form
  kept, setup clarified. Equipment changes from the
  dedicated seated cable row machine to bench plus cable,
  the flat vocabulary the catalog already uses for decline
  bench work. The still already shows the decline form and
  ships unchanged.
- `lever-triceps-extension`: converted to the canonical
  arm-pad form: upper arms on the inclined pad, elbows at
  the pivot, handles pushed forward and down. Name and ID
  unchanged. Still pair regenerated.

## Consequences checked

- Dedicated scope: two records leave the dedicated-machine
  census because their equipment becomes generic. The
  generic validation test derives its scope from the
  dedicated flag, so no test change follows.
- Contraindication tags: the kneeling-pressure tag on the
  kneeling leg flexion and the deep-spinal-flexion tag on the
  dual-action crunch stay valid for the corrected forms.
  No other record carries a pattern tag.
- Difficulty: unchanged for all six. No form change moves
  the exercise to another difficulty class.
- Unilateral dose and load: the flag carries no difficulty
  bump since cycle 047; it marks per-side dose semantics
  only.

## Requirements

- FR-001: every corrected instruction record describes the
  ratified machine form in 10 locales with the same step
  count per locale and a refreshed source hash.
- FR-002: equipment lists only canonical flat IDs the form
  requires.
- FR-003: every regenerated still pair follows the stills
  readme: female variant first, male variant from the
  female still, peak moment from the corrected
  instructions, transparent WebP at 256 px.
- FR-004: no exercise, equipment, or language identifier is
  hardcoded in code; this cycle changes no code.

## Cost note

The change touches knowledge/features, so the knowledge
image rebuilds and re-embeds on master after merge, as
designed in cycle 032. Branch CI builds knowledge without
embedding.
