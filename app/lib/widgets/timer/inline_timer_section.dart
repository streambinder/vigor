import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import '../../design/tokens.dart';
import '../../generated/app_localizations.dart';
import '../../models/activity_ext.dart';
import '../../providers/auth_provider.dart';
import '../../services/service_locator.dart';
import '../../timer/base_timer_notifier.dart';
import '../../timer/amrap_controller.dart';
import '../../timer/emom_controller.dart';
import '../../timer/for_time_controller.dart';
import '../../timer/timer_controller.dart';
import '../../timer/timer_mode.dart';
import '../../timer/training_interval.dart';
import '../../utils/knowledge_labels.dart';
import '../progress/expressive_linear_progress.dart';

/// Inline timer section for embedding in TrainingDetailsScreen.
/// Bordered card with progress bar, background exercise image, and attached control buttons.
class InlineTimerSection extends StatelessWidget {
  final BaseTimerNotifier notifier;
  final VoidCallback? onDone;
  final IconData fallbackIcon;

  const InlineTimerSection({
    super.key,
    required this.notifier,
    this.onDone,
    this.fallbackIcon = Icons.fitness_center,
  });

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    return ListenableBuilder(
      listenable: notifier,
      builder: (context, _) => Container(
        decoration: BoxDecoration(
          color: isDark ? VigorColors.darkSurface : VigorColors.lightSurface,
          borderRadius: VigorRadius.radiusLg,
        ),
        clipBehavior: Clip.antiAlias,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 280),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // "Timer" section header with overall elapsed timer
              Container(
                width: double.infinity,
                padding: VigorSpacing.paddingMd,
                decoration: BoxDecoration(
                  color: VigorColors.stone.withValues(alpha: 0.05),
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Text(
                      AppLocalizations.of(context).timer.toUpperCase(),
                      style: VigorTypography.headline.copyWith(color: VigorColors.stone, fontSize: 14),
                    ),
                    const SizedBox(width: VigorSpacing.sm),
                    Text(
                      notifier.formatDuration(notifier.totalElapsedSeconds),
                      style: VigorTypography.data.copyWith(color: VigorColors.stone, fontSize: 12),
                    ),
                  ],
                ),
              ),
              // progress bar right after section title
              TweenAnimationBuilder<Color?>(
                tween: ColorTween(end: notifier.phaseColor(Theme.of(context).brightness)),
                duration: VigorAnimation.medium,
                builder: (context, color, _) => ExpressiveLinearProgress(
                  value: notifier.progress,
                  minHeight: 5,
                  backgroundColor: VigorColors.stone.withValues(alpha: 0.15),
                  color: color,
                ),
              ),
              _buildContent(context),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildContent(BuildContext context) {
    final controller = notifier.controller;

    if (notifier.workoutCompleted) return _buildCompletionPhase(context);
    if (controller == null) {
      return const SizedBox(height: 160, child: Center(child: CircularProgressIndicator()));
    }
    if (!controller.hasStarted) return _buildCountdownPhase(context, controller);
    return _buildActivePhase(context, controller);
  }

  Widget _buildCountdownPhase(BuildContext context, TimerController controller) {
    // flat surface background, same height as active phase (220 image + ~54 buttons)
    return SizedBox(
      height: 274,
      child: Center(
        child: Text(
          '${controller.remainingSeconds}',
          style: VigorTypography.dataDisplay.copyWith(color: VigorColors.stone),
        ),
      ),
    );
  }

