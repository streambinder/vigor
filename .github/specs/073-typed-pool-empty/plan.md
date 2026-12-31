# Plan 073: typed pool-empty error with binding dimension

1. `backend/llm/rag/retrieval.go`: `PoolFilters` (equipment,
   methodology work, type, flags, muscles, recency
   exclusions, proficiencies, proficiency margin),
   `PoolRelaxation` (dimension, count), and
   `DiagnosePoolEmpty(filters)` counting trainable servable
   exercises under the shared predicates, then relaxing one
   dimension at a time in the declared order (recency,
   muscles, flags, type, methodology, equipment,
   proficiency). Difficulty counts at the final degradation
   step retrieval reaches (minimum dropped, margin expanded
   by the three steps); relaxing methodology drops the
   mobility scope and the difficulty bounds, relaxing
   proficiency drops only the proficiency cap.
2. `backend/llm/mechanical.go`: `ServablePoolMinimum` is the
   largest of the density band minimum for the methodology
   and duration, the priced-slot floor (extracted as
   `pricedSlotFloor`, shared with `pricedSlotBudget`), and
   one whole declared block. No new threshold number.
3. `backend/service/training.go`: `PoolEmptyError` with the
   binding relaxations, the servable minimum, and declared
   context; provenance for derived muscles and derived
   methodology beside derived type and flags; after
   retrieval, a pool with no trainable muscle diagnoses,
   drops one internal or derived binding dimension whose
   relaxation reaches the minimum and retrieves again
   (bounded, logged with count and minimum), else returns
   the typed error before the DAG. An explicit program with
   an empty pool returns the typed error with no binding
   dimension.
4. `backend/handler/training.go`: `PoolEmptyError` maps to a
   400, code `pool_empty`, in the three error surfaces.
5. `lifecycle/engine/engine.go`: `ErrPoolEmpty` sentinel and
   `PoolEmptyError` carrying binding relaxations with counts
   and the servable minimum; `relaxAvailability` drops the
   first binding declared dimension in the declared order
   whose count reaches the minimum, fails loud when every
   measured declared relaxation is below it, and falls
   through to the cycle 070 declared order only when no
   declared dimension was measured; the re-plan bound stays
   two, events and diary carry the count and minimum.
6. `lifecycle/vigor/vigor.go`: `generationError` maps the
   typed service error onto the engine sentinel, counts, and
   minimum via `errors.As`.
7. Tests: diagnosis counts per binding dimension and the
   no-relaxation case; servable-minimum derivation cases;
   single-generation regression (declared muscles with no
   servable primary: opaque error before, typed
   `PoolEmptyError` naming muscles after); recency drop at
   the minimum and standing below it; handler 400 and code;
   engine exact residual counts 2/12/71 against a minimum
   of 6 (type drops, session serves), methodology fallback,
   none-sufficient fail-loud, sufficient muscles, exhaustion;
   adapter mapping with counts and minimum.
8. Formatters, lint, coverage at least 90% on touched
   surfaces, rebase onto master `eec323a53`, one signed
   commit, PR base master, CI green on the exact head, then
   the musician lifecycle rerun on the new head. No merge,
   no deploy.
