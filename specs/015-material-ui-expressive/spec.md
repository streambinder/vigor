# Cycle 015: material_ui with Material 3 Expressive everywhere (Expressive 100%)

**Feature Branch**: `feat/material-ui-expressive`

**Created**: 2026-12-13

**Status**: Ratified by Davide on 2026-12-13.

**Ratification 2026-12-13**: Davide ratified the spec as-is
("Ratifico la spec 015, vai al plan"). The ratification confirms
the interpretations of both amendments: Expressive 100% on every
Material surface; native-alternative-first with zero custom
components in this cycle; the Seijaku no-bounce rule amended for
Material surfaces; the emphasized type scale on the brand fonts;
iOS Liquid Glass out of scope (the Q-001 assumption is confirmed
by this ratification as-is); the exact pin `material_ui 1.13.0`.
Q-007 closed 2026-12-13 by Davide, amended the same day after
the deploy: Dependabot bumps the pin, minor and patch grouped
weekly with automerge on green, major releases as separate PRs.
Tiro's checks on each `material_ui` bump: the changelog, the
exact pin in `pubspec.yaml` and the lock, analyze and tests, CI
green. He flags it if a release adds an official component that
replaces one of this cycle's native-alternative compositions, or
changes the Expressive defaults. OQ-3 closed the same day: subtree-first bridge placement is
confirmed as implemented, and the app-wide `MaterialApp.builder`
fallback applies only if a legacy widget outside those subtrees
renders with the fallback theme, in which case a bugfix opens.

**Amendment 2026-12-13 (specify phase)**: Davide: "Adatta tutto a
linee guida expressive, voglio essere expressive 100%". The
amendment re-scopes the cycle from "Expressive where it exists"
to Expressive on every Material surface. Every point below is
an interpretation of that direction, to ratify, not a fact:
the Expressive variant, `Springs`, and `MaterialShapes` apply
everywhere Material applies; the missing components are built
custom in-house on the official tokens, never awaited and
never taken from a third-party package; the emphasized type
scale applies to the brand fonts; the Seijaku no-bounce rule
is amended for Material surfaces; iOS Liquid Glass stays out
of scope as an assumption to confirm in ratification. The
original hero-only scope stays in the history of this file
and in the rejected alternatives, each marked as overturned
by this amendment.

**Amendment 2026-12-13 (specify phase, 2)**: Davide: "dove non abbiamo componenti custom, cerchiamo alternative Expressive-native". The amendment re-scopes Story 6 and FR-013 from "build the missing components custom in-house" to "native alternative first, custom only where no native alternative covers the use case". Native alternative means a component already present in official `material_ui` `1.13.0`, or a composition of official components plus official tokens (`StyleVariant`, `Springs`, `MaterialShapes`) that covers the same use case with the same expressive effect. Custom in-house stays only where no native alternative covers the use case, with a per-component justification. Third-party packages stay excluded. Waiting for a later official release stays excluded as the main strategy. Every point below is an interpretation of that direction, to ratify, not a fact. Renumbering: this spec was renumbered from 012 to 015 on 2026-12-13 — 012 is occupied twice on master (background-generation and decision-reasons-in-summary), 014 is taken by the sticky-prompt spec in flight, 015 is free.

**Amendment 2026-12-13 (plan phase)**: Davide: "tutto quello che
manca, trasformiamolo in concetti Expressive, non mi interessa di
perdere feature grafiche". Every missing thing in `material_ui`
`1.13.0` against the true Expressive component is restated as an
Expressive concept built from what already exists: official
components plus the official tokens (`StyleVariant`, `Springs`,
`MaterialShapes`). The graphic fidelity loss against the true
component is accepted explicitly. It is not a gap to close, not
a custom component to build, not a third-party package to add,
and not a later official release to wait for. The decision
table below is rewritten in that form: its "Fidelity loss"
column becomes "Accepted loss", one Expressive concept per row.
The custom fallback in FR-013 and FR-016 is removed: if
implementation overturns a table row, the row is restated as a
new Expressive concept from what exists, never built custom.
The spec stays Ratified. This amendment is a plan-phase
correction to confirm in ratification of the amendment, not a
reopening of the ratification. Every point below is an
interpretation of that direction, to confirm, not a fact.

**Input (amendment 2026-12-13, plan phase)**: User description: "tutto quello che manca, trasformiamolo in concetti Expressive, non mi interessa di perdere feature grafiche".

**Input (amendment 2026-12-13, 2)**: User description: "dove non abbiamo componenti custom, cerchiamo alternative Expressive-native".

**Input**: User description: "Parti da material_ui ufficiale con Expressive dove c'è già, ispirandosi all'estetica di Oto Music. Seed Vigor invariati: persimmon/indigo. Solo fase specify, nessun codice, nessun commit, nessuna PR.

**Input (amendment 2026-12-13)**: User description: "Adatta tutto a linee guida expressive, voglio essere expressive 100%".

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays
a draft until Davide ratifies it. No code changes in this step.

Vigor is a Flutter app. It renders Material Design on Android, web,
and every non-iOS platform. It renders Liquid Glass on iOS only.
The Material theme lives in one place, `VigorTheme`
(`app/lib/design/vigor_theme.dart`). The app entry point uses it
in two `MaterialApp` instances (`app/lib/main.dart`).

Oto Music is the inspiration only. Oto Music is an Android-only
offline music player (`com.piyush.music`). Its listing states that
it follows the latest material design guidelines. It offers an
Editorial Blur theme, a changeable accent color, an AMOLED theme,
animated icons, and several Now Playing themes. This cycle copies
no Oto Music asset and no Oto Music code. It copies the pattern:
tonal color, one hero per screen, calm lists, lively motion only
where the user acts. (Amendment 2026-12-13: the "one hero per
screen, calm lists" pattern is superseded. Expressive applies
to every Material surface. The Oto reference stays inspiration
only.)

### Investigation on real data

#### material_ui, current state (verified 2026-12-13)

- `material_ui` is the official Flutter Material UI library. It is
  the code decoupled from `package:flutter/material.dart` into the
  `flutter/packages` repository.
- Latest version is `1.13.0`. It was published on 2026-12-07.
  Its pubspec requires Dart `^3.13.0` and Flutter `>=3.47.0`.
  Its dependencies are `intl ^0.20.2`, `cupertino_ui ^1.0.0`,
  and `material_color_utilities ^0.13.0`.
- The import is `package:material_ui/material_ui.dart`.
  The migration command is
  `dart fix --apply --code=migrate_design_widgets`.
  The command rewrites imports from
  `package:flutter/material.dart` to
  `package:material_ui/material_ui.dart`.
- `MaterialUiCompatibilityBridge` bridges `ThemeData` and
  `MaterialLocalizations` for third-party packages that still
  import `package:flutter/material.dart`. It wraps the app in
  `MaterialApp.builder`, or wraps a single legacy subtree.
- The changelog lists Material 3 Expressive support for
  `FilledButton` and `FilledButton.tonal`, `ElevatedButton`,
  `OutlinedButton`, and `IconButton`. Each gains a selectable
  state and a `*Theme.variantOf` accessor. The fallback is
  `StyleVariant.material3` when no variant is set.
- The changelog lists `StyleVariant`, the enum that defines the
  Material 3 and Material 3 Expressive style variants.