  Widget _buildActivePhase(BuildContext context, TimerController controller) {
    final interval = controller.currentInterval;
    if (interval == null) return const SizedBox.shrink();

    final mode = notifier.currentMode ?? TimerMode.interval;
    final brightness = Theme.of(context).brightness;
    final isRest = interval.type == IntervalType.rest;
    final l10n = AppLocalizations.of(context);
    final playerService =
        context.read<ServiceLocator>().exercisePlayerService;
    final gender =
        context.read<AuthProvider>().currentUser?.profile.gender ?? '';

    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTapUp: (details) {
        notifier.handleTap(details, context.size?.width ?? MediaQuery.of(context).size.width);
      },
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          FutureBuilder<Uint8List?>(
            future: interval.exercise == null
                ? Future.value(null)
                : playerService.still(interval.exercise!.id, gender),
            builder: (context, snapshot) {
              final bytes = snapshot.data;
              return _buildMainDisplay(context, controller, interval, mode, bytes, isRest, l10n);
            },
          ),
          _buildControlButtons(context, controller, mode, brightness),
        ],
      ),
    );
  }

  /// dot-separated row of activity details (no duration — shown in overlay)
  Widget _buildDataRow(BuildContext context, TimerController controller, TrainingInterval interval, bool isRest) {
    if (isRest) return const SizedBox.shrink();
    final parts = <String>[];
    if (interval.activity != null) {
      final activity = interval.activity!;
      final l10n = AppLocalizations.of(context);
      if (activity.reps > 0) parts.add('${activity.reps} reps');
      if (activity.weightKg > 0) parts.add('${activity.weightKgDisplay} kg');
      if (activity.modifiers.isNotEmpty) {
        parts.addAll(activity.modifiers.map((m) => KnowledgeLabels.modifierLabel(m, l10n)));
      }
    }
    if (parts.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(bottom: VigorSpacing.xs),
      child: Text(
        parts.join(' · '),
        style: VigorTypography.data.copyWith(color: Colors.white70, fontSize: 16),
        textAlign: TextAlign.center,
      ),
    );
  }

  /// exercise name or "REST" label anchored right above control buttons
  Widget _buildLabel(TrainingInterval interval, bool isRest, AppLocalizations l10n) {
    final label = isRest
        ? l10n.rest.toUpperCase()
        : (interval.activityName?.toUpperCase() ?? '');
    return Text(
      label,
      style: VigorTypography.headline.copyWith(color: Colors.white),
      textAlign: TextAlign.center,
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
    );
  }

  Widget _buildMainDisplay(
    BuildContext context,
    TimerController controller,
    TrainingInterval interval,
    TimerMode mode,
    Uint8List? bytes,
    bool isRest,
    AppLocalizations l10n,
  ) {
    // always use 220px fixed height on the dark blue palette token,
    // the same indigo as the rest-phase controls below. The exercise
    // still and the break/fallback icon sit above it in transparency,
    // so the area never falls back to a grey surface.
    final exerciseFallbackIcon = isRest ? Icons.local_drink : fallbackIcon;
    final showStill = bytes != null && !isRest;

    return Stack(
      children: [
        Container(
          key: const ValueKey('timer-display-background'),
          width: double.infinity,
          height: 220,
          color: VigorColors.indigo,
        ),
        if (showStill)
          SizedBox(
            width: double.infinity,
            height: 220,
            child: Opacity(
              key: const ValueKey('timer-display-still'),
              opacity: 0.35,
              child: Image.memory(bytes, fit: BoxFit.cover),
            ),
          ),
        // gradient overlay for readability of the white overlay text
        Container(
          width: double.infinity,
          height: 220,
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [
                Colors.black.withValues(alpha: 0.15),
                Colors.black.withValues(alpha: 0.55),
              ],
            ),
          ),
        ),
        if (!showStill)
          SizedBox(
            width: double.infinity,
            height: 220,
            child: Center(
              child: Icon(
                exerciseFallbackIcon,
                key: const ValueKey('timer-display-icon'),
                size: 120,
                color: VigorColors.washi.withValues(alpha: 0.4),
              ),
            ),
          ),
        // content on top
        SizedBox(
          width: double.infinity,
          height: 220,
          child: Padding(
            padding: VigorSpacing.paddingLg,
            child: Column(
              children: [
                Expanded(child: Center(child: _buildOverlayContent(context, controller, interval, mode))),
                // data row: countdown · reps · kg · modifiers
                _buildDataRow(context, controller, interval, isRest),
                // exercise/rest label right above controls
                _buildLabel(interval, isRest, l10n),
                _buildNextChip(controller),
              ],
            ),
          ),
        ),
      ],
    );
  }

  /// overlay content on the background image — mode-specific info only
  /// (exercise name, countdown, reps/kg are shown in the strip below)
  Widget _buildOverlayContent(
    BuildContext context,
    TimerController controller,
    TrainingInterval interval,
    TimerMode mode,
  ) {
    switch (mode) {
      case TimerMode.emom:
        final emom = controller as EmomController;
        if (emom.isResting || emom.isBlockRest) {
          return Text(_formatTime(controller.remainingSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white));
        }
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('MIN ${emom.currentRound}/${emom.totalRounds}', style: VigorTypography.label.copyWith(color: Colors.white70)),
            const SizedBox(height: VigorSpacing.md),
            Text(_formatTime(controller.remainingSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white)),
          ],
        );
      case TimerMode.amrap:
        final amrap = controller as AmrapController;
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('ROUND ${amrap.currentRound} (${amrap.activitiesInRound}/${amrap.activitiesPerRound})', style: VigorTypography.label.copyWith(color: Colors.white70)),
            const SizedBox(height: VigorSpacing.md),
            Text(_formatTime(amrap.globalSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white)),
          ],
        );
      case TimerMode.forTime:
        final forTime = controller as ForTimeController;
        return Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('ROUND ${forTime.currentRound}/${forTime.totalRounds}', style: VigorTypography.label.copyWith(color: Colors.white70)),
            const SizedBox(height: VigorSpacing.md),
            Text(_formatTime(forTime.globalSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white)),
          ],
        );
      case TimerMode.interval:
        final isRest = interval.type == IntervalType.rest;
        if (isRest) {
          return Text(_formatTime(controller.remainingSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white));
        }
        if (interval.activity != null && interval.activity!.duration > 0) {
          return Text(_formatTime(controller.remainingSeconds), style: VigorTypography.dataDisplay.copyWith(color: Colors.white));
        }
        return const SizedBox.shrink();
    }
  }

  /// pill chip shown below the exercise/rest label with the next interval name
  Widget _buildNextChip(TimerController controller) {
    final upcoming = controller.upcomingIntervals;
    if (upcoming.isEmpty) return const SizedBox.shrink();
    final next = upcoming.first;
    final isNextRest = next.type == IntervalType.rest;
    final name = isNextRest ? 'REST' : (next.activityName?.toUpperCase() ?? '');
    final durationHint = next.duration > 0 && !next.isRepBased ? ' · ${_formatTime(next.duration)}' : '';
    return Padding(
      padding: const EdgeInsets.only(top: VigorSpacing.xs),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.sm, vertical: 3),
        decoration: BoxDecoration(
          color: Colors.black.withValues(alpha: 0.35),
          borderRadius: BorderRadius.circular(100),
        ),
        child: Text(
          '→  $name$durationHint',
          style: VigorTypography.label.copyWith(color: Colors.white70, fontSize: 11),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
      ),
    );
  }

  Widget _buildCompletionPhase(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SizedBox(
          height: 220,
          child: Center(
            child: Container(
              width: 120,
              height: 120,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: VigorColors.gold.withValues(alpha: 0.15),
              ),
              child: const Icon(Icons.check_circle, size: 80, color: VigorColors.gold),
            ),
          ),
        ),
        // edge-to-edge button matching control buttons area
        GestureDetector(
          onTap: notifier.isSubmitting ? null : onDone,
          child: Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(vertical: VigorSpacing.md),
            color: notifier.isSubmitting ? VigorColors.stone.withValues(alpha: 0.2) : VigorColors.gold,
            child: Center(
              child: Text(
                l10n.complete,
                style: VigorTypography.label.copyWith(color: notifier.isSubmitting ? VigorColors.stone : Colors.white, fontWeight: FontWeight.w600),
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// attached button row matching the _buildPrimaryActions style from TrainingDetailsScreen
  Widget _buildControlButtons(BuildContext context, TimerController controller, TimerMode mode, Brightness brightness) {
    final phaseColor = notifier.phaseColor(brightness);
    return Row(
      children: [
        Expanded(child: _controlButton(
          icon: Icons.skip_previous,
          color: controller.canGoBack ? phaseColor.withValues(alpha: 0.7) : VigorColors.stone.withValues(alpha: 0.2),
          onPressed: controller.canGoBack ? () {
            notifier.stopWhistle();
            controller.skipBackward();
          } : null,
        )),
        Expanded(child: _controlButton(
          icon: controller.isPaused ? Icons.play_arrow : Icons.pause,
          color: phaseColor,
          onPressed: controller.togglePause,
        )),
        Expanded(child: _controlButton(
          icon: Icons.skip_next,
          color: phaseColor.withValues(alpha: 0.7),
          onPressed: () {
            notifier.stopWhistle();
            controller.skipForward();
          },
        )),
      ],
    );
  }

  Widget _controlButton({required IconData icon, required Color color, VoidCallback? onPressed}) {
    final isDisabled = onPressed == null;
    final targetColor = isDisabled ? VigorColors.stone.withValues(alpha: 0.2) : color;
    return GestureDetector(
      onTap: onPressed,
      child: AnimatedContainer(
        duration: VigorAnimation.medium,
        curve: VigorAnimation.defaultCurve,
        padding: const EdgeInsets.symmetric(vertical: VigorSpacing.md),
        color: targetColor,
        child: Center(
          child: Icon(icon, size: 22, color: isDisabled ? VigorColors.stone : Colors.white),
        ),
      ),
    );
  }

  String _formatTime(int seconds) {
    final minutes = seconds ~/ 60;
    final secs = seconds % 60;
    return '${minutes.toString().padLeft(2, '0')}:${secs.toString().padLeft(2, '0')}';
  }
}
