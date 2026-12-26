import 'dart:math';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../models/activity.dart';
import '../models/activity_actual.dart';
import '../models/activity_actual_ext.dart';
import '../models/activity_ext.dart';
import '../models/exercise.dart';
import '../models/training.dart';
import '../models/training_feedback.dart';
import '../models/training_feedback_ext.dart';
import '../providers/auth_provider.dart';
import '../services/service_locator.dart';
import '../theme/liquid_glass_theme.dart';
import '../utils/activity_override.dart';
import '../utils/exercise_modal.dart';
import '../utils/knowledge_labels.dart';
import '../utils/muscle_feedback.dart';
import '../utils/platform_helper.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/exercise_thumbnail.dart';

// matches backend model.Feedback* constants, maps to -2..+2 slider
enum ExerciseFeedback { none, impossible, tooHard, ok, easy, tooEasy }

extension ExerciseFeedbackX on ExerciseFeedback {
  String toApiValue() => switch (this) {
        ExerciseFeedback.impossible => 'impossible',
        ExerciseFeedback.tooHard => 'too_hard',
        ExerciseFeedback.ok => 'ok',
        ExerciseFeedback.easy => 'easy',
        ExerciseFeedback.tooEasy => 'too_easy',
        ExerciseFeedback.none => '',
      };

  static ExerciseFeedback fromApiValue(String? value) => switch (value) {
        'impossible' => ExerciseFeedback.impossible,
        'too_hard' => ExerciseFeedback.tooHard,
        'ok' => ExerciseFeedback.ok,
        'easy' => ExerciseFeedback.easy,
        'too_easy' => ExerciseFeedback.tooEasy,
        // migrate legacy values
        'hard' => ExerciseFeedback.tooHard,
        'skipped' => ExerciseFeedback.impossible,
        _ => ExerciseFeedback.none,
      };

  /// slider position: -2 (impossible) to +2 (too easy), null if unset
  int? get sliderValue => switch (this) {
        ExerciseFeedback.impossible => -2,
        ExerciseFeedback.tooHard => -1,
        ExerciseFeedback.ok => 0,
        ExerciseFeedback.easy => 1,
        ExerciseFeedback.tooEasy => 2,
        ExerciseFeedback.none => null,
      };

  static ExerciseFeedback fromSliderValue(int value) => switch (value) {
        -2 => ExerciseFeedback.impossible,
        -1 => ExerciseFeedback.tooHard,
        0 => ExerciseFeedback.ok,
        1 => ExerciseFeedback.easy,
        2 => ExerciseFeedback.tooEasy,
        _ => ExerciseFeedback.none,
      };

  /// short label for the current slider position
  String label(AppLocalizations l10n) => switch (this) {
        ExerciseFeedback.impossible => l10n.impossible,
        ExerciseFeedback.tooHard => l10n.tooHard,
        ExerciseFeedback.ok => l10n.ok,
        ExerciseFeedback.easy => l10n.easy,
        ExerciseFeedback.tooEasy => l10n.tooEasy,
        ExerciseFeedback.none => '',
      };
}

class FeedbackResult {
  final TrainingFeedback feedback;
  final Map<String, String> activityFeedback;
  final Map<String, ActivityActual> activityActuals;
  final List<String> activityReports; // activity IDs flagged by user
  final int? completedIn; // actual duration in seconds

  /// per-muscle challenge deviations from neutral (0 or 2), keyed
  /// by muscle group; null when nothing deviates and no stored
  /// value exists to clear, empty map for an explicit clear
  final Map<String, int>? muscleChallenge;

  /// muscle groups flagged for joint pain; null when none is
  /// selected and no stored value exists to clear, empty list for
  /// an explicit clear
  final List<String>? jointPainMuscles;

  FeedbackResult({
    required this.feedback,
    required this.activityFeedback,
    required this.activityActuals,
    required this.activityReports,
    this.completedIn,
    this.muscleChallenge,
    this.jointPainMuscles,
  });
}

