import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/dto/post_plan_generate_response.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/available_exercise_type.dart';
import 'package:vigor/models/profile.dart';
import 'package:vigor/models/progress.dart';
import 'package:vigor/models/plan.dart';
import 'package:vigor/models/plan_day.dart';
import 'package:vigor/models/plan_postpone.dart';
import 'package:vigor/models/training.dart';
import 'package:vigor/models/user.dart';
import 'package:vigor/models/weekly_target.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/gym_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/progress_service.dart';
import 'package:vigor/services/plan_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/services/training_service.dart';
import 'package:vigor/widgets/training_generation_modal.dart';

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
  @override
  Future<ApiResponse<List<Training>>> getTrainings() async =>
      ApiResponse.success(const [], 200);
}

Training _training() => Training(
  id: 'training-1',
  name: 'Legs',
  description: '',
  methodology: 'plan',
  duration: 60,
  equipment: const [],
  goals: const [],
  muscles: const [],
  request: '',
  references: const [],
  factIndices: const [],
  routines: const [],
  hasHealthSession: false,
  createdAt: DateTime(2026, 12, 27),
  userId: 'user-1',
  planId: 'plan-1',
  planDayId: 'day-2',
);

Plan _plan({required String id, required bool archived}) => Plan(
  id: id,
  name: archived ? 'Old Block' : 'Block A',
  archived: archived,
  nextDayId: 'day-2',
  days: [
    PlanDay(
      id: 'day-1',
      label: 'Push',
      warmup: const [],
      work: const [],
      cooldown: const [],
    ),
    PlanDay(
      id: 'day-2',
      label: 'Legs',
      warmup: const [],
      work: const [],
      cooldown: const [],
    ),
  ],
);

class _FakePlanService extends PlanService {
  bool postponeNext = false;
  bool failFetch = false;
  List<Plan> plans = [
    _plan(id: 'plan-1', archived: false),
    _plan(id: 'plan-2', archived: true),
  ];
  String? generatedPlanId;
  String? generatedDayId;

  @override
  Future<ApiResponse<List<Plan>>> getPlans() async => failFetch
      ? ApiResponse.error('no backend', 500)
      : ApiResponse.success(plans, 200);

  @override
  Future<ApiResponse<PostPlanGenerateResponse>> generatePlan({
    required String planId,
    String? dayId,
    String? gymId,
  }) async {
    generatedPlanId = planId;
    generatedDayId = dayId;
    if (postponeNext) {
      return ApiResponse.success(
        PostPlanGenerateResponse(
          postpone: PlanPostpone(readinessScore: 21, dayId: dayId ?? ''),
        ),
        200,
      );
    }
    return ApiResponse.success(
      PostPlanGenerateResponse(training: _training()),
      200,
    );
  }
}

class _TestServiceLocator extends ServiceLocator {
  final GymService gym;
  final ProgressService progress;
  final TrainingService training;
  final PlanService plan;

  // ignore: use_super_parameters — the superclass parameters are private
  _TestServiceLocator(
    SecureStorageService storage,
    PreferencesService prefs, {
    required this.gym,
    required this.progress,
    required this.training,
    required this.plan,
  }) : super(storage, prefs);

  @override
  GymService get gymService => gym;

  @override
  ProgressService get progressService => progress;

  @override
  TrainingService get trainingService => training;

  @override
  PlanService get planService => plan;
}

class _TestAuthProvider extends AuthProvider {
  _TestAuthProvider()
    : super(authService: AuthService(storageService: SecureStorageService()));

