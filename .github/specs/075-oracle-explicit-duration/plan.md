# Plan 075: oracle explicit-program duration

1. `backend/llm/pipeline/types.go`: `ExerciseSelection`
   gains the code-written `explicit_program` record beside
   the effective block shape record, with the absent-means-
   not-explicit reading stated.
2. `backend/llm/dag.go`: the DAG selection path writes the
   explicit flag onto the selection before its first
   persisted marshal, so every later re-marshal carries the
   same record. `backend/llm/finalize.go`: harness
   finalization clears the flag over whatever the draft
   carried, beside the effective shape record. No served
   structure, copy or duration changes.
3. `lifecycle/oracle/oracle.go`: `Version` 3 to 4 with the
   comparability note; `Input.ExplicitProgram`;
   checkDuration exempts explicit sessions from
   `duration_out_of_band`, records
   `explicit_duration_ratio` and `explicit_program_count`
   for the class, and keeps `duration_ratio` for
   non-explicit sessions only. Package comment states the
   exemption semantics.
4. `lifecycle/engine/engine.go`: `Served.ExplicitProgram`
   carried into the oracle input unchanged.
5. `lifecycle/vigor/vigor.go`: the real adapter reads the
   explicit flag from the trajectory selection step in
   `served`, in the same parse as the cycle 072 type
   exemptions, before the replay copy drops the
   trajectory. An absent or unparsable step reports not
   explicit.
6. `lifecycle/actor/actor.go`: the system prompt states
   the duration coherence rule for a complete written
   program; the intention schema comment says the same.
   Validation is unchanged: train days keep a duration.
7. Tests: oracle regression in the day-21 form (explicit
   ratio 0.28 exempt with the separate metric, identical
   non-explicit session flagged, version 4); adapter
   extraction fixture; explicit DAG selection record and
   harness clearing fixtures; actor prompt coherence
   assertion; engine plumbing through the fake adapter
   shape unchanged.
8. Formatters, lint, coverage at least 90% on touched
   surfaces (lifecycle and backend module gates), one
   signed commit, PR stacked on
   `feat/074-feasible-block-shape` unless it has merged,
   CI green on the exact head. No merge, no deploy, no
   lifecycle rerun in this cycle.
