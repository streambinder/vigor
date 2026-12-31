# Plan 071: effective block shape for small servable pools

Implementation, build, and test inside the dedicated worktree
approved by the owner on 2026-12-31; spec/plan/tasks landed at
`.github/specs/071-effective-block-shape/` with the change. The
cycle number is 071; in the linear stack it sits after cycle
072, base `91a1025f9` on `feat/072-oracle-work-type-exemption`
(itself stacked on 070, 069, and master `a9d22f71f`), merge
bottom-up. No merge or deploy in this cycle.

1. `backend/llm/mechanical.go`: `effectiveBlockShape(work, pool)`
   returns the effective work record (activities range capped
   to the pool, repeats maximum widened by the station-visit
   ratio only when capped and declared maximum above 1) plus
   whether it capped; `blockShapeSelectionNote` gains the
   effective shape and pool size and states both when capped.
   `shapeSlotCount` unchanged, called with the effective work.
2. `backend/llm/harness.go`: extract `servableWorkPool`
   (methodology admission, subset, avoid, exclusions,
   contraindications, rested primaries, pins admitted) from
   `searchExercises`, which reads it for the work phase;
   `shapePoolSize` counts distinct servable work excluding
   opener pins; `effectiveWork(methodology)` pairs the two.
   `slotPlan` caps the slot count at the shape pool before
   whole-block rounding on the effective shape. `validateDraft`
   passes effective activities/repeats to the gate and reports
   pool/effective shape in metrics. `contextPrompt` rules line
   renders effective ranges, `servable_pool`, and the declared
   range when capped.
3. `backend/llm/finalize.go`: finalization reads the effective
   work for the repeats intersection and scaler maximum, and
   records `EffectiveBlockShape` (activities, repeats, pool)
   on the finalized selection.
4. `backend/llm/pipeline/types.go`: `BlockShapeRecord` on
   `ExerciseSelection`, code-written only, omitempty.
5. `backend/llm/judge.go`: `EffectiveBlockShapeFromSteps`
   reads the record from the selection step; gate violation
   wording names the effective range (update the cycle 065
   finalize test assertion accordingly); `JudgeInput` comment
   states the range is the effective caller extraction.
6. `backend/service/training.go`: gate extraction applies the
   recorded effective shape/repeats and scaler maximum when
   present and not explicit, before the prompt-cap narrowing;
   pure helper with a service unit test.
7. `backend/llm/dag.go`: selection note reads the effective
   shape over the filtered pool handed to the node; load node
   extracts effective shape/repeats over the selected work
   count and clamps the repeat guide to the effective maximum
   (`loadRepeatGuide` work-record variant, old signature kept
   as wrapper). Explicit programs unchanged (note empty, shape
   zero).
8. Tests: `backend/llm/effective_block_shape_test.go` with the
   single-generation regression (pool 2, shape 6-10, draft
   block of 2 at repeats 6: validate zero violations, commit
   through tool state; red before on both shape violations),
   wide-pool invariance, slot cap, prompt declaration, opener
   exclusion, favorite-outside-pool, pin counting, repeats
   widening bounds (fixed-1 range unchanged, prompt cap wins),
   recorded-shape round-trip; service extraction test. Update
   `block_shape_test.go` note assertions for the new signature.
9. Formatters (gofumpt, prettier), lint, coverage at least 90%
   on touched surfaces, one signed commit, PR stacked on
   `feat/072-oracle-work-type-exemption`, CI green on the exact
   head before the PR. No merge, no deploy, no lifecycle rerun
   in this cycle.
