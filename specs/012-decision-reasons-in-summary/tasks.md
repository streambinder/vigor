# Cycle 012 tasks

- [x] T001 Docs: spec status to Ratified (Davide 2026-12-12,
      "così com'è"), plan and tasks for cycle 012, in the
      style of cycles 007–011. The assumptions become
      decisions: A-001 (why set of the table), A-002 (woven
      into the 3-5 sentence description), A-003 (no
      probabilities or confidence in the description), A-004
      (same-state limit accepted), A-005 (derive chunk spill
      accepted), A-006 (exercise LLM rationale kept), A-007
      (`methodology_reason` leaves the strategy prompt),
      A-008 (one overall `targeting:why`), A-009 (fixed
      templates per (decision, factor) pair in the creative
      qtpl), A-010 (templates rendered in the description
      language through the copywriter), A-011 (no new storage
      field), A-012 (ProgramLoad gets no dedicated why-line),
      A-013 (RefineTraining out of v1).
- [x] T002 Why-questions in the decision nodes: derive
      (`methodology:why`, `type:why`), health
      (`recovery:why`, options only from reported metrics),
      constraints (one `pattern:<id>:why` per pattern in the
      same battery, consumed only for applied patterns),
      pick-type (`type:why`), targeting (one overall
      `targeting:why`). A node asks its why only when at
      least two factors are present in its state; skipped
      and code-made decisions ask none. Instructions and
      option builders live in the dm prompt qtpl files; the
      templates regenerate with qtc.
- [x] T003 Why-trail to the creative node:
      `pipeline.DecisionReason`, `buildWhyTrail` in
      `backend/llm/why_trail.go` reading the why-answers out
      of the trajectory steps, `runCreativeNode` and
      `NodeCreativeUser` gaining the trail. Strategy line
      reuses the derive `methodology:why` (or the code fact
      when preselected or strategy-chosen). WriteCopy,
      Structure, history, exercises and load contribute no
      trail line of their own, per the classification table.
- [x] T004 Creative prompt: "Why these choices" section in
      `NodeCreativeUser` with the fixed per-pair templates
      (`WhyReasonLine`) in the creative qtpl, weaving rule in
      `NodeCreativeSystem` (A-002, A-003, A-010). A-007:
      `methodology_reason` and the why-summary ask leave the
      strategy prompt. Templates regenerate with qtc.
- [x] T005 Tests: why tests per node (options only from
      state factors, skipped nodes ask none, chunk case on
      the derive battery), golden creative tests (full trail
      and partial trail, FR-012), builder tests
      (`why_trail_test.go`), coverage tests updated for the
      new template functions and the new `NodeCreativeUser`
      argument, existing node tests updated for the new
      questions.
- [x] T006 Verification: `gofumpt`, `go vet`,
      `golangci-lint` clean; `go test -race ./...`
      green in `backend` and `knowledge`; generated
      files committed (`go generate`); CI rollup fully
      verified (go-test `pass`, never `skipping` on a
      touched path). No app change ships in this cycle.
- [x] T007 PR: one signed commit, pushed with an
      explicit lease, PR opened with the ratified decisions
      (A-002/A-003/A-004/A-005/A-007/A-009/A-010/A-012/A-013)
      and any deviation from the ratified spec. No merge, no
      deploy: the merge stays Davide's.

## Convergence notes

- Implementation ships in one pull request, one commit.
  Every file appears in exactly one commit.
- Deviation from the ratified spec, designed and reported:
  FR-003 asks one `pattern:<id>:why` per pattern actually
  applied, but one `decide()` call cannot know the applied
  set before the answers return, and FR-009 forbids a
  second call. The why-questions ride the same battery for
  every pattern of the vocabulary (20 + 12 = 32, exactly
  the chunk cap) and the trail consumes only the applied
  ones.
- No stored-data migration: why-answers live in the
  trajectory DMStep payload, which already stores every
  question and answer; no new field, no schema change.
- Known pre-existing reds, out of scope for this cycle:
  `TestHealthSyncErrorAndLimitCoverage` and super-linter
  TRIVY on untouched dependencies; `go vet ./...` in
  `backend` fails on master too
  (`encoder/json_schema_test.go:39`): pre-existing,
  unrelated to this cycle.
