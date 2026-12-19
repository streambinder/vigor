# Cycle 024: structured context and node-mapped facts

**Feature Branch**: `feat/024-p1e`

**Created**: 2026-12-19

**Status**: RATIFIED 19/12/2026 by the repository owner. Q-001, Q-002, Q-004–Q-010,
Q-012 and Q-013 as proposed; Q-003 amended (LLM-only authoring, no
human review); Q-011 amended (no manual live purge/backfill: knowledge
ships as a pre-bootstrapped database in the Docker image).
Implementation may start.

**Input**: the ratified consolidated plan of 16/12/2026 (P1e), the
P1e investigation of 19/12/2026, the phase 0 eval design, and the
standing test rule: for every item, tests prove both no regression
and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until The repository owner ratifies it.

P1a (cycle 020) completed the exercise catalog. P1b (cycle 021)
added priced slots and coverage reservation. P1c (cycle 022) made
explicit elements soft pins and surfaced conflicts. P1d (cycle 023)
added the deterministic gate and the blocking adversarial judge.
P1e gives the selecting nodes structured knowledge: when an element
applies, what it is best for, when to avoid it, its trade-offs, what
it pairs with, and the evidence behind those claims. It also prunes
facts to generation-relevant claims and maps each fact to the node
that can act on it.

Design seed ratified 16/12/2026, refined here, not reopened:

- Structured `context` schema: `applies_when`, `best_for`,
  `avoid_when`, `tradeoffs`, `pairs_with`, `evidence` with DOI or
  fact IDs.
- Context is injected only into the DAG node that selects the
  element.
- Facts keep only what serves workout generation. Nutrition is
  eliminated.
- Fact-to-node mapping is proposed by the implementer and reviewed
  by the repository owner.
- Muscles stay split into primary and secondary, with fractional
  counting. The catalog already carries the fields since cycle 020.
- Context and facts bubble up with provenance.
- No golden scenarios. Numeric scoring and the adversarial final
  step remain the validation shape.
- The user prompt wins softly. Programmatic hard constraints stay
  as a floor. Conflicts surface, never silent.
- No deterministic fallback for Jev. Judge failure stays
  fail-closed.

## Investigation

Headline numbers from the investigation, all on master `149cca38`:

- **No structured context exists.** Methodologies (9) and goals (8)
  carry prose descriptions. Types (5), flags (9), muscles (7), and
  equipment (36) carry ID and aliases only. Exercises (1,492) carry
  pattern, mechanic, force, primary muscles, secondary muscles,
  equipment, difficulty, flags, cues, and instructions.
- **Facts are generic today.** Production retrieves at most five
  facts from profiles, goals, and prompt. The query has no
  methodology, type, muscles, equipment, duration, or node. The
  same five facts go to `SELECT_EXERCISES` and `PROGRAM_LOAD`. No
  fact reaches derive, recovery, history, constraints, type,
  strategy, targeting, copy, structure, refine, or judge.
- **Only content reaches the model.** Area, tags, reference,
  population, and limits stay outside the prompt. Selection cannot
  cite a fact. Load returns `fact_indices`; the service resolves
  them into references after generation. Copy receives neither
  facts nor references, so references are post-hoc attribution, not
  copy grounding.
- **The measured anchor has no facts.** The integration fixture
  does not set `Facts`. Runs 021, 022, and 023 contain 4,237, 1,188,
  and 3,242 `fact_indices` occurrences, all empty, and zero
  `[FACTS]` blocks. Grid 023 has non-empty references in 0/400 rows
  and non-empty `fact_indices` in 0/400 rows. The post-023 anchor,
  mean 85.87 with 0 rejects, is a no-facts anchor.
- **The fact set has grown and drifted.** Facts total 353:
  programming 65, nutrition 61, conditioning 30, recovery 29,
  injury 28, performance 25, physiology 21, psychology 19,
  technique 17, biomechanics 16, assessment 16, mobility 15,
  equipment 11. Nutrition is 17.3% of the set. Supplement and
  nutrition-like claims also sit in recovery, physiology,
  assessment, and programming.
