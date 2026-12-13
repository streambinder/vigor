import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/tokens.dart';

/// Pins the Material 3 Expressive emphasized type scale (plan V-3).
/// Same sizes and line heights as the M3 baseline roles, weight raised
/// (400 becomes 500, 500 becomes 700). No role requires weight 800,
/// which the brand fonts do not ship.
void main() {
  const roles = <(String, TextStyle, double, double, FontWeight, double)>[
    ('displayLarge', VigorTypography.displayLargeEmphasized, 57, 64, FontWeight.w500, 0),
    ('displayMedium', VigorTypography.displayMediumEmphasized, 45, 52, FontWeight.w500, 0),
    ('displaySmall', VigorTypography.displaySmallEmphasized, 36, 44, FontWeight.w500, 0),
    ('headlineLarge', VigorTypography.headlineLargeEmphasized, 32, 40, FontWeight.w500, 0),
    ('headlineMedium', VigorTypography.headlineMediumEmphasized, 28, 36, FontWeight.w500, 0),
    ('headlineSmall', VigorTypography.headlineSmallEmphasized, 24, 32, FontWeight.w500, 0),
    ('titleLarge', VigorTypography.titleLargeEmphasized, 22, 28, FontWeight.w500, 0),
    ('titleMedium', VigorTypography.titleMediumEmphasized, 16, 24, FontWeight.w700, 0.15),
    ('titleSmall', VigorTypography.titleSmallEmphasized, 14, 20, FontWeight.w700, 0.1),
    ('bodyLarge', VigorTypography.bodyLargeEmphasized, 16, 24, FontWeight.w500, 0.15),
    ('bodyMedium', VigorTypography.bodyMediumEmphasized, 14, 20, FontWeight.w500, 0.25),
    ('bodySmall', VigorTypography.bodySmallEmphasized, 12, 16, FontWeight.w500, 0.4),
    ('labelLarge', VigorTypography.labelLargeEmphasized, 14, 20, FontWeight.w700, 0.1),
    ('labelMedium', VigorTypography.labelMediumEmphasized, 12, 16, FontWeight.w700, 0.5),
    ('labelSmall', VigorTypography.labelSmallEmphasized, 11, 16, FontWeight.w700, 0.5),
  ];

  for (final (name, style, size, lineHeight, weight, tracking) in roles) {
    test('emphasized $name matches the V-3 table', () {
      expect(style.fontSize, size);
      // height is the line-height ratio; allow the two-decimal rounding.
      expect(style.height! * size, closeTo(lineHeight, 0.1));
      expect(style.fontWeight, weight);
      expect(style.letterSpacing, tracking);
      // No emphasized role may require a weight the brand fonts lack.
      expect(style.fontWeight!.value, lessThanOrEqualTo(FontWeight.w700.value));
    });
  }
}
