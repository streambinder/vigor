# Cycle 017: exercise stills catalog — generated stills replace the reference GIFs

**Feature Branch**: `feat/exercise-stills-catalog`

**Created**: 2026-12-13

**Status**: Ratified by Davide on 2026-12-13.

**Ratification 2026-12-13**: Davide ratified the spec as-is
("Ratifico la 016, vai al plan"). The ratification confirms
the amendment: WebP q80 at 256 px, review per family,
tighter halo, pair per exercise, files in the repository with the
blob in a separate table and a reference in the column.
Q-006 decided 2026-12-14 (Davide): the app shows the variant
matching the profile gender; the default is male.

**Input**: User description: "far evaporare dal sistema le GIF e le
immagini archiviate nel campo `reference` di ogni esercizio. Il
modello 3D animato resta una seconda superficie a bassa priorità;
prima serve la superficie still." Then: "vai alla spec del
catalogo."

**Amendment 2026-12-13 (specify phase)**: Davide answered the five
open questions. Every point below is his answer, to ratify, not a
fact of the spec author:

1. Format: optimize as much as possible, trade-off. WebP q80 at
   256 px. Measured on the twelve sample stills: 7.1–10.7 KB per
   still at 256 px, against 17.5–26.0 KB at 512 px. The full
   catalog (1,489 exercises, both variants) is about 26 MB at
   256 px, against about 64 MB at 512 px.
2. Review: per family. One human check per family, sampled, not
   one check per exercise.
3. Light mode: tighter halo. The conversion tightens the glow
   halo so the figure reads on washi. The six sample pairs are
   re-verified on washi when the tighter halo is applied, and a
   pair that fails is reworked.
4. Pair per exercise. Every exercise ships the male and the
   female still. Generation, review, and storage all count the
   pair.
5. Storage: files in the repository, blob in a separate table with a
   reference in the column. The WebP files live tracked in the
   repository. The knowledge database holds the blob in a
   separate table, and the `still` column in `exercise_stills`
   references it. The plan opens the MADR draft with this
   direction.

The amendment leaves one consequence open: with a pair per
exercise, the app must pick one variant to show by default.
That is Q-006 below, to ratify.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until Davide ratifies it. No code changes in this step.

The template work is done. On 2026-12-13 Davide and Tiro defined
the still template in `knowledge/features/stills/`, with six
male/female sample pairs that all read at 72 px. The template
readme (`knowledge/features/stills/README.md`) is the recipe. This
spec turns that recipe into the catalog rollout. It does not
re-decide the template. The template decisions are recorded here
as ratified facts of the 13/12 session, not as open questions.

### What the 13/12 session decided

- The silhouette still is scrapped. It is unreadable at
  thumbnail size.
- The shaded Quaternius render is scrapped, on Davide's order.
  The parametric animations are not accurate. No still may derive
  from the render or from the Quaternius model, in any form:
  silhouette, shaded render, or reference image.
- The source of truth for a pose is the catalog `instructions`
  for the exercise, rendered by the image generator.
- The 3D work continues separately, at low priority. It does not
  feed the stills.
- The template pair is v4: realistic human bodies, minimal dark
  charcoal sportswear (`#30343A`, male fitted shorts, female
  sports top and fitted shorts), muted terracotta bodies
  (persimmon `#E65D38` desaturated toward luminance), tight glow
  halo, featureless heads, semi-transparent (alpha x0.78).
  Masters are `knowledge/features/stills/male.png` (401 KB) and
  `female.png` (419 KB), PNG 1024 with transparency.
- The standard framing is three-quarter view, camera slightly
  above the subject. The reference is the barbell bench press
  sample. Hanging work is the exception: seen from behind. The
  side view reverses the grip hand, and the 3/4 view puts the bar
  across the face. Both were tried and failed.
- The procedure is female first, then male derived from the
  female sample: pass the female sample and the male template,
  copy the female image exactly, change only the figure. The
  first five pairs were made the other way round (male first)
  before the reversal and were not remade. The kettlebell
  alternating swing is the first pair under the reversed rule.
- A generation blocked by the image tool's safety check is final
  for that request. Nobody retries it, rewords it, or produces
  the same image through another tool. The clothed v4 template
  is the standard, and it resolved every block so far.

### Investigation on real data

#### Catalog (verified 2026-12-13)

- Exercises total: 1,489. Free weights 541, bodyweight 538,
  machines and cables 308, bands 92, special 10.
