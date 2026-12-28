import 'dart:convert';
import 'dart:io';

import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/dto/exercise_catalog_item.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/activity.dart';
import 'package:vigor/models/activity_actual.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/block.dart';
import 'package:vigor/models/routine.dart';
import 'package:vigor/models/training.dart';
import 'package:vigor/models/training_feedback.dart';
import 'package:vigor/services/plan_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/utils/feedback_modal.dart';
import 'package:vigor/utils/workout_summary.dart';

// Clearly fake fixtures: invented exercises, no real session data.
Activity _press() => Activity(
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
          activities: [_press()],
        ),
      ],
    ),
  ],
  hasHealthSession: false,
  createdAt: DateTime(2026, 1, 1),
  userId: 'user-1',
);

ExerciseCatalogItem _item(
  String id,
  String name, {
  String mode = 'reps',
  bool? loadable,
  List<String> muscles = const ['chest'],
}) => ExerciseCatalogItem(
  id: id,
  name: name,
  aliases: const [],
  equipment: const [],
  primaryMuscles: muscles,
  mode: mode,
  type: 'bodyweight',
  loadable: loadable,
);

class _FakePlanService extends PlanService {
  @override
  Future<ApiResponse<List<ExerciseCatalogItem>>> getExercises({
    bool forceRefresh = false,
  }) async => ApiResponse.success([
    _item('fake-press', 'Fake Press', loadable: true),
    _item('fake-push', 'Fake Push', loadable: false),
    _item(
      'fake-hold',
      'Fake Hold',
      mode: 'duration',
      loadable: false,
      muscles: const ['core'],
    ),
  ], 200);
}

class _TestServiceLocator extends ServiceLocator {
  final PlanService plan;

  // ignore: use_super_parameters — the superclass parameters are private
  _TestServiceLocator(
    SecureStorageService storage,
    PreferencesService prefs, {
    required this.plan,
  }) : super(storage, prefs);

  @override
  PlanService get planService => plan;
}

TrainingFeedback _storedFeedback(Map<String, dynamic> actuals) =>
    TrainingFeedback(
      id: 'fb-1',
      trainingId: 'training-1',
      userId: 'user-1',
      quality: true,
      qualityReason: '',
      message: '',
      activityFeedback: const {'fake-press': 'ok'},
      activityActuals: actuals,
      createdAt: DateTime(2026, 1, 1),
    );

