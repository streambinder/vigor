import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/activity.dart';
import 'package:vigor/models/exercise.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/exercise_player_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/timer/base_timer_notifier.dart';
import 'package:vigor/timer/timer_controller.dart';
import 'package:vigor/timer/timer_mode.dart';
import 'package:vigor/timer/training_interval.dart';
import 'package:vigor/widgets/timer/inline_timer_section.dart';

// One red pixel, so Image.memory decodes in tests.
final _pixel = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
);

class _FakePlayerService extends ExercisePlayerService {
  final Uint8List? bytes;

  _FakePlayerService(this.bytes, PreferencesService prefs)
    : super(prefs: prefs);

  @override
  Future<Uint8List?> still(String exerciseId, String gender) async => bytes;
}

class _FakeServiceLocator extends ServiceLocator {
  final ExercisePlayerService _playerService;

  _FakeServiceLocator(this._playerService, PreferencesService prefs)
    : super(SecureStorageService(), prefs);

  @override
  ExercisePlayerService get exercisePlayerService => _playerService;
}

class _FakeController extends TimerController {
  final TrainingInterval interval;
  final List<TrainingInterval> upcoming;

  _FakeController(this.interval, this.upcoming);

  @override
  int get remainingSeconds => 54;

  @override
  bool get isPaused => false;

  @override
  bool get isCompleted => false;

  @override
  TrainingInterval? get currentInterval => interval;

  @override
  bool get hasStarted => true;

  @override
  bool get canGoBack => true;

  @override
  List<TrainingInterval> get upcomingIntervals => upcoming;

  @override
  void startCountdown() {}

  @override
  void startTraining() {}

  @override
  void pause() {}

  @override
  void resume() {}

  @override
  void skipForward() {}

  @override
  void skipBackward() {}
}

class _FakeNotifier extends BaseTimerNotifier {
  @override
  final TimerController controller;

  _FakeNotifier(this.controller);

  @override
  bool get workoutCompleted => false;

  @override
  bool get isSubmitting => false;

  @override
  int get totalElapsedSeconds => 1362;

  @override
  TimerMode? get currentMode => TimerMode.interval;

  @override
  double get progress => 0.4;

  @override
  Color phaseColor(Brightness brightness) => VigorColors.indigo;

  @override
  String formatDuration(int seconds) =>
      '${seconds ~/ 60}:${(seconds % 60).toString().padLeft(2, '0')}';

  @override
  void handleTap(TapUpDetails details, double sectionWidth) {}

  @override
  void stopWhistle() {}
}

TrainingInterval _interval({
  required IntervalType type,
  String? activityName,
  bool withExercise = false,
  bool withActivity = false,
}) {
  return TrainingInterval(
    type: type,
    duration: 60,
    routineName: 'Routine',
    activityName: activityName,
    activity: withActivity
        ? Activity(
            id: 'a1',
            blockId: 'b1',
            exerciseId: 'row',
            name: 'Row',
            duration: 60,
            reps: 0,
            weightKg: 0,
            modifiers: const [],
            rest: 0,
            detail: const {},
          )
        : null,
    exercise: withExercise
        ? Exercise(
            id: 'row',
            name: 'Row',
            equipment: const [],
            muscles: const [],
            instructions: const [],
            movementPattern: const [],
            mechanic: '',
            force: '',
            primaryMuscles: const [],
            secondaryMuscles: const [],
            difficulty: 50,
            isMobility: false,
            mode: 'reps',
            type: 'bodyweight',
            flags: const [],
          )
        : null,
    activityNumber: 1,
    totalActivities: 2,
    blockNumber: 1,
    totalBlocks: 1,
    routineNumber: 1,
    totalRoutines: 1,
  );
}

