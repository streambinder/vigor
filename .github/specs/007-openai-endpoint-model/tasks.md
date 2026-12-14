# Cycle 007 tasks

- [x] T001 Docs: spec, plan, and tasks for cycle 007, in
      the style of cycle 006. Spec stays Draft until
      Davide ratifies it.
- [x] T002 Backend: `init` moves from
      `backend/llm/llamacpp.go` to `backend/llm/openai.go`.
      `llamacpp.go` deleted. Four variables replace the
      two tier lists. Base URL is endpoint plus `/v1`.
      OpenRouter keeps its final URL
      `https://openrouter.ai/api/v1`. Provider label is
      `openai`. Embedding tier untouched.
- [x] T003 Tests and CI: stubs serve
      `/v1/chat/completions`. Tests set the new endpoint
      and model variables. CI workflow exports the new
      variables. Compose comments name the new variables.
      No old tier reference remains outside embedding.
- [ ] T004 Ratification by Davide: the spec is Draft.
      Ratification closes this task.
- [ ] T005 CI green: full rollup verified, go-test and
      flutter-test `pass`, never `skipping`. Merge state
      checked before the PR is declared ready.

## Convergence notes

- Implementation ships in one commit: docs and code
  together. Every file appears in exactly one commit.
- T004 stays open: ratification belongs to Davide.
- T005 stays open until the CI rollup is verified green.
