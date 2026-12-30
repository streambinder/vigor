# Cycle 063 tasks

- [x] Verify the free cycle number on fresh master. Cycle
      063 is free; 061 and 062 are in flight elsewhere.
- [x] Reconstruct the actor transport and the backend
      single-query path from the code: surfaces, fallback,
      retries, semaphore, configuration and isolation.
- [x] Export the smallest backend provider surface and
      refactor the pool registration onto the constructor.
- [x] Delete the hand-rolled actor client; query the
      backend provider client with stateless corrections.
- [x] Rename the CLI flag value and the manifest actor
      name; update the lifecycle readme.
- [x] Regressions on synthetic fixtures: Responses
      primary single query, completions fallback,
      placeholder key, actor correction and fail-loud,
      transport errors, CLI default.
- [x] Local suites, coverage, branch CI green on exact
      head, pull request. Ratified by the owner on
      2026-12-30; merge on the ratification.
