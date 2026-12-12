# Cycle 010 plan: readiness score on the decision model

## Shape

Docs and code in one pull request, one commit per plan phase,
as cycles 007–009 did. The spec stays Draft until Davide
ratifies it; this order treats the Draft as the ratified
baseline for the work, and the open points A-001 and A-002
are decided by Davide in review, with the defaults below.

## Phase 1 — calibration gate (before any implementation)

The benchmark in `benchmark.md` (14 scenarios, mean gap 11.6,
level agreement 11/14) does not confirm a drop-in
replacement. The gate runs before implementation and decides
whether implementation happens at all.

- The harness in `~/workspace/vigor-spec010-bench/bench.py`
  grows to 24 scenarios: the original 14 plus 10 new ones
  that probe the mid-range and the two level boundaries
  (single-signal mid cases, sleep 6.0 with mid HRV, hard
  load two days out, RHR-only high, sleep-only poor,
  borderline 67 and borderline 34).
- LLM arm: 2 runs per scenario (the arm was deterministic
  in the first run; the second run checks that again).
- Jev candidates, each 2 runs per scenario:
  - C1 — the 5-level rubric of the first benchmark
    (worst to best), linear mapping, as the baseline.
  - C2 — a 7-level readiness rubric (worst to best:
    severely compromised, significantly fatigued,
    fatigued, moderately fatigued, slightly fatigued,
    mostly recovered, fully recovered), linear mapping.
  - C3 — the 7-level rubric with one instruction change:
    a single bad signal with the other signals good is
    a moderate reduction, never a severe one.
- Mappings tried offline on the stored raw scores, fixed
  before the run, never fitted to the run:
  - M-linear: raw / (levels − 1) × 100.
  - M-compress: piecewise through (0, 0), (0.25, 22),
    (0.5, 50), (0.75, 76), (1, 92), which compresses
    both ends toward the range the LLM arm uses.
- Gate, on the full 24-scenario set, mean of runs:
  mean absolute difference ≤ 8 points and level
  agreement ≥ 13/14 as a fraction (at most 1 level flip
  in 24). The combination that passes with the largest
  margin wins; on a tie, the simpler one wins (fewer
  levels, linear mapping, no instruction change).
- If no combination passes, implementation does not
  start. The gate report lists the numbers and what
  would be needed to pass (more scenarios, a different
  rubric, or a real-data validation path).

Outcome: no combination passed (best C1 compress, mean
9.9, agreement 17/24). Implementation did not start at
that point. Davide then decided 2026-12-12 to proceed
anyway, with the Jev prompt adjusted to compensate for
Jev's severity. The post-gate tuning that followed
(`benchmark.md`, 144 calls) picks V3 on the 5-level
rubric with the lift mapping: mean 6.9, agreement
19/24, 5 flips, all yellow → green. The gate no longer
blocks implementation; the residual deviation is
declared in `benchmark.md` and in the pull request.

Defaults decided here, for Davide to confirm in review:

- A-001: decided by Davide 2026-12-12 (see the spec):
  the 5-level rubric with the V3 instructions, not the
  7-level readiness rubric. The 7-level rubric made the
  gap worse (mean 13.5 linear, 13.0 compress).
- A-002: decided by Davide 2026-12-12 (see the spec):
  proceed despite the failed gate, with V3 and the lift
  mapping. The original threshold is superseded by his
  decision.

## Phase 2 — implementation

- `GenReadiness` in `backend/llm/readiness.go` asks Jev
  one `KindScore` question through `decide()`, with
  `ctx`, the state from `prompt.ReadinessUser`, and the
  rubric and instructions in the `prompt` templates. The question
  ID is `readiness`. The rubric is the 5-level rubric
  with the V3 instructions from the post-gate tuning in
  `benchmark.md`. The timeout is 30 s, as today.
- The raw score maps to readiness 0–100 in code with
  the lift mapping from `benchmark.md`: piecewise
  through (0, 0), (0.25, 32), (0.5, 56), (0.75, 79),
  (1, 94), on the raw score divided by 4. An answer
  outside the rubric fails the probe (`decide()` already
  validates the range, and `GenReadiness` checks it
  again); no clamping of an out-of-range answer.