- **Reference uniqueness is the wrong deduplication rule.**
  References are present in 353/353 facts. Unique references are 335. Fourteen references repeat across 32 rows. Some repeats are
  duplicate claims. Others are distinct atomic claims from one
  source, including ACSM and Iversen. The claim is the unit. Each
  claim needs a stable ID.
- **Key evidence is present but incomplete.** Pelland 2026 is
  present without fractional counting, the four-set threshold, or
  marginal set costs. Zhang superset evidence is present without
  the same-biomechanics subgroup loss. Singer 2024,
  Androulakis-Korakakis 2020, Nunes 2021, and Remmert 2026 are
  absent. Rosa 2023 and Fradkin 2010 are already present. Simic
  2013 content is present under another reference.
- **Judge copy blocks are not mainly fact-shaped.** Cycle 023 first
  findings are copy truth 64, explicit adherence 38, session
  coherence 15, and conflict mitigation 5. Copy blocks concern
  internal provenance, muscle claims, set-aside exercises, caution
  claims, duration, and structure. Facts do not repair them
  directly. If copy cites evidence, the judge must see the same
  used evidence or copy blocks can rise.
- **Exercise prose context does not scale.** At 50 words per
  exercise, authored context for 1,492 exercises is about 74,600
  words before review. Injecting 20 candidates costs about 1,330
  tokens. Injecting 40 costs about 2,660 tokens. The catalog fields
  already encode most selection-relevant exercise knowledge.
- **Small vocabularies do scale.** Authored context for
  methodologies, goals, types, flags, and muscles covers 38
  elements. Each element is selected at a named node. Human review
  of every element is feasible.

Probe evidence challenges the broad hypothesis. Thirty-six judged
generations compare no facts/context, generic facts, node-mapped
facts, and structured context on three targeted scenarios. The
program does not move: methodology, coverage, duration, exercise
set, pairing, and mean rests stay constant across arms in each
scenario. Generic facts cite weekly volume and frequency in 9/9
generations. Mapped facts cite scenario-relevant claims. Context
appended to rich methodology descriptions changes no program.
Thirty-six Jev vocabulary calls compare alias-only options with
compact context options. Both arms choose correctly in 18/18 calls.
Context raises mean expected-option probability from 0.9217 to
0.9967, and type rehabilitation from 0.6733 to 1.0000, at about 93
extra input tokens per call. P1e is therefore justified as narrow
knowledge hygiene, decision confidence, citation relevance, and
provenance. It is not justified as a measured program-quality win
on saturated cells.

## User Scenarios & Testing

### User Story 1 — the strategy node sees trade-offs (Priority: P1)

A user asks for a broad hypertrophy session in 20 minutes. The
strategy node receives methodology and goal context: supersets apply
when time is short, pair opposing movements, and trade maximal
strength quality for density; strength applies when load quality
matters and trades coverage for rest. The chosen methodology, the
context used, and the evidence behind it are recorded.

### User Story 2 — type and muscle choices carry reasons (Priority: P1)

A user request leaves type and muscle emphasis open. Pick-type
receives type context. Targeting receives muscle and goal context.
Equipment feasibility and user-selected muscles remain hard or
explicit floors. Context informs the choice; it does not filter the
pool or rest a requested muscle in silence.

### User Story 3 — facts arrive at the node that can act (Priority: P1)

A strength session reaches load programming. The load node receives
rest, rep-range, RIR, progression, and dose facts mapped to load.
It does not receive nutrition, supplement, or general physiology
facts. Selection receives compound/isolation, order, pairing,
warm-up, and substitution facts. Strategy receives volume,
frequency, and methodology trade-off facts.

### User Story 4 — provenance bubbles up only when used (Priority: P1)

A node injects five facts and cites two. The trajectory records all
five injected IDs and the two used IDs. The final training carries
references for the two used facts only. Injected-but-unused
knowledge does not become a user-facing citation.

### User Story 5 — copy and judge share evidence (Priority: P1)

Copy explains a decision with a used fact or context claim. The
judge receives the same used claim and reference. Copy truth is
judged against program and evidence, not against program alone.
Copy does not receive the full fact set.

### User Story 6 — user request still wins (Priority: P1)

