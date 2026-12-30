# Cycle 063 plan

**Branch**: `feat/063-actor-provider-client` | **Date**: 2026-12-30

**Spec**: `.github/specs/063-actor-provider-client/spec.md`

**Status**: ratified with the spec on 2026-12-30.

## Summary

Delete the hand-rolled lifecycle actor client. Export the
smallest backend provider surface and query it directly:
one stateless single query per attempt, Responses primary,
completions fallback inherited.

## Technical context

- `backend/llm/openai.go` gains `ProviderConfig`,
  `NewOpenAIProvider`, `QueryOptions` and `(*OpenAI).Query`.
  `Query` wraps the existing single-query path with no
  conversation. The environment pool registration in
  `init()` refactors onto the constructor; the placeholder
  key for an empty token moves into the constructor, and
  the endpoint trailing slash is trimmed there.
- `lifecycle/actor/limen.go` is deleted.
  `lifecycle/actor/provider.go` carries the renamed
  configuration, the environment reader with unchanged
  variables and default model, and a `Provider` actor
  holding the backend client.
- `PlanWeek` builds the same system and user prompts as
  before. A correction rebuilds the user prompt from the
  original prompt, the invalid reply and the named schema
  error. Temperature 0.8, token cap 4000 and a 5 minute
  timeout are declared at the call site.
- The CLI flag default and value rename to `provider`.
  The manifest name becomes `provider:<model>`. The
  lifecycle readme records the flag and the isolation
  rule.

## Design

The exported surface is deliberately narrower than the
internal one: no conversation, no schema, no effort, no
top-p. The actor needs none of them, and every exported
knob is a surface to keep stable. Isolation stays where
it always was, in the endpoint, model and token
configuration; the constructor registers nothing in the
reasoning pool.

## Verification

- Backend fixture tests: a provider outside the pool
  answers one `store:false` Responses query with no
  conversation and the declared sampling values on the
  wire; a Responses error degrades to completions; an
  empty token sends the placeholder key.
- Actor fixture tests over a Responses-shaped fake
  transport: success, stateless correction carrying the
  original prompt, invalid reply and named error, fail
  loud after two corrections, transport errors on both
  surfaces.
- CLI tests renamed, with the default flag value pinned
  by the unconfigured-actor test.
- Local backend and lifecycle suites, coverage gate,
  formatter and linters. Branch CI green on the exact
  head before the pull request opens. One signed commit.
  Ratified 2026-12-30; merge on the ratification.

## Risks

- Explicit temperature and token cap change actor output
  distribution against the old provider defaults. The
  values are declared in the spec and ratified.
- Retries plus the fallback lengthen the worst case of
  one attempt against the old single request. The timeout
  bounds each surface attempt.
- The shared inference semaphore can queue actor queries
  behind generation queries in the same process. That is
  the backend concurrency bound applying as designed.
