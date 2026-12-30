# Tasks: cycle 058

- [x] Verify the free cycle number on fresh master and
      open pull requests. 058 is free.
- [x] Read the upstream Responses specification and
      source. Record the verified mapping in the spec.
- [x] Bump the OpenAI SDK to the latest major. Fix the
      import sites. Confirm the used surface compiles.
- [x] Add the conversation holder and the provider
      capability. Open at generation entry, delete at end.
- [x] Route queries: bound Responses, `store: false`
      single query, completions fallback with broken mark.
- [x] Thread the holder and identifier explicitly
      through requests, nodes, judge, and decision calls.
- [x] Add the decision capability interface. Keep
      current decision behavior unchanged.
- [x] Replace the serial mutex with the global
      semaphore. Validate the concurrency value at startup.
- [x] Add fake-server tests for create, turns, delete,
      fallback, broken mark, single query, empty model,
      semaphore peaks, invalid values, and the decision
      capability gate.
- [x] Run the local suite with the race detector and
      the coverage gate. Run the canonical formatter.
- [ ] Push the branch. Wait for branch CI green on the
      exact head. Then open the pull request.
