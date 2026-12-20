import '../models/training.dart';

/// Per-muscle feedback helpers (cycle 025): the pure derivations
/// behind the completion modal challenge section, the joint-pain
/// flag and the still-sore chips at generation start.

/// The seven canonical muscle groups, in canonical order. Mirrors
/// the backend vocabulary (`model.MuscleGroups`); feedback keyed by
/// anything else is rejected server-side.
const muscleGroups = [
  'chest',
  'back',
  'shoulders',
  'arms',
  'core',
  'glutes',
  'legs',
];

/// Neutral challenge value: the default every trained muscle starts
/// at, so an unmoved control costs no gesture and sends nothing.
const challengeNeutral = 1;

/// How long after the last completed session the still-sore ask
/// stays fresh (Q-004).
const stillSoreWindow = Duration(days: 4);

/// Primary muscles trained by [training]: the `primaryMuscles` of
/// the exercises in its work routines, deduplicated, in canonical
/// group order. Warmup and cooldown routines never count, and a
/// value outside the canonical groups is dropped. An activity
/// whose detail carries no `primaryMuscles` contributes nothing.
List<String> trainedPrimaryMuscles(Training training) {
  final trained = <String>{};
  for (final routine in training.routines) {
    if (routine.type != 'work') continue;
    for (final block in routine.blocks) {
      for (final activity in block.activities) {
        final primaries = activity.detail['primaryMuscles'];
        if (primaries is List) {
          trained.addAll(primaries.whereType<String>());
        }
      }
    }
  }
  return muscleGroups.where(trained.contains).toList();
}

/// Muscles the still-sore chips ask about: the primaries of the
/// most recently completed session, only while that completion is
/// inside [stillSoreWindow]. No completed session, a stale one, or
/// a last session without primary-muscle data all ask nothing —
/// an older session never substitutes for the last one.
List<String> stillSoreCandidates(List<Training> trainings, DateTime now) {
  Training? last;
  for (final training in trainings) {
    final completedAt = training.completedAt;
    if (completedAt == null) continue;
    if (last == null || completedAt.isAfter(last.completedAt!)) {
      last = training;
    }
  }
  if (last == null) return const [];
  if (now.difference(last.completedAt!) > stillSoreWindow) return const [];
  return trainedPrimaryMuscles(last);
}

/// The challenge payload for [values]: deviations from neutral
/// only, in canonical group order. Null when nothing deviates and
/// no stored value exists to clear, so the normal completion sends
/// no field at all; an empty map when [hadStored] is set, which
/// the backend reads as an explicit clear on feedback update.
Map<String, int>? muscleChallengePayload(
  Map<String, int> values, {
  required bool hadStored,
}) {
  final deviations = <String, int>{
    for (final muscle in muscleGroups)
      if (values[muscle] != null && values[muscle] != challengeNeutral)
        muscle: values[muscle]!,
  };
  if (deviations.isEmpty && !hadStored) return null;
  return deviations;
}

/// The joint-pain payload for [selected]: canonical group order.
/// Null when nothing is selected and no stored value exists to
/// clear; an empty list when [hadStored] is set, the explicit
/// clear on feedback update.
List<String>? jointPainPayload(
  Set<String> selected, {
  required bool hadStored,
}) {
  final muscles = muscleGroups.where(selected.contains).toList();
  if (muscles.isEmpty && !hadStored) return null;
  return muscles;
}
