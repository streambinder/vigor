# Cycle 014 tasks

- [ ] T001 Backend: `model.Profile` gains a `Prompt string`
      column, JSON `prompt`. `dto.PostUserUpdateRequest` gains
      `Prompt *string`. `service.UpdateProfileParams` gains
      `Prompt *string`. `UpdateProfile` rejects a prompt longer
      than 500 characters and applies a non-nil pointer,
      including the empty string (clear). The handler passes the
      field through and maps a service error to 400. GET /user
      needs no change: it returns the full profile.
      `maxPromptLength` in `backend/service/training.go` rises
      from 500 to 1000. The constant is shared with flow
      generation, so the flow prompt cap rises too; that is
      accepted and recorded in the plan.
- [ ] T002 App profile: the app `Profile` model regenerates
      from the backend model with the repository codegen, and
      the generated files are committed. `AuthProvider.updateProfile`
      and `AuthService.updateProfile` gain an optional `prompt`
      parameter; the service sends `body['prompt']` only when
      non-nil. `ProfileEditScreen` gains a "Default prompt"
      section with a multiline field, a 500-character limit, and
      a counter. `ProfileScreen` shows the stored prompt in its
      data sections; an empty prompt shows nothing. New strings
      in `app/l10n/app_en.arb` and `app/l10n/app_it.arb`;
      localizations regenerate with `flutter gen-l10n` and the
      generated output is committed.
- [ ] T003 Generation modal: `TrainingGenerationModal` reads
      the stored prompt from `AuthProvider.currentUser.profile`.
      On open, while not calibrating and with a non-empty stored
      prompt, the prompt field is pre-filled with the stored
      text and the toggle starts on. The advanced section gains
      a "use default prompt" toggle, shown only when a sticky
      prompt is stored and the user is not calibrating. Turning
      it off removes the stored block from the field when present
      verbatim; user-edited text stays as edited. Turning it on
      appends the stored prompt when the field does not already
      contain it verbatim. The modal sends the field text as the
      request prompt, unchanged. While calibrating, no pre-fill
      and no toggle; the request prompt stays null, as today.
      The prompt field cap becomes 1000 characters.
- [ ] T004 Tests: backend tests cover the save validation
      (over 500 rejected), the tri-state (nil untouched, empty
      clears, value sets), and the handler round-trip. App widget
      tests cover the modal pre-fill, the toggle off (stored
      block removed, explicit text kept, stored prompt
      unchanged), the toggle on (appended once, never
      duplicated), and calibration (no pre-fill, no toggle).
      A widget test covers the profile edit field cap and clear.
      No DAG test changes: the merged prompt flows through the
      existing request-prompt path.
- [ ] T005 Verification: `gofumpt -l` clean, backend suite
      green, `flutter analyze` and `flutter test` green, model
      and localizations regenerated and committed, CI rollup
      fully verified (go-test and flutter-test `pass`, never
      `skipping` on a touched path), merge state checked.
      Manual check on a dev backend: set a prompt, generate
      with an empty request, confirm the stored text reaches
      the generation; clear it and confirm the next generation
      carries no sticky text.
- [ ] T006 PR: one pull request, one commit per phase, opened
      from `feat/user-default-prompt-014` against master, CI
      green. Merge is reserved to Davide.
