# Cycle 010: readiness score on the decision model

Status: Draft, awaiting ratification by Davide.

## Context

`GenReadiness` (`backend/llm/readiness.go`) scores how ready
the user is to train today, from the recovery snapshot and the
recent Vigor sessions. It makes one short reasoning-LLM call
(temperature 0.3, max tokens 800, effort minimal, timeout 30 s)
and parses a JSON object with score 0–100, level, and a 1–2
sentence summary in the user's language. The service
(`backend/service/readiness.go`) caches the probe of the day,
coalesces concurrent probes, and runs it only once the wearable
synced a sleep row dated today. A failed probe is not stored:
the next homepage open retries once. The handler maps a probe
error to 500 and no recovery data to 404.

The reasoning stage runs on Limen now (cycles 007–009, and
the exclusive-Limen change after them). The readiness probe
therefore occupies the single Limen session, serialised with
every generation by the inference-strategy mutex.

The decision model already scores recovery in the generation
pipeline. `runHealthNode` (`backend/llm/dag.go`) asks Jev
(`typesafe/jev-1.14`, via `decide()` in `backend/llm/dm.go`)
one `KindScore` question against the same snapshot text,
with the 5-level `recoveryLevels` rubric, and maps the score
to volume and intensity modifiers in code. Jev answers with
a probability-weighted score, a per-level distribution, and
a confidence. Jev does not generate text and does not do
arithmetic: computation and business rules stay in code
(`backend/dm/dm.go`).

So the readiness output splits in two. The score is a
judgment on a rubric: the shape Jev answers natively. The
summary is generated prose: Jev cannot write it. With Jev,
the summary becomes a template in code, driven by the score,
the level, and the metric statuses the service already
computes in `readinessMetrics` (sleep, HRV, resting HR each
rated good, caution, or poor).

Decision 2026-12-12 (Davide): the backend returns only
the score, with the metric states as data. The level
mapping and the summary template move entirely to the
app, via code and i18n templates: data and presentation
split at the API boundary, so the backend never renders
user-facing text and the app owns the language. The
literal instruction ("only the score") is adapted in
one point, recorded as A-006: the backend still returns
the metric states from `readinessMetrics`, because a
summary driven by the level alone loses the driver
detail the template needs (see A-006).

## Hypothesis challenge

Hypothesis: the readiness score belongs on Jev, not on the
reasoning LLM, and the summary becomes a deterministic
template.

Evidence for the hypothesis:

- The benchmark (`benchmark.md` in this directory) ran both
  arms on the same 14 synthetic snapshots, same state text:
  rank agreement Spearman rho 0.974, mean absolute
  difference 11.6 points, level agreement 11/14, 0 failures
  in 70 calls. Jev orders recovery the same way the LLM
  does; the disagreement is calibration, not judgment.
- Precedent in the same codebase: the health node already
  trusts a Jev score for recovery, against the same snapshot
  text, and maps it to generation decisions.
- Jev is deterministic on this workload (max 1.25 points
  between two runs) and fast (mean 1.18 s vs 4.71 s for the
  LLM arm, max 1.65 s vs 20.82 s), and it takes the probe off
  the single Limen session entirely.
- Jev costs $0.000027 per call (input tokens only). The
  probe runs at most once per user per day.
- Jev reports a confidence and a per-level distribution.
  The lowest confidences in the benchmark (0.52–0.63) fall
  exactly on the contested mid cases, so the model flags
  where it is unsure.

Evidence against the hypothesis, and risks:

- The benchmark does not confirm a drop-in replacement.
  Mean gap 11.6 points, max 21.1, with 3 level flips in 14
  cases (06 and 10 yellow → green, 12 yellow → red). Jev
  is more extreme than the LLM: it saturates near 100 when
  the signals are good (99+ in 5 cases where the LLM gives
  78–95) and punishes a single bad signal harder (08:
  HRV-only bad, 39 vs 58). Shipping the linear mapping
  uncalibrated changes what users see.
- The benchmark used synthetic scenarios only. No real
  snapshot was used: the constitution forbids analytics
  access to the health tables. Calibration against real
  snapshots needs a read path that does not exist yet, or
  a larger synthetic set plus a real-data validation step
  agreed with the owner.
- The template summary loses the LLM's free phrasing. The
  LLM summaries in the benchmark name the driving signal
  ("you slept poorly ... after yesterday's hard session").
  A template must reproduce that driver attribution, in
  Italian and in English, without naming raw metric values,
  or the hint reads as canned.
- `decide()` owns no fallback: an unreachable or incoherent
  decision model fails the node, and with it the probe.
  The current probe fails the same way (fail fast, no
  retry), so the user-visible behaviour is unchanged, but
  the failure now depends on OpenRouter and Jev instead of
  on the local Limen rig. A local-rig outage no longer
  affects readiness; an OpenRouter outage does.

