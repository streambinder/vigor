# Cycle 043 plan

One cycle, one pull request, one signed commit. The proposal
stays immutable and the rating stays anchored to it (cycle
035); the performed identity joins the actuals record as a
canonical catalog ID. No knowledge data changes, no schema
change, no migration: the field is additive inside the
existing JSONB column.

## Backend

- `ActivityActual` gains `exerciseId`, present only when the
  performed exercise differs from the proposed one. The
  actual-dose extraction stops inheriting proposed
  dimensions for a swapped actual; unswapped extraction is
  unchanged.
- Feedback validation resolves every swapped ID against the
  knowledge catalog and fails loud on an unknown ID, on a
  swap combined with skipped, and on a swap carrying
  neither reps nor duration. A swap to the proposed exercise
  normalizes away before storage.
- History signals split by identity: performed load, anchor,
  and deload sessions credit the performed exercise with no
  rating; the proposed exercise keeps the rating and the
  proposed dose, a swap away counts unmitigated for
  impossible and too-hard, and easy ratings progress from
  the proposed dose. Load anchors for plan resolution read
  the same split.
- History lines name proposed and performed identities and
  doses distinctly, rating attributed to the proposed.
- Fractional sets count the performed muscles; catalog
  resolution for load state, the weekly series, and the
  recent catalog includes performed IDs. The
  recent-exercise exclusion list adds performed IDs from
  recent feedback actuals.
- Muscle impact reads feedback, excludes skipped, counts
  performed muscles. Proficiency records performed
  difficulty and primary muscle at the actual weight,
  deduplicated by performed identity, skipped excluded,
  proposed modifiers dropped for a swap.
- A plan training derives swap deviations from the owner's
  feedback on each save, replacing the feedback-derived set
  per slot; shuffle and safety deviations stand.

## App

- The catalog picker takes a title and key prefix, so the
  plan builder and the feedback swap share one selector
  with their own strings. Picker rows show the exercise
  thumbnail.
- The feedback performed-values row gains swap and revert
  actions. A swapped row shows the performed name, primary
  muscles, and thumbnail; dose fields derive from the
  performed mode and loadability. The payload carries the
  performed ID, the localized name snapshot, and the
  explicit performed dose. A stored historical rename
  preserves through re-save and through a swap revert in
  the same session.
- The training detail shows performed name, thumbnail, and
  muscles for a swapped activity with the proposed exercise
  named beside it; dose tags and the text summary stop
  inheriting proposed dimensions for a swap.
- New strings in all ten locales. Generated Dart models,
  serialization, and localizations regenerate and stay
  committed.

## Verification

- Regression tests per consumer: anchor under the performed
  exercise and not the proposed, avoid under the proposed,
  history naming both identities, fractional sets on
  performed muscles, proficiency performed with skipped
  excluded, validation of unknown ID, swap with skipped,
  missing dose, and swap-to-proposed normalization, dose
  extraction without inheritance, plan deviation derivation
  idempotent across re-saves.
- App tests: picker swap flow in the feedback modal with a
  fake catalog service, revert, historical rename preserved,
  dose fields from the performed mode, payload carrying ID,
  name, and dose, localization completeness.
- Backend suite with the coverage gate, app analyze and
  tests, formatters, branch CI green on the exact head
  before the pull request opens.
