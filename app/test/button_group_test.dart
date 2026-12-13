import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/vigor_theme.dart';
import 'package:vigor/widgets/button_group.dart';

class _GroupHarness extends StatefulWidget {
  const _GroupHarness({this.reduceMotion = false});

  final bool reduceMotion;

  @override
  State<_GroupHarness> createState() => _GroupHarnessState();
}

class _GroupHarnessState extends State<_GroupHarness> {
  String selected = 'a';
  int calls = 0;
  String? lastSelected;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      theme: VigorTheme.light,
      home: Scaffold(
        body: MediaQuery(
          data: MediaQuery.of(context).copyWith(
            disableAnimations: widget.reduceMotion,
          ),
          child: ExpressiveButtonGroup<String>(
            items: const [
              ExpressiveButtonGroupItem(value: 'a', label: Text('A')),
              ExpressiveButtonGroupItem(value: 'b', label: Text('B')),
              ExpressiveButtonGroupItem(value: 'c', label: Text('C'), enabled: false),
            ],
            selected: selected,
            onSelected: (value) {
              setState(() {
                selected = value;
                calls++;
                lastSelected = value;
              });
            },
          ),
        ),
      ),
    );
  }
}

MaterialShapeBorder _buttonShape(WidgetTester tester, Type type) {
  final widget = tester.widget(
    find.byType(type).first,
  ) as dynamic;
  final ButtonStyle style = widget.style as ButtonStyle;
  return style.shape!.resolve({}) as MaterialShapeBorder;
}

void main() {
  group('ExpressiveButtonGroup', () {
    testWidgets('tapping an unselected item selects it', (tester) async {
      await tester.pumpWidget(const _GroupHarness());
      await tester.tap(find.text('B'));
      await tester.pump();
      final state = tester.state<_GroupHarnessState>(find.byType(_GroupHarness));
      expect(state.calls, 1);
      expect(state.lastSelected, 'b');
      expect(state.selected, 'b');
      // The newly selected item is tonal filled, the others outlined.
      expect(find.byType(FilledButton), findsOneWidget);
      expect(find.byType(OutlinedButton), findsNWidgets(2));
    });

    testWidgets('tapping the selected item does not clear the selection', (tester) async {
      await tester.pumpWidget(const _GroupHarness());
      await tester.tap(find.text('A'));
      await tester.pump();
      final state = tester.state<_GroupHarnessState>(find.byType(_GroupHarness));
      expect(state.calls, 0);
      expect(state.selected, 'a');
    });

    testWidgets('a disabled item cannot be tapped', (tester) async {
      await tester.pumpWidget(const _GroupHarness());
      await tester.tap(find.text('C'));
      await tester.pump();
      final state = tester.state<_GroupHarnessState>(find.byType(_GroupHarness));
      expect(state.calls, 0);
      final button = tester.widget<OutlinedButton>(
        find.ancestor(of: find.text('C'), matching: find.byType(OutlinedButton)),
      );
      expect(button.onPressed, isNull);
    });

    testWidgets('items are spaced 2dp apart', (tester) async {
      await tester.pumpWidget(const _GroupHarness());
      expect(
        find.byWidgetPredicate((w) => w is SizedBox && w.width == 2),
        findsNWidgets(2),
      );
    });

    testWidgets('selection morphs the corners', (tester) async {
      await tester.pumpWidget(const _GroupHarness());
      final selectedShape = _buttonShape(tester, FilledButton);
      final unselectedShape = _buttonShape(tester, OutlinedButton);
      expect(selectedShape.shape, isNot(unselectedShape.shape));
    });

    testWidgets('reduced motion makes the morph instant', (tester) async {
      await tester.pumpWidget(const _GroupHarness(reduceMotion: true));
      final widget = tester.widget<FilledButton>(find.byType(FilledButton));
      expect(widget.style!.animationDuration, Duration.zero);
    });

    testWidgets('a single item rounds all four corners when selected', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: VigorTheme.light,
          home: const Scaffold(
            body: ExpressiveButtonGroup<String>(
              items: [
                ExpressiveButtonGroupItem(value: 'only', label: Text('Only')),
              ],
              selected: 'only',
              onSelected: _noop,
            ),
          ),
        ),
      );
      final shape = _buttonShape(tester, FilledButton);
      expect(
        shape.shape,
        RoundedPolygon.rectangle(
          width: 1,
          height: 1,
          center: const Offset(0.5, 0.5),
          perVertexRounding: const [
            CornerRounding(radius: 0.5),
            CornerRounding(radius: 0.5),
            CornerRounding(radius: 0.5),
            CornerRounding(radius: 0.5),
          ],
        ),
      );
    });
  });
}

void _noop(String value) {}
