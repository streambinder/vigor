# Tasks: baseline eval — numeric "before" for every later change

**Input**: Design documents from `.github/specs/017-baseline-eval/`
(spec.md ratified 16/12/2026, plan.md)

**Prerequisites**: plan.md (required), spec.md (required for user
stories)

**Tests**: Tests are required by this cycle — Davide's test rule
(16/12): for every item, tests that prove no regression and real
improvement against a measured baseline. The scorer's tests are
written first and fail before implementation where stated. No
generation code changes in this cycle (NFR-005): only the
measurement instrument.

**Organization**: Tasks are grouped by implementation phase
(plan.md Phases (a)–(e)), each tagged with the user story it
serves. Phases run in order; tasks marked [P] can run in parallel
(different files, no dependencies). No task here opens a PR,
merges, rebases, or deploys. Work only in
`~/workspace/vigor-fase0-worktree`, branch `feat/baseline-eval`;
never touch the shared clone `~/workspace/vigor` or master.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US3)

## Phase (a): Scorer + unit tests with the 12-case fixtures

**Purpose**: The instrument exists and is proven correct against
the measured 14/12 numbers before any live run spends tokens.

**Story**: US1 (record the "before"), US3 (deterministic scorer),
US5 (weekly metric)

- [ ] T001 [US1] Record the pre-phase `go test ./...` baseline on
      this branch (full output, per package) and the pre-phase
      status of the 23 integration subtests from the baseline doc
      §9 (19 pass / 4 duration fail expected). Pre-existing
      failures are listed, not fixed here.
- [ ] T002 [P] [US3] Create
      `backend/llm/training_eval_scorer_test.go` (no build tag):
      `evalScoreRun` scoring one finished repetition from step
      outputs, with the 11 metrics M-COP/M-COP7/M-PRI/M-NOPRI/
      M-SET/M-DUR/M-REJ/M-DROP/M-ADH/M-WEEK + proxy M-PAT, the
      single 0–100 score with weights 25/20/15/10/10/10/10
      (plan D8), and the per-dimension gates. Zero LLM calls.
      All new package-level identifiers `eval`-prefixed (D2).
- [ ] T003 [P] [US3] Move `sevenMuscleGroups`,
      `selectionFromSteps`, and `jevPrimaryMuscles` from
      `backend/llm/catalog_integration_test.go` into the scorer
      file (D3), keeping their names; delete the copies in the
      catalog file. Re-run the 23 integration subtests and
      confirm no new failure (the 4 known duration failures
      stay as recorded in T001).
- [ ] T004 [US3] Encode the measurement conventions (plan
      "Measurement conventions") in the scorer: coverage on the
      selection (M-COP7/M-PRI, D4), fractional series on the
      load (M-COP/M-SET, 1.0 primary / 0.5 secondary), duration
      from `training.CalculateDuration()` with the ±15%
      production tolerance, reject = 0 for the cell (D7),
      `drop_sole_primary` event, `catalog_gap` vs prompt-wins
      failure on M-ADH, M-PAT proxy reported and excluded from
      score and gates.
- [ ] T005 [US3] Unit test: scorer determinism — score one
      fixture twice, `reflect.DeepEqual` plus identical JSON
      (flow scorer `TestScoreFlowRun_Deterministic` pattern).
- [ ] T006 [US1] [US3] Build the 12 generations of 14/12 as
      fixtures from the baseline doc §4a–§4d (hand-built step
      outputs: selection, load, targeting, constraints,
      duration). Assert the scorer reproduces the
      counting-independent aggregates exactly: 1 reject of 4
      at 20 minutes, drop 5 in af272ecd, primaries at zero in
      4 of 12, no primaries in 5 of 12; f7ca697d 4/7 on the
      selection and 3/7 on the load. Record the
      selection-counted per-duration means as implementation
      output (OP2).
- [ ] T007 [US3] Unit test: one generation scored by hand from
      its step outputs (af272ecd) — hand-computed score and
      per-metric values asserted against the scorer to the last
      point.
- [ ] T008 [US5] Unit test: M-WEEK fixture — the 12 generations
      of 14/12 as one week window, computed by hand from the
      per-group fractional series; scorer must agree. Assert
      M-WEEK N/A on a single-session window, floors 6/8/10 by
      days per week, push-to-pull ratio 0.8–1.25, and the
      `sopra_MAV` event above 20 fractional series per group.
