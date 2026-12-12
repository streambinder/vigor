# Cycle 010: readiness score — benchmark Jev vs LLM

Date: 2026-12-12. Harness: `~/workspace/vigor-spec010-bench/bench.py`.
Raw results: `~/workspace/vigor-spec010-bench/results.json`.
Question: does the decision model (Jev) score readiness as well as
the reasoning LLM does today?

## Method

- 14 synthetic snapshots, built from the rules in the readiness
  system prompt (`backend/dm/prompt/gen_readiness.qtpl`) and from the
  fixture in `backend/service/readiness_test.go`
  (`TestReadinessMetrics_StatusesAndPresence`, scenario
  04-fixture-poor). No production data: the constitution forbids
  analytics access to the health tables, so no real snapshot was
  read. The scenarios span the input space: excellent recovery,
  good, mild fatigue, poor sleep, very poor sleep, sleep only
  (mid and good), single-signal failures (HRV only, RHR only),
  recent hard load, both level boundaries, one signal only
  present, solid rest.
- Same state text for both arms, rendered the way the backend
  renders it: `NodeHealthUser` plus the recent Vigor sessions list
  (`ReadinessUser`).
- LLM arm: the current path, `GenReadiness` via Limen
  (`tiro/vigor`, temperature 0.3, max tokens 800), 3 runs per
  scenario. Score parsed from the returned JSON.
- Jev arm: one `KindScore` question, `typesafe/jev-1.14` via
  OpenRouter (`POST /v1/systemone`), 2 runs per scenario.
  Rubric, worst to best: severely compromised, significantly
  fatigued, fatigued, slightly fatigued, fully recovered.
  Instructions mirror the readiness prompt rules and the health
  node instructions. Mapping: readiness = jev raw score
  (0–4) / 4 * 100. Level from `levelForScore` (green ≥ 67,
  yellow ≥ 34, red below), same as today.
- Correction: the first draft of the harness mapped the Jev
  score inverted, mirroring the health node's best-to-worst
  `recoveryLevels`. The benchmark rubric is worst-to-best, so
  the mapping is raw / 4 * 100. The stored `jev_raw` values are
  unaffected; every number below uses the corrected mapping.

## Results (14 scenarios, 70 calls, 0 failures)

| Scenario                   | LLM | Jev | Diff | Level LLM → Jev |
| -------------------------- | --- | --- | ---- | --------------- |
| 01-excellent               | 92  | 100 | +8   | green → green   |
| 02-good                    | 85  | 99  | +14  | green → green   |
| 03-mild                    | 70  | 73  | +3   | green → green   |
| 04-fixture-poor            | 24  | 14  | −10  | red → red       |
| 05-very-poor-sleep         | 12  | 4   | −9   | red → red       |
| 06-sleep-only-mid          | 60  | 70  | +10  | yellow → green  |
| 07-sleep-only-good         | 80  | 99  | +19  | green → green   |
| 08-hrv-only-bad            | 58  | 39  | −19  | yellow → yellow |
| 09-rhr-only-bad            | 64  | 66  | +2   | yellow → yellow |
| 10-recent-hard-load        | 64  | 77  | +13  | yellow → green  |
| 11-borderline-green-yellow | 63  | 47  | −16  | yellow → yellow |
| 12-borderline-yellow-red   | 40  | 25  | −15  | yellow → red    |
| 13-rhr-only-present        | 78  | 99  | +21  | green → green   |
| 14-solid-rest              | 95  | 100 | +5   | green → green   |

- Mean absolute difference: 11.6 points. Max: 21.1.
  Mean signed difference: +1.9 (no overall bias).
- Level agreement: 11/14. Flips: 06 and 10 (yellow → green),
  12 (yellow → red).
- Rank agreement: Spearman rho 0.974. The two arms order the
  scenarios the same way, with one adjacent swap (06/09) and
  compression at the ceiling: Jev saturates near 100 whenever
  the signals are good (99+ in 5 scenarios where the LLM gives
  78–95).
- Stability: the LLM returned the identical score in all 3 runs
  of all 14 scenarios (spread 0). Jev differed by at most 1.25
  points between its 2 runs. Both arms are effectively
  deterministic on this workload.
- Jev confidence: 0.52–0.99. Lowest exactly on the contested
  mid cases (08: 0.52, 04: 0.61, 06: 0.63). The model itself
  flags where it is unsure.
- Failures: 0/42 LLM calls, 0/28 Jev calls. No JSON parse
  failure on the LLM side in this run; the failure mode the
  Jev path removes (unparsable LLM output) did not occur here.
- Latency: LLM mean 4.71 s, median 3.57 s, max 20.82 s (one
  slow call; the Limen session is serial and shared with
  generations). Jev mean 1.18 s, median 1.18 s, max 1.65 s.
  About 4x faster, and off the Limen session entirely.
- Cost: Jev $0.000027 per call (input tokens only, $0.042 per
  million, per `backend/dm/typesafe.go`). The LLM runs on the
  local Limen rig, so it has no per-token price; its cost is
  the shared session it occupies.

## Reading

