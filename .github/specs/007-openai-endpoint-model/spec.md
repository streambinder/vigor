# Cycle 007: OpenAI endpoint and model — explicit endpoint and model per stage

Status: Draft, awaiting ratification by Davide.

## Context

The backend talks to chat providers through one client,
`openAIClient`, in `backend/llm/openai.go`. The client
speaks plain OpenAI-compatible HTTP. Two `init` functions
register providers for the two stages, reasoning and
structuring. OpenRouter registers in `openrouter.go`, with
one model per variable entry. The local tier registers in
`llamacpp.go`, with one host per variable entry.

The local tier configuration names a server, not an
endpoint. `LLAMACPP_REASONING_TIERS` and
`LLAMACPP_STRUCTURING_TIERS` hold comma-separated hosts.
Each host becomes one provider with an empty model. The
server chooses its loaded model. The caller cannot name
the model. The caller cannot point the same code at a
different OpenAI-compatible server without renaming the
variable in its head.

The base URL is server-specific too. `openAIClient`
appends `/api/v1` to the host. That path is the llama.cpp
path. The OpenAI standard path is `/v1`. OpenRouter
reaches the right URL only because its host already ends
at the domain root and `/api/v1` happens to follow. Any
other OpenAI-compatible server behind the standard path
receives requests at the wrong path.

The test stubs mirror the wrong path. They serve
`/api/v1/chat/completions`. The CI workflow exports the
tier variables. The backend startup test sets them.

## Hypothesis challenge

Hypothesis: the chat configuration must name an endpoint
and a model per stage, and the client must use the
standard OpenAI path.

Evidence for the hypothesis:

- The client already speaks the OpenAI wire format:
  chat completions, temperature, max tokens, JSON schema
  response format. Nothing in the request is
  llama.cpp-specific. Only the base path and the
  variable names tie it to one server.
- The OpenAI standard base path is `/v1`. A server that
  serves the standard path answers at
  `<endpoint>/v1/chat/completions`. The current client
  asks at `<endpoint>/api/v1/chat/completions` and
  fails there.
- OpenRouter already proves the split. Its models come
  from `OPENROUTER_REASONING_MODELS` and
  `OPENROUTER_STRUCTURING_MODELS`, one model per entry.
  The local tier has no equivalent: model is always
  empty, and the server decides.
- The embedding tier is separate. It keeps its own
  variables and its own file,
  `backend/llm/embedding/llamacpp.go`. This cycle does
  not touch it.

Evidence against the hypothesis, and risks:

- Four variables replace two. The operator sets endpoint
  and model per stage instead of one tier list per stage.
  The old tier list allowed several hosts in one
  variable. This cycle keeps one endpoint per stage:
  pools round-robin, not fallback, and the compose file
  already documents one host per stage.
- The base path change moves every request. A server
  that serves only `/api/v1` stops answering. The only
  such server in the setup is llama.cpp, and its
  OpenAI-compatible server also serves `/v1`.
- The provider label changes from `llama.cpp` to
  `openai`. Logs and error messages name the new label.
  Nothing routes on the label.

Alternatives considered:

- Keep `/api/v1` and keep the tier variables. Rejected:
  the path stays server-specific, and no other
  OpenAI-compatible server works without a code change.
- Keep the tier lists and add one model variable per
  stage. Rejected: a tier list with one model cannot
  express one model per host, and the variable still
  names a server.
- Keep `llamacpp.go` as a file and only rename the
  variables. Rejected: the file holds one `init` that
  registers a generic OpenAI provider. The `init`
  belongs with the type it registers, in `openai.go`.
- Keep the provider label `llama.cpp`. Rejected: the
  label names a server the configuration no longer
  names. The type is `OpenAI` and the wire format is
  OpenAI. The label is `openai`.
- Change the embedding tier in the same cycle. Rejected:
  embeddings use a different client and different
  variables. One cycle, one change.