- The changelog lists `Springs`, the Material 3 Expressive spring
  tokens for the standard and expressive motion schemes.
- The changelog lists `MaterialShapes`, `MaterialShapeBorder`,
  `RoundedPolygon`, and `CornerRounding`. `MaterialShapeBorder`
  morphs between shapes when lerped. An example morphs through
  `MaterialShapes.all`.
- The changelog lists no Material 3 Expressive entry for
  `TextButton`. Its only `TextButton` entry fixes documentation.
  The plan phase must check whether `TextButtonTheme` accepts
  a `StyleVariant` in `1.13.0` before it claims Expressive
  support for text buttons. (Amendment 2026-12-13 (plan
  phase): plan V-1 checked it in the `1.13.0` source — no
  `StyleVariant` support. The themed official `TextButton`
  is the implementation; the missing spring press morph is
  an accepted loss.)

#### What official material_ui does not have yet (verified 2026-12-13)

- The API index of `material_ui` latest (9,384 lines, read on
  2026-12-13) contains zero matches for `ButtonGroup`,
  `FloatingToolbar`, `FabMenu`, `LoadingIndicator`, and `Wavy`.
  These Material 3 Expressive components are absent from the
  official package.
- `SegmentedButton` is present. It is a standard component, not
  an Expressive ButtonGroup. Vigor uses it in 3 places in 2 files
  (`app/lib/utils/exercise_modal.dart`,
  `app/lib/widgets/training_generation_modal.dart`).
- `FloatingActionButton` is present. It is a standard component,
  not a FAB menu. Vigor uses it in 3 places, all in
  `app/lib/widgets/timer/timer_controls.dart`.
- `LinearProgressIndicator` and `CircularProgressIndicator` are
  present. They are standard components, not wavy variants.
  Vigor uses them in 8 files.
- Third-party packages do ship the missing components
  (`expressive_ui_kit`, `material_expressive_ui`, `expressive_m3`,
  `m3e_core`). Davide chose the official package. No third-party
  design package enters this cycle.

#### Vigor compatibility (verified 2026-12-13)

- Local Flutter is `3.47.0` stable. Local Dart is `3.13.0`.
  CI pins Flutter `3.47.0` in `push.yml`.
  The `material_ui` floor is met exactly. No Flutter upgrade
  is needed. Any Flutter older than `3.47.0` fails `pub get`.
- `app/pubspec.yaml` sets `environment: sdk: ^3.8.0`. That range
  admits Dart `3.13.0`. No SDK range change is needed.
- `material_ui` is absent from `app/pubspec.yaml`.
  It is already present in `app/pubspec.lock` as a transitive
  dependency at `1.6.0`. The lock already satisfies every other
  `1.13.0` constraint: `intl 0.20.3`, `cupertino_ui 1.0.2`,
  `material_color_utilities 0.13.0`. The only dependency change
  is `material_ui` from transitive `1.6.0` to direct `1.13.0`.

#### Vigor audit (verified 2026-12-13)

- 64 files under `app/lib` import `package:flutter/material.dart`.
  The migration rewrites all 64 imports. No file keeps the old
  import.
- `FilledButton`, `ElevatedButton`, and `OutlinedButton` appear
  in 3 files only: `app/lib/design/vigor_theme.dart`,
  `app/lib/widgets/adaptive/adaptive_button.dart`, and
  `app/lib/screens/shared_training_screen.dart`.
- Direct constructor calls are 3 in 2 files: `FilledButton` twice
  in `adaptive_button.dart:89,98`, and `ElevatedButton.icon` once
  in `shared_training_screen.dart:265`. The theme file sets the
  button themes with `styleFrom`, not with constructors.
- `AdaptiveButton` is the funnel for primary buttons. It has 9
  call sites. `AdaptiveIconButton` and `AdaptiveTextButton` have
  15 call sites together. `TextButton` and `IconButton` appear
  directly in 19 files.
- `VigorTheme` sets `useMaterial3: true`. It builds a manual
  `ColorScheme`, not `ColorScheme.fromSeed`. Primary is indigo
  (`0xFF2B4C5D`). Secondary is persimmon (`0xFFE65D38`). Dark
  primary is indigoLight (`0xFF5A9ABF`). `MaterialYouTheme`
  (`app/lib/theme/material_you_theme.dart`) declares a persimmon
  seed and an indigo accent, then delegates to `VigorTheme`.
  The seed is a declaration. The manual scheme is the truth.
- `VigorTheme` defines button themes for elevated, filled, text,
  and outlined buttons. All use `VigorRadius.button`, which is
  8 dp. All filled and elevated buttons use persimmon with white
  text. The Expressive variant is set on these four themes.
- `main.dart` builds two `MaterialApp` instances. `VigorApp`
  uses `VigorTheme.light` and `VigorTheme.dark` with
  `themeMode` from `ThemeProvider`. `StorageErrorApp` uses the
  same two themes with `ThemeMode.system`. Both migrate with
  the import rewrite.
- `main.dart` imports `GlobalMaterialLocalizations` from
  `package:flutter_localizations/flutter_localizations.dart`.
  The official migration guide moves that class to `material_ui`.
  The delegates change with the migration.
- `PlatformHelper.useLiquidGlass` is true on iOS only.
  `PlatformHelper.useMaterialYou` is true on Android, web, and
  every other non-iOS platform. The Material theme already
  covers web, not Android only.
- `VigorAnimation` (`app/lib/design/tokens.dart:354`) sets fast
  150 ms, medium 300 ms, slow 500 ms, with `easeOut`,
  `easeOutCubic`, and `easeInCubic` curves. Its comment states
  "no bounce curve — violates Seijaku". Expressive springs
  overshoot by design. The two rules collide on hero elements
  only. Lists and forms keep the calm curves. (Amendment
  2026-12-13: the collision is no longer hero-only. The
  amendment moves the collision to every Material surface and
  resolves it by amending the Seijaku rule there. See the
  amendment verification below and the conflicts section.)
- Typography is brand typography, not Expressive typography.
  Display is SpaceGrotesk. Body is Inter. Data is JetBrains
  Mono (`app/lib/design/tokens.dart`, `app/pubspec.yaml`).
  Expressive emphasized type must use these fonts, or the
  cycle must change the brand fonts. The default is to keep
  the brand fonts. (Amendment 2026-12-13: the default is
  confirmed and extended. The emphasized scale applies to
  the brand fonts on every Material surface. No font change.
  See the amendment verification below for what the brand
  fonts cannot do.)

#### Amendment 2026-12-13 — verification for Expressive 100% (verified 2026-12-13)

- Motion schemes, official guidance. The Material 3 motion
  overview states that Expressive is Material's recommended
  and opinionated motion scheme, for most situations,
  particularly hero moments and key interactions, and that
  Standard feels more functional and suits utilitarian
  products. The same guidance keeps the standard scheme as
  the default for utility UI: navigation transitions, form
  field states, list entries, dialogs, snackbars, and
  navigation bars. Expressive treatment should be earned,
  not defaulted to. Reading adopted by this amendment, to
  ratify: the expressive _motion scheme_ becomes the
  app-wide default at theme level, which the official
  theming guide supports (choosing the Expressive theme
  defaults every component to the expressive scheme).
  Applying expressive _treatment_ (overshoot, shape
  morphing, emphasized type) to every utility element is
  a deliberate deviation from the earned-only guidance.
  Effect specs (color and opacity) use critically damped
  springs and never overshoot, in both schemes. That part
  is not a deviation. It is the rule.
