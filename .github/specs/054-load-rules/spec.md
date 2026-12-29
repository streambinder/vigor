# Cycle 054: load rules for duration methodologies

**Feature Branch**: `feat/054-load-rules`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29, including
the prior fractions below as built. Open decisions remain.

**Input**: six of the nine methodologies declare load rules
in knowledge (a rep range with `ok` and `easy` increments) and
price exact load targets. The three duration-based
methodologies declare none and state no load rules: their
intensity lives only in the description prose. A weighted
station inside one of them therefore receives an invented
weight from the load node, because the load prompt requires
a positive weight for weighted exercises and no target
prices it. No gate verifies the emitted weight.

## Investigation outcome (hypothesis-first)

The gap is a declaration gap, not a pricing failure. Load
extraction returns no targets when the methodology declares
no rep range, and it also skips duration-mode exercises, so
a duration session has no priced load at all. The load
prompt then forces invention: weighted exercises require
`weight_kg > 0`, and exercises without a target keep the
methodology rules, which say nothing about load in the
three duration records. The deterministic gate never reads
load targets, so nothing downstream catches the invented
kilograms. The knowledge suite pins the cardio and loaded
mobility declarations but validates no load declaration, so
a record can lose its load rule silently. The bootstrap
drops unknown JSON keys, so a new declaration field must
land in the model type in the same change.

## Proposed semantics

1. Every methodology declares a load kind in knowledge:
   `rep_range` for the six rep methodologies, with their
   ranges and increments unchanged; `duration` for the
   three duration-based methodologies, each with a declared
   prior fraction (proposed: 0.7 for the interval
   methodology, 0.5 for the sustained and mobility
   methodologies). The kind agrees with `duration_based`;
   the knowledge suite pins the agreement, the sane range
   and increments, and the fraction in (0, 1].
2. A duration-kind target prices weight only: reps stay 0
   and the dose is duration at the intensity the
   description states. Duration-mode exercises are priced
   like any other loadable work exercise.
3. Anchored duration loads move only on rating: too easy
   steps by the class maximum percent, too hard by the
   class minimum, a first impossible recalibrates by the
   decrease percent, and `ok`, `easy`, quality-bad, unrated,
   and mitigated ratings repeat the performed load. The
   prior fraction never scales an anchor; repeated scaling
   would decay the load geometrically.
4. A duration prior scales the class prior (similar
   exercise or bodyweight fraction) by the declared
   methodology fraction. A skipped impossible proposal
   recalibrates from the proposed dose, unscaled.
5. The load prompt renders a duration target as exact
   weight with a duration dose. A weighted exercise without
   a target in a duration methodology emits `weight_kg 0`:
   the load is self-selected and kilograms are never
   invented. The missing-weight validation exempts exactly
   those stations; a targeted station still must carry its
   weight.
6. The priced targets ride the recorded load step, written
   by code, so the deterministic gate reads the same record
   the prompt carried. In a duration methodology, a
   weighted work station with a positive weight and no
   target is an invented-load violation and routes to the
   existing correction loop.

## Precedence

An explicit program stays literal and exempt: it receives
no targets, keeps its weights, and the gate does not read
its load. A soft pin is exempt from the invented-load gate,
the same exemption the other gate checks give it; the user
prompt wins softly. Prompt caps from cycle 052 are
unaffected: a reps cap has no duration dose to narrow, and
a sets cap still intersects the declared repeat range.
Contraindications remain the hard floor above all of this.

## Scope

Knowledge declarations and description prose, the model
load type, extraction, the load prompt, the recorded load
step, the deterministic gate, and the generation validation
exemption. No migration: the load rule rides the existing
methodology work record and re-bootstraps from knowledge.
Knowledge re-embed runs on master only, so branch CI spends
no embedding.

Out of scope: verifying that a targeted weight matches its
target (rep-range targets have no such gate today, and this
cycle keeps parity), an RPE or intensity field on the
activity, and the refine path validation, which still
requires a positive weight for loadable exercises.

## Open decisions

- Spec ratification and merge.
- The prior fractions: 0.7 for the interval methodology,
  0.5 for the sustained and mobility methodologies, or
  other values.
- Whether a target-equality gate should verify emitted
  weights against targets for both kinds, as its own cycle.
- Whether an explicit intensity field (for example RPE)
  should carry duration intensity instead of description
  prose, as a future cycle.
- Whether refine validation should exempt untargeted
  weighted stations in a duration methodology, matching
  generation.
