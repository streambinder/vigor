# Plan 079

Long anchor window beside the recent window, decay in the
shared pricing arithmetic:

1. `pipeline`: `LoadAnchor` gains `AgeDays` and
   `DecayFactor`. `LoadTarget` gains `AnchorAgeDays`,
   `DecayFactor`, and `PreDecayWeightKg` provenance.
2. `llm` extraction: signal collection records performed,
   rating, and proposal ages from the domain clock. Ratings
   over 90 days degrade to unrated; impossible and too-hard
   counts read ratings at most 90 days old. One helper builds
   an anchor from a signal for the history node and the plan
   path.
3. `llm` history: anchors and the avoid list extract from the
   anchor window; names, progressions, and the rendered
   history state stay on the recent window. Callers without
   an anchor window fall back to the recent window.
4. `llm` pricing: decay scales the anchored weight target
   with class rounding and the bodyweight repetitions with
   the rep-range floor. Prior targets do not decay.
   `price_load` returns the provenance fields as priced.
5. `llm` prompt: stale-anchor note for anchors over 14 days
   in selection, load, and harness context; material-decay
   fact over 5% for copy. Recency exemption helper admits a
   performed anchor under fresh challenge 0 and refuses
   avoided and contraindicated exercises.
6. `service`: load recent and anchor windows before
   retrieval, compute the exemption, and pass both windows
   to the request. The catalog resolution covers both
   windows so similar priors resolve. Challenge, joint pain,
   load state, and weekly series keep the recent window.
7. Regression tests first at the single-generation level:
   60-day anchor, expired avoid, stale rating, recent anchor,
   exemption and its refusals, bodyweight decay, decay curve.
8. Formatters per the golden standard, coverage at least 90%
   on touched surfaces, one signed commit, push, branch CI
   green on the exact head, then the pull request stacked on
   the cycle 078 branch.
9. Rerun experienced, advanced, and endurance, 1 month,
   seed 42, challenge-only, suffix `_079`; compare demand
   and completion against the sweep. Declare spend; stop at
   the cumulative cap. No absence variant: the lifecycle
   infrastructure has no gap mechanism, no intermediate
   length, and no seeded history.
