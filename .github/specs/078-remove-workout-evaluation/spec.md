# Cycle 078: remove workout evaluation

**Feature Branch**: `feat/078-remove-workout-evaluation`

**Created**: 2027-01-01

**Status**: draft, ratification by the owner pending. Merge and
deploy stay with the owner.

**Input**: owner order of 2027-01-01 to remove the workout
evaluation outright. The evaluation existed so bad sessions
could be reviewed from the cockpit and the system improved.
A better verification system now exists. The evaluation is
only ambiguous for the user.

## Investigation outcome (hypothesis-first)

The evaluation is `quality` (nullable bool) plus
`qualityReason` (free text, required in the app when the
rating is bad). The app gates the Complete action on a rating
and, for a bad rating, on a reason. The API DTO, the
`training_feedbacks` model, and the feedback upsert carry both
fields. The cockpit charts bad ratings per model. Generation
reads the rating in two soft places only: the history prompt
line (`good`, or `bad` with the reason) and the recent-issue
fact (`session ... was rated bad`). No deterministic consumer
exists: progression and load anchors read the activity
feedback slider, muscle challenge, and actuals; readiness,
demand, and the judge take no rating input. The
`quality_bad` load-signal branch has no producer and is dead.
The lifecycle adapter always submits a derived rating, also
in challenge-only mode, so the rating is a confounder in
demand readings.

Removal is therefore safe for every deterministic path. The
only behavior changes are the declared ones below.

## Scope

- App: remove the rating section, its state, and its gate.
  Complete becomes one tap with no required input. Remove the
  payload fields, the model and DTO fields, the `hasData`
  terms, and the five localization keys in all ten ARB files.
  Regenerate localizations and Dart models; never edit
  generated files by hand.
- Backend: remove the model fields, the DTO fields, the
  handler and service parameters, and the upsert columns.
  Remove the recent-issue fact and its prompt lines in every
  template. Remove the dead `quality_bad` signal branch.
  Regenerate the quicktemplate output.
- Cockpit: remove the bad-quality query, handler series, view
  chart, and data field. Regenerate the templ output.
- Lifecycle: the adapter stops submitting a rating. The
  latent execution quality and the oracle metric keep the
  name `Quality`; that homonym is simulation state, never
  user input, and stays unchanged.
- `qualityReason` dies with the rating. It does not migrate
  into the free-text message.

## Compatibility and data

- Old clients may still send `quality` and `qualityReason`.
  Unknown JSON fields are ignored, so legacy payloads keep
  returning success and store nothing for those fields.
- The model without the fields is the canonical clean schema.
  AutoMigrate does not drop live columns. Orphan live columns
  stay inert until the owner runs a manual drop after deploy:
  backup first, count non-null ratings and non-empty reasons,
  drop `quality` and `quality_reason` from
  `training_feedbacks`, then verify the columns are gone and
  row counts are unchanged. Code never runs that migration.
- Knowledge is untouched. No re-embed.

## Acceptance

- One single-generation regression: a historical feedback row
  with a bad rating and a reason produces a history summary,
  facts, and readiness input with no rated-bad text, and
  anchors and progressions identical to the same fixture
  without the rating. A legacy payload test returns success.
- App test: Complete is one tap and the payload carries no
  rating fields.
- Lifecycle rerun, 1 month, seed 42, challenge-only, on
  experienced, advanced, and plan-user: runs complete, demand
  moves by at most 0.03 against the sweep, and no
  `quality_bad` signal appears.
- Unit coverage at least 90% on touched surfaces. Branch CI
  green on the exact head before the pull request opens.
