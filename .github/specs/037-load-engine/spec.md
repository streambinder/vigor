# Cycle 037: load engine

**Feature Branch**: `feat/037-load-engine`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner ratified the load engine
proposal on 2026-12-26: relative load inside the single
exercise, percent steps by load class, double progression,
first impossible recalibrates, new exercise prior with a
calibration session. Percent steps ratified at 2.5, 5, and
5-7.5 by class.

**Input**: the same push or pull pattern carried an impossible
15 kg and an acceptable 47 kg in one session, and an
impossible 25 kg beside an acceptable 56.5 kg. Categorizing
load by traction or press is therefore wrong: the determinant
is the exercise with its equipment and the muscle mass it
moves, and the correct unit is relative load inside the single
exercise with progression in percent. Literature: Nuzzo 2024
and Haugen 2023 on load prescription, ACSM progression of
2-10 percent, Plotkin 2022 on double progression. Current
defects: the load node invents kilograms without bodyweight
or exercise history, an OK rating anchors nothing, easy is
ignored, impossible discards the exercise instead of
recalibrating it, a 2.5 kg step floor makes the percent step
inverse to load and breaks the ACSM ceiling under 25 kg, and
the progression target weight is advisory in the prompt.

## Absolute principle

Knowledge is defined only in the knowledge/features database.
The rest of the ecosystem uses canonical data from that
database directly, or through APIs exposing it to the app. No
custom logic in code, no volatile free-text strings: canonical
IDs, and textual logic lives in knowledge. Code determines
extraction logic only; extracted data references the knowledge
database. A methodology generating a strange workout is fixed
by making the prompt injected through the methodology
knowledge features unambiguous, not by deterministic backend
controls.

This cycle runs the two ratified steps as two internal phases
of one cycle. Phase one anchors the last performed load and
steps in percent; phase two declares the load classes in
knowledge. Splitting them into two pull requests would land
phase one with a hardcoded step, which the principle forbids,
or with an advisory target, which is the defect under repair.
One cycle, one commit, no intermediate state to merge in
order.

Reformulation under the principle:

- Knowledge declares the load classes in
  knowledge/features/load_classes.json: canonical class ID,
  mechanic, primary muscles (the muscle mass trait), exercise
  types (the equipment resistance source), percent step range,
  decrease percent, bodyweight fraction, similar-exercise
  prior fraction, and rounding. The knowledge bootstrap seeds
  them as canonical rows; the backend reads them from the
  knowledge database.
- Knowledge declares the load rules per methodology in the
  work record: rep range and rep increments for double
  progression. The methodology description states the load
  rules in words, including calibration, so the injected
  prompt is unambiguous. Duration methodologies declare no
  load rules and receive no load targets.
- Code extracts only: per-exercise anchor facts from history
  (last performed dose, latest rating, proposed and actual
  dose, impossible count), class matching over the declared
  traits, percent arithmetic with the declared rounding, and
  prior selection over canonical exercise fields. No exercise,
  language, methodology, or domain value is hardcoded; rating
  IDs are the canonical feedback vocabulary, and the rating
  semantics statement stays declared in every methodology
  record (cycle 035).
- The extracted target is injected into the load prompt as an
  exact weight and rep count per exercise. Code never rewrites
  the emitted load after generation; a strange load is fixed
  by the unambiguous prompt, not by a backend control.

## Requirements

- An OK rating anchors the last performed load. Double
  progression: reps rise first inside the declared rep range,
  then load steps by the class percent and reps reset to the
  range floor.
- Easy progresses faster than OK; too easy steps the load at
  the top of the class percent range. Easy is never ignored.
- A first impossible rating recalibrates: the exercise stays,
  the target drops by the declared decrease percent from the
  performed or proposed dose. A repeated impossible rating
  avoids and replaces, as before. A mitigated rating keeps
  the cycle 035 semantics: anchor at the performed dose, no
  second penalty.
- Percent steps replace the kilogram floor: under 25 kg the
  step stays inside the ACSM 10 percent ceiling, rounding
  included.
- A new weighted exercise receives a prior target: from a
  similar performed exercise (same primary muscle and
  mechanic, same equipment first, then same exercise type)
  scaled by the declared prior fraction, else a declared
  fraction of bodyweight by class. The first session is a
  calibration session at the rep range floor.
- Too hard decreases by the class step; two unmitigated
  too-hard sessions still avoid. A stalled deload is
  unchanged. Quality-bad anchors the performed load at fewer
  reps.
- Explicit user programs remain the spec and receive no load
  targets. Warmup and cooldown receive none. Bodyweight and
  duration work receive none.

## Out of scope

App UI, dedicated machine audit, per-gym stack increments,
bodyweight-exercise progression.
