# Cycle 086: remove workout issue reporting

**Feature Branch**: `feat/086-remove-report-issue`

**Created**: 2027-01-02

**Status**: ratified by the owner on 2027-01-02: "Ratifico
086, mergia e deploya".

**Input**: owner order of 2027-01-02. Issue reporting is a
legacy of a development approach that is no longer used.
Purge it as cycle 078 purged workout evaluation.

## Investigation outcome (hypothesis-first)

Issue reporting has two entry points. The training menu opens
a free-text dialog and calls `POST /report`. The feedback modal
flags single activities and sends `activityReports` with the
completion payload. Both paths write rows in `reports`. The
cockpit lists those rows and can delete one row.

No generation path reads a report. The model comment states
the same fact. History, facts, prompts, readiness, demand,
anchors, progression, and the judge take no report input.
Progression reads the slider, muscle challenge, joint pain,
and actuals. The lifecycle adapter never submits a report.
Its `report` package writes run evidence and stays unchanged.
Trajectory reports and generic uses of the verb also stay.

Removal is therefore safe for every generation path. The only
behavior changes are the declared ones below.

## Scope

- App: remove the training-menu item and its dialog. Remove
  the per-activity flag, its state, and its validity term.
  Remove `activityReports` from the result, the service call,
  and the generated DTO. Remove the generated `Report` model.
  Remove six localization keys in all ten ARB files:
  `reportIssue`, `reportSubmitted`, `failedToSubmitReport`,
  `describeIssue`, `flag`, and `submit`. Regenerate
  localizations and Dart models. Never edit generated files
  by hand.
- Backend: remove `POST /report`, its handler, its DTOs, and
  the service function. Remove `activityReports` from the
  completion DTO, handler, and service signature. Remove the
  report writes in completion. Remove the model, its
  AutoMigrate entry, and its account-deletion entry.
- Cockpit: remove the reports table, its JSON scripts, the
  delete script and route, the queries, and the data field.
  Regenerate the templ output.
- Lifecycle: remove the `reports` table from the test schema
  and the obsolete completion argument. The run-evidence
  `report` package stays unchanged.
- The free-text message, slider, muscle challenge, joint
  pain, and actuals stay unchanged.

## Compatibility and data

- Old clients may still send `activityReports` in the
  completion payload. Unknown JSON fields are ignored. The
  completion returns success and stores no report. Workout
  completion on old clients does not break.
- Old clients may still call `POST /report` from the menu.
  The route is removed, so that call returns 404 and the old
  client shows its submit error. A no-op stub would return
  success, but it would keep a dead route, handler, and test
  surface alive against the purge. The 404 touches only the
  standalone menu action. It cannot block completion, which
  uses a separate endpoint. Clean removal is the choice.
- The schema without the model is the canonical clean schema.
  AutoMigrate does not drop the live `reports` table. The
  orphan table stays inert until the owner runs a manual drop
  after deploy: back up the table first, count its rows, drop
  `reports`, then verify the table is gone. Code never runs
  that migration.
- Knowledge is untouched. No re-embed.

## Acceptance

- No generation path can read a report, so no
  single-generation regression can exercise one. The
  regression sits at the lowest level that can fail: a legacy
  completion payload with `activityReports` returns success
  and keeps message and slider feedback, on a schema with no
  `reports` table. `POST /report` returns 404.
- App tests pass with no flag and no report menu surface.
- Unit coverage at least 90% on touched surfaces. Branch CI
  green on the exact head before the pull request opens.