Alternatives considered:

- Stay on the LLM. Rejected as the direction, kept as the
  fallback: the probe works today, but it holds the shared
  Limen session, costs the slowest call in the app open
  path, and its score is a parsed JSON field with no
  distribution or confidence behind it.
- Hybrid: Jev for the score, LLM for the summary only.
  Rejected: it keeps the Limen call the change exists to
  remove, and pays both models for one hint.
- Finer rubric (7 levels) or a piecewise mapping instead
  of linear raw / 4 * 100. Not rejected: this is the
  calibration work the plan phase runs before
  implementation, against a larger scenario set and a
  stated acceptance threshold.
- A separate rubric for readiness instead of reusing
  `recoveryLevels`. Kept open for the plan phase: reuse
  keeps one rubric in one place, but the readiness rubric
  is user-facing (score 0–100) while the health node's is
  an internal modifier input.

Outcome: proceed with reserve. The design is sound and the
precedent exists, but the benchmark sets a calibration gate
before implementation: the Jev score must meet an agreed
threshold against the LLM arm on a larger scenario set, and
the template summary must cover the driver cases the LLM
summaries show.

Decision 2026-12-12 (Davide): proceed despite the failed
gate, with the Jev prompt adjusted to compensate for Jev's
severity. The post-gate tuning in `benchmark.md` picks V3
with the lift mapping (mean 6.9, agreement 19/24). The
residual deviation from the LLM arm is declared in
`benchmark.md` and in the implementation pull request, not
hidden. A-001 and A-002 are decided in this sense below.

## Requirements

- **FR-001**: `GenReadiness` asks Jev one `KindScore`
  question through `decide()`, with the state rendered by
  `ReadinessUser` (snapshot plus recent sessions), and the
  rubric and instructions in the `prompt` templates
  (`gen_readiness_instructions.qtpl`). The reasoning-LLM
  call leaves the readiness path.
- **FR-002**: The Jev raw score maps to readiness 0–100 in
  code, with the lift mapping recorded in `benchmark.md`:
  piecewise through (0, 0), (0.25, 32), (0.5, 56),
  (0.75, 79), (1, 94), on the raw score divided by 4.
  The backend returns the score only. The level mapping
  lives in the app, with the same thresholds (green ≥ 67,
  yellow ≥ 34, red below), so the bucket always matches
  the number.
- **FR-003**: The summary is a template in the app, via
  the app i18n files (Italian and English, English
  fallback), driven by the level and by the worst metric
  statuses from the `metrics` the backend returns. It
  names the driving signal without naming raw metric
  values, as the LLM prompt requires today. It stays
  1–2 sentences. The backend renders no user-facing
  text.
- **FR-004**: The response shape is score plus metrics:
  `ReadinessResponse` with score and metrics only; level
  and summary leave the backend response. The daily
  cache, the coalescing, the morning alignment, and the
  404 for no recovery data are unchanged.
- **FR-005**: A failed Jev call fails the probe the way a
  failed LLM call does today: the error reaches the
  handler as 500, nothing is stored, the next homepage
  open retries once. No fallback to the LLM, no invented
  score.
- **FR-006**: The Jev call carries the same timeout
  discipline as the probe today (30 s) and the decision
  model's validation: an answer outside the rubric fails
  the probe instead of producing a clamped score.
- **FR-007**: The calibration set and its acceptance
  threshold live in `benchmark.md` before implementation:
  mean absolute difference and level agreement against the
  LLM arm on the scenario set, plus the real-data
  validation the plan phase agrees.

## Acceptance scenarios

- **SC-001**: On the calibration set, the Jev score meets
  the threshold recorded in `benchmark.md` (mean absolute
  difference and level agreement). The numbers are in the
  file, not in a reviewer's head.
- **SC-002**: For a snapshot with all signals good, the
  score is green and the app summary says to train,
  naming no raw metric value.
- **SC-003**: For a snapshot with poor sleep and low HRV,
  the score is red and the app summary names sleep as
  the driver, in the user's language.
- **SC-004**: For a snapshot with one signal missing, the
  score does not treat the absence as a bad value, and
  the app summary does not mention the missing metric.
- **SC-005**: With Jev unreachable, the probe returns 500,
  stores nothing, and a later homepage open retries.
- **SC-006**: The daily cache serves a stored probe without
  a new Jev call, as today.
- **SC-007**: The backend suite passes, including new
  tests for the mapping and the error path, run the same
  way CI runs it. The app suite passes, including new
  tests for the level mapping and the template in both
  languages.

## Assumptions and open points

- **A-001**: Decided by Davide 2026-12-12: the rubric is
  the 5-level rubric, worst to best (severely compromised,
  significantly fatigued, fatigued, slightly fatigued,
  fully recovered), with the V3 instructions from the
  post-gate tuning in `benchmark.md` (softened
  single-signal rule and softened sleep-under-6 rule).
  Not the 7-level readiness rubric the plan proposed as
  default: the 7-level rubric made the gap worse.