/// folds one activity draft into an actual record: a field enters
/// the record only when it deviates from the prescription, so an
/// untouched activity records nothing
ActivityActual? activityActualFromDraft({
  required Activity activity,
  required String name,
  required String reps,
  required String duration,
  required String weight,
  required bool skipped,
}) {
  if (skipped) return ActivityActual(skipped: true);
  final parsedReps = int.tryParse(reps.trim());
  final parsedDuration = int.tryParse(duration.trim());
  final parsedWeight = double.tryParse(weight.trim().replaceAll(',', '.'));
  final trimmedName = name.trim();
  final actual = ActivityActual(
    reps: activity.reps > 0 && parsedReps != null && parsedReps != activity.reps ? parsedReps : null,
    duration: activity.duration > 0 && parsedDuration != null && parsedDuration != activity.duration ? parsedDuration : null,
    weightKg: activity.weightKg > 0 && parsedWeight != null && parsedWeight != activity.weightKg ? parsedWeight : null,
    name: trimmedName.isNotEmpty && trimmedName != activity.name ? trimmedName : null,
  );
  if (actual.reps == null && actual.duration == null && actual.weightKg == null && actual.name == null) {
    return null;
  }
  return actual;
}

/// weight text for a form field: no trailing zeros
String formatWeightForField(double value) => value == value.roundToDouble() ? value.toInt().toString() : value.toString();

class FeedbackModal {
  /// extracts unique activities from work routines
  static List<({String id, String exerciseId, String name, Exercise? exercise, Activity activity})> _getWorkActivities(Training training) {
    final seen = <String>{};
    final activities = <({String id, String exerciseId, String name, Exercise? exercise, Activity activity})>[];
    for (final routine in training.routines) {
      if (routine.type != 'work') continue;
      for (final block in routine.blocks) {
        for (final activity in block.activities) {
          if (!seen.contains(activity.exerciseId)) {
            seen.add(activity.exerciseId);
            Exercise? exercise;
            try { exercise = Exercise.fromJson(activity.detail); } catch (_) {}
            activities.add((id: activity.id, exerciseId: activity.exerciseId, name: activity.displayName, exercise: exercise, activity: activity));
          }
        }
      }
    }
    return activities;
  }

  /// shows the feedback modal and returns the result, or null if cancelled
  /// [messagePrefix] is prepended to user message (e.g. methodology stats)
  /// [elapsedSeconds] pre-fills the duration field from timer tracking
  static Future<FeedbackResult?> show(
    BuildContext context,
    Training training, {
    String? messagePrefix,
    int? elapsedSeconds,
    Map<String, ActivityActual> initialActuals = const {},
  }) async {
    final activities = _getWorkActivities(training);
    if (activities.isEmpty) {
      return FeedbackResult(
        feedback: TrainingFeedback(id: '', trainingId: '', userId: '', qualityReason: '', message: messagePrefix ?? '', activityFeedback: {}, activityActuals: {}, createdAt: DateTime.now()),
        activityFeedback: {},
        activityActuals: {},
        activityReports: [],
      );
    }

    return showDialog<FeedbackResult>(
      context: context,
      barrierDismissible: false,
      builder: (context) => _FeedbackDialogContent(
        activities: activities,
        actualsActivities: _getAllWorkActivities(training),
        trainedMuscles: trainedPrimaryMuscles(training),
        showReports: true,
        messagePrefix: messagePrefix,
        elapsedSeconds: elapsedSeconds,
        initialActuals: initialActuals,
      ),
    );
  }

  /// shows the feedback modal for updating existing feedback (no reports, pre-populated values)
  static Future<FeedbackResult?> showForUpdate(BuildContext context, Training training, {TrainingFeedback? existingFeedback}) async {
    final activities = _getWorkActivities(training);
    if (activities.isEmpty) {
      return FeedbackResult(
        feedback: TrainingFeedback(id: '', trainingId: '', userId: '', qualityReason: '', message: '', activityFeedback: {}, activityActuals: {}, createdAt: DateTime.now()),
        activityFeedback: {},
        activityActuals: {},
        activityReports: [],
      );
    }

    return showDialog<FeedbackResult>(
      context: context,
      barrierDismissible: false,
      builder: (context) => _FeedbackDialogContent(
        activities: activities,
        actualsActivities: _getAllWorkActivities(training),
        trainedMuscles: trainedPrimaryMuscles(training),
        showReports: false,
        initialFeedback: existingFeedback,
        elapsedSeconds: training.completedIn,
      ),
    );
  }

  /// every work activity instance, in training order (no dedupe:
  /// actuals are recorded per activity)
  static List<Activity> _getAllWorkActivities(Training training) {
    final activities = <Activity>[];
    for (final routine in training.routines) {
      if (routine.type != 'work') continue;
      for (final block in routine.blocks) {
        activities.addAll(block.activities);
      }
    }
    return activities;
  }
}

