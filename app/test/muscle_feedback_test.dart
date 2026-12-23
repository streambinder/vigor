import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/activity.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/finalization_notice.dart';
import 'package:vigor/models/available_exercise_type.dart';
import 'package:vigor/models/block.dart';
import 'package:vigor/models/profile.dart';
import 'package:vigor/models/progress.dart';
import 'package:vigor/models/routine.dart';
import 'package:vigor/models/training.dart';
import 'package:vigor/models/training_feedback.dart';
import 'package:vigor/models/user.dart';
import 'package:vigor/models/weekly_target.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/gym_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/progress_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/services/training_service.dart';
import 'package:vigor/utils/feedback_modal.dart';
import 'package:vigor/utils/muscle_feedback.dart';
import 'package:vigor/widgets/training_generation_modal.dart';

// Clearly fake fixtures: invented exercises, no real session data.
Activity _activity(String id, List<String> primaryMuscles) => Activity(
  id: id,
  blockId: 'block-1',
  exerciseId: 'exercise-$id',
  name: 'Fake Exercise $id',
  duration: 0,
  reps: 10,
  weightKg: 0,
  modifiers: const [],
  rest: 60,
  detail: {'name': 'Fake Exercise $id', 'primaryMuscles': primaryMuscles},
);

Routine _routine(String type, List<Activity> activities) => Routine(
  id: 'routine-$type',
  trainingId: 'training-1',
  type: type,
  rest: 60,
  blocks: [
    Block(
      id: 'block-1',
      routineId: 'routine-$type',
      repeats: 1,
      rest: 60,
      activities: activities,
    ),
  ],
);

Training _training({
  List<Routine> routines = const [],
  DateTime? completedAt,
}) => Training(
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
  routines: routines,
  completedAt: completedAt,
  hasHealthSession: false,
  createdAt: DateTime(2026, 1, 1),
  userId: 'user-1',
);

Training _session(List<String> primaries, {DateTime? completedAt}) => _training(
  routines: [
    _routine('work', [_activity('act-1', primaries)]),
  ],
  completedAt: completedAt,
);

