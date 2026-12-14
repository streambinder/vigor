import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../models/exercise.dart';
import '../providers/auth_provider.dart';
import '../services/exercise_player_service.dart';
import '../services/service_locator.dart';
import '../theme/liquid_glass_theme.dart';
import '../utils/platform_helper.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/button_group.dart';
import '../widgets/exercise_player_view.dart';

enum _ExerciseTab { cues, instructions }

class ExerciseModal {
  static void show(BuildContext context, Exercise exercise) {
    final playerService =
        context.read<ServiceLocator>().exercisePlayerService;
    final gender =
        context.read<AuthProvider>().currentUser?.profile.gender ?? '';
    showDialog(
      context: context,
      barrierDismissible: true,
      builder: (context) => Dialog(
        backgroundColor: Colors.transparent,
        child: _ExerciseModalContent(
          exercise: exercise,
          playerService: playerService,
          gender: gender,
        ),
      ),
    );
  }
}

class _ExerciseModalContent extends StatefulWidget {
  final Exercise exercise;
  final ExercisePlayerService playerService;
  final String gender;
  const _ExerciseModalContent({
    required this.exercise,
    required this.playerService,
    required this.gender,
  });

  @override
  State<_ExerciseModalContent> createState() => _ExerciseModalContentState();
}

class _ExerciseModalContentState extends State<_ExerciseModalContent> {
  late _ExerciseTab _selectedTab;
  late final Future<Map<String, ExerciseStillVariants>> _stillsFuture;
  late final Future<Map<String, String>> _animatedFuture;
  bool _showPlayer = false;

