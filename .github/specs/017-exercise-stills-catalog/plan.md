# Cycle 017 plan: exercise stills catalog

## Shape

Docs and code in one pull request, one commit per plan phase,
as cycles 007–010 did. The spec is ratified by Davide on
2026-12-13, with the amendment confirmed: WebP q80 at 256 px,
review per family, tighter halo, pair per exercise, files in
the repository with the blob in a separate table and a reference in
the column. Q-006 stays open: which variant the app shows by
default is still to be decided, and this plan proposes it in
V-2 (OQ-1). ADR `0009` opens in draft in this plan phase, as
the spec requires. The decision is a draft until Davide
ratifies it.

## Resolved verifications

The spec deferred six checks to the plan phase. All six are
resolved here, against the repository files and the measured
sample stills. Nothing below is asserted; each item names the
file read or the measurement taken and the outcome.

### V-1 — Tighter halo, measured (spec FR-010)

The conversion ramp is alpha = clip((max(R,G,B) - 15) / d, 0, 1)
with d = 90 today. The halo band is the pixels with
0.05 < alpha < 0.99. Measured on the two bench raw renders
(1600 px):

| raw                        | d = 90  | d = 60  | d = 45  |
| -------------------------- | ------- | ------- | ------- |
| female bench, halo-band px | 499,457 | 352,501 | 293,749 |
| female bench, solid px     | 265,564 | 417,542 | 481,449 |
| male bench, halo-band px   | 411,781 | 311,661 | 261,563 |
| male bench, solid px       | 343,185 | 448,162 | 504,200 |

The bounding box does not move: the faintest halo still
exceeds 0.05. Denominator 60 cuts the halo band by about 30%
and hardens its edge. Denominator 45 cuts it by about 41%.

**Amendment, implementation phase (13/12): the denominator-60
outcome above is overturned by the verification it required.**
The six sample pairs re-converted with d = 60 failed on
washi: the steeper ramp keeps the dark tail of the glow at a
higher alpha, so the halo reads as a hard dark outline around
the figure (verified on the bench and pull-up pairs). The
pixel count was the wrong proxy: fewer halo pixels, but the
remaining ones are darker and more visible. The rework keeps
d = 90 and tightens the halo with gamma: outside the core,
alpha is ramp^2.0. Gamma 2.0 lowers the alpha of the mid
glow, so the halo hugs the body and stays light on washi,
while the bright rim survives on dark (verified on the bench
and pull-up pairs, washi and dark, and all twelve pairs at
72 px on washi). Outcome: the conversion uses d = 90 with
halo gamma 2.0, as specified in the stills readme.

### V-2 — Default variant (spec Q-006)

The user profile carries `gender` (`app/lib/models/profile.dart:27`,
`@JsonKey(name: 'gender')`, required field). The edit screen
offers exactly two values, `male` and `female`
(`app/lib/screens/profile_edit_screen.dart:705-744`), and the
validator rejects an empty value. Outcome: the app shows the
variant matching the profile gender. When the profile has no
gender (a profile created before the field, or an empty
value), the app shows the male still. This is OQ-1, proposed
here, decided by Davide 2026-12-14 (default male, app decides
by the profile gender).

### V-3 — Storage shape (spec FR-005, FR-006)

The bootstrap (`knowledge/main.go:399-451`) defines
`exerciseStill` with `Still string` (`column:still;type:text;
not null`) and `bootstrapStills` reads a `stills/` directory,
skips non-`.svg` files, validates each file as XML with root
`svg`, and saves the text. The knowledge Dockerfile builds
that directory: line 27 runs `generate_stills.py
animations-out stills-out ...` and line 38 copies
`stills-out` to `stills`. The backend
(`backend/handler/exercise_animation.go:118-119`) joins
`exercise_stills` to `exercise_animations`, so today a still
exists only for the 36 animated exercises. Outcome: Phase 3
rewrites the bootstrap to read WebP files and store each blob
in `exercise_stills`, keyed by blob ID
(`<exercise-id>-female` / `<exercise-id>-male`); the exercise
ID loads both variants, with no reference column. The
Dockerfile stops running `generate_stills.py` and copies the
catalog directory instead. The backend change is in Phase 4.
ADR `0009` holds the decision.

