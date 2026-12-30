# Implementation Plan: Responses conversation

**Branch**: `feat/058-responses-concurrency` | **Date**: 2026-12-30

**Spec**: `.github/specs/058-responses-conversation/spec.md`

**Status**: draft, for owner ratification with the spec.

## Summary

The generation service opens one server-issued
conversation per generation and deletes it at the end.
The identifier travels explicitly through the generation
request and the node parameters into the query options.
The reasoning provider sends bound Responses turns as
the primary path. Any Responses error marks the
conversation broken and degrades the query, and the
rest of the job, to chat completions. Single queries
send `store: false`. A global semaphore replaces the
serial mutex: capacity four by default, one in serial
strategy. The decision model sees the identifier only
through a capability interface no current provider
implements. The OpenAI SDK moves to the latest major
for the Conversations service.

## Technical context

**Language**: Go, the backend module toolchain.

**Dependencies**: the OpenAI SDK latest major replaces
the current major. The module path gains the major
suffix. Import sites are the reasoning provider, the
embedding provider, and their tests. No other call site
changes: the used surface compiles unchanged.

**Testing**: unit tests beside the code with a fake HTTP
server. No paid endpoint. Package coverage gate holds.

## Design

### Conversation holder

`backend/llm/conversation.go` holds the generation
conversation: identifier, owning provider, broken and
closed flags behind a mutex. `OpenGenerationConversation`
picks a pool provider that declares conversation
support and creates the conversation. No supporting
provider returns nil: queries keep the single-query
path, and a provider without support uses completions.
An open error returns a broken holder, so the job
degrades to completions with no second attempt.
`Close` deletes once, with a detached context, so
cancellation still closes. A nil holder closes as a
no-op.

The provider capability is an interface in the same
package: support declaration, open, close. The OpenAI
provider implements it. The router-backed variant
declares no support inside the provider itself.

### Query routing

`queryOpts` gains the conversation holder. The query
acquires the semaphore first, so latency includes the
wait. Routing:

- Provider without support: chat completions.
- Broken holder: chat completions.
- Holder owned by another provider instance: Responses
  with `store: false`. The foreign identifier never
  reaches the wire, and the holder stays usable.
- Holder owned by this provider: bound Responses turn.
- No holder: Responses with `store: false`.

A Responses error logs a warning, marks the holder
broken when one is bound, and runs the same query on
chat completions with a fresh timeout. Parent
cancellation skips the fallback: the job is ending.
An empty output and a non-completed status count as
errors, so the fallback covers them.

### Field mapping

- System prompt to `instructions`, every turn.
- User prompt to `input` as a string.
- Schema to `text.format` as a strict JSON schema.
- Effort to `reasoning.effort`.
- Temperature, top-p, and the token cap to
  `temperature`, `top_p`, and `max_output_tokens`.
- Model only when set. An empty model omits the field
  on create, on the turn, and on completions, so a
  single-model token resolves upstream.
- Usage input, cached, output, and reasoning counts
  map onto the step usage. The `cost` extra field maps
  as on completions. Absent cost is zero.

### Threading

The training and flow generation requests gain the
conversation holder. The service opens it before the
attempt loop, defers the close, and sets it on the
request, so retries reuse it. DAG node functions take
the holder, or the identifier for decision nodes, as
an explicit parameter. The judge input gains the
identifier. Refine and element extraction pass no
holder and keep the single-query path.

### Decision model capability

`backend/dm` gains a `ConversationClient` interface:
the base client plus a decide-in-conversation method.
No implementation exists. `decide` takes the
identifier explicitly and uses the capability only
when the provider declares it and the identifier is
non-empty. Every other call is byte-identical to
today.

### Concurrency

`ValidateInferenceStrategy` also reads
`VIGOR_INFERENCE_CONCURRENCY`. It validates the value
in both strategies and fails fast on a bad value.
Serial capacity is one. Parallel capacity is the
configured value, default four. Validation rebuilds
the semaphore channel. The query waits on the channel
or on parent cancellation.

## Verification

- Fake server: one create, bound turns, one delete.
- Open failure: completions fallback, no retry.
- Turn failure: fallback, broken mark, next query
  straight to completions.
- Single query: `store: false`, no conversation.
- Empty model: the field is absent on the wire.
- Semaphore peak four and peak one. Invalid values.
- Decision capability gate, both ways.
- Full backend suite, race detector, coverage gate,
  canonical formatter, branch CI before the pull
  request opens.

## Risks

- Transcript growth from repeated system prompts.
  Bounded by session compaction and idle expiry.
  Recorded as Q-001 in the spec.
- A mixed provider pool can bind the conversation to
  one instance while another instance serves a node.
  That node uses the single-query path. The holder
  stays usable for its owner.
- Fallback after a timeout waits a second timeout.
  Recorded as Q-002 in the spec.
