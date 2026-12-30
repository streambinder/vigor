# Cycle 060: muscle focus provenance

**Feature Branch**: `feat/060-muscle-provenance`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, defaults as
implemented. A muscle named only in the gym prompt counts as
inferred. Inferred muscles still replace the decision-model
primaries and still override rest and load restraint as
explicit asks. A requested primary keeps the user-muscle
tier protection against a challenge emphasis swap. The owner
ordered merge.

**Input**: a generated session description stated that the
requested session centred on two muscle groups and that the
focus followed the requested muscles. The user had requested
neither group. The owner accepts an engine-chosen focus. The
engine must not attribute its choice to the user, and it must
justify the choice.

## Investigation outcome (hypothesis-first)

The first hypothesis named the why-line detail: the whole
focus list rendered as user-requested. The code disproves the
mechanism and confirms the outcome. The detail is the
request muscle list, and that list is also the focus, because
`resolvePrimaryMuscles` returns it verbatim. The defect sits
upstream, in provenance:

- Three sources fill the request muscle list. The form
  preselects muscles. The derivation infers muscles from the
  request text, the standing prompt and the gym prompt with
  one claim per muscle: the session should emphasize it. An
  exclusive subset narrows the list. The service and the DAG
  then write the result into one field. No source survives.
- Methodology and Type keep declared provenance since cycle 041. Muscles are the one tuning parameter without it.
- Every downstream surface reads the flattened list as a
  user request. The targeting state labels it explicit
  session target. The capacity state marks each group
  explicitly requested. The reservation books each primary
  as a decision-model primary, so the user-muscle tier never
  fires. The derived summary renders a bare muscle segment
  under a requested-program label in the copy prompt.
- The copywriter does not invent the attribution. The why
  template states it, and the copy rules order the writer to
  weave each line as given. The writer renders a false
  premise faithfully.
- A second defect shares the layer. The capacity factor has
  no why template. A capacity-driven focus renders an empty
  why line, so the copy justifies nothing.

The scope is structural. Every prompted generation where the
derivation accepts at least one muscle and the targeting why
choice picks the muscle factor attributes inferred muscles
to the user. A mixed list attributes the inferred part too.

One extraction already separates a named ask from an
inference. Explicit muscle elements quote a verbatim mention
from the request part. A muscle the request names is a user
request. A muscle only the derivation claim accepted is an
engine inference, even when a synergist makes it sensible.

## Requirements

- FR-001: the request carries declared muscle provenance,
  captured before derivation, next to declared methodology
  and Type. Callers without the capture keep the legacy
  entry-field reading.
- FR-002: the focus-driving muscle list splits per muscle
  into requested and inferred. Requested means preselected
  in the form or named by an explicit muscle element from
  the request part. Every other muscle in the list is
  inferred. The split computes before element resolution
  rewrites the derived elements.
- FR-003: only requested muscles may render as requested,
  in the targeting state, the capacity state, the why
  trail, the derived summary and the copy prompt.
- FR-004: inferred muscles render as an engine choice with
  its real factor. The derivation inference from the
  request and its standing context is that factor. When
  another factor drives the targeting choice (goals,
  capacity headroom, history, constraints, recovery), that
  factor line stands and the provenance lines still
  distinguish the requested part from the added part.
- FR-005: mixed provenance always reaches the copy as two
  distinct lines, whichever factor the decision model picks
  as dominant. The copy can then state what the user asked
  and what the pipeline added, and why.
- FR-006: the capacity factor renders a why line. It names
  the remaining weekly headroom without technical figures.
- FR-007: the reservation record names the true tier per
  primary: user muscle, derived muscle, or decision-model
  primary. Booking order and counts do not change. A derived
  muscle keeps the exact booking behaviour its old label
  carried. A requested primary gains the protection the
  user-muscle tier always declared: a challenge emphasis
  swap no longer displaces its sole exercise.
- FR-008: the copy prompt stops priming a requested-session
  opening from a derived schema. Only an explicit program
  opens as the requested session. Derived choices never
  narrate as requested.
- FR-009: the same muscles drive targeting, reservation and
  selection. Labels, state text and narration change. The
  one program-visible consequence is the FR-007 protection
  of a requested primary, recorded as an open decision.
- FR-010: no knowledge change, no domain or language
  hardcoding, no deterministic copy guard, no fallback.
  Prompt text lives in the dedicated templates.

## Rejected alternatives

- Prompt-only wording in the copy template. The premise
  stays false in targeting, capacity, reservation and the
  summary, and the next surface re-inherits it.
- Extending the adversarial copy-truth criterion to false
  attribution. That criterion excludes narration about why
  a choice was made by design, and its state carries no
  provenance. A copy retry would fight the weave-as-given
  rule without the facts to rewrite honestly. Provenance
  first; a judge extension is a later, separate decision.
- Restricting the derivation claim to muscles the request
  names explicitly. That changes the served program for
  vague requests and needs its own data validation.

## Success criteria

- A fixture generation with no preselection and no named
  muscle element produces no requested-muscle claim in the
  targeting state, the why trail or the copy prompt. The
  inferred line names the added muscles and their factor.
- A mixed fixture produces both lines, each with its own
  muscle list, under every dominant factor.
- A preselected or named-muscle fixture keeps the requested
  line with exactly those muscles.
- A capacity-dominant fixture renders a non-empty capacity
  why line.
- Unit coverage stays at or above the 90 percent gate.
  Fixtures are synthetic. No production data, no current
  date.

## Open decisions for the owner

- Inferred muscles still override rest and load restraint
  as explicit asks in the feedback derivation, and still
  replace the decision-model primaries. This cycle makes
  the narration true and leaves both behaviours standing.
  Changing either is a product decision with program
  impact.
- A muscle named only in the gym prompt counts as inferred
  here, because it is a standing instruction, not the
  request of the day. Ratification can move it to requested.
- The copy-truth judge extension stays out, per the
  rejected alternative above.
- The FR-007 protection of a requested primary against a
  challenge emphasis swap. Ratification can keep the old
  displacement behaviour instead, at the cost of a record
  label that does not mean what the tier declares.

## Out of scope

- Derivation claim semantics and thresholds.
- Targeting scores, reservation order, selection, load.
- Knowledge content and re-embedding.
- Methodology and Type provenance, already recorded.