void main() {
  group('activityActualFromDraft swap', () {
    test('payload carries identity, name snapshot, explicit dose', () {
      final actual = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '12',
        duration: '45',
        weight: '20',
        skipped: false,
        performed: _item('fake-push', 'Fake Push', loadable: false),
      );
      expect(actual!.exerciseId, 'fake-push');
      expect(actual.name, 'Fake Push');
      expect(actual.reps, 12);
      // duration and weight are not performed dimensions here:
      // nothing inherits from the proposal
      expect(actual.duration, isNull);
      expect(actual.weightKg, isNull);
    });

    test('duration mode records duration, loadable records weight', () {
      final held = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '12',
        duration: '45',
        weight: '20',
        skipped: false,
        performed: _item(
          'fake-hold',
          'Fake Hold',
          mode: 'duration',
          loadable: false,
        ),
      );
      expect(held!.duration, 45);
      expect(held.reps, isNull);
      expect(held.weightKg, isNull);

      final loaded = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '10',
        duration: '0',
        weight: '25',
        skipped: false,
        performed: _item('fake-row', 'Fake Row', loadable: true),
      );
      expect(loaded!.reps, 10);
      expect(loaded.weightKg, 25);
    });

    test('picking the proposed exercise is no swap', () {
      final actual = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '8',
        duration: '0',
        weight: '40',
        skipped: false,
        performed: _item('fake-press', 'Fake Press', loadable: true),
      );
      expect(actual, isNull);
    });

    test('skipped drops the swap', () {
      final actual = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '12',
        duration: '0',
        weight: '0',
        skipped: true,
        performed: _item('fake-push', 'Fake Push', loadable: false),
      );
      expect(actual!.skipped, isTrue);
      expect(actual.exerciseId, isNull);
    });
  });

  group('workout summary swap', () {
    test('summary names the performed exercise at its own dose', () {
      final summary = buildWorkoutSummary(
        _training(),
        actuals: {
          'act-1': ActivityActual(
            exerciseId: 'fake-push',
            name: 'Fake Push',
            reps: 12,
          ),
        },
        labels: (
          warmup: 'Warmup',
          work: 'Work',
          cooldown: 'Cooldown',
          rest: 'rest',
        ),
        dateText: '2026-01-01',
        methodologyLabel: 'Fake',
      );
      expect(summary, contains('- Fake Push: 12'));
      expect(summary, isNot(contains('40 kg')));
    });
  });

  group('swap strings', () {
    test('all ten locales carry the swap keys', () {
      const keys = [
        'swapExercise',
        'revertSwap',
        'proposedExercise',
        'planDeviationReasonFeedback',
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
          expect(
            (arb[key] as String).isNotEmpty,
            isTrue,
            reason: '$locale $key',
          );
        }
        expect(
          arb['proposedExercise'],
          contains('{exercise}'),
          reason: '$locale proposedExercise placeholder',
        );
      }
    });
  });

  group('feedback modal swap', () {
    late AppLocalizations l10n;
    late PreferencesService prefs;
    late _TestServiceLocator locator;

    setUpAll(() async {
      l10n = await AppLocalizations.delegate.load(const Locale('en'));
    });

    setUp(() async {
      SharedPreferences.setMockInitialValues({});
      prefs = PreferencesService();
      await prefs.initialize();
      locator = _TestServiceLocator(
        SecureStorageService(),
        prefs,
        plan: _FakePlanService(),
      );
    });

    tearDown(() => locator.dispose());

    Future<void> pumpModal(
      WidgetTester tester,
      void Function(FeedbackResult?) capture, {
      TrainingFeedback? existing,
    }) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        MultiProvider(
          providers: [
            ChangeNotifierProvider<ServiceLocator>.value(value: locator),
          ],
          child: MaterialApp(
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
                    capture(
                      existing == null
                          ? await FeedbackModal.show(context, _training())
                          : await FeedbackModal.showForUpdate(
                              context,
                              _training(),
                              existingFeedback: existing,
                            ),
                    );
                  },
                  child: const Text('open'),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
    }

    Future<void> pickSwap(WidgetTester tester, String itemId) async {
      final swapButton = find.byKey(const ValueKey('feedback-swap-act-1'));
      await tester.ensureVisible(swapButton);
      await tester.tap(swapButton);
      await tester.pumpAndSettle();
      expect(find.text(l10n.swapExercise), findsWidgets);
      final item = find.byKey(ValueKey('feedback-catalog-item-$itemId'));
      await tester.ensureVisible(item);
      await tester.tap(item);
      await tester.pumpAndSettle();
    }

    Future<void> complete(
      WidgetTester tester, {
      bool rateQuality = true,
    }) async {
      final thumb = find.byIcon(Icons.thumb_up_outlined);
      if (rateQuality && thumb.evaluate().isNotEmpty) {
        await tester.ensureVisible(thumb);
        await tester.tap(thumb);
        await tester.pumpAndSettle();
      }
      await tester.ensureVisible(find.text(l10n.complete));
      await tester.tap(find.text(l10n.complete));
      await tester.pumpAndSettle();
    }

    testWidgets('picker swap records performed identity and dose', (
      tester,
    ) async {
      FeedbackResult? captured;
      await pumpModal(tester, (r) => captured = r);

      await pickSwap(tester, 'fake-push');

      // performed name, muscles, and proposed identity show
      expect(find.text('Fake Push'), findsWidgets);
      expect(
        find.textContaining(l10n.proposedExercise('Fake Press')),
        findsOneWidget,
      );
      // dose fields derive from the performed mode: reps only,
      // prefilled from the current values, no weight field
      expect(find.text(l10n.repsLabel), findsOneWidget);
      expect(find.text(l10n.weightKg), findsNothing);
      expect(find.text(l10n.durationSecondsLabel), findsNothing);

      await complete(tester);
      expect(captured, isNotNull);
      final actual = captured!.activityActuals['act-1']!;
      expect(actual.exerciseId, 'fake-push');
      expect(actual.name, 'Fake Push');
      expect(actual.reps, 8);
      expect(actual.weightKg, isNull);
      // the rating stays keyed to the proposed exercise
      expect(captured!.activityFeedback, {'fake-press': 'ok'});
      expect(captured!.feedback.activityActuals['act-1'], {
        'reps': 8,
        'name': 'Fake Push',
        'exerciseId': 'fake-push',
      });
    });

    testWidgets('swap to duration exercise shows duration field only', (
      tester,
    ) async {
      FeedbackResult? captured;
      await pumpModal(tester, (r) => captured = r);

      await pickSwap(tester, 'fake-hold');
      expect(find.text(l10n.durationSecondsLabel), findsOneWidget);
      expect(find.text(l10n.repsLabel), findsNothing);
      expect(find.text(l10n.weightKg), findsNothing);

      await complete(tester);
      final actual = captured!.activityActuals['act-1']!;
      expect(actual.exerciseId, 'fake-hold');
      expect(actual.duration, 30);
      expect(actual.reps, isNull);
    });

    testWidgets('revert restores the proposed row and payload', (tester) async {
      FeedbackResult? captured;
      await pumpModal(tester, (r) => captured = r);

      await pickSwap(tester, 'fake-push');
      final revert = find.byKey(const ValueKey('feedback-swap-revert-act-1'));
      await tester.ensureVisible(revert);
      await tester.tap(revert);
      await tester.pumpAndSettle();
      expect(find.text('Fake Push'), findsNothing);

      await complete(tester);
      expect(captured!.activityActuals, isEmpty);
    });

    testWidgets('historical rename survives swap and revert', (tester) async {
      FeedbackResult? captured;
      await pumpModal(
        tester,
        (r) => captured = r,
        existing: _storedFeedback({
          'act-1': {'name': 'Renamed Press'},
        }),
      );
      expect(find.text('Renamed Press'), findsOneWidget);

      await pickSwap(tester, 'fake-push');
      final revert = find.byKey(const ValueKey('feedback-swap-revert-act-1'));
      await tester.ensureVisible(revert);
      await tester.tap(revert);
      await tester.pumpAndSettle();
      expect(find.text('Renamed Press'), findsOneWidget);

      await complete(tester, rateQuality: false);
      final actual = captured!.activityActuals['act-1']!;
      expect(actual.name, 'Renamed Press');
      expect(actual.exerciseId, isNull);
    });

    testWidgets('stored swap re-edits and revert clears it', (tester) async {
      FeedbackResult? captured;
      await pumpModal(
        tester,
        (r) => captured = r,
        existing: _storedFeedback({
          'act-1': {'exerciseId': 'fake-push', 'name': 'Fake Push', 'reps': 12},
        }),
      );
      // catalog enrichment resolves muscles and mode
      expect(find.text('Fake Push'), findsWidgets);
      expect(
        find.textContaining(l10n.proposedExercise('Fake Press')),
        findsOneWidget,
      );

      final revert = find.byKey(const ValueKey('feedback-swap-revert-act-1'));
      await tester.ensureVisible(revert);
      await tester.tap(revert);
      await tester.pumpAndSettle();

      await complete(tester, rateQuality: false);
      expect(captured!.activityActuals, isEmpty);
    });
  });
}
