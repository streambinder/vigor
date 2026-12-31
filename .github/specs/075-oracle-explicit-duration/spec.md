# Cycle 075: oracle explicit-program duration

**Feature Branch**: `feat/075-oracle-explicit-duration`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2027-01-01 («Ratifico
073–077, mergia bottom-up e deploya»).

**Input**: lifecycle campaign 2026-12-31, advanced duration
chunk (`chunk4-duration-advanced.md` in the campaign
evidence). Stacked on cycle 074
(`feat/074-feasible-block-shape`, commit `ef1a26d35`, itself
stacked on 073 on master `eec323a53` with 069-072 merged);
merge bottom-up. If the stack lands on master first, rebase
and declare the new base.

## Investigation outcome (hypothesis-first)

The hypothesis was a harness, scaler or oracle-estimate
defect: advanced sessions served far below the requested
duration. The campaign evidence rejects it. In the rerun
070 advanced run, `duration_out_of_band` fired 6 times with
served/requested ratios 0.28-0.73, and every collapsed
session carries the explicit-program fingerprint: the actor
wrote a complete program in the prompt (three or more
sets-by-reps schemes; schema 0 sessions stayed at ratio
0.86-1.01) while declaring `duration_min` 75-90 from the
profile range, incoherent with the program written. A
literal 4-exercise, 14-15-set program lasts 24-57 minutes,
not 85.

The product then does what its design says. The derive
classifies the prompt as an explicit program, and an
explicit program carries its own session length: the
requested duration neither scales nor bounds it. No harness
loop, no duration scaler, no duration validation runs on
that path, by the ratified explicit semantics. The oracle
and the product share the same duration measure, replicated
exactly on all 22 sessions, so the estimate is not the
defect either. Readiness and demand do not separate the
collapsed sessions from the in-band ones, so the collapse
is not a readiness brake or intentional under-challenge.

The defect is the measurement, plus the actor input. The
oracle does not know the session was explicit, so it flags
designed behaviour as an anomaly: the same family as the
work-type mismatch cycle 072 exempted. And the actor
declares a duration its own written program contradicts.
The fix is lifecycle and oracle, with one minimal product
record so the classification is observable; no served
generation changes and the explicit semantics stand.

One boundary fact shapes the record. The effective
explicit flag is not persisted today: the derive step
records the decision answer, but the product flag also
requires matched movements, so reading the answer alone
would exempt sessions the product never treated as
explicit. The selection step is where the other
code-written records already ride (conflicts, survivals,
effective block shape), and the adapter already parses it.

## Design

- **Explicit record, code-written.** `ExerciseSelection`
  gains `explicit_program`, written by code over whatever
  the draft carried, like the effective block shape record:
  the DAG selection path records the same explicit flag
  that kept the session off the harness and the scaler, and
  harness finalization clears it, because a harness session
  is never explicit. Absent means not explicit, which also
  reads every trajectory recorded before the record
  existed. The record rides the trajectory selection step
  only; the served training, its copy and its duration are
  unchanged.
- **Adapter and plumbing.** The real adapter reads the
  explicit flag from the selection step record in the same
  parse that extracts the cycle 072 type exemptions, before
  the replay copy drops the trajectory, and reports it as
  `Served.ExplicitProgram`. The engine passes it to the
  oracle input unchanged. The fake adapter reports none, so
  hermetic runs keep the strict duration check. An absent
  or unparsable step reports not explicit, matching the
  backend step readers.
- **Oracle semantics.** An explicit session is exempt from
  `duration_out_of_band`: the program wins over the
  requested duration by design, so the band judges only
  sessions the product scaled to the request. The ratio is
  still measured, under its own metric:
  `explicit_duration_ratio` beside `explicit_program_count`
  (1 on an explicit session, 0 otherwise), and an explicit
  session carries no `duration_ratio`, so duration means
  never mix the two classes. A non-explicit session keeps
  `duration_ratio` and the band exactly as before. With no
  requested duration neither ratio is recorded and no
  anomaly fires, as before; the count still records the
  class.
- **Measurement change, declared.** Oracle version bumps
  3 to 4. `duration_out_of_band` counts and `duration_ratio`
  means under version 3 are not comparable with version 4
  for the explicit class; every other metric keeps its
  definition. History is not rewritten: recorded runs keep
  their version 3 counts, and their trajectories carry no
  explicit record, so the class cannot be reconstructed
  from old evidence alone.
- **Actor coherence.** The actor system prompt states the
  coherence rule in the existing vocabulary: when the
  prompt writes a complete program, exercises with sets
  and reps or durations for the whole session,
  `duration_min` is the estimate of that program's length,
  not the usual session length; to get the full usual
  duration, part of the session stays unspecified in the
  prompt. The schema keeps requiring a duration on train
  days: omitting it would only fall back to the profile
  midpoint in the engine and the product requires a
  duration, so the coherent estimate is the minimal form,
  and the requested duration stays on record for the
  separate explicit ratio.

## Decision options not taken

- **Product conflict record**: an explicit program far
  under the requested duration surfaces a visible conflict
  in the copy without altering the program. It touches
  product surface and copy semantics; it is not in this
  cycle and stays open for the owner.
- **Binding duration for explicit programs**: fill or
  scale the literal program up to the requested band. It
  contradicts the ratified explicit semantics, the program
  wins, so it is a product decision for the owner, not a
  fix, and nothing here prejudges it.

## Regression

Single-generation replicable, per the standing rule. Oracle
fixture in the advanced day-21 form: a served 24-minute
literal program (four work blocks, schema 5, 4, 3 and 3
sets) against a requested 85 minutes, ratio 0.28. With
`ExplicitProgram` set it counts no `duration_out_of_band`,
records `explicit_duration_ratio` 0.28 and
`explicit_program_count` 1, and carries no
`duration_ratio`; the identical served session without the
flag counts the anomaly, records `duration_ratio` 0.28 and
count 0. Adapter fixture: a selection step carrying
`explicit_program` reports it beside the type exemptions;
absent, unparsable and trajectory-less inputs report not
explicit. Record fixtures: the explicit DAG generation
records the flag on its selection step, and harness
finalization clears a draft that carries it. Actor fixture:
the system prompt states the coherence rule. Red before
the fix: the explicit input and record do not exist and
the ratio 0.28 session flags as an anomaly either way.

## Out of scope

No product semantics change: explicit programs still win
over the requested duration, unscaled and unbounded. No
conflict record in the copy, no binding duration, no
decision on under-challenge, favorite retention or
readiness. No lifecycle rerun in this cycle: the parent
reruns the campaign profiles after merge bottom-up.
