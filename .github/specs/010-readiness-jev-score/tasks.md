# Cycle 010 tasks

- [x] T001 Gate: extend the harness to 24 scenarios
      and run the three Jev candidates (C1 5-level,
      C2 7-level, C3 7-level with the softened single-
      signal instruction) against the LLM arm, 2 runs
      each. Record the gate numbers in `benchmark.md`
      and the winning combination in the spec (A-001,
      A-002, FR-002). If no combination passes, stop
      here: no implementation, no implementation PR.
      GATE FAILED 2026-12-12: best C1 compress, mean
      9.9, agreement 17/24. No implementation started
      then. The disagreement is structural, not
      calibration: see `benchmark.md` for the gate run.
      Post-gate tuning 2026-12-12 (144 calls): V3 on
      the 5-level rubric with the lift mapping wins,
      mean 6.9, agreement 19/24. Davide decided to
      proceed despite the failed gate: see decision
      0006 and the spec (A-001, A-002 decided).
- [x] T002 Backend: `GenReadiness` asks Jev one
      `KindScore` question through `decide()` with the
      V3 rubric and instructions, 30 s timeout. The
      raw score maps to 0–100 with the lift mapping.
      The backend returns the score only: level and
      summary leave the response, with the metric
      states kept as data (A-006, Davide 2026-12-12).
      The reasoning-LLM call leaves the readiness
      path. The daily cache, coalescing, morning
      alignment, and 404 are unchanged. A failed Jev
      call fails the probe as a failed LLM call does
      today. The probe step is a decision-model step
      (`model.ModelStep`); the service seam and its
      two test stubs follow the new return type, with
      unchanged behaviour.
- [x] T003 Prompt: `prompt.ReadinessSystem` is
      removed (used nowhere else) and the template
      file is regenerated. `prompt.ReadinessUser`
      stays: it renders the state for the Jev question.
      The readiness instructions and rubric move to
      `gen_readiness_instructions.qtpl` (Davide
      2026-12-12); on his further order the same day
      the refine prompts and every Jev question,
      rubric and option of the generation pipeline
      move to qtpl too (A-007), byte-identical.
- [x] T004 Tests: `backend/llm/readiness_test.go`
      covers the mapping and the error paths, through
      the fake decision client. `TestGenReadiness` in
      `backend/llm/coverage_test.go` moves to the new
      shape. Service tests unchanged in behaviour:
      only the two stub signatures follow the seam.
      App tests cover the level mapping and the
      template in both languages (T007).
- [x] T005 Verification: `gofumpt -l` clean, backend
      suite green, `flutter analyze` and `flutter test`
      green, CI rollup fully verified (go-test and
      flutter-test `pass`, never `skipping` on a
      touched path), merge state checked.
- [ ] T006 Ratification by Davide: the spec is Draft.
      Ratification closes this task. A-001 and A-002
      are decided by Davide (decision 2026-12-12,
      recorded in the spec and in decision 0006);
      ratification of the spec itself stays open.
- [x] T007 App (Davide 2026-12-12): the level mapping
      and the summary template move to the app. The
      app maps the score to its level in code, same
      thresholds (green ≥ 67, yellow ≥ 34, red
      below), and renders the summary from the app
      i18n files (Italian and English, English
      fallback), driven by the level and the worst
      metric statuses. The Dart model regenerates
      from the backend model with the repository
      codegen; the localizations regenerate with
      `flutter gen-l10n`. New tests in
      `app/test/readiness_summary_test.dart` cover
      the mapping and the template in both languages;
      `service_locator_readiness_test.dart` follows
      the new contract.

## Convergence notes

- The gate (T001) failed 2026-12-12. Davide decided
  the same day to proceed anyway, with the Jev prompt
  adjusted to compensate for Jev's severity. T002–T005
  are unblocked by that decision, not by the gate.
- Implementation ships in one pull request, one commit
  per plan phase. Every file appears in exactly one
  commit.
- T006 stays open: ratification belongs to Davide.
- Known pre-existing reds, out of scope for this
  cycle: `TestHealthSyncErrorAndLimitCoverage` and
  super-linter TRIVY on untouched dependencies.