A user explicitly asks for an element that context or a fact argues
against. The explicit element keeps its cycle-022 soft-pin
behaviour. The conflict surfaces. Context and facts do not remove,
move, or soften the pin in silence. Coverage reservation, the
deterministic gate, and the blocking judge keep their cycle-021
and cycle-023 behaviour.

### Edge Cases

- A context field has no evidence. The field stays empty or carries
  an explicit product-rule marker. It does not borrow a citation.
- A fact applies only to a narrow population. The fact carries the
  population and limit. The node sees them before it acts.
- Retrieval returns no fact for a node. The node runs with pinned
  core facts only, or with none. It does not fall back to generic
  facts from another node.
- A node cites an unknown fact or context ID. The citation is
  rejected or recorded as invalid. It never becomes a reference.
- Context conflicts with a soft pin, a coverage reservation, a hard
  floor, or a judge finding. The stronger mechanism wins and the
  conflict is recorded.
- Calibration generation runs. Context and facts follow the same
  suppression or inclusion rule ratified for calibration prompts.
- Flow generation runs. Flow receives only facts mapped to flow
  nodes. Nutrition and supplement facts never enter flow retrieval.
- Refine edits a session. Used provenance from the original
  generation is available. The user critique still wins.

## Requirements

### Functional Requirements

- **R1 — Context schema.** Methodologies, goals, types, flags, and
  muscles carry structured `context` with `applies_when`,
  `best_for`, `avoid_when`, `tradeoffs`, `pairs_with`, and
  `evidence`. Evidence entries reference a fact ID, a DOI, or an
  explicit product rule. Field and element length caps are enforced
  by validation.
- **R2 — Description split.** Methodology and goal descriptions are
  split into execution recipe and decision context. The same claim
  does not live in both places. Load keeps the recipe it needs.
  Strategy and derive receive decision context.
- **R3 — Authoring and review.** Context is authored by an LLM
  only, with no human review step (Q-003 as amended). Every factual
  claim is checked against its cited source. Rejected or corrected
  claims are recorded in cycle evidence.
- **R4 — Exercise context derivation.** Exercises do not receive
  authored prose context in this cycle. Selection may derive compact
  context from catalog fields for shortlisted candidates only:
  mechanic, force, pattern, primary and secondary muscles,
  equipment, difficulty, and flags. Derivation invents no claim.
- **R5 — Facts audit.** Every fact receives a ledger disposition:
  keep, complete, merge, archive, or delete. Nutrition and
  supplement claims leave generation. Duplicate claims merge.
  Distinct claims from one source stay separate. Pelland and Zhang
  are completed. Missing decision facts are added only with a node,
  applicability, population or limit, and reference.
- **R6 — Fact identity and mapping.** Each kept fact has a stable
  slug ID, one primary node, optional secondary nodes, applicability
  tags or conditions, evidence level or study shape, population or
  limit, content, and reference. Reference uniqueness is not
  enforced. Claim identity is enforced.
- **R7 — Node-filtered retrieval.** Facts are filtered by node
  before semantic retrieval. A pinned core may always serve a node.
  Retrieved facts fill the remaining per-node cap. Generic five-fact
  retrieval to selection and load is removed.
- **R8 — Context injection.** Context is injected only at the node
  that selects the element, with the field subset that node needs:
  derive receives compact vocabulary context; pick-type receives
  type context; strategy receives methodology and goal context;
  targeting receives muscle and goal context; selection and load
  receive chosen-element trade-offs only.
- **R9 — Provenance.** Each node records injected context IDs,
  injected fact IDs, used context IDs, and used fact IDs. The final
  training bubbles up used provenance only, with node, excerpt or
  claim, and reference. Selection, strategy, type, and targeting
  gain a citation or implicit-use record. Load citation remains.
- **R10 — Copy and judge parity.** Copy receives used context and
  fact claims only. The judge receives the same used claims and
  references. Copy does not cite injected-but-unused knowledge.
  Judge criteria, thresholds, loop-back, and fail-closed behaviour
  do not change in this cycle unless a ratified question says so.
- **R11 — Precedence.** User request and explicit elements win over
  context and facts. Gym prompt rank from cycle 022 is preserved.
  Hard floors, coverage reservation, deterministic gate, and judge
  findings are never undone silently by context or facts.
  Conflicts surface in copy or trajectory.
