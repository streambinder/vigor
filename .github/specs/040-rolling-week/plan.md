# Cycle 040 plan: rolling week

The service package owns the window. One helper returns the
first day of the rolling window: midnight in the user
timezone, 6 days before today. The current week computation
queries that window. The history computation queries the 4
windows before it. The Monday anchor helper goes away; its
test callers move to the rolling anchor or to fixed dates.

The model comments state the new contract. `week_start` is
the first day of the window. The day lists keep weekday
indices. `days_remaining` stays in the payload and is always
0, so an older app still parses the response.

The app derives the row order from today. One pure helper
returns the 7 weekday indices oldest first, today last. The
home day row and the modal calendar render that order. The
completed and external marks read the same weekday indices
as before. The trained-today check accepts a window that
contains today and rejects every other window.

The modal label key becomes `lastSevenDays` in every locale
file. The generated localizations regenerate from the locale
files. The DTO codegen output does not change: the payload
shape does not change.

No schema change, no migration, no new dependency. Backend
tests pin the window boundaries in two timezones, the history
blocks, and the unchanged counting rules on fixed dates. App
tests pin the row order for three weekdays and the
trained-today window check.
