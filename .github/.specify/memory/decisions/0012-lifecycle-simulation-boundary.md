# Lifecycle simulation: the LLM proposes, the engine disposes

## Status

Accepted. Ratified by the repository owner on 2026-12-29 with
cycle 046.

## Context and Problem Statement

One-shot generation scenarios do not test what accumulates over
months: history, feedback, fatigue, proficiency, readiness, and
progression. A fully deterministic fake user becomes a fixed case
that development can fine-tune against. A fully free LLM user
invents health numbers, writes state directly, and grades itself.

## Decision Outcome

Starting profiles are deterministic and hand-coded. An actor LLM
interprets one profile and proposes structured life intentions. A
deterministic engine validates and quantifies those intentions
into body, health, fatigue, execution, feedback, and environment
state. Vigor generates readiness and trainings through the real
service paths. A deterministic oracle measures the trajectory.
Exploration is random; a discovered defect freezes as a recorded,
replayable life.

The simulation lives in a dedicated root module, runs manually,
and never runs in CI. Unit tests of the deterministic code follow
the normal CI and coverage rules. The only production seam is an
injectable domain clock, additive and behaviour-preserving by
default. The actor is a dedicated volatile model with no owner
memory and no tools; provisioning it is a fleet step for the
owner.

## Consequences

A run needs an isolated user database, because fake-time
partition maintenance drops partitions older than fake today
minus retention. Provider failures fail loud; the stub actor and
fake adapter are explicit test doubles, never fallbacks, and are
labelled in every manifest. Resume and extension land after the
one-month pilot signal is reviewed.