class _FeedbackDialogContent extends StatefulWidget {
  final List<({String id, String exerciseId, String name, Exercise? exercise, Activity activity})> activities;
  final List<Activity> actualsActivities;

  /// primary muscles trained in this session: the challenge
  /// section asks about these and no others (Q-003)
  final List<String> trainedMuscles;
  final bool showReports;
  final TrainingFeedback? initialFeedback;
  final String? messagePrefix;
  final int? elapsedSeconds;

  /// override draft from the workout view (cycle 035): the
  /// performed values open prefilled with it
  final Map<String, ActivityActual> initialActuals;

  const _FeedbackDialogContent({
    required this.activities,
    required this.actualsActivities,
    required this.trainedMuscles,
    required this.showReports,
    this.initialFeedback,
    this.messagePrefix,
    this.elapsedSeconds,
    this.initialActuals = const {},
  });

  @override
  State<_FeedbackDialogContent> createState() => _FeedbackDialogContentState();
}

class _FeedbackDialogContentState extends State<_FeedbackDialogContent> {
  final _messageController = TextEditingController();
  final _qualityReasonController = TextEditingController();
  late double _durationMinutes;
  late final Map<String, ExerciseFeedback> _exerciseFeedback; // keyed by activity id
  late final Set<String> _flaggedActivities; // activity IDs that are flagged
  late final Map<String, TextEditingController> _actualNameControllers;
  late final Map<String, TextEditingController> _actualRepsControllers;
  late final Map<String, TextEditingController> _actualDurationControllers;
  late final Map<String, TextEditingController> _actualWeightControllers;
  late final Set<String> _skippedActivities;

  // per-muscle challenge, neutral by default: only a deviation
  // from 1 costs a gesture and reaches the payload
  late final Map<String, int> _muscleChallenge;
  late final Set<String> _jointPainMuscles;
  bool _jointPainExpanded = false;

  bool? _trainingQuality; // null = unselected, true = good, false = bad

  static const _minDuration = 10.0;
  static const _maxDuration = 180.0;

  @override
  void initState() {
    super.initState();
    // populate from existing structured feedback when updating
    final initial = widget.initialFeedback;
    if (initial != null) {
      _trainingQuality = initial.quality;
      _qualityReasonController.text = initial.qualityReason;
      _messageController.text = initial.message;
    }
    _durationMinutes = widget.elapsedSeconds != null && widget.elapsedSeconds! > 0
        ? min(_maxDuration, max(_minDuration, (widget.elapsedSeconds! / 60).roundToDouble()))
        : _minDuration;
    final afb = widget.initialFeedback?.activityFeedback ?? {};
    _exerciseFeedback = {
      for (final a in widget.activities)
        a.id: (afb[a.exerciseId] ?? '').isNotEmpty
            ? ExerciseFeedbackX.fromApiValue(afb[a.exerciseId])
            : ExerciseFeedback.ok,
    };
    _flaggedActivities = {};
    final storedChallenge = widget.initialFeedback?.muscleChallenge ?? const {};
    _muscleChallenge = {
      for (final muscle in widget.trainedMuscles)
        muscle: storedChallenge[muscle] ?? challengeNeutral,
    };
    _jointPainMuscles = {...?widget.initialFeedback?.jointPainMuscles};
    _jointPainExpanded = _jointPainMuscles.isNotEmpty;
    final existingActuals = {
      ...widget.initialActuals,
      ...?widget.initialFeedback?.actualsByActivityId,
    };
    _actualNameControllers = {};
    _actualRepsControllers = {};
    _actualDurationControllers = {};
    _actualWeightControllers = {};
    _skippedActivities = {};
    for (final a in widget.actualsActivities) {
      final actual = existingActuals[a.id];
      _actualNameControllers[a.id] = TextEditingController(text: actual?.name ?? a.name);
      _actualRepsControllers[a.id] = TextEditingController(text: '${actual?.reps ?? a.reps}');
      _actualDurationControllers[a.id] = TextEditingController(text: '${actual?.duration ?? a.duration}');
      _actualWeightControllers[a.id] = TextEditingController(text: formatWeightForField(actual?.weightKg ?? a.weightKg));
      if (actual?.isSkipped ?? false) _skippedActivities.add(a.id);
    }
  }