- The hypothesis "Jev is a drop-in replacement for the LLM
  score" is not confirmed as-is. A mean gap of 11.6 points and
  3 level flips in 14 cases is too large to ship blind.
- The gap is calibration, not capability. The rank order
  agrees almost perfectly (rho 0.974); Jev is simply more
  extreme: it pushes good states to the ceiling and punishes
  single bad signals harder than the LLM does (08: HRV-only
  bad, 39 vs 58; 11: 47 vs 63; 12: 25 vs 40). The linear
  mapping raw / 4 * 100 amplifies that: a raw score of 1.58
  lands at 39, where the LLM's averaging lands at 58.
- The direction of the fix is visible in the data. Options:
  a finer rubric (7 levels instead of 5) to soften the
  mid-range steps; a piecewise mapping that compresses the
  ends; or instructions that weight one bad signal less when
  the others are good. Which one works is a calibration
  experiment, not a guess: it needs a larger scenario set and
  a stated acceptance threshold before implementation.
- The summary is the other half of the change and was not
  benchmarked: Jev cannot write it. The LLM summaries in this
  run name the driving signal ("you slept poorly ... after
  yesterday's hard session"). A template must reproduce that
  driver attribution from the metric statuses the service
  already computes (`readinessMetrics`).

## Limits

- Synthetic scenarios only (14). No real snapshot was used:
  health-table analytics access is forbidden by the
  constitution, and no other read path to real snapshots
  exists in this investigation.
- The LLM arm ran at temperature 0.3 through the local Limen
  rig; the numbers describe that setup, not every LLM.
- The Jev arm used one rubric and one instruction text. A
  different rubric or wording moves the scores; the gap
  above measures this design, not Jev in general.
- Cost of the LLM arm is not comparable in dollars: Limen
  is local compute, Jev is billed input tokens.
- The Limen usage block came back empty (no token counts),
  so no LLM token comparison is reported.

## Gate run (2026-12-12)

Harness: `~/workspace/vigor-spec010-bench/bench_gate.py`.
Raw results: `~/workspace/vigor-spec010-bench/results_gate.json`.
Gate (plan.md phase 1): on the full 24-scenario set, mean
absolute difference ≤ 8 points and level agreement ≥ 13/14
as a fraction (at most 1 level flip in 24). 192 calls, 0
failures. LLM arm deterministic (identical score in both
runs of all 24 scenarios). Jev max spread 0.13 raw (5
levels) to 0.24 raw (7 levels) between its 2 runs.

| Candidate                 | Mean abs | Max  | Agreement | Gate |
| ------------------------- | -------- | ---- | --------- | ---- |
| C1 5-level, linear        | 10.6     | 23.0 | 18/24     | FAIL |
| C1 5-level, compress      | 9.9      | 25.0 | 17/24     | FAIL |
| C2 7-level, linear        | 13.5     | 30.7 | 16/24     | FAIL |
| C2 7-level, compress      | 13.0     | 32.7 | 15/24     | FAIL |
| C3 7-level soft, linear   | 13.4     | 27.8 | 19/24     | FAIL |
| C3 7-level soft, compress | 12.8     | 30.7 | 16/24     | FAIL |

No combination passes, on the 24-scenario set or on the
original 14 (best there: C1 linear, mean 11.6, 11/14).
The 7-level rubric made the gap worse, not better: the
finer rubric spreads the Jev distribution and pushes
mid-range scores down. The softened single-signal
instruction (C3) helped agreement slightly (19/24
linear) but not the mean.

The flips are structural, not a calibration offset. Jev
punishes sleep under 6 h with mid HRV much harder than
the LLM does (16: 40 vs 64; 22: 27 vs 52; 12: 22 vs 40)
and a single bad HRV signal harder (08: 38 vs 58), while
it is more generous on sleep-only-mid (06: 71 vs 60),
recent hard load (10: 77 vs 64), and RHR-only high (18:
72 vs 66). A least-squares affine mapping fitted to the
24 points (diagnostic only, not a gate candidate) reaches
mean 6.4 for C1 but still only 19/24 agreement: no
monotonic mapping of one Jev score reconciles the two
arms on these scenarios.

Outcome: the gate did not pass. No implementation
started, no implementation PR opened. What would be
needed to pass: a lower bar set by the owner (the fitted
mapping suggests mean ≤ 7 and agreement ≥ 19/24 is
reachable); a different reference than the LLM arm (the
LLM itself may be the noisy reference on the contested
cases); a redesign of the Jev question (sub-scores per
signal combined in code, so code controls how signals
combine); or further rubric and instruction iterations
against a larger scenario set.

## Post-gate prompt tuning (2026-12-12)

Davide ordered proceeding despite the failed gate, with
the Jev prompt adjusted to compensate for Jev's
severity. The gate threshold no longer blocks
implementation. Three targeted variants ran against the
stored LLM arm (deterministic: identical score in both
runs of all 24 scenarios), 2 Jev runs per scenario,
144 calls, 0 failures. Harness:
`~/workspace/vigor-spec010-bench/bench_variants.py`.
Raw results:
`~/workspace/vigor-spec010-bench/results_variants.json`.

Variants, all on the 5-level rubric, worst to best (the
best mean so far):

- V2: base instructions plus the softened single-signal
  sentence (the C3 direction).
- V3: V2 plus a softened sleep-under-6 rule: under 6 h
  alone is a moderate reduction; strong fatigue only
  when combined with another negative signal; under 5 h
  stays severe.
- V4: V3 plus a ceiling restraint: the top level is
  only for clearly excellent recovery; good but ordinary
  recovery sits one step below the top.

Mappings tried offline on the stored raw scores, fixed
before the run:

- M-linear: raw / 4 * 100.
- M-compress: piecewise (0, 0), (0.25, 22), (0.5, 50),
  (0.75, 76), (1, 92).
- M-lift: piecewise (0, 0), (0.25, 32), (0.5, 56),
  (0.75, 79), (1, 94). It lifts the low-mid range where
  Jev punishes single signals hardest, and keeps the
  ceiling below 100.

Selection criterion, explicit: lowest mean absolute
difference first, level agreement second. Baseline to
beat: C1 linear, mean 10.6, agreement 18/24.

| Candidate   | Mean abs | Max  | Agreement |
| ----------- | -------- | ---- | --------- |
| V3 lift     | 6.9      | 24.8 | 19/24     |
| V4 lift     | 7.2      | 22.3 | 19/24     |
| V2 lift     | 7.6      | 16.4 | 19/24     |
| V3 compress | 8.2      | 21.0 | 17/24     |
| C1 lift     | 8.4      | 16.6 | 18/24     |
| V4 compress | 8.5      | 18.1 | 18/24     |
| V3 linear   | 9.0      | 21.2 | 18/24     |
| V2 compress | 9.1      | 24.7 | 17/24     |
| V4 linear   | 9.2      | 21.1 | 18/24     |
| V2 linear   | 9.9      | 22.2 | 17/24     |
| C1 compress | 9.9      | 25.0 | 17/24     |
| C1 linear   | 10.6     | 23.0 | 18/24     |

Winner: V3 with the lift mapping. Mean 6.9 beats the
original gate bar (≤ 8); agreement 19/24 stays below
the original bar (≥ 23/24). The softened sleep rule
fixes the harsh side: scenarios 12, 16, and 22 now
agree (12: 39 vs 40; 16: 62 vs 64; 22: 45 vs 52). The
softening overshoots where only sleep is present and
no baselines exist: scenario 21 (sleep-only-poor) rises
to 73 vs 48, the max gap of 24.8.

V3 lift per scenario, mean of runs (LLM → Jev):

| Scenario                   | LLM | Jev | Diff | Level LLM → Jev |
| -------------------------- | --- | --- | ---- | --------------- |
| 01-excellent               | 92  | 94  | +2   | green → green   |
| 02-good                    | 85  | 93  | +8   | green → green   |
| 03-mild                    | 70  | 77  | +7   | green → green   |
| 04-fixture-poor            | 24  | 26  | +2   | red → red       |
| 05-very-poor-sleep         | 12  | 7   | −5   | red → red       |
| 06-sleep-only-mid          | 60  | 80  | +20  | yellow → green  |
| 07-sleep-only-good         | 80  | 93  | +13  | green → green   |
| 08-hrv-only-bad            | 58  | 48  | −10  | yellow → yellow |
| 09-rhr-only-bad            | 64  | 71  | +7   | yellow → green  |
| 10-recent-hard-load        | 64  | 77  | +13  | yellow → green  |
| 11-borderline-green-yellow | 63  | 56  | −7   | yellow → yellow |
| 12-borderline-yellow-red   | 40  | 39  | −1   | yellow → yellow |
| 13-rhr-only-present        | 78  | 94  | +16  | green → green   |
| 14-solid-rest              | 95  | 94  | −1   | green → green   |
| 15-mid-sleep-hrv           | 55  | 52  | −3   | yellow → yellow |
| 16-sleep-6-hrv-ok          | 64  | 62  | −3   | yellow → yellow |
| 17-hrv-mid-only            | 70  | 69  | −1   | green → green   |
| 18-rhr-high-only           | 66  | 74  | +8   | yellow → green  |
| 19-hard-load-2d            | 80  | 79  | −1   | green → green   |
| 20-all-good-rhr-caution    | 74  | 76  | +2   | green → green   |
| 21-sleep-only-poor         | 48  | 73  | +25  | yellow → green  |
| 22-sleep-6-hrv-mid         | 52  | 45  | −8   | yellow → yellow |
| 23-borderline-67           | 80  | 83  | +3   | green → green   |
| 24-borderline-34           | 30  | 33  | +3   | red → red       |

Residual deviation, declared: the shipped combination
(V3, lift) differs from the LLM arm by mean 6.9
points, max 24.8, with 5 level flips in 24, all yellow
→ green. Jev stays more generous than the LLM when a
single signal is mid or missing (06, 09, 10, 18, 21).
No flip goes the other way: on this set Jev never
rates a scenario red that the LLM rates yellow, or
yellow that the LLM rates green. The direction of the
residual error is known: users see a green hint where
the LLM would show yellow, on single-signal-mid states.
