# Cycle 009: OpenAI token — one API key for the generic OpenAI tiers

Status: Draft, awaiting ratification by Davide.

## Context

Cycle 007 moved the `init` for the generic OpenAI tiers
to `backend/llm/openai.go`. The reasoning stage reads
`OPENAI_REASONING_ENDPOINT` and `OPENAI_REASONING_MODEL`.
The structuring stage reads `OPENAI_STRUCTURING_ENDPOINT`
and `OPENAI_STRUCTURING_MODEL`. Each stage builds its
client with `openAIClient`, which appends `/v1` to the
endpoint.

Both stages pass the same placeholder key, `"NO_KEY"`,
to `openAIClient`. The placeholder works against a local
server that asks for no key. It fails against any
OpenAI-compatible server that requires authentication.
The operator has no way to supply a key to these tiers
without a code change.

OpenRouter is separate. It reads `OPENROUTER_API_KEY` in
`backend/llm/openrouter.go` and passes that key to the
same `openAIClient`. The embedding tier is separate too.
It keeps its own variables and its own file,
`backend/llm/embedding/llamacpp.go`. This cycle touches
neither of them.

## Hypothesis challenge

Hypothesis: the generic OpenAI tiers need one optional
token variable, read once at startup and passed as the
API key to both stages.

Evidence for the hypothesis:

- The two stages share one client builder and one
  placeholder. One variable serves both stages with
  one line per call site.
- The client already sends the key as a bearer token.
  Nothing in the request path changes. Only the key
  value changes, from placeholder to token.
- OpenRouter proves the pattern. Its key comes from
  one environment variable and reaches the client
  unchanged. The generic tiers need the same shape,
  with their own variable.
- A server that asks for no key keeps working. An
  empty variable keeps the placeholder, so the local
  setup is unchanged.

Evidence against the hypothesis, and risks:

- A token is a secret. A log line that prints it
  leaks it. No log line in `openai.go` prints the key
  today, and this cycle adds none. The token value
  never appears in a log, in a debug line, or in an
  error message.
- One variable serves both stages. A setup with two
  different keys, one per stage, needs a later cycle.
  The compose file documents one host per stage, and
  both stages usually point at one server, so one key
  fits the setup.
- The variable name must not collide with an existing
  one. No `OPENAI_TOKEN` exists in the repository today.

Alternatives considered:

- One variable per stage, `OPENAI_REASONING_TOKEN`
  and `OPENAI_STRUCTURING_TOKEN`. Rejected: the two
  stages share one server in the documented setup.
  Two variables double the operator surface for a
  case the setup does not have.
- Reuse `OPENROUTER_API_KEY` for the generic tiers.
  Rejected: the key belongs to OpenRouter. Sending
  it to another server leaks it to the wrong party
  and breaks when the tiers point elsewhere.
- Read the token from a file instead of the
  environment. Rejected: every other LLM variable in
  the backend comes from the environment. One more
  file path breaks the pattern.
- Apply the token to the embedding tier as well.
  Rejected: embeddings use a different client and
  different variables. One cycle, one change.
- Keep `"NO_KEY"` and require a keyless server.
  Rejected: the tiers then cannot point at any
  authenticated OpenAI-compatible server.

Outcome: one variable, `OPENAI_TOKEN`, read once in
`openai.go` and passed to both tier clients. Empty
keeps `"NO_KEY"`. The token never appears in a log.

## Requirements

- **FR-001**: The generic OpenAI tiers read
  `OPENAI_TOKEN`. When the variable is set and not
  empty, both the reasoning client and the structuring
  client use its value as the API key.
- **FR-002**: When `OPENAI_TOKEN` is absent or empty,
  both tier clients keep `"NO_KEY"`, as today.
- **FR-003**: `OPENAI_TOKEN` never reaches the
  OpenRouter client, which keeps `OPENROUTER_API_KEY`.
  It never reaches the embedding tier.
- **FR-004**: No log line, debug line, or error
  message prints the token value, in whole or in
  part. A search for the variable name finds it only
  where the key is read and where tests set it.
- **FR-005**: The key resolution lives in one helper
  in `backend/llm/openai.go`, next to `openAIClient`.
  Both `init` call sites use the helper.
- **FR-006**: The compose file documents the variable
  next to the tier variables, as an optional commented
  line.

## Acceptance scenarios

- **SC-001**: With `OPENAI_TOKEN` set, a reasoning
  request to the stub carries `Authorization: Bearer
<token>`. A structuring request carries the same
  header.
- **SC-002**: With `OPENAI_TOKEN` absent, a request
  carries `Authorization: Bearer NO_KEY`, as today.
- **SC-003**: With `OPENAI_TOKEN` set to the empty
  string, a request carries `Authorization: Bearer
NO_KEY`.
- **SC-004**: With `OPENAI_TOKEN` set, an OpenRouter
  request still carries `OPENROUTER_API_KEY`, not the
  new token.
- **SC-005**: A search for the token value in test and
  server logs finds no match. A search for
  `OPENAI_TOKEN` finds only the read site, the
  compose comment, the spec, and the tests.
- **SC-006**: The backend suite passes with the new
  variable, run the same way CI runs it.

## Assumptions and open points

- **A-001**: One token for both stages. Two different
  keys, one per stage, need a later cycle.
- **A-002**: The token is a bearer token for an
  OpenAI-compatible server. The client sends it in
  the `Authorization` header, as it does today with
  the placeholder.
- **A-003**: The test token value is a fixed fake
  string. It never matches a real key.
- **A-004**: The embedding tier is out of scope. Its
  variables, file, and path stay as they are.

## Out of scope

- Changes to the embedding tier.
- Changes to the OpenRouter client or its key.
- One token per stage.
- Changes to generation behavior, prompts, or models.
- Changes to the app.
