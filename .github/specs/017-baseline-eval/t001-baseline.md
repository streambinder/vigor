# T001 — pre-phase baseline (Fase (a), ciclo 017)

Recorded 2026-12-16 on branch `feat/baseline-eval` at `418fa801`,
before any scorer change. Full output:
`~/workspace/vigor-research/runs-baseline-eval/t001-baseline/go-test-all.log`.

## `go test ./...` (backend, no build tag)

Exit code 1. 15 packages OK, 3 fail — all pre-existing, listed not
fixed (baseline doc §10d.3 records the same three):

| Package   | Result | Failing test / cause                                                                       |
| --------- | ------ | ------------------------------------------------------------------------------------------ |
| `handler` | FAIL   | `TestTrainingErrorMappingsFakeCoverage` (500 vs 503 expected, `OPENROUTER_API_KEY` absent) |
| `llm/rag` | FAIL   | test binary dies via `log.Fatal`: `No EmbeddingModel available`                            |
| `service` | FAIL   | test binary dies via `log.Fatal`: `No EmbeddingModel available`                            |

OK: root, `database`, `dm`, `dm/prompt`, `encoder`, `event`,
`handler/dto`, `handler/middleware`, `llm`, `llm/embedding`,
`llm/pipeline`, `llm/prompt`, `model`, `token`, `util`.

## Integration suite (23 subtests)

`go test -tags=integration -run TestGenTrainingDAGTrajectories`
skips here (0.00 s): no reasoning LLM provider configured, no
credential in this environment. The 19 pass / 4 duration-fail state
is the road-B run recorded in the baseline doc §9c (16/12/2026,
OpenRouter Gemini, 238 s): 18 old subtests pass, 5 new scenarios
1 pass / 4 fail, all four on duration overshoot (+28–60%,
`ValidateDuration`, production ±15% tolerance). No live run is
part of T001; the suite state is re-checked after the D3 move
in T003.
