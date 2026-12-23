import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/design/vigor_theme.dart';
import 'package:vigor/widgets/segmented_control.dart';

class _Harness extends StatefulWidget {
  const _Harness();

  @override
  State<_Harness> createState() => _HarnessState();
}

class _HarnessState extends State<_Harness> {
  String selected = 'a';
  int calls = 0;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      theme: VigorTheme.light,
      home: Scaffold(
        body: VigorSegmentedControl<String>(
          items: const [
            VigorSegmentedControlItem(
              value: 'a',
              label: 'A',
              icon: Icons.fitness_center,
              selectedColor: VigorColors.persimmon,
            ),
            VigorSegmentedControlItem(
              value: 'b',
              label: 'B',
              icon: Icons.self_improvement,
              selectedColor: VigorColors.byakuroku,
            ),
            VigorSegmentedControlItem(
              value: 'c',
              label: 'C',
              selectedColor: VigorColors.indigo,
              enabled: false,
            ),
          ],
          selected: selected,
          onSelected: (value) {
            setState(() {
              selected = value;
              calls++;
            });
          },
        ),
      ),
    );
  }
}

BoxDecoration _indicator(WidgetTester tester) {
  final container = tester.widget<AnimatedContainer>(
    find.byKey(VigorSegmentedControl.indicatorKey),
  );
  return container.decoration! as BoxDecoration;
}

void main() {
  group('VigorSegmentedControl', () {
    testWidgets('indicator carries the selected color at radiusSm', (
      tester,
    ) async {
      await tester.pumpWidget(const _Harness());

      final track = tester.widget<Container>(
        find.byKey(VigorSegmentedControl.trackKey),
      );
      expect(
        (track.decoration! as BoxDecoration).color,
        VigorColors.lightSurface,
      );
      expect(
        (track.decoration! as BoxDecoration).borderRadius,
        VigorRadius.radiusSm,
      );
      expect(_indicator(tester).color, VigorColors.persimmon);
      expect(_indicator(tester).borderRadius, VigorRadius.radiusSm);
      expect(tester.widget<Text>(find.text('A')).style!.color, Colors.white);
      expect(
        tester.widget<Text>(find.text('B')).style!.color,
        isNot(Colors.white),
      );

      final leftBefore = tester
          .getTopLeft(find.byKey(VigorSegmentedControl.indicatorKey))
          .dx;
      await tester.tap(find.text('B'));
      await tester.pumpAndSettle();

      expect(_indicator(tester).color, VigorColors.byakuroku);
      expect(
        tester.getTopLeft(find.byKey(VigorSegmentedControl.indicatorKey)).dx,
        greaterThan(leftBefore),
      );
      expect(tester.widget<Text>(find.text('B')).style!.color, Colors.white);
    });

    testWidgets('selected and disabled items do not fire', (tester) async {
      await tester.pumpWidget(const _Harness());
      final state = tester.state<_HarnessState>(find.byType(_Harness));

      await tester.tap(find.text('A'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('C'));
      await tester.pumpAndSettle();

      expect(state.calls, 0);
      expect(state.selected, 'a');
      expect(_indicator(tester).color, VigorColors.persimmon);
    });
  });
}
