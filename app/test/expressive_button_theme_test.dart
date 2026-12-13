import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/design/vigor_theme.dart';

Future<ThemeData> _pumpTheme(WidgetTester tester, ThemeData theme) async {
  late ThemeData captured;
  await tester.pumpWidget(
    MaterialApp(
      theme: theme,
      home: Builder(
        builder: (context) {
          captured = Theme.of(context);
          return const SizedBox();
        },
      ),
    ),
  );
  return captured;
}

void main() {
  group('expressive button themes', () {
    testWidgets('light: the four button themes carry the Expressive variant', (tester) async {
      final theme = await _pumpTheme(tester, VigorTheme.light);
      expect(theme.filledButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.elevatedButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.outlinedButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.iconButtonTheme.variant, StyleVariant.material3Expressive);
    });

    testWidgets('dark: the four button themes carry the Expressive variant', (tester) async {
      final theme = await _pumpTheme(tester, VigorTheme.dark);
      expect(theme.filledButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.elevatedButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.outlinedButtonTheme.variant, StyleVariant.material3Expressive);
      expect(theme.iconButtonTheme.variant, StyleVariant.material3Expressive);
    });

    testWidgets('light: filled buttons use the persimmon theme color', (tester) async {
      final theme = await _pumpTheme(tester, VigorTheme.light);
      final style = theme.filledButtonTheme.style!;
      expect(style.backgroundColor!.resolve({}), VigorColors.persimmon);
      expect(style.foregroundColor!.resolve({}), VigorColors.washi);
      expect(style.textStyle!.resolve({}), VigorTypography.labelLargeEmphasized);
    });

    testWidgets('dark: outlined buttons use the dark border', (tester) async {
      final theme = await _pumpTheme(tester, VigorTheme.dark);
      final style = theme.outlinedButtonTheme.style!;
      expect(style.side!.resolve({})?.color, VigorColors.darkBorder);
      expect(style.textStyle!.resolve({}), VigorTypography.labelLargeEmphasized);
    });

    testWidgets('text button: pill by default, square while pressed', (tester) async {
      final theme = await _pumpTheme(tester, VigorTheme.light);
      final style = theme.textButtonTheme.style!;
      expect(style.foregroundColor!.resolve({}), VigorColors.indigo);
      expect(
        style.foregroundColor!.resolve({WidgetState.pressed}),
        VigorColors.persimmon,
      );
      final defaultShape = style.shape!.resolve({}) as MaterialShapeBorder;
      expect(defaultShape.shape, MaterialShapes.pill);
      final pressedShape = style.shape!.resolve({WidgetState.pressed}) as MaterialShapeBorder;
      expect(pressedShape.shape, MaterialShapes.square);
    });
  });
}