- Emphasized type, official scale. The emphasized scale
  keeps the sizes and line heights of the baseline scale
  and raises the weight: baseline 400 becomes 500, and
  baseline 500 becomes 700. Components do not use
  emphasized styles by default. Each swap from a baseline
  token to its emphasized token is explicit. The brand
  fonts ship as static TTF files in `app/assets/fonts/`,
  with weights 400, 500, 600, and 700 for SpaceGrotesk,
  Inter, and JetBrains Mono. No variable-font file ships.
  Consequence: weight emphasis works with the discrete
  weights already shipped. The `opsz` and `ROND`
  variable axes of the full emphasized scale are
  unavailable unless variable fonts are adopted. No
  weight 800 ships for any brand font. The plan phase
  must verify the exact emphasized weight per role
  against the official tokens. A role that requires 800
  is a gap the plan must name, not silently round down.
  (Amendment 2026-12-13 (plan phase): plan V-3 verified
  it — no role requires weight 800. The check is closed.)
- Seijaku, exact source. `VigorAnimation`
  (`app/lib/design/tokens.dart:354`) holds the comment
  "no bounce curve — violates Seijaku"
  (`app/lib/design/tokens.dart:363`). The amendment
  changes that rule for Material surfaces only. iOS
  Liquid Glass keeps it.
- Decision register, exact state. The register exists at
  `.specify/memory/decisions/`, in MADR format, with
  files `0001` through `0007`. The next decision is
  `0008`. The owned-surface exception in this amendment
  needs ADR `0008` in draft before implementation. This
  spec does not create it. The plan phase opens it.
  (Amendment 2026-12-13 (2): the exception is
  withdrawn — see conflict 2. ADR `0008` is not opened
  unless the plan phase overturns a decision-table row.
  Amendment 2026-12-13 (plan phase): withdrawn entirely.
  Overturning a row restates the concept; ADR `0008`
  never opens in this cycle.)

#### Amendment 2026-12-13 (2) — native alternatives first, verified (verified 2026-12-13)

- Priority rule. For each missing Expressive component,
  in order: (1) a component already present in official
  `material_ui` `1.13.0`; (2) a composition of official
  components plus official tokens that covers the same
  use case with the same expressive effect; (3) custom
  in-house, only where (1) and (2) fail, with a
  per-component justification. Third-party packages
  stay excluded. Waiting for a later official release
  stays excluded as the main strategy.
  (Amendment 2026-12-13 (plan phase): step (3) is
  removed. The rule is now (1) a component already
  present, (2) a composition of official components
  plus official tokens; if neither covers the use
  case, the use case is restated as an Expressive
  concept from what exists, and the graphic loss is
  accepted. No custom component is built, ever, in
  this cycle.)
- ButtonGroup, connected variant (selection). Vigor has
  the use case: `SegmentedButton` in 3 places in 2
  files — exercise tab cues/instructions
  (`utils/exercise_modal.dart:134`), equipment mode
  (`widgets/training_generation_modal.dart:452`),
  session mode (`training_generation_modal.dart:1687`).
  M3 says connected button groups replace the segmented
  button, and the segmented button is deprecated in the
  expressive update
  (m3.material.io/components/button-groups). Keeping
  `SegmentedButton` covers selection functionally but
  keeps a deprecated pattern and loses the corner morph
  on selection. Native alternative: compose the
  connected group from expressive toggle-style buttons
  — `FilledButton.tonal` / `OutlinedButton` with
  `StyleVariant.material3Expressive` plus
  `MaterialShapeBorder` corner morph per selection —
  all official components and tokens. Accepted loss
  (Amendment 2026-12-13 (plan phase)): no
  connected-group container semantics, no 2dp spacing
  rule enforced by a component, selection-required
  handling is manual. The Expressive concept is the
  row of toggle buttons itself: selection is the
  expressive moment, carried by the corner morph on
  the selected item. The plan phase verifies the exact
  corner-morph composition.
- ButtonGroup, standard variant (press widens,
  neighbors compress, overflow menu). Vigor has no use
  case: no screen shows a row of related independent
  action buttons that needs width-spring interaction.
  Dialog actions are `TextButton`s in `AlertDialog`
  (`widgets/adaptive/adaptive_dialog.dart:148`), timer
  controls are FABs, primary actions go through single
  `AdaptiveButton`s. Decision: not needed. No custom,
  no alternative to build.
- Floating toolbar. Vigor has no use case: no
  `BottomAppBar`, no floating pill, no contextual
  formatting or editing surface anywhere. Top actions
  live in `AdaptiveAppBar`; the main screen has a
  `NavigationBar` plus one FAB
  (`screens/main_navigation.dart:279-280`). M3 says not
  to show a toolbar and a navigation bar at the same
  time. Decision: not needed. No custom, no
  alternative to build. If a future screen needs
  contextual actions, the native composition is a pill
  `Container` (`surfaceContainerHigh`, full corner,
  elevation 1) holding expressive `IconButton`s — but
  no such screen exists in this cycle.
- FAB menu. Vigor has no menu use case. The timer shows
  3 FABs in a `Row`, always visible
  (`widgets/timer/timer_controls.dart:27,38,49`):
  skip-back, large pause/play, skip-forward. They are
  simultaneous primary controls, not 2–6 related
  actions hidden under one primary action. M3 says a
  FAB menu holds 2–6 related actions under a single
  action and replaces speed dials and stacked small
  FABs (m3.material.io/components/fab-menu). Hiding the
  pause control behind a menu would bury the primary
  timer action. Native alternative: keep the 3 FABs
  as-is — `FloatingActionButton` and
  `FloatingActionButton.large` are present in
  `material_ui` and gain the expressive styling
  through the theme. Decision: menu not needed. No
  custom FAB menu.
- Wavy progress, linear. Vigor has the use case,
  determinate, in 2 places: calibration fraction
  (`screens/home_page.dart:795`, `value: fraction`)
  and timer progress
  (`widgets/timer/inline_timer_section.dart:71`,
  `value: notifier.progress`). M3 lists flat and wavy
  as the two shape options of the same Expressive
  progress indicator; the wave is an option, not the
  component. Native alternative: the standard
  `LinearProgressIndicator` in `material_ui`, with the
  expressive rounded colorful style from
  `ProgressIndicatorThemeData` and value changes
  animated on `Springs`. Accepted loss (Amendment
  2026-12-13 (plan phase)): no sine wave on the active
  track (M3 wave tokens: 3dp amplitude, 40dp
  wavelength on linear). The Expressive concept is
  flat expressive progress: the motion of the value
  on the spring carries the expression, and the wave
  is dropped. The indicator stays Expressive-conformant
  with shape flat. Decision: native alternative. No
  custom wavy painter.
- Wavy progress, circular. Vigor has no determinate
  circular use case. Every `CircularProgressIndicator`
  use is indeterminate, and no caller passes a `value`
  to `AdaptiveLoadingIndicator` (verified 2026-12-13).
  Indeterminate circular waits belong to the loading
  indicator below. Decision: not needed as a progress
  component. No custom wavy circular.
