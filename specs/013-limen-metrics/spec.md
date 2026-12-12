# Cycle 013: Limen latency and cost metrics

Status: Ratified 2026-12-12 by Davide, as drafted (M-001…M-004 all
as proposed). One commit, one PR, no merge (Davide merges).

Ratification adds one constraint on top of the draft: latency is
measured client-side in Vigor for ALL requests, never relying on
any latency field from an LLM response. A separate Limen PR
exposes the fields server-side (real elapsed + cost 0, tokens stay
0); this cycle must not depend on it.

Number note: both 012 cycles merged onto master (background
generation #346 and decision reasons #347); this cycle is 013,
the next free number. First drafted as 014, renumbered
2026-12-12 per Davide's decision.

## Context

The 2026-12-12 benchmark of the first 5 Limen trajectories
(`tiro/vigor`) against the Gemini baseline could not compare
latency or real cost from the database:

- All steps of a trajectory share one timestamp (single
  transaction), and `completed_in` is empty. Latency exists only
  in the backend logs on lobster: Limen median 5.8 s per LLM
  call, mean 7.3 s, max 20.6 s; Gemini median 1.4 s. Whole
  generations: 12.6 s, 18.1 s, 18.0 s, one 64 s outlier.
- Limen returns `usage` hardcoded to zero, no `cost` field, no
  timing headers. Real token counts are not recoverable without
  changing the Limen shim. Recorded cost is therefore 0 today,
  but by absence of the field, not by decision.

Verified in code (clone at PR #346 head, master base `c67f356`):

- `model.LLMStep` (`backend/model/llm_step.go:19`) has model,
  prompt, output, usage. No latency field. `model.DMStep`
  (`backend/model/dm_step.go:16`) already carries
  `LatencyMs int64` (tag `latency_ms`), so the LLM step is the
  only step kind without recorded latency.
- `OpenAI.query` (`backend/llm/openai.go:65`) already measures
  `start := time.Now()` and logs `Dur("latency", ...)` on
  success and failure. The measurement exists; it is not stored
  on the step. Note the order today: `inferenceMu.Lock()` runs
  before `start`, so the logged latency excludes queue wait
  under the serial inference strategy.
- Cost parsing (`backend/llm/openai.go:134`): `cost` is an
  OpenRouter extension read from raw JSON; absent on a plain
  OpenAI-compatible endpoint (Limen), `ParseFloat` fails and
  cost stays 0. The comment already says zero is the right
  fallback, but no test pins that as a decision.
- Step payloads are jsonb, so a new field needs no DB migration.
- `analyze.py` (trajectory daily analysis) sums `usage.cost`
  per trajectory and computes the cost-outlier median across
  all models mixed: Gemini-era costs and Limen zeros share one
  statistic.

## Proposal

1. **Latency on the LLM step.** Add `LatencyMs int64` (tag `latency_ms`) to `model.LLMStep`, mirroring `DMStep`.
   `OpenAI.query` sets it from the existing `start` measurement
   before returning the step.
2. **Cost fixed at 0 USD for Limen, explicitly.** No Limen shim
   change. The absent-`cost` fallback in `openai.go` becomes a
   stated decision in the comment (plain OpenAI-compatible
   endpoints such as Limen bill nothing per call; cost is 0 by
   decision, not by missing data), pinned by a test: response
   without `cost` records 0, response with `cost` records it.
3. **Per-model statistics in `analyze.py`.** Cost and latency
   medians computed per model, never across eras. Steps
   recorded before this cycle have no `latency_ms`: they are
   excluded from latency statistics, never read as 0 ms.
   Limen trajectories report cost 0 as a real value in their
   own model group.

Out of scope: token accounting from Limen (needs a shim change),
timing headers, backfilling latency for past trajectories,
app-side display.

## Points to ratify — all ratified 2026-12-12 as proposed

- **M-001** Latency start point: before `inferenceMu.Lock()`
  (includes serial queue wait; measures what the generation
  actually waited) or after, as the log does today (pure call
  time; cleaner model comparison). Proposal: before the lock,
  because the benchmark question is generation time, and queue
  wait under the serial strategy is part of it. The log line
  moves with it so log and step agree.
- **M-002** Failed calls: set `latency_ms` also on the step
  returned on error and truncation paths, so a cancelled or
  failed trajectory still shows where its time went. Proposal:
  yes, same measurement, set before every return.
- **M-003** Cost: comment plus pinning test only, no config
  flag and no per-provider price table. Proposal: yes, a flag
  would be surface area for a constant.
- **M-004** `analyze.py`: per-model grouping keyed on the step
  `model` field; a trajectory touching two models contributes
  its steps to each group, its total cost to neither median.
  Proposal: yes.

## Verification (when implemented)

- Unit test: stubbed completion without `cost` yields step
  `Usage.Cost == 0` and `LatencyMs > 0`; with `cost` yields the
  parsed value.
- Unit test: error and truncation paths return a step with
  `LatencyMs` set (if M-002 ratified as proposed).
- One real Limen generation after deploy: every LLM step in the
  trajectory carries `latency_ms`, sum in the 13–18 s range
  measured on 2026-12-12, cost 0.
- `analyze.py` run on the same window: Limen and Gemini
  reported as separate groups, no mixed median.
