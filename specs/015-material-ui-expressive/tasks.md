# Cycle 015 tasks

- [x] T001 Phase 1 — Dependency and mechanical migration:
      `app/pubspec.yaml` pins `material_ui: 1.13.0` exact, no
      caret; `flutter pub get` resolves the lock with the
      single change verified in plan V-6. `dart fix --apply
--code=migrate_design_widgets` rewrites all 64 imports
      of `package:flutter/material.dart` under `app/lib` to
      `package:material_ui/material_ui.dart`; zero old imports
      remain. `main.dart` moves `GlobalMaterialLocalizations`
      to `material_ui`; localizations regenerate with
      `flutter gen-l10n` if required and the output is
      committed. Both `MaterialApp` instances migrate.
      Bridge subtrees (plan V-4, OQ-3): wrap the `Markdown`
      site (`training_details_screen.dart:650`) and the four
      `CachedNetworkImage` sites (one shared wrapper in
      `cached_exercise_image.dart` plus the three direct
      sites) in `MaterialUiCompatibilityBridge`. No bridge
      anywhere else; no app-wide builder unless the V-4
      fallback rule triggers. No look change in this phase.
- [x] T002 Phase 2 — Expressive variant on the button themes:
      `VigorTheme` sets `variant:
StyleVariant.material3Expressive` on the filled,
      elevated, outlined, and icon button themes (the icon
      button theme is new: none exists today). The explicit
      8dp shape is removed from the four `styleFrom` calls
      (it would override the M3E defaults); colors
      (persimmon/indigo), padding, and `textStyle` stay.
      `sizeVariant: ButtonSizeVariant.medium` and
      `shapeVariant: ButtonShapeVariant.round` are set in
      each button theme style. `TextButton` becomes the
      themed official component from Story 6 (emphasized
      label type from Phase 3, persimmon/indigo foreground,
      pill shape via `MaterialShapeBorder`,
      state-dependent shape); no variant exists (plan V-1),
      no custom widget. `AdaptiveButton` and the one
      `ElevatedButton.icon` need no edits beyond the theme.
      iOS keeps the Liquid Glass branch untouched.
- [x] T003 Phase 3 — Emphasized type scale on the brand fonts:
      `VigorTypography` gains one emphasized style per M3
      role in the plan V-3 table (baseline size and line
      height, emphasized weight 500 or 700, emphasized
      tracking; no role requires weight 800). `_textTheme`
      keeps the baseline mapping; emphasized styles apply
      where the spec calls for emphasis (selected
      navigation destination label, selected list and menu
      items, primary button labels, ButtonGroup selected
      item). Body text stays baseline. No font file changes.
      A unit test asserts the V-3 table (baseline size and
      line height, weight 500 or 700, no weight 800).
- [x] T004 Phase 4 — Native alternatives: the three
      `SegmentedButton` sites become one shared composition
      in `app/lib/widgets/button_group.dart`, a row of
      toggle-style buttons from `FilledButton.tonal`
      (selected) and `OutlinedButton` (unselected) with
      `StyleVariant.material3Expressive`,
      `MaterialShapeBorder` per-position corner morph, 2dp
      spacing, manual selection-required handling; a widget
      test pins the morph, the spacing, and the required
      rule. The two determinate linear progress sites keep
      the standard `LinearProgressIndicator` with the
      expressive flat shape and value animated on
      `Springs.expressiveDefaultSpatial`; no sine wave is
      drawn (accepted loss, amendment 3). `AdaptiveLoadingIndicator`
      is rebuilt internally from official tokens only:
      the seven shapes of plan V-2 in order, one morph
      every 650 ms on the loading spring (damping 0.6,
      stiffness 200), +90 degrees per morph, one full turn
      every 4666 ms, primary color from the theme;
      determinate path morphs `circle` to `softBurst` by
      value; iOS branch unchanged; reduced motion holds
      the first shape. A widget test pins the seven-shape
      sequence and the reduced-motion still frame.
      `TextButton` themed alternative is verified at the
      dialog action site and the `AdaptiveTextButton` call
      sites. Verified absent: no standard ButtonGroup, no
      floating toolbar, no FAB menu, no wavy circular
      progress; the three timer FABs stay always visible.
