# Lifecycle harness: backend as-is, no duplicated semantics

## Status

Proposed. Draft with cycle 051, pending ratification by the
repository owner.

## Context and Problem Statement

The lifecycle simulation measures accumulated product behaviour
over a simulated life. Its first pilot produced findings the
harness manufactured itself: a flattened adapter discarded the
block rest, an oracle formula re-derived served duration, and
the completion submitted one of the two feedback channels the
app collects. Every duplicated product semantic inside the
harness is a false-positive surface: it drifts from the product
and then reports the drift as a product defect.

## Decision Outcome

The harness uses the Vigor backend as-is wherever possible and
carries no product logic of its own. Served structures travel
whole; duration, effective rest, load-class matching and the
feedback vocabulary come from backend types and accessors, or
mirror the app shape exactly where the app owns it. Duplicated
semantics found in the harness are removed, not repaired in
place. What remains harness-owned is only what the product
cannot state: the latent profile and body, the actor, event
budgets, the health generator, and longitudinal measurement
over backend values.

Run evidence persists the full served structure for offline
replay. Run knowledge comes from the prebuilt knowledge image
at the launch code; a local embedding bootstrap is never a run
step.

## Consequences

A harness finding is a product finding or a latent-model
finding, never a transcription finding. Backend accessors gain
a second consumer, so their semantics stay single-sourced.
Evidence files grow by the served structure. The boundary in
decision 0012 stands; this record states the fidelity rule
inside it.