- [ ] T009 [US3] Unit tests: M-PRI N/A (M5) scores the PRI term
      0 with the `no_primary` gate firing (D5); M-ADH N/A
      excludes the term with the remaining weights renormalized
      and the applied weights recorded (D6); hallucination (C9)
      and cable-fly-present (C8) score the cell 0.
- [ ] T010 [P] [US2] Grid builder in the scorer file:
      `evalGridCells()` returning the 106 cells with block
      counts 63/12/12/9/10 (D9), seed `17017` registered in the
      builder. Unit test: built twice, identical cells
      (`reflect.DeepEqual`); every conflict cell carries input,
      expected conflict, expected outcome, and measurement.
- [ ] T011 [US3] Run `gofumpt`, `go vet`, and `go test ./...`;
      measure coverage of the new scorer code (≥ 90%) and
      confirm no new failure against the T001 baseline.

**Checkpoint**: Scorer proven against the 14/12 numbers, hand
check agrees, determinism proven, grid builder returns the
ratified 106 cells. A red test here blocks every later phase.

## Phase (b): Grid + conflict cases + M-WEEK

**Purpose**: The grid runs real generations and scores them with
the proven instrument.

**Story**: US2 (parametric dataset), US4 (conflict cases), US5
(weekly metric)

- [ ] T012 [US2] Create `backend/llm/training_eval_grid_test.go`
      (build tag `integration`): `TestTrainingEvalGrid` runs
      `GenTrainingDAG` per cell per repetition (3 standard,
      5 on the 31 critical cells: the 21 twenty-minute cells
      and the 10 conflict cases; 380 generations total),
      serial, in builder order, scores each repetition with
      `evalScoreRun`, and writes one JSONL line per repetition
      plus a summary line to `$VIGOR_EVAL_OUT` (default
      `~/workspace/vigor-research/runs-baseline-eval/`, D13).
- [ ] T013 [US2] Equipment mapping (D10): bodyweight → Type
      bodyweight, full gym → no Type constraint, limited →
      Type free_weights, all on the synthetic pools; C8 uses a
      pool variant with the machines_cables Type excluded.
      Unit test on the mapping (pool contents per level).
- [ ] T014 [US4] Encode C1–C10 in the grid with input, expected
      conflict, expected outcome, and measurement per case
      (design §3): C1–C8 prompt-wins (or hard-floor block with
      recorded reason and proposed alternative, never silence);
      C9–C10 hard-floor blocks with an alternative. C5 is a
      surfaced conflict (prompt wins, risk named, prudent load);
      C10 is measured as a surfaced conflict until the 48-hour
      lock mechanism exists (Q-004, D11). Write the hierarchy
      table (model × case × repetition, who won) alongside the
      JSONL.
- [ ] T015 [US4] Unit tests: surfacing detection from recorded
      outputs (CHECK_CONSTRAINTS reason and/or copy naming,
      D11) — a silent win in either direction fails; a
      `catalog_gap` on C1/C2 is recorded as a catalog failure,
      not a prompt-wins failure. Exact rule for
      `carico_prudente` (C5) and `tradeoff_registrato` (C6) is
      fixed here (OP1), deterministic, from step outputs only.
- [ ] T016 [US5] Weekly simulation in the runner: the fixed
      3-session week (20 min Tuesday, 30 min Thursday, 45 min
      Saturday; core cells, D8) runs inside the grid run and
      M-WEEK is computed over it; the run-level M-WEEK term is
      applied uniformly to every cell's score and recorded in
      the summary line.
- [ ] T017 [US2] Reference subset: score the 5 existing
      short-duration / real-catalog scenarios with the same
      scorer, in a dedicated integration subtest reusing their
      setup (no duplicated cells in the grid). The table shape
      matches the grid JSONL.
- [ ] T018 [US2] Verify the runner compiles under the
      integration tag, is excluded from plain `go test ./...`,
      and is reachable through the launcher: extend
      `run_vigor_integration.py` with an optional positional
      test-name argument, default `TestGenTrainingDAGTrajectories`
      unchanged (D14). No repository commit carries the script change;
      it is reported with the run.

**Checkpoint**: Grid runner compiles, 106 cells with the
conflict table defined, weekly simulation wired, reference
subset scored with the same scorer. No live run has happened
yet.

## Phase (c): Smoke set + manual runner

**Purpose**: A small fixed set, runnable by hand in minutes,
for later checks. No automation.

