# Cycle 014: user default prompt (sticky prompt)

**Feature Branch**: `feat/user-default-prompt-014`

**Created**: 2026-12-13

**Status**: Ratified by Davide on 2026-12-13.

**Amendment 2026-12-13 (plan phase)**: FR-003 order corrected to
sticky prompt first, explicit request after it. At modal open the
explicit request does not exist yet, so "request first" cannot be
rendered in one editable field. The field is pre-filled with the
sticky text and the user types the request after it. The merged
text stays one editable field and the modal sends it as-is.

**Input**: User description: "In the Vigor app user tab, the user must be able to set a fixed prompt (sticky prompt), always added when generating workouts for that user. New `prompt` field on the user/profile table, with an appropriate size limit. The prompt is attached to every node of the workout generation DAG. It is set in the user customization panel. In the generation advanced settings the user can deselect their prompt. During generation the explicit request prompt is automatically augmented with the user's default prompt, which the user can then modify, shorten, lengthen, delete, or extend with further guidance lines."

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until Davide ratifies it. No code changes in this step.

### Investigation on real data

- `User` (`backend/model/user.go`) holds ID and email only. All user
  settings live on `Profile` (`backend/model/profile.go`): physical
  attributes as columns, goals, injuries, limitations, conditions and
  preferences inside the `Data` jsonb column. The prompt belongs on
  `Profile`, next to the other user settings.
- The per-request prompt already exists. `maxPromptLength = 500`
  (`backend/service/training.go:32`). `GenerateTraining` rejects a
  longer prompt with `ErrPromptTooLong`. The app sends it as `prompt`
  (`app/lib/dto/post_training_request.dart`). The modal holds it in
  the advanced section (`app/lib/widgets/training_generation_modal.dart:1011`,
  `_promptController`).
- The prompt reaches the DAG through one entry point. The service
  passes it as `FreeText` and `UserPrompt` (`backend/service/training.go:711,726`).
  `FreeText` feeds the derive-params node (`backend/llm/dag.go:102`).
  The derivation summary (`derivedSummary`) feeds the exercises, load
  and creative nodes. `UserPrompt` feeds the strategy and
  muscle-targeting nodes directly (`backend/llm/dag.go:199,209`).
  The retrieval query embeds the derived summary plus the raw prompt
  (`promptRetrievalQuery`, `backend/service/training.go:152`).
- Three node families take no free text and must not receive the
  sticky prompt. Health, history and constraints read data, not
  prose. The Jev decision nodes answer `KindScore` questions and
  cannot use prose. "All DAG nodes" therefore means all LLM-text
  nodes, reached through the single merge point at the request
  prompt. No new parameter is threaded through any node signature.
- Prior evaluation (12/12, memory): no global Limen session prompt
  was added. A global prompt risks interfering with different
  schemas. This design answers that risk: the prompt is per-user,
  not global, and the user can edit or remove it at each generation.
- Calibration is the one hard constraint. During calibration only
  Auto generation is allowed and the prompt must be empty
  (`calibrationGenerationAllowed`, `backend/service/training.go:198`).
  The modal already sends a null prompt while calibrating
  (`training_generation_modal.dart:1338`). A sticky prompt that
  auto-filled the box would break every calibration generation.
  The sticky prompt must not apply during calibration.
- Safety is deterministic and stays above the prompt. Contraindicated
  patterns filter the selection and the load output in code, after
  the LLM nodes. Explicit-program pins win over derived parameters.
  The sticky prompt can guide the LLM nodes. It can never override
  a safety filter or a pin.

### User Scenarios & Testing

#### User Story 1 - Set a sticky prompt in the profile (Priority: P1)

The user opens the profile edit screen, writes standing guidance
in a new multiline field, and saves. Every later training
generation carries that guidance, without typing it again.

**Why this priority**: This is the feature. Without storage there
is no sticky prompt.

**Independent Test**: Set a prompt in the profile, save, reopen
the profile, and read the same text back. Generate a training
with an empty request prompt and confirm the generation request
carries the sticky text.

**Acceptance Scenarios**:

1. **Given** an empty sticky prompt, **When** the user saves a
   200-character prompt, **Then** GET /user returns it and the next
   generation request carries it.
2. **Given** a saved sticky prompt, **When** the user clears the
   field and saves, **Then** later generations carry no sticky text.
3. **Given** a sticky prompt longer than 500 characters, **When**
   the user saves, **Then** the save is rejected with a clear error
   and the stored prompt is unchanged.

#### User Story 2 - Edit the merged prompt at generation time (Priority: P2)

The user opens the generation modal. The prompt field already
contains the request prompt augmented with the sticky prompt.
The user can shorten it, extend it, delete the sticky part, or
add guidance lines, then generate. An advanced toggle excludes
the sticky prompt for this generation only, without touching
the stored prompt.

**Why this priority**: This is the control the user asked for.
The sticky prompt is a default, not a lock-in.

**Independent Test**: With a stored sticky prompt, open the
modal and read the merged text in the prompt field. Turn the
toggle off and confirm the sticky block leaves the field.
Generate and confirm the request carries only the explicit text.