Future<void> _pumpTimer(
  WidgetTester tester, {
  required TrainingInterval interval,
  required List<TrainingInterval> upcoming,
  Uint8List? stillBytes,
}) async {
  SharedPreferences.setMockInitialValues({});
  final prefs = PreferencesService();
  await prefs.initialize();
  final locator = _FakeServiceLocator(
    _FakePlayerService(stillBytes, prefs),
    prefs,
  );
  await tester.pumpWidget(
    MultiProvider(
      providers: [
        ChangeNotifierProvider<ServiceLocator>.value(value: locator),
        ChangeNotifierProvider<AuthProvider>.value(
          value: AuthProvider(
            authService: AuthService(storageService: SecureStorageService()),
          ),
        ),
      ],
      child: MaterialApp(
        locale: const Locale('it'),
        localizationsDelegates: const [
          AppLocalizations.delegate,
          GlobalMaterialLocalizations.delegate,
          GlobalWidgetsLocalizations.delegate,
          GlobalCupertinoLocalizations.delegate,
        ],
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: InlineTimerSection(
            notifier: _FakeNotifier(_FakeController(interval, upcoming)),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

Color? _backgroundColor(WidgetTester tester) {
  final container = tester.widget<Container>(
    find.byKey(const ValueKey('timer-display-background')),
  );
  return container.color;
}

double _contrastRatio(Color foreground, Color background) {
  final fg = foreground.computeLuminance();
  final bg = background.computeLuminance();
  final lighter = fg > bg ? fg : bg;
  final darker = fg > bg ? bg : fg;
  return (lighter + 0.05) / (darker + 0.05);
}

void main() {
  testWidgets('rest display sits on indigo with a translucent break icon', (
    tester,
  ) async {
    await _pumpTimer(
      tester,
      interval: _interval(type: IntervalType.rest),
      upcoming: [_interval(type: IntervalType.work, activityName: 'Row')],
    );

    // Dark blue palette token behind the whole display area, matching
    // the rest phase color of the controls below it.
    expect(_backgroundColor(tester), VigorColors.indigo);
    expect(find.byType(Image), findsNothing);

    // Break icon above the background, translucent but legible.
    final icon = tester.widget<Icon>(
      find.byKey(const ValueKey('timer-display-icon')),
    );
    expect(icon.icon, Icons.local_drink);
    expect(icon.size, 120);
    expect(icon.color, VigorColors.washi.withValues(alpha: 0.4));

    // Timer and rest label stay white on indigo: WCAG AA contrast.
    final timer = tester.widget<Text>(find.text('00:54'));
    expect(timer.style?.color, Colors.white);
    expect(
      _contrastRatio(Colors.white, VigorColors.indigo),
      greaterThanOrEqualTo(4.5),
    );
    final label = tester.widget<Text>(find.text('RIPOSO'));
    expect(label.style?.color, Colors.white);

    // Next-exercise chip keeps its dark pill and light text.
    final chipText = tester.widget<Text>(find.text('→  ROW · 01:00'));
    expect(chipText.style?.color, Colors.white70);
    final chip = tester.widget<Container>(
      find
          .ancestor(
            of: find.text('→  ROW · 01:00'),
            matching: find.byType(Container),
          )
          .first,
    );
    final decoration = chip.decoration as BoxDecoration;
    expect(decoration.color, Colors.black.withValues(alpha: 0.35));

    // Controls are unchanged: indigo center, translucent indigo sides.
    final controls = tester
        .widgetList<AnimatedContainer>(find.byType(AnimatedContainer))
        .map((c) => (c.decoration as BoxDecoration).color)
        .toList();
    expect(controls, [
      VigorColors.indigo.withValues(alpha: 0.7),
      VigorColors.indigo,
      VigorColors.indigo.withValues(alpha: 0.7),
    ]);
  });

  testWidgets('exercise still is translucent above the indigo background', (
    tester,
  ) async {
    await _pumpTimer(
      tester,
      interval: _interval(
        type: IntervalType.work,
        activityName: 'Row',
        withExercise: true,
        withActivity: true,
      ),
      upcoming: [_interval(type: IntervalType.rest)],
      stillBytes: _pixel,
    );

    expect(_backgroundColor(tester), VigorColors.indigo);
    final opacity = tester.widget<Opacity>(
      find.byKey(const ValueKey('timer-display-still')),
    );
    expect(opacity.opacity, 0.35);
    final image = tester.widget<Image>(
      find.descendant(
        of: find.byKey(const ValueKey('timer-display-still')),
        matching: find.byType(Image),
      ),
    );
    expect((image.image as MemoryImage).bytes, _pixel);
    expect(find.byKey(const ValueKey('timer-display-icon')), findsNothing);

    final timer = tester.widget<Text>(find.text('00:54'));
    expect(timer.style?.color, Colors.white);
    final label = tester.widget<Text>(find.text('ROW'));
    expect(label.style?.color, Colors.white);
  });

  testWidgets('missing still falls back to a translucent icon on indigo', (
    tester,
  ) async {
    await _pumpTimer(
      tester,
      interval: _interval(
        type: IntervalType.work,
        activityName: 'Row',
        withExercise: true,
        withActivity: true,
      ),
      upcoming: const [],
    );

    expect(_backgroundColor(tester), VigorColors.indigo);
    expect(find.byType(Image), findsNothing);
    final icon = tester.widget<Icon>(
      find.byKey(const ValueKey('timer-display-icon')),
    );
    expect(icon.icon, Icons.fitness_center);
    expect(icon.color, VigorColors.washi.withValues(alpha: 0.4));
  });
}
