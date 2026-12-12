# Readiness: Backend Returns the Score, the App Owns Level and Summary

## Status

Decided by the repository owner (Davide, 2026-12-12).
The specification itself stays Draft until he ratifies
it in review (cycle 010, T006).

## Context and Problem Statement

Cycle 010 moves the readiness score to the decision
model (Jev), with the summary as a template in code.
The implementation as opened in the pull request keeps
the presentation in the backend: `GenReadiness`
returns score, level, and summary, with the level
from `levelForScore` and the summary from a template
in Go (Italian and English). The backend therefore
renders user-facing text, and the level thresholds
live in two places at once once the app reads them.

## Considered Options

1. Keep level and summary in the backend, as opened.
2. Backend returns the score only; the app maps the
   score to its level and renders the summary from
   its i18n templates, with no metric data at all.
3. Backend returns the score plus the metric states
   as data; the app maps the score to its level and
   renders the summary from its i18n templates,
   driven by the level and the worst metric statuses.

## Decision Outcome

Chosen option: option 3, an adaptation of the
literal order ("only the score").

Davide decided the backend returns only the score;
the level mapping and the summary pass entirely to
the app, via code and i18n templates. The backend
still returns the metric states from
`readinessMetrics` (sleep, HRV, resting HR rated
good, caution, or poor, plus recent load) as data,
not presentation. The metric states were already
part of the response before this cycle, as data the
app shows; this decision keeps them and removes
only the presentation fields (level, summary).

Justification: without the metric states the app
summary would be driven by the level alone, and
would lose the driver detail the template exists
to carry. A yellow hint with poor sleep would read
"Take it easy today: recovery is not complete."
instead of "Take it easy today: you slept poorly."
The adaptation keeps the data the summary needs
while the presentation still moves entirely to
the app, which is the point of the decision.

## Consequences

- Positive: data and presentation split at the API
  boundary. The backend never renders user-facing
  text; the app owns the language and the level
  thresholds in one place.
- Positive: the summary keeps its driver detail:
  the worst metric status drives the sentence, as
  the backend template did.
- Negative: the response still carries the metric
  states, so it is score-plus-data, not the score
  alone. The literal order is adapted, not applied
  verbatim; the adaptation is declared in the spec
  (A-006) and in the pull request.
- Neutral: the daily cache stores the same shape
  it serves, so a cached hint from before this
  change decodes with empty level and summary
  fields the app no longer reads. No migration.
