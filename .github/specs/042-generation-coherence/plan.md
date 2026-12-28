# Cycle 042 plan

One cycle, one pull request, one signed commit. Knowledge
declarations carry the rules; code extracts declared fields
only. Knowledge data changes, so the knowledge image rebuilds
and re-embeds on merge as designed in cycle 032.

## Knowledge

- Eleven Stretch-pattern exercise records declare
  `is_mobility: true`, matching the eligibility the pattern
  already describes. Dynamic Mobility-pattern records stand.
- One pinned fact, primary SELECT_EXERCISES, secondary
  PROGRAM_LOAD, declares tier coherence as a stimulus test.
  The acute-stretching fact unpins to relevance ranking so
  selection keeps a semantic slot inside its cap:
  near-failure reachable inside the methodology rep range,
  harder same-muscle alternative preferred over unloaded
  isolation that cannot reach it. Reference and evidence
  fields mirror the proximity-to-failure fact it derives from.
- A knowledge test asserts every Stretch-pattern record
  declares `is_mobility`, derived from the catalog itself.

## Backend

- `cleanupLoad` reads the selection beside the pools: a
  mobility exercise not selected as work is removed from a
  work routine and recorded, closing the phase-migration leak
  while mobility work the selection placed stands. Invented
  and duplicate removal keep their union-pool semantics.
- The load system prompt states that an exercise never moves
  to a different phase than selected. The selection system
  prompt binds each pool to its phase and replaces the
  difficulty tie-breaker demotion with the coherence rule
  pointer.
- The load user prompt renders the declared difficulty marker
  on each exercise line, extracted from the same pool metadata
  maps that already carry mode and weighted flags, element and
  pinned catalogs included. Templates regenerate through the
  existing codegen; generated files stay committed.

## App

- The feedback modal renders the exercise name read-only in
  the actuals rows. Name controllers go; a rename stored by
  an earlier version is carried through the draft unchanged,
  so re-saving feedback preserves historical records while no
  new rename can be created. Backend contract untouched.

## Verification

- Regression tests per defect: phase-aware load cleanup
  (mobility exercise in work removed, in cooldown kept,
  mobility-pool work kept), load prompt difficulty rendering
  and phase rule, selection prompt coherence wording, pinned
  fact survival at the selection cap, Stretch-pattern
  eligibility over the catalog, feedback draft preserving a
  stored rename and emitting none for an untouched activity.
- Backend and knowledge suites with the coverage gate, app
  analyze and tests, formatters, branch CI green on the exact
  head before the pull request opens.
