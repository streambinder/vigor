# Cycle 040: rolling week

**Feature Branch**: `feat/040-rolling-week`

**Created**: 2026-12-28

**Status**: RATIFIED. The owner decided on 2026-12-28 that the
week rolls, that today is always the last day of the day row,
and that the weekly target rolls with it.

**Input**: the home card showed 0 of 4 on a Monday morning. The
counter had reset at midnight. The sessions of the previous
days no longer counted. The day row started on Monday and the
rest of the row was future days.

## Investigation

The weekly target is the only calendar-week surface left. The
weekly fractional series counts the last 7 days. The external
workout load counts the last 7 days. The readiness load counts
the last 72 hours. Only the weekly target and its 4-week
history start on Monday.

The calendar week has two defects for a sessions-per-week
target. The counter resets on Monday, so recent work vanishes
from the target. The day row shows future days that cannot
hold a session yet. A rolling window removes both defects and
matches the rest of the product.

The counting rules do not change. The counter counts distinct
training days. A day with two or more sessions counts once.
Valid unlinked external sessions count. Excluded types never
count. Linked external sessions never count twice. The average
duration stays per session. Methodologies stay Vigor-only.

## Decision

The week is the last 7 calendar days in the user timezone,
today included. The window starts at midnight 6 days before
today. The window ends at midnight tomorrow. The window is
calendar days, not 168 hours: the day row shows days, and a
session belongs to one local day.

The weekly target counts the distinct training days in the
window. The day row shows the 7 days oldest first. Today is
always the last day of the row. No future day appears.

The history is the 4 preceding 7-day windows. Each window is
contiguous with the next. No day counts in two windows. Each
history row keeps its date range and its on-target state.

The API shape does not change. `week_start` is the first day
of the window. `completed_days` and `external_days` keep the
weekday index contract: 0 is Monday and 6 is Sunday. Each
weekday occurs once in a 7-day window, so the index stays
unambiguous. An older app keeps a correct counter and correct
day marks; only the row order stays Monday-first there.
`days_remaining` stays in the payload for that compatibility
and is always 0: a rolling window has no days left in it.

The modal label for the current window says last 7 days, in
every locale. The weekly target title does not change.

## Requirements

- FR-001: the current window is the last 7 calendar days in
  the user timezone, today included, oldest day first.
- FR-002: the weekly target counts distinct training days in
  the window, with the existing counting rules unchanged.
- FR-003: the home day row and the modal calendar show the
  window oldest first, today last, with completed and
  external marks on the correct weekdays.
- FR-004: the history holds the 4 preceding contiguous
  7-day windows, each with its start, day count, and
  on-target state.
- FR-005: the trained-today state reads the rolling window:
  a window that does not contain today never counts for
  today.
- FR-006: the payload shape and the weekday index contract
  do not change. `days_remaining` is always 0.
- FR-007: the modal current-window label says last 7 days in
  every locale.

## Out of scope

- The readiness load, the weekly fractional series, and the
  external workout load. They already roll.
- The sessions-per-week recommendation itself.
- A streak, a deadline, or a days-left notion. The rolling
  window has none.
