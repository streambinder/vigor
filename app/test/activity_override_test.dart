import 'dart:convert';
import 'dart:io';

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/activity.dart';
import 'package:vigor/models/activity_actual.dart';
import 'package:vigor/models/block.dart';
import 'package:vigor/models/routine.dart';
import 'package:vigor/models/training.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/utils/activity_override.dart';
import 'package:vigor/utils/feedback_modal.dart';

// Clearly fake fixtures: invented exercise, no real session data.
Activity _bench() => Activity(
  id: 'act-1',
  blockId: 'block-1',
  exerciseId: 'fake-press',
  name: 'Fake Press',
  duration: 0,
  reps: 8,
  weightKg: 40,
  modifiers: const [],
  rest: 60,
  detail: const {},
);

Activity _plank() => Activity(
  id: 'act-2',
  blockId: 'block-1',
  exerciseId: 'fake-hold',
  name: 'Fake Hold',
  duration: 45,
  reps: 0,
  weightKg: 0,
  modifiers: const [],
  rest: 60,
  detail: const {},
);

Training _training() => Training(
  id: 'training-1',
  name: 'Fake Training',
  description: '',
  methodology: '',
  duration: 1800,
  equipment: const [],
  goals: const [],
  muscles: const [],
  request: '',
  references: const [],
  factIndices: const [],
  routines: [
    Routine(
      id: 'routine-1',
      trainingId: 'training-1',
      type: 'work',
      rest: 60,
      blocks: [
        Block(
          id: 'block-1',
          routineId: 'routine-1',
          repeats: 1,
          rest: 60,
          activities: [_bench(), _plank()],
        ),
      ],
    ),
  ],
  hasHealthSession: false,
  createdAt: DateTime(2026, 1, 1),
  userId: 'user-1',
);

