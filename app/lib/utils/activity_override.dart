import 'dart:convert';

import '../dto/exercise_catalog_item.dart';
import '../models/activity.dart';
import '../models/activity_actual.dart';
import '../models/activity_actual_ext.dart';

/// Local draft of anticipated actuals for one training (cycle
/// 035): the user edits reps, duration, weight, rest, and the
/// performed exercise itself during the workout, before
/// feedback (cycle 080). One entry per activity, holding only
/// fields that deviate from the proposal, in the same shape
/// the feedback submit already sends. The stored proposal
/// never changes, and every change reverts by clearing the
/// entry.
class ActivityOverrideDraft {
  final Map<String, ActivityActual> _overrides;

  ActivityOverrideDraft([Map<String, ActivityActual>? overrides])
    : _overrides = {...?overrides};

  bool get isEmpty => _overrides.isEmpty;

  bool get isNotEmpty => _overrides.isNotEmpty;

  /// activity IDs carrying an override
  Set<String> get activityIds => _overrides.keys.toSet();

  bool isOverridden(String activityId) => _overrides.containsKey(activityId);

  ActivityActual? actualFor(String activityId) => _overrides[activityId];

  /// the draft as feedback initial actuals, keyed by activity ID
  Map<String, ActivityActual> get actuals => Map.unmodifiable(_overrides);

  /// records edited values for one activity. A field equal to
  /// the proposal, or absent from the proposal, records
  /// nothing; an edit back to the proposal reverts the entry.
  /// A performed exercise different from the proposal records
  /// its identity and name snapshot with the explicit dose
  /// its mode declares (cycle 043 shape); the proposed
  /// exercise itself records dose and rest deviations only,
  /// with the dimensions its mode and loadability declare.
  void set(
    Activity activity, {
    int? reps,
    int? duration,
    double? weightKg,
    int? rest,
    ExerciseCatalogItem? performed,
  }) {
    final restDeviation = rest != null && rest >= 0 && rest != activity.rest
        ? rest
        : null;
    final ActivityActual actual;
    if (performed != null && performed.id != activity.exerciseId) {
      actual = ActivityActual(
        reps: performed.mode != 'duration' && reps != null && reps > 0
            ? reps
            : null,
        duration: performed.mode != 'reps' && duration != null && duration > 0
            ? duration
            : null,
        weightKg: performed.loadable == true && weightKg != null && weightKg > 0
            ? weightKg
            : null,
        rest: restDeviation,
        name: performed.name,
        exerciseId: performed.id,
      );
    } else {
      actual = ActivityActual(
        reps:
            (activity.reps > 0 ||
                    (performed != null && performed.mode != 'duration')) &&
                reps != null &&
                reps != activity.reps
            ? reps
            : null,
        duration:
            (activity.duration > 0 ||
                    (performed != null && performed.mode != 'reps')) &&
                duration != null &&
                duration != activity.duration
            ? duration
            : null,
        weightKg:
            (activity.weightKg > 0 || performed?.loadable == true) &&
                weightKg != null &&
                weightKg != activity.weightKg
            ? weightKg
            : null,
        rest: restDeviation,
      );
    }
    if (actual.reps == null &&
        actual.duration == null &&
        actual.weightKg == null &&
        actual.rest == null &&
        actual.exerciseId == null) {
      _overrides.remove(activity.id);
    } else {
      _overrides[activity.id] = actual;
    }
  }

  /// reverts one activity to the proposal
  void revert(String activityId) => _overrides.remove(activityId);

  /// reverts every override to the proposal
  void revertAll() => _overrides.clear();

  String encode() => jsonEncode({
    for (final entry in _overrides.entries) entry.key: entry.value.toApiJson(),
  });

  /// decodes a persisted draft; a corrupt payload reads as an
  /// empty draft, never as a crash during a workout
  static ActivityOverrideDraft decode(String? raw) {
    if (raw == null || raw.isEmpty) return ActivityOverrideDraft();
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! Map<String, dynamic>) return ActivityOverrideDraft();
      return ActivityOverrideDraft({
        for (final entry in decoded.entries)
          if (entry.value is Map<String, dynamic>)
            entry.key: ActivityActual.fromJson(
              entry.value as Map<String, dynamic>,
            ),
      });
    } catch (_) {
      return ActivityOverrideDraft();
    }
  }
}

/// compact dose text for the rating row and the override
/// dialog: weight and reps, duration, or the dimensions present
String formatDose({int reps = 0, int duration = 0, double weightKg = 0}) {
  final parts = <String>[];
  if (weightKg > 0) parts.add('${formatWeightValue(weightKg)}kg');
  if (reps > 0) {
    if (weightKg > 0) {
      parts[parts.length - 1] = '${parts.last}×$reps';
    } else {
      parts.add('$reps');
    }
  }
  if (duration > 0) parts.add('${duration}s');
  return parts.join(' ');
}
