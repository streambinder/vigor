# Cycle 052 plan

Declare the constraint schema in
`knowledge/features/prompt_constraints.json`: subset modes,
cap kinds with their unit semantics, and the precedence
order. A knowledge test guards the declaration against the
code vocabulary, the same pattern as the contraindication
declaration.

Extraction reads the schema shape: muscle elements carry
`scope`, and a `caps` array carries kind, maximum, verbatim
mention and source part. Validation is generic: known
kinds and modes, plausible maxima, mention present in its
part, higher rank wins a conflicting cap of the same kind.

Code derives one structured constraint record from the
elements and caps. An exclusive subset scopes the
reservation tiers and the soft threshold, narrows the work
pool to subset primary work plus pins, and records a pin
outside the subset as a declared win. Emphasis books
through the user-muscle tier with global coverage intact.
Caps intersect the declared methodology ranges before the
load node, the duration scaler and the gate read them; a
cap below the declared minimum collapses the range and
records the conflict. The selection step records the
constraints; the deterministic gate violates subset and
cap breaches so the existing correction loop repairs them.

Regressions cover exclusive respected, emphasis
non-exclusive, cap inside the range, cap below the
minimum, conflicting caps across ranks, no-prompt
unchanged, and coverage booked inside the subset. Verify
with backend and knowledge suites locally, then branch CI
on the exact head before the pull request opens. Knowledge
re-embed runs on master only. One signed commit, spec and
implementation together.