- **A-002**: Decided by Davide 2026-12-12: implementation
  proceeds despite the failed gate. The original
  threshold (mean ≤ 8, agreement ≥ 13/14 as a fraction)
  is superseded by his decision. The shipped combination
  is V3 with the lift mapping: mean 6.9, agreement
  19/24, residual deviation declared in `benchmark.md`.
- **A-003**: Real-snapshot validation needs a read path
  that respects the constitution (no analytics access to
  health tables). Until one exists, the calibration set
  is synthetic and the limit is stated in `benchmark.md`.
- **A-004**: The template summary covers Italian and
  English. Other profile languages fall back to English,
  as the LLM prompt does today.
- **A-005**: Jev stays `typesafe/jev-1.14` on OpenRouter,
  via the existing decision-model client. No new provider,
  no new key.
- **A-006**: Decided by Davide 2026-12-12: the backend
  returns only the score; the level mapping and the
  summary template move entirely to the app, via code
  and i18n templates (data and presentation split at
  the API boundary). Adapted from the literal order in
  one point: the backend still returns the metric
  states from `readinessMetrics` (sleep, HRV, resting
  HR rated good, caution, or poor, plus recent load)
  as data, not presentation. Without them the app
  summary would be driven by the level alone, and
  would lose the driver detail: a yellow hint with
  poor sleep would read "Take it easy today:
  recovery is not complete." instead of "Take it
  easy today: you slept poorly." The metric states
  were already part of the response before this
  cycle, as data the app shows; this decision keeps
  them and removes only the presentation fields
  (level, summary).
- **A-007**: Decided by Davide 2026-12-12: all prompts
  live in a dedicated qtpl template in
  `backend/llm/prompt`, never as string literals in Go
  code, so they are easier to review and maintain. The
  readiness instructions and rubric moved first; on his
  further order the same day the rule extends to the
  refine prompts and to every Jev question, rubric and
  option of the generation pipeline (derive, history,
  constraints, health, muscle targeting), with the
  prompt text byte-identical to the code it replaces.
  Text built from data (truncated catalog descriptions,
  article titles, aliases) stays in code. This extends
  beyond this cycle's original scope (generation
  pipeline, health node) on his order; the move changes
  no behaviour.
- **A-008**: Decided by Davide 2026-12-12: prompt
  templates split by consumer, per call site, not by
  filename. A template lives in `backend/dm/prompt`
  when the text it renders is consumed by `decide()` /
  the decision model: question instructions, criteria,
  options, rubrics, and the textual state passed to
  `decide()`. A template stays in `backend/llm/prompt`
  when it is consumed by `query()` / the LLM: system
  prompts and user messages. A `Node*User` template
  that renders state for `decide()` moves with its
  group, even though its name matches an LLM message.
  Moved to `backend/dm/prompt`: readiness (state,
  instructions, levels), derive (9 questions), history,
  constraints (20 claims), health, muscle targeting.
  Stayed in `backend/llm/prompt`: strategy, exercises,
  load, creative, refine, flow. The move is pure: the
  rendered text stays byte-identical, verified by a
  golden capture over all templates. Motivation: the
  two consumers have different contracts (Jev judges
  fixed questions against a state; the LLM generates
  text), so each package holds only the text its model
  reads, and a change to one side cannot silently
  alter the other. No template is consumed by both
  models; if one ever is, it lives in one package
  only and the dual use is documented, never
  duplicated.

## Calibration gate — outcome (2026-12-12)

The gate ran before implementation, as the plan requires.
It did not pass: no candidate met mean absolute
difference ≤ 8 and level agreement ≥ 13/14 on the
24-scenario set (best: 5-level rubric with the compress
mapping, mean 9.9, agreement 17/24). The numbers are in
`benchmark.md`. No implementation started at that point
and no implementation PR opened then. A-001 and A-002
stayed open for the owner: the gate shows the
disagreement is structural (level flips no monotonic
mapping reconciles), so the next step was a decision on
the bar, the reference, or the question design, not a
calibration tweak.

Decision 2026-12-12 (Davide): proceed anyway, with the
Jev prompt adjusted to compensate for Jev's severity.
The post-gate tuning in `benchmark.md` picks V3 with
the lift mapping (mean 6.9, agreement 19/24, 5 flips,
all yellow → green). The gate no longer blocks
implementation; the residual deviation is declared.
A-001 and A-002 are decided in this sense, and the
implementation follows the plan phase 2 as updated.

## Out of scope

- Changes to the generation pipeline or the health node.
- Changes to the decision model, its provider, or its key.
- Changes to the readiness cache, the morning alignment,
  or the 404.
- A fallback from Jev to the LLM.
