import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigor/design/vigor_theme.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/widgets/block_header.dart';

Widget _wrap(Widget child) => MaterialApp(
  theme: VigorTheme.light,
  locale: const Locale('it'),
  localizationsDelegates: const [
    AppLocalizations.delegate,
    GlobalMaterialLocalizations.delegate,
    GlobalWidgetsLocalizations.delegate,
    GlobalCupertinoLocalizations.delegate,
  ],
  supportedLocales: AppLocalizations.supportedLocales,
  home: Scaffold(
    body: Padding(padding: const EdgeInsets.all(16), child: child),
  ),
);

/// One block as the training screens compose it: the header
/// row, then the exercise rows with their own chips.
Widget _block({
  required int blockNumber,
  required int totalBlocks,
  int repeats = 3,
  int rest = 90,
  List<String> exercises = const ['Inclinazione pelvica in piedi'],
}) => Column(
  crossAxisAlignment: CrossAxisAlignment.start,
  mainAxisSize: MainAxisSize.min,
  children: [
    BlockHeader(
      blockNumber: blockNumber,
      totalBlocks: totalBlocks,
      repeats: repeats,
      rest: rest,
    ),
    for (final exercise in exercises) ...[
      const SizedBox(height: 16),
      Text(exercise),
      const Row(children: [Text('10'), SizedBox(width: 8), Text('30s')]),
    ],
  ],
);

void main() {
  group('BlockHeader', () {
    testWidgets('single block shows the plain label and both chips', (
      tester,
    ) async {
      await tester.pumpWidget(_wrap(_block(blockNumber: 1, totalBlocks: 1)));
      await tester.pumpAndSettle();

      expect(find.text('Blocco'), findsOneWidget);
      expect(find.text('Blocco 1'), findsNothing);
      expect(find.text('3 giri'), findsOneWidget);
      expect(find.text('90s recupero'), findsOneWidget);
      // exercise chips stay on the exercise row, unchanged
      expect(find.text('10'), findsOneWidget);
      expect(find.text('30s'), findsOneWidget);
    });

    testWidgets('header row sits before the exercise list', (tester) async {
      await tester.pumpWidget(_wrap(_block(blockNumber: 1, totalBlocks: 1)));
      await tester.pumpAndSettle();

      final header = tester.getTopLeft(find.byType(BlockHeader)).dy;
      final exercise = tester
          .getTopLeft(find.text('Inclinazione pelvica in piedi'))
          .dy;
      expect(header, lessThan(exercise));
    });

    testWidgets('more blocks in a routine show numbered labels', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              _block(blockNumber: 1, totalBlocks: 2),
              _block(blockNumber: 2, totalBlocks: 2),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Blocco'), findsNothing);
      expect(find.text('Blocco 1'), findsOneWidget);
      expect(find.text('Blocco 2'), findsOneWidget);
    });

    testWidgets('numbering restarts per routine', (tester) async {
      await tester.pumpWidget(
        _wrap(
          Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // work routine: two blocks
              _block(blockNumber: 1, totalBlocks: 2),
              _block(blockNumber: 2, totalBlocks: 2),
              // cooldown routine: one block
              _block(blockNumber: 1, totalBlocks: 1),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Blocco 1'), findsOneWidget);
      expect(find.text('Blocco 2'), findsOneWidget);
      expect(find.text('Blocco'), findsOneWidget);
    });

    testWidgets('block chips render once, not per exercise', (tester) async {
      await tester.pumpWidget(
        _wrap(
          _block(
            blockNumber: 1,
            totalBlocks: 1,
            exercises: const ['Primo esercizio', 'Secondo esercizio'],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('3 giri'), findsOneWidget);
      expect(find.text('90s recupero'), findsOneWidget);
      expect(find.text('10'), findsNWidgets(2));
    });

    testWidgets('chip visibility matches the former overlay', (tester) async {
      await tester.pumpWidget(
        _wrap(_block(blockNumber: 1, totalBlocks: 1, repeats: 1, rest: 0)),
      );
      await tester.pumpAndSettle();

      // label stays, no chip renders
      expect(find.text('Blocco'), findsOneWidget);
      expect(find.textContaining('giri'), findsNothing);
      expect(find.textContaining('recupero'), findsNothing);

      await tester.pumpWidget(
        _wrap(_block(blockNumber: 1, totalBlocks: 1, repeats: 1, rest: 60)),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('giri'), findsNothing);
      expect(find.text('60s recupero'), findsOneWidget);

      await tester.pumpWidget(
        _wrap(_block(blockNumber: 1, totalBlocks: 1, repeats: 4, rest: 0)),
      );
      await tester.pumpAndSettle();
      expect(find.text('4 giri'), findsOneWidget);
      expect(find.textContaining('recupero'), findsNothing);
    });
  });
}