- Shape-morphing loading indicator. Vigor has the use
  case, large: `AdaptiveLoadingIndicator` is the funnel
  (`widgets/adaptive/adaptive_loading.dart`), used on
  profile, settings, activity, Google auth, and
  training-details screens, plus direct
  `CircularProgressIndicator` calls in 8 files — all
  indeterminate short waits. M3: the loading indicator
  morphs through seven Material shapes as it turns,
  one morph every 650ms on a spring (damping 0.6,
  stiffness 200) with a quarter turn, full turn every
  4666ms, and it replaces most indeterminate circular
  progress uses. Native alternative (composition):
  rebuild the internals of the existing
  `AdaptiveLoadingIndicator` funnel from official
  tokens only — `MaterialShapeBorder` lerping through
  `MaterialShapes` (this spec already records that it
  morphs when lerped, with an example morphing through
  `MaterialShapes.all`) plus `Springs` plus rotation.
  Same effect as the M3 loading indicator, no new
  interaction logic, no third-party morph engine, no
  new component: the funnel already exists. Accepted
  loss (Amendment 2026-12-13 (plan phase)): none. The
  seven canonical indicator polygons are verified
  present in `MaterialShapes` (plan V-2); writing the
  literal seven-shape sequence in the implementation
  is a technical check, not a loss to recover.
  Decision: native alternative (composition inside the
  existing funnel). No new custom component.
- TextButton expressive. Vigor has the use case:
  `TextButton` in ~19 files, dialog actions
  (`widgets/adaptive/adaptive_dialog.dart:148`),
  cancel/submit links, and the `AdaptiveTextButton`
  funnel (`widgets/adaptive/adaptive_button.dart:117`,
  15 call sites with `AdaptiveIconButton`). No
  `StyleVariant` for `TextButtonThemeData` was found:
  the `1.13.0` changelog lists Expressive support for
  `FilledButton`, `ElevatedButton`, `OutlinedButton`,
  and `IconButton` only, and the pub.dev API docs for
  `TextButtonThemeData` show a `ButtonStyle`-only
  wrapper with no `variant` property. The plan phase
  verifies this in the `1.13.0` source before claiming
  it. Native alternative: the official `TextButton`
  with theme-level styling in `VigorTheme` —
  `TextButton.styleFrom` with emphasized type,
  persimmon/error foreground, pill shape via
  `MaterialShapeBorder`, and state-dependent shape —
  plus the expressive motion scheme at theme level.
  Accepted loss (Amendment 2026-12-13 (plan phase)):
  no variant-driven expressive defaults (five sizes,
  spring press morph, selectable state); the press
  shape change is state-switched, not spring-morphed.
  The Expressive concept is the themed text button
  itself: emphasized type, pill shape, and a
  state-dependent shape carry the expression, and the
  spring press morph is dropped. Decision: native
  alternative (themed official `TextButton`). No custom
  expressive text button.

Decision table (amendment 2, rewritten by amendment 2026-12-13 (plan phase)):

| Component                         | Vigor use case today                                | Decision                         | Expressive concept (from what exists)                                                                                                                    | Accepted loss                                                                                                                                                             |
| --------------------------------- | --------------------------------------------------- | -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ButtonGroup, connected            | Yes — 3 `SegmentedButton` sites                     | Native alternative (composition) | Row of expressive toggle-style buttons (`FilledButton.tonal` / `OutlinedButton`, `StyleVariant.material3Expressive`, `MaterialShapeBorder` corner morph) | No container semantics, no enforced 2dp spacing, manual selection-required handling. The concept: selection itself is the expressive moment, carried by the corner morph. |
| ButtonGroup, standard             | No                                                  | Not needed                       | — (not applicable: no use case, nothing to transform)                                                                                                    | —                                                                                                                                                                         |
| Floating toolbar                  | No                                                  | Not needed                       | — (not applicable: no use case, nothing to transform; future: pill `Container` + expressive `IconButton`s)                                               | —                                                                                                                                                                         |
| FAB menu                          | No (timer FABs are always-visible primary controls) | Not needed                       | Keep the 3 timer FABs as-is — the concept: primary controls, not hidden actions                                                                          | None for Vigor's actual use case                                                                                                                                          |
| Wavy progress, linear             | Yes — 2 determinate sites                           | Native alternative               | Standard `LinearProgressIndicator`, expressive flat shape, value animated on `Springs`                                                                   | No sine wave on the active track. The concept: flat expressive progress — the spring-animated value carries the expression, the wave is dropped.                          |
| Wavy progress, circular           | No determinate use                                  | Not needed                       | Indeterminate waits use the loading indicator below (not applicable: nothing to transform)                                                               | —                                                                                                                                                                         |
| Loading indicator, shape-morphing | Yes — `AdaptiveLoadingIndicator` funnel + 8 files   | Native alternative (composition) | Rebuild funnel internals from `MaterialShapeBorder` + `Springs` + rotation                                                                               | None. The seven shapes are verified present (plan V-2); writing the literal sequence is a technical check, not a loss to recover.                                         |
| TextButton expressive             | Yes — ~19 files + `AdaptiveTextButton` funnel       | Native alternative               | Official `TextButton`, themed (`styleFrom`, emphasized type, pill shape)                                                                                 | No variant-driven morph, sizes, or selectable state. The concept: emphasized type + pill shape + state-dependent shape; the spring press morph is dropped.                |

### Hypothesis challenge

Hypothesis: migrating to official `material_ui` gives Vigor
Material 3 Expressive where it exists, without changing the
brand or the behavior.

Evidence for the hypothesis:

- The official package already ships the Expressive variant
  for the four button types Vigor uses most, plus the `Springs`
  and `MaterialShapes` tokens. The migration is mechanical:
  one import rewrite across 64 files.
- The button funnel is narrow. Two `FilledButton` constructors
  and one `ElevatedButton.icon` carry every primary action
  through `AdaptiveButton` and the theme. The variant is set
  once, in `VigorTheme`, and reaches every screen.
- The dependency floor is already met. Flutter `3.47.0` and
  Dart `3.13.0` are installed and pinned in CI. The lock
  already satisfies every `1.13.0` constraint except the
  `material_ui` version itself.
- The missing components have no Vigor use case in this cycle.
  No screen needs a ButtonGroup, a floating toolbar, a FAB
  menu, or wavy progress today. Waiting costs nothing.
  (Amendment 2026-12-13: superseded. "Expressive 100%"
  gives every missing component a use case: every surface
  must be expressive. Story 6 builds them in-house.
  Amendment 2026-12-13 (2): partly restored. The
  use-case audit in the amendment 2 verification section
  finds a real use case only for the connected
  ButtonGroup, wavy linear progress, the loading
  indicator, and the expressive TextButton; standard
  ButtonGroup, floating toolbar, FAB menu, and wavy
  circular progress have none. Story 6 covers the four
  with native alternatives.)

Evidence against the hypothesis, and risks:

- The migration touches 64 files. A mechanical rewrite can
  still break a file if `dart fix` misfires. CI is the check:
  the migration is done only when CI is green.
- The Expressive variant changes the look of every button at
  once. A button that reads wrong in Expressive form is wrong
  on every screen. The plan phase must name the visual check
  per button type before the change lands.
