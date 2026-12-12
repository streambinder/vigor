# Cycle 013: Limen latency and cost metrics — tasks

- [x] Spec 013 drafted (first as 014, renumbered 2026-12-12), ratified 2026-12-12 (M-001…M-004 recorded in spec.md, plus Davide's client-side-only latency constraint)
- [x] Plan written (verified code facts on master e67cdfe)
- [x] Backend: `LatencyMs` on `model.LLMStep` (`backend/model/llm_step.go`)
- [x] Backend: `query()` measures from before the serial lock, `LatencyMs` on all return paths, failure log key unified to `latency` (`backend/llm/openai.go`)
- [x] Backend: cost comment states the 0-by-decision rule (M-003)
- [x] Backend tests: `TestOpenAIQueryRecordsLatencyAndCost` — no-cost → 0 + latency, with-cost → parsed value, error + truncation paths carry latency, lock-wait inclusion
- [x] Analyzer: per-model cost/latency stats, `latency_ms` on trajectory + history entries, per-model `cost_outlier` (`~/workspace/vigor-trajectory-analysis/analyze.py`, not in this PR)
- [x] Verify: gofmt/gofumpt, go vet, golangci-lint, `go test ./backend/...` (race); synthetic `analyze.py` end-to-end run in /tmp
- [ ] Single signed commit on branch `feat/limen-metrics`, PR opened, CI green + CLEAN, no merge
