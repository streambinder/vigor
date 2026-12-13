# Cycle 014 plan: user default prompt (sticky prompt)

## Shape

Docs and code in one pull request, one commit per plan phase,
as cycles 007–010 did. The spec is ratified by Davide on
2026-12-13, with one amendment recorded in the spec: the merged
order is sticky prompt first, explicit request after it. At modal
open the explicit request does not exist yet, so "request first"
cannot be rendered in one editable field. The open questions
Q-002 to Q-005 are ratified as proposed: `maxPromptLength` rises
to 1000, the profile view screen shows the stored prompt, scope
is training generation only, placement is a `Profile` column.

## Phase 1 — backend storage and validation

- `model.Profile` (`backend/model/profile.go`) gains a `Prompt
string` field, JSON `prompt`, as a plain column. `AutoMigrate`
  in `backend/database/database.go` adds the nullable column on
  boot. Existing rows read an empty prompt. No backfill, no
  manual rollout.
- `dto.PostUserUpdateRequest` (`backend/handler/dto/user.go`)
  gains `Prompt *string`, JSON `prompt`. A pointer carries the
  tri-state the field needs: absent means untouched, empty
  string means clear, a value means set. The other fields use
  the non-empty pattern and cannot clear; the prompt must be
  clearable, so it does not follow that pattern.
- `service.UpdateProfileParams` (`backend/service/user.go:51`)
  gains `Prompt *string`. `UpdateProfile` validates first: a
  prompt longer than 500 characters fails with an error, next to
  the existing `MaxGoals` check. A non-nil pointer assigns the
  value, including the empty string. The handler
  (`backend/handler/user.go:62`) passes the field through and
  already maps a service error to 400.
- GET /user needs no change: it returns the full profile, so the
  prompt rides the existing response.

## Phase 2 — app profile screens

- The app `Profile` model regenerates from the backend model
  with the repository codegen (`app/lib/models/profile.dart`,
  generated header). The generated file and `profile.g.dart`
  are committed.
- `AuthProvider.updateProfile` (`app/lib/providers/auth_provider.dart:170`)
  and `AuthService.updateProfile`
  (`app/lib/services/auth_service.dart:229`) gain an optional
  `prompt` parameter. The service adds `body['prompt']` only
  when the parameter is non-nil, so an untouched prompt sends
  nothing and a cleared prompt sends the empty string.
- `ProfileEditScreen` (`app/lib/screens/profile_edit_screen.dart`)
  gains a "Default prompt" section with a multiline field, a
  500-character limit, and a counter. It saves through the
  provider above.
- `ProfileScreen` (`app/lib/screens/profile_screen.dart`,
  `_buildDataSections`) shows the stored prompt as a data row.
  An empty prompt shows nothing.
- New strings go in `app/l10n/app_en.arb` and `app/l10n/app_it.arb`.
  Other locales fall back to English. Localizations regenerate
  with `flutter gen-l10n` and the generated output is committed.

## Phase 3 — generation modal

- `TrainingGenerationModal`
  (`app/lib/widgets/training_generation_modal.dart`) reads the
  stored prompt from the same source it already uses for the
  profile goals: `context.read<AuthProvider>().currentUser?.profile`.
- On open, while not calibrating and with a non-empty stored
  prompt, the prompt field is pre-filled with the stored text
  and the toggle starts on. The user types the request after
  it. The field is one editable text: the user can shorten,
  extend, or delete any part of it.
- The advanced section gains a "use default prompt" toggle,
  shown only when a sticky prompt is stored and the user is not
  calibrating. Turning it off removes the stored block from the
  field when present verbatim; user-edited text stays as edited.
  Turning it on appends the stored prompt when the field does
  not already contain it verbatim. The toggle never rewrites
  user-edited text.
- The modal sends the field text as the request prompt,
  unchanged, through the existing `prompt` field of the training
  request. The backend does not merge anything again.
- While calibrating, the modal does not pre-fill the prompt and
  does not show the toggle. The request prompt stays null, as
  today (`training_generation_modal.dart:1338`). The backend
  already rejects a non-empty prompt during calibration, so a
  stale client fails loudly instead of silently dropping the
  sticky text.
- The prompt field cap becomes 1000 characters. `maxPromptLength`
  in `backend/service/training.go:32` rises from 500 to 1000.
  The constant is shared with flow generation
  (`backend/service/flow.go:40`), so the flow prompt cap rises
  too. That is accepted and recorded here, not a separate change.

## Phase 4 — tests

- Backend, next to the code they cover: `UpdateProfile` rejects
  a prompt over 500 characters; a nil prompt leaves the stored
  value untouched; an empty-string prompt clears it; a set
  prompt round-trips through the handler. The existing profile
  tests keep passing.
- App: widget tests for the modal pre-fill (stored prompt shown
  on open), the toggle off (stored block removed, explicit text
  kept, stored prompt unchanged), the toggle on (stored prompt
  appended once, never duplicated), and calibration (no
  pre-fill, no toggle). A widget test for the profile edit
  field covers the 500-character cap and the clear path.
- No DAG test changes. No node signature changes, so the
  generation tests exercise the merged prompt through the
  existing request-prompt path.

## Phase 5 — verification

- `gofumpt -l` clean on the touched files.
- `go test ./...` in `backend` green.
- `flutter analyze` and `flutter test` in `app` green.
- The Dart model regenerates with the repository codegen and the
  localizations with `flutter gen-l10n`; both generated outputs
  are committed, so the CI generate jobs stay green.
- CI rollup fully checked: go-test and flutter-test `pass`,
  never `skipping` on a touched path. Merge state checked.
  Known pre-existing reds are out of scope for this cycle.
- Manual check on a dev backend: set a prompt, generate with an
  empty request, and confirm the stored text reaches the
  generation; clear it and confirm the next generation carries
  no sticky text.

## Tree

```text
specs/
└── 014-user-default-prompt/
    ├── spec.md  # Ratified 2026-12-13, one amendment on order
    ├── plan.md  # this plan
    └── tasks.md # tasks of this cycle
backend/
├── model/
│   └── profile.go        # Prompt column
├── handler/
│   ├── dto/user.go       # Prompt *string
│   └── user.go           # pass-through
├── service/
│   ├── user.go           # validation, tri-state apply
│   └── training.go       # maxPromptLength 500 -> 1000
└── database/
    └── database.go       # AutoMigrate, no change needed
app/
├── lib/
│   ├── models/
│   │   ├── profile.dart  # regenerated: prompt
│   │   └── profile.g.dart
│   ├── providers/
│   │   └── auth_provider.dart # updateProfile prompt param
│   ├── services/
│   │   └── auth_service.dart  # body['prompt'] when non-nil
│   ├── screens/
│   │   ├── profile_edit_screen.dart # Default prompt section
│   │   └── profile_screen.dart      # prompt data row
│   └── widgets/
│       └── training_generation_modal.dart # pre-fill, toggle
├── l10n/
│   ├── app_en.arb        # new keys
│   └── app_it.arb        # new keys
└── test/
    └── training_generation_modal_prompt_test.dart # pre-fill, toggle, calibration
```