void main() {
  group('trainedPrimaryMuscles', () {
    test('work primaries only, deduplicated, canonical order', () {
      final training = _training(
        routines: [
          _routine('warmup', [
            _activity('act-w', ['shoulders']),
          ]),
          _routine('work', [
            _activity('act-1', ['legs', 'glutes']),
            _activity('act-2', ['chest', 'legs']),
          ]),
          _routine('cooldown', [
            _activity('act-c', ['back']),
          ]),
        ],
      );
      expect(trainedPrimaryMuscles(training), ['chest', 'glutes', 'legs']);
    });

    test('unknown groups and missing detail contribute nothing', () {
      final training = _training(
        routines: [
          _routine('work', [
            _activity('act-1', ['neck', 'chest']),
            Activity(
              id: 'act-2',
              blockId: 'block-1',
              exerciseId: 'exercise-act-2',
              name: 'Fake Exercise act-2',
              duration: 0,
              reps: 10,
              weightKg: 0,
              modifiers: const [],
              rest: 60,
              detail: const {},
            ),
          ]),
        ],
      );
      expect(trainedPrimaryMuscles(training), ['chest']);
    });
  });

  group('stillSoreCandidates', () {
    final now = DateTime(2026, 1, 10, 12);

    test('fresh last session asks about its primaries', () {
      final trainings = [
        _session(['chest'], completedAt: now.subtract(const Duration(days: 3))),
        _session([
          'legs',
          'core',
        ], completedAt: now.subtract(const Duration(days: 1))),
        _session(['back']), // generated, never completed
      ];
      expect(stillSoreCandidates(trainings, now), ['core', 'legs']);
    });

    test('window edge: exactly 4 days asks, beyond asks nothing', () {
      final atEdge = [
        _session(['chest'], completedAt: now.subtract(stillSoreWindow)),
      ];
      expect(stillSoreCandidates(atEdge, now), ['chest']);

      final stale = [
        _session(
          ['chest'],
          completedAt: now.subtract(
            stillSoreWindow + const Duration(seconds: 1),
          ),
        ),
      ];
      expect(stillSoreCandidates(stale, now), isEmpty);
    });

    test('no completed session asks nothing', () {
      expect(stillSoreCandidates(const [], now), isEmpty);
      expect(
        stillSoreCandidates([
          _session(['chest']),
        ], now),
        isEmpty,
      );
    });

    test('last session without primaries never falls back to an older one', () {
      final trainings = [
        _session(['chest'], completedAt: now.subtract(const Duration(days: 2))),
        _session(const [], completedAt: now.subtract(const Duration(hours: 5))),
      ];
      expect(stillSoreCandidates(trainings, now), isEmpty);
    });
  });

  group('payloads', () {
    test('challenge sends deviations only, canonical order', () {
      expect(
        muscleChallengePayload({
          'legs': 2,
          'chest': 0,
          'back': 1,
        }, hadStored: false),
        {'chest': 0, 'legs': 2},
      );
    });

    test('challenge all-neutral sends nothing, or clears a stored value', () {
      expect(
        muscleChallengePayload({'chest': 1, 'legs': 1}, hadStored: false),
        isNull,
      );
      expect(muscleChallengePayload({'chest': 1}, hadStored: true), isEmpty);
    });

    test('joint pain sends the selection only, or clears a stored value', () {
      expect(jointPainPayload({'legs', 'shoulders'}, hadStored: false), [
        'shoulders',
        'legs',
      ]);
      expect(jointPainPayload(const {}, hadStored: false), isNull);
      expect(jointPainPayload(const {}, hadStored: true), isEmpty);
    });
  });

  group('feedback modal gestures', () {
    late AppLocalizations l10n;

    setUpAll(() async {
      l10n = await AppLocalizations.delegate.load(const Locale('en'));
    });

    Future<void> completeModal(WidgetTester tester) async {
      await tester.ensureVisible(find.text(l10n.complete));
      await tester.tap(find.text(l10n.complete));
      await tester.pumpAndSettle();
    }

    testWidgets('minimum stays 2 touches: quality plus Complete', (
      tester,
    ) async {
      FeedbackResult? captured;
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final training = _session(['chest', 'legs']);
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
                  captured = await FeedbackModal.show(context, training);
                },
                child: const Text('open'),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      // challenge section present, trained primaries only: no back row
      expect(find.text(l10n.muscleChallengeTitle), findsOneWidget);
      expect(
        find.byKey(const ValueKey('muscle-challenge-chest')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('muscle-challenge-legs')),
        findsOneWidget,
      );
      expect(find.byKey(const ValueKey('muscle-challenge-back')), findsNothing);
      // joint pain collapsed: zero gestures in the normal case
      expect(find.byKey(const ValueKey('joint-pain-chest')), findsNothing);

      // touch 1: quality; touch 2: Complete
      await tester.tap(find.byIcon(Icons.thumb_up_outlined));
      await tester.pumpAndSettle();
      await completeModal(tester);

      expect(captured, isNotNull);
      expect(captured!.feedback.quality, isTrue);
      expect(captured!.muscleChallenge, isNull);
      expect(captured!.jointPainMuscles, isNull);
      expect(captured!.feedback.muscleChallenge, isNull);
      expect(captured!.feedback.jointPainMuscles, isNull);
    });

    testWidgets('one deviation costs one extra gesture, sends only it', (
      tester,
    ) async {
      FeedbackResult? captured;
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final training = _session(['chest', 'legs']);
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
                  captured = await FeedbackModal.show(context, training);
                },
                child: const Text('open'),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.thumb_up_outlined));
      await tester.pumpAndSettle();
      // the single extra gesture: chest barely challenged
      final barely = find.descendant(
        of: find.byKey(const ValueKey('muscle-challenge-chest')),
        matching: find.text(l10n.muscleChallengeBarely),
      );
      await tester.ensureVisible(barely);
      await tester.tap(barely);
      await tester.pumpAndSettle();
      await completeModal(tester);

      expect(captured, isNotNull);
      expect(captured!.muscleChallenge, {'chest': 0});
      expect(captured!.jointPainMuscles, isNull);
    });

    testWidgets('joint pain is one conditional tap plus the muscle', (
      tester,
    ) async {
      FeedbackResult? captured;
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final training = _session(['chest', 'legs']);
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
                  captured = await FeedbackModal.show(context, training);
                },
                child: const Text('open'),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.thumb_up_outlined));
      await tester.pumpAndSettle();
      final toggle = find.byKey(const ValueKey('joint-pain-toggle'));
      await tester.ensureVisible(toggle);
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      // every group is offered once expanded, secondaries included
      final shoulders = find.byKey(const ValueKey('joint-pain-shoulders'));
      await tester.ensureVisible(shoulders);
      // pain chip labels stay readable in both states: dark text
      // on the surface unselected, washi on solid crimson selected
      final unselected = tester.widget<FilterChip>(shoulders);
      expect(
        (unselected.label as Text).style?.color,
        VigorColors.lightTextPrimary,
      );
      expect(unselected.backgroundColor, VigorColors.lightSurface);
      await tester.tap(shoulders);
      await tester.pumpAndSettle();
      final selected = tester.widget<FilterChip>(shoulders);
      expect((selected.label as Text).style?.color, VigorColors.washi);
      expect(selected.selectedColor, VigorColors.crimson);
      expect(selected.checkmarkColor, VigorColors.washi);
      await completeModal(tester);

      expect(captured, isNotNull);
      expect(captured!.jointPainMuscles, ['shoulders']);
      expect(captured!.muscleChallenge, isNull);
    });

    testWidgets('update prefills stored values and can clear them', (
      tester,
    ) async {
      FeedbackResult? captured;
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final training = _session(['chest', 'legs']);
      final existing = TrainingFeedback(
        id: 'feedback-1',
        trainingId: 'training-1',
        userId: 'user-1',
        quality: true,
        qualityReason: '',
        message: '',
        activityFeedback: const {},
        activityActuals: const {},
        muscleChallenge: const {'chest': 0},
        jointPainMuscles: const ['legs'],
        createdAt: DateTime(2026, 1, 1),
      );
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
                  captured = await FeedbackModal.showForUpdate(
                    context,
                    training,
                    existingFeedback: existing,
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

      // stored joint pain starts expanded; deselect it and move
      // chest back to neutral, then complete (quality prefilled)
      final legs = find.byKey(const ValueKey('joint-pain-legs'));
      await tester.ensureVisible(legs);
      await tester.tap(legs);
      await tester.pumpAndSettle();
      final right = find.descendant(
        of: find.byKey(const ValueKey('muscle-challenge-chest')),
        matching: find.text(l10n.muscleChallengeRight),
      );
      await tester.ensureVisible(right);
      await tester.tap(right);
      await tester.pumpAndSettle();
      await completeModal(tester);

      expect(captured, isNotNull);
      expect(captured!.muscleChallenge, isEmpty);
      expect(captured!.jointPainMuscles, isEmpty);
    });
  });

  group('still-sore chips at generation', () {
    late AppLocalizations l10n;
    late PreferencesService prefs;
    late _FakeTrainingService trainingService;
    late _TestServiceLocator locator;

    setUpAll(() async {
      l10n = await AppLocalizations.delegate.load(const Locale('en'));
    });

    setUp(() async {
      SharedPreferences.setMockInitialValues({});
      prefs = PreferencesService();
      await prefs.initialize();
      trainingService = _FakeTrainingService();
      locator = _TestServiceLocator(
        SecureStorageService(),
        prefs,
        gym: _FakeGymService(),
        progress: _FakeProgressService(),
        training: trainingService,
      );
    });

    tearDown(() {
      locator.dispose();
    });

    Future<void> pumpModal(WidgetTester tester) async {
      await tester.pumpWidget(
        MultiProvider(
          providers: [
            ChangeNotifierProvider<AuthProvider>.value(
              value: _TestAuthProvider(_fakeUser()),
            ),
            ChangeNotifierProvider<ServiceLocator>.value(value: locator),
            Provider<PreferencesService>.value(value: prefs),
          ],
          child: const MaterialApp(
            locale: Locale('en'),
            localizationsDelegates: [
              AppLocalizations.delegate,
              GlobalMaterialLocalizations.delegate,
              GlobalWidgetsLocalizations.delegate,
              GlobalCupertinoLocalizations.delegate,
            ],
            supportedLocales: AppLocalizations.supportedLocales,
            home: Scaffold(body: TrainingGenerationModal(gyms: [])),
          ),
        ),
      );
      await tester.pumpAndSettle();
    }

    Future<void> generate(WidgetTester tester) async {
      await tester.tap(find.text(l10n.generate));
      // flush the error notification timer before the test ends
      await tester.pump(const Duration(seconds: 10));
      await tester.pumpAndSettle();
    }

    testWidgets('fresh last session: chips shown, generate skips in 1 tap', (
      tester,
    ) async {
      trainingService.trainings = [
        _session([
          'chest',
          'legs',
        ], completedAt: DateTime.now().subtract(const Duration(days: 1))),
      ];
      await pumpModal(tester);

      expect(find.text(l10n.stillSoreTitle), findsOneWidget);
      expect(find.byKey(const ValueKey('still-sore-chest')), findsOneWidget);
      expect(find.byKey(const ValueKey('still-sore-legs')), findsOneWidget);
      expect(find.byKey(const ValueKey('still-sore-back')), findsNothing);

      await generate(tester);
      expect(trainingService.capturedStillSore, isNull);
    });

    testWidgets('selected chip rides the generation request', (tester) async {
      trainingService.trainings = [
        _session([
          'chest',
          'legs',
        ], completedAt: DateTime.now().subtract(const Duration(days: 1))),
      ];
      await pumpModal(tester);

      await tester.tap(find.byKey(const ValueKey('still-sore-legs')));
      await tester.pumpAndSettle();
      await generate(tester);

      expect(trainingService.capturedStillSore, ['legs']);
    });

    testWidgets('stale last session: no chips, flow unchanged', (tester) async {
      trainingService.trainings = [
        _session([
          'chest',
          'legs',
        ], completedAt: DateTime.now().subtract(const Duration(days: 5))),
      ];
      await pumpModal(tester);

      expect(find.text(l10n.stillSoreTitle), findsNothing);
      expect(find.byKey(const ValueKey('still-sore-chest')), findsNothing);

      await generate(tester);
      expect(trainingService.capturedStillSore, isNull);
    });

    testWidgets('no completed session: no chips', (tester) async {
      trainingService.trainings = [
        _session(['chest']),
      ];
      await pumpModal(tester);

      expect(find.text(l10n.stillSoreTitle), findsNothing);
    });
  });
}