  @override
  void initState() {
    super.initState();
    // default to cues when available, otherwise instructions
    _selectedTab = widget.exercise.cues.isNotEmpty
        ? _ExerciseTab.cues
        : _ExerciseTab.instructions;
    _stillsFuture = widget.playerService.stills();
    _animatedFuture = widget.playerService.animatedExercises();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final exercise = widget.exercise;
    final hasCues = exercise.cues.isNotEmpty;
    final hasInstructions = exercise.instructions.isNotEmpty;
    final showTabs = hasCues && hasInstructions;

    return Container(
      constraints: const BoxConstraints(maxWidth: 600),
      decoration: PlatformHelper.useLiquidGlass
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
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              FutureBuilder<Map<String, ExerciseStillVariants>>(
                future: _stillsFuture,
                builder: (context, snapshot) {
                  if (snapshot.connectionState == ConnectionState.waiting) {
                    return _placeholderBox();
                  }
                  final bytes = snapshot.data?[exercise.id]
                      ?.bytesFor(widget.gender);
                  if (bytes == null) {
                    return _placeholderBox();
                  }
                  final still = _buildStillImage(bytes);
                  return FutureBuilder<Map<String, String>>(
                    future: _animatedFuture,
                    builder: (context, animatedSnapshot) {
                      final isAnimated =
                          animatedSnapshot.data?.containsKey(exercise.id) ??
                              false;
                      if (!isAnimated) {
                        return still;
                      }
                      return Stack(
                        children: [
                          _showPlayer
                              ? ExercisePlayerView(
                                  exercise: exercise,
                                  playerService: widget.playerService,
                                  fallback: still,
                                )
                              : still,
                          Positioned(
                            right: 8,
                            top: 8,
                            child: Container(
                              decoration: const BoxDecoration(
                                color: Colors.black54,
                                shape: BoxShape.circle,
                              ),
                              child: IconButton(
                                icon: Icon(
                                  _showPlayer
                                      ? Icons.image
                                      : Icons.view_in_ar,
                                  color: Colors.white,
                                ),
                                onPressed: () => setState(
                                  () => _showPlayer = !_showPlayer,
                                ),
                              ),
                            ),
                          ),
                        ],
                      );
                    },
                  );
                },
              ),
              Padding(
                padding: const EdgeInsets.all(24.0),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      exercise.name,
                      style: PlatformHelper.useLiquidGlass
                          ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 22)
                          : Theme.of(context).textTheme.headlineSmall,
                    ),
                    if (hasCues || hasInstructions) ...[
                      const SizedBox(height: 16),
                      if (showTabs) ...[
                        SizedBox(
                          width: double.infinity,
                          child: ExpressiveButtonGroup<_ExerciseTab>(
                            items: [
                              ExpressiveButtonGroupItem(
                                value: _ExerciseTab.cues,
                                label: Text(
                                  l10n.cues,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                              ExpressiveButtonGroupItem(
                                value: _ExerciseTab.instructions,
                                label: Text(
                                  l10n.instructions,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            ],
                            selected: _selectedTab,
                            onSelected: (tab) => setState(() => _selectedTab = tab),
                          ),
                        ),
                        const SizedBox(height: 16),
                      ],
                      if (!showTabs && hasInstructions)
                        _buildSectionHeader(context, l10n.instructions),
                      if (!showTabs && hasCues)
                        _buildSectionHeader(context, l10n.cues),
                      if (_selectedTab == _ExerciseTab.cues && hasCues)
                        _buildCuesList(exercise.cues, context),
                      if (_selectedTab == _ExerciseTab.instructions && hasInstructions)
                        _buildInstructionsList(exercise.instructions, context),
                    ],
                    const SizedBox(height: 16),
                    Align(
                      alignment: Alignment.centerRight,
                      child: AdaptiveTextButton(
                        onPressed: () => Navigator.of(context).pop(),
                        child: Text(l10n.close),
                      ),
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

  Widget _placeholderBox() {
    return Container(
      height: 200,
      color: VigorColors.stone.withValues(alpha: 0.1),
      child: Center(
        child: Icon(
          Icons.fitness_center,
          size: 200 * 0.4,
          color: VigorColors.stone.withValues(alpha: 0.5),
        ),
      ),
    );
  }

  Widget _buildStillImage(Uint8List bytes) {
    return Container(
      height: 300,
      color: VigorColors.stone.withValues(alpha: 0.1),
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(6),
          child: Image.memory(
            bytes,
            fit: BoxFit.contain,
          ),
        ),
      ),
    );
  }

  Widget _buildSectionHeader(BuildContext context, String title) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Text(
        title,
        style: PlatformHelper.useLiquidGlass
            ? LiquidGlassTheme.headlineStyle.copyWith(fontSize: 16)
            : Theme.of(context).textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.bold,
                ),
      ),
    );
  }

  Widget _buildCuesList(List<String> cues, BuildContext context) {
    return Column(
      children: cues.map((cue) => Padding(
        padding: const EdgeInsets.only(bottom: 8.0),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: 24,
              child: Text(
                '•',
                style: VigorTypography.label.copyWith(
                  fontWeight: FontWeight.bold,
                  color: VigorColors.indigoAdaptive(context),
                ),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                cue,
                style: PlatformHelper.useLiquidGlass
                    ? LiquidGlassTheme.bodyStyle
                    : Theme.of(context).textTheme.bodyMedium,
              ),
            ),
          ],
        ),
      )).toList(),
    );
  }

  Widget _buildInstructionsList(List<String> instructions, BuildContext context) {
    return Column(
      children: instructions.asMap().entries.map((entry) => Padding(
        padding: const EdgeInsets.only(bottom: 8.0),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: 24,
              child: Text(
                '${entry.key + 1}.',
                style: VigorTypography.label.copyWith(
                  fontWeight: FontWeight.bold,
                  color: VigorColors.indigoAdaptive(context),
                ),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                entry.value,
                style: PlatformHelper.useLiquidGlass
                    ? LiquidGlassTheme.bodyStyle
                    : Theme.of(context).textTheme.bodyMedium,
              ),
            ),
          ],
        ),
      )).toList(),
    );
  }
}
