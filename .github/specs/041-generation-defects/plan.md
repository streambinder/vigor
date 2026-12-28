# Cycle 041 plan

One cycle, one pull request, one signed commit. Generic
extraction over declared knowledge fields only; no knowledge
data change, so no re-embed.

## Backend

- `model.Training` gains the transient declared repeat maximum,
  extracted beside the rest step in the DAG and in service
  validation. `scaleRepeats` caps work blocks at the declared
  maximum when one is declared; phase blocks keep the relative
  cap. The opener rebalance respects the same maximum.
- `llm.JudgeInput` gains the declared activity-count and repeat
  ranges, extracted in service generation and refine beside the
  sibling fields. `DeterministicGate` verifies work blocks
  against both ranges and verifies pinned presence and opener
  position/duration. Explicit programs and undeclared ranges
  exempt; pinned-only blocks exempt from shape.
- Reservation load-survival generalizes the challenge-emphasis
  selection lookup to every filled record without an exercise
  ID.
- `pipeline.ConflictRecord` gains the user's mention and the
  muscle identity. The coverage-reservation record fires only
  for muscle-only exclusions. The sentence renderer dispatches
  on kind and winner before opponent, renders the mention, and
  never interpolates the internal reason. Records reconcile
  against the final load before the copy reads them; the
  creative selection filters to programmed exercises and the
  copy targeting drops uncovered primaries.
- Same-rank exclusion bans the pin, aligning resolution with
  the gate. Derived muscle and methodology elements contradicted
  by an exclusion do not join.
- A lower-rank opener element is absorbed by the higher-rank
  opener choice: the gym opener rule stays on, today's explicit
  machine pick fills it inside the session and duration, and
  the gym reading stays unchosen instead of demoting into the
  session. The gate reads the higher-rank element's minutes
  when one exercise is asked at two ranks.
- The generation request carries declared methodology/type
  provenance from the service; the why-trail preselected factor
  reads declared values only when the service supplied them.
- Load-class read failure or an empty class table fails the
  generation loud. The load-target catalog includes the element
  and pinned catalogs.
- The load prompt renders the declared activity and repeat
  ranges beside the target rounds, extracted generically.

- `servedMuscles` derives the impacted-muscle labels as the
  sorted union of the served work exercises' catalogued
  muscles, reading the work, element, and pinned pools in
  generation and the same helper in refine.

## App

- The modal warmup/cooldown toggle persists through the
  existing preferences service, mirroring Settings.
- The toggle hides during calibration, like the default-prompt
  toggle.
- Exercise cards render every catalogued muscle instead of the
  first two, in the training and shared-training screens.

## Verification

- Regression tests per defect: scaler cap and convergence,
  gate shape and pin presence, reservation survival,
  exclusion and hard-floor copy rendering, conflict
  reconciliation, same-rank exclusion, derived-element
  contradiction, provenance, load-target catalog coverage,
  modal persistence and calibration hiding, gym opener plus
  explicit machine choice plus named pins together.
- Backend and knowledge suites with the coverage gate, app
  analyze and tests, formatters, branch CI green on the exact
  head before the pull request opens.
