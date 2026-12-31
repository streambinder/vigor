# Cycle 073: typed pool-empty error with binding dimension

**Feature Branch**: `feat/073-typed-pool-empty`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2027-01-01 («Ratifico
073–077, mergia bottom-up e deploya»).

**Input**: lifecycle campaign 2026-12-31, issue I13. The
069/070/072/071 stack merged to master `eec323a53`; this cycle
rebases onto that master as one commit. Cycle 074 stacks on
this branch and rebases after it.

## Investigation outcome (hypothesis-first)

Evidence: campaign `ISSUES.md` section I13 and the rerun logs.
Three runs die on the same opaque error, with no typed
availability error before it:

- musician day 7, travel: the type re-plan drops the declared
  type and keeps the mobility methodology; the successor
  generation dies on `muscle targeting node: no trainable
muscles in the exercise pool`.
- postpartum day 26: the same error directly, no re-plan.
- shift-worker day 22: the same error directly.

In all three logs the last retrieval line reports
`work_count: 0`: the work pool is already empty at retrieval,
before any node runs. The targeting node is only where the
empty pool surfaces, as a plain `fmt.Errorf`, so the service
retries the identical generation three times and the
lifecycle engine has no sentinel to re-plan on.

Mechanism, from the code. The typed pre-checks of cycle 068
cover only part of the pool predicates:
`AvailableExerciseTypes` and `ServableWorkCount` count with
the methodology mobility scope, the equipment predicate, the
declared type, and the declared flags. Retrieval
(`retrieveBalancedByMuscle` over `similarityQuery`) applies
four more filters the pre-checks never count:

- primary muscle: one bucket per target muscle,
  `exercises.muscles[1] = ANY(...)`; a declared or derived
  muscle set with no servable primary empties every bucket;
- recency: exercises of the last 14 days are excluded
  (`recentExclusions`, favorites exempt); a small servable
  pool (a mobility pool at travel equipment) can be excluded
  whole by recent sessions;
- proficiency and methodology difficulty
  (`filterByProficiencyPerMuscle`): the methodology minimum
  drops and the proficiency margin expands when a bucket is
  small, but the methodology maximum difficulty never
  relaxes;
- the embedding join: an exercise without an embedding row
  never enters the pool.

Contraindication patterns and rested muscles are not
retrieval predicates: they narrow the pool inside generation,
after targeting, so they cannot produce this error and are
not a binding dimension here.

Hypothesis check: the pool-empty class is not a model or
prompt defect. The declared combination passes every typed
pre-check and still retrieves zero exercises, and the error
names no dimension, so neither the app user nor the lifecycle
re-plan can correct one dimension. Build the typed error;
the alternative (retry, or a silent fallback pool) masks a
deterministic rejection.

Residual after the first 073 rerun: postpartum and shift
complete with no opaque I13 death, and the typed error fires
on musician day 14 with binding counts muscles 2, type 12,
methodology 71. The engine then drops the first binding
dimension, the declared muscles, into a pool of 2 that cannot
fill the session shape; generation turn-caps and the run
fails malformed. The diagnosis already measures every
relaxation: the defect is the choice ignoring the counts. A
relaxation below the servable minimum is not a correction,
it is a smaller failure.

## Design

- **One diagnosis, same predicates.** `rag.DiagnosePoolEmpty`
  counts servable trainable exercises under the pool filters
  (equipment, methodology work scope, type, flags, primary
  muscles, recency exclusions, proficiency and methodology
  difficulty at the final degradation step retrieval reaches:
  minimum dropped, margin expanded). It then counts again
  relaxing exactly one dimension at a time: `recency`,
  `muscles`, `flags`, `type`, `methodology`, `equipment`,
  `proficiency`. A dimension whose single relaxation serves
  exercises is binding, with its count. The scope and
  equipment predicates are the shared `admittedWorkScope`
  and `servableWith`; flags use the retrieval superset test;
  difficulty uses `filterWithConstraints`. No divergent
  predicate, no domain value in code: dimensions are filter
  names, counts come from data.
- **Typed error.** The service returns `PoolEmptyError`
  carrying the binding relaxations (dimension and count), the
  servable minimum, and the declared context (methodology,
  type, flags, muscles). The message names each binding
  dimension, the exercises relaxing it would serve, and the
  minimum, or states that no single relaxation serves any. The handler maps it to a 400 with
  code `pool_empty`, like the type and flag errors. The
  check runs right after retrieval, before the DAG, so the
  identical-retry loop never re-runs a deterministic
  rejection. An explicit program with an empty pool fails
  with the same typed error and no binding dimension: its
  named movements resolved to nothing.
