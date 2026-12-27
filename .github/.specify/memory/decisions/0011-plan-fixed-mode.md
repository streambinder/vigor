# Plan generation is a fixed mode beside custom generation

## Status

Accepted. Ratified by the repository owner on 2026-12-27 with
cycle 028, including the Q-001 to Q-010 proposals of the
specification.

## Context and Problem Statement

A user receives a plan from the gym trainer and wants it in
the app. Plans often carry no loads and no progression. The
custom generation pipeline decides exercises, methodology,
duration and dose per session, and the user prompt wins softly
over guidelines. A plan is the opposite contract: an external
prescription the user chose to follow, fixed in structure.

## Decision Outcome

Generation offers a choice: a named plan, or custom
generation. The modes do not mix. Selecting a plan blocks
time, type, methodology and prompts. Gym is not a plan
property: exercises are prescribed, and at equal exercise
the weight is the same regardless of gym. The prompt-wins
rule is suspended inside plan mode only, by the user's
explicit mode choice; deviation is available through custom
generation. The plan template mirrors the training object
shape, with slot alternatives in disjunction and optional
prescribed weight. Resolution is near-deterministic: the
generator chooses alternatives by history
and readiness; the load engine fills and progresses loads;
readiness scales load only, never sets or reps. Exercises are
catalog IDs only, always; free-text exercises never persist.
The first version is the builder only; import paths land later
on the same builder and recap.

## Consequences

A plan day resolves without the selection, methodology and
coverage steps, at near-zero latency and variance. Safety
feedback still substitutes or skips a slot, with the deviation
recorded against the generation-time snapshot. A generated
workout carries the plan ID, the day identity and the
snapshot; later plan edits never rewrite it. The rotation
pointer is the last completed plan training, never stored
state that can drift. The plan template is user-owned and
shares by link and imports as an independent copy. A
plan-generated training shares and claims like a custom
training; plan state strips from the public training share
view and from the claimed copy.
