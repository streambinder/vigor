import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/design/vigor_theme.dart';
import 'package:vigor/widgets/readiness_metric_row.dart';

Widget _wrap(ReadinessMetricRow row) => MaterialApp(
  theme: VigorTheme.light,
  home: Scaffold(body: row),
);

ReadinessMetricRow _loadRow(String? status) => ReadinessMetricRow(
  icon: Icons.fitness_center,
  label: 'Vigor sessions',
  detail: 'Last 3 days',
  value: '1',
  status: status,
);

Color? _dotColor(WidgetTester tester) {
  final dot = tester.widget<Container>(
    find.byKey(ReadinessMetricRow.statusDotKey),
  );
  return (dot.decoration as BoxDecoration?)?.color;
}

void main() {
  group('ReadinessMetricRow status rendering', () {
    testWidgets('load status renders as a dot in the status colour', (
      tester,
    ) async {
      final cases = <String, Color>{
        'good': VigorColors.success,
        'caution': VigorColors.warning,
        'poor': VigorColors.error,
      };
      for (final entry in cases.entries) {
        await tester.pumpWidget(_wrap(_loadRow(entry.key)));
        expect(find.text('Vigor sessions'), findsOneWidget);
        expect(
          find.byKey(ReadinessMetricRow.statusDotKey),
          findsOneWidget,
          reason: entry.key,
        );
        expect(_dotColor(tester), entry.value, reason: entry.key);
      }
    });

    testWidgets('absent, empty, or unknown status renders no dot', (
      tester,
    ) async {
      for (final status in <String?>[null, '', 'empty']) {
        await tester.pumpWidget(_wrap(_loadRow(status)));
        expect(find.text('Vigor sessions'), findsOneWidget);
        expect(
          find.byKey(ReadinessMetricRow.statusDotKey),
          findsNothing,
          reason: '$status',
        );
      }
    });

    testWidgets('a deviation chip carries the status colour, no dot', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          const ReadinessMetricRow(
            icon: Icons.bedtime_outlined,
            label: 'Sleep',
            value: '5.5 h',
            chip: '-27%',
            status: 'poor',
          ),
        ),
      );
      expect(find.byKey(ReadinessMetricRow.statusDotKey), findsNothing);
      final chip = tester.widget<Text>(find.text('-27%'));
      expect(chip.style?.color, VigorColors.error);
    });
  });
}