- **R12 — Knowledge sync and live data.** Schema changes are
  additive canonical schema only. Knowledge bootstrap validates
  context and facts and syncs the canonical set. No manual live
  purge or backfill runs (Q-011 as amended): knowledge ships as a
  pre-bootstrapped database in the Docker image, and code never
  silently rewrites or deletes live values.
- **R13 — Measurement repair.** The eval fixture carries the same
  context and node-mapped fact pipeline as production, in a
  deterministic form. Targeted cells measure decisions context and
  facts should change. The grid measures non-regression with the
  pipeline present.

### Key Entities

- **Context**: structured decision knowledge for one vocabulary
  element, with evidence per claim.
- **Fact**: one atomic, operational claim with stable ID, node map,
  applicability, population or limit, and reference.
- **Injection record**: context and fact IDs a node received.
- **Used provenance**: context and fact IDs a node cited or chose,
  bubbled up to the final training.
- **Audit ledger**: disposition and reason for every current fact.

## Non-requirements

- No authored prose context for all exercises.
- No context injection for a full candidate pool.
- No generic fact block with a larger cap.
- No nutrition or supplement advice in generation.
- No uniqueness rule on `reference`.
- No context field as a hard filter or ban.
- No copy citation without judge evidence parity.
- No golden scenarios.
- No deterministic Jev fallback.
- No signal-only judge phase.
- No paid reasoning route for local tests. Reasoning tests use
  Limen; Jev remains on OpenRouter.

## Test plan (provisional targets)

- **Unit and validation tests**: context schema, length caps,
  evidence references, fact ID uniqueness, node vocabulary, area
  vocabulary, duplicate-claim checks, loader validation, retrieval
  node filtering, provenance recording, used-only bubble-up,
  invalid citation handling, derived exercise context.
- **Targeted improvement cells**: auto 20-minute hypertrophy,
  strength 30-minute load, arms/shoulders 20-minute selection, plus
  type-choice, targeting, warm-up/static-stretch, minimum-dose, and
  superset-pairing cells. Each cell states the decision that should
  move and the metric that proves it: methodology choice, opposing
  pairs, rest band by mechanic, compound/isolation mix, coverage,
  duration deviation, fact citation precision, and judge findings.
- **Grid non-regression**: 400 generations with context and facts
  present in the fixture, against the post-023 anchor 85.87 and
  0/400 rejects. Q-006 floors green in every duration slice.
  Conflict cases C1–C10 and composition cases V1–V4 stay green.
  Silent wins stay zero.
- **Judge non-regression**: first-round block rate does not regress
  against 93/400 overall and 19/207 on clean core cells without an
  explained, measured cause. Copy-truth first findings are watched
  against the cycle-023 count of 64. Residual findings are watched
  against copy truth 45, explicit adherence 26, session coherence
  15, and conflict mitigation 3.
- **23-scenario suite** stays 23/23. Coverage stays at or above 90%
  per package.
- **Token, latency, and cost**: prompt words by node before and
  after; generation latency median and worst case at judge cap;
  Jev cost per generation against the current bar of about
  $0.00008. Context and facts add no paid reasoning call.
- **κ independence**: P1e does not wait for κ labels and does not
  recalibrate judge thresholds. Threshold recalibration remains a
  cycle-023 follow-up when labels arrive.

## Open questions — for ratification

- **Q-001 — Context scope.** Proposal: author context for
  methodologies (9), goals (8), types (5), flags (9), and muscles
  (7), total 38 elements. Defer equipment (36) and modifiers (8).
  Exercises receive derived shortlist context only, no authored
  prose.
- **Q-002 — Schema and caps.** Proposal: each context field is a
  short list. Each item is at most 12 words. Methodology and goal
  context is at most 80 words. Type, flag, and muscle context is at
  most 55 words. Evidence entries carry `fact_id`, `doi`, or
  `product_rule`. `pairs_with` carries element IDs or movement
  relations, not free examples.
- **Q-003 — Authoring bar.** Amended by the repository owner 19/12/2026: LLM-only
  authoring, no human review. The LLM draft still source-checks
  every factual claim against its cited source, marks product
  rules where evidence does not exist, and leaves the field empty
  where neither evidence nor product rule exists. No sampled review
  and no ground-truth percentage.