**Acceptance Scenarios**:

1. **Given** a stored sticky prompt and an empty request, **When**
   the modal opens, **Then** the prompt field shows the sticky text.
2. **Given** a stored sticky prompt and a typed request, **When**
   the user generates, **Then** the request prompt is the sticky
   text followed by the typed request.
3. **Given** the merged text in the field, **When** the user edits
   it and generates, **Then** the generation uses the edited text
   exactly as shown.
4. **Given** the toggle off, **When** the user generates, **Then**
   the request carries only the explicit text and the stored
   prompt is unchanged.

#### User Story 3 - Calibration ignores the sticky prompt (Priority: P2)

A calibrating user opens the generation modal. The sticky prompt
is not pre-filled, the toggle is not shown, and the generation
proceeds as an Auto generation.

**Why this priority**: Without this, a stored sticky prompt would
break calibration for every user who sets one.

**Independent Test**: With a stored sticky prompt, open the modal
while calibrating and confirm the prompt field is empty and the
generation succeeds.

**Acceptance Scenarios**:

1. **Given** a stored sticky prompt, **When** the user generates
   while calibrating, **Then** the request prompt is empty and the
   generation succeeds.

## Requirements

### Functional

- FR-001: `Profile` gains a `Prompt string` column (`prompt TEXT`,
  empty by default). It is exposed as `prompt` in the profile JSON.
  GET /user returns it. POST /user/update accepts it.
- FR-002: The backend rejects a sticky prompt longer than 500
  characters on save (400). The app caps the field at 500
  characters with a visible counter.
- FR-003: The generation modal pre-fills the prompt field with the
  merged text: the sticky prompt first, then the explicit request
  typed after it. With no explicit request, the field shows the
  sticky prompt alone. With no stored prompt, the field behaves
  as today. (Order corrected by the amendment above: at modal open
  the explicit request does not exist yet.)
- FR-004: The advanced section gains a toggle "use default prompt",
  on by default when a sticky prompt is stored. Turning it off
  removes the sticky block from the field when present verbatim;
  text the user edited stays as edited. Turning it on appends the
  stored sticky prompt when the field does not already contain it
  verbatim. The toggle never rewrites user-edited text.
- FR-005: The modal sends the field text as the request prompt,
  unchanged. The backend does not merge the sticky prompt again.
  There is no second merge point and no double application.
- FR-006: While calibrating, the modal does not pre-fill the sticky
  prompt and does not show the toggle. The request prompt stays
  empty, as today.
- FR-007: The merged prompt is capped at 1000 characters. The
  existing `maxPromptLength` (500) becomes 1000. The app caps the
  prompt field at 1000 characters. The backend keeps rejecting an
  over-long prompt with `ErrPromptTooLong`.
- FR-008: The profile edit screen gains a "Default prompt" section
  with a multiline field, a 500-character limit, and a counter.
  The profile view screen shows the stored prompt in its data
  sections.

### Non-functional

- NFR-001: No DAG node signature changes. No new parameter is
  threaded through any node. The sticky prompt reaches the LLM-text
  nodes only through the request prompt.
- NFR-002: The sticky prompt never reaches a Jev decision node and
  never overrides a deterministic safety filter or an
  explicit-program pin.
- NFR-003: Existing users have an empty prompt. Their generations
  behave exactly as today. No backfill. No migration beyond the
  nullable column the repository's `AutoMigrate` adds on boot
  (`backend/database/database.go`), the established mechanism for
  every new field in this repository.
- NFR-004: New localised strings ship in Italian and English.
  Other locales fall back to English until translated.
- NFR-005: Unit tests cover the save validation, the modal
  pre-fill and toggle, and the calibration exclusion. The
  constitution coverage gate (90%) still applies.

### Rejected alternatives

- A-001: `prompt` as a key inside the `Data` jsonb blob. It would
  ride the existing codegen, but it hides a first-class setting
  inside an opaque blob. A column matches the language, height and
  weight pattern.
- A-002: Backend-side merge at `GenerateTraining`. The backend
  cannot tell a merged prompt from an explicit one, so it would
  need a new flag to avoid double application, plus new API
  surface, for no benefit while the app is the only client.
- A-003: A per-node toggle for the sticky prompt. The user asked
  for one default with one per-generation opt-out. Per-node
  control adds UI and API surface without a stated use case.
- A-004: Applying the sticky prompt to flow generation
  (`backend/service/flow.go`). Out of scope for this cycle. The
  request covers training generation only.

## Open questions for ratification

- Q-001: Merged order is explicit request first, sticky appended.
  Confirm, or sticky first?
- Q-002: `maxPromptLength` rises from 500 to 1000, so explicit
  prompts up to 1000 characters are accepted too. Confirm.
- Q-003: The profile view screen shows the stored prompt (FR-008).
  Confirm, or edit screen only?
- Q-004: Scope is training generation only. Flow generation stays
  out. Confirm.
- Q-005: Field placement is a `Profile` column, not a `Data` jsonb
  key. Confirm.
