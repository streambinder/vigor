# Cycle 063: lifecycle actor on the backend provider client

**Feature Branch**: `feat/063-actor-provider-client`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, defaults
accepted as recorded under Decisions. The actor transport
surface changes: Responses becomes primary, with the
backend chat completions fallback.

**Input**: the lifecycle actor hand-rolls its own chat
completions client. The backend provider client already
serves the same upstream with Responses primary, a
completions fallback, pinned retries and a shared inference
semaphore. Two clients for one provider surface drift: the
actor never gained the Responses surface, the retry policy
or the usage and latency accounting. The harness rule is
that the lifecycle consumes the backend as-is, never a
second copy.

## Investigation outcome (hypothesis-first)

- The backend client is one type with unexported fields and
  no exported constructor. Its single-query path already
  does what the actor needs: Responses with `store:false`
  outside a generation, any Responses error degrading the
  same query to chat completions, retries pinned, the
  global inference semaphore applied.
- The lifecycle module already replaces the backend module
  and imports backend packages, so the actor importing the
  provider client drags nothing new.
- The actor isolation never came from its client code. It
  comes from configuration: a dedicated endpoint, the
  dedicated volatile actor model and a dedicated token.
  The hand-rolled client only restated the wire format.
- The one behaviour the hand-rolled client owns is the
  correction loop: invalid output gets at most two
  correction attempts as chat turns, then fails loud. Chat
  turns assume conversation state the single-query surface
  deliberately has none of, and a query that degrades to
  completions mid-loop would lose it anyway. Stateless
  corrections carry the state in the prompt instead.
- The hand-rolled client sent no temperature, no token cap
  and no per-surface timeout beyond one HTTP client
  timeout. The provider defaults decided sampling. The
  backend client always sends explicit values, so the
  actor must declare its own.

## Requirements

- FR-001: the backend exports the smallest provider
  surface: a configuration type, a constructor outside the
  reasoning pool, and one single-query method with explicit
  temperature, token cap and timeout. No conversation
  surface is exported. The pool registration uses the same
  constructor.
- FR-002: an empty token keeps the placeholder key
  semantics. An empty model keeps the omit-the-field
  semantics. A trailing slash on the endpoint is accepted,
  as the actor client accepted it.
- FR-003: the lifecycle actor deletes its hand-rolled
  client and queries the backend provider client directly.
  One stateless single query per attempt: no conversation,
  no memory, no tools.
- FR-004: actor configuration is unchanged:
  `LIFECYCLE_ACTOR_ENDPOINT`, `LIFECYCLE_ACTOR_MODEL` with
  the same dedicated volatile default model, and
  `LIFECYCLE_ACTOR_TOKEN`. Missing variables fail loud by
  name, as before.
- FR-005: invalid output gets at most two correction
  attempts, then fails loud. Each correction prompt carries
  the original prompt, the invalid reply and the named
  schema error, so it is robust across the Responses
  surface and the completions fallback.
- FR-006: sampling is explicit and declared here:
  temperature 0.8, token cap 4000, timeout 5 minutes per
  surface attempt. Before this cycle the provider defaults
  decided temperature and token cap, and one HTTP timeout
  of 5 minutes bounded each request with no retries. Now
  the pinned SDK retries apply per surface, and a query
  that degrades runs a second surface attempt.
- FR-007: the CLI flag value renames from `limen` to
  `provider`; `stub` stays. The manifest actor name
  renames from `limen:<model>` to `provider:<model>`. The
  readme records the new flag value and where the actor
  isolation lives.
- FR-008: no knowledge change, no domain or language
  hardcoding, no deterministic fallback beyond the backend
  surface fallback the generation already uses. The actor
  prompt and schema do not change.

## Rejected alternatives

- Exporting the generation conversation to the actor.
  The actor must stay volatile and stateless; a
  conversation is exactly the state its isolation exists
  to avoid.
- Keeping the hand-rolled client and teaching it
  Responses. That grows the second copy the harness rule
  forbids.
- Keeping the `limen` flag value and manifest name as
  aliases. One term for one concept: the actor is a
  provider client now, and the model name in the manifest
  still identifies the dedicated actor model.

## Success criteria

- The actor plans a week over a fake Responses transport,
  corrects invalid output statelessly, and fails loud
  after two corrections.
- A provider built outside the pool answers a single
  `store:false` query with no conversation, and a
  Responses error degrades it to chat completions.
- No hand-rolled chat client remains in the lifecycle.
  The only actor-model reference left is the default model
  configuration and the readme example.
- Unit coverage stays at or above the 90 percent gate in
  the touched packages. Fixtures are synthetic. No pilot
  run, no paid spend.

## Decisions ratified 2026-12-30

- Explicit sampling: temperature 0.8 and token cap 4000,
  where provider defaults decided before.
- The `-actor` value renames to `provider` with no alias.
  The flag and manifest rename breaks any recorded
  invocation using `-actor limen` and any comparison
  keyed on `limen:<model>` in past manifests. Past
  manifests keep their recorded name; nothing rewrites
  them.
- The actor sits inside the backend global inference
  semaphore, shared with generation queries in the same
  process. That bounds total upstream concurrency during
  a run, which the hand-rolled client did not.

## Out of scope

- The actor prompt, intention schema and correction count.
- The dedicated actor model provisioning and its
  volatility guarantees, which stay configuration.
- Any lifecycle run. This cycle ships code and tests only.
