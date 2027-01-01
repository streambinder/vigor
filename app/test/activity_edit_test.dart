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
import 'package:vigor/dto/post_activity_alternative_request.dart';
import 'package:vigor/dto/post_activity_alternative_response.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/activity.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/services/plan_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/utils/activity_override.dart';
import 'package:vigor/utils/feedback_modal.dart';
import 'package:vigor/widgets/activity_edit_modal.dart';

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

void main() {
  group('edit modal strings', () {
    test('all ten locales carry the edit keys', () {
      const keys = [
        'editExercise',
        'randomExercise',
        'restSecondsLabel',
        'failedToFetchAlternative',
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
      }
    });
  });

  group('alternative request', () {
    test('serializes the excluded performed exercise id', () {
      final request = PostActivityAlternativeRequest(
        excludeExerciseId: 'fake-push',
      );
      expect(request.toJson(), {'exclude_exercise_id': 'fake-push'});
      final roundTrip = PostActivityAlternativeRequest.fromJson(
        request.toJson(),
      );
      expect(roundTrip.excludeExerciseId, 'fake-push');
    });
  });

  group('override draft exercise and rest', () {
    test('catalog pick records identity, explicit dose, rest', () {
      final draft = ActivityOverrideDraft();
      draft.set(
        _press(),
        reps: 12,
        weightKg: 40,
        rest: 90,
        performed: _item('fake-push', 'Fake Push', loadable: false),
      );
      final actual = draft.actualFor('act-1')!;
      expect(actual.exerciseId, 'fake-push');
      expect(actual.name, 'Fake Push');
      expect(actual.reps, 12);
      // not loadable: no weight inherits from the proposal
      expect(actual.weightKg, isNull);
      expect(actual.rest, 90);
    });

    test('reverting the exercise keeps dose and rest deviations', () {
      final draft = ActivityOverrideDraft();
      draft.set(
        _press(),
        reps: 12,
        rest: 90,
        performed: _item('fake-push', 'Fake Push', loadable: false),
      );
      draft.set(
        _press(),
        reps: 12,
        weightKg: 40,
        rest: 90,
        performed: _item('fake-press', 'Fake Press', loadable: true),
      );
      final actual = draft.actualFor('act-1')!;
      expect(actual.exerciseId, isNull);
      expect(actual.reps, 12);
      expect(actual.rest, 90);
    });

    test('rest back to the proposal reverts the entry', () {
      final draft = ActivityOverrideDraft();
      draft.set(_press(), rest: 90);
      expect(draft.actualFor('act-1')!.rest, 90);
      draft.set(_press(), reps: 8, weightKg: 40, rest: 60);
      expect(draft.isEmpty, isTrue);
    });

    test('feedback carries the rest deviation through', () {
      final actual = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '8',
        duration: '0',
        weight: '40',
        skipped: false,
        rest: 90,
      );
      expect(actual!.rest, 90);
      expect(actual.reps, isNull);

      final swapped = activityActualFromDraft(
        activity: _press(),
        name: 'Fake Press',
        reps: '12',
        duration: '0',
        weight: '0',
        skipped: false,
        performed: _item('fake-push', 'Fake Push', loadable: false),
        rest: 30,
      );
      expect(swapped!.exerciseId, 'fake-push');
      expect(swapped.rest, 30);
    });
  });

  group('activity edit modal', () {
    late AppLocalizations l10n;

    setUpAll(() async {
      l10n = await AppLocalizations.delegate.load(const Locale('en'));
      SharedPreferences.setMockInitialValues({});
    });

    Future<ActivityEditResult?> openModal(
      WidgetTester tester, {
      required void Function(ActivityEditResult?) onResult,
      String? Function(String?)? onExclude,
    }) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final prefs = PreferencesService();
      await prefs.initialize();
      final locator = _TestServiceLocator(
        SecureStorageService(),
        prefs,
        plan: _FakePlanService(),
      );
      await tester.pumpWidget(
        ChangeNotifierProvider<ServiceLocator>.value(
          value: locator,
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
                    final result = await showActivityEditModal(
                      context,
                      activity: _press(),
                      proposed: _item(
                        'fake-press',
                        'Fake Press',
                        loadable: true,
                      ),
                      onRandom: (exclude) async {
                        onExclude?.call(exclude);
                        return PostActivityAlternativeResponse(
                          exercise: _item(
                            'fake-push',
                            'Fake Push',
                            loadable: false,
                          ),
                        );
                      },
                    );
                    onResult(result);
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
      return null;
    }

    testWidgets('boxes, random, catalog, revert, save in one modal', (
      tester,
    ) async {
      ActivityEditResult? result;
      String? excluded;
      await openModal(
        tester,
        onResult: (value) => result = value,
        onExclude: (exclude) => excluded = exclude,
      );

      // reps, weight, and rest boxes; no duration for a reps mode
      expect(find.byKey(const ValueKey('override-reps')), findsOneWidget);
      expect(find.byKey(const ValueKey('override-weight')), findsOneWidget);
      expect(find.byKey(const ValueKey('override-rest')), findsOneWidget);
      expect(find.byKey(const ValueKey('override-duration')), findsNothing);
      // random button and the catalog selection below it
      expect(find.text(l10n.randomExercise), findsOneWidget);
      expect(
        find.byKey(const ValueKey('edit-catalog-item-fake-hold')),
        findsOneWidget,
      );

      // random proposes the alternative as an override: title
      // changes, weight box leaves (not loadable), revert appears
      await tester.tap(find.byKey(const ValueKey('edit-random')));
      await tester.pumpAndSettle();
      expect(excluded, 'fake-press');
      expect(find.text('Fake Push'), findsWidgets);
      expect(find.byKey(const ValueKey('override-weight')), findsNothing);
      expect(
        find.byKey(const ValueKey('edit-revert-exercise')),
        findsOneWidget,
      );

      // reverting the exercise restores the proposal and its boxes
      await tester.tap(find.byKey(const ValueKey('edit-revert-exercise')));
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('override-weight')), findsOneWidget);
      expect(find.byKey(const ValueKey('edit-revert-exercise')), findsNothing);

      // catalog pick: duration mode swaps the reps box for duration
      await tester.tap(
        find.byKey(const ValueKey('edit-catalog-item-fake-hold')),
      );
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('override-duration')), findsOneWidget);
      expect(find.byKey(const ValueKey('override-reps')), findsNothing);

      await tester.enterText(find.byKey(const ValueKey('override-rest')), '90');
      await tester.tap(find.byKey(const ValueKey('edit-save')));
      await tester.pumpAndSettle();

      expect(result, isNotNull);
      expect(result!.performed.id, 'fake-hold');
      expect(result!.duration, 30);
      expect(result!.rest, 90);
    });

    testWidgets('revert all returns every change to the proposal', (
      tester,
    ) async {
      ActivityEditResult? result;
      await openModal(tester, onResult: (value) => result = value);

      await tester.tap(
        find.byKey(const ValueKey('edit-catalog-item-fake-push')),
      );
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(const ValueKey('override-reps')), '12');
      await tester.enterText(find.byKey(const ValueKey('override-rest')), '90');

      await tester.tap(find.byKey(const ValueKey('edit-revert-all')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('edit-save')));
      await tester.pumpAndSettle();

      expect(result, isNotNull);
      expect(result!.performed.id, 'fake-press');
      expect(result!.reps, 8);
      expect(result!.weightKg, 40);
      expect(result!.rest, 60);
    });
  });
}