- `Springs` overshoot. The Seijaku rule forbids bounce. An
  overshoot on a list row or a form field breaks the brand
  rule. Overshoot belongs on hero elements only.
  (Amendment 2026-12-13: superseded. The Seijaku rule is
  amended for Material surfaces, and overshoot is allowed
  on every Material surface. See conflict 1.)
- `material_ui` is young. Version `1.13.0` is 6 days old at
  spec time. A later release can change an Expressive API.
  The exact pin bounds that risk to one known version.
- Third-party packages in the app may still import
  `package:flutter/material.dart`. The bridge exists for them.
  The plan phase must list them. An unlisted legacy import
  breaks the build or the theme resolution.

Alternatives considered:

- Use a third-party Expressive package for the full component
  set. Rejected: Davide chose the official package. The
  third-party set duplicates what the official package ships
  and adds unvetted surface.
- Build the missing components in-house in this cycle.
  Rejected: the constitution prefers delegation over owned
  surface, and no screen needs them now. (Amendment
  2026-12-13: overturned. Story 6 builds them in-house.
  See conflict 2 and A-002. Amendment 2026-12-13 (2):
  overturned again. Story 6 now seeks native
  alternatives first; custom only as last resort, zero
  custom in this cycle.)
- Switch the color scheme to `ColorScheme.fromSeed`.
  Rejected for this cycle: the manual scheme preserves the
  exact brand values. The seed stays a declaration.
- Adopt Roboto or Google Sans for emphasized type. Rejected:
  the brand fonts stay. Emphasis comes from weight and size.
- Apply Expressive motion everywhere. Rejected: one hero per
  screen. Lists and forms stay calm. (Amendment
  2026-12-13: overturned. Expressive motion applies
  everywhere in Material. See conflict 3 and A-005.)
- Do nothing and stay on `package:flutter/material.dart`.
  Rejected: the framework decoupled Material into
  `material_ui`. Staying means falling behind the official
  library.

Outcome: migrate to official `material_ui` `1.13.0`, set the
Expressive variant on the button themes, add `Springs` and
`MaterialShapes` tokens to the theme, and use expressive
motion and large shapes on hero elements only.

**Amendment 2026-12-13 (outcome superseded)**: the outcome
above is replaced. Migrate to official `material_ui`
`1.13.0`, set the Expressive variant on every button theme
that supports it, apply the `Springs` and `MaterialShapes`
tokens and the emphasized type scale to every Material
surface (Android plus web, the current `useMaterialYou`
scope), build the missing components custom in-house on
the official tokens, amend the Seijaku no-bounce rule for
Material surfaces, keep reduced motion honored everywhere,
and keep iOS Liquid Glass out of scope as an assumption to
confirm in ratification. The deviation from Google's
earned-only guidance is deliberate and is recorded in the
conflicts section below, not hidden.

**Amendment 2026-12-13 (2, outcome amended)**: the "build
the missing components custom in-house" part of the
outcome above is replaced. Missing components follow
the native-alternative-first rule: native alternative
where one covers the use case, custom only where
justified per component — and this amendment finds
zero components that need custom. The decision table
in the amendment 2 verification section is the
authority. This cycle builds no custom component.

**Amendment 2026-12-13 (plan phase, outcome amended)**:
the custom fallback is removed. Every missing thing
is restated as an Expressive concept from what
already exists, and the graphic loss against the
true component is accepted explicitly: the decision
table's "Fidelity loss" column is now "Accepted
loss". No custom component is built, ever, in this
cycle. If implementation overturns a table row, the
row is restated as a new Expressive concept from
what exists — it is not built custom, and ADR `0008`
does not open for it.

### Conflicts the amendment creates (to ratify)

The amendment does not resolve these silently. Each one
needs Davide's ratification in the exact form below.

1. **Seijaku.** "The Seijaku no-bounce rule
   (`app/lib/design/tokens.dart:363`) is amended for
   Material surfaces: spring overshoot is allowed on
   every Material surface, not on hero elements only.
   Reduced motion stays honored everywhere: under
   reduced motion no element overshoots. Seijaku
   stillness still governs iOS Liquid Glass and every
   non-Material surface."
2. **Constitution, Minimal Owned Surface.** "Amendment
   2026-12-13 (2): the owned-surface exception from
   amendment 1 is withdrawn — it now applies to zero
   components. The decision table finds a native
   alternative or no use case for every missing
   component, so this cycle builds no custom component
   and needs no Principle V exception. ADR `0008` is
   not opened. If the plan phase overturns any table
   row and a custom component becomes necessary, the
   exception returns for that component only, and ADR
   `0008` opens in draft in `.specify/memory/decisions/`
   before that component is implemented. The
   constitution itself is not amended by this spec.
   (Amendment 2026-12-13 (plan phase): the sentence
   above is superseded. Overturning a row restates
   the concept from what exists; no custom component
   becomes necessary, and ADR `0008` never opens.)"
3. **Google guidance, earned expressiveness.** "Google's
   guidance says expressive treatment should be earned,
   not defaulted to, and the standard scheme governs
   utility UI: navigation, lists, forms, dialogs. This
   cycle applies expressive treatment to every Material
   surface, including utility UI. That is a deliberate
   deviation from the guide. Risk: emphasis stops
   being emphasis, and dense lists and forms gain
   visual noise. The mitigation is the expressive
   motion scheme as the single default plus effect
   specs that never overshoot. The mitigation is not a
   retreat to calm utility UI."
4. **Scope assumption, iOS.** "iOS Liquid Glass stays
   out of scope. That is an assumption, not a decision.
   Davide's message says 'tutto', and 'tutto' could
   include the Material surfaces that still render on
   iOS. Ratification must confirm the iOS boundary:
   Liquid Glass untouched, or Expressive also on the
   Material surfaces that render on iOS."

### User Scenarios & Testing

#### User Story 1 - Migrate imports to material_ui (Priority: P1)

The app builds on official `material_ui`. The migration
itself changes no look. The visual change lands with
Stories 2, 3, and 6. The migration is mechanical and
verifiable by count.

(Amendment 2026-12-13: the original "no screen changes
its look, except the Expressive buttons" is superseded.
Under "Expressive 100%" every Material surface changes
look, by Stories 2, 3, and 6. Story 1 stays the
mechanical foundation only.)

**Why this priority**: Without the migration there is no
Expressive variant. The migration is the foundation.

**Independent Test**: Run `flutter pub get`, `flutter analyze`,
and the unit tests, then read CI green. Count zero remaining
`package:flutter/material.dart` imports under `app/lib`.

**Acceptance Scenarios**:

1. **Given** `material_ui 1.13.0` pinned exact in `pubspec.yaml`,
   **When** CI runs `flutter pub get`, **Then** the lock
   resolves `material_ui 1.13.0` and the build succeeds.
2. **Given** the migration applied, **When** the imports under
   `app/lib` are counted, **Then** zero files import
   `package:flutter/material.dart` and 64 files import
   `package:material_ui/material_ui.dart`.
3. **Given** the migration applied, **When** the app starts on
   Android and on web, **Then** the migration alone changes
   no look. The visual change lands with Stories 2, 3,
   and 6.
