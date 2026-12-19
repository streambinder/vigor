# Cycle 024 — plan

Status: DRAFT. Implementation starts only after The repository owner ratifies the
spec and its open questions.

## Decisions proposed in this plan

- Build the narrow version: authored context for 38 small-vocabulary
  elements, derived exercise context for shortlists, and a pruned
  node-mapped fact core.
- Do not author prose context for 1,492 exercises. Catalog fields
  already carry the selection knowledge. Derived context renders
  those fields and invents no claim.
- Split methodology and goal descriptions into execution recipe and
  decision context. One claim lives in one place.
- Filter facts by node before semantic retrieval. Generic retrieval
  to selection and load ends.
- Record injected and used provenance separately. Bubble up used
  provenance only.
- Give copy and judge the same used evidence. Copy never cites
  injected-but-unused knowledge.
- Keep cycle-021 reservations, cycle-022 soft pins, and the
  cycle-023 gate and blocking judge stronger than context and
  facts.
- Repair the eval fixture before claiming improvement. The current
  anchor was measured without facts.

## Phases

### Phase 0 — Anchor and probe evidence

Record before numbers in the spec: post-023 grid mean 85.87,
rejects 0/400, first-round judge blocks 93/400, clean core blocks
19/207, copy-truth first findings 64. Record probe outcomes for no
facts/context, generic facts, node-mapped facts, and structured
context. No code changes.

### Phase 1 — Facts audit ledger

Audit all 353 facts. Each fact receives keep, complete, merge,
archive, or delete; primary node; secondary nodes; applicability;
population or limit; reason. Nutrition and supplement claims leave
generation. Duplicate claims merge. Distinct same-source claims
stay separate. Pelland and Zhang completion text is drafted from
source. Missing facts from Q-005 are drafted only if ratified.

### Phase 2 — Context authoring

Draft context for methodologies, goals, types, flags, and muscles.
Split methodology and goal descriptions into recipe and context.
Check every factual claim against its cited source. Mark product
rules explicitly. Leave unsupported fields empty. LLM-only
authoring, no human review (Q-003 as amended by the repository owner 19/12/2026).
Record corrections and rejected claims.

### Phase 3 — Schema, loader, and validation

Add canonical context and fact identity/mapping fields. Validate
length caps, evidence references, fact ID uniqueness, node
vocabulary, area vocabulary, and duplicate claims in knowledge
bootstrap and unit tests. Additive schema only. No manual live
purge or backfill: knowledge ships as a pre-bootstrapped database
in the Docker image (Q-011 as amended by the repository owner 19/12/2026).

### Phase 4 — Node injection and retrieval

Replace generic fact retrieval with node-filtered retrieval and
per-node caps. Inject context only at selecting nodes, with the
field subset each node needs. Selection and load receive chosen
trade-offs and derived shortlist exercise context. Recovery,
history, and constraints receive mapped facts only.

### Phase 5 — Provenance, copy, and judge parity

Record injected and used IDs by node. Add citation paths where a
node can claim fact use. Treat chosen vocabulary context as used by
choice. Bubble up used provenance only. Pass used claims to copy
and judge. Invalid citations never become references.

### Phase 6 — Measurement repair and targeted cells

Carry context and node-mapped facts in the eval fixture in
deterministic form. Add targeted cells for methodology choice,
superset pairing, rest band, compound/isolation mix, type choice,
targeting, warm-up/static stretch, and minimum dose. Each cell
names the decision and metric before the run.

### Phase 7 — Verification and converge

Run targeted cells, full grid, conflict and composition cases,
23-scenario suite, coverage gates, prompt-word accounting, latency,
and Jev cost. Converge section in the spec records final numbers,
deviations, audit count, LLM-only authoring outcome, and the
pre-bootstrapped database verification. Squash to one signed commit, branch CI green on
the exact head, then open the PR. Merge belongs to the repository owner.

## Risks

- Context prose can steer selection or load in the wrong direction.
  Caps, precedence, hard floors, reservations, pins, gate, and
  judge bound the damage. Targeted cells measure the named failure
  modes before the grid.
- Facts can become citation laundering. Used-only bubble-up and
  explicit node citation prevent injected knowledge from becoming a
  reference.
- Copy can sound scientific while the program does not use the
  evidence. Judge evidence parity and copy-truth watch measure this.
- Jev nodes can degrade if choice labels become prose. Derive and
  targeting receive compact context only, measured on conflict and
  targeting cells.
- Knowledge ships as a pre-bootstrapped database in the Docker
  image (Q-011 as amended): verify the shipped database carries the
  new schema and values, and that no live row is silently rewritten
  or deleted by code.
- The grid can stay blind if the fixture does not carry the new
  pipeline. Phase 6 repairs the fixture before grid verification.
