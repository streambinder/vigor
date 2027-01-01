# Plan 080

Demand calibration on the priced target, stacked on 079:

1. `pipeline`: `ExplicitElement` gains `WeightKg`.
   `LoadTarget` gains `PreScalingWeightKg` and
   `ScalingReason` provenance beside the cycle 079 decay
   fields. `LoadAnchor` gains `CapacityWeightKg`.
2. `llm` extraction: the elements template quotes a stated
   kilogram dose; validation keeps it only when the number
   appears in the claimed prompt part. Resolution exposes
   the explicit dose per pin and withholds it under a
   contraindicated pattern, with the conflict reason naming
   the withheld dose.
3. `llm` pricing: extraction takes the explicit doses and
   the challenge streak. An explicit dose prices kind
   `explicit` over anchor and prior. Challenge 0 twice
   running steps an unrated anchored load by the class
   minimum; once keeps the easy rep path; rated anchors
   never read the signal. The capacity anchor prices when
   it exceeds the performed dose and the rating allows.
4. `llm` feedback: the challenge streak per muscle derives
   beside the fresh value. Emphasis admits an explicitly
   requested muscle; rest, joint pain, and recent-load
   caution still exclude.
5. `llm` validate: a draft weight off the priced target by
   more than half the class rounding unit violates, unless
   joint pain, recent-load caution, a deload progression,
   or a health intensity modifier below 1 covers the
   exercise. A bodyweight repetition target binds exactly.
6. `llm` scaling: finalization annotates each braked target
   with the pre-scaling weight and the reason, in the
   harness and DAG paths through one helper. Signal
   collection reads the recorded targets from the session
   trajectory and carries the capacity weight when the
   scaled dose was performed as served; a hard rating or a
   user reduction drops it.
7. `service`: the completed-training loader preloads the
   trajectory steps so anchor extraction reads the recorded
   targets.
8. `lifecycle`: the served record carries the mean
   served-to-target ratio and the priced count from the
   load step; the engine records both as session metrics.
9. Regression tests first at the single-generation level:
   explicit dose over prior, draft below target, challenge
   streak step, scaling anti-ratchet, contraindicated dose.
10. Formatters per the golden standard, coverage at least
    90% on touched surfaces, one signed commit, push,
    branch CI green on the exact head, then the pull
    request stacked on the cycle 079 branch.
11. Rerun advanced, plan, experienced, endurance, shift,
    and postpartum, 1 month, seed 42, challenge-only,
    suffix `_080`; judge against the pre-registered
    criteria in the spec. Declare spend; stop at the
    cumulative cap.
