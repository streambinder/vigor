# Plan: cycle 037 load engine

Phase 1, anchoring and percent steps:

1. History extraction: per-exercise anchor facts (last
   performed dose, latest rating, proposed and actual dose,
   unmitigated impossible count) ride the history result.
   OK and easy emit progression signals; a first impossible
   recalibrates instead of avoiding; the decision-model
   progression question and the kilogram step floor are
   removed, the rating rule is declared in knowledge text.
2. Load extraction: one exact target per selected weighted
   work exercise, computed from the anchor, the rating, the
   declared rep range, and the class percent step with
   declared rounding. Double progression reps first, then
   load. The target renders in the load prompt as an exact
   weight and rep count; nothing rewrites the emitted load.

Phase 2, load classes in knowledge:

1. Knowledge: load_classes.json declares the classes by
   mechanic, primary muscles, and exercise types, with step
   range, decrease percent, bodyweight and prior fractions,
   and rounding. Methodology work records declare rep range
   and rep increments; descriptions state the load rules and
   calibration. The bootstrap seeds and validates the class
   rows as canonical schema.
2. Plumbing: the service reads the class rows from the
   knowledge database and hands them to the generation
   request; a read failure degrades to no targets and never
   blocks generation. New-exercise priors read similar
   performed exercises over canonical fields, else bodyweight
   by class.
3. Regressions: OK anchors, easy progresses, first
   impossible recalibrates and stays, percent step under
   25 kg inside the ceiling, new exercise prior and
   calibration, double progression reps then load, shipped
   knowledge class assertions.
4. Verify: backend and knowledge tests with the coverage
   gate, local generation proof through Limen, branch CI
   green on the exact head before the PR.