4. **Given** a third-party package that still imports the old
   path, **When** the app builds, **Then** the bridge wraps
   that subtree and the build stays green. If no such package
   exists, no bridge is added.

#### User Story 2 - Expressive variant on buttons and icon buttons (Priority: P1)

Every primary button uses the Material 3 Expressive variant.
The press morphs shape on a spring. The colors stay
persimmon and indigo. The labels keep the brand fonts.

**Why this priority**: This is the visible change. The user
asked for Expressive where it exists, and buttons are where
it exists.

**Independent Test**: Open a screen with an `AdaptiveButton`,
press it, and confirm the shape morphs and settles. The morph
is a tween, not a spring (plan F-2, decided by Amendment
2026-12-13 (plan phase) — the spring press morph is an accepted
loss). Read the button colors: persimmon for the primary
action, indigo for the secondary action.

**Acceptance Scenarios**:

1. **Given** the Expressive variant set in `VigorTheme`,
   **When** a primary `AdaptiveButton` renders, **Then** it
   uses `StyleVariant.material3Expressive` with a persimmon
   background and white text.
2. **Given** the Expressive variant set in `VigorTheme`,
   **When** a secondary `AdaptiveButton` renders, **Then** it
   uses `StyleVariant.material3Expressive` with an indigo
   background and white text.
3. **Given** the Expressive variant set in `VigorTheme`,
   **When** an `AdaptiveIconButton` renders, **Then** it uses
   `StyleVariant.material3Expressive`.
4. **Given** the Expressive variant set, **When** a button is
   pressed, **Then** the shape morphs (tweened, accepted —
   Amendment 2026-12-13 (plan phase), plan F-2 / OQ-2) and
   settles. The label font stays Inter and the display font
   stays SpaceGrotesk.
5. **Given** the variant set, **When** the app runs in dark
   mode, **Then** the button colors follow the dark scheme:
   indigoLight for the primary role where the theme sets it,
   persimmon unchanged for the secondary role.

#### User Story 3 - Expressive springs, shapes, and emphasized type on every Material surface (Priority: P1)

Every Material surface uses the expressive motion scheme,
`MaterialShapes` forms, and the emphasized type scale:
buttons, lists, forms, dialogs, navigation, and progress.
The three hero moments (training generation start, timer
controls, completion screen) stay the most expressive
moments, but they are no longer the only expressive ones.

Original scope (hero only) is superseded by Amendment
2026-12-13. The hero acceptance scenarios below stay
valid as a subset. Scenario 4 is inverted by the
amendment: lists and forms no longer stay calm.

**Why this priority**: This is the amendment. "Expressive
100%" means every Material surface, not one hero per
screen.

**Independent Test**: Open the settings list, open a form,
open a dialog, and start a timer. Confirm each surface
springs with overshoot on spatial motion, morphs shape on
press, and renders emphasized type where its role calls
for it. Confirm color and opacity changes never overshoot.

**Acceptance Scenarios**:

1. **Given** the timer running, **When** the user presses the
   pause control in `timer_controls.dart`, **Then** the
   control springs with overshoot and settles.
2. **Given** the training generation modal open, **When** the
   user presses the start action, **Then** the action springs
   with overshoot and settles.
3. **Given** the completion screen open, **When** it enters,
   **Then** its hero shape uses a `MaterialShapes` form and
   enters on an expressive spring.
4. **Given** a list or a form open, **When** its rows render
   or animate, **Then** the rows use the expressive spatial
   scheme: press morphs shape on a spring, and selected
   rows render emphasized type. The motion never
   overshoots on color or opacity.
5. **Given** a dialog open, **When** it enters, **Then** it
   enters on an expressive spring and its primary action
   renders emphasized type.
6. **Given** the navigation bar or a navigation transition,
   **When** the user moves between destinations, **Then**
   the transition uses `FadeForwards`, the Android default,
   and the selected destination renders emphasized type
   (Amendment 2026-12-13 (plan phase), plan F-1 / OQ-1:
   no spring page transition; the expressive concept is
   the emphasized selected destination, not the transition
   itself).
7. **Given** a progress indicator visible, **When** it
   advances, **Then** it uses the native-alternative
   progress from Story 6 — the standard indicator with
   expressive flat shape, or the morphing loading
   indicator for indeterminate waits — on an expressive
   spring.

#### User Story 4 - iOS Liquid Glass unchanged (Priority: P2)

The iOS app keeps Liquid Glass. No Expressive styling lands
on a Liquid Glass surface. The iOS primary button keeps its
glass branch in `AdaptiveButton`.

(Amendment 2026-12-13: this story is an assumption to
confirm in ratification, not a decision. See conflict 4.
If ratification extends "100%" to the Material surfaces
that render on iOS, this story is rewritten.)

**Why this priority**: The user asked for the Android stock
aesthetic. iOS has its own design language, already built.

**Independent Test**: Open the app on iOS, press a primary
button, and confirm the glass effect renders. Confirm no
Material 3 Expressive button renders on iOS.

**Acceptance Scenarios**:

1. **Given** the app on iOS, **When** an `AdaptiveButton`
   renders, **Then** it takes the Liquid Glass branch.
2. **Given** the app on iOS, **When** a modal opens, **Then**
   it uses the glass decoration, not a Material shape.
3. **Given** the migration applied, **When** the app runs on
   iOS, **Then** `PlatformHelper.useLiquidGlass` still gates
   the glass branch and nothing else changes.

#### User Story 5 - No regression in behavior or accessibility (Priority: P2)

No training, timer, or settings behavior changes. Contrast
and touch targets stay as today. Reduced motion is honored.

**Why this priority**: A visual cycle must not change
behavior. A user who needs calm motion must keep it.

**Independent Test**: Run the unit tests and the CI pipeline.
Enable reduced motion on the device and confirm the hero
elements animate without overshoot or without motion.

**Acceptance Scenarios**:

1. **Given** the migration applied, **When** the unit tests
   run, **Then** all tests pass and coverage stays at or
   above 90%.
2. **Given** reduced motion enabled, **When** a hero element
   animates, **Then** it uses the standard scheme or no
   motion. It never overshoots.
3. **Given** the Expressive variant set, **When** text
   contrast is measured, **Then** body text keeps 4.5:1 and
   large text keeps 3:1. Touch targets keep their size.

#### User Story 6 - Missing Expressive components: native alternative first (Priority: P1)

The components that official `material_ui` `1.13.0` does
not ship follow the native-alternative-first rule: a
component already present in `material_ui`, or a
composition of official components plus official tokens
(`Springs`, `MaterialShapes`, `MaterialShapeBorder`,
`StyleVariant` where it applies) that covers the same
use case with the same expressive effect. Custom
in-house is the last resort only, where no native
alternative covers the use case. No component waits for
a later official release. No component comes from a
third-party package. (Amendment 2026-12-13 (plan
phase): the last resort is removed. No custom
component is built, ever, in this cycle; a missing
thing is restated as an Expressive concept, and the
loss is accepted.) The decision table in the
amendment 2 verification section is authoritative:
connected ButtonGroup as a composition of expressive
toggle-style buttons; wavy linear progress as the
standard indicator with expressive flat shape; the
loading indicator as a rebuild of the existing
`AdaptiveLoadingIndicator` funnel from official tokens;
`TextButton` as the themed official component; and
standard ButtonGroup, floating toolbar, FAB menu, and
wavy circular progress as not needed.