User _fakeUser() => User(
  id: 'user-1',
  email: 'user@example.com',
  profile: Profile(
    firstName: 'Test',
    lastName: 'User',
    birthdate: DateTime(1990, 5, 17),
    gender: 'male',
    language: 'english',
    height: 180,
    weight: 80,
    prompt: '',
    healthDisconnected: false,
    data: const {},
    userId: 'user-1',
  ),
);

class _FakeGymService extends GymService {
  @override
  Future<ApiResponse<List<String>>> getAvailableGoals() async =>
      ApiResponse.success(const [], 200);

  @override
  Future<ApiResponse<List<String>>> getAvailableMuscles() async =>
      ApiResponse.success(const [], 200);

  @override
  Future<ApiResponse<List<String>>> getAvailableMethodologies() async =>
      ApiResponse.success(const [], 200);

  @override
  Future<ApiResponse<List<AvailableExerciseType>>> getAvailableTypes(
    List<String> equipment,
  ) async => ApiResponse.success(const [], 200);
}

class _FakeProgressService extends ProgressService {
  @override
  Future<ApiResponse<Progress>> getProgress() async =>
      ApiResponse.error('no backend', 500);

  @override
  Future<ApiResponse<WeeklyTarget>> getWeeklyTarget() async =>
      ApiResponse.error('no backend', 500);
}

