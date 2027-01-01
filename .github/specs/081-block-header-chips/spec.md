# Cycle 081: block header chips

**Feature Branch**: `feat/081-block-header-chips`

**Created**: 2027-01-01

**Status**: ratified by Davide on 2027-01-01; merge after
cycle 080 and deploy ordered.

**Input**: owner-approved preview: block-level chips (rounds
and block rest) leave the exercise card and move to one
header row before the block exercise list.

## Investigation outcome (hypothesis-first)

Both training surfaces render the block chips as an overlay
(`Stack` + `Positioned`, top right) over the first exercise
row: `training_details_screen.dart` and
`shared_training_screen.dart`, duplicated code. A long
exercise title runs under the chips. The block label exists
only above one block, is centred, and is a hardcoded English
string even though the `blockNumber` l10n key exists. The
first activity row carries an `isFirstInBlock` offset hack
that pushes its action buttons below the overlay.

The hypothesis holds. The fix is placement only: one header
row per block, before its exercise list.

## Scope

- Header row: block label on the left, block chips on the
  right, once per block, before the exercise list.
- Label: a routine with one block shows the plain block
  label; a routine with more blocks shows the numbered
  label from 1, in order. Numbering restarts per routine.
- Chips keep the current visibility: rounds only above one,
  rest only above zero seconds. Chip text gains its unit
  word (rounds, rest) so block chips read apart from the
  exercise chips, which stay unchanged on the card.
- The header row renders even when no chip is visible: the
  label is the block identity the numbering rule names.
- Both surfaces share one `BlockHeader` widget; the overlay
  and the `isFirstInBlock` offset go away.
- Localization reuses `blockNumber` and `restSeconds`; two
  keys are added in every locale: the plain block label and
  the rounds chip. The Italian `restSeconds` value reads
  "recupero", as in the approved preview, and the Italian
  `restSecondsLabel` of the edit modal reads "Recupero (s)"
  to match; other locales keep their rest term.
- No backend, model, or knowledge change. No re-embed.

## Verification

- Widget tests: single block label, numbered labels,
  numbering restart per routine, chips once per block and
  absent from exercise rows, chip visibility conditions,
  exercise chips unchanged.
- Rendered preview checked against the approved design.
- App analyze, format, and full test suite green; CI green
  on the exact head before the pull request opens.