**Why this priority**: "Expressive 100%" has no gaps,
and Davide's amendment 2 closes them with native
alternatives first. Waiting leaves gaps. A
third-party package breaks the official-only rule.
Custom in-house is the last resort, and this
amendment finds zero components that need it.

**Independent Test**: Render each native alternative on
a screen, press it, and confirm it morphs shape on an
expressive spring, uses the theme colors and the brand
fonts, and honors reduced motion. Confirm each
composition has a widget test next to the code it
serves. Confirm the not-needed components are absent:
no standard ButtonGroup, no floating toolbar, no FAB
menu, and no wavy circular progress exist in the app.

**Acceptance Scenarios**:

1. **Given** a connected ButtonGroup rendered as a
   composition of expressive toggle-style buttons,
   **When** the user selects one item, **Then** the
   selected item morphs its corners on an expressive
   spring and the selection state is visible.
2. **Given** the timer screen, **When** the user looks
   for a FAB menu, **Then** there is none: the three
   timer FABs stay always visible as primary controls.
3. **Given** determinate linear progress rendered,
   **When** progress advances, **Then** the flat
   expressive indicator advances on an expressive
   spring and the track keeps the theme colors. No
   sine wave is drawn.
4. **Given** the loading indicator rendered, **When** it
   runs, **Then** it morphs through `MaterialShapes`
   forms on an expressive spring, from the official
   tokens only.
5. **Given** `TextButtonTheme` with no `StyleVariant`
   support in `1.13.0`, **When** a text button renders,
   **Then** it uses the themed official `TextButton`
   from this story, not the standard variant and not
   a custom widget.
6. **Given** the app searched for a floating toolbar,
   a standard ButtonGroup, and wavy circular progress,
   **When** the search runs, **Then** none exists: no
   screen needs them.
7. **Given** reduced motion enabled, **When** any
   native alternative animates, **Then** it uses the
   standard scheme or no motion. It never overshoots.

## Requirements

### Functional

- FR-001: `app/pubspec.yaml` pins `material_ui: 1.13.0`
  exact, with no caret. `app/pubspec.lock` resolves
  `material_ui 1.13.0`. The pin follows the constitution
  rule: pin exact dependency versions where possible.
- FR-002: The migration rewrites every import of
  `package:flutter/material.dart` under `app/lib` to
  `package:material_ui/material_ui.dart`. The rewrite uses
  `dart fix --apply --code=migrate_design_widgets`. Zero
  old imports remain under `app/lib` after the migration.
- FR-003: `MaterialUiCompatibilityBridge` is added only
  where a third-party package still imports the old path.
  The plan phase lists those packages. If the list is empty,
  no bridge is added. The bridge never wraps Vigor code as
  a permanent shim.
- FR-004: The localization delegates move to `material_ui`.
  `main.dart` imports `GlobalMaterialLocalizations` from
  `material_ui`, not from `flutter_localizations`. The
  generated localizations file is regenerated if the
  migration requires it.
- FR-005: `VigorTheme` sets `StyleVariant.material3Expressive`
  on the filled, elevated, outlined, and icon button themes.
  The button colors stay persimmon and indigo. The button
  radius stays `VigorRadius.button` unless the plan phase
  justifies a larger Expressive radius per button type.
- FR-006: `TextButton` gains the Expressive variant if the
  plan phase verifies `StyleVariant` support for
  `TextButtonTheme` in `1.13.0`. If the plan phase finds
  no support, the themed official `TextButton` from
  Story 6 replaces it — emphasized type, pill shape,
  state-dependent shape — not a custom widget.
  `TextButton` never keeps the standard variant in
  this cycle. (Amendment 2026-12-13: the original
  conditional "standard otherwise" is superseded.
  "100%" leaves no standard button. Amendment
  2026-12-13 (2): the custom text button is replaced
  by the themed official `TextButton`; see the
  decision table. Amendment 2026-12-13 (plan phase):
  plan V-1 verified there is no `StyleVariant` support,
  so the themed official `TextButton` is the
  implementation. The missing spring press morph is an
  accepted loss.)
- FR-007: The seed colors stay unchanged. Persimmon stays
  `0xFFE65D38`. Indigo stays `0xFF2B4C5D`. Dark primary stays
  indigoLight `0xFF5A9ABF`. The manual `ColorScheme` stays.
  No `ColorScheme.fromSeed` switch happens in this cycle.
- FR-008: `Springs` and `MaterialShapes` tokens enter the
  theme through `VigorTheme` and `tokens.dart`. They apply
  to every Material surface: buttons, lists, forms,
  dialogs, navigation, and progress. The three hero
  moments (training generation start
  (`training_generation_modal.dart`), timer controls
  (`timer_controls.dart`), and the completion screen
  (`completion_screen.dart`)) stay the most expressive
  moments, but they are no longer the only expressive
  ones. (Amendment 2026-12-13: hero-only scope
  superseded.)
