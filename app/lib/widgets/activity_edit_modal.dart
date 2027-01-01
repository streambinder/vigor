import 'package:material_ui/material_ui.dart';

import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
import '../dto/post_activity_alternative_response.dart';
import '../generated/app_localizations.dart';
import '../models/activity.dart';
import '../models/activity_actual.dart';
import '../utils/activity_override.dart';
import '../utils/feedback_modal.dart' show formatWeightForField;
import 'adaptive/adaptive.dart';
import 'exercise_catalog_picker.dart';

/// Fetches one random alternative, excluding the performed
/// exercise standing in the modal. Null reads as failure.
typedef RandomAlternativeFetcher =
    Future<PostActivityAlternativeResponse?> Function(
      String? excludeExerciseId,
    );

/// The modal outcome: the performed exercise and the box
/// values, recorded by the caller as an override draft entry.
class ActivityEditResult {
  final ExerciseCatalogItem performed;
  final int? reps;
  final int? duration;
  final double? weightKg;
  final int? rest;

  const ActivityEditResult({
    required this.performed,
    this.reps,
    this.duration,
    this.weightKg,
    this.rest,
  });
}

/// The single edit modal of one activity (cycle 080): reps,
/// duration, weight, and rest boxes, a random button below
/// them, and the catalog selection below that. Every change
/// is modal state until save; cancel discards it, and each
/// change reverts inside the modal.
Future<ActivityEditResult?> showActivityEditModal(
  BuildContext context, {
  required Activity activity,
  required ExerciseCatalogItem proposed,
  ActivityActual? actual,
  ExerciseCatalogItem? performed,
  required RandomAlternativeFetcher onRandom,
}) {
  return showDialog<ActivityEditResult>(
    context: context,
    builder: (_) => ActivityEditModal(
      activity: activity,
      proposed: proposed,
      actual: actual,
      performed: performed,
      onRandom: onRandom,
    ),
  );
}

class ActivityEditModal extends StatefulWidget {
  final Activity activity;
  final ExerciseCatalogItem proposed;
  final ActivityActual? actual;
  final ExerciseCatalogItem? performed;
  final RandomAlternativeFetcher onRandom;

  const ActivityEditModal({
    super.key,
    required this.activity,
    required this.proposed,
    this.actual,
    this.performed,
    required this.onRandom,
  });

  @override
  State<ActivityEditModal> createState() => _ActivityEditModalState();
}

class _ActivityEditModalState extends State<ActivityEditModal> {
  late ExerciseCatalogItem _performed;
  late final TextEditingController _repsController;
  late final TextEditingController _durationController;
  late final TextEditingController _weightController;
  late final TextEditingController _restController;
  bool _randomLoading = false;

  // dose snapshot from before the first swap in this session,
  // so reverting the exercise restores it exactly
  ({String reps, String duration, String weight, String rest})? _doseBeforeSwap;

  Activity get _activity => widget.activity;

  bool get _swapped => _performed.id != _activity.exerciseId;

  @override
  void initState() {
    super.initState();
    _performed = widget.performed ?? widget.proposed;
    final actual = widget.actual;
    _repsController = TextEditingController(
      text: '${actual?.reps ?? _activity.reps}',
    );
    _durationController = TextEditingController(
      text: '${actual?.duration ?? _activity.duration}',
    );
    _weightController = TextEditingController(
      text: formatWeightForField(actual?.weightKg ?? _activity.weightKg),
    );
    _restController = TextEditingController(
      text: '${actual?.rest ?? _activity.rest}',
    );
  }

  @override
  void dispose() {
    _repsController.dispose();
    _durationController.dispose();
    _weightController.dispose();
    _restController.dispose();
    super.dispose();
  }

  /// sets the performed exercise and adapts the boxes to its
  /// mode and loadability: the standing dose survives where
  /// the dimension exists, a missing dimension starts from
  /// the feedback defaults, and a slot dose from the random
  /// alternative lands as given
  void _pick(
    ExerciseCatalogItem item, {
    int? reps,
    int? duration,
    int? rest,
    double? weightKg,
  }) {
    setState(() {
      if (!_swapped && item.id != _activity.exerciseId) {
        _doseBeforeSwap = (
          reps: _repsController.text,
          duration: _durationController.text,
          weight: _weightController.text,
          rest: _restController.text,
        );
      }
      _performed = item;
      if (reps != null) {
        _repsController.text = '$reps';
      } else if (item.mode != 'duration' &&
          (int.tryParse(_repsController.text) ?? 0) <= 0) {
        _repsController.text = '${_activity.reps > 0 ? _activity.reps : 10}';
      }
      if (duration != null) {
        _durationController.text = '$duration';
      } else if (item.mode != 'reps' &&
          (int.tryParse(_durationController.text) ?? 0) <= 0) {
        _durationController.text =
            '${_activity.duration > 0 ? _activity.duration : 30}';
      }
      if (weightKg != null) {
        _weightController.text = formatWeightForField(weightKg);
      }
      if (rest != null) {
        _restController.text = '$rest';
      }
    });
  }

