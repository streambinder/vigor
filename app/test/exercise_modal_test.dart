import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/design/tokens.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/exercise.dart';
import 'package:vigor/models/profile.dart';
import 'package:vigor/models/user.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/exercise_player_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/utils/exercise_modal.dart';
import 'package:vigor/widgets/button_group.dart';

// One transparent pixel and one red pixel, so Image.memory decodes in
// tests and the two variants stay distinguishable by bytes.
final _pixel = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII=',
);
final _redPixel = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
);

class _FakePlayerService extends ExercisePlayerService {
  final Map<String, ({Uint8List? female, Uint8List? male})> stillsMap;
  final Set<String> animated;

  _FakePlayerService(this.stillsMap, this.animated, PreferencesService prefs)
    : super(prefs: prefs);

  @override
  Future<Uint8List?> still(String exerciseId, String gender) async {
    final variants = stillsMap[exerciseId];
    if (variants == null) {
      return null;
    }
    // mirrors the backend: preferred variant, else the other one
    return gender == 'female'
        ? variants.female ?? variants.male
        : variants.male ?? variants.female;
  }

  @override
  Future<Map<String, String>> animatedExercises() async => {
    for (final id in animated) id: '',
  };

  @override
  Future<bool> isAnimated(String exerciseId) async =>
      animated.contains(exerciseId);
}

class _TestLocator extends ServiceLocator {
  final ExercisePlayerService _playerService;

  _TestLocator(
    this._playerService,
    SecureStorageService storage,
    PreferencesService prefs,
  ) : super(storage, prefs);

  @override
  ExercisePlayerService get exercisePlayerService => _playerService;
}

class _TestAuthProvider extends AuthProvider {
  final User _user;

  _TestAuthProvider(this._user)
    : super(authService: AuthService(storageService: SecureStorageService()));

  @override
  User? get currentUser => _user;
}

User _testUser(String gender) => User(
  id: 'user-1',
  email: 'user@example.com',
  profile: Profile(
    firstName: 'Test',
    lastName: 'User',
    birthdate: DateTime(1990, 5, 17),
    gender: gender,
    language: 'english',
    height: 180,
    weight: 80,
    prompt: '',
    healthDisconnected: false,
    data: const {},
    userId: 'user-1',
  ),
);

Exercise _exercise({required String id}) {
  return Exercise(
    id: id,
    name: 'Squat',
    equipment: [],
    muscles: [],
    instructions: ['Stand tall', 'Squat down'],
    movementPattern: [],
    mechanic: '',
    force: '',
    primaryMuscles: [],
    secondaryMuscles: [],
    difficulty: 50,
    isMobility: false,
    mode: 'reps',
    type: 'bodyweight',
    flags: [],
  );
}

Future<void> _openModal(
  WidgetTester tester,
  Exercise exercise,
  Map<String, ({Uint8List? female, Uint8List? male})> stills, {
  Set<String> animated = const {},
  String gender = 'male',
}) async {
  SharedPreferences.setMockInitialValues({});
  final prefs = PreferencesService();
  await prefs.initialize();
  final playerService = _FakePlayerService(stills, animated, prefs);
  final locator = _TestLocator(playerService, SecureStorageService(), prefs);
  final authProvider = _TestAuthProvider(_testUser(gender));

  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: MultiProvider(
        providers: [
          ChangeNotifierProvider<ServiceLocator>.value(value: locator),
          ChangeNotifierProvider<AuthProvider>.value(value: authProvider),
        ],
        child: Scaffold(
          body: Builder(
            builder: (context) => TextButton(
              onPressed: () => ExerciseModal.show(context, exercise),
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

Color? _mediaBackgroundColor(WidgetTester tester) {
  final container = tester.widget<Container>(
    find.byKey(const ValueKey('exercise-modal-media-background')),
  );
  return container.color;
}

void main() {
  testWidgets(
    'shows the male still by default, with the 3D toggle when animated',
    (tester) async {
      await _openModal(
        tester,
        _exercise(id: 'squat'),
        {
          'squat': (female: _pixel, male: _redPixel),
        },
        animated: {'squat'},
      );
      final image = tester.widget<Image>(find.byType(Image));
      expect((image.image as MemoryImage).bytes, _redPixel);
      expect(find.byIcon(Icons.view_in_ar), findsOneWidget);
    },
  );

  testWidgets(
    'shows the female still for a female profile, no toggle when not animated',
    (tester) async {
      await _openModal(tester, _exercise(id: 'squat'), {
        'squat': (female: _pixel, male: _redPixel),
      }, gender: 'female');
      final image = tester.widget<Image>(find.byType(Image));
      expect((image.image as MemoryImage).bytes, _pixel);
      expect(find.byIcon(Icons.view_in_ar), findsNothing);
      expect(find.byIcon(Icons.image), findsNothing);
    },
  );

  testWidgets(
    'falls back to the other variant when the preferred one is missing',
    (tester) async {
      await _openModal(tester, _exercise(id: 'lunge'), {
        'lunge': (female: _pixel, male: null),
      });
      expect(find.byType(Image), findsOneWidget);
    },
  );

  testWidgets('shows the placeholder when there is no still', (tester) async {
    await _openModal(tester, _exercise(id: 'squat'), {});
    expect(find.byIcon(Icons.fitness_center), findsOneWidget);
    expect(find.byIcon(Icons.view_in_ar), findsNothing);
  });

  testWidgets('still sits on the timer indigo background', (tester) async {
    await _openModal(tester, _exercise(id: 'squat'), {
      'squat': (female: _pixel, male: _redPixel),
    });
    // Same dark blue palette token as the workout timer display area,
    // with the still at full opacity above it.
    expect(_mediaBackgroundColor(tester), VigorColors.indigo);
    expect(find.byType(Image), findsOneWidget);
    expect(find.byType(Opacity), findsNothing);
  });

  testWidgets('placeholder sits on indigo with a translucent icon', (
    tester,
  ) async {
    await _openModal(tester, _exercise(id: 'squat'), {});
    expect(_mediaBackgroundColor(tester), VigorColors.indigo);
    final icon = tester.widget<Icon>(find.byIcon(Icons.fitness_center));
    expect(icon.color, VigorColors.washi.withValues(alpha: 0.4));
  });

  testWidgets('shows one numbered instruction list, with no tab machinery', (
    tester,
  ) async {
    await _openModal(tester, _exercise(id: 'squat'), {});
    // Cycle 026 (Q-008): the merged instructions render as a
    // single numbered list under one header. No tab group and
    // no second section exist to switch to.
    expect(find.text('Instructions'), findsOneWidget);
    expect(find.text('1.'), findsOneWidget);
    expect(find.text('Stand tall'), findsOneWidget);
    expect(find.text('2.'), findsOneWidget);
    expect(find.text('Squat down'), findsOneWidget);
    expect(find.text('Cues'), findsNothing);
    expect(find.byType(ExpressiveButtonGroup), findsNothing);
  });
}
