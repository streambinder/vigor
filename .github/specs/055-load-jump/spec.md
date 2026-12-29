# Cycle 055: load targets for explicit programs

**Feature Branch**: `feat/055-load-jump`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30. Open
decisions remain.

**Input**: a generation whose request names its movements
is classified as an explicit program. The program prescribes
exercises, reps, and structure, but no load. Extraction
returns no load targets for an explicit program, so the load
node invents every weighted load. The same exercise under
guided generation receives an exact prior target and emits
it unchanged.

## Investigation outcome (hypothesis-first)

Trajectory evidence, genericized: in one generation the load
prompt carried `[LOAD TARGETS]` with a small-isolation prior
for a machine exercise with no similar performed anchor, and
the model emitted that exact weight. Minutes later, the same
exercise, history, and methodology under a named-movement
request classified as an explicit program carried no
`[LOAD TARGETS]` section at all, and the model invented a
load several times the prior. The request asked for realistic
calibration loads and prescribed no kilograms.

The cause is the explicit-program exemption, not pricing:
`loadTargetsFor` returned nil for an explicit program, and
the load prompt exempted explicit programs from the
duration-kind exact-target and weight 0 rules. Cycle 037
assumed the program is the spec, load included. A named
program that prescribes no load leaves every weighted load
to invention, which is the defect cycles 037 and 054 close
for guided generation. The alternatives do not hold: the
prior arithmetic priced the guided case correctly, and the
model followed the target when one was present.

## Proposed semantics

1. An explicit program receives load targets like guided
   generation, from the same anchors, classes, and
   methodology load rules. A missing methodology still
   yields none. Code never rewrites an emitted load; the
   cycle 037 rule stands.
2. Precedence is explicit in the load prompt: the requested
   program wins on exercises, reps or durations, rounds,
   rests, and any load it explicitly prescribes (kilograms,
   percent, or RPE wording). `[LOAD TARGETS]` fills only a
   load the program does not prescribe.
3. A rep_range target for an explicit program renders as
   exact weight at the program's reps, with no target reps
   that could contradict the program scheme. Guided
   rendering keeps the target reps unchanged.
4. A duration-kind explicit program follows the guided
   rules with the prescribed-load exception: a listed
   target is exact where the program prescribes no load,
   and an unlisted weighted exercise with no prescribed
   load emits `weight_kg 0`. The missing-weight validation
   exempts that station, as it does in guided generation;
   a prescribed load on an untargeted station stands as
   emitted.

## Precedence

Contraindications and the other explicit-program exemptions
are untouched: prompt caps (cycle 052), rest and shape
rules, and coverage enforcement keep their current scope.
Only the load-target exemption closes, because the evidence
ties the invented load to it. A soft pin keeps its existing
exemptions.

## Residual

The cycle 054 invented-load gate keeps its explicit-program
exemption. The gate reads priced targets from the recorded
load step, but no record states which loads the program
prescribed: the program text is free-form and no extraction
prices a prescribed load per exercise. Extending the gate
would false-violate a literal program that prescribes a
load on an untargeted station, so the gate stays and the
prompt rule carries the fix. Whether an emitted weight
matches its target stays unverified, the same parity
rep_range targets have. An untargeted weighted station in a
rep_range explicit program still requires a positive
weight under the existing validation; no target and no
prescribed load leaves that load to the model, as in guided
generation.

## Scope

Extraction wiring, the load prompt and its generated code,
and the duration missing-weight validation exemption. No
knowledge change, no migration. Knowledge re-embed runs on
master only, so branch CI spends no embedding.

Out of scope: a prescribed-load extraction record and the
gate extension it would enable, a target-equality gate, and
the refine path validation.

## Open decisions

- Spec ratification and merge.
- Whether a prescribed-load extraction should land as its
  own cycle so the invented-load gate can cover explicit
  duration programs without false violations.
- Whether a target-equality gate should verify emitted
  weights against targets for both kinds and both modes, as
  its own cycle.
