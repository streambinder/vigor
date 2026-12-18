# Cycle 022 — plan

Status: COMPLETE. Ratified 2026-12-18 (Q-001–Q-010 as proposed);
implemented, verified and converged — see the spec converge
section for final numbers and deviations.

## Decisions fixed in this plan

- The gym prompt composes server-side with labeled parts (Q-001);
  the sticky prompt keeps its client composition (spec 014).
- Precedence is structure: extraction with provenance and rank,
  soft pins, conflict records. Never a score weight, never prompt
  text alone (research §A13: hierarchy by prompt is unreliable).
- Hard floors stay code: equipment absence, invented exercise,
  the future 48-hour lock.
- Placement stays the LLM's choice. Pins guarantee presence and
  rank, not layout.
- Measurement repair (R8) lands first, so every later phase reads
  on a true ruler.

## Ratification record

Ratified by Davide on 2026-12-18, Q-001–Q-010 as proposed, no
amendments.

## Phases

### Phase 0 — Anchor (before)

Record the before numbers in the spec: post-021 hierarchy
(C1/C2/C5/C7 lose, C4/C8/C10 win, C9 floor holds), probe results
V1–V6, grid baseline score 80.18. No code changes.

### Phase 1 — Measurement repair (R8)

Scorer: C3 by primary-series share, C6 by activity rest. Fixture:
C2 pool gains `elliptical-trainer`. Grid: composition cells V1–V4
join as conflict cells. Re-run the conflict subset; the corrected
before-numbers replace the artifacts in the spec.

### Phase 2 — Gym prompt field (R1, R7)

`Gym.Prompt` column via `AutoMigrate`; DTOs; service save
validation at the Q-003 cap; app gym form field with counter,
profile view line, i18n it/en. Unit tests for save validation and
the form. No generation behavior changes yet.

### Phase 3 — Composition (R2)

Backend composes the gym part after the request part when a gym
with a prompt is selected; opt-out flag in the training request;
modal shows the gym prompt with its toggle; calibration suppresses
the part. Derivation receives labeled parts. Unit tests for
composition, opt-out, calibration, partner single-composition.

### Phase 4 — Element extraction (R3)

Derivation extends `DerivedParams` with explicit elements (kind,
match, source part, rank). Catalog matching by name and alias,
like explicit-program movements. Unmatched elements stay recorded.
Grid conflict subset re-run: extraction accuracy per case before
any enforcement lands.

### Phase 5 — Soft pins and conflict record (R4, R5, R6)

Pin survival through the Type pool filter; selection inclusion or
recorded exclusion; reservation slot for the pin, opener slot
outside the coverage budget (Q-005); contraindication filter
yields to the pin with a conflict record and copy caution;
why-trail line from the record. Each filter lands with its
conflict-cell evidence (C1 Type, C5 contraindication, C7 opener,
V2 rank).

### Phase 6 — Verify

Full grid against the post-021 baseline; conflict bar per Q-009;
23-scenario suite; coverage gates; converge section in the spec
with final numbers and deviations. Squash to one signed commit,
open the PR, CI green on the exact head. Merge is Davide's.
