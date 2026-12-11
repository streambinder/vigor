# Cycle 008: Inference strategy — serial or parallel LLM requests

Status: Draft. It waits for ratification by Davide.

## Context

Workout generation runs several LLM nodes in parallel.
Layer 0 fans out on three goroutines: health, history,
constraints. Layer 1 fans out on two: strategy, muscle
targeting. Each node calls `getLLM(stage, "").query(...)`.
Every node reaches the same upstream through `OpenAI.query`
in `backend/llm/openai.go`.

Parallel calls are the current behavior. They are fast when
the upstream serves concurrent requests well. They are
harmful when it does not. A local llama.cpp tier, or a small
upstream with one worker, queues or fails under concurrent
load. A rate-limited upstream returns errors that abort a
generation. The user has no switch to trade latency for
reliability.

The DAG structure is not the problem. The fan-out in
goroutines stays. Only the requests need a switch: run them
one at a time when the deployment asks for it.

## Hypothesis challenge

Hypothesis: workout generation needs an inference strategy
switch, separate from provider choice, that serializes LLM
requests on demand.

Evidence for the hypothesis:

- The DAG already fans out in goroutines. The concurrency
  is structural, not per-node. No node can serialize
  itself: two nodes in flight stay concurrent.
- All providers behind the `LLM` interface are `*OpenAI`.
  OpenRouter, the OpenAI tiers, and the llama.cpp tiers
  all run through `OpenAI.query`. One lock in that method
  covers every provider.
- The embedding worker pool is a separate path, in
  `llm/embedding/provider.go`. It needs no change. The
  switch covers inference queries only.
- A process-wide switch needs no per-request plumbing.
  The strategy is read once at startup. The nodes keep
  their current call shape.

Evidence against the hypothesis, and risks:

- Serial mode is slower. Five nodes run one after another
  instead of overlapping. The default must preserve
  current behavior.
- A global lock is a blunt tool. A slow node blocks every
  other node behind it. The switch is opt-in, so the cost
  falls only on deployments that ask for it.
- A wrong value must not silently fall back to parallel.
  Silent fallback hides a misconfiguration. The startup
  must fail fast on an unknown value.

Alternatives considered:

- Serialize in the DAG, with a semaphore per layer.
  Rejected: the fan-out spans two layers, and a new layer
  would need its own semaphore. One lock at the query
  boundary covers every present and future node.
- Serialize per provider, with one mutex per `*OpenAI`
  instance. Rejected: the bottleneck is the upstream,
  not the instance. Two instances can still hit the same
  upstream at once.
- Add a request queue with a worker pool. Rejected: a
  queue is a new subsystem for a two-value switch. A
  mutex gives the same serialization with no new state.
- Read the variable on every query. Rejected: the value
  must not change under a running process. One read at
  startup keeps the behavior stable for the process life.
- Make the value case-insensitive. Rejected: no existing
  environment parsing in the repository normalizes case. The
  values are exact, as the other variables are exact.

Outcome: build the switch as one environment variable,
`VIGOR_INFERENCE_STRATEGY`, with values `parallel` and
`serial`. `parallel` is the default and preserves current
behavior. `serial` serializes all inference queries with
one global mutex around `OpenAI.query`. An unknown value
fails startup with a clear error.

## Requirements

- **FR-001**: The backend reads `VIGOR_INFERENCE_STRATEGY`
  once at startup. Values: `parallel`, `serial`. Empty
  means `parallel`. The match is exact and case-sensitive.
  An unknown value fails startup with a clear error that
  names the variable and the two allowed values.
- **FR-002**: With `serial`, all inference queries run one
  at a time. A global mutex guards `OpenAI.query`. The
  lock covers every provider behind the `LLM` interface:
  OpenRouter, the OpenAI tiers, and the llama.cpp tiers.
  The DAG structure is unchanged. The goroutines still
  fan out. The queries queue on the mutex.
- **FR-003**: With `parallel`, the behavior is exactly the
  current behavior. No extra serialization applies.
- **FR-004**: The strategy is read once, at startup. It
  is not read again per query. A running process keeps
  the strategy it started with.
- **FR-005**: The embedding worker pool is out of scope.
  `llm/embedding/provider.go` is unchanged. Embedding
  requests are not serialized by this switch.
- **FR-006**: Startup validation follows `ValidateProviders`.
  A `ValidateInferenceStrategy` function checks the
  variable. `main` calls it next to `ValidateProviders`,
  and fails fast on error.

## Acceptance scenarios

- **SC-001**: With the variable unset, generation behaves
  exactly as today. Concurrent nodes overlap.
- **SC-002**: With `VIGOR_INFERENCE_STRATEGY=parallel`,
  generation behaves exactly as today.
- **SC-003**: With `VIGOR_INFERENCE_STRATEGY=serial`, two
  concurrent queries never overlap. The second starts
  only after the first returns.
- **SC-004**: With `VIGOR_INFERENCE_STRATEGY=serial`, a
  full generation still completes. The nodes run in
  sequence. The output is a valid workout.
- **SC-005**: With an unknown value, the process exits at
  startup with an error that names the variable and the
  allowed values. It serves no request.
- **SC-006**: With `VIGOR_INFERENCE_STRATEGY=Serial`, the
  process exits at startup. The match is exact.
- **SC-007**: With `VIGOR_INFERENCE_STRATEGY=serial`,
  embedding requests are unaffected. The embedding pool
  keeps its own concurrency.

## Assumptions and open points

- **A-001**: The switch is process-wide. One backend
  process has one strategy. A deployment that needs both
  modes runs two processes.
- **A-002**: Serial mode trades latency for reliability.
  No latency target is set in this cycle. The gain is
  fewer upstream failures on weak upstreams, not speed.
- **A-003**: The mutex guards the whole `query` call,
  including the HTTP round trip. A slow upstream holds
  the lock for the whole call. That is the point of the
  switch.
- **A-004**: No per-provider or per-stage switch exists
  in this cycle. One value covers all inference queries.

## Out of scope

- Changes to the DAG structure. The fan-out stays.
- Changes to the embedding worker pool.
- A per-provider or per-stage strategy.
- A runtime switch. The value is fixed at startup.
- Changes to retry, timeout, or rate-limit handling.