### V-4 — 256 px weights (spec FR-003, NFR-001)

Measured on the twelve sample stills, WebP q80: 7.1–10.7 KB
per still at 256 px, against 17.5–26.0 KB at 512 px. The
full catalog (1,489 exercises, both variants, 2,978 stills)
is about 26 MB at 256 px, against about 64 MB at 512 px.
Outcome: the catalog format is 256 px. The 512 px PNG
samples stay the reference set; the conversion writes the
256 px WebP catalog files, with the size as a parameter in
the readme guidance.

### V-5 — Review families and sampling (spec FR-004)

The catalog types are the review families, with their counts
from `exercises.json`: free weights 541, bodyweight 538,
machines and cables 308, bands 92, special 10. Outcome: the
review samples 10% of each family, with a minimum of 10
stills per family (special: all 10). A failed sample triggers
a full review of that family. The sample covers the weak
points the template readme names: peak moment, equipment,
grip, hands, feet, and the 72 px proof. This is OQ-2,
proposed here, to confirm.

### V-6 — Batch generation (spec Story 1)

No in-repo image API exists. The twelve sample stills were
made by hand through the image tool, with the template and
the framing reference as inputs. Outcome: the generation
stays agent-driven through the image tool. The plan defines
the driver instead of a script: a per-family work list that
records, for each exercise, the peak moment from the
instructions, the framing (bench reference or back view),
the two generated files, and the review verdict. The
conversion recipe, run so far as inline Python, is specified
as guidance in `knowledge/features/stills/README.md`, with
the ramp denominator, the desaturation, and the size as
parameters; the conversion script itself stays a local
working file and is not tracked. The batch runs family by family, female first,
then male derived from the female sample, exactly as the
template readme procedure states.

## New findings from the plan phase

### F-1 — The app needs stills for every exercise, but the endpoint serves 36

`/exercises/animated` joins `exercise_stills` to
`exercise_animations`. It returns a still only for the 36
animated exercises. The app needs a still for every
exercise, animated or not. Outcome: Phase 4 adds a new
endpoint, `/exercises/stills`, that returns every exercise
with a still, with both variants per exercise. The
`/exercises/animated` endpoint and the 3D player keep their
shape. The player service fetches the stills once per app
run, as it fetches the animated exercises today.

### F-2 — The Dockerfile stills flow is the SVG pipeline

`knowledge/Dockerfile:27` runs `generate_stills.py` and
`:38` copies its output to `stills`. That step is the SVG
pipeline the spec supersedes. Outcome: Phase 3 removes
that step and copies the WebP files in
(`knowledge/features/stills/`) to `stills` instead.
The animation JSON pipeline is untouched: it produces the
animation documents, not the stills.

### F-4 — The ramp floor is not a knob, and the band limit is a no-op

Two more ways to tighten the halo were tried in the
implementation phase and both failed. A raised ramp floor
(40 instead of 15) cuts holes into the figure: the mask
derives from the ramp, so the floor defines the mask
boundary, and a floor of 40 opens a white wedge through the
bench pair. A dilation band around the core changes nothing:
the mask already covers the whole visible halo, so the band
limit never binds. The gamma curve is the only one of the
three that tightens the halo without corrupting the figure.
The guidance fixes the floor at 15 and offers no floor
parameter, so the trap cannot be reused by mistake.

### F-3 — The samples stay 512 px, the catalog is 256 px

The six sample pairs in the local `samples/` working directory
(not tracked) and `samples/female/` are PNG 512, the reference set
for framing and verdicts.
The catalog files are WebP 256. Outcome: the conversion
writes the catalog files at 256 px and never
overwrites the 512 px samples. A sample rework re-runs the
conversion from its raw file at both sizes.