- `reference` set: 1,204. Of these, 1,100 point to
  `static.exercisedb.dev` and 104 to `raw.githubusercontent.com`.
  `reference` empty: 285.
- Parametric 3D recipes: 36. Exercises without a recipe: 1,453.
- The six sample pairs cover bodyweight, free weights, and
  machines and cables. Bands, TRX, rings, medicine ball,
  kettlebell (one pair), machines, and partner work are
  untested except the kettlebell swing.

#### Storage today (verified 2026-12-13)

- The knowledge database holds `exercise_stills`, keyed by
  `exercise_id`. The `still` column is `text` and holds SVG.
  The bootstrap (`knowledge/main.go`, `bootstrapStills`) reads
  a `stills/` directory, validates each file as XML with root
  `svg`, and injects it. The table is image-owned: the backend
  reads it and never migrates it.
- The backend (`backend/handler/exercise_animation.go`) serves
  the stills through `/exercises/animated` (exercise ID plus
  still) and `/exercises/:id/animation`. It joins
  `exercise_stills` to `exercise_animations`, so today a still
  exists only for the 36 animated exercises.
- The stills pipeline today is `generate_stills.py`, which
  traces the SVG silhouette from the animation peak frame.
  This cycle supersedes that pipeline for thumbnails. The
  animation JSON pipeline stays.

#### App today (verified 2026-12-13)

- `ExerciseThumbnail` (`app/lib/widgets/exercise_thumbnail.dart`)
  shows the SVG still for animated exercises, else the GIF from
  `ex.reference`, else a placeholder. The still renders through
  `SvgPicture.string` with a play icon overlay.
- The exercise detail modal (`app/lib/utils/exercise_modal.dart`)
  shows the GIF from `ex.reference` through a proxy image URL,
  and loads the animated exercises through the player service.
  No still appears in the detail today.
- The player service (`app/lib/services/exercise_player_service.dart`)
  fetches the animated exercises once per app run and shares
  them across rows.

#### Format and weight (measured 2026-12-13)

- WebP q80 with alpha at 512 px: 15–27 KB per still (male
  18–27 KB, female 19–25 KB across the six pairs). One variant
  for 1,489 exercises is about 22–40 MB. Both variants for
  1,489 exercises is about 44–80 MB. At 256 px, roughly a
  quarter of that.
- PNG at 512 px is out: 103–192 KB per still for the v4 samples.
- Template masters are PNG 1024 (401 KB male, 419 KB female).
  One file each, so PNG is acceptable there.
- The conversion recipe is measured and fixed: luminance ramp
  alpha = clip((max(R,G,B) - 15) / 90, 0, 1), core mask from
  `binary_fill_holes` eroded by about 12 px with alpha 1.0
  inside, all alpha x0.78, desaturation toward luminance
  (s = 0.20 male, s = 0.40 female and fresh renders), crop to
  the figure bounding box with 50 px padding, pad to square,
  resize to 512. PIL `ImageDraw.floodfill` silently fills
  nothing on these images; the recipe uses
  `scipy.ndimage.binary_fill_holes` instead.

### Hypothesis challenge

Hypothesis: stills generated from the catalog instructions, with
the v4 template pair, can replace every reference GIF in the
catalog at readable quality and acceptable weight.

Evidence for the hypothesis:

- Six pairs, twelve stills, all read at 72 px, the row
  thumbnail size. The generator draws the bench and the cable
  column the parametric pipeline never had, so the two
  exercises that failed hardest now read.
- The framing rule holds across families: the same 3/4 view
  works for the bench, the row, the push-up, the dead-bug, and
  the swing. The back view works for hanging work.
- The derivation rule holds both ways: female from male fixed
  the push-up at once, male from female fixed the swing at
  once. The second version copies pose, framing, equipment,
  and peak moment from the first.
- The weights are measured, not estimated: 15–27 KB per still
  at WebP q80 512 px.

Evidence against the hypothesis, and risks:

- Heads, hands, and feet are the generator's weak point. Davide
  caught a wrong peak moment, a reversed grip hand, and a side
  plank instead of a push-up in review. Every exercise needs a
  human check against its instructions before it ships.
- The catalog is 1,489 exercises. With both variants, the
  rollout is 2,978 generations plus 2,978 human checks. No
  batch pipeline exists today. The samples were made by hand.
- The image tool's safety check blocks nude figures. The
  clothed template resolved every block so far, but a block
  stops that exercise until Davide decides.