- The backend returns the score only: `levelForScore`
  and the template leave `backend/llm/readiness.go`, and
  `ReadinessResponse` carries score and metrics only.
  The metric states from `readinessMetrics` stay, as
  data (A-006). The probe step is a decision-model step
  (`model.ModelStep`), not a language-model step: the
  service seam follows the new return type, and the two
  service test stubs follow it mechanically. The
  behaviour of the service tests is unchanged. The
  profile-language lookup leaves the service with the
  template: the backend renders no user-facing text.
- The level mapping and the summary template move to
  the app. The app maps the score to its level in code,
  with the same thresholds (green ≥ 67, yellow ≥ 34,
  red below), and renders the summary from the app i18n
  files (Italian and English, English fallback),
  driven by the level and by the worst metric statuses
  from the returned metrics. It names the driving
  signal without naming raw metric values, and stays
  1–2 sentences. The Dart model regenerates from the
  backend model with the repository codegen, and the
  generated localizations regenerate with
  `flutter gen-l10n`; both generated outputs are
  committed.
- The reasoning-LLM call leaves the readiness path.
  `prompt.ReadinessUser` stays: it renders the state
  for the Jev question. `prompt.ReadinessSystem` is
  used nowhere else; it is removed with its generated
  file entry, and the template file is regenerated.
  The daily cache, the coalescing, the morning
  alignment, and the 404 are unchanged.
- A failed Jev call fails the probe as a failed LLM
  call does today: the error reaches the handler as
  500, nothing is stored, the next homepage open
  retries once. No fallback to the LLM, no invented
  score.

## Phase 3 — tests

- New tests in `backend/llm/readiness_test.go`, next to
  the code they cover, with the fake decision client
  seam (`installFakeDecisionClient`).
- Mapping cases: raw scores at the rubric ends and
  mid-points map to the recorded values; level
  boundaries stay 67 and 34, verified on the app side.
- Template cases move to the app: new tests in
  `app/test/readiness_summary_test.dart` cover the
  level mapping and the template in both languages —
  all signals good (green, train, no raw value named),
  poor sleep and low HRV (red, sleep named as the
  driver, Italian and English), one signal missing
  (no mention of the missing metric).
- Error cases: decision client error fails the probe;
  an out-of-range score fails the probe.
- The existing `TestGenReadiness` cases in
  `backend/llm/coverage_test.go` move to the new shape:
  they exercise `GenReadiness` through the fake
  decision client instead of the fake LLM provider.
- The service tests in `backend/service/readiness_test.go`
  are unchanged: the seam is the same function.
  The app tests in `app/test/service_locator_readiness_test.dart`
  follow the new contract: cached and stubbed hints
  carry score and metrics only, no level or summary.

## Phase 4 — verification

- `gofumpt -l` clean on the touched files.
- `go test ./...` in `backend` green.
- `flutter analyze` and `flutter test` in `app` green.
- The prompt template regenerates cleanly (`go generate`
  or the repo's generation step, whichever the touched
  file needs); the generated file is committed. The Dart
  model regenerates with the repository codegen and the
  localizations with `flutter gen-l10n`; both generated
  outputs are committed, so the CI generate jobs stay
  green.
- CI rollup fully checked: go-test and flutter-test
  `pass`, never `skipping` on a touched path. Merge
  state checked. The known pre-existing reds
  (`TestHealthSyncErrorAndLimitCoverage`, super-linter
  TRIVY on untouched dependencies) are out of scope
  for this cycle.
- Davide ratifies the spec. Ratification is the open
  task of this cycle.

## Tree

```text
specs/
└── 010-readiness-jev-score/
    ├── spec.md      # Draft, awaiting ratification
    ├── plan.md      # this plan
    ├── tasks.md     # tasks of this cycle
    └── benchmark.md # gate results recorded here
backend/
└── llm/
    ├── readiness.go      # Jev question, mapping, score only
    ├── readiness_test.go # mapping and error paths
    └── coverage_test.go  # TestGenReadiness, new shape
└── dm/
    └── prompt/
        ├── gen_readiness.qtpl    # ReadinessSystem removed
        └── gen_readiness.qtpl.go # regenerated
backend/
└── model/
    └── health.go         # ReadinessResponse: score, metrics
app/
└── lib/
    ├── models/
    │   ├── readiness_response.dart # regenerated: score, metrics
    │   └── readiness_summary.dart  # level mapping, template
    └── l10n/
        ├── app_en.arb    # summary and driver keys
        └── app_it.arb    # summary and driver keys
app/
└── test/
    └── readiness_summary_test.dart # mapping, template it/en
```
