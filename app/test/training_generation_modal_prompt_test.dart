import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/available_exercise_type.dart';
import 'package:vigor/models/gym.dart';
import 'package:vigor/models/profile.dart';
import 'package:vigor/models/progress.dart';
import 'package:vigor/models/training.dart';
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
import 'package:vigor/widgets/adaptive/adaptive_switch.dart';
import 'package:vigor/widgets/adaptive/adaptive_text_field.dart';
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
  String? capturedPrompt;
  bool? capturedDisableGymPrompt;

  @override
  Future<ApiResponse<List<Training>>> getTrainings() async =>
      ApiResponse.success(const [], 200);

  @override
  Future<ApiResponse<Training>> generateTraining({
    int duration = 0,
    String gym = '',
    String? prompt,
    List<String>? equipment,
    List<String>? partners,
    bool? skipWarmupCooldown,
    bool disableGymPrompt = false,
    String? methodology,
    List<String>? goals,
    List<String>? muscles,
    List<String>? stillSoreMuscles,
    String? type,
    void Function(int attempt)? onRetry,
    void Function(String step)? onStep,
    void Function()? onStillGenerating,
    Duration? pollIntervalOverride,
    Duration? pollTimeoutOverride,
    Duration? pollHardTimeoutOverride,
  }) async {
    capturedPrompt = prompt;
    capturedDisableGymPrompt = disableGymPrompt;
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

User _userWithPrompt(String prompt) => User(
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
    prompt: prompt,
    healthDisconnected: false,
    data: const {},
    userId: 'user-1',
  ),
);

void main() {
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

  Future<void> pumpModal(
    WidgetTester tester, {
    required String storedPrompt,
    bool calibrating = false,
    List<Gym> gyms = const [],
  }) async {
    locator.isCalibratingNotifier.value = calibrating;
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<AuthProvider>.value(
            value: _TestAuthProvider(_userWithPrompt(storedPrompt)),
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
          home: Scaffold(body: TrainingGenerationModal(gyms: gyms)),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Finder promptField() => find.byWidgetPredicate(
    (w) => w is AdaptiveTextField && w.labelText == l10n.customPromptOptional,
  );

  String promptText(WidgetTester tester) =>
      tester.widget<AdaptiveTextField>(promptField()).controller!.text;

  Future<void> expandAdvanced(WidgetTester tester) async {
    await tester.tap(find.text(l10n.advancedSettings));
    await tester.pumpAndSettle();
  }

  testWidgets('pre-fills the prompt field with the stored default prompt', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    expect(promptField(), findsOneWidget);
    expect(promptText(tester).trim(), 'avoid high-impact jumps');
    expect(promptText(tester).startsWith('avoid high-impact jumps'), isTrue);
  });

  testWidgets('toggle off removes the stored block and keeps the request', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    // the user types a request after the pre-filled sticky text
    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'avoid high-impact jumps\n\nfocus on legs',
    );
    await tester.pump();

    expect(find.byType(AdaptiveSwitch), findsNWidgets(2));
    final defaultPromptToggle = find.byType(AdaptiveSwitch).first;
    await tester.ensureVisible(defaultPromptToggle);
    await tester.tap(defaultPromptToggle);
    await tester.pumpAndSettle();
    expect(promptText(tester), 'focus on legs');

    // toggling back on appends the stored prompt exactly once
    await tester.ensureVisible(defaultPromptToggle);
    await tester.tap(defaultPromptToggle);
    await tester.pumpAndSettle();
    final text = promptText(tester);
    expect(text, 'focus on legs\n\navoid high-impact jumps');
    expect('avoid high-impact jumps'.allMatches(text).length, 1);
  });

  testWidgets('generate sends the merged prompt exactly as shown', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'avoid high-impact jumps\n\nfocus on legs',
    );
    await tester.pump();

    await tester.tap(find.text(l10n.generate));
    // flush the error notification timer before the test ends
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();

    expect(
      trainingService.capturedPrompt,
      'avoid high-impact jumps\n\nfocus on legs',
    );
  });

  testWidgets('calibration shows no pre-fill, no toggle, null prompt', (
    tester,
  ) async {
    await pumpModal(
      tester,
      storedPrompt: 'avoid high-impact jumps',
      calibrating: true,
    );

    expect(find.text(l10n.useDefaultPrompt), findsNothing);

    await tester.tap(find.text(l10n.generate));
    // flush the error notification timer before the test ends
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();

    expect(trainingService.capturedPrompt, isNull);
  });

  testWidgets('gym prompt toggle defaults on and opts out per generation', (
    tester,
  ) async {
    await prefs.setDefaultGymId('gym-1');
    await pumpModal(
      tester,
      storedPrompt: '',
      gyms: [
        Gym(
          id: 'gym-1',
          name: 'Home',
          equipment: const ['dumbbell'],
          prompt: 'start with 5 minutes on the treadmill',
        ),
      ],
    );
    await expandAdvanced(tester);

    expect(find.text(l10n.useGymPrompt), findsOneWidget);
    expect(find.text('start with 5 minutes on the treadmill'), findsOneWidget);

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedDisableGymPrompt, isFalse);

    final gymToggle = find.byType(AdaptiveSwitch).first;
    await tester.ensureVisible(gymToggle);
    await tester.tap(gymToggle);
    await tester.pumpAndSettle();

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedDisableGymPrompt, isTrue);
  });

  testWidgets('no stored prompt leaves the field empty and hides the toggle', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '');
    await expandAdvanced(tester);

    expect(promptText(tester), isEmpty);
    expect(find.text(l10n.useDefaultPrompt), findsNothing);
  });
}