- The glowy halo reads as a soft grey fringe on washi. The
  design is dark-first. The amendment resolves it: tighter
  halo, with the six pairs re-verified on washi.
- The hanging-work exception is narrow: back view only. Any
  other exercise whose framing breaks the 3/4 rule needs the
  same treatment, decided per family in review, not silently.

Alternatives considered:

- Keep the reference GIFs. Rejected: they are the problem this
  cycle removes. 1,100 point to an external host, 285 exercises
  have none.
- Keep the SVG silhouette stills. Rejected 13/12: unreadable at
  thumbnail size.
- Keep the shaded Quaternius renders. Rejected 13/12 on Davide's
  order: the animations are not accurate.
- Generate one still per exercise, single variant. Rejected by
  the amendment: the pair ships per exercise. The app shows one
  still per exercise; which variant it shows by default is
  Q-006.

Outcome: generate the stills from the instructions with the v4
template pair, store them as WebP with alpha, show the still by
default in the thumbnail and in the detail, keep the 3D viewer
behind a toggle where an animation exists, and remove the
reference GIFs progressively.

## User Scenarios & Testing

### User Story 1 - Generate the catalog (Priority: P1)

Every exercise in the catalog gets a still, female first, then
male derived from the female sample. Each still shows the peak
moment from the exercise instructions. Each still passes a human
check against its instructions before it ships.

**Why this priority**: The catalog is the product. Without the
generation there is nothing to store or show.

**Independent Test**: Pick an exercise family the samples never
covered (bands, TRX, rings, medicine ball, machines, partner).
Generate its stills from the instructions. Check each one
against its instructions and at 72 px. Record the verdict.

**Acceptance Scenarios**:

1. **Given** an exercise with instructions, **When** the female
   still is generated, **Then** it uses the female template, the
   bench framing reference (or the back view for hanging work),
   and the peak moment written out from the instructions.
2. **Given** an approved female still, **When** the male still is
   generated, **Then** it derives from the female sample: same
   pose, framing, equipment, and peak moment, only the figure
   changes.
3. **Given** a generated still, **When** the human check runs,
   **Then** the check reads the instructions, the equipment, the
   grip, and the body position, and records a verdict. A still
   with a wrong peak moment, a reversed hand, or a wrong
   exercise does not ship.
4. **Given** a generation blocked by the safety check, **When**
   the block is reported, **Then** nobody retries it, rewords
   it, or produces the same image through another tool. The
   exercise waits for Davide.
5. **Given** the six sample pairs, **When** the rollout starts,
   **Then** they are the reference set. No sample is
   regenerated unless its verdict changes.

### User Story 2 - Store the stills in knowledge (Priority: P1)

The knowledge database holds the stills as WebP with alpha.
The bootstrap injects them. The app reads them through the
existing animated-exercises endpoint shape.

**Why this priority**: The stills must live with the exercises.
A still that lives only on disk is not in the product.

**Independent Test**: Run the knowledge bootstrap with the
generated stills. Read one exercise back through the backend
endpoint. Confirm the bytes are the generated WebP.

**Acceptance Scenarios**:

1. **Given** the generated WebP files, **When** the knowledge
   bootstrap runs, **Then** every still lands in the database
   under its exercise ID, and the bootstrap validates the
   format instead of validating SVG XML.
2. **Given** the `still` column is text holding SVG today,
   **When** the storage changes, **Then** the change is
   additive or carries a recorded decision and a migration
   path, per the constitution. The plan opens the decision
   draft. The backend never migrates the table itself.
3. **Given** the 36 existing SVG stills, **When** the new
   stills land, **Then** the new stills replace them. The
   SVG pipeline (`generate_stills.py`) is superseded for
   thumbnails. The animation JSON pipeline stays.
4. **Given** an exercise with no still yet, **When** the app
   reads it, **Then** the app falls back exactly as today
   (GIF, then placeholder). A missing still never breaks a
   row.

### User Story 3 - Still by default, 3D behind a toggle (Priority: P1)

The app shows the still by default, in the thumbnail and in
the exercise detail. Where an animated 3D variant exists, a
toggle switches to the 3D viewer. The still is the default
surface. The 3D viewer is the second surface.

**Why this priority**: This is the user-visible change. The
still replaces the GIF as the default image.

**Independent Test**: Open an exercise row and an exercise
detail. Confirm the still shows by default. Open an exercise
with an animation. Confirm the toggle switches to the 3D
viewer and back.

