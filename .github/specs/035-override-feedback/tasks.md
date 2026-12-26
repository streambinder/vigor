# Cycle 035 tasks: override and feedback semantics

Status: owner decisions of 2026-12-26, implementation complete.

- [x] T001 Investigation: proposal immutable, actuals as
      deviation JSONB, history folds actuals and reads the
      rating against the performed dose, double penalty
      traced to the avoid, replace, and decrease folds
- [x] T002 Semantics reformulated under the absolute
      principle: statement in methodology knowledge records,
      extraction-only gate over proposed dose, actual dose,
      and rating ID, facts surface rejected as evidence-only
- [x] T003 App draft type, device persistence, workout view
      edit, revert one, revert all, visual distinction
- [x] T004 Feedback prefill from the draft, rating anchor
      text and proposed dose on the rating row, ten locales
- [x] T005 Backend extraction: proposed and actual doses in
      signals, mitigated rating recalibration, unmitigated
      behavior unchanged, history and progression rendering
- [x] T006 Methodology knowledge descriptions carry the
      feedback semantics sentence
- [x] T007 Regression tests: draft, revert, prefill, rating
      row, locales, backend signals, history rendering
- [x] T008 Converge: formatters, codegen, coverage, diff
      audit against master
- [ ] T009 One signed commit, branch CI green on the exact
      head, pull request opened, owner merges
