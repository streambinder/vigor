# Plan 074: feasible block shape under pattern rules

1. `backend/llm/mechanical.go`: `feasibleBlockSize(pool,
constrained, pinIDs)` over catalog data (free stations
   plus the largest pattern-disjoint compound loadable
   reps-only set, pins exempt as duplicates); selection note
   takes the feasible size and states the binding cap.
2. `backend/llm/harness.go`: shape pool exercises shared by
   pool count and feasible size; effective work caps on the
   smaller of the two; slot budget caps below the declared
   minimum; prompt rules and validate metrics report the
   feasible size; modifier schema closed from the request
   vocabulary; unknown-modifier feedback names the valid set
   or the empty emit; dose-mode gate duplicates suppressed
   for locally flagged stations.
3. `backend/llm/program_rules.go`: the duplicate-heavy drop
   marks pinned patterns as loaded, gate parity.
4. `backend/llm/elements.go`: the contraindicated-pattern
   note states the pin counts as the first of its pattern.
5. `backend/llm/prompt/gen_training_harness.qtpl` and its
   generated twin: modifiers section always rendered, the
   empty vocabulary declared; system prompt names modifiers
   as never invented. The context prompt passes the declared
   absence text when the vocabulary is empty.
6. `backend/llm/dag.go`: selection note reads the feasible
   size over the filtered pool under the contraindicated
   patterns in force there.
7. Tests: single-generation regression on the proved
   composition (6-block and paired drafts red before, the
   4-block widened-repeats draft green and committing after,
   paired grouping still invalid), feasible-size units,
   schema and prompt vocabulary, feedback text, pin parity,
   dose-mode dedupe.
8. Formatters, lint, coverage at least 90% on touched
   surfaces, one signed commit, PR stacked on
   `feat/073-typed-pool-empty`, CI green on the exact head.
   No merge, no deploy, no lifecycle rerun in this cycle.