**Acceptance Scenarios**:

1. **Given** an exercise with a still, **When** its row renders,
   **Then** the row shows the still, not the GIF. The row keeps
   its size and its placeholder behavior when no still exists.
2. **Given** an exercise with a still, **When** its detail opens,
   **Then** the detail shows the still, not the GIF.
3. **Given** an exercise with an animation, **When** its detail
   opens, **Then** a toggle switches between the still and the
   3D viewer. The still is the default. The toggle is absent
   where no animation exists.
4. **Given** the stills are WebP with transparency, **When**
   they render, **Then** the app supplies the surface. No
   background is baked into the file.
5. **Given** the thumbnail today renders SVG through
   `SvgPicture.string`, **When** the format changes to WebP,
   **Then** the thumbnail and the detail render WebP, and the
   SVG path is removed only when no SVG still remains.

### User Story 4 - Remove the reference GIFs (Priority: P2)

The `reference` field stops being the image the app shows.
The external GIFs leave the system progressively, exercise by
exercise, as each still ships. The field itself stays in the
catalog until the removal decision lands.

**Why this priority**: The request is to make the GIFs
evaporate from the system. The removal is the completion of
the cycle, not its start.

**Independent Test**: Count the exercises whose app image still
comes from `reference`. Confirm the count falls as stills ship
and reaches zero at the end.

**Acceptance Scenarios**:

1. **Given** an exercise with a shipped still, **When** the app
   renders it, **Then** the app never fetches `reference`.
2. **Given** the catalog JSON, **When** a still ships, **Then**
   the `reference` value stays in the file until the removal
   decision. The app behavior does not depend on it.
3. **Given** all stills shipped, **When** the removal decision
   lands, **Then** the `reference` values are removed and the
   external hosts are no longer fetched. The decision is
   recorded, not silent.

### User Story 5 - Light mode (Priority: P2)

The still reads in light mode as well as in dark mode. The
glowy halo must not turn into a grey fringe that hides the
figure on washi.

**Why this priority**: The design is dark-first. Half the app
runs on washi. A still that reads only on dark is half done.

**Independent Test**: Render the six sample pairs on washi and
on dark. Confirm the body and the charcoal clothing read on
both.

**Acceptance Scenarios**:

1. **Given** the tighter halo, **When** a
   still renders on washi, **Then** the figure reads as well
   as on dark. The clothing stays dark charcoal on both.
2. **Given** the six sample pairs, **When** the option is
   applied, **Then** the pairs are re-verified on washi. A
   pair that fails is reworked, not shipped.

## Requirements

### Functional

- FR-001: Every exercise in `knowledge/features/exercises.json`
  gets a female still first, then a male still derived from
  the female sample. The pair follows the template readme
  procedure (female template plus bench framing reference, or
  back view for hanging work; male from the female sample).
- FR-002: Each still shows the peak moment from the exercise
  `instructions`. The equipment matches the catalog
  `equipment` field. The grip and the body position match the
  instructions.
- FR-003: Each still is WebP q80 with alpha, square, at 256 px
  (Amendment 2026-12-13: optimize as much as possible, trade
  off. Measured 7.1–10.7 KB per still at 256 px on the twelve
  samples). The conversion follows the measured recipe:
  luminance ramp, core mask with `binary_fill_holes`, alpha
  x0.78, desaturation toward luminance, crop to the figure
  bounding box with 50 px padding, pad to square, resize. The
  halo is tightened for light mode (FR-010).
- FR-004: Each family passes a human check against its
  instructions and at 72 px before its stills ship
  (Amendment 2026-12-13: review per family, sampled, not one
  check per exercise). The check records a verdict per family.
  A still with a wrong peak moment, a reversed hand, or a wrong
  exercise does not ship, and the family check catches it.
- FR-005: The knowledge database stores the stills under the
  exercise ID. The WebP files live tracked in the repository.
  The blob lives in a separate table, and the `still` column in
  `exercise_stills` references it (Amendment 2026-12-13). The
  bootstrap injects them and validates the WebP format. The
  `still` column change follows the constitution: additive, or
  a recorded decision with a migration path. The plan opens
  that decision draft with this direction. (Amendment
  2026-12-14: the reference column is dropped;
  `exercise_stills` holds the blobs keyed by
  `<exercise-id>-female` / `<exercise-id>-male`, and the
  exercise ID loads both variants. ADR `0009` amended the
  same day.)
