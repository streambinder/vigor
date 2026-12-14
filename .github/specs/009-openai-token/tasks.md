# Cycle 009 tasks

- [x] T001 Docs: spec, plan, and tasks for cycle 009, in
      the style of cycle 007. Spec stays Draft until
      Davide ratifies it.
- [x] T002 Backend: `openAIAPIKey` helper in
      `backend/llm/openai.go` reads `OPENAI_TOKEN`,
      returns `"NO_KEY"` when absent or empty. Both
      `init` call sites use the helper. OpenRouter and
      embedding untouched. Compose file documents the
      variable as an optional commented line. No log
      line prints the token.
- [x] T003 Tests: `backend/llm/openai_test.go` checks
      the helper with `t.Setenv` (set, empty, unset)
      and checks the `Authorization` header on the wire
      against a local test server, for the token and
      for the `"NO_KEY"` fallback.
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
- Known pre-existing reds, out of scope for this
  cycle: `TestHealthSyncErrorAndLimitCoverage` and
  super-linter TRIVY on untouched dependencies.