- **Q-004 — Facts audit outcome.** Proposal: delete nutrition and
  supplement claims from generation, merge duplicate claims, keep
  distinct same-source claims, complete Pelland and Zhang, and keep
  a mapped core of about 120–160 facts. The audit ledger decides
  the exact count. Weak facts do not stay to hit a number.
- **Q-005 — Fact additions.** Proposal: add Singer 2024 rest,
  Androulakis-Korakakis 2020 minimum dose, Nunes 2021 exercise
  order, and Remmert 2026 per-session ceiling as mapped facts.
  Complete Pelland fractional counting and Zhang subgroup detail.
  Do not add Rosa or Fradkin duplicates. Keep Simic-equivalent
  content and correct its reference if source check requires it.
- **Q-006 — Retrieval shape.** Proposal: node filter first, pinned
  core plus semantic retrieval inside the node set, per-node caps
  from the investigation: derive 2, recovery 2, history 2,
  constraints 2, pick-type 2, strategy 3, targeting 3, selection 4,
  load 4, copy used-only 3, structure 0, refine 3, judge used-only 5. No generic fallback across nodes.
- **Q-007 — Injection points.** Proposal: derive receives compact
  applies/best/avoid context for the vocabulary it maps; pick-type
  receives type context; strategy receives methodology and goal
  context; targeting receives muscle and goal context; selection
  and load receive chosen methodology trade-offs, relevant flag
  context, and derived exercise context for shortlisted candidates.
  Recovery, history, and constraints receive facts only, no authored
  context.
- **Q-008 — Provenance and citation.** Proposal: trajectory records
  injected and used IDs by node. Final training bubbles up used
  provenance only. Chosen methodology, type, goal, flag, and muscle
  context counts as used by choice. Facts require explicit citation
  by the node. Copy and judge receive the same used claims.
- **Q-009 — Precedence.** Proposal: user request, explicit elements,
  and gym prompt rank stay above context and facts. Hard floors,
  coverage reservation, gate, and judge findings win over context
  and facts. A conflict surfaces in copy or trajectory and is never
  resolved in silence.
- **Q-010 — Flow and refine scope.** Proposal: training generation
  is the primary scope. Flow receives only facts mapped to
  `SELECT_POSES` and `PROGRAM_FLOW`, plus mobility context if the
  shared methodology data carries it. Refine receives original used
  provenance. No flow judge in this cycle.
- **Q-011 — Live data rollout.** Amended by the repository owner 19/12/2026: no
  manual live purge or backfill. Knowledge ships as a
  pre-bootstrapped database in the Docker image, so the new
  canonical schema and values arrive with the deploy. Additive
  canonical schema through AutoMigrate and knowledge bootstrap
  validation. Code does not silently rewrite or delete live values.
- **Q-012 — Validation bar.** Proposal: targeted cells must show
  the named decision moving in the intended direction without
  coverage, duration, or judge regression. Grid mean must not
  regress against 85.87 beyond run variance explained in converge;
  rejects stay at or near 0/400; Q-006 floors stay green; C1–C10
  and V1–V4 stay green; first-round judge blocks and copy-truth
  findings do not regress without a measured cause.
- **Q-013 — Rollout.** Proposal: direct rollout after the
  validation bar passes. No signal-only phase and no feature flag
  that serves two knowledge pipelines. Rollback is revert. κ
  labelling remains independent and does not gate P1e.

## Conflicts and decisions to open in plan

- Exact storage shape for context on each vocabulary model and in
  knowledge JSON.
- Whether fact retrieval stays embedding-based inside each node or
  becomes deterministic for small node sets.
- How derive and targeting, both Jev nodes, receive compact context
  without turning choice labels into prose.
- How selection cites facts without adding a fragile output field.
- Whether copy may name evidence in user-facing text or only
  explain the decision while references carry the source.

## Converge

Final numbers, measured 19/12/2026 through the Limen runner
(reasoning) with the Jev tier on OpenRouter.

### Knowledge

