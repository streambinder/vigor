# Oracle scale: capacity on the difficulty scale, versioned measurement

## Status

Accepted. Ratified by the repository owner with cycle 061 on
2026-12-30.

## Context and Problem Statement

The lifecycle demand ratio divided catalog difficulty by latent
capacity and a skill multiplier. Difficulty semantics already
price demand at a reference dose for a trained reference user,
skill included, so training entered the ratio twice and the
adaptation band was unreachable for trained profiles. Challenge
rates, soreness and still-sore reporting stayed dead, and the
oracle reported harness artifacts as product findings. A scale
change also breaks comparability with earlier runs unless the
measurement carries a version.

## Decision Outcome

Latent capacity is effective capacity on the difficulty scale:
a trained reference user sits near 50, and the average catalog
exercise at reference dose scores about 0.8 for that user.
Declared capacities state this directly; no skill multiplier
re-derives it. The oracle measurement is versioned, starting at
version 2 with cycle 061; version 1 is every earlier run, which
carries no version field. Manifest and report state the
version. Demand ratios, challenge rates and soreness values
are not comparable across versions. A future scale change
increments the version and states the meaning migration in its
spec.

## Consequences

Calibration changes are explicit and auditable: declared data
moves, the version moves, and old evidence keeps its meaning.
Findings compare only within one version. The harness still
measures outputs and duplicates no product semantics; the
latent body remains the simulated user the product cannot
state.
