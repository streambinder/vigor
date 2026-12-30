# Agentic harness for training generation, conditional on a strong model

## Status

Accepted. Defaults ratified by the owner on 2026-12-30 with
cycle 065 ("Ratifico default, completa gate grid+lifecycle
a chunk"): loop timeout 240 s, per-turn timeout 90 s, at most
2 text continuations inside the 12-turn cap, explicit
programs stay on the DAG, turn cap 12, temperature 0.3 with
the declared per-turn token cap. This decision was ratified
by the owner on 2026-12-31 ("Ratifico decisione 0015, mergia
e deploya 065") after the grid and lifecycle gate passed;
merge and deploy ordered the same day.

## Context and Problem Statement

Training generation runs a multi-node DAG. Recent defect cycles
keep fixing blindness between nodes: selection blind to block
shape, retries that do not learn from the gate, explicit
programs without load targets. Each fix is deterministic
plumbing that passes one node what another node already knew.

Cycle 062 measured the alternative, one tool loop driven by the
model with deterministic tools, against the DAG on the same 60
cells, scorer, and decision-model precompute. With the
production model the harness scored 90.91 with zero rejects
against the DAG's 83.12 with three rejects, paired +7.79. With
a lite model the same harness collapsed to 37.72 with 34
rejects, mostly turn-cap loops that never converge. The
decision is about the model, not the provider: the production
model stays whatever production runs.

## Decision Outcome

Standard training generation adopts the agentic harness on the
production model, gated by the full grid and the lifecycle
pilot before cutover. Explicit programs, plan trainings, and
flow keep their current paths until measured. The decision
model precompute and judge stay identical. Tools enforce pool
membership, priced loads, declared shape, and duration;
commit requires zero violations. The transport is the backend
provider client, provider-agnostic, with no provider-specific
code or default.

The adoption is conditional on a strong production model. A
model downgrade, or a provider change to a weaker model,
reopens this decision before it ships: the lite arm is the
evidence of what the loop does without the strength it needs.

## Consequences

Quality rises on the measured evidence; latency roughly
doubles and stays a declared trade-off inside the background
generation budget. The DAG remains the explicit-program path,
so both architectures live in the backend until the explicit
path is measured. Trajectory steps record the tool trace, so
debugging moves from node outputs to the trace. A future
model change is an architecture event, not a configuration
detail, and needs the smoke re-run before it reaches users.
