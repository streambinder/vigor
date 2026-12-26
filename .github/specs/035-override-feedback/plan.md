# Cycle 035 plan: override and feedback semantics

The app gains one pure draft type over the existing actual
record: set from proposed and edited values keeping only
deviations, revert one, revert all, JSON round trip for
device persistence. Preferences storage holds one draft per
training ID. The workout view loads the draft, renders draft
values in the activity tags with the deviating style, offers
an edit dialog per activity and a revert-all action in the
routines header, and passes the draft to the feedback modal
as initial actuals. The modal prefills its performed-value
controllers from those actuals, shows the rating anchor hint,
and renders the proposed dose plus a distinct performed dose
on each rating row. The submit payload is byte-identical in
shape to the current one.

The backend extraction reads the original trainings, not the
folded performed view, when it collects exercise signals.
Per exercise and session it extracts the proposed dose, the
actual dose after folding that session actuals, and whether
the actual is below the proposal with no dimension above it.
The latest rating keeps its session doses. A mitigated
impossible or too-hard rating, actual below proposal,
produces one recalibration progression from proposed to
actual and nothing else. An unmitigated rating keeps the
current folds. The too-hard avoid count reads unmitigated
sessions only. The progression signal gains proposed and
actual reps and duration beside the weights, and the load
prompt renders them, so a reps-only or duration-only
correction anchors downstream too.

The history prompt template renders, per exercise, the
proposed dose, the performed dose when it differs, and the
rating labeled as rating the proposal. The progression
question instructions state the same anchor and name both
doses. Templates regenerate with the pinned qtc version.

Every methodology knowledge record gains the feedback
semantics sentence in its description. The description
already reaches the load prompt, so the injected prompt
states the contract next to the progression signals it
consumes. The knowledge rebuild re-embeds on the features
change, as designed in cycle 032.

Ten-locale strings land in every ARB file, the generated
localizations regenerate, and the completeness test guards
parity. Formatters run per repository standard: gofumpt for
Go, dart format for Dart, prettier for JSON and Markdown.
