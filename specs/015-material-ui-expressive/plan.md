# Cycle 015 plan: material_ui with Material 3 Expressive everywhere (Expressive 100%)

## Shape

Docs and code in one pull request, one commit per plan phase,
as cycles 007–010 did. The spec is ratified by Davide on
2026-12-13 as-is, with the first two amendments confirmed:
Expressive 100% on every Material surface;
native-alternative-first with zero custom components in this
cycle; the Seijaku no-bounce rule amended for Material
surfaces; the emphasized type scale on the brand fonts; iOS
Liquid Glass out of scope; the exact pin `material_ui 1.13.0`.
A third amendment, in plan phase on 2026-12-13, restates every
missing thing as an Expressive concept from what already
exists and accepts the graphic loss explicitly: no custom
component is built, ever, in this cycle, and the custom
fallback in FR-013 and FR-016 is removed. The third amendment
is a plan-phase correction to confirm in ratification of the
amendment, not a reopening of the ratification. Q-007 stays
open: who bumps the pin on the next `material_ui` release is
still undecided, and this plan records it as open question
OQ-4 instead of deciding it.

ADR `0008` is not opened in this cycle. Amendment 2 withdrew
the owned-surface exception: the decision table finds a native
alternative or no use case for every missing component, so this
cycle builds zero custom components and needs no Principle V
exception (spec FR-016). Amendment 3 (plan phase) removes the
custom fallback entirely: if implementation overturns a table
row, the row is restated as an Expressive concept from what
exists — it is not built custom, and ADR `0008` does not open
for it. The plan phase verified every table row below and
overturned none.

## Resolved verifications

The spec deferred six checks to the plan phase. All six are
resolved here, against the `material_ui 1.13.0` source in the
pub cache and a trial resolution of Vigor's own lockfile.
Nothing below is asserted; each item names the file read and
the outcome.

### V-1 — TextButton has no StyleVariant (spec Q-005)

`TextButtonThemeData` (`material_ui-1.13.0/lib/src/
text_button_theme.dart:38-51`) has one field only: `style`.
Zero matches for `variant` in `text_button.dart` and
`text_button_theme.dart`. `StyleVariant` is defined in
`theme_data.dart:200` (`material3`, `material3Expressive`)
and is consumed per-theme by Filled, Elevated, Outlined,
and IconButton through `*Theme.variantOf(context)`.
Outcome: the themed official `TextButton` from Story 6 is
the implementation. No variant is set, no custom widget
is built. The plan phase does not need to re-verify this.

### V-2 — The seven loading-indicator shapes are all in MaterialShapes (spec, Story 6)

No named seven-shape sequence exists in `material_ui`
`1.13.0`: zero matches for `loading` in
`material_shapes.dart`. The canonical Compose sequence,
`LoadingIndicatorDefaults.IndeterminateIndicatorPolygons`,
is `softBurst, cookie9Sided, pentagon, pill, sunny,
cookie4Sided, oval` — verified against two independent
ports of Compose `LoadingIndicator.kt` (frust.dev
`loading_indicator.rs`, petal-anontokyo loading
indicator), which agree on the order and on the
choreography. All seven exist as named members of
`MaterialShapes` (`material_shapes.dart:51-362`, 35
members in `MaterialShapes.all`). The determinate
sequence is `circle` to `softBurst`, also present.
Choreography: one morph every 650 ms, spring damping
0.6 / stiffness 200, +90 degrees per morph, one full
turn every 4666 ms.
Outcome: no approximation is needed. The implementation
writes the seven-shape list literally in
`AdaptiveLoadingIndicator` and names the Compose source
in a comment. The gap the spec feared does not exist.

### V-3 — Emphasized weights per role, no w800 gap (spec FR-014)

The emphasized scale is not shipped as a token set in
`material_ui` `1.13.0`: zero matches for `emphasized`
in `typography.dart`. The scale is therefore implemented
in `VigorTypography` (Phase 3). The weights below are
verified against the token port of Compose
`TypeScaleTokens.kt` (m3e.kyralabs.dev foundations
typography, values table): sizes and line heights are
identical to baseline, only weight and tracking change.

