# Scheda generation is a fixed mode beside custom generation

## Status

Accepted. Ratified by the repository owner on 2026-12-27 with
cycle 028, including the Q-001 to Q-010 proposals of the
specification.

## Context and Problem Statement

A user receives a scheda from the gym trainer and wants it in
the app. Schede often carry no loads and no progression. The
custom generation pipeline decides exercises, methodology,
duration and dose per session, and the user prompt wins softly
over guidelines. A scheda is the opposite contract: an external
prescription the user chose to follow, fixed in structure.

## Decision Outcome

Generation offers a choice: a named scheda, or custom
generation. The modes do not mix. Selecting a scheda blocks
time, gym, type, methodology and prompts. The prompt-wins
rule is suspended inside scheda mode only, by the user's
explicit mode choice; deviation is available through custom
generation. The scheda template mirrors the training object
shape, with slot alternatives in disjunction and optional
prescribed weight. Resolution is near-deterministic: the
generator chooses alternatives by exact gym equipment, history
and readiness; the load engine fills and progresses loads;
readiness scales load only, never sets or reps. Exercises are
catalog IDs only, always; free-text exercises never persist.
The first version is the builder only; import paths land later
on the same builder and recap.

## Consequences

A scheda day resolves without the selection, methodology and
coverage steps, at near-zero latency and variance. Safety
feedback still substitutes or skips a slot, with the deviation
recorded against the generation-time snapshot. A generated
workout carries the scheda ID, the day identity and the
snapshot; later scheda edits never rewrite it. The rotation
pointer is the last completed scheda training, never stored
state that can drift.