- FR-006: The backend serves the stills through the existing
  endpoint shape (`/exercises/animated` and
  `/exercises/:id/animation`). The backend never migrates the
  image-owned table. (Amendment 2026-12-14: the stills come
  through the new `GET /exercises/stills`;
  `/exercises/animated` keeps its shape.)
- FR-007: The app shows the still by default in the thumbnail
  and in the exercise detail. The thumbnail keeps its size and
  its fallback (GIF, then placeholder) while a still is
  missing.
- FR-008: Where an animated 3D variant exists, the detail
  offers a toggle between the still and the 3D viewer. The
  still is the default. No toggle appears where no animation
  exists.
- FR-009: No exercise image comes from `reference`. The field
  is removed from the catalog JSON, the backend model, and the
  app model, and the image proxy endpoint is removed. The
  still, or the placeholder while a still is missing, is the
  only exercise image. (Decision 2026-12-14: complete removal,
  decided by Davide; the progressive removal is superseded.)
- FR-010: The stills render on dark and on washi. The halo is
  tightened (Amendment 2026-12-13). The six sample pairs are
  re-verified on washi when the tighter halo is applied, and a
  pair that fails is reworked.
- FR-011: The template masters (`male.png`, `female.png`) stay
  the v4 pair. A template change is a new version with a new
  verdict, never a silent overwrite.
- FR-012: A generation blocked by the safety check stops that
  exercise. Nobody retries it, rewords it, or produces the
  same image through another tool. The block is reported and
  the exercise waits for Davide.

### Non-Functional

- NFR-001: The full catalog (1,489 exercises, both variants)
  stays within about 26 MB at WebP q80 256 px, measured on the
  twelve sample stills (7.1–10.7 KB each). At 512 px it would
  be about 64 MB. The format is 256 px (Amendment 2026-12-13).
- NFR-002: The still reads at 72 px, the row thumbnail size.
  The human check includes the 72 px proof on washi and on
  dark.
- NFR-003: No still derives from the 3D animation or from the
  Quaternius model, in any form. The check verifies the source
  of each still.
- NFR-004: The rollout never breaks the app for exercises
  without a still yet. The fallback chain stays intact until
  the last still ships.
- NFR-005: The generation pipeline is repeatable: same
  instructions plus same template produce the same framing
  rules. The batch pipeline the plan defines records its
  inputs per still.

## Open questions (to ratify, not decided here)

- Q-001: Resolved by the amendment. WebP q80 at 256 px.
  Measured 7.1–10.7 KB per still, about 26 MB for the full
  catalog with both variants.
- Q-002: Resolved by the amendment. Review per family, sampled.
- Q-003: Resolved by the amendment. Tighter halo. The six
  sample pairs are re-verified on washi.
- Q-004: Resolved by the amendment. Pair per exercise, male and
  female. The app shows one still per exercise; which variant
  it shows by default is Q-006.
- Q-005: Resolved by the amendment. Files in the repository, blob in
  a separate table, reference in the `still` column. The plan
  opens the MADR draft with this direction.
- Q-006: Which variant does the app show by default? With a
  pair per exercise, the thumbnail and the detail must pick
  one. Options: the variant matching the user profile, a
  setting, or a fixed default. The plan proposes, Davide
  decides at ratification. Decided 2026-12-14: the variant
  matching the profile gender; the default is male.

## Conflicts and decisions to open in plan

1. **Constitution, Data Compatibility.** The `still` column
   changes from text holding SVG to a reference to a blob in a
   separate table, with the WebP files tracked in the
   repository (Amendment 2026-12-13). That is a schema change
   on an image-owned table. The constitution requires an
   additive change, or a recorded decision with a migration
   path before implementation. The plan opens the MADR draft
   with this direction. The backend never migrates the table.
2. **The 36 SVG stills.** The new stills replace them. The
   `generate_stills.py` pipeline is superseded for thumbnails.
   The animation JSON pipeline and the 3D viewer stay. No
   conflict with the 3D work, which continues separately.
3. **The `reference` field.** The app stops using it per
   exercise as stills ship, but the values stay in the catalog
   JSON until the removal decision. The removal is a separate
   decision, recorded when it lands, not a silent cleanup.
4. **Batch generation.** No batch pipeline exists today. The
   plan defines it: generation from the instructions with the
   template and the framing reference, conversion with the
   measured recipe, and a review queue with recorded verdicts.
   The pipeline is part of this cycle, not an afterthought.