| Role            | Size/line | Baseline weight | Emphasized weight | Emphasized tracking |
| --------------- | --------- | --------------- | ----------------- | ------------------- |
| display-large   | 57/64     | 400             | 500               | 0                   |
| display-medium  | 45/52     | 400             | 500               | 0                   |
| display-small   | 36/44     | 400             | 500               | 0                   |
| headline-large  | 32/40     | 400             | 500               | 0                   |
| headline-medium | 28/36     | 400             | 500               | 0                   |
| headline-small  | 24/32     | 400             | 500               | 0                   |
| title-large     | 22/28     | 400             | 500               | 0                   |
| title-medium    | 16/24     | 500             | 700               | 0.15                |
| title-small     | 14/20     | 500             | 700               | 0.1                 |
| body-large      | 16/24     | 400             | 500               | 0.15                |
| body-medium     | 14/20     | 400             | 500               | 0.25                |
| body-small      | 12/16     | 400             | 500               | 0.4                 |
| label-large     | 14/20     | 500             | 700               | 0.1                 |
| label-medium    | 12/16     | 500             | 700               | 0.5                 |
| label-small     | 11/16     | 500             | 700               | 0.5                 |

Rule: baseline 400 becomes 500, baseline 500 becomes 700. The heaviest emphasized weight is 700. Brand fonts
ship 400, 500, 600, and 700 for SpaceGrotesk, Inter, and
JetBrains Mono, so every emphasized role is covered and
no role requires weight 800. One secondary source
(mcpfield skill) claims display-large 700 and
label-large 800; it contradicts the Compose tokens and
is not followed. Compose marks its emphasized block
provisional (`TypeScaleTokens.kt` L249), so the table
is re-checked at each pin bump. The `opsz` and `ROND`
variable axes stay unavailable: the brand fonts are
static TTF files, and no Material source specifies
values for them.

### V-4 — Third-party packages on the old import, and the bridge (spec FR-003)

Sweep of all 184 lock entries at their locked versions:
every `lib/` directory in the pub cache was grepped for
`package:flutter/material.dart`. Two packages read the
theme and need the bridge; the rest import the old path
for base widget types only and need no bridge.

Bridge needed (they call `Theme.of` / read theme data):

- `flutter_markdown 0.7.7+1`, 5 files
  (`lib/src/style_sheet.dart`, `widget.dart`,
  `builder.dart`, `_functions_io.dart`,
  `_functions_web.dart`): `Theme.of` 7 times,
  `ThemeData` 6 times. Vigor renders `Markdown` in
  `app/lib/screens/training_details_screen.dart:650`.
- `octo_image 2.1.2`, 5 files: `CircularProgressIndicator`
  4 times, `Icons.error` 3 times, in placeholders and
  progress indicators. Vigor reaches it through
  `CachedNetworkImage` at `app/lib/screens/
main_navigation.dart:89`, `app/lib/screens/
shared_training_screen.dart:295`, `app/lib/screens/
profile_screen.dart:223`, and `app/lib/widgets/
cached_exercise_image.dart:47`.

No bridge needed for correctness (base widget types
only, no `Theme` / `MaterialLocalizations` read):

- `google_sign_in 7.2.0` (`lib/widgets.dart`),
  `google_sign_in_web 1.1.3` (2 files),
  `webview_flutter 4.14.1`,
  `webview_flutter_platform_interface 2.15.1` (4 files),
  `carp_serializable 3.0.0`, `image_picker_for_web
3.1.1`, `nested 1.0.0`, `leak_tracker_flutter_testing
3.0.10` (test-only).
- `url_launcher_web 2.4.3` (`lib/src/link.dart`,
  one `ElevatedButton`): Vigor does not render the
  `Link` widget, so no bridge subtree exists for it.
- `webview_flutter_android 4.14.1` and
  `webview_flutter_wkwebview 3.27.2` (`AlertDialog`
  references): the references are JavaScript-alert
  plumbing in the platform controllers, not rendered
  widgets. Implementation confirms during the visual
  check that a JavaScript alert renders; if it renders
  with the fallback theme, it is recorded as a known
  gap, not fixed by wrapping Vigor code.

