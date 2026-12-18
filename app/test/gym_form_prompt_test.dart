import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/gym.dart';
import 'package:vigor/widgets/adaptive/adaptive_text_field.dart';
import 'package:vigor/widgets/gym_form_dialog.dart';

void main() {
  late AppLocalizations l10n;

  setUpAll(() async {
    l10n = await AppLocalizations.delegate.load(const Locale('en'));
  });

  Future<Map<String, dynamic>? Function()> pumpDialog(
    WidgetTester tester,
    Gym? gym,
  ) async {
    Map<String, dynamic>? result;
    var completed = false;
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('en'),
        localizationsDelegates: const [
          AppLocalizations.delegate,
          GlobalMaterialLocalizations.delegate,
          GlobalWidgetsLocalizations.delegate,
          GlobalCupertinoLocalizations.delegate,
        ],
        supportedLocales: AppLocalizations.supportedLocales,
        home: Builder(
          builder: (context) => Scaffold(
            body: ElevatedButton(
              onPressed: () async {
                result = await showDialog<Map<String, dynamic>>(
                  context: context,
                  builder: (context) => GymFormDialog(gym: gym),
                );
                completed = true;
              },
              child: const Text('open'),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    expect(completed, isFalse);
    return () => result;
  }

  Finder promptField() => find.byWidgetPredicate(
    (w) => w is AdaptiveTextField && w.labelText == l10n.gymPrompt,
  );

  testWidgets('edit shows the stored gym prompt and clearing deletes it', (
    tester,
  ) async {
    final result = await pumpDialog(
      tester,
      Gym(
        id: 'gym-1',
        name: 'Home',
        equipment: const ['dumbbell'],
        prompt: 'start with 5 minutes on the treadmill',
      ),
    );

    expect(promptField(), findsOneWidget);
    final field = tester.widget<AdaptiveTextField>(promptField());
    expect(field.controller!.text, 'start with 5 minutes on the treadmill');
    expect(field.maxLength, 500);

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      '',
    );
    await tester.pump();
    await tester.tap(find.text(l10n.update));
    await tester.pumpAndSettle();
    expect(find.byType(GymFormDialog), findsNothing);
    expect(result()?['prompt'], '');
  });

  testWidgets('create submits the typed gym prompt', (tester) async {
    final result = await pumpDialog(tester, null);

    final nameField = find.byWidgetPredicate(
      (w) => w is AdaptiveTextField && w.labelText == l10n.gymName,
    );
    await tester.enterText(
      find.descendant(of: nameField, matching: find.byType(EditableText)),
      'Garage',
    );
    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'only chest and back here',
    );
    await tester.pump();
    await tester.tap(find.text(l10n.add));
    await tester.pumpAndSettle();
    expect(find.byType(GymFormDialog), findsNothing);
    expect(result()?['prompt'], 'only chest and back here');
  });
}