Outcome: four variables, one endpoint and one model per
stage. Base URL is endpoint plus `/v1`. The `init`
moves to `openai.go`. `llamacpp.go` is deleted. The
provider label is `openai`. OpenRouter keeps its final
URL, `https://openrouter.ai/api/v1`.

## Requirements

- **FR-001**: The reasoning stage reads
  `OPENAI_REASONING_ENDPOINT` and
  `OPENAI_REASONING_MODEL`. The structuring stage reads
  `OPENAI_STRUCTURING_ENDPOINT` and
  `OPENAI_STRUCTURING_MODEL`. Each `*_ENDPOINT` is a
  host. Each `*_MODEL` is a model name.
- **FR-002**: An empty endpoint registers no provider
  for that stage, as an empty tier list does today.
  An empty model registers a provider with an empty
  model, as today.
- **FR-003**: The client base URL is endpoint plus
  `/v1`. A request goes to
  `<endpoint>/v1/chat/completions`.
- **FR-004**: OpenRouter keeps its final base URL,
  `https://openrouter.ai/api/v1`. Its call site passes
  a host that yields that URL under FR-003.
- **FR-005**: The provider `init` lives in
  `backend/llm/openai.go`, next to the `OpenAI` type.
  `backend/llm/llamacpp.go` no longer exists. The
  registered provider label is `openai`.
- **FR-006**: No reference to
  `LLAMACPP_REASONING_TIERS` or
  `LLAMACPP_STRUCTURING_TIERS` remains outside the
  embedding tier. Tests, CI stubs, CI workflow,
  comments, and docs use the new variables. The
  embedding tier keeps `LLAMACPP_EMBEDDING_TIERS`.
- **FR-007**: The test chat stubs serve
  `/v1/chat/completions`. The tests set the new
  endpoint and model variables.
- **FR-008**: Behavior is unchanged in all other
  respects. Pool selection, retries, extra body
  fields, and usage recording work as today.

## Acceptance scenarios

- **SC-001**: With `OPENAI_REASONING_ENDPOINT` set to
  the stub host and `OPENAI_REASONING_MODEL` set, a
  reasoning call reaches the stub at
  `/v1/chat/completions` and carries the configured
  model in the request.
- **SC-002**: With `OPENAI_STRUCTURING_ENDPOINT` set
  to the stub host and `OPENAI_STRUCTURING_MODEL` set,
  a structuring call reaches the stub at
  `/v1/chat/completions` and carries the configured
  model in the request.
- **SC-003**: With an endpoint empty, that stage
  registers no provider. Startup validation fails as
  today when a stage has no provider at all.
- **SC-004**: With a model empty, the provider keeps
  an empty model, as today.
- **SC-005**: OpenRouter requests still go to
  `https://openrouter.ai/api/v1`.
- **SC-006**: A search for `LLAMACPP_REASONING_TIERS`
  and `LLAMACPP_STRUCTURING_TIERS` finds no match
  outside `backend/llm/embedding/`.
- **SC-007**: The backend suite and the knowledge
  suite pass with the new variables. The CI workflow
  exports the new variables.
- **SC-008**: `backend/llm/llamacpp.go` does not exist.
  `backend/llm/embedding/llamacpp.go` is unchanged.

## Assumptions and open points

- **A-001**: One endpoint per stage. The compose file
  already documents one host per stage, and pools
  round-robin, not fallback. A multi-host stage needs
  a later cycle.
- **A-002**: The endpoint holds scheme and host only,
  no path suffix. The client appends `/v1`.
  OpenRouter is the exception: its call site passes
  `https://openrouter.ai/api`, and the client appends
  `/v1` to reach `/api/v1`.
- **A-003**: The stub model name in tests is `stub`.
  The stub ignores the model field. The name exists
  only to exercise the variable.
- **A-004**: The embedding tier is out of scope. Its
  variables, file, and path stay as they are.

## Out of scope

- Changes to the embedding tier.
- Multi-host stages.
- New providers or new stages.
- Changes to generation behavior, prompts, or models.
- Changes to the app.
