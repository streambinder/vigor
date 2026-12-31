# Cycle 071: effective block shape for small servable pools

**Feature Branch**: `feat/071-effective-block-shape`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2026-12-31 («Ratifico
069/070/072/071, mergia bottom-up e deploya»). Implementation
was approved by the owner on 2026-12-31 for the dedicated
worktree.

**Input**: lifecycle campaign 2026-12-31, issues I2 (obese
turn-cap part), I5 (shift-worker-nurse), I12 (no-health). The
cycle number is 071; in the linear stack it sits after cycle
072, stacked on `feat/072-oracle-work-type-exemption` (commit
`91a1025f9`, itself stacked on 070, 069, and master `a9d22f71f`
with 068 merged), so the stack merges bottom-up in one line.
Ratified cycle 065 caps do not change: 12 turns, 240 s loop,
90 s per turn, 2 text continuations. The fix is the effective
shape, never the cap.

## Investigation outcome (hypothesis-first)

Mechanism proved from trajectory tool traces on isolated
databases (chunk2-notes, turn-cap section):

- Shift-worker-nurse: servable work pool 2 (bands, home, circuit,
  back/arms/core). Validate violations dominated by
  `block shape: holds 2, outside declared 6-10`; 35 validate,
  52 search, 8 commit attempts across 9 internal failures, no
  commit.
- No-health-calisthenics: pool 1-5, block shape 5 outside 6-10
  dominant.
- Obese-beginner: pool 4-8, blocks of 2 outside 6-10, plus
  duration deviation.
- Slot budget priced 8 slots against a pool of 2.

Root cause: the declared activities-per-block minimum (circuit
6 in knowledge) exceeds the servable distinct work pool, so no
draft can satisfy the shape without duplicates, which validate
also forbids. The model loops, invents modifiers and
methodologies, and dies at the turn cap. The shape is read from
the declared record at every surface: harness prompt rules
(`contextPrompt`), the selection note
(`blockShapeSelectionNote`), the validate gate
(`JudgeInput.ActivitiesPerBlock` in `validateDraft`), the
service gate extraction (`service/training.go`), and the slot
budget (`slotPlan`/`shapeSlotCount`). None of them knows the
pool size.

Duration check (fixture arithmetic, circuit record: shape 6-10,
repeats 2-3, rep range 10-20): pool 2, one block, reps at the
declared maximum 20, rests 10/60, repeats at the declared
maximum 3 gives about 10.5 minutes against a 20-minute request,
47% deviation. The duration scaler can only close that gap by
doubling reps past the declared rep range (`scaleFine` bounds
are relative, not declared-range bounds), so the declared
repeats maximum blocks a declared-range-compliant session.
Widening the effective repeats maximum is therefore part of the
fix, with the fixture as evidence; the repeats minimum does not
move.

## Design

- **One servable-pool computation.** `harnessEnv.servableWorkPool`
  extracts exactly the filtering `search_exercises` applies to
  the work phase: methodology cardio/mobility admission, prompt
  subset, avoid list, exclusions, contraindicated patterns,
  rested primaries; pins always admitted. Search reads it, so
  the pool the model sees and the pool the shape caps on are the
  same set by construction, never two definitions.
- **Shape pool excludes the opener.** A pinned opener sits
  outside the block shape in its own block (gate pinned-only
  exemption, slot budget opener ride-outside), so it does not
  count toward the shape pool or the slot cap. Non-opener pins
  count: they are stations inside shaped blocks, admitted by
  search even when contraindicated. Favorites outside the work
  pool do not count: validate admits only pool selections, and
  finalization fills only from the filtered pool, so a favorite
  the pool does not carry can never become a station.
- **Effective activities per block.** With declared range
  `[min, max]` and shape-pool size `P > 0`: effective range is
  `[min(min, P), min(max, P)]`. Pool 2 under circuit gives 2-2;
  pool 8 gives 6-8; pool 10 or more leaves 6-10 unchanged. An
  undeclared shape (max 0) and an empty pool change nothing:
  empty pool already fails loud as degenerate.
- **Effective repeats maximum.** Only when the shape actually
  capped (`P < min`) and the declared repeats maximum is above
  1: effective maximum is `ceil(declaredMax * min / P)`, the
  station-visit preserving bound (circuit pool 2: 2-9; pool 4:
  2-5; pool 5: 2-4; supersets pool 1: 3-8). Minimum unchanged.
  A repeats range fixed at 1 (time-cap semantics) never widens.
  Prompt repeats caps intersect after the effective range, so a
  user cap still wins.
- **Shared everywhere the shape is read.**
  - Harness prompt rules render effective
    `activities_per_block`, effective `repeats`,
    `servable_pool`, and the declared range when capped; the
    selection note states the effective shape, the pool size,
    and that no further stations exist to search for, with
    repeats as the volume lever.
  - Validate gate receives the effective range and effective
    repeats (prompt-cap intersected); the violation names the
    effective range.
  - Slot budget caps at the shape-pool size before whole-block
    rounding on the effective shape: priced 8 against pool 2
    becomes slot count 2, opener still outside.
  - Finalization records the effective shape, repeats, and pool
    size on the selection step (`EffectiveBlockShape`); the
    service gate extraction reads the record, so service and
    validate judge the identical range. The service cannot
    recompute the pool (avoid list, rested primaries, and
    exclusions are generation-internal), so the record is the
    parity mechanism, the same pattern as prompt constraints
    and load targets. No record (explicit program, old
    trajectory) leaves the declared extraction standing;
    explicit programs stay exempt as today.
  - Duration scaler maximum repeats reads the effective range
    in finalization and in the service prepare, so scaling
    never buys duration past the effective shape.
  - DAG selection/load notes: standard generation is the
    harness; the DAG nodes run only explicit programs, where
    the shape note is already empty and the load shape zero.
    The load node still extracts the effective shape from the
    selected work count and the selection note from its
    filtered pool, so a revived non-explicit DAG path reads the
    same helper instead of the declared record.
- **Gate stays generic.** `DeterministicGate` keeps checking
  the caller-extracted range; only the extraction changes, the
  same form as the rest step. No methodology, exercise, or
  language is named in code: ranges come from knowledge, the
  pool from data.

## Regression rule

Single-generation replicable, so one integration regression,
red before and green after, plus unit coverage:

- Pool 2, declared shape 6-10, repeats 2-3, 20 minutes: draft
  with one 2-activity block at repeats 6 validates with zero
  violations and commits through the tool state. Before the
  fix the same fixture violates block shape 2 outside 6-10 and
  repeats 6 outside 2-3.
- Wide pool (10+) leaves shape, repeats, and slot budget
  unchanged; pool 8 caps only the maximum.
- Slot budget priced 8 against pool 2 caps to 2.
- Prompt rules and selection note declare the effective shape
  and pool size when capped.
- Opener plus 2 stations: effective shape 2-2, opener block
  exempt, slot count 2.
- Favorite outside the pool does not raise the effective
  minimum; contraindicated non-opener pin inside the pool
  counts.
- Recorded effective shape round-trips from the selection step
  to the service extraction; prompt repeats cap still narrows.

## Out of scope

- No change to ratified harness caps (12 turns, 240 s, 90 s,
  2 continuations). If the fix proves insufficient on rerun,
  a cap proposal returns with that evidence, separately.
- No lifecycle rerun in this cycle; the parent reruns
  shift/no-health/obese after merge bottom-up.
- No knowledge change: declared ranges stay as ratified data.