  @override
  void dispose() {
    _messageController.dispose();
    _qualityReasonController.dispose();
    for (final c in _actualNameControllers.values) {
      c.dispose();
    }
    for (final c in _actualRepsControllers.values) {
      c.dispose();
    }
    for (final c in _actualDurationControllers.values) {
      c.dispose();
    }
    for (final c in _actualWeightControllers.values) {
      c.dispose();
    }
    super.dispose();
  }

  bool get _isValid {
    if (_trainingQuality == null) return false;
    // bad quality requires a reason
    if (_trainingQuality == false && _qualityReasonController.text.trim().isEmpty) return false;
    // if there's a prefix (methodology stats), form is valid even without user input
    if (widget.messagePrefix != null && widget.messagePrefix!.isNotEmpty) {
      return true;
    }
    final hasExplicitFeedback = _exerciseFeedback.values.any(
      (f) => f != ExerciseFeedback.none,
    );
    final hasGeneralFeedback = _messageController.text.trim().isNotEmpty;
    final hasFlags = widget.showReports && _flaggedActivities.isNotEmpty;
    return hasExplicitFeedback || hasGeneralFeedback || hasFlags;
  }

  void _complete() {
    if (!_isValid) return;
    final activityFeedback = <String, String>{};
    final activityReports = <String>[];

    for (final a in widget.activities) {
      final fb = _exerciseFeedback[a.id]!;
      final apiValue = fb.toApiValue();
      if (apiValue.isNotEmpty) {
        activityFeedback[a.exerciseId] = apiValue;
      }
      if (_flaggedActivities.contains(a.id)) {
        activityReports.add(a.id);
      }
    }

    // build message: prefix + user text
    final userMessage = _messageController.text.trim().replaceAll(RegExp(r'[\r\n]+'), ' ');
    final prefix = widget.messagePrefix;
    final message = prefix != null && prefix.isNotEmpty ? '$prefix$userMessage' : userMessage;

    final activityActuals = <String, ActivityActual>{};
    for (final a in widget.actualsActivities) {
      final actual = activityActualFromDraft(
        activity: a,
        name: _actualNameControllers[a.id]!.text,
        reps: _actualRepsControllers[a.id]!.text,
        duration: _actualDurationControllers[a.id]!.text,
        weight: _actualWeightControllers[a.id]!.text,
        skipped: _skippedActivities.contains(a.id),
      );
      if (actual != null) activityActuals[a.id] = actual;
    }

    // deviation-only challenge and conditional joint pain: the
    // normal completion sends neither field. On update, a stored
    // value the user cleared rides as an explicit empty payload.
    final muscleChallenge = muscleChallengePayload(
      _muscleChallenge,
      hadStored: (widget.initialFeedback?.muscleChallenge?.isNotEmpty ?? false),
    );
    final jointPainMuscles = jointPainPayload(
      _jointPainMuscles,
      hadStored: (widget.initialFeedback?.jointPainMuscles?.isNotEmpty ?? false),
    );

    Navigator.of(context).pop(FeedbackResult(
      feedback: TrainingFeedback(
        id: '',
        trainingId: '',
        userId: '',
        quality: _trainingQuality,
        qualityReason: _trainingQuality == false ? _qualityReasonController.text.trim() : '',
        message: message,
        activityFeedback: activityFeedback,
        activityActuals: activityActuals.map((key, value) => MapEntry(key, value.toApiJson())),
        muscleChallenge: muscleChallenge,
        jointPainMuscles: jointPainMuscles,
        createdAt: DateTime.now(),
      ),
      activityFeedback: activityFeedback,
      activityActuals: activityActuals,
      activityReports: activityReports,
      completedIn: _durationMinutes > 0 ? (_durationMinutes * 60).round() : null,
      muscleChallenge: muscleChallenge,
      jointPainMuscles: jointPainMuscles,
    ));
  }

  /// performed dose text of the first activity instance of an
  /// exercise, from the current performed-value fields; empty
  /// when it matches the proposal, so the rating row shows a
  /// distinct performed dose only when it differs
  String _performedDoseText(Activity activity) {
    if (_skippedActivities.contains(activity.id)) return '';
    final reps = int.tryParse(_actualRepsControllers[activity.id]?.text ?? '') ?? activity.reps;
    final duration = int.tryParse(_actualDurationControllers[activity.id]?.text ?? '') ?? activity.duration;
    final weight = double.tryParse((_actualWeightControllers[activity.id]?.text ?? '').replaceAll(',', '.')) ?? activity.weightKg;
    if (reps == activity.reps && duration == activity.duration && weight == activity.weightKg) {
      return '';
    }
    return formatDose(reps: reps, duration: duration, weightKg: weight);
  }

