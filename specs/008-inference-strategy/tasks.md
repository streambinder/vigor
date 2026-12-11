# Cycle 008 tasks

- [x] T001 Strategy: new file `backend/llm/strategy.go`
      with the `InferenceStrategy` type, the `parallel`
      and `serial` values, the stored strategy, the
      global mutex, and `ValidateInferenceStrategy`.
      Empty means `parallel`. Unknown value fails with
      an error that names the variable and the allowed
      values. Exact match, case-sensitive.
- [x] T002 Lock: `OpenAI.query` in
      `backend/llm/openai.go` takes the global mutex
      for the whole call when the strategy is `serial`,
      and no lock when it is `parallel`. No other call
      site changes. The DAG is unchanged.
- [x] T003 Startup: `backend/main.go` calls
      `llm.ValidateInferenceStrategy` next to
      `ValidateProviders`, and fails fast on error.
- [x] T004 Tests: `backend/llm/strategy_test.go`.
      Validation cases: unset, `parallel`, `serial`,
      unknown value, `Serial`. Overlap cases against a
      local HTTP server: two concurrent queries show a
      maximum overlap of one with `serial`, and overlap
      with `parallel`.
- [x] T005 Verification: `gofumpt -l` clean on the
      touched files. `go test ./llm/...` green. Full
      backend suite run once, to confirm the only
      failure is the pre-existing handler test.
- [ ] T006 Ratification by Davide: the spec stays a
      Draft until he ratifies it.

## Convergence notes

- Implementation ships in one commit: docs and code
  together. Every file appears in exactly one commit.
- T006 stays open: ratification belongs to Davide.
- The pre-existing handler test failure
  (`TestHealthSyncErrorAndLimitCoverage`) and the
  pre-existing super-linter TRIVY finding are out of
  scope for this cycle.
