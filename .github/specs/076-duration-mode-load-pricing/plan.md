# Plan 076

Extraction is the single pricing authority shared by the
harness `price_load` tool, the DAG load node, finalization,
and plan load targets, so the fix lands there and every
surface inherits it:

1. `extractLoadTargets` stops skipping loadable duration-mode
   exercises under a rep-range rule. The anchored branch reads
   the duration rating rules whenever the exercise mode is
   duration or the load kind is duration; the target reps stay
   0 in both cases. Prior scaling by the declared fraction
   stays duration-kind only.
2. The extraction comment states the new rule: a rep-range
   rule prices weight and reps for reps-mode stations and
   weight only for duration-mode stations.
3. Regression first, red on the 075 head: a harness fixture in
   the observed form (pool 5, effective 5-5, 2 loadable
   duration-mode stations) whose all-stations draft draws
   missing weight at weight 0 and invented load at a positive
   weight; green after, zero violations and commit through the
   tool state. Unit cases pin prior, anchor ratings, challenge
   signal, and the no-class/no-bodyweight residual.
4. The cycle 054 test that pins the rep-range skip is updated
   to the new semantics; no other test expectation changes
   without a named reason.
5. Formatters and linters per the golden standard, coverage
   at least 90% on touched packages, one signed commit, push,
   branch CI green on the exact head, then the stacked PR.
6. Rerun endurance-runner 1m seed 42 on the fix binary with
   suffix `_076`; the class closes only on a complete run or
   a failure with no missing-weight/invented-load turn-cap
   mechanism. New classes are reported by mechanism.