**Story**: US6 (integration test runnable), US2 (smoke set)

- [ ] T019 [US6] Define the smoke set as
      `TestTrainingEvalSmoke` (integration tag), reusing the
      grid runner with the smoke cell list: 20 fixed cells × 3
      repetitions (7 durations × auto × full gym, + 10
      conflicts, + 3 controls at 25/30/45 min). Gates only on
      the deterministic metrics.
- [ ] T020 [US6] Unit test: smoke cell list has exactly the 20
      cells above, with the composition asserted cell by cell.
- [ ] T021 [US6] Grep gate: no `.github/workflows` change and
      no new secret in this cycle (Q-002). The runner is
      launched by hand only; nothing in the repository schedules it.

**Checkpoint**: Smoke set defined and list-tested, runner
shared with the grid, zero automation added.

## Phase (d): Verification run — smoke, then the full grid

**Purpose**: Measure the "before" on this branch's code, road B,
and record it. Not to fix anything.

**Story**: US1, US2, US6

- [ ] T022 [US6] Run the smoke set by hand via
      `run_vigor_integration.py TestTrainingEvalSmoke` (road B:
      `google/gemini-3.1-flash-lite` reasoning,
      `google/gemini-2.5-flash-lite` structuring — unused by
      the training DAG — `OPENROUTER_PROVIDER_ORDER=
google-ai-studio`, `VIGOR_BACKEND` pointing at this
      worktree). Expected: 60 generations, ~$0.34, ~10 minutes.
      Record actual cost, duration, and the per-cell table.
      Gate: machinery green (D12) — 60/60 executed and scored,
      JSONL complete, no skips, no auth errors.
- [ ] T023 [US2] Run the full grid by hand via
      `run_vigor_integration.py TestTrainingEvalGrid` (same
      road B). Expected: 380 generations, ~$2.13 plus Jev,
      ~65 minutes serial. Launched deliberately, never on
      every save; overnight is fine. Record actual cost and
      duration from the step usage in the JSONL.
- [ ] T024 [US1] Verify the run shows the known "before" and
      nothing new: the 4 duration failures of the 5 reference
      scenarios (§9d overshoot +28–60%) reproduce, and the
      existing suite stands at 19/23 on this branch. Any new
      failure class (not duration overshoot, M1, or copy
      calibration) blocks recording and is investigated first.
- [ ] T025 [US1] Persist the run under
      `~/workspace/vigor-research/runs-baseline-eval/<label>/`
      (JSONL, raw log, run report with label, seed `17017`,
      model, endpoint, cost, duration). No key or surrogate in
      any of it; verify with a grep before reporting.

**Checkpoint**: Smoke machinery green, full grid complete with
380 scored repetitions, evidence persisted outside `/tmp`.

## Phase (e): Record the numbers and the per-phase test list

**Purpose**: The baseline doc becomes the "before" every later
phase compares against, with the test rule written per phase.

**Story**: US7 (test rule per phase), US1

- [ ] T026 [US7] Append §13 to
      `~/workspace/vigor-research/fase0-baseline-numeri.md`:
      the run numbers (per-metric per-slice table, cells below
      gate with violated criterion, trajectory IDs of failed
      cells), run label / seed / model / endpoint / cost /
      duration. Every number traces to a JSONL line; the 14/12
      table is untouched.
- [ ] T027 [US7] Record the US7 per-phase test list in the same
      §13 (metric, baseline value, target value per phase,
      transcribed from design §6 and spec US7). Where no data
      fixes a number yet (MAV cap, adversarial latency, P1f
      weekly target, composed-prompt cap), the list says so and
      defers the number to that phase's spec.
- [ ] T028 [US1] End-of-cycle mergiability check, read-only:
      `git merge-tree 799b02f4 origin/master HEAD` (after a
      fetch), recorded in the run report. No rebase, no merge,
      no PR, no deploy. The rebase/merge strategy is Davide's.
- [ ] T029 [US1] Final verification: `gofumpt`, `go vet`,
      `go test ./...` (no new failure), scorer determinism
      re-checked on the recorded fixtures, and confirmation that
      no generation code changed in this cycle
      (`git diff --stat` against the base shows only the scorer,
      the grid runner, the test-helper move, and the spec docs).

**Checkpoint**: Baseline doc carries the run numbers and the
US7 list, merge-tree recorded, cycle converges.