  @override
  User? get currentUser => User(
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
}

void main() {
  late AppLocalizations l10n;
  late PreferencesService prefs;
  late _FakePlanService planService;
  late _TestServiceLocator locator;

  setUpAll(() async {
    l10n = await AppLocalizations.delegate.load(const Locale('en'));
  });

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    prefs = PreferencesService();
    await prefs.initialize();
    planService = _FakePlanService();
    locator = _TestServiceLocator(
      SecureStorageService(),
      prefs,
      gym: _FakeGymService(),
      progress: _FakeProgressService(),
      training: _FakeTrainingService(),
      plan: planService,
    );
  });

  tearDown(() {
    locator.dispose();
  });

  Future<void> pumpModal(
    WidgetTester tester, {
    bool calibrating = false,
    void Function(Training)? onSuccess,
  }) async {
    locator.isCalibratingNotifier.value = calibrating;
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<AuthProvider>.value(
            value: _TestAuthProvider(),
          ),
          ChangeNotifierProvider<ServiceLocator>.value(value: locator),
          Provider<PreferencesService>.value(value: prefs),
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
            body: TrainingGenerationModal(gyms: const [], onSuccess: onSuccess),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> enterPlanMode(WidgetTester tester) async {
    await tester.tap(find.text(l10n.planMode));
    await tester.pumpAndSettle();
  }

  Future<void> selectPlan(WidgetTester tester) async {
    await tester.tap(find.byKey(const ValueKey('plan-generation-dropdown')));
    await tester.pumpAndSettle();
    // archived plans never list in the selector
    expect(find.text('Old Block'), findsNothing);
    await tester.tap(find.text('Block A').last);
    await tester.pumpAndSettle();
  }

  testWidgets('plan mode blocks time and tuning, proposes next day', (
    tester,
  ) async {
    Training? generated;
    await pumpModal(tester, onSuccess: (training) => generated = training);
    await enterPlanMode(tester);

    // duration and advanced tuning are blocked in plan mode
    expect(find.text(l10n.duration), findsNothing);
    expect(find.text(l10n.advancedSettings), findsNothing);

    await selectPlan(tester);
    expect(find.text(l10n.planProposedDay('Legs')), findsOneWidget);
    final legsChip = tester.widget<ChoiceChip>(
      find.byKey(const ValueKey('plan-day-chip-day-2')),
    );
    expect(legsChip.selected, isTrue);

    await tester.tap(find.text(l10n.generate));
    await tester.pumpAndSettle();

    expect(planService.generatedPlanId, 'plan-1');
    expect(planService.generatedDayId, 'day-2');
    expect(generated?.id, 'training-1');

    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('day override forces another day', (tester) async {
    await pumpModal(tester);
    await enterPlanMode(tester);
    await selectPlan(tester);

    await tester.tap(find.byKey(const ValueKey('plan-day-chip-day-1')));
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.generate));
    await tester.pumpAndSettle();

    expect(planService.generatedDayId, 'day-1');

    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('postpone proposes custom or mobility, day stays queued', (
    tester,
  ) async {
    planService.postponeNext = true;
    await pumpModal(tester);
    await enterPlanMode(tester);
    await selectPlan(tester);

    await tester.tap(find.text(l10n.generate));
    await tester.pumpAndSettle();

    expect(find.text(l10n.planPostponeTitle), findsOneWidget);
    expect(find.text(l10n.planPostponeMessage(21)), findsOneWidget);

    await tester.tap(find.text(l10n.planPostponeCustom));
    await tester.pumpAndSettle();

    // back in custom mode: duration slider returns
    expect(find.text(l10n.duration), findsOneWidget);
  });

  testWidgets('no plan on the profile hides the plan tab', (tester) async {
    planService.plans = [];
    await pumpModal(tester);

    expect(find.text(l10n.planMode), findsNothing);
    expect(find.text(l10n.trainingRoutines), findsOneWidget);
    expect(find.text(l10n.sessionModeMobility), findsOneWidget);
  });

  testWidgets('archived-only plans hide the plan tab', (tester) async {
    planService.plans = [_plan(id: 'plan-2', archived: true)];
    await pumpModal(tester);

    expect(find.text(l10n.planMode), findsNothing);
    expect(find.text(l10n.trainingRoutines), findsOneWidget);
    expect(find.text(l10n.sessionModeMobility), findsOneWidget);
  });

  testWidgets('an active plan shows the plan tab', (tester) async {
    await pumpModal(tester);

    expect(find.text(l10n.planMode), findsOneWidget);
    expect(find.text(l10n.trainingRoutines), findsOneWidget);
    expect(find.text(l10n.sessionModeMobility), findsOneWidget);
  });

  testWidgets('a failed plan fetch hides the plan tab', (tester) async {
    planService.failFetch = true;
    await pumpModal(tester);

    expect(find.text(l10n.planMode), findsNothing);
  });

  testWidgets('a cached active plan seeds the plan tab', (tester) async {
    locator.plansNotifier.value = [
      _plan(id: 'plan-1', archived: false),
      _plan(id: 'plan-2', archived: true),
    ];
    planService.failFetch = true;
    await pumpModal(tester);

    // the seed shows the tab and a failed refresh keeps it
    expect(find.text(l10n.planMode), findsOneWidget);
  });

  testWidgets('calibration disables plan mode', (tester) async {
    await pumpModal(tester, calibrating: true);
    await tester.tap(find.text(l10n.planMode));
    await tester.pumpAndSettle();

    // still in custom training mode
    expect(find.text(l10n.duration), findsOneWidget);
    expect(
      find.byKey(const ValueKey('plan-generation-dropdown')),
      findsNothing,
    );
  });
}
