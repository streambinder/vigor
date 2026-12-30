# Cycle 058: Responses conversation per generation

**Feature Branch**: `feat/058-responses-concurrency`

**Created**: 2026-12-30

**Status**: draft. The owner must ratify this spec.
Implementation ships in the same pull request for review.
Merge waits for ratification.

**Input**: owner direction, 2026-12-30. The reasoning
provider uses the Responses API as the primary surface.
One server-issued conversation serves one generation.
Chat completions is the fallback, without reuse.
Global inference concurrency is four.

## Investigation outcome (hypothesis-first)

The problem hypothesis: each generation pays one
volatile session creation per LLM node, and serial
inference caps throughput below the upstream capacity.

Evidence from the code and the upstream contract:

- Every LLM node sends one chat completions request.
  The upstream shim starts one volatile session per
  request. A generation runs up to four LLM nodes, and
  retries repeat them.
- The upstream Responses surface is live. A conversation
  identifier maps to one live session. Bound turns reuse
  that session. Concurrent turns on one conversation
  serialize on the server. The cap is 32 live
  conversations per token. The idle time to live is one
  hour.
- The generation DAG never runs two LLM queries at the
  same time for one job. The parallel layers run decision
  model nodes. One conversation per generation is safe.
  No pool is necessary.
- A client-invented conversation identifier does not
  work. The upstream answers an unknown identifier with
  a named 404. The server must issue the identifier.
- The current SDK has no Conversations service and no
  conversation field on the response request. The latest
  SDK major has both. The upgrade is a module path change
  plus import changes. The used call sites compile
  unchanged.

Alternatives considered:

- Lazy conversation creation inside the first query,
  carried by context. Rejected by the owner: ownership
  stays explicit at the generation entry.
- A conversation pool. Rejected: one job runs one LLM
  query at a time, and a pooled transcript mixes jobs.
- `previous_response_id` chaining without a conversation
  object. Rejected: the generation needs an explicit
  close handle and one identifier to pass to providers.

## Verified upstream mapping

The upstream shim behavior, read from its specification
and source, fixes the mapping:

- `instructions` applies per request. The shim renders
  it as a developer section on every turn. It is not
  inherited. The node system prompt therefore rides
  `instructions` on every turn.
- `input` as a string renders as one user section.
  The node user prompt rides `input`.
- `store: false` runs one volatile session per request.
  It rejects a conversation binding with a named 400.
  A bound turn omits `store`.
- An empty `model` string is a named 400 on the
  Responses and Conversations surfaces. An omitted
  `model` resolves to the single model of the token.
  The client omits the field when no model is set.
  Chat completions already resolves an omitted model
  the same way.
- The conversation create body accepts an optional
  `model` extra field and binds that model. A bound
  turn naming another model is a named 400.
- The shim ignores `text.format`, `reasoning.effort`,
  `temperature`, `top_p`, and `max_output_tokens`. It
  never reads them. The client still sends the mapped
  values, so a stricter endpoint enforces them. Schema
  adherence stays a prompt property, as today.
- `usage` reports zero token counts on Responses. Chat
  completions reports zero counts and a zero `cost`.
  The step records the reported values as they arrive.
  An absent `cost` is zero, as today.

## Requirements

- FR-001: The generation entry opens one conversation
  per generation, before the attempt loop. Retries of
  the same generation reuse it. The entry deletes it at
  generation end, also on error and on cancellation.
- FR-002: The conversation identifier comes from
  `POST /v1/conversations`. The client never invents
  one. The identifier travels explicitly: in the
  generation request, in node parameters, and in the
  query options. No context value carries it.
- FR-003: An open failure does not fail the generation.
  The generation continues on chat completions without
  reuse. No new open attempt happens in the job. A
  warning log names the cause. The log never carries a
  token.
- FR-004: A bound turn sends `POST /v1/responses` with
  the conversation identifier, `instructions`, `input`,
  and the mapped sampling, effort, schema, and token
  cap fields.
- FR-005: Any Responses turn error degrades the same
  query to chat completions without reuse. The
  conversation is marked broken for the job. Later
  queries of the job go straight to chat completions.
  A warning log names the cause.
- FR-006: A single query outside a generation (refine,
  element extraction) sends Responses with
  `store: false` and no conversation. Its error
  degrades the same way, without a broken mark.
- FR-007: A provider without conversation support
  ignores the identifier and uses chat completions, as
  today. Support is a provider capability. No provider
  name appears outside the provider itself.
- FR-008: The decision model receives the identifier
  only when its provider declares conversation support
  through an explicit capability interface. No current
  decision provider declares it. Decision behavior is
  unchanged. No decision call serializes on the LLM
  session.
- FR-009: A global semaphore bounds inference queries.
  `VIGOR_INFERENCE_CONCURRENCY` sets the capacity. The
  default in parallel strategy is four. The serial
  strategy keeps capacity one. An invalid value (not a
  number, zero, negative) fails startup.
- FR-010: Recorded latency includes semaphore wait,
  as it included serial lock wait before.
- FR-011: The SDK moves to the latest major. The
  breaking change is the module path. The Conversations
  service and the conversation field come from it.

## Success criteria

- SC-001: A fake-server test shows one create, several
  bound turns with the same identifier, and one delete
  per generation, retries included.
- SC-002: Open failure and turn failure tests show
  chat completions fallback and no second Responses
  attempt in the job.
- SC-003: A single-query test shows `store: false` and
  no conversation field.
- SC-004: Semaphore tests show peak four in parallel
  strategy and peak one in serial strategy. Invalid
  concurrency values fail validation.
- SC-005: A decision test shows the identifier reaches
  only a provider that declares the capability.
- SC-006: The full local suite and branch CI pass.
  Package coverage stays at or above 90 percent.

## Open decisions for ratification

- Q-001: Each bound turn repeats the node system
  prompt in the session transcript. The transcript
  grows by one system prompt per node and per retry.
  The upstream session compacts itself, and the idle
  expiry bounds exposure. Accept, or send the system
  prompt only on the first turn of each node kind?
- Q-002: A turn timeout falls back with a fresh query
  timeout. The worst case waits two timeouts for one
  node. Accept, or share one deadline across both
  attempts?
- Q-003: Usage counts stay zero on the Responses path,
  because the upstream reports zero. Cost reporting
  per node stays as it is today. Accept?