  Widget _buildActualRow(Activity activity, bool useLiquidGlass) {
    final l10n = AppLocalizations.of(context);
    final skipped = _skippedActivities.contains(activity.id);
    final fields = <Widget>[
      if (activity.reps > 0)
        TextField(
          controller: _actualRepsControllers[activity.id],
          keyboardType: TextInputType.number,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l10n.repsLabel,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
          ),
        ),
      if (activity.duration > 0)
        TextField(
          controller: _actualDurationControllers[activity.id],
          keyboardType: TextInputType.number,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l10n.durationSecondsLabel,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
          ),
        ),
      if (activity.weightKg > 0)
        TextField(
          controller: _actualWeightControllers[activity.id],
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l10n.weightKg,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
          ),
        ),
    ];

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _actualNameControllers[activity.id],
                  enabled: !skipped,
                  maxLines: 1,
                  decoration: InputDecoration(
                    border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
                  ),
                ),
              ),
              IconButton(
                icon: Icon(
                  skipped ? Icons.undo : Icons.block,
                  size: 20,
                  color: skipped ? VigorColors.persimmon : VigorColors.stone,
                ),
                tooltip: l10n.notPerformed,
                onPressed: () => setState(() {
                  if (skipped) {
                    _skippedActivities.remove(activity.id);
                  } else {
                    _skippedActivities.add(activity.id);
                  }
                }),
              ),
            ],
          ),
          if (skipped)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                l10n.notPerformed,
                style: (useLiquidGlass
                        ? LiquidGlassTheme.bodyStyle
                        : Theme.of(context).textTheme.bodySmall)
                    ?.copyWith(color: VigorColors.persimmon),
              ),
            )
          else if (fields.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Row(
                children: [
                  for (var i = 0; i < fields.length; i++) ...[
                    if (i > 0) const SizedBox(width: 8),
                    Expanded(child: fields[i]),
                  ],
                ],
              ),
            ),
        ],
      ),
    );
  }

  /// challenge per trained primary muscle: a 0/1/2 segmented
  /// control per muscle, neutral preselected, so the section adds
  /// no required gesture to the modal minimum
  Widget _buildMuscleChallengeSection(bool useLiquidGlass) {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(
            l10n.muscleChallengeTitle,
            style: useLiquidGlass
                ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 16)
                : Theme.of(context).textTheme.titleMedium,
          ),
        ),
        ...widget.trainedMuscles.map(
          (muscle) => Padding(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    KnowledgeLabels.muscleLabel(muscle, l10n),
                    style: useLiquidGlass
                        ? LiquidGlassTheme.bodyStyle
                        : Theme.of(context).textTheme.bodyMedium,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                SegmentedButton<int>(
                  key: ValueKey('muscle-challenge-$muscle'),
                  showSelectedIcon: false,
                  style: SegmentedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    textStyle: Theme.of(context).textTheme.bodySmall,
                  ),
                  segments: [
                    ButtonSegment(
                      value: 0,
                      label: Text(l10n.muscleChallengeBarely),
                    ),
                    ButtonSegment(
                      value: 1,
                      label: Text(l10n.muscleChallengeRight),
                    ),
                    ButtonSegment(
                      value: 2,
                      label: Text(l10n.muscleChallengeLimit),
                    ),
                  ],
                  selected: {_muscleChallenge[muscle] ?? challengeNeutral},
                  onSelectionChanged: (selection) => setState(
                    () => _muscleChallenge[muscle] = selection.first,
                  ),
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }

  /// joint pain as a conditional tap: collapsed by default, so
  /// the normal session spends zero gestures on it. Expanding
  /// offers every muscle group, not only the trained primaries:
  /// pain can sit in a secondary muscle.
  Widget _buildJointPainSection(bool useLiquidGlass) {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        InkWell(
          key: const ValueKey('joint-pain-toggle'),
          onTap: () => setState(() => _jointPainExpanded = !_jointPainExpanded),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    l10n.jointPainTitle,
                    style: useLiquidGlass
                        ? LiquidGlassTheme.bodyStyle
                        : Theme.of(context).textTheme.bodyMedium,
                  ),
                ),
                if (_jointPainMuscles.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: Text(
                      '${_jointPainMuscles.length}',
                      style:
                          (useLiquidGlass
                                  ? LiquidGlassTheme.bodyStyle
                                  : Theme.of(context).textTheme.bodySmall)
                              ?.copyWith(
                                color: VigorColors.crimson,
                                fontWeight: FontWeight.w600,
                              ),
                    ),
                  ),
                Icon(
                  _jointPainExpanded
                      ? Icons.keyboard_arrow_up
                      : Icons.keyboard_arrow_down,
                  size: 20,
                  color: VigorColors.stone,
                ),
              ],
            ),
          ),
        ),
        if (_jointPainExpanded)
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: muscleGroups.map((muscle) {
              final isSelected = _jointPainMuscles.contains(muscle);
              return FilterChip(
                key: ValueKey('joint-pain-$muscle'),
                label: Text(
                  KnowledgeLabels.muscleLabel(muscle, l10n),
                  style: VigorTypography.label.copyWith(
                    color: isSelected
                        ? VigorColors.washi
                        : VigorColors.textPrimary(context),
                  ),
                ),
                selected: isSelected,
                backgroundColor: VigorColors.surface(context),
                selectedColor: VigorColors.crimson,
                checkmarkColor: VigorColors.washi,
                side: BorderSide(
                  color: isSelected
                      ? VigorColors.crimson
                      : VigorColors.border(context),
                ),
                onSelected: (selected) => setState(() {
                  if (selected) {
                    _jointPainMuscles.add(muscle);
                  } else {
                    _jointPainMuscles.remove(muscle);
                  }
                }),
              );
            }).toList(),
          ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final useLiquidGlass = PlatformHelper.useLiquidGlass;
    final l10n = AppLocalizations.of(context);
    return Dialog(
      backgroundColor: Colors.transparent,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 500, maxHeight: 600),
        decoration: useLiquidGlass
            ? LiquidGlassTheme.glassDecoration(
                borderRadius: 20,
                border: Border.all(
                  color: Colors.white.withValues(alpha: 0.2),
                  width: 1.5,
                ),
              )
            : BoxDecoration(
                color: Theme.of(context).colorScheme.surface,
                borderRadius: BorderRadius.circular(20),
              ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(24, 24, 24, 16),
                child: Text(
                  l10n.feedback,
                  style: useLiquidGlass
                      ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 20)
                      : Theme.of(context).textTheme.titleLarge,
                ),
              ),
              Flexible(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      // training quality rating
                      Builder(builder: (context) {
                        final primaryColor = useLiquidGlass
                            ? LiquidGlassTheme.primaryColor
                            : Theme.of(context).colorScheme.primary;
                        return Padding(
                          padding: const EdgeInsets.only(bottom: 4),
                          child: Row(
                            children: [
                              Expanded(
                                child: Text(
                                  l10n.trainingQuality,
                                  style: useLiquidGlass
                                      ? LiquidGlassTheme.bodyStyle
                                      : Theme.of(context).textTheme.bodyMedium,
                                ),
                              ),
                              IconButton(
                                icon: Icon(
                                  Icons.thumb_up_outlined,
                                  color: _trainingQuality == true ? primaryColor : VigorColors.stone,
                                ),
                                onPressed: () => setState(() => _trainingQuality = _trainingQuality == true ? null : true),
                                tooltip: l10n.good,
                              ),
                              IconButton(
                                icon: Icon(
                                  Icons.thumb_down_outlined,
                                  color: _trainingQuality == false ? primaryColor : VigorColors.stone,
                                ),
                                onPressed: () => setState(() => _trainingQuality = _trainingQuality == false ? null : false),
                                tooltip: l10n.bad,
                              ),
                            ],
                          ),
                        );
                      }),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 12),
                        child: Text(
                          l10n.trainingQualityHint,
                          style: (useLiquidGlass
                                  ? LiquidGlassTheme.bodyStyle
                                  : Theme.of(context).textTheme.bodySmall)
                              ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
                        ),
                      ),
                      // reason field when quality is bad
                      if (_trainingQuality == false)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 12),
                          child: TextField(
                            controller: _qualityReasonController,
                            maxLines: 1,
                            decoration: InputDecoration(
                              hintText: l10n.qualityReasonHint,
                              border: OutlineInputBorder(
                                borderRadius: BorderRadius.circular(12),
                              ),
                            ),
                            onChanged: (_) => setState(() {}),
                          ),
                        ),
                      // methodology stats (read-only, auto-generated)
                      if (widget.messagePrefix != null && widget.messagePrefix!.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 12),
                          child: TextField(
                            controller: TextEditingController(text: widget.messagePrefix!.trim()),
                            readOnly: true,
                            maxLines: 1,
                            style: TextStyle(
                              color: Theme.of(context).colorScheme.onSurfaceVariant,
                            ),
                            decoration: InputDecoration(
                              filled: true,
                              fillColor: Theme.of(context).colorScheme.surfaceContainerHighest,
                              border: OutlineInputBorder(
                                borderRadius: BorderRadius.circular(12),
                                borderSide: BorderSide.none,
                              ),
                            ),
                          ),
                        ),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 12),
                        child: Column(
                          children: [
                            Row(
                              mainAxisAlignment: MainAxisAlignment.spaceBetween,
                              children: [
                                Text(
                                  l10n.actualDuration,
                                  style: useLiquidGlass
                                      ? LiquidGlassTheme.bodyStyle
                                      : Theme.of(context).textTheme.bodyMedium,
                                ),
                                Text(
                                  '${_durationMinutes.round()}′',
                                  style: (useLiquidGlass
                                          ? LiquidGlassTheme.bodyStyle
                                          : Theme.of(context).textTheme.bodyMedium)
                                      ?.copyWith(fontWeight: FontWeight.w600),
                                ),
                              ],
                            ),
                            Slider(
                              value: _durationMinutes.clamp(_minDuration, _maxDuration),
                              min: _minDuration,
                              max: _maxDuration,
                              divisions: 34,
                              label: '${_durationMinutes.round()} min',
                              onChanged: (v) => setState(() => _durationMinutes = v),
                            ),
                          ],
                        ),
                      ),
                      TextField(
                        controller: _messageController,
                        maxLines: 1,
                        decoration: InputDecoration(
                          hintText: l10n.anyAdditionalComments,
                          border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                        onChanged: (_) => setState(() {}),
                      ),
                      const SizedBox(height: 16),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Text(
                          l10n.exercises,
                          style: useLiquidGlass
                              ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 16)
                              : Theme.of(context).textTheme.titleMedium,
                        ),
                      ),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Text(
                          l10n.ratingRefersToProposed,
                          style: (useLiquidGlass
                                  ? LiquidGlassTheme.bodyStyle
                                  : Theme.of(context).textTheme.bodySmall)
                              ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
                        ),
                      ),
                      ...widget.activities.map((a) => _ExerciseFeedbackRow(
                            name: a.name,
                            proposedDose: formatDose(
                              reps: a.activity.reps,
                              duration: a.activity.duration,
                              weightKg: a.activity.weightKg,
                            ),
                            performedDose: _performedDoseText(a.activity),
                            exercise: a.exercise,
                            feedback: _exerciseFeedback[a.id]!,
                            isFlagged: _flaggedActivities.contains(a.id),
                            showFlag: widget.showReports,
                            onFeedbackChanged: (feedback) {
                              setState(() => _exerciseFeedback[a.id] = feedback);
                            },
                            onFlagChanged: (flagged) {
                              setState(() {
                                if (flagged) {
                                  _flaggedActivities.add(a.id);
                                } else {
                                  _flaggedActivities.remove(a.id);
                                }
                              });
                            },
                          )),
                      if (widget.trainedMuscles.isNotEmpty) ...[
                        const SizedBox(height: 16),
                        _buildMuscleChallengeSection(useLiquidGlass),
                      ],
                      const SizedBox(height: 8),
                      _buildJointPainSection(useLiquidGlass),
                      if (widget.actualsActivities.isNotEmpty) ...[
                        const SizedBox(height: 16),
                        Padding(
                          padding: const EdgeInsets.only(bottom: 8),
                          child: Text(
                            l10n.performedValues,
                            style: useLiquidGlass
                                ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 16)
                                : Theme.of(context).textTheme.titleMedium,
                          ),
                        ),
                        ...widget.actualsActivities.map((a) => _buildActualRow(a, useLiquidGlass)),
                      ],
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(24),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    AdaptiveTextButton(
                      onPressed: () => Navigator.of(context).pop(null),
                      child: Text(l10n.cancel),
                    ),
                    const SizedBox(width: 16),
                    AdaptiveButton(
                      onPressed: _isValid ? _complete : null,
                      child: Text(l10n.complete),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ExerciseFeedbackRow extends StatelessWidget {
  final String name;

  /// the proposed dose the rating rates, always visible
  final String proposedDose;

  /// the performed dose when it differs from the proposal
  final String performedDose;
  final Exercise? exercise;
  final ExerciseFeedback feedback;
  final bool isFlagged;
  final bool showFlag;
  final ValueChanged<ExerciseFeedback> onFeedbackChanged;
  final ValueChanged<bool> onFlagChanged;

  const _ExerciseFeedbackRow({
    required this.name,
    required this.proposedDose,
    required this.performedDose,
    this.exercise,
    required this.feedback,
    required this.isFlagged,
    required this.showFlag,
    required this.onFeedbackChanged,
    required this.onFlagChanged,
  });

  @override
  Widget build(BuildContext context) {
    final useLiquidGlass = PlatformHelper.useLiquidGlass;
    final l10n = AppLocalizations.of(context);
    final isActive = feedback != ExerciseFeedback.none;
    // invert: slider -2 = too easy (left), +2 = impossible (right)
    final sliderValue = -(feedback.sliderValue ?? 0).toDouble();

    final activeColor = switch (feedback) {
      ExerciseFeedback.tooEasy || ExerciseFeedback.easy => VigorColors.indigo,
      ExerciseFeedback.ok || ExerciseFeedback.none => VigorColors.stone,
      ExerciseFeedback.tooHard || ExerciseFeedback.impossible => VigorColors.persimmon,
    };

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              if (exercise != null)
                Padding(
                  padding: const EdgeInsets.only(right: VigorSpacing.sm),
                  child: GestureDetector(
                    onTap: () => ExerciseModal.show(context, exercise!),
                    child: ExerciseThumbnail(
                      exercise: exercise,
                      playerService: context
                          .read<ServiceLocator>()
                          .exercisePlayerService,
                      gender: context
                              .read<AuthProvider>()
                              .currentUser
                              ?.profile
                              .gender ??
                          '',
                      showPlayBadge: false,
                      width: 28,
                      height: 28,
                      borderRadius: BorderRadius.circular(14),
                    ),
                  ),
                ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      name,
                      style: useLiquidGlass
                          ? LiquidGlassTheme.bodyStyle
                          : Theme.of(context).textTheme.bodyMedium,
                      overflow: TextOverflow.ellipsis,
                    ),
                    if (proposedDose.isNotEmpty)
                      Text(
                        performedDose.isEmpty
                            ? l10n.proposedDose(proposedDose)
                            : '${l10n.proposedDose(proposedDose)} · ${l10n.performedDose(performedDose)}',
                        style: (useLiquidGlass
                                ? LiquidGlassTheme.bodyStyle
                                : Theme.of(context).textTheme.bodySmall)
                            ?.copyWith(color: VigorColors.stone),
                        overflow: TextOverflow.ellipsis,
                      ),
                  ],
                ),
              ),
              Text(
                isActive ? feedback.label(l10n) : l10n.ok,
                style: (useLiquidGlass
                        ? LiquidGlassTheme.bodyStyle
                        : Theme.of(context).textTheme.bodySmall)
                    ?.copyWith(
                  color: isActive ? activeColor : VigorColors.stone,
                  fontWeight: FontWeight.w600,
                ),
              ),
              // flag (independent from feedback, only shown in completion mode)
              if (showFlag)
                IconButton(
                  icon: Icon(
                    isFlagged ? Icons.flag : Icons.flag_outlined,
                    color: isFlagged ? VigorColors.crimson : VigorColors.stone,
                    size: 20,
                  ),
                  onPressed: () => onFlagChanged(!isFlagged),
                  tooltip: 'Flag issue',
                  visualDensity: VisualDensity.compact,
                ),
            ],
          ),
          Opacity(
            opacity: isActive ? 1.0 : 0.35,
            child: SliderTheme(
              data: SliderTheme.of(context).copyWith(
                trackHeight: 3,
                thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 7),
                overlayShape: const RoundSliderOverlayShape(overlayRadius: 14),
                activeTrackColor: activeColor,
                thumbColor: activeColor,
                inactiveTrackColor: activeColor.withValues(alpha: 0.2),
              ),
              child: Slider(
                value: sliderValue,
                min: -2,
                max: 2,
                divisions: 4,
                onChanged: (v) => onFeedbackChanged(ExerciseFeedbackX.fromSliderValue(-v.round())),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