  /// returns to the proposed exercise, restoring the dose
  /// from before the swap in this session; a swap recorded
  /// before the modal opened returns to the proposed dose
  void _revertExercise() {
    setState(() {
      _performed = widget.proposed;
      final dose = _doseBeforeSwap;
      _doseBeforeSwap = null;
      _repsController.text = dose?.reps ?? '${_activity.reps}';
      _durationController.text = dose?.duration ?? '${_activity.duration}';
      _weightController.text =
          dose?.weight ?? formatWeightForField(_activity.weightKg);
      _restController.text = dose?.rest ?? '${_activity.rest}';
    });
  }

  /// every change back to the proposal; saving then clears
  /// the override entry
  void _revertAll() {
    setState(() {
      _performed = widget.proposed;
      _doseBeforeSwap = null;
      _repsController.text = '${_activity.reps}';
      _durationController.text = '${_activity.duration}';
      _weightController.text = formatWeightForField(_activity.weightKg);
      _restController.text = '${_activity.rest}';
    });
  }

  Future<void> _random() async {
    if (_randomLoading) return;
    final l10n = AppLocalizations.of(context);
    setState(() => _randomLoading = true);
    final alternative = await widget.onRandom(_performed.id);
    if (!mounted) return;
    setState(() => _randomLoading = false);
    if (alternative == null) {
      AdaptiveNotification.showError(
        context: context,
        message: l10n.failedToFetchAlternative,
      );
      return;
    }
    _pick(
      alternative.exercise,
      reps: alternative.reps,
      duration: alternative.duration,
      rest: alternative.rest,
      weightKg: alternative.weightKg,
    );
  }

  void _save() {
    Navigator.of(context).pop(
      ActivityEditResult(
        performed: _performed,
        reps: int.tryParse(_repsController.text.trim()),
        duration: int.tryParse(_durationController.text.trim()),
        weightKg: double.tryParse(
          _weightController.text.trim().replaceAll(',', '.'),
        ),
        rest: int.tryParse(_restController.text.trim()),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final proposedDose = formatDose(
      reps: _activity.reps,
      duration: _activity.duration,
      weightKg: _activity.weightKg,
    );
    final showReps = _performed.mode != 'duration';
    final showDuration = _performed.mode != 'reps';
    final showWeight = _performed.loadable == true;
    final boxes = <Widget>[
      if (showReps)
        TextField(
          key: const ValueKey('override-reps'),
          controller: _repsController,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(labelText: l10n.repsLabel),
        ),
      if (showDuration)
        TextField(
          key: const ValueKey('override-duration'),
          controller: _durationController,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(labelText: l10n.durationSecondsLabel),
        ),
      if (showWeight)
        TextField(
          key: const ValueKey('override-weight'),
          controller: _weightController,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(labelText: l10n.weightKg),
        ),
      TextField(
        key: const ValueKey('override-rest'),
        controller: _restController,
        keyboardType: TextInputType.number,
        decoration: InputDecoration(labelText: l10n.restSecondsLabel),
      ),
    ];

    return Dialog(
      insetPadding: const EdgeInsets.symmetric(
        horizontal: VigorSpacing.lg,
        vertical: VigorSpacing.xl,
      ),
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: 500,
          maxHeight: MediaQuery.sizeOf(context).height * 0.9,
        ),
        child: Padding(
          padding: VigorSpacing.paddingLg,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      _performed.name,
                      style: VigorTypography.headline.copyWith(
                        fontSize: 18,
                        color: VigorColors.textPrimary(context),
                      ),
                    ),
                  ),
                  if (_swapped)
                    IconButton(
                      key: const ValueKey('edit-revert-exercise'),
                      icon: const Icon(
                        Icons.undo,
                        size: 20,
                        color: VigorColors.indigo,
                      ),
                      tooltip: l10n.revertSwap,
                      visualDensity: VisualDensity.compact,
                      onPressed: _revertExercise,
                    ),
                ],
              ),
              if (_swapped)
                Text(
                  l10n.proposedExercise(_activity.name),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              if (proposedDose.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Text(
                    l10n.proposedDose(proposedDose),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ),
              const SizedBox(height: VigorSpacing.md),
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (var i = 0; i < boxes.length; i++) ...[
                    if (i > 0) const SizedBox(width: VigorSpacing.sm),
                    Expanded(child: boxes[i]),
                  ],
                ],
              ),
              const SizedBox(height: VigorSpacing.md),
              AdaptiveButton(
                key: const ValueKey('edit-random'),
                isSecondary: true,
                onPressed: _randomLoading ? null : _random,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    const Icon(Icons.shuffle, size: 18),
                    const SizedBox(width: VigorSpacing.sm),
                    Text(l10n.randomExercise),
                  ],
                ),
              ),
              const SizedBox(height: VigorSpacing.md),
              Text(
                l10n.swapExercise,
                style: VigorTypography.body.copyWith(
                  fontWeight: FontWeight.w600,
                  color: VigorColors.textPrimary(context),
                ),
              ),
              const SizedBox(height: VigorSpacing.sm),
              Flexible(
                child: ExerciseCatalogSelector(
                  keyPrefix: 'edit',
                  onPick: _pick,
                ),
              ),
              const SizedBox(height: VigorSpacing.sm),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    key: const ValueKey('edit-revert-all'),
                    onPressed: _revertAll,
                    child: Text(l10n.revertOverride),
                  ),
                  TextButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: Text(l10n.cancel),
                  ),
                  TextButton(
                    key: const ValueKey('edit-save'),
                    onPressed: _save,
                    child: Text(l10n.saveChanges),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
