# Cycle 052: prompt muscle subset and numeric caps

**Feature Branch**: `feat/052-prompt-constraints`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The
semantics below were ratified by the owner on 2026-12-29;
open decisions remain open.

**Input**: cycle 041 left two decisions open: a
prompt-derived muscle subset disabling the soft coverage
threshold, and structured derivation of numeric prompt
constraints beyond the declared methodology ranges. Live
evidence from 2026-12-28: an explicit balanced full-body
prompt with a maximum of four sets served a first block of
five rounds with no leg strength and no back pull.

## Investigation outcome (hypothesis-first)

Prompt intent today has three channels, none of which
carries subset scope or numeric caps. The derivation battery
scores muscles with the decision model; derived muscles
become the request muscles, and any proper subset marks
the request targeted, which switches the soft coverage
threshold off entirely. Emphasis and exclusivity are
therefore indistinguishable: a focus ask loses global
coverage, and an exclusive ask still books Jev primaries
and challenge emphasis outside the subset, because the
reservation tiers never read a subset. Element extraction
quotes verbatim mentions and records `only_ask` on a
muscle element, but only a conflict record reads it; the
selection and load prompt note never renders muscle scope.
Numeric caps have no channel at all: extraction records
minutes for an opener and nothing else, so a maximum-sets
ask reaches downstream nodes only as summary prose. The
load node reads the declared methodology ranges, the
duration scaler caps repeats at the declared maximum, and
the deterministic gate violates blocks outside the
declared shape. A prompt cap inside the declared range is
invisible to all three, which classifies the 2026-12-28
violation as an extraction failure, not a wording or
scaler failure: five rounds sat inside the declared range,
so nothing downstream could see the ask it broke.

## Ratified semantics

1. Structured multilingual extraction: a muscle subset is
   `exclusive` or `emphasis`; numeric caps name their kind
   and maximum; named exercises stay soft pins. The schema
   is declared in `knowledge/features/prompt_constraints.json`;
   code is generic and hardcodes no exercise, language or
   muscle.
2. Soft coverage scopes inside an exclusive subset: the
   threshold counts subset groups only, reservation tiers
   book nothing outside it, and the work pool narrows to
   subset primary work plus pins. Emphasis keeps global
   coverage and weights targeting through the user-muscle
   tier. No prompt, no change.
3. A prompt cap narrows the declared methodology range by
   intersection and never widens beyond the declared
   maximum. A cap below the declared minimum wins softly:
   the range collapses to the cap and the conflict is
   declared in the rationale record.
4. Precedence: contraindications are the hard floor, then
   the explicit prompt, the gym prompt, the methodology,
   and capacity headroom. A named pin outside an exclusive
   subset wins over the subset and is declared.
5. A cap or subset violation enters the existing
   deterministic-gate correction loop and never serves
   silently. The rationale reconciles against the final
   program through the conflict records.

## Scope

Extraction gains scope on muscle elements and a caps
array, validated by verbatim mention provenance like every
element. The derivation records the structured constraints
on the derived parameters and the selection step, so the
gate and judge read the same record the DAG enforced.
Reservation, selection pool, load ranges, the duration
scaler cap and the deterministic gate read the constraints.
Explicit programs stay literal and exempt, as with every
declared-shape rule.

Out of scope: minimum numeric asks, per-exercise caps,
duration caps beyond the existing duration request, and
any UI surface. No migration.

## Open decisions

- Spec ratification and merge.
- Whether a cap below the declared minimum should also
  lower the duration budget instead of only collapsing
  the range, if live sessions read short.
- Whether emphasis should raise the soft threshold count
  for the emphasized groups, if live targeting underweights
  the ask.