- [x] T005 Phase 5 — Motion scheme and the Seijaku amendment:
      `VigorAnimation` gains the expressive spring specs
      alongside the calm curves; the comment "no bounce
      curve — violates Seijaku" is replaced by the amended
      rule (FR-015): overshoot allowed on every Material
      surface, never on color or opacity, never under
      reduced motion. The calm curves stay for the
      standard-scheme fallback and for iOS Liquid Glass.
      A helper exposes the `Springs` tokens as
      `SpringSimulation` builders (expressive
      default/fast/slow spatial, expressive effects).
      Effect specs use critically damped springs
      everywhere. Every expressive animation reads
      `MediaQuery.disableAnimations` and falls back to
      the standard scheme or no motion. Navigation
      transitions keep `FadeForwards` (F-1, OQ-1
      resolved, amendment 3); no spring page transition
      is built.
- [x] T006 Phase 6 — Tests: widget tests next to the code
      they cover: button themes (each of the four types
      renders the expressive variant with the theme
      colors, light and dark); the ButtonGroup composition
      (selection morph, 2dp spacing, required selection);
      the loading indicator (seven-shape sequence,
      reduced-motion still frame); the progress value
      animation (springs, no wave); the reduced-motion
      gate per animation; the emphasized type table
      (V-3). Existing tests keep passing with no changes
      to non-test code to satisfy a test. Coverage measured
      13/12: new files 95-96%, adaptive_loading 82% (iOS
      branch untestable on Linux), whole-app baseline 14.6%
      (CI has no app coverage gate, push.yml reports only).
- [x] T007 Phase 7 — Verification: `dart format` applied,
      `flutter analyze` clean, `flutter test` green, CI
      green. The CI rollup is fully checked: the app jobs
      pass, never `skipping` on a touched path. Counts:
      zero `package:flutter/material.dart` imports under
      `app/lib`; zero standard ButtonGroup, floating
      toolbar, FAB menu, or wavy circular progress in
      the app; `material_ui 1.13.0` in the lock. Visual
      checks, per type, light and dark, on Android and
      on web: Filled, Filled tonal, Elevated, Outlined,
      IconButton, TextButton — each pressed once, shape
      morph and colors read against the theme. The
      ButtonGroup at all three sites, the loading
      indicator, the linear progress at both sites, a
      list, a form, a dialog, and the navigation bar —
      each rendered once, expressive treatment read
      against Story 3. Manual check on device (Davide):
      every Material surface reads expressive on Android
      and web; iOS still renders Liquid Glass with no
      Expressive styling on a glass surface; reduced
      motion enabled: no element overshoots.
- [x] T008 PR: one pull request, one commit per phase,
      opened from `feat/material-ui-expressive` against
      master, CI green. Merge is reserved to Davide.
- [x] T009 Close OQ-3 and OQ-4 (2026-12-13, Davide):
      OQ-3 resolved — subtree-first bridge confirmed as
      implemented; the app-wide `MaterialApp.builder`
      fallback applies only if a legacy widget outside
      those subtrees renders with the fallback theme, and
      that case opens a bugfix. OQ-4 resolved — amended
      2026-12-13 after the deploy, on Davide's word to leave
      it to Dependabot: Dependabot bumps the `1.13.0` pin,
      minor and patch grouped weekly with automerge on green,
      major releases as separate PRs. Tiro checks each bump
      (changelog, exact pin, analyze and tests, CI green)
      and flags any official component replacing a
      native-alternative composition or any change to the
      Expressive defaults. Recorded in spec.md, plan.md, and here.