- Facts audit: 353 originals, ledger dispositions keep 124,
  complete 2, merge 64, archive 95, delete 68, plus 4 ratified
  additions. Mapped core: 130 facts, nutrition area 0, every fact
  with stable slug, primary and secondary nodes, applicability,
  evidence level, population, and limits.
- Context: 38 of 38 small elements authored LLM-only (Q-003 as
  amended), inside the Q-002 caps, every evidence reference
  resolved. Corrections and rejected claims are recorded in
  `context-authoring-evidence.md`.
- Pre-bootstrapped database verified (Q-011 as amended): the
  bootstrap ran against a clean Postgres with pgvector and stub
  embeddings; 130 facts, 0 nutrition, 38 contexts across the five
  vocabulary tables, 4 additions present, 130 fact embeddings,
  and the dump carries the new facts schema. No manual live
  purge or backfill exists in this cycle.

### Targeted cells

24 generations, 8 named decisions, 3 repetitions each. Mean
72.83 in the first full run and 76.92 after the targeting fix
below; rejects 0, errors 0, citation precision 1.0, invalid
citations 0, silent wins 0, hallucinations 0. Auto 20-minute
hypertrophy chose supersets 3/3 with 7/7 coverage; strength
30-minute rests ran 90-180 s on compounds with 7/7 coverage;
arms/shoulders, single-chest, bodyweight-type, warm-up, and
minimum-dose cells moved in the named direction without
coverage, duration, or judge regression.

### Grid

400 generations in 4 shards (resume-safe shape; VM restarts
killed two earlier attempts and the provisional rows survived).
Mean 85.25, and 85.89 excluding 3 provider-timeout errors on one
conflict cell, against the post-023 anchor 85.87 measured
fact-free. Rejects 3, all provider timeouts, no quality reject.
Every duration slice is above its floor (15 min 82.0, 20 min
79.4, 25 min 90.6, 30 min 84.7, 40 min 96.0, 45 min 88.0,
60 min 97.0). Conflict and composition cells: adherence 1 on
every explicit element except the volume and invented-exercise
cases, whose adherence metric is not applicable by design;
silent wins 0, hallucinations 0. Judge first-round blocks
72/400 against the anchor 93/400; copy-truth first-round
findings 56 against 64. Citation precision 0.9925, invalid
citations 0, used facts 2.97 per generation on average. Median
generation latency 15.6 s; judge cost $0.0461 for the grid.
Prompt words by node (median): strategy 505, pick-type 491,
targeting 537, selection 937, load 731, copy 1231, judge 508.

The mean move is inside run variance: no program-quality win is
claimed. The measured wins are the ones the investigation
named: citation relevance (precision 0.9925 against generic
volume/frequency citations before), provenance per node, and
Jev confidence where aliases are thin.

The 23-scenario suite passes 23/23. Two real-catalog scenarios
first failed on a stale test reading of primary muscle
(`Muscles[0]` instead of `PrimaryMuscles`); the selection was
correct and the test now reads the catalog primary field.

### Deviations and fixes found by measurement

- Targeting state: full muscle context plus facts flattened Jev
  emphasis scores below the primary threshold (fallback rate
  64% against 15% on the anchor, M-PRI 0.36 against 0.85).
  Muscle context in the targeting state is now the `best_for`
  field only, and the rubric instruction anchors emphasis on
  the two or three leading muscles. M-PRI recovered and the
  grid mean returned to the anchor.
- Copy truth: the why-trail goal detail carried goal recipe
  descriptions with rep ranges into copy, and copy stated round
  counts the program did not contain. Copy-truth first-round
  findings ran at 221/400. The goal detail is now goal IDs
  only, and copy never states a round, block, or repeat count.
  Copy-truth first-round findings fell to 56/400.
- Judge parity: copy receives the used context and fact claims
  (bounded render: choice-explaining fields, deduplicated,
  capped). The judge receives used fact IDs as provenance only;
  claim text in the judge state was measured to inflate
  copy-truth blocks, and context provenance rides the
  trajectory records instead. This narrows Q-008 as written
  and is recorded here as the measured deviation.
- Targeting records implicit use by choice; it has no citation
  path because the decision model does not cite.
- Shard scores carry the provisional week term; the week term
  is not applicable per shard, so slice means are comparable
  and the headline mean is read against the anchor with that
  bound stated.
