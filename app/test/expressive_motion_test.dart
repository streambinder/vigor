import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/vigor_theme.dart';
import 'package:vigor/widgets/adaptive/adaptive_loading.dart';
import 'package:vigor/widgets/progress/expressive_linear_progress.dart';

/// Geometric fingerprint of a shape: the length of its outer path on a
/// fixed 36x36 box. The seven loading shapes have distinct perimeters, so
/// the fingerprint tracks which shape is showing without depending on the
/// morph's float-exact endpoints.
double _perimeter(ShapeBorder shape) {
  final path = shape.getOuterPath(const Rect.fromLTWH(0, 0, 36, 36));
  return path.computeMetrics().fold(0.0, (sum, metric) => sum + metric.length);
}

ShapeBorder _indicatorShape(WidgetTester tester) {
  final box = tester.widget<DecoratedBox>(find.byType(DecoratedBox).first);
  return (box.decoration as ShapeDecoration).shape;
}

double _shapePerimeter(RoundedPolygon polygon) {
  final border = MaterialShapeBorder(shape: polygon);
  return _perimeter(border);
}

Widget _wrap(Widget child, {bool disableAnimations = false}) {
  return MaterialApp(
    theme: VigorTheme.light,
    home: Scaffold(
      body: MediaQuery(
        data: MediaQueryData(disableAnimations: disableAnimations),
        child: Center(child: child),
      ),
    ),
  );
}

void main() {
  group('AdaptiveLoadingIndicator', () {
    testWidgets('indeterminate morphs through the seven shapes and cycles', (tester) async {
      await tester.pumpWidget(_wrap(const AdaptiveLoadingIndicator()));
      final expected = [
        MaterialShapes.softBurst,
        MaterialShapes.cookie9Sided,
        MaterialShapes.pentagon,
        MaterialShapes.pill,
        MaterialShapes.sunny,
        MaterialShapes.cookie4Sided,
        MaterialShapes.oval,
      ].map(_shapePerimeter).toList();

      final first = _perimeter(_indicatorShape(tester));
      expect(first, closeTo(expected[0], 0.5));
      expect(find.descendant(of: find.byType(AdaptiveLoadingIndicator), matching: find.byType(RotationTransition)), findsOneWidget);

      // One morph per 650 ms. At the tick the next morph starts from 0,
      // so the shape showing right after the pump is the next one in the
      // sequence, exactly; the spring then carries it toward the one after.
      for (var i = 1; i < expected.length; i++) {
        await tester.pump(const Duration(milliseconds: 650));
        expect(
          _perimeter(_indicatorShape(tester)),
          closeTo(expected[i], 0.5),
          reason: 'morph $i should show shape $i',
        );
      }
      // After the seventh morph the sequence wraps to the first shape.
      await tester.pump(const Duration(milliseconds: 650));
      expect(_perimeter(_indicatorShape(tester)), closeTo(expected[0], 0.5));
    });

    testWidgets('reduced motion holds the first shape still', (tester) async {
      await tester.pumpWidget(
        _wrap(const AdaptiveLoadingIndicator(), disableAnimations: true),
      );
      final first = _perimeter(_indicatorShape(tester));
      expect(find.descendant(of: find.byType(AdaptiveLoadingIndicator), matching: find.byType(RotationTransition)), findsNothing);
      await tester.pump(const Duration(milliseconds: 2000));
      expect(_perimeter(_indicatorShape(tester)), first);
    });

    testWidgets('determinate morphs from circle to soft burst with value', (tester) async {      await tester.pumpWidget(_wrap(const AdaptiveLoadingIndicator(value: 0.0)));
      final atZero = _perimeter(_indicatorShape(tester));
      expect(atZero, closeTo(_shapePerimeter(MaterialShapes.circle), 0.5));

      await tester.pumpWidget(_wrap(const AdaptiveLoadingIndicator(value: 1.0)));
      final atOne = _perimeter(_indicatorShape(tester));
      expect(atOne, closeTo(_shapePerimeter(MaterialShapes.softBurst), 0.5));
      expect(atOne, greaterThan(atZero));

      // The morph is not perimeter-monotonic, but the halfway shape is a
      // distinct shape from either endpoint.
      await tester.pumpWidget(_wrap(const AdaptiveLoadingIndicator(value: 0.5)));
      final atHalf = _perimeter(_indicatorShape(tester));
      expect((atHalf - atZero).abs(), greaterThan(0.5));
      expect((atHalf - atOne).abs(), greaterThan(0.5));
    });

    testWidgets('loading screen shows the message when given', (tester) async {
      await tester.pumpWidget(_wrap(const AdaptiveLoadingScreen()));
      expect(find.byType(AdaptiveLoadingIndicator), findsOneWidget);
      expect(find.byType(Text), findsNothing);

      await tester.pumpWidget(_wrap(const AdaptiveLoadingScreen(message: 'Loading…')));
      expect(find.text('Loading…'), findsOneWidget);
    });
  });

  group('ExpressiveLinearProgress', () {
    testWidgets('value rides a spring toward its target', (tester) async {
      await tester.pumpWidget(
        _wrap(const ExpressiveLinearProgress(value: 0.2)),
      );
      expect(tester.widget<LinearProgressIndicator>(find.byType(LinearProgressIndicator)).value, 0.2);

      await tester.pumpWidget(
        _wrap(const ExpressiveLinearProgress(value: 0.8)),
      );
      await tester.pump(const Duration(milliseconds: 100));
      final mid = tester.widget<LinearProgressIndicator>(find.byType(LinearProgressIndicator)).value!;
      expect(mid, greaterThan(0.2));
      expect(mid, lessThan(0.8));
      await tester.pump(const Duration(milliseconds: 500));
      expect(
        tester.widget<LinearProgressIndicator>(find.byType(LinearProgressIndicator)).value,
        closeTo(0.8, 0.01),
      );
      // Flat by construction: the standard indicator, no wave.
      expect(find.byType(LinearProgressIndicator), findsOneWidget);
    });

    testWidgets('reduced motion jumps straight to the target', (tester) async {
      await tester.pumpWidget(
        _wrap(const ExpressiveLinearProgress(value: 0.2), disableAnimations: true),
      );
      await tester.pumpWidget(
        _wrap(const ExpressiveLinearProgress(value: 0.8), disableAnimations: true),
      );
      await tester.pump();
      expect(
        tester.widget<LinearProgressIndicator>(find.byType(LinearProgressIndicator)).value,
        0.8,
      );
    });
  });
}
