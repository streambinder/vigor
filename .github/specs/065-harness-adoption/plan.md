# Cycle 065 plan

**Branch**: `feat/065-harness-adoption` | **Date**: 2026-12-30

**Spec**: `.github/specs/065-harness-adoption/spec.md`

**Status**: draft with the spec, awaiting owner ratification.
Merge waits for the grid and lifecycle gate in the spec.

## Summary

Replace the strategy, selection, load, and creative LLM nodes
of standard training generation with one tool loop on the
production model. Everything around the loop stays: derive,
decision-model precompute, element resolution, feedback,
reservation, deterministic repairs, gate, judge, trajectory.
Explicit programs keep the DAG. Plan and flow do not change.

## Technical context

- **Seam.** `GenTrainingDAG` gains an internal driver. The DAG
  driver runs the four LLM nodes as today. The harness driver
  runs targeting alone at layer 1, then the loop, and injects
  the committed draft at the strategy, selection, load, and
  creative sites. Downstream deterministic code reads the same
  typed results either way. No duplicated orchestration.
- **Entry.** The service selects the harness for standard
  training and the DAG for an explicit program. The grid and
  lifecycle runners call the same entry, so the gate measures
  the production path.
- **Transport.** The provider client gains function tools:
  Responses primary with flat tool definitions and
  function-call outputs bound to the generation conversation,
  completions fallback with nested tool definitions and tool
  messages, full history rebuilt on fallback. A tool session
  records every exchange, so a mid-loop surface change loses
  nothing. No provider-specific name or default.
- **Loop.** At most 12 model turns, 240 s loop timeout, 90 s
  per turn, temperature 0.3, declared token cap. A text turn
  is never a commit: at most 2 continuations inside the cap,
  then the attempt fails loud. The system prompt states the
  tool contract without asking for strategy text first, the
  measured premature-termination shape.
- **Tools.** `search_exercises`, `price_load`, `validate`,
  `commit`, generic over knowledge data, enforcement
  tool-side. Validate runs the deterministic gate on the
  scaled draft and returns violations and metrics. Commit
  requires the last validation at zero violations.
- **Prompt.** One dedicated qtpl template renders system and
  user context: request, decision-model precompute with
  why-trail, methodology work rules from knowledge, facts,
  retry feedback. No prompt strings in code.
- **Steps and progress.** A harness loop step carries the
  tool trace. Strategy, selection, load, and copy steps carry
  the committed draft parts. Progress emits the loop step;
  the app maps it to a localized label. Judge context, load
  targets, scorer, and why-trail keep reading recorded steps.
- **Loop-back.** Gate or judge rejection retries the harness
  attempt with findings as feedback and precompute reused.
  Restart-node ranking stays on the DAG path only.

## Verification

- Fixture unit tests beside the code: tool enforcement,
  commit refusal, loop commit, text continuation and its cap,
  turn cap, transport on both surfaces, step and trace
  recording, explicit-program path unchanged. Coverage gate
  at 90% on touched surfaces.
- Integration tests armed for the loop behind the integration
  tag, scripted model, no paid call in CI.
- Local smoke on the production model through the existing
  transient-token path before the gate, decision-model spend
  counted against the remaining experiment budget. No
  knowledge re-embed; prebuilt catalog only.
- Gate: full grid chunked with occupation declared, then the
  identical lifecycle pilot. Criteria and incomplete-gate
  rule are in the spec. Branch CI green on the exact head
  before the pull request opens. One signed commit.

## Risks

- Latency roughly doubles. The loop timeout and the
  background budget bound it; the gate reports p50 and p90
  against the DAG baseline instead of hiding them.
- The adoption is conditional on a strong production model
  (decision 0015). A weaker model collapses the loop, as the
  lite arm measured.
- The grid occupies the serial production model for hours.
  Chunking and yielding to real generations are part of the
  gate plan, not an afterthought.
- Tool transport is new provider-client surface. Fixture
  tests pin both surfaces; a surface failure degrades the
  same loop to completions with history rebuilt, never to a
  silent DAG fallback.
