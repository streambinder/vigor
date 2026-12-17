import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/models/exercise.dart';
import 'package:vigor/services/exercise_player_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/widgets/exercise_thumbnail.dart';

// One transparent pixel and one red pixel, so Image.memory decodes in
// tests and the two variants stay distinguishable by bytes.
final _pixel = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII=',
);
final _redPixel = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
);

class _FakePlayerService extends ExercisePlayerService {
  final Map<String, ExerciseStillVariants> stillsMap;
  final Set<String> animated;

  _FakePlayerService(this.stillsMap, this.animated, PreferencesService prefs)
    : super(prefs: prefs);

  @override
  Future<Map<String, ExerciseStillVariants>> stills() async => stillsMap;

  @override
  Future<bool> isAnimated(String exerciseId) async =>
      animated.contains(exerciseId);
}

Exercise _exercise({required String id}) {
  return Exercise(
    id: id,
    name: 'Squat',
    equipment: [],
    muscles: [],
    instructions: [],
    cues: [],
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

Future<ExercisePlayerService> _service(
  Map<String, ExerciseStillVariants> stills, [
  Set<String> animated = const {},
]) async {
  SharedPreferences.setMockInitialValues({});
  final prefs = PreferencesService();
  await prefs.initialize();
  return _FakePlayerService(stills, animated, prefs);
}

Widget _thumbnail(
  Exercise? exercise,
  ExercisePlayerService service, {
  String gender = 'male',
}) {
  return MaterialApp(
    home: Scaffold(
      body: ExerciseThumbnail(
        exercise: exercise,
        playerService: service,
        gender: gender,
        width: 72,
        height: 72,
        borderRadius: BorderRadius.circular(8),
      ),
    ),
  );
}

void main() {
  testWidgets(
    'shows the male still by default, with a play badge when animated',
    (tester) async {
      final service = await _service(
        {
          'squat': ExerciseStillVariants(
            exerciseId: 'squat',
            female: _pixel,
            male: _redPixel,
          ),
        },
        {'squat'},
      );
      await tester.pumpWidget(_thumbnail(_exercise(id: 'squat'), service));
      await tester.pumpAndSettle();
      final image = tester.widget<Image>(find.byType(Image));
      expect((image.image as MemoryImage).bytes, _redPixel);
      expect(find.byIcon(Icons.play_arrow), findsOneWidget);
    },
  );

  testWidgets(
    'shows the female still for a female profile, no badge when not animated',
    (tester) async {
      final service = await _service({
        'squat': ExerciseStillVariants(
          exerciseId: 'squat',
          female: _pixel,
          male: _redPixel,
        ),
      });
      await tester.pumpWidget(
        _thumbnail(_exercise(id: 'squat'), service, gender: 'female'),
      );
      await tester.pumpAndSettle();
      final image = tester.widget<Image>(find.byType(Image));
      expect((image.image as MemoryImage).bytes, _pixel);
      expect(find.byIcon(Icons.play_arrow), findsNothing);
    },
  );

  testWidgets(
    'falls back to the other variant when the preferred one is missing',
    (tester) async {
      // female-only still: a male profile still gets an image.
      final femaleOnly = await _service({
        'lunge': ExerciseStillVariants(exerciseId: 'lunge', female: _pixel),
      });
      await tester.pumpWidget(_thumbnail(_exercise(id: 'lunge'), femaleOnly));
      await tester.pumpAndSettle();
      expect(find.byType(Image), findsOneWidget);
      // no still at all: the placeholder.
      final noStill = await _service({
        'lunge': const ExerciseStillVariants(exerciseId: 'lunge'),
      });
      await tester.pumpWidget(_thumbnail(_exercise(id: 'lunge'), noStill));
      await tester.pumpAndSettle();
      expect(find.byIcon(Icons.fitness_center), findsOneWidget);
    },
  );

  testWidgets('shows the placeholder without a still', (tester) async {
    final service = await _service({});
    await tester.pumpWidget(_thumbnail(_exercise(id: 'squat'), service));
    await tester.pumpAndSettle();
    expect(find.byIcon(Icons.fitness_center), findsOneWidget);
  });

  testWidgets('shows the placeholder for a null exercise', (tester) async {
    final service = await _service({});
    await tester.pumpWidget(_thumbnail(null, service));
    await tester.pump();
    expect(find.byIcon(Icons.fitness_center), findsOneWidget);
  });
}
