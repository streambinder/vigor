# Cycle 013: Limen latency and cost metrics — plan

Status: Ratified 2026-12-12. One commit, one PR, no merge (Davide merges).

## What the code looks like today (verified on master `e67cdfe`)

- `model.LLMStep` (`backend/model/llm_step.go`) has Model, Prompt,
  Output, Usage. No latency field. `model.DMStep`
  (`backend/model/dm_step.go:16`) already carries `LatencyMs int64` (tag `latency_ms`). All `LLMStep` literals in the repository use keyed
  fields, so adding a field breaks nothing.
- `OpenAI.query` (`backend/llm/openai.go:65`) measures `start :=
time.Now()` after `inferenceMu.Lock()` and logs the elapsed time
  (`Dur("latency", ...)` on success, `Dur("elapsed", ...)` on
  failure) but stores nothing on the step. Cost comes from
  `completion.Usage.JSON.ExtraFields["cost"]`, an OpenRouter
  extension; absent, `ParseFloat` fails and cost stays 0.
- Step payloads are jsonb (`backend/model/model_step.go`), so a new
  field needs no DB migration.
- `analyze.py` (trajectory daily analysis, `~/workspace/
vigor-trajectory-analysis/analyze.py`, outside this repository) sums
  `usage.cost` per trajectory and computes one `cost_outlier`
  median over all models mixed. Its `state.json` history entries
  carry ID, created_at, cost, steps, models, error_class.

## Backend (`backend/`)

`backend/model/llm_step.go`: add `LatencyMs int64` (tag `latency_ms`) to `LLMStep`, after `Usage`, mirroring
`DMStep`. No codegen impact (`codegen:skip`, the app reads step
payloads as untyped maps).

`backend/llm/openai.go`, `query()`:

- Move `start := time.Now()` before the serial lock, so the
  measurement includes queue wait (M-001). The log lines keep
  using `time.Since(start)`, so log and step agree; unify the
  failure log key from `elapsed` to `latency` (nothing parses the
  old key; the daily log reads use the `latency` field on the
  success line).
- Give `query` named returns and set `step.LatencyMs` from
  `time.Since(start).Milliseconds()` in a `defer`, so every return
  path carries it: success, request error, empty choices,
  truncation (`finish_reason=length`), and other finish reasons
  (M-002). The latency defer is registered after the lock-release
  defer, so it runs first (LIFO) and the recorded latency spans
  lock wait plus call, not the unlock itself.
- Cost comment (M-003): rewrite the comment above the `ParseFloat`
  to state the decision — a plain OpenAI-compatible endpoint such
  as Limen bills nothing per call, so an absent `cost` is 0 by
  decision, not by missing data. Behaviour unchanged: a present
  `cost` is still recorded.

Latency is measured client-side in Vigor, always. No field is read
from the LLM response for latency, and no token accounting is
added (M-003, out of scope).

## Tests (`backend/llm/openai_test.go`)

New `TestOpenAIQueryRecordsLatencyAndCost`, against an `httptest`
server in the pattern already used by
`TestOpenAIClientSendsAPIKey` (stub `chat.completion` JSON, 5 ms
sleep in the handler so `LatencyMs > 0` is deterministic, not a
sub-millisecond coin flip):

- Response without `cost` → `step.Usage.Cost == 0`,
  `step.LatencyMs > 0`, no error.
- Response with `"cost": 0.002` inside `usage` → parsed value
  recorded, `LatencyMs > 0`.
- Server 500 → error returned and the returned step still has
  `LatencyMs > 0` (M-002).
- `finish_reason: "length"` → `errors.Is(err, ErrLLMTruncated)`
  and `LatencyMs > 0` (M-002).
- Lock-wait inclusion (M-001): with `inferenceStrategy` set to
  serial (restored in `t.Cleanup`; package tests run
  sequentially, no `t.Parallel` in `backend/llm`), hold
  `inferenceMu` from the test goroutine for ~20 ms while `query`
  runs in another, then assert `LatencyMs >= 15`. Both goroutines
  are joined before the test returns (TestMain runs goleak).

## Analyzer (`~/workspace/vigor-trajectory-analysis/analyze.py`, not in this PR)

Per-model statistics (M-004), keeping every existing report field:

- Each trajectory entry and history entry gains `latency_ms`:
  the sum of `llm.latency_ms` over its LLM steps, null when no
  step carries it. Old history entries without the field are
  excluded from latency statistics, never read as 0 ms.
- New report key `model_stats`, keyed on the step `model` field:
  per model, step-latency median/min/max/count over the new
  trajectories' LLM steps, and the cost median over
  single-model trajectories (history plus new). A trajectory
  touching two models contributes its steps to each group; its
  total cost goes to neither median.
- The `cost_outlier` signal switches to the per-model history
  median (single-model trajectories with cost > 0 only).
  Multi-model trajectories are skipped by that signal.
- Limen trajectories report cost 0 as a real value in their own
  model group.

## Verification

- `go test ./backend/...` (race, via the repository's usual invocation),
  `gofmt`/`gofumpt`, `go vet`, golangci-lint as configured.
- `analyze.py`: synthetic end-to-end run in `/tmp` (copied
  script + state, stubbed `imperium-ssh` via a `HOME` override)
  with canned trajectories for both models, with and without
  `latency_ms`, asserting per-model grouping, the missing-field
  exclusion, and the per-model outlier signal. `py_compile` clean.
  The real daily run stays owned by the 07:41 cron; this cycle
  does not advance the watermark.
- Post-deploy (by Davide, not this cycle): one real Limen
  generation — every LLM step carries `latency_ms`, sum in the
  13–18 s range measured 2026-12-12, cost 0 — and one
  `analyze.py` run showing Limen and Gemini as separate groups.

## Out of scope (per spec)

Token accounting from Limen, timing headers, backfilling latency
for past trajectories, app-side display, any reliance on a Limen
response latency field.
