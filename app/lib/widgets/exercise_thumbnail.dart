import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';

import '../design/tokens.dart';
import '../models/exercise.dart';
import '../services/exercise_player_service.dart';

/// Minimal exercise carrying only what a thumbnail and a
/// muscle line render, for a performed identity known by
/// catalog ID and snapshot name (cycle 043). Instructions and
/// detail stay with the proposed exercise record.
Exercise thumbnailExercise({
  required String id,
  required String name,
  List<String> equipment = const [],
  List<String> muscles = const [],
  String mode = '',
  String type = '',
  bool? loadable,
}) => Exercise(
  id: id,
  name: name,
  equipment: equipment,
  muscles: muscles,
  instructions: const [],
  movementPattern: const [],
  mechanic: '',
  force: '',
  primaryMuscles: muscles,
  secondaryMuscles: const [],
  difficulty: 0,
  isMobility: false,
  mode: mode,
  type: type,
  flags: const [],
  loadable: loadable,
);

/// Row thumbnail for an exercise: the still by default, the no-image
/// placeholder when the exercise has no still.
///
/// The still loads lazily for this row through the player service and
/// persists in its disk cache. The variant matches the profile gender;
/// any gender other than female defaults to male (Q-006, decided
/// 2026-12-14).
class ExerciseThumbnail extends StatelessWidget {
  final Exercise? exercise;
  final ExercisePlayerService playerService;
  final String gender;
  final bool showPlayBadge;
  final double width;
  final double height;
  final BorderRadius? borderRadius;

  const ExerciseThumbnail({
    super.key,
    required this.exercise,
    required this.playerService,
    this.gender = 'male',
    this.showPlayBadge = true,
    required this.width,
    required this.height,
    this.borderRadius,
  });

  @override
  Widget build(BuildContext context) {
    final ex = exercise;
    return SizedBox(
      width: width,
      height: height,
      child: ex == null
          ? _placeholder()
          : FutureBuilder<Uint8List?>(
              future: playerService.still(ex.id, gender),
              builder: (context, snapshot) {
                final bytes = snapshot.data;
                if (bytes != null) {
                  return _still(bytes, ex.id);
                }
                return _placeholder();
              },
            ),
    );
  }

  Widget _still(Uint8List bytes, String exerciseId) {
    return ClipRRect(
      borderRadius: borderRadius ?? BorderRadius.zero,
      child: Container(
        color: VigorColors.stone.withValues(alpha: 0.1),
        child: Stack(
          children: [
            Center(
              child: Padding(
                padding: const EdgeInsets.all(6),
                child: Image.memory(
                  bytes,
                  width: width,
                  height: height,
                  fit: BoxFit.contain,
                ),
              ),
            ),
            FutureBuilder<bool>(
              future: showPlayBadge
                  ? playerService.isAnimated(exerciseId)
                  : Future.value(false),
              builder: (context, snapshot) {
                if (snapshot.data != true) {
                  return const SizedBox.shrink();
                }
                return Positioned(
                  right: 2,
                  bottom: 2,
                  child: Container(
                    decoration: const BoxDecoration(
                      color: Colors.black54,
                      shape: BoxShape.circle,
                    ),
                    padding: const EdgeInsets.all(2),
                    child: const Icon(
                      Icons.play_arrow,
                      size: 14,
                      color: Colors.white,
                    ),
                  ),
                );
              },
            ),
          ],
        ),
      ),
    );
  }

  Widget _placeholder() {
    return Container(
      decoration: BoxDecoration(
        color: VigorColors.stone.withValues(alpha: 0.1),
        borderRadius: borderRadius,
      ),
      child: Center(
        child: Icon(
          Icons.fitness_center,
          size: width * 0.4,
          color: VigorColors.stone.withValues(alpha: 0.5),
        ),
      ),
    );
  }
}
