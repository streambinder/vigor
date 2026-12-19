# Cycle 024 — tasks

Status: RATIFIED 19/12/2026 by the repository owner, with two
amendments: Q-003 LLM-only authoring, no human review; Q-011 no
manual live purge/backfill, knowledge ships as a pre-bootstrapped
database in the Docker image.

## Phase 0 — Anchor and probe evidence

- [x] Verify spec number 024 is free on `origin/master`
- [x] Record before numbers in the spec: grid anchor, judge blocks,
      copy-truth findings, fact inventory, context inventory
- [x] Record targeted probe outcomes in the investigation and spec
- [x] The repository owner ratifies Q-001–Q-013, with amendments recorded

## Phase 1 — Facts audit ledger

- [x] Audit all 353 facts with disposition and reason
- [x] Remove nutrition and supplement claims from generation set
- [x] Merge duplicate claims; keep distinct same-source claims
- [x] Complete Pelland fractional counting and marginal costs
- [x] Complete Zhang superset subgroup detail
- [x] Draft ratified missing facts with node and limits
- [x] Assign stable slug ID, primary node, secondary nodes,
      applicability, evidence shape, population or limit

## Phase 2 — Context authoring

- [x] Draft methodology context for 9 elements
- [x] Draft goal context for 8 elements
- [x] Draft type context for 5 elements
- [x] Draft flag context for 9 elements
- [x] Draft muscle context for 7 elements
- [x] Split methodology and goal descriptions into recipe/context
- [x] Source-check every factual claim; mark product rules
- [x] LLM-only authoring, no human review (Q-003 as amended);
      record corrections and rejected claims

## Phase 3 — Schema, loader, and validation

- [x] Add canonical context fields to vocabulary models
- [x] Add fact slug, node map, applicability, and evidence fields
- [x] Validate caps, evidence references, ID uniqueness, node and
      area vocabulary, duplicate claims
- [x] Unit tests for schema, loader, and validation failures
- [x] Verify the pre-bootstrapped knowledge database in the Docker
      image carries the new schema and values (Q-011 as amended)

## Phase 4 — Node injection and retrieval

- [x] Replace generic fact retrieval with node-filtered retrieval
- [x] Add pinned core and per-node caps
- [x] Inject compact context into derive
- [x] Inject type context into pick-type
- [x] Inject methodology and goal context into strategy
- [x] Inject muscle and goal context into targeting
- [x] Inject chosen trade-offs into selection and load
- [x] Derive shortlist exercise context from catalog fields
- [x] Map flow facts to flow nodes only

## Phase 5 — Provenance, copy, and judge parity

- [x] Record injected context and fact IDs by node
- [x] Record used context and fact IDs by node
- [x] Add citation paths for strategy and selection; targeting
      records implicit use by choice (decision model, no citation)
- [x] Bubble up used provenance only to final training
- [x] Pass used claims to copy and judge
- [x] Reject or record invalid citations; never emit references
      for injected-but-unused knowledge

## Phase 6 — Measurement repair and targeted cells

- [x] Carry context and node-mapped facts in eval fixture
- [x] Add targeted methodology/superset pairing cell
- [x] Add targeted rest-band cell
- [x] Add targeted compound/isolation selection cell
- [x] Add targeted type-choice and targeting cells
- [x] Add targeted warm-up/static-stretch and minimum-dose cells
- [x] Measure fact citation precision and judge findings per cell

## Phase 7 — Verification and converge

- [x] Targeted cells show named decisions moving as intended
- [x] Full grid against post-023 anchor, Q-006 floors green
- [x] Conflict C1–C10 and composition V1–V4 green, silent wins zero
- [x] Judge first-round and copy-truth rates compared with anchor
- [x] 23-scenario suite 23/23; coverage at or above 90%
- [x] Prompt words, latency, and Jev cost measured by node
- [x] Converge section in spec with final numbers and deviations
- [x] Squash to one signed commit, branch CI green on exact head,
      open PR (merge belongs to the repository owner)