## Open questions

- OQ-1 (spec Q-006): Default variant. **Decided by Davide
  2026-12-14.** The variant matching the profile gender;
  male when the profile has no gender.
- OQ-2: Review sampling. **Proposed by this plan (V-5).**
  10% per family, minimum 10 per family, special fully
  reviewed, full review of a family on a failed sample.
  Confirm the rule.
- OQ-3: ADR `0009` ratification. The decision opens in draft
  in this plan phase. It is ratified with the cycle, or
  separately, before the storage change lands.

## Phase 1 — Decision draft, conversion guidance, tighter halo

- ADR `0009` opens in draft in `.github/.specify/memory/decisions/`
  (spec, Conflicts 1). It records the storage direction:
  files in the repository, blob in a separate table, reference in
  the column. It stays a draft until Davide ratifies it.
- The conversion recipe is specified as guidance in
  `knowledge/features/stills/README.md`: luminance ramp with
  denominator as a parameter, core mask, alpha x0.78,
  desaturation toward luminance, crop to the figure bounding
  box with 50 px padding, pad to square, resize to a given
  size, WebP q80 output. The conversion verifies its own
  output: alpha minimum 0 and at least half the pixels fully
  transparent: the check guards the floodfill-trap collapse,
  it does not grade the halo.
- The six sample pairs are re-converted with halo gamma 2.0
  on the denominator-90 ramp (V-1 as amended in
  implementation) at 512 px for the reference set and at
  256 px for the catalog. Each pair is re-verified on washi
  and on dark and at 72 px. A pair that fails on washi is
  reworked.
- The template readme records the gamma and the
  256 px catalog size. The spec FR-003 and FR-010 already
  carry the amendment; this phase carries it into the
  working files.

## Phase 2 — Batch generation, family by family

- The work list is per family, in this order: bodyweight,
  free weights, machines and cables, bands, special. The
  order puts the two largest families first, so the review
  rule is proven early.
- For each exercise: read the `instructions`, write the peak
  moment, generate the female still with the female template
  and the bench framing reference (back view for hanging
  work), then generate the male still from the female sample
  with the male template. Never generate the second version
  from the text prompt alone.
- Each still is converted following the readme guidance to
  WebP q80 at 256 px into `knowledge/features/stills/
<id>-female.webp` and `<id>-male.webp`. The raw files live
  in `samples-render/` as today. Only the catalog files are tracked:
  at full catalog scale the raw renders (about 600 MB for 2,884 stills)
  are working files and are not committed. The six sample pairs of
  Phase 1 keep their raws as local working files, not tracked.
- A generation blocked by the safety check stops that
  exercise. Nobody retries it, rewords it, or produces the
  same image through another tool. The block is recorded in
  the work list and the exercise waits for Davide (FR-012).
- The family review runs on the sample (V-5, OQ-2) against
  the instructions, the equipment, the grip, and the body
  position, plus the 72 px proof on washi and on dark. The
  verdict is recorded per family. A failed sample triggers a
  full review of that family.
- The six sample pairs are the reference set. No sample is
  regenerated unless its verdict changes.

## Phase 3 — Knowledge storage

- One table holds the blobs: `exercise_stills`, keyed by blob
  ID (`<exercise-id>-female` / `<exercise-id>-male`), with the
  WebP bytes and the content hash. The exercise ID is the
  reference that loads both variants; there is no separate
  reference table or column. The change follows the
  constitution: additive, or the recorded decision
  (ADR `0009`) with a migration path. The backend never
  migrates the table.
- `bootstrapStills` is rewritten: it reads the `stills/`
  directory, accepts `.webp` files, validates each file as
  WebP (magic bytes and a decodable header), and stores the
  blob in `exercise_stills`. A file that is not a valid WebP
  fails the bootstrap instead of shipping a broken thumbnail,
  as the SVG validation does today. The missing-directory
  behavior stays: the catalog ships without stills and the
  step is skipped.