`MaterialUiCompatibilityBridge`
(`material_ui-1.13.0/lib/src/migration_utility.dart:75`)
maps the parent modern `ThemeData` into a legacy
`ThemeData` and overrides legacy `Localizations`
delegates, so legacy widgets resolve `legacy.Theme.of`
and `legacy.MaterialLocalizations.of`. It is
`@Deprecated`: a temporary migration utility, to be
removed in a future release. Phase 1 wraps the two
theme-reading subtrees only (Markdown site, and the
four `CachedNetworkImage` sites through one shared
wrapper in `cached_exercise_image.dart` plus the three
direct sites). It does not wrap the app: FR-003 forbids
wrapping Vigor code as a permanent shim, and the bridge
is temporary by definition. Fallback rule: if any
legacy widget outside the wrapped subtrees renders with
the fallback theme during the visual checks, the
implementation escalates to the app-wide
`MaterialApp.builder` placement the package recommends
and records the deviation in the PR description.

### V-5 — Connected ButtonGroup composition (spec Story 6)

`SegmentedButton` has no variant: zero `variant`
matches in `segmented_button.dart` and
`segmented_button_theme.dart`. The composition is
verified possible from official parts only:
`FilledButton.tonal` / `OutlinedButton` with
`StyleVariant.material3Expressive`, plus
`ButtonStyle.shape` as a `WidgetStateProperty` that
resolves to `MaterialShapeBorder` (`material_ui-1.13.0/
lib/src/material_shape_border.dart:28`, constructor
`MaterialShapeBorder({required shape, side, squash})`,
an `OutlinedBorder` that lerps between shapes).
Per-position corner morph (outer corners round, inner
corners square on selection), 2dp spacing between
items, and selection-required handling done manually
(ignore a tap on the already-selected item when the
group is single-select required). The three sites are
`app/lib/utils/exercise_modal.dart:134`,
`app/lib/widgets/training_generation_modal.dart:505`
and `:1775` (line numbers shifted by the cycle 014
merge; the spec's 452/1687 are stale). The exact
per-position polygon set is fixed in implementation
and pinned by a widget test (selection morphs corners
on a spring, 2dp spacing, required selection cannot
be cleared).

### V-6 — Resolution with Flutter 3.47.0 / Dart 3.13.0 (spec NFR-001)

Verified by trial resolution, not by reading the
constraint: `material_ui: 1.13.0` was added to a copy
of Vigor's `pubspec.yaml` plus `pubspec.lock`, and
`flutter pub get` ran with Flutter 3.47.0 / Dart
3.13.0. The lock diff is exactly one dependency:
`material_ui` transitive `1.6.0` becomes direct
`1.13.0`. `cupertino_ui` stays `1.0.2` (satisfies
`^1.0.0`), `intl` stays `0.20.3`, `material_color_utilities`
stays `0.13.0`. No toolchain upgrade, no SDK range
change (`sdk: ^3.8.0` admits Dart 3.13.0).

## New findings from the plan phase

Two findings change how FR-009 reads in Flutter.
Neither overturns a decision-table row, so ADR `0008`
stays closed, but both narrow what the implementation
can promise.

### F-1 — There is no MotionScheme switch in material_ui 1.13.0

(Amendment 2026-12-13 (plan phase): decided behavior, not a
limitation to work around)

`ThemeData` has no `motionScheme` field (zero matches
in `theme_data.dart`); there is no `MotionScheme` class
in the package. Unlike Compose, Flutter has no
app-wide expressive-motion default. The expressive
variant is per-component-theme: each button reads
`*Theme.variantOf(context)` and switches to its
`*DefaultsM3E` token set (`elevated_button.dart:512`,
`filled_button.dart:555`). `Springs` (`generated/
motion_defaults_m3e.g.dart:45`, standard and expressive
spatial/effects `SpringDescription`s) exists for
app-owned animations through `SpringSimulation`.
Consequence: FR-009 is implemented per site, not by
one flag — component themes with the variant, plus
`Springs.expressive*` in Vigor-owned animations
(Phase 5). Navigation transitions keep
`FadeForwardsPageTransitionsBuilder`, the Android
default in the package; there is no expressive spring
page-transition builder in `1.13.0`. That is the
decided behavior (OQ-1, resolved by Amendment
2026-12-13 (plan phase)): the Expressive concept for
navigation is the emphasized selected destination and
indicator, not a spring transition. No spring page
transition is built, and ADR `0008` does not open
for one. See open question OQ-1, now resolved below.

### F-2 — Button press morph is a tween, not a spring

(Amendment 2026-12-13 (plan phase): decided behavior, not a
limitation to work around)

`ButtonStyleButton` interpolates press-state style
changes through `AnimatedTheme` with
`ButtonStyle.animationDuration` (`button_style_button.
dart:476-636`); no `SpringSimulation` exists in the
button or ink code. The variant supplies expressive
shapes, sizes, and spacing; the morph between them is
a timed tween. Story 2 scenario 4 ("shape morphs on a
spring") is therefore not delivered by the variant
alone. That is the decided behavior (OQ-2, resolved by
Amendment 2026-12-13 (plan phase)): the tweened morph
is the Expressive concept for a button press, and the
spring press morph is an accepted loss. No custom
press animation is built, and ADR `0008` does not open
for one. Spring physics apply to Vigor-owned
animations: the loading indicator, the progress value
animation, and the ButtonGroup selection morph, all
driven by `Springs` tokens.

## Open questions

- OQ-1: Navigation transitions. **Resolved by Amendment
  2026-12-13 (plan phase).** Keep `FadeForwards`, the
  Android default, and express navigation through the
  emphasized selected destination and the indicator, not
  through spring transitions. The recommendation in the
  previous version of this plan is now the decision: no
  spring page transition is built, and ADR `0008` does
  not open for one. Story 3 scenario 6 in the spec is
  updated to match.
- OQ-2: Button press morph. **Resolved by Amendment
  2026-12-13 (plan phase).** Accept the tweened morph —
  the visible shape change is there — and reserve springs
  for Vigor-owned animations. The recommendation in the
  previous version of this plan is now the decision: no
  custom press animation is built, and ADR `0008` does
  not open for one. Story 2 scenario 4 in the spec is
  updated to match: the morph is tweened, and the spring
  press morph is an accepted loss.
- OQ-3: Bridge placement. **Resolved 2026-12-13 by Davide.**
  Subtree-first is confirmed as implemented (the `Markdown`
  site and the four image sites). The app-wide
  `MaterialApp.builder` fallback applies only if a legacy
  widget outside those subtrees renders with the fallback
  theme, and that case opens a bugfix, not a silent rule
  change.
- OQ-4 (spec Q-007): Who bumps the exact `1.13.0`
  pin on the next `material_ui` release — **resolved
  2026-12-13 by Davide, amended the same day after the
  deploy: Dependabot bumps it, minor and patch grouped
  weekly with automerge on green, major releases as
  separate PRs. Tiro checks each bump (changelog, exact
  pin, analyze and tests, CI green) and flags any official
  component replacing a native-alternative composition or
  any change to the Expressive defaults.**

## Phase 1 — Dependency and mechanical migration

- `app/pubspec.yaml` gains `material_ui: 1.13.0`
  exact, no caret (FR-001). `flutter pub get`
  resolves the lock with the single change verified
  in V-6. No other dependency moves.
- `dart fix --apply --code=migrate_design_widgets`
  rewrites all 64 imports of
  `package:flutter/material.dart` under `app/lib` to
  `package:material_ui/material_ui.dart` (FR-002).
  Count afterwards: zero old imports, 64 new imports.
  Any file `dart fix` misfires on is fixed by hand in
  this phase and listed in the PR description.
- `app/lib/main.dart:136`: the localization delegates
  move to `material_ui` — `GlobalMaterialLocalizations`
  is imported from `material_ui`, not from
  `flutter_localizations` (FR-004). The generated
  localizations are regenerated with `flutter gen-l10n`
  if the migration requires it, and the output is
  committed. Both `MaterialApp` instances migrate:
  `StorageErrorApp` (`main.dart:54`) and `VigorApp`
  (`main.dart:130`).
- Bridge subtrees (V-4): wrap the `Markdown` site
  (`training_details_screen.dart:650`) and the four
  `CachedNetworkImage` sites in
  `MaterialUiCompatibilityBridge`. The image sites
  share one wrapper: `cached_exercise_image.dart`
  wraps its own image, and the three direct sites
  (`main_navigation.dart:89`,
  `shared_training_screen.dart:295`,
  `profile_screen.dart:223`) wrap theirs at the call
  site. No bridge anywhere else. No app-wide builder
  unless the V-4 fallback rule triggers.
- This phase changes no look: the migration alone
  renders every screen as before. `flutter analyze`
  clean, `flutter test` green, CI green before the
  next phase starts.

## Phase 2 — Expressive variant on the button themes

- `VigorTheme` (`app/lib/design/vigor_theme.dart`)
  sets `variant: StyleVariant.material3Expressive` on
  the filled (`_filledButtonTheme`), elevated
  (`_elevatedButtonTheme`), outlined
  (`_outlinedButtonTheme`), and icon button themes
  (FR-005). `IconButtonThemeData` gains the same
  variant; today the file defines no icon button
  theme, so one is added next to the other three.
- The explicit `shape: RoundedRectangleBorder
(borderRadius: VigorRadius.button)` (8dp) is
  removed from the four button `styleFrom` calls.
  Rationale, recorded here: an explicit shape in
  `style` overrides the M3E defaults, so keeping it
  pins every button to 8dp and defeats the expressive
  shape and its morph. This is the plan-phase
  justification FR-005 asks for. Colors
  (persimmon/indigo), padding
  (`VigorSpacing.buttonPadding`), and `textStyle`
  (`VigorTypography.label`, emphasized in Phase 3)
  stay in `styleFrom`.
- `sizeVariant: ButtonSizeVariant.medium` and
  `shapeVariant: ButtonShapeVariant.round` are set in
  each button theme style. The package default size
  is small (`filled_button.dart`, `elevated_button.
dart` fall back to `ButtonSizeVariant.small`);
  Vigor buttons today are large-padded primary
  actions, so medium matches the current look.
  The visual check in Phase 7 confirms per type;
  if medium reads wrong, the size is corrected in
  this phase, not by changing the variant.
- `TextButton` (FR-006, V-1): no variant exists, so
  `_textButtonTheme` becomes the themed official
  `TextButton` from Story 6 — `styleFrom` with
  emphasized label type (Phase 3), persimmon/indigo
  foreground, pill shape via `MaterialShapeBorder`,
  and state-dependent shape through
  `WidgetStateProperty.resolveWith`. No custom
  widget. `AdaptiveTextButton`
  (`app/lib/widgets/adaptive/adaptive_button.dart:117`,
  `TextButton` at `:161`) and `AdaptiveIconButton`
  (`:170`) pick the themes up with no code change.
- The funnel holds: `AdaptiveButton`
  (`adaptive_button.dart:89,98`, `FilledButton`) and
  the one `ElevatedButton.icon`
  (`app/lib/screens/shared_training_screen.dart:265`)
  need no edits beyond the theme. iOS keeps the
  Liquid Glass branch untouched (FR-010).

## Phase 3 — Emphasized type scale on the brand fonts

- `VigorTypography` (`app/lib/design/tokens.dart`)
  gains one emphasized style per M3 role in the V-3
  table, as named constants next to the baseline
  styles (for example `displayEmphasized`,
  `headlineEmphasized`, `titleEmphasized`,
  `bodyLargeEmphasized`, `labelEmphasized`), each
  with the baseline size and line height, the
  emphasized weight, and the emphasized tracking.
  Sizes and line heights never change, so swapping a
  token never reflows a layout. No font file changes:
  the emphasized weights (500 and 700) are already
  shipped for all three families.
- `_textTheme` in `VigorTheme` maps the M3 roles to
  the baseline styles as today. Emphasized styles
  are applied where the spec calls for emphasis, not
  by changing the theme default: selected navigation
  destination label (`_navigationBarTheme`, today
  `FontWeight.w600` — becomes the emphasized label
  weight 700), selected list and menu items, primary
  button labels (Phase 2 `textStyle`), and the
  ButtonGroup selected item (Phase 4). Body text
  stays baseline.
- A unit test asserts the V-3 table: every emphasized
  style has the baseline size and line height, weight
  500 or 700, and no style requires weight 800.
  The test fails if a future token change introduces
  a weight the brand fonts do not ship.

## Phase 4 — Native alternatives

- Connected ButtonGroup (V-5): the three
  `SegmentedButton` sites become one shared
  composition, a row of toggle-style buttons built
  from `FilledButton.tonal` (selected) and
  `OutlinedButton` (unselected) with
  `StyleVariant.material3Expressive`, `ButtonStyle.
shape` resolving per position to a
  `MaterialShapeBorder`, 2dp spacing, and manual
  selection-required handling. The composition lives
  next to the code it serves, in
  `app/lib/widgets/` as a shared widget used by all
  three sites (`exercise_modal.dart:134`,
  `training_generation_modal.dart:505,1775`), so the
  three sites cannot drift apart. A widget test
  pins the selection morph, the 2dp spacing, and the
  required-selection rule.
- Linear progress: the two determinate sites
  (`app/lib/screens/home_page.dart:795`, calibration
  fraction; `app/lib/widgets/timer/
inline_timer_section.dart:71`, timer progress) keep
  the standard `LinearProgressIndicator` with the
  expressive flat shape from
  `_progressIndicatorTheme` and value changes
  animated on `Springs.expressiveDefaultSpatial`.
  No sine wave is drawn (accepted loss, Amendment
  2026-12-13 (plan phase): flat expressive progress is
  the concept; the wave is dropped).
  The 8 files with indeterminate circular progress
  keep using `AdaptiveLoadingIndicator` (next item),
  not the circular indicator directly.
- Loading indicator: `AdaptiveLoadingIndicator`
  (`app/lib/widgets/adaptive/adaptive_loading.dart`)
  is rebuilt internally from official tokens only.
  The Material branch (non-iOS) morphs through the
  seven shapes of V-2 in order, one morph every
  650 ms on the loading spring (damping 0.6,
  stiffness 200, from `Springs`), +90 degrees per
  morph, one full turn every 4666 ms, primary color
  from the theme. The determinate path (`value`
  non-null) morphs `circle` to `softBurst` by value.
  The iOS Liquid Glass branch keeps the circular
  indicator unchanged. Under reduced motion the
  indicator holds its first shape and does not
  rotate or morph (FR-009 fallback). A widget test
  pins the seven-shape sequence and the reduced
  motion still frame.
- `TextButton` themed alternative: done in Phase 2;
  this phase verifies it renders at the dialog
  action site (`app/lib/widgets/adaptive/
adaptive_dialog.dart:148`) and the
  `AdaptiveTextButton` call sites.
- Not needed, verified absent: no standard
  ButtonGroup, no floating toolbar, no FAB menu, and
  no wavy circular progress are introduced. The
  three timer FABs (`app/lib/widgets/timer/
timer_controls.dart:27,38,49`) stay always visible
  as primary controls. A grep in Phase 7 confirms
  none of the four exists.

## Phase 5 — Motion scheme and the Seijaku amendment

- `VigorAnimation` (`app/lib/design/tokens.dart:354`)
  gains the expressive spring specs alongside the calm
  curves, and its comment at `:363` ("no bounce curve
  — violates Seijaku") is replaced by the amended rule
  (FR-015): overshoot is allowed on every Material
  surface, never on color or opacity, never under
  reduced motion. The calm curves (`easeOut`,
  `easeOutCubic`, `easeInCubic`, 150/300/500 ms)
  stay for the standard-scheme fallback and for iOS
  Liquid Glass. A helper in `VigorAnimation` exposes
  the `Springs` tokens as `SpringSimulation`
  builders (expressive default/fast/slow spatial,
  expressive effects), so call sites name a token
  instead of hand-rolling stiffness and damping.
- Effect specs (color, opacity) use critically damped
  springs (`Springs.expressiveDefaultEffects` and its
  fast/slow variants) everywhere, in both schemes.
  No effect animation overshoots.
- Reduced motion: every expressive animation reads
  `MediaQuery.disableAnimations` (the platform
  reduced-motion setting) and falls back to the
  standard scheme or no motion. The loading
  indicator, the ButtonGroup morph, and the progress
  value animation each carry the gate. A widget test
  asserts the gate per animation.
- Navigation transitions: `FadeForwards` stays the
  Android default (F-1, OQ-1 resolved by Amendment
  2026-12-13 (plan phase)). This cycle builds no spring page transition.

## Phase 6 — Tests

- Widget tests next to the code they cover:
  button themes (each of the four types renders the
  expressive variant with the theme colors, light
  and dark); the ButtonGroup composition (selection
  morph, 2dp spacing, required selection); the
  loading indicator (seven-shape sequence, reduced
  motion still frame); the progress value animation
  (springs, no wave); the reduced-motion gate per
  animation; the emphasized type table (V-3).
- Existing tests keep passing with no changes to
  non-test code to satisfy a test. Coverage stays at
  or above 90% (NFR-002).

## Phase 7 — Verification

- `dart format` applied, `flutter analyze` clean,
  `flutter test` green, CI green. The CI rollup is
  fully checked: the app jobs pass, never `skipping`
  on a touched path.
- Visual checks, per type, light and dark, on
  Android and on web: Filled, Filled tonal,
  Elevated, Outlined, IconButton, TextButton —
  each pressed once, shape morph and colors read
  against the theme (persimmon primary, indigo
  secondary, indigoLight dark primary). The
  ButtonGroup at all three sites, the loading
  indicator, the linear progress at both sites,
  a list, a form, a dialog, and the navigation bar
  — each rendered once, expressive treatment read
  against Story 3.
- Counts: zero `package:flutter/material.dart`
  imports under `app/lib`; zero standard ButtonGroup,
  floating toolbar, FAB menu, or wavy circular
  progress in the app; `material_ui 1.13.0` in the
  lock.
- Manual check on device: Davide verifies on Android
  and web that every Material surface reads
  expressive and that iOS still renders Liquid Glass
  with no Expressive styling on a glass surface.
  Reduced motion enabled on device: no element
  overshoots.
- Known pre-existing reds are out of scope for this
  cycle.

## Tree

```text
specs/
└── 015-material-ui-expressive/
    ├── spec.md  # Ratified 2026-12-13 as-is, two amendments
    ├── plan.md  # this plan
    └── tasks.md # tasks of this cycle (next step, not this one)
app/
├── pubspec.yaml        # material_ui: 1.13.0 exact
├── pubspec.lock        # material_ui 1.6.0 -> 1.13.0, nothing else moves
├── lib/
│   ├── main.dart       # delegates to material_ui; bridge decision (OQ-3)
│   ├── design/
│   │   ├── tokens.dart # VigorTypography emphasized styles; VigorAnimation springs + amended Seijaku rule
│   │   └── vigor_theme.dart # variant on 4 button themes; TextButton themed; icon button theme added
│   ├── theme/
│   │   └── material_you_theme.dart # unchanged delegation to VigorTheme
│   ├── widgets/
│   │   ├── adaptive/
│   │   │   ├── adaptive_button.dart # no change (themes carry the variant)
│   │   │   └── adaptive_loading.dart # 7-shape morphing indicator
│   │   ├── button_group.dart # NEW shared connected ButtonGroup composition
│   │   ├── cached_exercise_image.dart # CachedNetworkImage bridge subtree
│   │   ├── training_generation_modal.dart # SegmentedButton -> ButtonGroup (2 sites)
│   │   └── timer/
│   │       └── timer_controls.dart # no change (3 FABs stay)
│   ├── utils/
│   │   └── exercise_modal.dart # SegmentedButton -> ButtonGroup
│   └── screens/
│       ├── training_details_screen.dart # Markdown bridge subtree
│       ├── main_navigation.dart # CachedNetworkImage bridge subtree
│       ├── shared_training_screen.dart # CachedNetworkImage bridge subtree
│       └── profile_screen.dart # CachedNetworkImage bridge subtree
└── test/
    └── (widget tests next to the code they cover)
```
