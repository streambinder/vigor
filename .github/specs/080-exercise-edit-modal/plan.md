# Plan 080

Backend first, then the app, then generated surfaces.

1. `backend/model/training.go`: `ActivityActual.Rest`.
   `validateActivityActuals` rejects a negative rest.
2. `backend/service/activity.go`: `ShuffleActivity` becomes
   `RandomAlternative(userID, activityID, excludeID)`,
   returning the localized catalog exercise and, on a plan
   training, the slot dose. Every write leaves: activity
   save, muscle recompute, plan deviation. `SwapActivity`
   and its errors leave.
3. `backend/handler/activity.go` and `dto/activity.go`: one
   route, `POST /activity/alternative/:id`, request with the
   optional excluded ID, response with the catalog item and
   the optional slot dose. Shuffle and swap routes and DTOs
   leave.
4. Codegen: `go generate` in backend regenerates the Dart
   models and DTOs; build_runner regenerates the JSON parts.
5. App draft: `ActivityOverrideDraft.set` records rest and
   the performed identity beside the dose deviations.
6. App catalog selector: the picker search and list extract
   to a reusable selector widget; the picker dialog keeps
   its title and cancel around it.
7. App edit modal: new widget with dose and rest boxes, the
   random button, and the embedded selector; per-change
   revert and revert-all inside the modal state.
8. Training details: one edit button per row; the modal
   result writes the draft; catalog names load when the
   draft carries a swap; the rest tag reads the draft.
9. Feedback: the draft rest carries through
   `activityActualFromDraft` into the stored actual.
10. Strings in ten locales, dead keys removed, l10n
    regenerated.
11. Tests: backend alternative query (no write, exclusion,
    plan slot advance, authorization), actuals rest
    validation, draft set and revert shapes, feedback rest
    carry, modal widget flow, locale keys.