- The Dockerfile stops running `generate_stills.py` (F-2)
  and copies the WebP files in `knowledge/features/stills/` to
  `stills`. The 36 existing SVG stills are replaced by the
  new stills when the catalog ships; until then the old
  bootstrap and the old files stay in place. No exercise
  ships with a half-migrated still.
- The migration path for the live database: the next
  knowledge build re-injects the stills from the catalog
  directory. The 36 SVG rows are replaced, not altered in
  place. The manual rollout commands (backup, inject,
  verify) are proposed before the deploy, per the database
  migration rule. The plan does not run them.

## Phase 4 — Backend

- A new endpoint, `GET /exercises/stills`, returns every
  exercise with a still: the exercise ID and the two
  variants (female and male), each the base64 encoded WebP
  bytes, or null when the catalog has no still for that
  variant. It does not join to `exercise_animations`: stills
  exist for every exercise, animations for 36. The response
  shape mirrors `/exercises/animated` (exercise ID plus
  still) with the two variants added. The exercise ID is the
  reference: the handler reads the blobs from
  `exercise_stills` by blob ID (`<exercise-id>-female` /
  `<exercise-id>-male`) and groups them by exercise ID. An
  exercise with no still is absent, never an error.
- `/exercises/animated` and `/exercises/:id/animation` keep
  their shape. The 3D player reads them as today.
  `/exercises/animated` resolves its still to the male
  variant, the default variant (Q-006 decided 2026-12-14:
  default male, app decides by the profile gender); the
  field now holds base64 WebP instead of SVG text.
- The backend reads `exercise_stills` and never migrates it.
- A backend test covers the new endpoint: an exercise with
  both variants returns both; an exercise with only the
  female variant returns male null; an exercise with no
  still is absent, never an error.

Amendment 2026-12-14: the reference column is dropped
(ADR `0009`); the endpoint returns base64 WebP per variant,
and `/exercises/animated` resolves its still to the male
variant.

## Phase 5 — App

- `ExerciseThumbnail` shows the still by default, not the
  GIF. The variant is the one matching the profile gender
  (Q-006 decided 2026-12-14): male when the profile has no
  gender. The thumbnail keeps its size and its fallback:
  GIF, then placeholder, while a still is missing (NFR-004).
  The play badge shows only where an animation exists.
- The exercise detail shows the still by default, not the
  GIF. Where an animation exists, a toggle switches between
  the still and the 3D viewer. The still is the default. No
  toggle appears where no animation exists. The player
  fallback is the still, not the GIF.
- The player service fetches the stills once per app run
  through the new endpoint (F-1), as it fetches the animated
  exercises today, and shares them across rows. The stills
  render as WebP with transparency on the app surface. No
  background is baked into the file.
- The SVG rendering path (`SvgPicture.string` in the
  thumbnail) is removed: the backend serves no SVG still
  anymore (Phase 4 serves base64 WebP), so no SVG still
  remains.

Amendment 2026-12-14: Q-006 decided (default male); the
detail toggle is an icon button; the player fallback is the
still.

## Phase 6 — Reference removal

- The `reference` field is removed completely, decided by
  Davide on 2026-12-14: the values leave the catalog JSON,
  the backend model, and the app model. No exercise image
  comes from an external URL anymore.
- The app shows the still, or the placeholder while a still
  is missing, everywhere an exercise image appeared: row
  thumbnail, detail modal, feedback rows, flow pose rows,
  timer displays, and the inline timer background.
- The image proxy endpoint (`/proxy/image`) is removed: its
  only client was the exercise GIF. The shared hardened
  fetch (`util.SafeFetch`) stays: the training generation
  uses it to fetch linked resources.