- **Servable minimum, derived from existing shape data.**
  `llm.ServablePoolMinimum` is the largest of three minima
  the generation already declares: the density band minimum
  for the methodology and duration (knowledge
  `exercises_per_hour`, the same band selection reads), the
  priced-slot floor (4 work exercises from 15 minutes, the
  sanity floor of 3 below it), and one whole declared block
  (`activities_per_block` minimum). No new number enters: a
  pool below the largest minimum cannot fill the minimum
  session shape with distinct stations. For the musician
  day-14 shape, a high-density methodology at about 30
  minutes, the minimum is 6: relaxing muscles serves 2 and
  is not a correction, relaxing type serves 12 and relaxing
  methodology serves 71, and both clear it.
- **Derived and internal dimensions never block.** Coherent
  with cycle 068, an inference must not make generation
  impossible. When the binding dimension is internal
  (recency exclusion) or derived (muscles, flags, type, or
  methodology the derivation filled) and relaxing it reaches
  the servable minimum, the service drops that one dimension
  and retrieves again, bounded, and logs the drop with its
  count and the minimum. Below the minimum it does not drop:
  the typed error carries every binding count, so a declared
  relaxation that does reach the minimum can still correct
  the combination, and no generation runs on the insufficient
  pool. Declared dimensions are never dropped silently: they
  return the typed error for the user to correct. Provenance
  tracking extends to derived muscles and derived
  methodology, the same form as derived type and flags.
- **Lifecycle re-plan.** The adapter maps `PoolEmptyError`
  onto the engine sentinel `ErrPoolEmpty` and carries the
  binding dimensions with their counts and the servable
  minimum. The engine re-plans at most twice, dropping the
  first binding declared dimension in the declared order
  (muscles, flags, type, methodology; proficiency relaxes
  the methodology, whose relaxation serves at least the
  proficiency count) whose measured count reaches the
  minimum: internal and derived dimensions already had their
  chance in the service, and among declared dimensions the
  order is the semantic-loss order, so a sufficient earlier
  dimension wins over a larger later pool. In the musician
  counts 2/12/71 against a minimum of 6, the muscles drop is
  skipped and the type drops, keeping the declared muscles
  and methodology; had the type served 4, the methodology
  would drop. When every measured declared relaxation is
  below the minimum, the engine does not re-plan at all: the
  run fails loud with the typed error instead of generating
  on an insufficient pool. Equipment and recency have no
  request dimension to relax: a binding with no measured
  declared dimension falls through to the declared order of
  cycle 070, bounded as before. The correction, with its
  count and the minimum, lands in the `re-plan` event and
  the diary, as in cycle 070. Exhaustion fails loud with the
  typed error in the run failure.
- **Gate stays generic.** No exercise, methodology, muscle,
  or language is named in code. Knowledge stays in
  `knowledge/features`; this cycle changes no knowledge.

## Regression rule

Single-generation replicable, so one integration regression,
red before and green after, plus unit coverage:

- One generation whose declared muscles have no servable
  primary under the equipment and methodology scope, while
  type and flag pre-checks pass: before the fix the opaque
  targeting error after identical retries; after, one
  `PoolEmptyError` naming `muscles` as binding with its
  servable count, no DAG run.
- Diagnosis counts: each dimension binding in isolation
  (recency-only, muscles-only, methodology-only,
  proficiency-only, equipment-only), and no single
  relaxation serving any.
- Internal recency binding at the servable minimum drops
  the exclusion and serves; below the minimum the exclusion
  stands and the typed error names recency with its count.
  Declared muscles binding never drops silently.
- Servable minimum: density band minimum, priced-slot floor,
  and declared block minimum each dominate in one case; a
  nil methodology reads the fallback band.
- Engine, the exact residual shape: binding counts muscles
  2, type 12, methodology 71 against a minimum of 6 re-plans
  dropping the type and keeps muscles and methodology, and
  the session serves; with type at 4 the methodology drops;
  with every count below the minimum no re-plan runs and the
  typed error fails the run loud. Sufficient binding muscles
  still drop first; exhaustion after two re-plans fails
  loud; adapter mapping carries counts and the minimum.
- Handler: 400 and code `pool_empty`.

## Out of scope

- Lifecycle rerun in this cycle is musician only, the
  residual profile; postpartum and shift already complete
  under 073 and are not rerun. No merge, no deploy.
- No change to retrieval ranking, recency window, or
  difficulty degradation: this cycle names the binding
  dimension, it does not widen the pool.
- No knowledge change.