void main() {
  group('ActivityOverrideDraft', () {
    test('set records only deviating fields', () {
      final draft = ActivityOverrideDraft();
      draft.set(_bench(), reps: 8, weightKg: 30);
      expect(draft.isOverridden('act-1'), isTrue);
      expect(draft.actualFor('act-1')!.weightKg, 30);
      expect(draft.actualFor('act-1')!.reps, isNull);
    });

    test('edit back to the proposal reverts the entry', () {
      final draft = ActivityOverrideDraft();
      draft.set(_bench(), weightKg: 30);
      draft.set(_bench(), reps: 8, weightKg: 40);
      expect(draft.isEmpty, isTrue);
    });

    test('duration override and absent dimensions record nothing', () {
      final draft = ActivityOverrideDraft();
      draft.set(_plank(), duration: 30, reps: 99, weightKg: 99);
      expect(draft.actualFor('act-2')!.duration, 30);
      expect(draft.actualFor('act-2')!.reps, isNull);
      expect(draft.actualFor('act-2')!.weightKg, isNull);
    });

    test('revert one keeps the rest, revert all clears', () {
      final draft = ActivityOverrideDraft();
      draft.set(_bench(), weightKg: 30);
      draft.set(_plank(), duration: 30);
      draft.revert('act-1');
      expect(draft.activityIds, {'act-2'});
      draft.revertAll();
      expect(draft.isEmpty, isTrue);
    });

    test('encode and decode round trip, corrupt reads empty', () {
      final draft = ActivityOverrideDraft();
      draft.set(_bench(), reps: 6, weightKg: 30);
      final decoded = ActivityOverrideDraft.decode(draft.encode());
      expect(decoded.actualFor('act-1')!.reps, 6);
      expect(decoded.actualFor('act-1')!.weightKg, 30);
      expect(ActivityOverrideDraft.decode(null).isEmpty, isTrue);
      expect(ActivityOverrideDraft.decode('').isEmpty, isTrue);
      expect(ActivityOverrideDraft.decode('not json').isEmpty, isTrue);
      expect(ActivityOverrideDraft.decode('[1,2]').isEmpty, isTrue);
    });

    test('formatDose renders the dimensions present', () {
      expect(formatDose(reps: 8, weightKg: 40), '40kg×8');
      expect(formatDose(duration: 45), '45s');
      expect(formatDose(reps: 12), '12');
      expect(formatDose(weightKg: 7.5), '7.5kg');
      expect(formatDose(), '');
    });
  });

  group('override draft persistence', () {
    test('preferences round trip per training, empty clears', () async {
      SharedPreferences.setMockInitialValues({});
      final prefs = PreferencesService();
      await prefs.initialize();
      expect(prefs.overrideDraft('training-1'), isNull);
      await prefs.setOverrideDraft('training-1', '{"act-1":{"weightKg":30}}');
      expect(prefs.overrideDraft('training-1'), '{"act-1":{"weightKg":30}}');
      expect(prefs.overrideDraft('training-2'), isNull);
      await prefs.setOverrideDraft('training-1', '{}');
      expect(prefs.overrideDraft('training-1'), isNull);
    });
  });

  group('feedback rating anchor strings', () {
    test('all ten locales carry the override and rating keys', () {
      const keys = [
        'overrideValues',
        'revertOverride',
        'revertAllOverrides',
        'ratingRefersToProposed',
        'proposedDose',
        'performedDose',
      ];
      for (final locale in [
        'de',
        'en',
        'es',
        'fr',
        'it',
        'ja',
        'ko',
        'pt',
        'ru',
        'zh',
      ]) {
        final arb =
            jsonDecode(File('l10n/app_$locale.arb').readAsStringSync())
                as Map<String, dynamic>;
        for (final key in keys) {
          expect(arb[key], isA<String>(), reason: '$locale $key');
          expect((arb[key] as String).isNotEmpty, isTrue,
              reason: '$locale $key');
        }
      }
    });
  });

  group('feedback modal override prefill', () {
    late AppLocalizations l10n;

    setUpAll(() async {
      l10n = await AppLocalizations.delegate.load(const Locale('en'));
    });

    testWidgets(
      'draft prefills performed values, rating row shows proposed dose',
      (tester) async {
        FeedbackResult? captured;
        tester.view.physicalSize = const Size(1200, 2400);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.reset);
        final draft = ActivityOverrideDraft();
        draft.set(_bench(), weightKg: 30);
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
            home: Scaffold(
              body: Builder(
                builder: (context) => TextButton(
                  onPressed: () async {
                    captured = await FeedbackModal.show(
                      context,
                      _training(),
                      initialActuals: draft.actuals,
                    );
                  },
                  child: const Text('open'),
                ),
              ),
            ),
          ),
        );
        await tester.tap(find.text('open'));
        await tester.pumpAndSettle();

        // the rating anchor text and both doses on the rating row
        expect(find.text(l10n.ratingRefersToProposed), findsOneWidget);
        expect(
          find.text(
            '${l10n.proposedDose('40kg×8')} · ${l10n.performedDose('30kg×8')}',
          ),
          findsOneWidget,
        );
        // the untouched exercise shows its proposed dose alone
        expect(find.text(l10n.proposedDose('45s')), findsOneWidget);

        await tester.tap(find.byIcon(Icons.thumb_up_outlined));
        await tester.pumpAndSettle();
        await tester.ensureVisible(find.text(l10n.complete));
        await tester.tap(find.text(l10n.complete));
        await tester.pumpAndSettle();

        // submit contract unchanged: the draft rides as actuals
        expect(captured, isNotNull);
        expect(captured!.activityActuals['act-1']!.weightKg, 30);
        expect(captured!.activityActuals.containsKey('act-2'), isFalse);
        expect(
          captured!.feedback.activityActuals['act-1'],
          {'weightKg': 30.0},
        );
      },
    );

    testWidgets('no draft shows proposed dose only', (tester) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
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
          home: Scaffold(
            body: Builder(
              builder: (context) => TextButton(
                onPressed: () => FeedbackModal.show(
                  context,
                  _training(),
                  initialActuals: {
                    'act-1': ActivityActual(weightKg: 40),
                  },
                ),
                child: const Text('open'),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      expect(find.text(l10n.proposedDose('40kg×8')), findsOneWidget);
    });
  });
}
