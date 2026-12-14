# Cycle 017 tasks

- [x] T001 Phase 1 — Decision draft, conversion guidance,
      tighter halo: ADR `0009` opens in draft in
      `.github/.specify/memory/decisions/` (files in the repository, blob in
      a separate table, reference in the column) and stays a
      draft until Davide ratifies it. The conversion recipe
      is specified as guidance in
      `knowledge/features/stills/README.md`: luminance
      ramp with denominator as a parameter, core mask, alpha x0.78, desaturation toward
      luminance, crop to the figure bounding box with 50 px
      padding, pad to square, resize to a given size, WebP q80
      output, with a self-check (alpha minimum 0, at least half
      the pixels fully transparent: the check guards the
      floodfill-trap collapse, it does not grade the halo). The
      six sample pairs are re-converted with halo gamma 2.0 on
      the denominator-90 ramp (plan V-1 as amended in
      implementation: denominator 60 darkens the fringe on
      washi) at 512 px for the reference set and at 256 px for
      the catalog, and each pair is re-verified on washi and on
      dark and at 72 px. A pair that fails on washi is
      reworked. The template readme records the gamma and the
      256 px catalog size.
- [x] T002 Phase 2 — Batch generation, family by family: the
      work list runs per family in this order: bodyweight, free
      weights, machines and cables, bands, special. For each
      exercise: read the `instructions`, write the peak moment,
      generate the female still with the female template and
      the bench framing reference (back view for hanging work),
      then generate the male still from the female sample with
      the male template; never generate the second version from
      the text prompt alone. Each still is converted following
      the readme guidance to WebP q80 at 256 px into
      `knowledge/features/stills/<id>-female.webp` and
      `<id>-male.webp`; raw files live in `samples-render/`.
      A generation blocked by the safety check stops that
      exercise: no retry, no rewording, no other tool; the
      block is recorded and the exercise waits for Davide. The
      family review runs on the sample (10% per family,
      minimum 10, special fully reviewed; a failed sample
      triggers a full review of that family) against the
      instructions, the equipment, the grip, and the body
      position, plus the 72 px proof on washi and on dark; the
      verdict is recorded per family. The six sample pairs are
      the reference set and are not regenerated unless a
      verdict changes.
- [x] T003 Phase 3 — Knowledge storage: `exercise_stills`
      holds the blobs, keyed by blob ID
      (`<exercise-id>-female` / `<exercise-id>-male`), with the
      WebP bytes and the content hash; the exercise ID loads
      both variants, no reference column.
      `bootstrapStills` is rewritten: it reads the `stills/`
      directory, accepts `.webp` files, validates each file
      as WebP, and stores the blob; an invalid file fails the
      bootstrap, a missing directory still skips the step. The
      Dockerfile stops running `generate_stills.py` and copies
      the WebP files in `knowledge/features/stills/` to `stills`. The 36
      existing SVG stills are replaced by re-injection on the
      next knowledge build, not altered in place; the manual
      rollout commands (backup, inject, verify) are proposed
      before the deploy. The backend never migrates the table.
- [x] T004 Phase 4 — Backend: a new endpoint, `GET
/exercises/stills`, returns every exercise with a still:
      the exercise ID and the two variants (female and male),
      each the base64 encoded WebP bytes, or null when the
      catalog has no still for that variant. It does not join
      to `exercise_animations`. `/exercises/animated` and
      `/exercises/:id/animation` keep their shape;
      `/exercises/animated` resolves its still to the female
      variant, the OQ-1 fallback, until Q-006 decides the
      default variant. The backend reads `exercise_stills` by
      blob ID and never migrates it. A backend test covers the
      new endpoint: both variants returned, single variant
      with male null, an exercise with no still absent, never
      an error.
- [x] T005 Phase 5 — App: `ExerciseThumbnail` shows the still
      by default, not the GIF; the variant matches the profile
      gender, male when the profile has no gender (Q-006
      decided 2026-12-14). The thumbnail keeps its size and
      its fallback (GIF, then placeholder) while a still is
      missing; the play badge shows only where an animation
      exists. The exercise detail shows the still by default,
      not the GIF; where an animation exists, an icon toggle
      switches between the still and the 3D viewer, the still
      is the default, the player fallback is the still, and no
      toggle appears where no animation exists. The player
      service fetches the stills once per app run through the
      new endpoint and shares them across rows. The SVG
      rendering path is removed: the backend serves no SVG
      still anymore.
- [x] T006 Phase 6 — Reference removal: the `reference`
      field is removed completely, decided by Davide on
      2026-12-14: the values leave the catalog JSON (1,489
      keys), the backend model, and the app model. No exercise
      image comes from an external URL anymore: the still, or
      the placeholder while a still is missing, is shown in
      the thumbnail, the detail modal, the feedback rows, the
      flow pose rows, the timer displays, and the inline timer
      background. The image proxy endpoint (`/proxy/image`)
      is removed. The `reference` column is gone at the next
      knowledge image build, which recreates the database
      from scratch; no manual migration. The final count is
      zero.
- [x] T007 Phase 7 — Tests and verification: Go tests next to
      the code they cover (rewritten bootstrap, new endpoint);
      Dart widget tests next to the code they cover (thumbnail
      default still, variant by profile gender, male
      fallback, detail toggle only where animated, fallback
      chain with no still); new modal widget test
      (`exercise_modal_test.dart`, 4 tests). Existing tests
      keep passing with no changes to non-test code to satisfy
      a test. Coverage: knowledge 93.5%, backend stills
      functions 90.9–100.0%, thumbnail 97.6%, player service
      94.7%. `dart format` on new files only, `flutter analyze`
      clean, `flutter test` green, Go tests green except the
      two pre-existing environment failures. Visual checks:
      six sample pairs + one reworked still per family at
      72 px and detail size on washi and on dark, all PASS.
      Manual device check: Davide's step, still open.
      The CI rollup is fully checked: the app and backend jobs
      pass, never `skipping` on a touched path. Counts: 2,978
      catalog files at WebP q80 256 px, about 26 MB; zero
      `reference` fetches for shipped exercises; zero SVG
      stills in the knowledge image at the end. Visual checks,
      per family, light and dark: the six sample pairs plus one
      reviewed still per family, each at 72 px and at detail
      size on washi and on dark. Manual check on device
      (Davide): the still shows by default in the row and in
      the detail, the toggle switches to the 3D viewer where an
      animation exists, the variant follows the profile gender.
- [ ] T008 PR: one pull request, one commit per phase, opened
      from `feat/exercise-stills-catalog` against master, CI
      green. Merge is reserved to Davide.
