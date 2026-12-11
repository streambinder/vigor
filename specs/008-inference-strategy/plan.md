# Cycle 008 plan: Inference strategy — serial or parallel LLM requests

## Shape

Backend only. One new file for the strategy, one lock in
`OpenAI.query`, one validation call in `main`, and unit
tests against a local HTTP server. One code commit, in the
same single-commit shape as the other cycles. The docs
(spec, this plan, the tasks) ship in the same commit as
the code: the spec is a Draft and the cycle is small.

## Backend

- New file `backend/llm/strategy.go`: the `InferenceStrategy`
  type, the `parallel` and `serial` values, the package
  variable that holds the chosen strategy, the global
  mutex, and `ValidateInferenceStrategy`. The function
  reads `VIGOR_INFERENCE_STRATEGY` once, defaults empty
  to `parallel`, rejects any other value with an error
  that names the variable and the two allowed values, and
  stores the chosen value.
- Lock in `OpenAI.query` in `backend/llm/openai.go`: when
  the stored strategy is `serial`, the method takes the
  global mutex for the whole call and releases it on
  return. When the strategy is `parallel`, the method
  takes no lock. The lock sits at the top of `query`, so
  it covers the HTTP round trip and every return path.
  No other call site changes. The DAG nodes keep their
  current call shape.
- Validation call in `backend/main.go`: `main` calls
  `llm.ValidateInferenceStrategy` next to
  `ValidateProviders`, and fails fast on error. The
  order is strategy first or providers first: the two
  checks are independent, so either order reads the
  same. The call goes before the providers check, so a
  bad strategy value fails before any provider setup
  is reported.
- No change to `backend/llm/provider.go` beyond what the
  new file needs: none. No change to `dag.go`. No change
  to `backend/llm/embedding/provider.go`.

## Tests

- Unit tests in `backend/llm/strategy_test.go`, in the
  same package as the code. The tests use the existing
  `fakeLLM` style only where it fits: it does not fit
  the lock test, because a fake bypasses `OpenAI.query`.
  The lock test drives a real `*OpenAI` against a local
  `httptest` server that records the maximum number of
  concurrent requests in flight. The server delays each
  response long enough for two concurrent calls to
  overlap when the lock is absent.
- Cases: unset variable validates to `parallel`; `parallel`
  validates; `serial` validates; an unknown value fails;
  `Serial` fails, since the match is exact; with `serial`,
  two concurrent queries show a maximum overlap of one;
  with `parallel`, two concurrent queries overlap.
  The tests set the package strategy variable directly
  and restore it on cleanup, since the variable is read
  once at startup and `t.Setenv` alone cannot change a
  value already read.
- The `TestHealthSyncErrorAndLimitCoverage` failure in
  the handler package is pre-existing on master and out
  of scope. The `llm` suite must be green.

## Verification

- `gofumpt -l` clean on the touched files.
- `go test ./llm/...` green.
- Full backend suite run once, to confirm the only
  failure is the pre-existing handler test.
- CI rollup checked job by job. The only accepted reds
  are the two pre-existing ones: the handler test and
  the super-linter TRIVY finding on untouched
  dependencies.

## Tree

```text
specs/
└── 008-inference-strategy/
    ├── spec.md     # Draft, waits for ratification
    ├── plan.md     # this file
    └── tasks.md    # task list
backend/
├── llm/
│   ├── openai.go       # lock in query
│   ├── strategy.go     # strategy type, values, mutex, validation
│   └── strategy_test.go  # validation and overlap tests
└── main.go             # ValidateInferenceStrategy call
```
