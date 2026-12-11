# Cycle 007 plan: OpenAI endpoint and model — explicit endpoint and model per stage

## Shape

Docs and code in one commit, as this PR requires. The
spec stays Draft until Davide ratifies it. No behavior
change beyond the configuration shape and the base path.

## Backend

- Move the `init` from `backend/llm/llamacpp.go` to
  `backend/llm/openai.go`, next to the `OpenAI` type.
  Delete `backend/llm/llamacpp.go`.
- The `init` reads `OPENAI_REASONING_ENDPOINT` and
  `OPENAI_REASONING_MODEL` for reasoning, and
  `OPENAI_STRUCTURING_ENDPOINT` and
  `OPENAI_STRUCTURING_MODEL` for structuring. An empty
  endpoint registers no provider. An empty model keeps
  an empty model. The provider label is `openai`.
- `openAIClient` appends `/v1` to the host instead of
  `/api/v1`.
- The OpenRouter call site passes
  `https://openrouter.ai/api`, so the final base URL
  stays `https://openrouter.ai/api/v1`. A code comment
  records why the host carries the `/api` suffix.
- The two comments in `openai.go` that name llama.cpp
  become generic: a plain OpenAI-compatible endpoint
  ignores the extra body fields, and reports no cost.

## Tests and CI

- The chat stubs in `backend/service/main_test.go` and
  `backend/handler/main_test.go` serve
  `/v1/chat/completions`. Their comments name the
  OpenAI tiers, not the llama.cpp tiers.
- `backend/main_test.go` controls the four new
  variables and sets endpoint plus model `stub` for
  the startup stages.
- `knowledge/main_subprocess_test.go` controls the
  four new variables.
- `backend/llm/dag_integration_test.go` comments name
  the new variables. The skip message names them too.
- The CI workflow exports the four new variables for
  the go-test run and the backend coverage gate, with
  endpoint `http://127.0.0.1:18745` and model `stub`.
- The compose file comments name the four new
  variables, one endpoint and one model per stage.

## Verification

- `gofumpt -l` clean on the touched files.
- Backend suite green with the new variables, run the
  same way CI runs it.
- A search for `LLAMACPP_REASONING_TIERS` and
  `LLAMACPP_STRUCTURING_TIERS` finds no match outside
  the embedding tier.
- CI rollup fully green: go-test and flutter-test
  `pass`, never `skipping`. Merge state checked.
- Davide ratifies the spec. Ratification is the open
  task of this cycle.

## Tree

```text
specs/
└── 007-openai-endpoint-model/
    ├── spec.md   # Draft, awaiting ratification
    ├── plan.md   # this plan
    └── tasks.md  # tasks of this cycle
backend/
├── llm/
│   ├── llamacpp.go             # deleted
│   ├── openai.go               # init moves here, base URL /v1
│   ├── openrouter.go           # host keeps final URL /api/v1
│   └── dag_integration_test.go # comments name new variables
├── main_test.go                # controls and sets new variables
├── service/main_test.go        # stub serves /v1/chat/completions
└── handler/main_test.go        # stub serves /v1/chat/completions
knowledge/
└── main_subprocess_test.go     # controls new variables
.github/workflows/push.yml      # exports new variables
docker-compose.yml               # comments name new variables
```
