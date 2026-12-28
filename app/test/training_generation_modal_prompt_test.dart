import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/finalization_notice.dart';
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
import 'package:vigor/widgets/segmented_control.dart';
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
  bool? capturedDisableDefaultPrompt;
  bool? capturedSkipWarmupCooldown;
  FinalizationNotice? noticeToEmit;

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
    capturedPrompt = prompt;
    capturedDisableGymPrompt = disableGymPrompt;
    capturedDisableDefaultPrompt = disableDefaultPrompt;
    capturedSkipWarmupCooldown = skipWarmupCooldown;
    final notice = noticeToEmit;
    if (notice != null) {
      onStep?.call('ADVERSARIAL_JUDGE', notice);
      await Future<void>.delayed(const Duration(milliseconds: 100));
    }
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
  User _user;

  _TestAuthProvider(this._user)
    : super(authService: AuthService(storageService: SecureStorageService()));

  @override
  User? get currentUser => _user;

  void updatePrompt(String prompt) {
    _user = _userWithPrompt(prompt);
    notifyListeners();
  }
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
  late _TestAuthProvider authProvider;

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
    bool reduceMotion = false,
    List<Gym> gyms = const [],
  }) async {
    locator.isCalibratingNotifier.value = calibrating;
    authProvider = _TestAuthProvider(_userWithPrompt(storedPrompt));
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<AuthProvider>.value(value: authProvider),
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
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(
              context,
            ).copyWith(disableAnimations: reduceMotion),
            child: child!,
          ),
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

  testWidgets('sticky prompt rides its check, custom field starts empty', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    expect(promptField(), findsOneWidget);
    expect(promptText(tester), isEmpty);
    expect(find.text(l10n.useDefaultPrompt), findsOneWidget);
    // the stored text shows under the check, like the gym prompt
    expect(find.text('avoid high-impact jumps'), findsOneWidget);
  });

  testWidgets('toggle opts out per generation, custom text untouched', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'focus on legs',
    );
    await tester.pump();

    expect(find.byType(AdaptiveSwitch), findsNWidgets(2));
    final defaultPromptToggle = find.byType(AdaptiveSwitch).first;
    await tester.ensureVisible(defaultPromptToggle);
    await tester.tap(defaultPromptToggle);
    await tester.pumpAndSettle();
    expect(promptText(tester), 'focus on legs');

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedPrompt, 'focus on legs');
    expect(trainingService.capturedDisableDefaultPrompt, isTrue);

    // toggling back on re-includes the sticky prompt server-side
    await tester.ensureVisible(defaultPromptToggle);
    await tester.tap(defaultPromptToggle);
    await tester.pumpAndSettle();
    expect(promptText(tester), 'focus on legs');

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedPrompt, 'focus on legs');
    expect(trainingService.capturedDisableDefaultPrompt, isFalse);
  });

  testWidgets('generate sends the custom prompt only, check on by default', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await expandAdvanced(tester);

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'focus on legs',
    );
    await tester.pump();

    await tester.tap(find.text(l10n.generate));
    // flush the error notification timer before the test ends
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();

    expect(trainingService.capturedPrompt, 'focus on legs');
    expect(trainingService.capturedDisableDefaultPrompt, isFalse);
  });

  testWidgets('finalization notice shows why and the restart node', (
    tester,
  ) async {
    trainingService.noticeToEmit = const FinalizationNotice(
      criterion: 'copy_truth',
      severity: 'major',
      responsibleStep: 'WRITE_COPY',
      restartStep: 'SELECT_EXERCISES',
      attempt: 1,
      nextAttempt: 2,
    );
    await pumpModal(tester, storedPrompt: '');

    await tester.tap(find.text(l10n.generate));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));

    expect(
      find.text(
        l10n.finalizationRetryMessage(
          l10n.finalizationReasonCopyTruth,
          l10n.generationNodeSelectExercises,
          2,
        ),
      ),
      findsOneWidget,
    );

    // flush the error notification timer before the test ends
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('calibration shows no toggle and sends null prompt', (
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

  testWidgets('warmup toggle persists and hides during calibration', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '');
    await expandAdvanced(tester);

    // default on; switching off persists to the preference
    // Settings owns, so the next open keeps it off (cycle 041)
    expect(prefs.warmupCooldown, isTrue);
    final warmupToggle = find.descendant(
      of: find.ancestor(
        of: find.text(l10n.includeWarmupCooldown),
        matching: find.byType(Row),
      ),
      matching: find.byType(AdaptiveSwitch),
    );
    await tester.ensureVisible(warmupToggle);
    await tester.tap(warmupToggle);
    await tester.pumpAndSettle();
    expect(prefs.warmupCooldown, isFalse);

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedSkipWarmupCooldown, isTrue);

    // reopening reads the persisted choice
    await pumpModal(tester, storedPrompt: '');
    await expandAdvanced(tester);
    final reopened = tester.widget<AdaptiveSwitch>(
      find.descendant(
        of: find.ancestor(
          of: find.text(l10n.includeWarmupCooldown),
          matching: find.byType(Row),
        ),
        matching: find.byType(AdaptiveSwitch),
      ),
    );
    expect(reopened.value, isFalse);
  });

  testWidgets('calibration hides the warmup toggle it would discard', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '', calibrating: true);
    await expandAdvanced(tester);
    expect(find.text(l10n.includeWarmupCooldown), findsNothing);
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

    // the switch on the gym row itself: the disabled profile
    // check now sits between it and warmup
    final gymToggle = find.descendant(
      of: find.ancestor(
        of: find.text(l10n.useGymPrompt),
        matching: find.byType(Row),
      ),
      matching: find.byType(AdaptiveSwitch),
    );
    // centered, clear of the error banner pinned at the top
    await Scrollable.ensureVisible(tester.element(gymToggle), alignment: 0.5);
    await tester.pumpAndSettle();
    await tester.tap(gymToggle);
    await tester.pumpAndSettle();

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedDisableGymPrompt, isTrue);
  });

  testWidgets('no stored prompt shows the check disabled with its reason', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '');
    await expandAdvanced(tester);

    expect(promptText(tester), isEmpty);
    expect(find.text(l10n.useDefaultPrompt), findsOneWidget);
    expect(find.text(l10n.noProfilePromptSet), findsOneWidget);
    final toggle = tester.widget<AdaptiveSwitch>(
      find.byType(AdaptiveSwitch).first,
    );
    expect(toggle.value, isFalse);
    expect(toggle.onChanged, isNull);
    // before warmup when there is no gym check above it
    expect(
      tester.getTopLeft(find.text(l10n.includeWarmupCooldown)).dy,
      greaterThan(tester.getTopLeft(find.text(l10n.useDefaultPrompt)).dy),
    );

    await tester.tap(find.text(l10n.generate));
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(trainingService.capturedDisableDefaultPrompt, isFalse);
  });

  testWidgets('a prompt arriving after open enables the check', (tester) async {
    await pumpModal(tester, storedPrompt: '');
    await expandAdvanced(tester);
    expect(find.text(l10n.noProfilePromptSet), findsOneWidget);

    // the refresh on open lands after the modal is already up
    authProvider.updatePrompt('avoid high-impact jumps');
    await tester.pumpAndSettle();

    expect(find.text(l10n.noProfilePromptSet), findsNothing);
    expect(find.text('avoid high-impact jumps'), findsOneWidget);
    final toggle = tester.widget<AdaptiveSwitch>(
      find.byType(AdaptiveSwitch).first,
    );
    expect(toggle.value, isTrue);
    expect(toggle.onChanged, isNotNull);
  });

  testWidgets('mobility mode hides the profile check', (tester) async {
    await pumpModal(tester, storedPrompt: 'avoid high-impact jumps');
    await tester.tap(find.text(l10n.sessionModeMobility));
    await tester.pumpAndSettle();
    await expandAdvanced(tester);

    expect(find.text(l10n.useDefaultPrompt), findsNothing);
  });

  testWidgets('profile check under gym check, mobility switch labelled', (
    tester,
  ) async {
    await prefs.setDefaultGymId('gym-1');
    await pumpModal(
      tester,
      storedPrompt: 'avoid high-impact jumps',
      gyms: [
        Gym(
          id: 'gym-1',
          name: 'Home',
          equipment: const ['dumbbell'],
          prompt: 'start with 5 minutes on the treadmill',
        ),
      ],
    );

    // The session switch names mobility, never the raw flow label.
    expect(find.text(l10n.sessionModeMobility), findsOneWidget);
    expect(find.text('Flow'), findsNothing);

    await expandAdvanced(tester);
    final gymY = tester.getTopLeft(find.text(l10n.useGymPrompt)).dy;
    final profileY = tester.getTopLeft(find.text(l10n.useDefaultPrompt)).dy;
    final warmupY = tester.getTopLeft(find.text(l10n.includeWarmupCooldown)).dy;
    expect(profileY, greaterThan(gymY));
    expect(warmupY, greaterThan(profileY));

    // Warmup check is a plain row like the prompt checks: no
    // bordered box of its own around the label.
    final bordered = find.ancestor(
      of: find.text(l10n.includeWarmupCooldown),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.decoration is BoxDecoration &&
            (w.decoration as BoxDecoration).border != null,
      ),
    );
    for (final element in bordered.evaluate()) {
      final box = element.renderObject as RenderBox;
      expect(box.size.height, greaterThan(60));
    }
  });

  BoxDecoration indicatorDecoration(WidgetTester tester) {
    final container = tester.widget<AnimatedContainer>(
      find.byKey(VigorSegmentedControl.indicatorKey),
    );
    return container.decoration! as BoxDecoration;
  }

  testWidgets('session switch indicator is orange, then Generate green', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '');

    // Activity style: surface track and full-tab indicator, both
    // radiusSm, never a pill
    final track = tester.widget<Container>(
      find.byKey(VigorSegmentedControl.trackKey),
    );
    expect(
      (track.decoration! as BoxDecoration).borderRadius,
      VigorRadius.radiusSm,
    );
    expect(indicatorDecoration(tester).borderRadius, VigorRadius.radiusSm);
    expect(indicatorDecoration(tester).color, VigorColors.persimmon);
    final trainingLabel = tester.widget<Text>(find.text(l10n.trainingRoutines));
    expect(trainingLabel.style!.color, Colors.white);
    final mobilityLabel = tester.widget<Text>(
      find.text(l10n.sessionModeMobility),
    );
    expect(mobilityLabel.style!.color, isNot(Colors.white));
    final leftBefore = tester
        .getTopLeft(find.byKey(VigorSegmentedControl.indicatorKey))
        .dx;

    await tester.tap(find.text(l10n.sessionModeMobility));
    await tester.pumpAndSettle();

    expect(
      indicatorDecoration(tester).color,
      VigorColors.byakurokuAdaptive(
        tester.element(find.byKey(VigorSegmentedControl.indicatorKey)),
      ),
    );
    expect(
      tester.getTopLeft(find.byKey(VigorSegmentedControl.indicatorKey)).dx,
      greaterThan(leftBefore),
    );
    expect(
      tester.widget<Text>(find.text(l10n.sessionModeMobility)).style!.color,
      Colors.white,
    );

    await tester.tap(find.text(l10n.trainingRoutines));
    await tester.pumpAndSettle();
    expect(indicatorDecoration(tester).color, VigorColors.persimmon);
  });

  // Span from the mode switch to the pinned Generate button:
  // it rides the animated modal height, unlike the scroll
  // viewport, which takes its final height at once.
  double formHeight(WidgetTester tester) =>
      tester.getBottomLeft(find.text(l10n.generate)).dy -
      tester.getTopLeft(find.byKey(VigorSegmentedControl.trackKey)).dy;

  testWidgets('mode switch animates the modal height, no jump', (tester) async {
    await pumpModal(tester, storedPrompt: '');
    final trainingHeight = formHeight(tester);

    // Training content is taller: shrinking to mobility passes
    // through intermediate heights instead of jumping. The tap
    // lands on the segment edge, far from icon and label.
    final track = tester.getRect(find.byKey(VigorSegmentedControl.trackKey));
    await tester.tapAt(Offset(track.right - 2, track.bottom - 2));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    final shrinking = formHeight(tester);
    await tester.pumpAndSettle();
    final mobilityHeight = formHeight(tester);
    expect(mobilityHeight, lessThan(trainingHeight));
    expect(shrinking, lessThan(trainingHeight));
    expect(shrinking, greaterThan(mobilityHeight));

    // And back: lengthening to training animates the same way.
    final trackBack = tester.getRect(
      find.byKey(VigorSegmentedControl.trackKey),
    );
    await tester.tapAt(Offset(trackBack.left + 2, trackBack.bottom - 2));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    final growing = formHeight(tester);
    await tester.pumpAndSettle();
    expect(growing, greaterThan(mobilityHeight));
    expect(growing, lessThan(trainingHeight));
    expect(formHeight(tester), closeTo(trainingHeight, 0.5));
  });

  testWidgets('reduced motion switches the modal height at once', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '', reduceMotion: true);
    final trainingHeight = formHeight(tester);

    await tester.tap(find.text(l10n.sessionModeMobility));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    final afterTap = formHeight(tester);
    await tester.pumpAndSettle();

    expect(afterTap, lessThan(trainingHeight));
    expect(afterTap, closeTo(formHeight(tester), 0.5));
  });

  testWidgets('calibration keeps mobility disabled on the switch', (
    tester,
  ) async {
    await pumpModal(tester, storedPrompt: '', calibrating: true);

    await tester.tap(find.text(l10n.sessionModeMobility));
    await tester.pumpAndSettle();

    expect(indicatorDecoration(tester).color, VigorColors.persimmon);
    expect(find.text(l10n.trainingRoutines), findsOneWidget);
  });
}
