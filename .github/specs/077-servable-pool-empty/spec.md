# Cycle 077: servable pool emptied after retrieval

**Feature Branch**: `feat/077-servable-pool-empty`

**Created**: 2027-01-01

**Status**: ratified by Davide on 2027-01-01 («Ratifico
073–077, mergia bottom-up e deploya»).

**Input**: lifecycle campaign 2026-12-31, endurance-runner
rerun on the 076 head (`7d3388ea5`), suffix `_076`: failed day
14 with a new class after the 076 class closed (zero missing
weight, zero invented load). In the linear stack this cycle
sits after 076, stacked on
`feat/076-duration-mode-load-pricing`, so the stack merges
bottom-up in one line. Ratified cycle 065 caps do not change:
12 turns, 240 s loop, 90 s per turn, 2 text continuations.
Merge and deploy stay with the owner.

## Investigation outcome (hypothesis-first)

Mechanism proved from the rerun evidence
(`campaign-20261231/chunk4-endurance.md`, runs
`endurance-runner-1m-seed42_076`). Day 14 re-plans away the
declared flags and keeps free weights with the circuit
methodology preselected at a home gym. Derivation then fills
a plyometric flag from the profile goal text. Retrieval
honours the flag and returns exactly one trainable station,
so the cycle 073 diagnosis never fires: the retrieved pool is
not empty. A higher-rank exclusion in the request ("no heavy
plyometrics" in the observed wording) bans that one station.
The ban lives only in the harness servable filter
(`servableWorkPool`: methodology admission, prompt subset,
avoid list, exclusions, contraindicated patterns, rested
primaries), so the loop starts with `servable_pool=0` and
`feasible_block=0`, searches nine times across three internal
attempts, never validates a draft, and dies at the 12-turn cap
as an opaque malformed generation. The lifecycle engine gets
no typed error and cannot re-plan.

The conjunction is general, not a flag quirk: any servable
predicate can empty a retrieved pool that every retrieval
pre-check passed. An exclusion, a contraindicated pattern,
the avoid list, a rested primary, or an exclusive subset can
remove the last stations of a pool retrieval narrowed by a
derived or declared flag, type, muscle set, or methodology.
Retrieval predicates and servable predicates are two
different filter sets over two different pools; cycle 073
diagnoses the first set emptying its pool, and nothing
diagnoses the second.

Trigger boundary, challenged against the evidence: the gate
fires on an empty servable pool, not on a pool below the
cycle 073 servable minimum. A non-empty pool below the
minimum still serves: cycle 071 caps the block shape on the
pool and cycle 074 caps it on the feasible block, and the
rerun itself commits sessions from pools of 4-6 stations.
Gating below the minimum would typed-error sessions that
commit today. The minimum keeps its cycle 073 role: a
relaxation must reach it to count as a correction, whether
the correction is a derived drop inside the service or a
declared re-plan in the lifecycle engine. A relaxation below
the minimum is named in the diagnosis and never chosen.

## Decision options

- **A. Diagnose the servable pool before the loop, drop the
  derived dimension, re-retrieve bounded (implemented here,
  draft)**: before `runHarnessLoop`, the harness environment
  counts the distinct non-opener servable stations for every
  candidate methodology (the preselected one, or every
  methodology when none is preselected). When every candidate
  pool is empty, one diagnosis relaxes exactly one dimension
  at a time and counts the distinct servable stations that
  relaxation would serve, under the same servable predicates
  the loop reads: exclusions, contraindications, avoid,
  rested, and subset relax over the retrieved pool; muscles,
  flags, type, and methodology relax over catalog candidates
  the service supplies through the request (the cycle 073
  pool filters with one dimension relaxed), counted through
  the identical servable filter, so a count never promises a
  station an exclusion or a contraindication would still ban.
  The typed error carries the binding dimensions with their
  counts, the servable minimum, and which of the retrieval
  dimensions derivation filled (provenance: declared flags
  join declared methodology, type, and muscles in the
  request capture). The service then applies the cycle 068
  rule one layer later: a derived dimension whose measured
  relaxation reaches the minimum drops, retrieval runs again
  with the same derivation and elements standing, the
  pool-derived tables refresh, and generation retries,
  bounded by the four droppable dimensions. A declared
  dimension never drops silently: the service returns the
  existing `PoolEmptyError` with the same binding counts, the
  handler maps it to 400 `pool_empty`, and the lifecycle
  engine re-plans the first sufficient declared dimension
  exactly as in cycle 073. Exclusions and contraindications
  are never dropped: they are the user's standing word and a
  safety signal, named as binding so the correction lands on
  the dimension that can move. No identical retry runs on a
  deterministic rejection, and exhaustion fails loud with the
  typed error.
- **B. Pre-check the exclusion-filtered pool in the service
  before the DAG**: rejected as the recommendation. The
  service knows the derived elements but not the
  contraindicated patterns, the avoid list, or the rested
  primaries, which the decision-model precompute produces
  inside the DAG. A service pre-check covers the observed
  exclusion shape and leaves the same turn-cap death standing
  for the contraindication, avoid, and rested shapes, with a
  second divergent copy of the servable predicates to keep in
  parity.
- **C. Tell the model the pool is empty and let the loop
  recover**: rejected. The model cannot relax a retrieval
  flag, an exclusion, or a contraindication through its
  tools; search over an empty pool returns empty under every
  argument. The observed nine search-only turn-caps are this
  option already running.
- **D. Drop the exclusion when it empties the pool**:
  rejected. The exclusion outranks the derived flag by
  construction (request rank over inference); serving the
  banned station inverts the rank order to save an inference.
  The derived dimension is the one that yields.

## Requirements

- FR-001: Before the harness loop, an empty servable pool
  for every candidate methodology returns a typed
  servable-pool-empty error; the loop never starts, no
  search-only turn-cap burns. A non-empty pool, however
  small, starts the loop exactly as today.
- FR-002: The diagnosis names every binding dimension with
  the distinct servable stations relaxing it alone would
  serve, counted under the same servable predicates the loop
  applies. Dimensions: exclusions, contraindications, avoid,
  rested, subset over the retrieved pool; muscles, flags,
  type, methodology over service-supplied catalog candidates
  with that one retrieval dimension relaxed. A dimension
  absent from the request is not measured; a picked type
  retrieval never narrowed by is not measured.
- FR-003: The error carries the cycle 073 servable minimum
  for the candidate methodologies and the provenance of the
  retrieval dimensions: which of muscles, flags, type, and
  methodology derivation filled rather than the user
  declaring them.
- FR-004: A derived dimension whose measured relaxation
  reaches the minimum drops inside the service, retrieval
  runs again, and generation retries with the derivation and
  its elements unchanged. Each derived dimension drops at
  most once; the bound is the four droppable dimensions. The
  drop and its count are logged, and the derived summary
  re-sanitizes so copy never claims the dropped dimension.
- FR-005: A declared dimension, and a derived dimension
  whose relaxation stays below the minimum, returns the
  existing typed `PoolEmptyError` with the binding counts
  and the minimum: handler 400 `pool_empty`, lifecycle
  re-plan on the first sufficient declared dimension as in
  cycle 073, fail loud when none is sufficient. Exclusions,
  contraindications, avoid, rested, and subset never drop
  inside the service.
- FR-006: The single-generation regression reproduces the
  observed form: a retrieved pool of one station under a
  derived flag, banned by a higher-rank exclusion, servable
  pool 0. Before the fix the loop faces an empty search pool
  with no typed error; after, the diagnosis binds exclusions
  and flags with their counts, the derived flag drops, the
  re-retrieved pool serves, and a draft commits. The
  declared-flag form of the same shape returns the typed
  error instead of dropping.
- FR-007: No domain hardcoding: dimensions are filter names,
  counts come from data, no exercise, flag, muscle,
  methodology, or language is named in code. Knowledge does
  not change.
- FR-008: Cycle 065 caps unchanged. Coverage at least 90% on
  touched packages. One signed commit, stacked PR on
  `feat/076-duration-mode-load-pricing`, branch CI green on
  the exact head before the PR opens. No merge or deploy
  without the owner.
