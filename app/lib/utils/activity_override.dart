import 'dart:convert';

import '../models/activity.dart';
import '../models/activity_actual.dart';
import '../models/activity_actual_ext.dart';

/// Local draft of anticipated actuals for one training (cycle
/// 035): the user edits reps, duration, and weight during the
/// workout, before feedback. One entry per activity, holding
/// only fields that deviate from the proposal, in the same
/// shape the feedback submit already sends. The stored
/// proposal never changes.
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
  void set(Activity activity, {int? reps, int? duration, double? weightKg}) {
    final actual = ActivityActual(
      reps: activity.reps > 0 && reps != null && reps != activity.reps
          ? reps
          : null,
      duration:
          activity.duration > 0 &&
              duration != null &&
              duration != activity.duration
          ? duration
          : null,
      weightKg:
          activity.weightKg > 0 &&
              weightKg != null &&
              weightKg != activity.weightKg
          ? weightKg
          : null,
    );
    if (actual.reps == null &&
        actual.duration == null &&
        actual.weightKg == null) {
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