- The `reference` column is gone at the next knowledge image
  build: the image is built from scratch (fresh initdb,
  bootstrap, `pg_dump` to `init.sql`), so the schema comes
  from the current model, which has no `reference` field.
  No manual migration: there is no persistent schema to
  alter. The final count is zero: no exercise whose app image
  still comes from `reference`.

## Phase 7 — Tests and verification

- Go tests next to the code they cover: the rewritten
  bootstrap (valid WebP accepted, invalid file fails the
  bootstrap, missing directory skipped), the new endpoint
  (both variants, absent exercise, no-animation exercise
  still served). Dart widget tests next to the code they
  cover: the thumbnail shows the still by default, the
  variant follows the profile gender, the male fallback
  applies with no gender (Q-006, decided 2026-12-14), the
  detail toggle appears only where an animation exists,
  the fallback chain holds with no still. The toggle
  tap-through to the 3D player is covered by the manual
  device check: the player view runs a WebView and cannot
  run in a widget test.
- Existing tests keep passing with no changes to non-test
  code to satisfy a test. Coverage: the knowledge package
  93.5%, the new backend stills functions 90.9–100.0%,
  the thumbnail 97.6%, the player service 94.7%. The
  modal still path is covered; its 3D player branch
  (WebView) and the pre-existing cues/instructions tabs
  are not. The app as a whole is 15.3% covered: most
  screens were never under test, and this cycle does not
  change that. The backend handler package cannot produce
  a whole-package coverage profile on a local machine: the
  test binary dies on the missing embedding model
  (pre-existing, verified on the base in Phase 4; CI
  provides the embedding tier).
- `dart format` is applied to new files only: the old
  files predate the current tall style, and formatting
  them whole reflows unrelated code, so the cycle keeps
  the diff minimal. `flutter analyze` clean,
  `flutter test` green, Go tests green except the two
  pre-existing environment failures (service package and
  `TestTrainingErrorMappingsFakeCoverage`, both need a
  live embedding tier or API key). CI green is verified
  at the PR, not locally.
- Counts (verified 2026-12-14): 2,884 catalog files
  (1,445 female, 1,439 male; 44 exercises have no still,
  6 have the female only) at WebP q80 256 px, 31 MB;
  zero `reference` keys in the catalog JSON; zero SVG
  files in the catalog; zero `reference` fetches for
  shipped exercises; zero SVG stills in the knowledge
  image at the end (the image is built from scratch, so
  the old SVG rows are gone with the rebuild).
- Visual checks, per family, light and dark: the six sample
  pairs plus one reviewed still per family, each rendered
  at 72 px and at detail size on washi and on dark.
- Manual check on device: Davide verifies that the still
  shows by default in the row and in the detail, that the
  toggle switches to the 3D viewer where an animation
  exists, and that the variant follows the profile gender.

## Tree

```text
.github/
├── specs/
│   └── 017-exercise-stills-catalog/
│       ├── spec.md  # Ratified 2026-12-13, amendment confirmed, Q-006 open
│       ├── plan.md  # this plan
│       └── tasks.md # tasks of this cycle (next step, not this one)
└── .specify/
    └── memory/
        └── decisions/
            └── 0009-exercise-stills-storage.md # NEW draft, this phase
knowledge/
├── main.go                  # bootstrapStills rewritten: WebP, blob table, reference
├── Dockerfile               # generate_stills.py step removed; WebP files copied to stills
└── features/
    └── stills/
        ├── <id>-female.webp # NEW: WebP q80, 256 px
        ├── <id>-male.webp   # NEW: WebP q80, 256 px
        └── ...
backend/
└── handler/
    └── exercise_animation.go # new GET /exercises/stills endpoint
app/
├── lib/
│   ├── services/
│   │   └── exercise_player_service.dart # fetches stills once per run
│   ├── widgets/
│   │   └── exercise_thumbnail.dart # still by default, variant by profile gender
│   └── utils/
│       └── exercise_modal.dart # still by default, 3D toggle where animated
└── test/
    └── (widget tests next to the code they cover)
```