class _FakeTrainingService extends TrainingService {
  List<Training> trainings = const [];
  List<String>? capturedStillSore;
  bool generateCalled = false;

  @override
  Future<ApiResponse<List<Training>>> getTrainings() async =>
      ApiResponse.success(trainings, 200);

  @override
  Future<ApiResponse<Training>> generateTraining({
    int duration = 0,
    String gym = '',
    String? prompt,
    List<String>? equipment,
    List<String>? partners,
    bool? skipWarmupCooldown,
    bool disableGymPrompt = false,
    bool disableDefaultPrompt = false,
    String? methodology,
    List<String>? goals,
    List<String>? muscles,
    List<String>? stillSoreMuscles,
    String? type,
    void Function(int attempt)? onRetry,
    void Function(String step, FinalizationNotice? notice)? onStep,
    void Function()? onStillGenerating,
    Duration? pollIntervalOverride,
    Duration? pollTimeoutOverride,
    Duration? pollHardTimeoutOverride,
  }) async {
    generateCalled = true;
    capturedStillSore = stillSoreMuscles;
    return ApiResponse.error('no backend', 500);
  }
}

class _TestServiceLocator extends ServiceLocator {
  final GymService gym;
  final ProgressService progress;
  final TrainingService training;

  // ignore: use_super_parameters — the superclass parameters are private
  _TestServiceLocator(
    SecureStorageService storage,
    PreferencesService prefs, {
    required this.gym,
    required this.progress,
    required this.training,
  }) : super(storage, prefs);

  @override
  GymService get gymService => gym;

  @override
  ProgressService get progressService => progress;

  @override
  TrainingService get trainingService => training;
}

class _TestAuthProvider extends AuthProvider {
  final User _user;

  _TestAuthProvider(this._user)
    : super(authService: AuthService(storageService: SecureStorageService()));

  @override
  User? get currentUser => _user;
}
