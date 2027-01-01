# Plan 081

Stacked on the 080 branch: both cycles touch the exercise
card, so this one lands after 080 in the stack.

1. Add `app/lib/widgets/block_header.dart`: label left,
   rounds and rest chips right, current chip styling and
   icons (repeat, hourglass).
2. Add `blockLabel` and `blockRounds` to every locale,
   regenerate localizations with `flutter gen-l10n`.
3. Replace the overlay block card in the training details
   and shared training screens with the header row above
   the activity list; drop `isFirstInBlock`.
4. Widget tests in `app/test/block_header_test.dart`,
   including a two-routine fixture for numbering restart
   and an exercise-row fixture proving block chips do not
   repeat per exercise.
5. Format, analyze, full app tests, rendered preview.
6. One signed commit, branch CI green on the exact head,
   then the stacked pull request.
