import 'dart:math';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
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
import '../services/exercise_player_service.dart';
import '../services/service_locator.dart';
import '../theme/liquid_glass_theme.dart';
import '../utils/activity_override.dart';
import '../utils/exercise_modal.dart';
import '../utils/knowledge_labels.dart';
import '../utils/muscle_feedback.dart';
import '../utils/platform_helper.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/exercise_catalog_picker.dart';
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
/// untouched activity records nothing. A swapped draft (cycle
/// 043) records the performed catalog identity with its explicit
/// performed dose: dimensions derive from the performed mode and
/// loadability, never from the proposal it replaced.
ActivityActual? activityActualFromDraft({
  required Activity activity,
  required String name,
  required String reps,
  required String duration,
  required String weight,
  required bool skipped,
  ExerciseCatalogItem? performed,
}) {
  if (skipped) return ActivityActual(skipped: true);
  final parsedReps = int.tryParse(reps.trim());
  final parsedDuration = int.tryParse(duration.trim());
  final parsedWeight = double.tryParse(weight.trim().replaceAll(',', '.'));
  if (performed != null && performed.id != activity.exerciseId) {
    return ActivityActual(
      reps: performed.mode != 'duration' && parsedReps != null && parsedReps > 0 ? parsedReps : null,
      duration: performed.mode != 'reps' && parsedDuration != null && parsedDuration > 0 ? parsedDuration : null,
      weightKg: performed.loadable == true && parsedWeight != null && parsedWeight > 0 ? parsedWeight : null,
      name: performed.name,
      exerciseId: performed.id,
    );
  }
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
  // rename stored by an earlier version: carried through a
  // re-save unchanged, never editable here (cycle 042)
  late final Map<String, String> _storedActualNames;
  late final Map<String, TextEditingController> _actualRepsControllers;
  late final Map<String, TextEditingController> _actualDurationControllers;
  late final Map<String, TextEditingController> _actualWeightControllers;
  late final Set<String> _skippedActivities;

  // performed catalog exercise per activity when the user swapped
  // the proposal at feedback time (cycle 043); the name and dose
  // snapshots from before the first swap in this session, so
  // revert restores them exactly
  late final Map<String, ExerciseCatalogItem> _performedItems;
  final Map<String, String?> _nameBeforeSwap = {};
  final Map<String, ({String reps, String duration, String weight})> _doseBeforeSwap = {};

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
    _storedActualNames = {};
    _actualRepsControllers = {};
    _actualDurationControllers = {};
    _actualWeightControllers = {};
    _skippedActivities = {};
    _performedItems = {};
    for (final a in widget.actualsActivities) {
      final actual = existingActuals[a.id];
      if (actual?.name != null) _storedActualNames[a.id] = actual!.name!;
      _actualRepsControllers[a.id] = TextEditingController(text: '${actual?.reps ?? a.reps}');
      _actualDurationControllers[a.id] = TextEditingController(text: '${actual?.duration ?? a.duration}');
      _actualWeightControllers[a.id] = TextEditingController(text: formatWeightForField(actual?.weightKg ?? a.weightKg));
      if (actual?.isSkipped ?? false) _skippedActivities.add(a.id);
      if (actual != null && actual.isSwapped(a.exerciseId)) {
        // identity and snapshot name are stored; mode and muscles
        // enrich from the catalog below
        _performedItems[a.id] = ExerciseCatalogItem(
          id: actual.exerciseId!,
          name: actual.name ?? actual.exerciseId!,
          equipment: const [],
          primaryMuscles: const [],
          mode: actual.reps == null && actual.duration != null ? 'duration' : 'reps',
          type: '',
          loadable: actual.weightKg != null,
        );
      }
    }
    if (_performedItems.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _enrichPerformed());
    }
  }

  /// replaces the stored-snapshot performed items with their
  /// catalog records, so mode, loadability, and muscles are the
  /// catalog truth on re-edit
  Future<void> _enrichPerformed() async {
    final ServiceLocator locator;
    try {
      locator = context.read<ServiceLocator>();
    } catch (_) {
      return;
    }
    final response = await locator.planService.getExercises();
    if (!mounted || !response.isSuccess || response.data == null) return;
    final byId = {for (final item in response.data!) item.id: item};
    setState(() {
      for (final entry in _performedItems.entries.toList()) {
        final catalogItem = byId[entry.value.id];
        if (catalogItem != null) _performedItems[entry.key] = catalogItem;
      }
    });
  }

  ExercisePlayerService? get _playerService {
    try {
      return context.read<ServiceLocator>().exercisePlayerService;
    } catch (_) {
      return null;
    }
  }

  String get _gender {
    try {
      return context.read<AuthProvider>().currentUser?.profile.gender ?? '';
    } catch (_) {
      return '';
    }
  }

  /// opens the catalog selector for one activity and records the
  /// performed identity; picking the proposed exercise itself
  /// reverts the swap
  Future<void> _swapActivity(Activity activity) async {
    final l10n = AppLocalizations.of(context);
    final item = await showExerciseCatalogPicker(context, title: l10n.swapExercise, keyPrefix: 'feedback');
    if (item == null || !mounted) return;
    setState(() {
      if (!_performedItems.containsKey(activity.id)) {
        _nameBeforeSwap[activity.id] = _storedActualNames[activity.id];
        _doseBeforeSwap[activity.id] = (
          reps: _actualRepsControllers[activity.id]!.text,
          duration: _actualDurationControllers[activity.id]!.text,
          weight: _actualWeightControllers[activity.id]!.text,
        );
      }
      if (item.id == activity.exerciseId) {
        _revertSwap(activity);
        return;
      }
      _performedItems[activity.id] = item;
      _skippedActivities.remove(activity.id);
      _prefillSwappedDose(activity, item);
    });
  }

  /// dose fields prefill from the current values where the
  /// performed dimension exists; a dimension the proposal never
  /// carried starts from the catalog-picker default
  void _prefillSwappedDose(Activity activity, ExerciseCatalogItem item) {
    final reps = _actualRepsControllers[activity.id]!;
    if (item.mode != 'duration' && (int.tryParse(reps.text) ?? 0) <= 0) {
      reps.text = '${activity.reps > 0 ? activity.reps : 10}';
    }
    final duration = _actualDurationControllers[activity.id]!;
    if (item.mode != 'reps' && (int.tryParse(duration.text) ?? 0) <= 0) {
      duration.text = '${activity.duration > 0 ? activity.duration : 30}';
    }
  }

  /// returns the row to the proposed exercise, restoring the name
  /// and dose from before the swap in this session; a swap stored
  /// by an earlier save clears its snapshot name
  void _revertSwap(Activity activity) {
    _performedItems.remove(activity.id);
    if (_nameBeforeSwap.containsKey(activity.id)) {
      final prior = _nameBeforeSwap.remove(activity.id);
      if (prior != null) {
        _storedActualNames[activity.id] = prior;
      } else {
        _storedActualNames.remove(activity.id);
      }
    } else {
      _storedActualNames.remove(activity.id);
    }
    final dose = _doseBeforeSwap.remove(activity.id);
    _actualRepsControllers[activity.id]!.text = dose?.reps ?? '${activity.reps}';
    _actualDurationControllers[activity.id]!.text = dose?.duration ?? '${activity.duration}';
    _actualWeightControllers[activity.id]!.text = dose?.weight ?? formatWeightForField(activity.weightKg);
  }

  @override
  void dispose() {
    _messageController.dispose();
    _qualityReasonController.dispose();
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
    // a swapped row needs its explicit performed dose, or the
    // backend rejects the record
    for (final entry in _performedItems.entries) {
      if (_skippedActivities.contains(entry.key)) continue;
      final item = entry.value;
      final reps = int.tryParse(_actualRepsControllers[entry.key]?.text ?? '') ?? 0;
      final duration = int.tryParse(_actualDurationControllers[entry.key]?.text ?? '') ?? 0;
      final hasDose = (item.mode != 'duration' && reps > 0) || (item.mode != 'reps' && duration > 0);
      if (!hasDose) return false;
    }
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
        name: _storedActualNames[a.id] ?? a.name,
        reps: _actualRepsControllers[a.id]!.text,
        duration: _actualDurationControllers[a.id]!.text,
        weight: _actualWeightControllers[a.id]!.text,
        skipped: _skippedActivities.contains(a.id),
        performed: _performedItems[a.id],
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
    final performed = _performedItems[activity.id];
    if (performed != null) {
      // the substitute names itself beside its dose: the rating
      // row keeps rating the proposal above it
      final dose = formatDose(
        reps: performed.mode != 'duration' ? reps : 0,
        duration: performed.mode != 'reps' ? duration : 0,
        weightKg: performed.loadable == true ? weight : 0,
      );
      return dose.isEmpty ? performed.name : '${performed.name} $dose';
    }
    if (reps == activity.reps && duration == activity.duration && weight == activity.weightKg) {
      return '';
    }
    return formatDose(reps: reps, duration: duration, weightKg: weight);
  }

  Widget _buildActualRow(Activity activity, bool useLiquidGlass) {
    final l10n = AppLocalizations.of(context);
    final skipped = _skippedActivities.contains(activity.id);
    final performed = _performedItems[activity.id];
    // dose dimensions follow the performed exercise when swapped,
    // the proposal otherwise (cycle 043)
    final showReps = performed == null ? activity.reps > 0 : performed.mode != 'duration';
    final showDuration = performed == null ? activity.duration > 0 : performed.mode != 'reps';
    final showWeight = performed == null ? activity.weightKg > 0 : performed.loadable == true;
    final fields = <Widget>[
      if (showReps)
        TextField(
          controller: _actualRepsControllers[activity.id],
          keyboardType: TextInputType.number,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l10n.repsLabel,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
          ),
        ),
      if (showDuration)
        TextField(
          controller: _actualDurationControllers[activity.id],
          keyboardType: TextInputType.number,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l10n.durationSecondsLabel,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
          ),
        ),
      if (showWeight)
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
              if (performed != null && _playerService != null) ...[
                ExerciseThumbnail(
                  exercise: thumbnailExercise(
                    id: performed.id,
                    name: performed.name,
                    equipment: performed.equipment,
                    muscles: performed.primaryMuscles,
                    mode: performed.mode,
                    type: performed.type,
                    loadable: performed.loadable,
                  ),
                  playerService: _playerService!,
                  gender: _gender,
                  showPlayBadge: false,
                  width: 36,
                  height: 36,
                  borderRadius: BorderRadius.circular(8),
                ),
                const SizedBox(width: 8),
              ],
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      performed?.name ?? _storedActualNames[activity.id] ?? activity.displayName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.bodyMedium,
                    ),
                    if (performed != null)
                      Text(
                        [
                          ...performed.primaryMuscles.map((muscle) => KnowledgeLabels.muscleLabel(muscle, l10n)),
                          l10n.proposedExercise(activity.displayName),
                        ].join(' · '),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(color: VigorColors.stone),
                      ),
                  ],
                ),
              ),
              if (performed != null)
                IconButton(
                  key: ValueKey('feedback-swap-revert-${activity.id}'),
                  icon: const Icon(Icons.undo, size: 20, color: VigorColors.indigo),
                  tooltip: l10n.revertSwap,
                  onPressed: () => setState(() => _revertSwap(activity)),
                ),
              IconButton(
                key: ValueKey('feedback-swap-${activity.id}'),
                icon: Icon(Icons.swap_horiz, size: 20, color: performed != null ? VigorColors.indigo : VigorColors.stone),
                tooltip: l10n.swapExercise,
                onPressed: () => _swapActivity(activity),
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
