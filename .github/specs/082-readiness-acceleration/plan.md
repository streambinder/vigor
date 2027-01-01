# Plan 082

Readiness acceleration, stacked on demand calibration:

1. `pipeline`: `HealthAssessment` gains `RecoveryScore`, a
   pointer so an absent snapshot records no score. The
   health node writes the judged score beside the
   modifiers.
2. `llm` feedback: the fresh gate reads score, snapshot
   positive signals, and the derived load state; the
   gradient maps score 0.25 to 0 onto factor 1.00 to 1.05.
   One readiness step replaces the brake-only call in both
   finalization paths: fresh gate passed accelerates
   eligible priced work only, load only, capped by +5
   percent and the class minimum step, rounded inside the
   cap; otherwise the existing brake scaling stands.
   Skips: brake-owned, opener pin, contraindicated
   pattern, still-sore / joint-pain / load-cautious
   primaries, explicit-dose targets.
3. `llm` provenance: scaling reasons gain the accelerated
   set; annotation records pre-scaling weight and reason
   `readiness acceleration` when the serve exceeds the
   target. Signal collection caps the anchor at the
   pre-bonus weight for a bonus serve performed as served;
   a reduction keeps the performed dose.
4. `service` plan: factor 1.05 at score 85 and above; slot
   resolution caps by class step and prescribed dose and
   skips flagged primaries; the plan training records
   accelerated targets on a code load step; the plan
   history loader preloads trajectory steps.
5. `lifecycle`: the served record carries fresh modifier,
   accelerated count, and blocked accelerated count from
   the recorded targets; the engine records them as
   session metrics, blocked judged against still-sore and
   the joint pain submitted after the previous session.
6. Regression tests first at the single-generation level:
   fresh plus joint pain, missing snapshot, explicit
   ceiling, fresh plan, bonus non-compounding.
7. Formatters per the golden standard, coverage at least
   90% on touched surfaces, one signed commit, push,
   branch CI green on the exact head, then the pull
   request stacked on the demand branch.
8. Rerun experienced, advanced, shift, and postpartum,
   1 month, seed 42, challenge-only, suffix `_082`; judge
   against the pre-registered criteria in the spec.
   Declare spend; stop at the cumulative cap.