- FR-009: The expressive motion scheme is the default on
  every Material surface. The standard scheme remains
  only where Material 3 Expressive itself prescribes
  critically damped motion: effect specs (color and
  opacity) never overshoot, in both schemes. The
  standard scheme also remains the fallback under
  reduced motion. No other surface keeps the standard
  scheme. (Amendment 2026-12-13: the original
  "lists, forms, dialogs, settings, and navigation keep
  the standard scheme" is superseded.)
- FR-010: iOS keeps Liquid Glass. `AdaptiveButton` keeps its
  glass branch. `PlatformHelper.useLiquidGlass` still gates
  it. No Expressive styling lands on a glass surface.
  (Amendment 2026-12-13: assumption to confirm in
  ratification, not a decision. See conflict 4.)
- FR-011: No Oto Music asset and no Oto Music code enters the
  repository. Oto Music is inspiration only.
- FR-012: No third-party design package enters the
  dependencies. The only design dependency is official
  `material_ui`.
- FR-013: Missing Expressive components follow the
  native-alternative-first rule, in this order: (1) a
  component already present in official `material_ui`
  `1.13.0`; (2) a composition of official components
  plus official tokens (`StyleVariant`, `Springs`,
  `MaterialShapes`) that covers the same use case
  with the same expressive effect; (3) custom
  in-house, only where (1) and (2) fail, with a
  per-component justification in the decision table.
  The decision table in the amendment 2 verification
  section is authoritative: connected ButtonGroup as
  a composition of expressive toggle-style buttons;
  wavy linear progress as the standard
  `LinearProgressIndicator` with expressive flat
  shape; the loading indicator as a rebuild of the
  existing `AdaptiveLoadingIndicator` funnel from
  `MaterialShapeBorder`, `Springs`, and rotation;
  `TextButton` as the themed official component;
  standard ButtonGroup, floating toolbar, FAB menu,
  and wavy circular progress as not needed — no
  component is built for them. Zero custom
  components are built by this cycle. If the plan
  phase overturns a table row, the row is restated as
  an Expressive concept from what exists — it is not
  built custom, and no ADR opens for it. (Amendment
  2026-12-13 (plan phase): the custom fallback in the
  previous sentence is removed; the restatement rule
  above replaces it.)
- FR-014: The emphasized type scale applies to the brand
  fonts on every Material surface. Display stays
  SpaceGrotesk, body stays Inter, data stays JetBrains
  Mono. Emphasis comes from weight (baseline 400 becomes
  500, baseline 500 becomes 700) and tracking, with sizes
  and line heights unchanged. No Roboto and no Google
  Sans enter the app. The plan phase verifies the exact
  emphasized weight per role against the official tokens
  and names any role that requires weight 800, which no
  brand font ships. (Amendment 2026-12-13 (plan phase):
  plan V-3 verified it: no role requires weight 800.)
- FR-015: The Seijaku no-bounce rule is amended for
  Material surfaces. `VigorAnimation` gains the
  expressive spring specs alongside the calm curves, and
  its "no bounce curve" comment is replaced by the
  amended rule: overshoot is allowed on every Material
  surface, never on color or opacity, never under
  reduced motion. The calm curves stay for the standard
  scheme fallback and for iOS Liquid Glass.
- FR-016: ADR `0008` is not opened in this cycle.
  Amendment 2026-12-13 (2) withdraws the
  owned-surface exception: FR-013 builds zero custom
  components, so there is no exception to record.
  (Amendment 2026-12-13 (plan phase): the exception
  stays withdrawn, and the custom fallback is removed
  with it. If implementation overturns a decision-table
  row, the row is restated as an Expressive concept
  from what exists; no ADR opens, because no custom
  component is built.) The constitution itself is not
  amended by this spec.

### Non-functional

- NFR-001: Flutter stays `3.47.0`. Dart stays `3.13.0`. CI
  pins Flutter `3.47.0`. A Flutter older than `3.47.0`
  fails `pub get`. The cycle needs no toolchain upgrade.
- NFR-002: CI is green. `flutter analyze` is clean. Dart
  format is applied. Unit test coverage stays at or above
  90%. Non-test code never changes to satisfy a test.
- NFR-003: No backend change. No API change. No behavior
  change besides the listed visual and motion changes.
- NFR-004: Body text contrast keeps 4.5:1. Large text keeps
  3:1. Touch targets keep their size. Reduced motion is
  honored on every expressive animation.
- NFR-005: The migration is one logical change per commit,
  signed, with Conventional Commits subjects. No commit
  names a verification subject.

### Rejected alternatives

- A-001: A third-party Expressive package for the full
  component set. Rejected: Davide chose the official
  package. The third-party set duplicates what the official
  package ships and adds unvetted surface.
- A-002: Custom ButtonGroup, floating toolbar, FAB menu,
  wavy progress, and loading indicator in this cycle.
  Rejected: no screen needs them now, and the constitution
  prefers delegation over owned surface. (Amendment
  2026-12-13: overturned. The custom components are now
  required by Story 6 and FR-013. The constitution
  objection stands and is recorded as conflict 2, with
  ADR `0008` in draft. Amendment 2026-12-13 (2):
  overturned again. Custom is now the last resort
  only: the decision table finds a native alternative
  or no use case for every component, so zero custom
  components are built. ADR `0008` is not opened.
  Amendment 2026-12-13 (plan phase): the last resort
  is removed. A missing thing is restated as an
  Expressive concept from what exists, and the loss
  is accepted; custom is never built.)
- A-003: `ColorScheme.fromSeed` in place of the manual
  scheme. Rejected for this cycle: the manual scheme
  preserves the exact brand values.
- A-004: Roboto or Google Sans for emphasized type.
  Rejected: the brand fonts stay. Emphasis comes from
  weight and size. (Amendment 2026-12-13: the rejection
  of the font change stands. The emphasized scale is now
  adopted on the brand fonts by FR-014, instead of being
  left out.)
- A-005: Expressive motion on every screen. Rejected: one
  hero per screen. Lists and forms stay calm. (Amendment
  2026-12-13: overturned. Expressive motion applies to
  every Material surface by Story 3 and FR-009. The
  deviation from Google's earned-only guidance is
  recorded as conflict 3.)
- A-006: Stay on `package:flutter/material.dart`. Rejected:
  the framework decoupled Material into `material_ui`.
  Staying means falling behind the official library.

## Open questions for ratification

The amendment resolves each question below. The items
marked "to confirm" still need Davide's word in
ratification. Nothing here is decided until ratified.

- Q-001: Platform scope is Android plus web, matching the
  current `useMaterialYou` scope, with iOS Liquid Glass
  untouched. **Amendment answer: Android plus web,
  confirmed as the scope. iOS Liquid Glass untouched is
  an assumption to confirm in ratification, not a
  decision. See conflict 4.**
- Q-002: Typography keeps SpaceGrotesk, Inter, and JetBrains
  Mono, with Expressive emphasis from weight and size.
  **Amendment answer: confirmed, and extended. The
  emphasized scale (baseline 400 becomes 500, baseline
  500 becomes 700) applies to the brand fonts on every
  Material surface, by FR-014. No font change. The plan
  phase verifies the exact emphasized weight per role
  and names any role that requires weight 800.**
- Q-003: Spring overshoot is allowed on hero elements only.
  The Seijaku no-bounce rule stays everywhere else.
  **Amendment answer: overturned. Overshoot is allowed
  on every Material surface, by FR-009 and FR-015. The
  Seijaku rule is amended for Material surfaces. Reduced
  motion stays honored everywhere.**
- Q-004: The missing components (ButtonGroup, floating
  toolbar, FAB menu, wavy progress, shape-morphing loading
  indicator) wait for official `material_ui`.
  **Amendment answer: overturned. They are built custom
  in-house on the official tokens, by Story 6 and FR-013.
  They do not wait, and no third-party package supplies
  them. The owned-surface exception needs ADR `0008` in
  draft.** **Amendment 2026-12-13 (2) answer: overturned
  again. They follow the native-alternative-first rule
  by Story 6 and FR-013 and the decision table: native
  alternative where one covers the use case, custom
  only where justified — zero custom components in
  this cycle. They do not wait, and no third-party
  package supplies them. No ADR `0008` is needed.**
- Q-005: `TextButton` gains the Expressive variant only if
  the plan phase verifies `StyleVariant` support for it in
  `1.13.0`. **Amendment answer: the verification stays,
  the fallback changes. If the plan phase finds no
  support, the custom expressive text button from Story 6
  replaces it. `TextButton` never keeps the standard
  variant.** **Amendment 2026-12-13 (2) answer: the
  fallback changes again. If the plan phase finds no
  support, the themed official `TextButton` from Story 6
  replaces it, not a custom widget. See the decision
  table.**
- Q-006: The three heroes are training generation start,
  timer controls, and the completion screen.
  **Amendment answer: the three heroes stay the most
  expressive moments, but they are no longer the only
  expressive surfaces. Every Material surface is
  expressive, by Story 3.**
- Q-007: The pin is exact `1.13.0`. Confirm. Who bumps the
  pin on the next `material_ui` release: this cycle tracks
  it, or a later cycle does? **Closed 2026-12-13 by Davide,
  amended the same day after the deploy: Dependabot bumps
  the pin, minor and patch grouped weekly with automerge on
  green, major releases as separate PRs. Tiro checks each
  bump: the changelog, the exact pin in `pubspec.yaml` and
  the lock, analyze and tests, CI green, and flags any
  official component that replaces a native-alternative
  composition or any change to the Expressive defaults.**
