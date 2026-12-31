# Cycle 076: load pricing for duration-mode stations

**Feature Branch**: `feat/076-duration-mode-load-pricing`

**Created**: 2027-01-01

**Status**: ratified by Davide on 2027-01-01 («Ratifico
073–077, mergia bottom-up e deploya»).

**Input**: lifecycle campaign 2026-12-31, final sweep on the
075 head (`a61172c23`): 15 of 16 profiles complete, the sole
failure is endurance-runner day 14. In the linear stack this
cycle sits after 075, stacked on
`feat/075-oracle-explicit-duration`, so the stack merges
bottom-up in one line. Ratified cycle 065 caps do not change:
12 turns, 240 s loop, 90 s per turn, 2 text continuations.

## Investigation outcome (hypothesis-first)

Mechanism proved from the sweep traces (9 harness loops in the
isolated user database, 31 validate calls, 82 violations, zero
valid drafts). Day 14 asks 35 minutes, free weights, circuit
preselected, primary glutes and core, no jumps, at a home gym
with dumbbells and bands. The servable work pool holds exactly
5 stations, so cycle 071 caps the declared 6-10 shape at an
effective 5-5 with repeats 2-4: every valid block holds all
5 stations, no station can be dropped or replaced.

Two of the five stations are loadable duration-mode exercises
(a loaded hold and a loaded carry in the observed pool; the
catalog holds 15 loadable duration-mode exercises). Load
extraction under a rep-range rule skips duration-mode
exercises, so `price_load` returns them unpriced with the rule
"emit weight_kg 0". Validate then closes both exits:

- weight 0 draws `missing_weight` from the deterministic gate
  (cycle 069 parity with service validation), whose only
  exemption is an unpriced station in a duration-kind
  methodology;
- a positive weight draws `invented load`, because no priced
  target exists;
- dropping the stations draws block shape (3 outside 5-5);
- no replacement station exists in the pool, and warmup or
  cooldown selections are not in the work pool.

The violation counts are the oscillation between those exits:
missing_weight 24, invented load 22, block shape 10, the rest
secondary dose-mode and duplicate noise. The conjunction of
effective shape, missing weight, and invented load is
unsatisfiable for any draft that must include a loadable
duration-mode station under a rep-range methodology. The
12-turn cap is not the cause; the model found the only
candidate draft on its first validate and had no legal move
after it. This is not the cycle 071 small-pool class (the
shape cap worked: 5-5 is feasible by count), not the cycle 074
feasible-block class (no pattern rule binds), and not a model
convergence failure. The same trap exists on the DAG path: the
load prompt tells an unlisted weighted exercise to emit
weight 0, and service validation refuses it as missing weight
whenever selection includes such a station and no alternative
is chosen.

A secondary observation rides the same traces and is not
fixed here: reserved challenge-emphasis slots name muscles
with zero servable stations, and the validate warning tells
the model to select a primary exercise for each. The warning
does not block commit, and finalization records the unfilled
fill; it costs search turns but does not make the draft
unsatisfiable.

## Decision options

- **A. Price duration-mode loadable stations under every load
  kind (implemented here, draft)**: extraction prices weight
  only for a duration-mode exercise, exactly as a duration-kind
  rule already does (cycle 054): the target carries reps 0,
  the dose is duration, an anchor moves by the duration rating
  rules, a prior comes from a similar anchor or the declared
  bodyweight fraction. The duration-kind prior fraction does
  not apply under a rep-range rule: that fraction is declared
  by duration-kind methodologies for their intensity, and a
  rep-range methodology declares none. Missing-weight and
  invented-load semantics stay untouched, service validation
  stays untouched, and the load prompt already renders a
  reps-0 target as a duration dose. The station is loadable
  equipment work; it carries an exact priced load like every
  other loadable station.
- **B. Exempt unpriced duration-mode stations from missing
  weight**: gate and service validation would accept weight 0
  on a loadable station extraction did not price. Rejected as
  the recommendation: the served session shows a dumbbell
  station with no load, no anchor ever starts, and the
  exemption must be threaded through gate, service weighted
  set, and refine validation, distinguishing the skip reason
  extraction never records. It widens the cycle 069 parity
  hole instead of closing the pricing gap.
- **C. Exclude loadable duration-mode stations from the
  servable pool under rep-range methodologies**: rejected.
  Holds and carries are legitimate circuit stations (the
  methodology record admits duration for holds and carries),
  exclusion shrinks small pools further, and a pin or favorite
  of such a station reintroduces the trap through the
  exemption paths.

## Requirements

- FR-001: Load extraction prices a selected loadable
  duration-mode work exercise under a rep-range rule: weight
  only, reps 0, kind and class recorded as for any target.
- FR-002: An anchored duration-mode station moves by the
  duration rating rules (repeat except at the rating extremes,
  unrated challenge signal as cycle 053/054), never by rep
  progression, under either load kind.
- FR-003: A prior for a duration-mode station under a
  rep-range rule is the unscaled class prior (similar anchor
  or bodyweight fraction); the declared prior fraction scales
  priors only under a duration-kind rule, as today.
- FR-004: No target is invented where extraction cannot price
  today: no load class, or no similar anchor and no declared
  bodyweight, still returns no target. That residual unpriced
  class is unchanged and out of scope; it is not the observed
  mechanism.
- FR-005: Missing-weight, invented-load, mode-mismatch, and
  service validation semantics do not change. A priced
  duration-mode station at weight 0 still draws missing
  weight; a positive weight without a target still draws
  invented load.
- FR-006: The single-generation regression reproduces the
  observed form: declared 6-10 shape, servable pool 5 holding
  2 loadable duration-mode stations, effective shape 5-5, a
  draft holding all 5 stations with priced weights and
  duration doses validates with zero violations and commits.
  Red before the fix with missing weight at weight 0 and
  invented load at a positive weight on the same fixture.
- FR-007: No domain hardcoding: the rule reads the exercise
  mode and loadable facts and the methodology load kind from
  data; no exercise, muscle, or methodology name is special.
- FR-008: Cycle 065 caps unchanged. Coverage at least 90% on
  touched packages. One signed commit, stacked PR on
  `feat/075-oracle-explicit-duration`, branch CI green on the
  exact head before the PR opens. No merge or deploy without
  the owner.
