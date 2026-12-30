# Cycle 060 plan

**Branch**: `feat/060-muscle-provenance` | **Date**: 2026-12-30

**Spec**: `.github/specs/060-muscle-provenance/spec.md`

**Status**: draft, for owner ratification with the spec.

## Summary

Propagate per-muscle provenance from the request boundary to
every surface that narrates the focus. Mirror the declared
provenance pattern of cycle 041. Change labels and prompt
text only. The served program does not change.

## Technical context

- `TrainingGenerationRequest` gains `DeclaredMuscles`, next
  to `DeclaredMethodology` and `DeclaredType`. The service
  captures the form selection before derivation and passes
  it with `DeclaredKnown`.
- One helper splits the focus-driving list into requested
  and inferred muscles. Requested is the declared list plus
  explicit muscle elements from the request part. The DAG
  computes the split right after the derived overlay,
  before element resolution rewrites the derived elements
  and synthesizes muscle elements from the derivation.
- The targeting node receives both lists. Its state renders
  two labelled lines. Its why options carry a requested
  factor and a derived factor, each with its own detail.
  The flow caller passes its user-selected muscles as
  requested and no inferred list.
- The why trail receives both lists. It emits the dominant
  factor line, then the provenance complement: whenever an
  inferred part exists, both parts reach the copy as
  distinct lines. A pure requested focus keeps the current
  single-line behaviour.
- The capacity requested flag recomputes from requested
  muscles, named muscle elements and pin primaries. An
  inferred-only muscle no longer renders as explicitly
  requested in the capacity state. Feedback precedence does
  not change.
- The derived summary muscle segment renders as derived
  muscles. The sanitizer accepts the new segment and the
  legacy one. The copy prompt labels the schema as derived
  from the request and reserves the requested-session
  opening for an explicit program.
- The reservation input gains both lists. A primary books
  under its true tier. Order, counts and fill do not
  change.
- Templates regenerate with the standard code generation.
  No knowledge file changes, so no re-embed.

## Design

Why templates, in the creative copy template:

- Requested: the focus follows the user-requested muscles,
  with the requested list as detail.
- Derived: the pipeline added the inferred muscles,
  inferred from the request and its standing context, not
  explicitly requested, with the inferred list as detail.
- Capacity: the focus follows the remaining weekly capacity
  headroom, without figures.

The copy rules keep the weave-as-given instruction. The
lines now state true premises, so faithful weaving produces
a true description in the description language. Mixed
provenance reads as two facts: what the user asked, and
what the pipeline added with its reason.

## Verification

- Fixture tests for the split: preselected only, named
  element only, inferred only, mixed, gym-part element,
  legacy caller without declared capture.
- Why-trail tests: every dominant factor over a mixed
  focus, pure inferred, pure requested, capacity dominant,
  recovery gated off, no why answer.
- Prompt tests: targeting state lines, why template pairs
  including the derived and capacity factors, copy opening
  rule.
- Reservation test: true tier per primary, same plan shape.
- Summary test: derived segment label and sanitizer.
- Local backend suites with the stub environment, coverage
  gate, formatter and linters. Branch CI green on the exact
  head before the pull request opens. One signed commit.
  Ratification and merge stay with the owner.

## Risks

- Extra why lines lengthen the description input. The
  complement fires only when an inferred part exists.
- A named muscle the extraction misses narrates as inferred.
  That error understates the request instead of inventing
  one, and the inference factor stays true.
- State text changes can shift decision-model votes at the
  margin. Scores and deterministic priority do not change.
