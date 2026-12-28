import 'dart:async';
import 'dart:math';

import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../models/available_exercise_type.dart';
import '../models/finalization_notice.dart';
import '../models/flow_session.dart';
import '../models/gym.dart';
import '../models/plan.dart';
import '../models/profile_data.dart' as profile_models;
import '../models/training.dart';
import '../providers/auth_provider.dart';
import '../services/service_locator.dart';
import '../services/training_service.dart';
import '../services/progress_service.dart';
import '../services/preferences_service.dart';
import '../services/user_service.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/button_group.dart';
import '../widgets/equipment_selector.dart';
import '../widgets/segmented_control.dart';
import '../widgets/user_select_dialog.dart';
import '../theme/liquid_glass_theme.dart';
import '../utils/knowledge_labels.dart';
import '../utils/muscle_feedback.dart';
import '../utils/platform_helper.dart';

enum EquipmentMode { bodyweight, gym, custom }

enum _SessionMode { training, flow, plan }

class TrainingGenerationModal extends StatefulWidget {
  final List<Gym> gyms;
  final Function(Training)? onSuccess;
  final Function(FlowSession)? onFlowSuccess;

  const TrainingGenerationModal({
    super.key,
    required this.gyms,
    this.onSuccess,
    this.onFlowSuccess,
  });

  @override
  State<TrainingGenerationModal> createState() =>
      _TrainingGenerationModalState();
}

class _TrainingGenerationModalState extends State<TrainingGenerationModal> {
  final _formKey = GlobalKey<FormState>();
  final _promptController = TextEditingController();
  final _random = Random();

  // the stored default (sticky) prompt composes server-side into
  // the request part, like the gym prompt; the toggle opts out
  // for one generation, default on. The custom prompt field
  // starts empty: it holds today's request only.
  String? _storedPrompt;
  bool _useDefaultPrompt = true;
  AuthProvider? _authProvider;

  // the selected gym's prompt composes server-side (cycle 022);
  // the toggle opts out for one generation, default on (Q-004)
  bool _useGymPrompt = true;

  late int _duration; // minutes, range: 10-180

  EquipmentMode _equipmentMode = EquipmentMode.bodyweight;
  _SessionMode _sessionMode = _SessionMode.training;

  // AnimatedSize cannot take a zero duration: a child resize
  // then restarts its controller synchronously inside layout.
  // One millisecond is instant and stays clear of that.
  static const _instantResize = Duration(milliseconds: 1);
  Gym? _selectedGym;
  bool _isGenerating = false;
  bool _generationCancelled = false;
  int? _retryAttempt;
  late bool _includeWarmupCooldown;
  final List<UserInfo> _partners = [];
  List<String> _equipment = [];
  String? _methodology;
  List<String> _availableGoals = [];
  Set<String> _selectedGoals = {};
  List<String> _availableMuscles = [];
  final Set<String> _selectedMuscles = {};

  // still-sore ask (cycle 025): chips for the primaries of the
  // last completed session inside the freshness window, none
  // selected by default; generating without selecting is the skip
  List<String> _stillSoreCandidates = [];
  final Set<String> _selectedStillSore = {};
  List<String> _availableMethodologies = [];
  String? _type;
  List<AvailableExerciseType> _availableTypes = [];
  bool _advancedExpanded = false;
  List<int>? _recommendedDurationRange;
  late bool _useRecommendedDuration;

  // during calibration only Auto generation is available: every tuning
  // parameter but partners and duration is locked, and a hint banner explains why
  bool _isCalibrating = false;

  // trainer plan mode (cycle 028): no default plan, the
  // user selects one explicitly; archived plans never list
  List<Plan> _plans = [];
  Plan? _selectedPlan;
  String? _selectedPlanDayId;

  // rotating status message state
  Timer? _messageTimer;
  int _currentMessageIndex = 0;
  List<String> _messagePool = [];
  bool _showingRetryMessage = false;
  int _retryCallbackId = 0;
  String? _currentStepMessage; // real SSE step message, overrides pool rotation

  @override
  void initState() {
    super.initState();
    final prefs = context.read<PreferencesService>();
    _useRecommendedDuration = prefs.useRecommendedDuration;
    _duration = prefs.defaultDuration;
    _includeWarmupCooldown = prefs.warmupCooldown;
    final defaultId = prefs.defaultGymId;
    // default to gym mode if user has a default gym set, otherwise bodyweight
    if (defaultId != null && widget.gyms.any((g) => g.id == defaultId)) {
      _equipmentMode = EquipmentMode.gym;
      _selectedGym = widget.gyms.firstWhere((g) => g.id == defaultId);
    } else if (widget.gyms.isNotEmpty) {
      _selectedGym = widget.gyms.first;
    }
    _loadGoals();
    _loadMuscles();
    _loadStillSoreCandidates();
    _loadMethodologies();
    _loadAvailableTypes();
    _loadRecommendedDuration();
    // seed from the shared cache when it is already loaded, so
    // the plan tab does not pop in after the fetch for users
    // who have a plan; the fetch below stays authoritative
    final cachedPlans = context.read<ServiceLocator>().plansNotifier.value;
    if (cachedPlans != null) {
      _plans = cachedPlans.where((plan) => !plan.archived).toList();
    }
    _loadPlans();
    _isCalibrating = context.read<ServiceLocator>().isCalibratingNotifier.value;
    if (_isCalibrating) _applyCalibrationLocks();
    _loadStoredPrompt();
    // currentUser loads at login and only refreshes on profile
    // edits, so it can be stale or still empty when the modal
    // opens: listen for updates and refresh once on open, so a
    // stored prompt that arrives late still enables its check
    _authProvider = context.read<AuthProvider>()..addListener(_onAuthChanged);
    unawaited(_authProvider!.refreshUserData());
    _refreshCalibrationState();
  }

  /// loads the stored default prompt for its toggle. It never
  /// enters the custom prompt field: the backend composes it
  /// into the request part when the check stays on.
  void _loadStoredPrompt() {
    final stored = context
        .read<AuthProvider>()
        .currentUser
        ?.profile
        .prompt
        .trim();
    _storedPrompt = (stored == null || stored.isEmpty) ? null : stored;
  }

  void _onAuthChanged() {
    if (!mounted) return;
    final previous = _storedPrompt;
    _loadStoredPrompt();
    if (_storedPrompt != previous) setState(() {});
  }

  /// locks generation to Auto-only: training mode and every tuning
  /// parameter cleared but partners, duration and gym/equipment
  void _applyCalibrationLocks() {
    _sessionMode = _SessionMode.training;
    _equipmentMode = EquipmentMode.bodyweight;
    _selectedGym = null;
    _equipment = [];
    _methodology = null;
    _type = null;
    _selectedGoals.clear();
    _selectedMuscles.clear();
    _promptController.clear();
    _advancedExpanded = false;
  }

  /// re-checks calibration from fresh progress so the locks never rely on
  /// stale cached state (e.g. modal opened from the activity tab)
  Future<void> _refreshCalibrationState() async {
    final locator = context.read<ServiceLocator>();
    final response = await locator.progressService.getProgress();
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      final muscles = ProgressService.parseMuscleProficiency(
        response.data!.muscleProficiency,
      );
      locator.updateCalibrationFromProgress(muscles);
      final calibrating = locator.isCalibratingNotifier.value;
      if (calibrating != _isCalibrating) {
        setState(() {
          _isCalibrating = calibrating;
          if (calibrating) _applyCalibrationLocks();
        });
      }
    }
  }

  Future<void> _loadPlans() async {
    final planService = context.read<ServiceLocator>().planService;
    try {
      final response = await planService.getPlans();
      if (!mounted) return;
      if (response.isSuccess && response.data != null) {
        setState(() {
          _plans = response.data!.where((plan) => !plan.archived).toList();
          // the cached seed may have let the user enter plan
          // mode before this fetch landed: if no active plan
          // remains, the tab goes away and so does the mode
          if (_plans.isEmpty && _sessionMode == _SessionMode.plan) {
            _sessionMode = _SessionMode.training;
            _selectedPlan = null;
            _selectedPlanDayId = null;
          }
        });
      }
    } catch (_) {
      // a failed fetch leaves the selector empty, like the
      // still-sore ask; custom generation stays available
    }
  }

  void _selectPlan(Plan? plan) {
    setState(() {
      _selectedPlan = plan;
      // propose the next day in sequence; the user can force
      // any other day (Q-002)
      _selectedPlanDayId = plan == null || plan.days.isEmpty
          ? null
          : plan.days.any((day) => day.id == plan.nextDayId)
          ? plan.nextDayId
          : plan.days.first.id;
    });
  }

  Future<void> _loadGoals() async {
    final gymService = context.read<ServiceLocator>().gymService;
    final response = await gymService.getAvailableGoals();
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      setState(() {
        _availableGoals = response.data!;
      });
    }

    // default-select user's current profile goals
    final profile = context.read<AuthProvider>().currentUser?.profile;
    if (profile != null && profile.data.isNotEmpty) {
      try {
        final profileData = profile_models.ProfileData.fromJson(profile.data);
        setState(() {
          _selectedGoals = profileData.goals.toSet();
        });
      } catch (_) {}
    }
  }

  Future<void> _loadMuscles() async {
    final gymService = context.read<ServiceLocator>().gymService;
    final response = await gymService.getAvailableMuscles();
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      setState(() {
        _availableMuscles = response.data!;
      });
    }
  }

  /// derives the still-sore chips from the trainings already in
  /// app: the most recently completed session and its work
  /// primaries. A failed fetch asks nothing, like a stale or
  /// missing last session.
  Future<void> _loadStillSoreCandidates() async {
    final trainingService = context.read<ServiceLocator>().trainingService;
    try {
      final response = await trainingService.getTrainings();
      if (!mounted) return;
      if (response.isSuccess && response.data != null) {
        setState(() {
          _stillSoreCandidates = stillSoreCandidates(
            response.data!,
            DateTime.now(),
          );
        });
      }
    } catch (_) {
      // a failed fetch asks nothing, like a stale last session
    }
  }

  Future<void> _loadMethodologies() async {
    final gymService = context.read<ServiceLocator>().gymService;
    final response = await gymService.getAvailableMethodologies();
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      setState(() {
        _availableMethodologies = response.data!;
      });
    }
  }

  Future<void> _loadAvailableTypes() async {
    // flush the list and reset the Type to auto before the fresh
    // lookup: no stale availability stays visible while the
    // equipment context changes
    setState(() {
      _availableTypes = [];
      _type = null;
    });
    final gymService = context.read<ServiceLocator>().gymService;
    final response = await gymService.getAvailableTypes(_currentEquipment());
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      setState(() {
        _availableTypes = response.data!;
      });
    }
  }

  /// the equipment the availability lookup runs on: the selected
  /// gym's equipment, the custom list, or nothing for bodyweight.
  List<String> _currentEquipment() {
    switch (_equipmentMode) {
      case EquipmentMode.bodyweight:
        return const [];
      case EquipmentMode.gym:
        return _selectedGym?.equipment ?? const [];
      case EquipmentMode.custom:
        return _equipment;
    }
  }

  Future<void> _loadRecommendedDuration() async {
    final progressService = context.read<ServiceLocator>().progressService;
    final response = await progressService.getWeeklyTarget();
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      final mins = response.data!.recommendation.sessionDurationMins;
      if (mins.isNotEmpty) {
        setState(() {
          _recommendedDurationRange = mins;
          if (_useRecommendedDuration) {
            // snap to midpoint of recommended range, rounded to nearest 5 min (slider step)
            final midpoint = (mins[0] + mins[mins.length - 1]) / 2.0;
            _duration = (midpoint / 5).round() * 5;
          }
        });
      }
    }
  }

  @override
  void dispose() {
    _authProvider?.removeListener(_onAuthChanged);
    _messageTimer?.cancel();
    _promptController.dispose();
    super.dispose();
  }

  // -- rotating status messages --

  List<String> _buildMessagePool() {
    final l10n = AppLocalizations.of(context);

    if (_sessionMode == _SessionMode.flow) {
      final messages = <String>[
        l10n.loadingMsgFlow1,
        l10n.loadingMsgFlow2,
        l10n.loadingMsgFlow3,
        l10n.loadingMsgFlow4,
        l10n.loadingMsgFlow5,
      ];
      messages.shuffle(_random);
      return messages;
    }

    final messages = <String>[
      l10n.loadingMsg1,
      l10n.loadingMsg2,
      l10n.loadingMsg3,
      l10n.loadingMsg4,
      l10n.loadingMsg5,
      l10n.loadingMsg6,
      l10n.loadingMsg7,
      l10n.loadingMsg8,
      l10n.loadingMsg9,
      l10n.loadingMsg10,
      l10n.loadingMsg11,
      l10n.loadingMsg12,
      l10n.loadingMsg13,
      l10n.loadingMsg14,
      l10n.loadingMsg15,
      l10n.loadingMsg16,
      l10n.loadingMsg18,
      l10n.loadingMsg19,
      l10n.loadingMsg20,
    ];

    // contextual messages based on profile/modal state
    try {
      final profile = context.read<AuthProvider>().currentUser?.profile;
      if (profile != null && profile.data.isNotEmpty) {
        final profileData = profile_models.ProfileData.fromJson(profile.data);
        for (final goal in profileData.goals) {
          messages.add(
            l10n.loadingMsgGoal(KnowledgeLabels.goalLabel(goal, l10n)),
          );
        }
        if (profileData.injuries.isNotEmpty) {
          messages.add(l10n.loadingMsgInjuries);
        }
        if (profileData.conditions.isNotEmpty) {
          messages.add(l10n.loadingMsgConditions);
        }
        if (profileData.preferences?.exercises?.isNotEmpty == true) {
          messages.add(l10n.loadingMsgFavorites);
        }
      }
    } catch (_) {}

    if (_methodology != null) {
      messages.add(
        l10n.loadingMsgMethodology(
          KnowledgeLabels.methodologyLabel(_methodology!, l10n),
        ),
      );
    }
    if (_type != null) {
      messages.add(
        l10n.loadingMsgType(KnowledgeLabels.typeLabel(_type!, l10n)),
      );
    }
    if (_partners.isNotEmpty) messages.add(l10n.loadingMsgPartners);
    if (_equipmentMode == EquipmentMode.gym && _selectedGym != null) {
      messages.add(l10n.loadingMsgGym(_selectedGym!.name));
    }

    final trainings = context.read<ServiceLocator>().trainingsNotifier.value;
    if (trainings != null && trainings.isNotEmpty) {
      messages.add(l10n.loadingMsgHistory);
    }

    messages.shuffle(_random);
    return messages;
  }

  void _scheduleNextMessage() {
    _messageTimer?.cancel();
    final delay = 2000 + _random.nextInt(2001); // 2000-4000ms
    _messageTimer = Timer(Duration(milliseconds: delay), () {
      if (!mounted || !_isGenerating) return;
      setState(() {
        _currentMessageIndex = (_currentMessageIndex + 1) % _messagePool.length;
      });
      _scheduleNextMessage();
    });
  }

  void _startMessageRotation() {
    _currentMessageIndex = 0;
    _messagePool = _buildMessagePool();
    _scheduleNextMessage();
  }

  void _stopMessageRotation() {
    _messageTimer?.cancel();
    _messageTimer = null;
  }

  String _getRetryMessage(AppLocalizations l10n) {
    final retryMessages = [
      l10n.loadingRetryMsg1,
      l10n.loadingRetryMsg2,
      l10n.loadingRetryMsg3,
      l10n.loadingRetryMsg4,
      l10n.loadingRetryMsg5,
      l10n.loadingRetryMsg6,
    ];
    return retryMessages[(_retryAttempt ?? 0) % retryMessages.length];
  }

  /// maps SSE step constants to localized UI messages
  String? _stepMessage(String step) {
    final l10n = AppLocalizations.of(context);
    return switch (step) {
      'ANALYZE_RECOVERY' => l10n.generationStepAnalyzeRecovery,
      'REVIEW_HISTORY' => l10n.generationStepReviewHistory,
      'CHECK_CONSTRAINTS' => l10n.generationStepCheckConstraints,
      'PICK_TYPE' => l10n.generationStepPickType,
      'PICK_STRATEGY' => l10n.generationStepPickStrategy,
      'TARGET_MUSCLES' => l10n.generationStepTargetMuscles,
      'SELECT_EXERCISES' => l10n.generationStepSelectExercises,
      'PROGRAM_LOAD' => l10n.generationStepProgramLoad,
      'WRITE_COPY' => l10n.generationStepWriteCopy,
      'STRUCTURE' => l10n.generationStepStructure,
      'DERIVE_PARAMS' => l10n.generationStepDeriveParams,
      _ => null,
    };
  }

  /// renders a finalization rejection in the user's language:
  /// the criterion that blocked, the node the generation
  /// restarts from, and the attempt about to run
  String _noticeMessage(FinalizationNotice notice) {
    final l10n = AppLocalizations.of(context);
    final reason = switch (notice.criterion) {
      'conflict_mitigation' => l10n.finalizationReasonConflict,
      'explicit_adherence' => l10n.finalizationReasonAdherence,
      'copy_truth' => l10n.finalizationReasonCopyTruth,
      'session_coherence' => l10n.finalizationReasonCoherence,
      _ => l10n.finalizationReasonGate,
    };
    final node = switch (notice.restartStep) {
      'DERIVE_PARAMS' => l10n.generationNodeDeriveParams,
      'ANALYZE_RECOVERY' => l10n.generationNodeAnalyzeRecovery,
      'REVIEW_HISTORY' => l10n.generationNodeReviewHistory,
      'CHECK_CONSTRAINTS' => l10n.generationNodeCheckConstraints,
      'PICK_TYPE' => l10n.generationNodePickType,
      'PICK_STRATEGY' => l10n.generationNodePickStrategy,
      'TARGET_MUSCLES' => l10n.generationNodeTargetMuscles,
      'SELECT_EXERCISES' => l10n.generationNodeSelectExercises,
      'PROGRAM_LOAD' => l10n.generationNodeProgramLoad,
      'WRITE_COPY' => l10n.generationNodeWriteCopy,
      _ => notice.restartStep,
    };
    return l10n.finalizationRetryMessage(reason, node, notice.nextAttempt);
  }

  // -- end rotating status messages --

  Future<void> _addPartner() async {
    final l10n = AppLocalizations.of(context);
    final user = await showUserSelectDialog(
      context: context,
      title: l10n.addPartner,
    );
    if (user != null && !_partners.any((p) => p.id == user.id)) {
      setState(() {
        _partners.add(user);
      });
    }
  }

  void _removePartner(UserInfo partner) {
    setState(() {
      _partners.remove(partner);
    });
  }

  Widget _buildEquipmentSection() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.equipment,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        // ternary equipment mode selector: compact chips on narrow
        // screens, segmented button when there is enough width
        LayoutBuilder(
          builder: (context, constraints) {
            if (constraints.maxWidth < 400) {
              return Wrap(
                spacing: VigorSpacing.sm,
                runSpacing: VigorSpacing.sm,
                children: [
                  _equipmentModeChip(
                    mode: EquipmentMode.bodyweight,
                    icon: Icons.accessibility_new,
                    label: l10n.bodyweight,
                  ),
                  _equipmentModeChip(
                    mode: EquipmentMode.gym,
                    icon: Icons.fitness_center,
                    label: l10n.gym,
                  ),
                  _equipmentModeChip(
                    mode: EquipmentMode.custom,
                    icon: Icons.build,
                    label: l10n.custom,
                  ),
                ],
              );
            }
            return SizedBox(
              width: double.infinity,
              child: ExpressiveButtonGroup<EquipmentMode>(
                items: [
                  ExpressiveButtonGroupItem(
                    value: EquipmentMode.bodyweight,
                    label: Text(
                      l10n.bodyweight,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    icon: Icons.accessibility_new,
                  ),
                  ExpressiveButtonGroupItem(
                    value: EquipmentMode.gym,
                    label: Text(
                      l10n.gym,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    icon: Icons.fitness_center,
                  ),
                  ExpressiveButtonGroupItem(
                    value: EquipmentMode.custom,
                    label: Text(
                      l10n.custom,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    icon: Icons.build,
                  ),
                ],
                selected: _equipmentMode,
                onSelected: (mode) {
                  setState(() {
                    _equipmentMode = mode;
                  });
                  _loadAvailableTypes();
                },
              ),
            );
          },
        ),
        const SizedBox(height: VigorSpacing.sm),
        // mode-specific content
        _buildEquipmentModeContent(),
      ],
    );
  }

  ChoiceChip _equipmentModeChip({
    required EquipmentMode mode,
    required IconData icon,
    required String label,
  }) {
    final isSelected = _equipmentMode == mode;
    return ChoiceChip(
      avatar: Icon(
        icon,
        size: 16,
        color: isSelected ? Colors.white : VigorColors.textPrimary(context),
      ),
      label: Text(
        label,
        style: VigorTypography.caption.copyWith(
          color: isSelected ? Colors.white : VigorColors.textPrimary(context),
        ),
      ),
      selected: isSelected,
      selectedColor: VigorColors.indigo,
      onSelected: (_) {
        setState(() {
          _equipmentMode = mode;
        });
        _loadAvailableTypes();
      },
      showCheckmark: false,
    );
  }

  Widget _buildEquipmentModeContent() {
    switch (_equipmentMode) {
      case EquipmentMode.bodyweight:
        return const SizedBox.shrink();
      case EquipmentMode.gym:
        return _buildGymSelector();
      case EquipmentMode.custom:
        return _buildCustomEquipmentInput();
    }
  }

  Widget _buildGymSelector() {
    final l10n = AppLocalizations.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    if (widget.gyms.isEmpty) {
      return Text(
        l10n.noGymsDefinedCreateOne,
        style: VigorTypography.caption.copyWith(
          color: VigorColors.textSecondary(context),
          fontStyle: FontStyle.italic,
        ),
      );
    }
    return Container(
      decoration: PlatformHelper.useLiquidGlass
          ? LiquidGlassTheme.glassDecoration(
              borderRadius: 12,
              isDark: isDark,
              border: Border.all(
                color: isDark
                    ? Colors.white.withValues(alpha: 0.2)
                    : Colors.black.withValues(alpha: 0.1),
                width: 1.5,
              ),
            )
          : BoxDecoration(
              border: Border.all(color: VigorColors.border(context)),
              borderRadius: VigorRadius.radiusMd,
            ),
      child: DropdownButtonHideUnderline(
        child: DropdownButton<Gym>(
          value: _selectedGym,
          isExpanded: true,
          hint: Text(
            l10n.selectAGym,
            style: VigorTypography.body.copyWith(
              color: VigorColors.textMuted(context),
            ),
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: VigorSpacing.md,
            vertical: VigorSpacing.xs,
          ),
          borderRadius: VigorRadius.radiusMd,
          items: widget.gyms.map((gym) {
            return DropdownMenuItem<Gym>(
              value: gym,
              child: Text(gym.name, style: VigorTypography.body),
            );
          }).toList(),
          onChanged: (Gym? value) {
            setState(() {
              _selectedGym = value;
            });
            _loadAvailableTypes();
            // persist the selected gym as default
            if (value != null) {
              context.read<PreferencesService>().setDefaultGymId(value.id);
            }
          },
        ),
      ),
    );
  }

  Widget _buildCustomEquipmentInput() {
    return EquipmentSelector(
      selected: _equipment,
      onChanged: (updated) {
        setState(() => _equipment = updated);
        _loadAvailableTypes();
      },
    );
  }

  Widget _buildMethodologyTile(
    String methodology,
    bool isSelected,
    AppLocalizations l10n,
  ) {
    final isAuto = methodology == 'auto';
    return GestureDetector(
      onTap: () {
        setState(() {
          if (isAuto) {
            _methodology = null;
          } else {
            _methodology = isSelected ? null : methodology;
          }
        });
      },
      child: Container(
        padding: const EdgeInsets.all(VigorSpacing.sm),
        decoration: BoxDecoration(
          color: isSelected ? VigorColors.indigo.withValues(alpha: 0.1) : null,
          border: Border.all(
            color: isSelected
                ? VigorColors.indigo
                : VigorColors.border(context),
          ),
          borderRadius: VigorRadius.radiusMd,
        ),
        child: Row(
          children: [
            Icon(
              isSelected ? Icons.check_circle : Icons.circle_outlined,
              color: isSelected
                  ? VigorColors.indigo
                  : VigorColors.textMuted(context),
              size: 20,
            ),
            const SizedBox(width: VigorSpacing.sm),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    KnowledgeLabels.methodologyLabel(methodology, l10n),
                    style: VigorTypography.body.copyWith(
                      fontWeight: isSelected
                          ? FontWeight.w600
                          : FontWeight.normal,
                      color: VigorColors.textPrimary(context),
                    ),
                  ),
                  if (KnowledgeLabels.methodologyDescription(
                    methodology,
                    l10n,
                  ).isNotEmpty) ...[
                    const SizedBox(height: 2),
                    Text(
                      KnowledgeLabels.methodologyDescription(methodology, l10n),
                      style: VigorTypography.caption.copyWith(
                        color: VigorColors.textSecondary(context),
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildMethodologySection() {
    final l10n = AppLocalizations.of(context);
    if (_availableMethodologies.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.methodologyOptional,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        // auto tile
        _buildMethodologyTile('auto', _methodology == null, l10n),
        const SizedBox(height: VigorSpacing.xs),
        ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 250),
          child: ListView.separated(
            shrinkWrap: true,
            itemCount: _availableMethodologies.length,
            separatorBuilder: (_, _) => const SizedBox(height: VigorSpacing.xs),
            itemBuilder: (context, index) {
              final methodology = _availableMethodologies[index];
              final isSelected = _methodology == methodology;
              return _buildMethodologyTile(methodology, isSelected, l10n);
            },
          ),
        ),
      ],
    );
  }

  Widget _buildTypeSection() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.trainingTypeOptional,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        Wrap(
          spacing: VigorSpacing.sm,
          runSpacing: VigorSpacing.sm,
          children: [
            _typeChip('auto', _type == null, true, l10n),
            // every Type stays visible: the ones the current
            // equipment cannot serve are disabled, not hidden
            for (final type in KnowledgeLabels.trainingTypes)
              _typeChip(
                type,
                _type == type,
                _availableTypes.any((t) => t.id == type),
                l10n,
              ),
          ],
        ),
      ],
    );
  }

  ChoiceChip _typeChip(
    String type,
    bool isSelected,
    bool isEnabled,
    AppLocalizations l10n,
  ) {
    return ChoiceChip(
      label: Text(
        KnowledgeLabels.typeLabel(type, l10n),
        style: VigorTypography.caption.copyWith(
          color: isSelected ? Colors.white : VigorColors.textPrimary(context),
        ),
      ),
      selected: isSelected,
      selectedColor: VigorColors.indigo,
      onSelected: isEnabled
          ? (_) => setState(() {
              _type = (type == 'auto' || isSelected) ? null : type;
            })
          : null,
      showCheckmark: false,
    );
  }

  Widget _buildGoalTile(String goal, bool isSelected, AppLocalizations l10n) {
    return GestureDetector(
      onTap: () {
        setState(() {
          if (isSelected) {
            _selectedGoals.remove(goal);
          } else if (_selectedGoals.length < 2) {
            _selectedGoals.add(goal);
          }
        });
      },
      child: Container(
        padding: const EdgeInsets.all(VigorSpacing.sm),
        decoration: BoxDecoration(
          color: isSelected ? VigorColors.indigo.withValues(alpha: 0.1) : null,
          border: Border.all(
            color: isSelected
                ? VigorColors.indigo
                : VigorColors.border(context),
          ),
          borderRadius: VigorRadius.radiusMd,
        ),
        child: Row(
          children: [
            Icon(
              isSelected ? Icons.check_circle : Icons.circle_outlined,
              color: isSelected
                  ? VigorColors.indigo
                  : VigorColors.textMuted(context),
              size: 20,
            ),
            const SizedBox(width: VigorSpacing.sm),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    KnowledgeLabels.goalLabel(goal, l10n),
                    style: VigorTypography.body.copyWith(
                      fontWeight: isSelected
                          ? FontWeight.w600
                          : FontWeight.normal,
                      color: VigorColors.textPrimary(context),
                    ),
                  ),
                  if (KnowledgeLabels.goalDescription(
                    goal,
                    l10n,
                  ).isNotEmpty) ...[
                    const SizedBox(height: 2),
                    Text(
                      KnowledgeLabels.goalDescription(goal, l10n),
                      style: VigorTypography.caption.copyWith(
                        color: VigorColors.textSecondary(context),
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildGoalsSection() {
    final l10n = AppLocalizations.of(context);
    if (_availableGoals.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            Text(
              l10n.goalsOptional,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
            Text(
              '${_selectedGoals.length}/2',
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 250),
          child: ListView.separated(
            shrinkWrap: true,
            itemCount: _availableGoals.length,
            separatorBuilder: (_, _) => const SizedBox(height: VigorSpacing.xs),
            itemBuilder: (context, index) {
              final goal = _availableGoals[index];
              final isSelected = _selectedGoals.contains(goal);
              return _buildGoalTile(goal, isSelected, l10n);
            },
          ),
        ),
      ],
    );
  }

  Widget _buildMusclesSection() {
    final l10n = AppLocalizations.of(context);
    if (_availableMuscles.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.musclesOptional,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            // "auto" chip for unset (no muscle filter)
            FilterChip(
              label: Text(
                l10n.musclesAuto,
                style: VigorTypography.caption.copyWith(
                  color: _selectedMuscles.isEmpty
                      ? Colors.white
                      : VigorColors.textPrimary(context),
                ),
              ),
              selected: _selectedMuscles.isEmpty,
              selectedColor: VigorColors.indigo,
              checkmarkColor: Colors.white,
              onSelected: (selected) {
                if (selected) setState(() => _selectedMuscles.clear());
              },
            ),
            ..._availableMuscles.map((muscle) {
              final isSelected = _selectedMuscles.contains(muscle);
              return FilterChip(
                label: Text(
                  KnowledgeLabels.muscleLabel(muscle, l10n),
                  style: VigorTypography.caption.copyWith(
                    color: isSelected
                        ? Colors.white
                        : VigorColors.textPrimary(context),
                  ),
                ),
                selected: isSelected,
                selectedColor: VigorColors.indigo,
                checkmarkColor: Colors.white,
                onSelected: (selected) {
                  setState(() {
                    if (selected) {
                      _selectedMuscles.add(muscle);
                    } else {
                      _selectedMuscles.remove(muscle);
                    }
                  });
                },
              );
            }),
          ],
        ),
      ],
    );
  }

  /// still-sore chips for the last session's primaries: visible
  /// only inside the freshness window, default none selected, so
  /// generating straight away skips the ask in the same tap
  Widget _buildStillSoreSection() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.stillSoreTitle,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: _stillSoreCandidates.map((muscle) {
            final isSelected = _selectedStillSore.contains(muscle);
            return FilterChip(
              key: ValueKey('still-sore-$muscle'),
              label: Text(
                KnowledgeLabels.muscleLabel(muscle, l10n),
                style: VigorTypography.caption.copyWith(
                  color: isSelected
                      ? Colors.white
                      : VigorColors.textPrimary(context),
                ),
              ),
              selected: isSelected,
              selectedColor: VigorColors.persimmon,
              checkmarkColor: Colors.white,
              onSelected: (selected) {
                setState(() {
                  if (selected) {
                    _selectedStillSore.add(muscle);
                  } else {
                    _selectedStillSore.remove(muscle);
                  }
                });
              },
            );
          }).toList(),
        ),
      ],
    );
  }

  Widget _buildAdvancedHeader() {
    final l10n = AppLocalizations.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    return GestureDetector(
      onTap: () => setState(() => _advancedExpanded = !_advancedExpanded),
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: VigorSpacing.md,
          vertical: VigorSpacing.sm,
        ),
        decoration: BoxDecoration(
          border: Border(
            top: BorderSide(
              color: isDark
                  ? Colors.white.withValues(alpha: 0.1)
                  : Colors.black.withValues(alpha: 0.08),
              width: 1,
            ),
          ),
        ),
        child: Row(
          children: [
            Icon(
              Icons.tune,
              size: 18,
              color: VigorColors.textSecondary(context),
            ),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.advancedSettings,
              style: VigorTypography.label.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
            const Spacer(),
            AnimatedRotation(
              turns: _advancedExpanded ? 0.5 : 0,
              duration: VigorAnimation.fast,
              child: Icon(
                Icons.keyboard_arrow_down,
                size: 20,
                color: VigorColors.textSecondary(context),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAdvancedContent() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Custom prompt
        AdaptiveTextField(
          controller: _promptController,
          labelText: l10n.customPromptOptional,
          placeholder: l10n.focusOnUpperBody,
          maxLines: 2,
          minLines: 1,
          maxLength: 1000,
        ),
        const SizedBox(height: VigorSpacing.md),

        // Gym prompt toggle: shown with a selected gym carrying a
        // prompt, in training mode, never during calibration
        if (_gymPromptVisible) ...[
          _buildGymPromptToggle(),
          const SizedBox(height: VigorSpacing.md),
        ],

        // Profile prompt toggle: right under the gym prompt
        // toggle (or before warmup when there is none), always
        // shown in training mode outside calibration; without a
        // stored prompt it stays visible but disabled, with the
        // reason under it, instead of silently disappearing
        if (_defaultPromptVisible) ...[
          _buildDefaultPromptToggle(),
          const SizedBox(height: VigorSpacing.md),
        ],

        // Warmup/cooldown toggle: never during calibration,
        // where the send path discards it — a visible control
        // must not silently lie (cycle 041).
        if (!_isCalibrating && _sessionMode == _SessionMode.training) ...[
          _buildWarmupToggle(),
          const SizedBox(height: VigorSpacing.md),
        ],

        // Muscles selection
        _buildMusclesSection(),
        if (_availableMuscles.isNotEmpty)
          const SizedBox(height: VigorSpacing.md),

        if (_sessionMode == _SessionMode.training) ...[
          // Methodology selection
          _buildMethodologySection(),
          if (_availableMethodologies.isNotEmpty)
            const SizedBox(height: VigorSpacing.md),

          // Training type selection
          _buildTypeSection(),
          const SizedBox(height: VigorSpacing.md),

          // Goals selection
          _buildGoalsSection(),
        ],
      ],
    );
  }

  bool get _defaultPromptVisible =>
      !_isCalibrating && _sessionMode == _SessionMode.training;

  bool get _hasStoredPrompt => _storedPrompt?.isNotEmpty ?? false;

  Widget _buildDefaultPromptToggle() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                l10n.useDefaultPrompt,
                style: VigorTypography.body.copyWith(
                  color: _hasStoredPrompt
                      ? VigorColors.textPrimary(context)
                      : VigorColors.textSecondary(context),
                ),
              ),
            ),
            AdaptiveSwitch(
              value: _hasStoredPrompt && _useDefaultPrompt,
              onChanged: _hasStoredPrompt
                  ? (value) => setState(() => _useDefaultPrompt = value)
                  : null,
            ),
          ],
        ),
        Text(
          _hasStoredPrompt ? _storedPrompt! : l10n.noProfilePromptSet,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
      ],
    );
  }

  bool get _gymPromptVisible =>
      !_isCalibrating &&
      _sessionMode == _SessionMode.training &&
      _equipmentMode == EquipmentMode.gym &&
      (_selectedGym?.prompt.trim().isNotEmpty ?? false);

  Widget _buildGymPromptToggle() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(l10n.useGymPrompt, style: VigorTypography.body),
            ),
            AdaptiveSwitch(
              value: _useGymPrompt,
              onChanged: (value) => setState(() => _useGymPrompt = value),
            ),
          ],
        ),
        Text(
          _selectedGym!.prompt.trim(),
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
      ],
    );
  }

  Widget _buildWarmupToggle() {
    final l10n = AppLocalizations.of(context);
    // Same plain row as the prompt toggles: no border box, no
    // extra margin around the check.
    return Row(
      children: [
        Expanded(
          child: Text(
            l10n.includeWarmupCooldown,
            style: VigorTypography.body,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
        AdaptiveSwitch(
          value: _includeWarmupCooldown,
          // The choice persists to the same preference Settings
          // owns (cycle 041): warmup/cooldown is a standing
          // binary preference, so switching it off once sticks
          // instead of reverting at the next modal open.
          onChanged: (value) {
            setState(() => _includeWarmupCooldown = value);
            context.read<PreferencesService>().setWarmupCooldown(value);
          },
        ),
      ],
    );
  }

  /// hint banner shown at the top of the modal while calibrating
  Widget _buildCalibrationHint(AppLocalizations l10n) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: VigorSpacing.md,
        vertical: VigorSpacing.sm,
      ),
      decoration: BoxDecoration(
        color: VigorColors.indigo.withValues(alpha: 0.12),
        borderRadius: VigorRadius.radiusMd,
        border: Border.all(color: VigorColors.indigo.withValues(alpha: 0.4)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(Icons.info_outline, size: 18, color: VigorColors.indigo),
          const SizedBox(width: VigorSpacing.sm),
          Expanded(
            child: Text(
              l10n.calibrationAutoOnlyHint,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textPrimary(context),
              ),
            ),
          ),
        ],
      ),
    );
  }

  /// greys out and disables a section locked during calibration
  Widget _buildLockedSection({required Widget child}) {
    if (!_isCalibrating) return child;
    return IgnorePointer(
      ignoring: true,
      child: Opacity(opacity: 0.45, child: child),
    );
  }

  Widget _buildPartnersSection() {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Text(
              l10n.trainingPartnersOptional,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
            const Spacer(),
            AdaptiveButton(
              onPressed: _addPartner,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.person_add, size: 16),
                  const SizedBox(width: VigorSpacing.xs),
                  Text(l10n.add),
                ],
              ),
            ),
          ],
        ),
        if (_partners.isNotEmpty) ...[
          const SizedBox(height: VigorSpacing.sm),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: _partners.map((partner) {
              return Chip(
                label: Text(
                  partner.displayName,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textPrimary(context),
                  ),
                ),
                deleteIcon: Icon(
                  Icons.close,
                  size: 16,
                  color: VigorColors.textSecondary(context),
                ),
                onDeleted: () => _removePartner(partner),
                backgroundColor: VigorColors.indigo.withValues(alpha: 0.1),
              );
            }).toList(),
          ),
        ],
      ],
    );
  }

  Future<void> _generateTraining() async {
    if (!_formKey.currentState!.validate()) {
      return;
    }

    // last-resort guard: the UI locks every non-Auto option during
    // calibration, but never trust the client alone (the backend rejects too)
    if (_isCalibrating) {
      _sessionMode = _SessionMode.training;
    }

    setState(() {
      _isGenerating = true;
      _generationCancelled = false;
      _retryAttempt = null;
      _showingRetryMessage = false;
      _currentStepMessage = null;
    });
    _startMessageRotation();

    switch (_sessionMode) {
      case _SessionMode.flow:
        await _generateFlow();
      case _SessionMode.training:
        await _generateTrainingSession();
      case _SessionMode.plan:
        await _generatePlanSession();
    }
  }

  /// Cancels the in-flight training generation: the service drops the
  /// SSE connection (the backend abandons the request) and the modal
  /// returns to the form without an error notification.
  void _cancelGeneration() {
    context.read<ServiceLocator>().trainingService.cancelGeneration();
    _stopMessageRotation();
    setState(() {
      _generationCancelled = true;
      _isGenerating = false;
      _retryAttempt = null;
      _showingRetryMessage = false;
      _currentStepMessage = null;
    });
  }

  Future<void> _generateFlow() async {
    final flowService = context.read<ServiceLocator>().flowService;
    final prompt = _promptController.text.trim();

    final response = await flowService.generateFlow(
      duration: _duration,
      muscles: _selectedMuscles.isEmpty ? null : _selectedMuscles.toList(),
      prompt: prompt.isEmpty ? null : prompt,
      onRetry: (attempt) {
        if (!mounted) return;
        setState(() {
          _retryAttempt = attempt;
          _showingRetryMessage = true;
        });
        _stopMessageRotation();
        final callbackId = ++_retryCallbackId;
        Timer(const Duration(seconds: 4), () {
          if (!mounted || !_isGenerating || callbackId != _retryCallbackId) {
            return;
          }
          setState(() => _showingRetryMessage = false);
          _startMessageRotation();
        });
      },
    );

    _stopMessageRotation();

    if (mounted) {
      setState(() => _isGenerating = false);
      if (response.isSuccess) {
        Navigator.of(context).pop();
        AdaptiveNotification.show(
          context: context,
          message: AppLocalizations.of(context).trainingGeneratedSuccessfully,
        );
        widget.onFlowSuccess?.call(response.data!);
      } else {
        AdaptiveNotification.showError(
          context: context,
          message: AppLocalizations.of(context).failedToGenerateTraining,
          rawError: response.error,
        );
      }
    }
  }

  void Function(String step, FinalizationNotice? notice) _stepHandler() =>
      (step, notice) {
        if (!mounted || !_isGenerating) return;
        // a finalization rejection says why the generation went
        // back and from which node it restarts; the restart
        // node's own step message replaces it when it completes
        final msg = notice != null
            ? _noticeMessage(notice)
            : _stepMessage(step);
        if (msg != null) {
          _stopMessageRotation();
          setState(() {
            _showingRetryMessage = false;
            _currentStepMessage = msg;
          });
        }
      };

  void Function(int attempt) _retryHandler() => (attempt) {
    if (!mounted) return;
    setState(() {
      _retryAttempt = attempt;
      _showingRetryMessage = true;
      _currentStepMessage = null;
    });
    _stopMessageRotation();
    final callbackId = ++_retryCallbackId;
    Timer(const Duration(seconds: 4), () {
      if (!mounted || !_isGenerating || callbackId != _retryCallbackId) return;
      setState(() => _showingRetryMessage = false);
      _startMessageRotation();
    });
  };

  /// Fixed-plan generation: time, type, methodology and
  /// prompts are blocked by the plan itself. Gym is session
  /// context for the training only, never a plan property.
  Future<void> _generatePlanSession() async {
    final plan = _selectedPlan;
    if (plan == null) {
      _stopMessageRotation();
      if (mounted) setState(() => _isGenerating = false);
      return;
    }
    final planService = context.read<ServiceLocator>().planService;
    final response = await planService.generatePlan(
      planId: plan.id,
      dayId: _selectedPlanDayId,
      gymId: _selectedGym?.id,
    );
    _stopMessageRotation();
    if (!mounted) return;
    setState(() => _isGenerating = false);
    final l10n = AppLocalizations.of(context);
    if (!response.isSuccess || response.data == null) {
      AdaptiveNotification.showError(
        context: context,
        message: l10n.failedToGenerateTraining,
        rawError: response.error,
      );
      return;
    }
    final training = response.data!.training;
    if (training != null) {
      Navigator.of(context).pop();
      AdaptiveNotification.show(
        context: context,
        message: l10n.trainingGeneratedSuccessfully,
      );
      widget.onSuccess?.call(training);
      return;
    }
    final postpone = response.data!.postpone;
    if (postpone != null) {
      // very low readiness: the plan day stays queued, the
      // user picks custom generation or mobility instead
      final choice = await AdaptiveAlertDialog.show<_SessionMode>(
        context: context,
        title: l10n.planPostponeTitle,
        content: l10n.planPostponeMessage(postpone.readinessScore),
        actions: [
          AdaptiveDialogAction(
            label: l10n.cancel,
            onPressed: () => Navigator.of(context).pop(),
          ),
          AdaptiveDialogAction(
            label: l10n.planPostponeMobility,
            onPressed: () => Navigator.of(context).pop(_SessionMode.flow),
          ),
          AdaptiveDialogAction(
            label: l10n.planPostponeCustom,
            isDefault: true,
            onPressed: () => Navigator.of(context).pop(_SessionMode.training),
          ),
        ],
      );
      if (!mounted || choice == null) return;
      setState(() {
        _sessionMode = choice;
        if (_sessionMode == _SessionMode.flow && _duration > 30) {
          _duration = 30;
        }
      });
    }
  }

  Widget _buildPlanSection() {
    final l10n = AppLocalizations.of(context);
    if (_plans.isEmpty) {
      return Text(
        l10n.planNoPlansAvailable,
        style: VigorTypography.caption.copyWith(
          color: VigorColors.textSecondary(context),
          fontStyle: FontStyle.italic,
        ),
      );
    }
    final plan = _selectedPlan;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          l10n.planSelectPlan,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        DropdownButtonFormField<Plan>(
          key: const ValueKey('plan-generation-dropdown'),
          initialValue: plan,
          decoration: const InputDecoration(
            border: OutlineInputBorder(),
            isDense: true,
          ),
          hint: Text(l10n.planSelectPlan),
          items: _plans
              .map(
                (item) =>
                    DropdownMenuItem<Plan>(value: item, child: Text(item.name)),
              )
              .toList(),
          onChanged: _selectPlan,
        ),
        if (plan != null) ...[
          const SizedBox(height: VigorSpacing.md),
          Text(
            l10n.planSelectDay,
            style: VigorTypography.caption.copyWith(
              color: VigorColors.textSecondary(context),
            ),
          ),
          const SizedBox(height: VigorSpacing.sm),
          Wrap(
            spacing: VigorSpacing.sm,
            runSpacing: VigorSpacing.sm,
            children: [
              for (var index = 0; index < plan.days.length; index++)
                ChoiceChip(
                  key: ValueKey('plan-day-chip-${plan.days[index].id}'),
                  label: Text(
                    plan.days[index].label.isNotEmpty
                        ? plan.days[index].label
                        : '${l10n.planSelectDay} ${index + 1}',
                  ),
                  selected: _selectedPlanDayId == plan.days[index].id,
                  onSelected: (_) =>
                      setState(() => _selectedPlanDayId = plan.days[index].id),
                ),
            ],
          ),
          if (plan.days.any((day) => day.id == plan.nextDayId)) ...[
            const SizedBox(height: VigorSpacing.sm),
            Text(
              l10n.planProposedDay(
                plan.days.firstWhere((day) => day.id == plan.nextDayId).label,
              ),
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
          ],
        ],
      ],
    );
  }

  Future<void> _generateTrainingSession() async {
    final trainingService = context.read<ServiceLocator>().trainingService;

    final prompt = _promptController.text.trim();

    // determine gym and equipment based on selected mode
    String gymId = '';
    List<String>? equipment;
    switch (_equipmentMode) {
      case EquipmentMode.bodyweight:
        // empty gym and equipment = bodyweight only
        break;
      case EquipmentMode.gym:
        gymId = _selectedGym?.id ?? '';
        break;
      case EquipmentMode.custom:
        equipment = _equipment.isEmpty ? null : _equipment;
        break;
    }

    final response = await trainingService.generateTraining(
      duration: _duration,
      gym: gymId,
      // prompt, methodology, goals and muscles are locked during calibration:
      // send nothing so the backend default applies instead of tripping the
      // calibration gate (the modal preselects the user's profile goals)
      prompt: _isCalibrating ? null : (prompt.isEmpty ? null : prompt),
      equipment: equipment,
      partners: _partners.isEmpty ? null : _partners.map((p) => p.id).toList(),
      // warmup/cooldown tuning is locked during calibration: send nothing so
      // the backend default applies instead of tripping the calibration gate
      skipWarmupCooldown: _isCalibrating
          ? null
          : (!_includeWarmupCooldown ? true : null),
      // the gym prompt is suppressed server-side in calibration;
      // the toggle only opts out of a visible gym prompt
      disableGymPrompt: _gymPromptVisible && !_useGymPrompt,
      // the sticky prompt is suppressed server-side in
      // calibration; the toggle only opts out of a visible one
      disableDefaultPrompt:
          _hasStoredPrompt && !_useDefaultPrompt && !_isCalibrating,
      methodology: _isCalibrating ? null : _methodology,
      goals: _isCalibrating
          ? null
          : (_selectedGoals.isEmpty ? null : _selectedGoals.toList()),
      muscles: _isCalibrating
          ? null
          : (_selectedMuscles.isEmpty ? null : _selectedMuscles.toList()),
      // still-sore rides even during calibration (feedback, not a
      // tuning parameter); nothing selected sends nothing
      stillSoreMuscles: _selectedStillSore.isEmpty
          ? null
          : muscleGroups.where(_selectedStillSore.contains).toList(),
      type: _isCalibrating ? null : _type,
      onStep: _stepHandler(),
      onRetry: _retryHandler(),
      // the stream dropped and the backend declares the
      // generation still in progress: say so in plain words
      // while the poll keeps waiting for the training to land
      onStillGenerating: () {
        if (!mounted || !_isGenerating) return;
        _stopMessageRotation();
        setState(() {
          _showingRetryMessage = false;
          _currentStepMessage = AppLocalizations.of(context).stillGenerating;
        });
      },
    );

    _stopMessageRotation();

    if (mounted) {
      // a user cancel already reset the view: no notification, no pop
      if (_generationCancelled) return;
      setState(() {
        _isGenerating = false;
      });

      if (response.isSuccess) {
        Navigator.of(context).pop();
        AdaptiveNotification.show(
          context: context,
          message: AppLocalizations.of(context).trainingGeneratedSuccessfully,
        );
        widget.onSuccess?.call(response.data!);
      } else if (response.statusCode ==
          TrainingService.generationInProgressStatusCode) {
        // a generation is already running for this user (409): say so
        // in plain words instead of the generic failure message
        AdaptiveNotification.showError(
          context: context,
          message: AppLocalizations.of(context).generationAlreadyInProgress,
          rawError: response.error,
        );
      } else {
        AdaptiveNotification.showError(
          context: context,
          message: AppLocalizations.of(context).failedToGenerateTraining,
          rawError: response.error,
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    return PopScope(
      canPop: !_isGenerating,
      child: Dialog(
        backgroundColor: Colors.transparent,
        insetPadding: const EdgeInsets.symmetric(
          horizontal: VigorSpacing.xl,
          vertical: VigorSpacing.xl,
        ),
        child: Container(
          constraints: const BoxConstraints(maxWidth: 500),
          decoration: PlatformHelper.useLiquidGlass
              ? LiquidGlassTheme.glassDecoration(
                  borderRadius: 20,
                  isDark: isDark,
                  border: Border.all(
                    color: isDark
                        ? Colors.white.withValues(alpha: 0.2)
                        : Colors.black.withValues(alpha: 0.1),
                    width: 1.5,
                  ),
                )
              : BoxDecoration(
                  color: isDark
                      ? VigorColors.darkSurface
                      : VigorColors.lightSurface,
                  borderRadius: BorderRadius.circular(20),
                ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(20),
            child: _isGenerating ? _buildLoadingView() : _buildFormView(),
          ),
        ),
      ),
    );
  }

  Widget _buildDurationSlider(AppLocalizations l10n) {
    final rec = _recommendedDurationRange;
    final hasRecommendation =
        rec != null && rec.length >= 2 && _sessionMode == _SessionMode.training;
    final isSingleValue = hasRecommendation && rec[0] == rec[1];
    // format recommendation label: "X min" if single value, "X-Y min" if range
    final recLabel = hasRecommendation
        ? (isSingleValue ? '${rec[0]} min' : '${rec[0]}-${rec[1]} min')
        : '';

    final maxDuration = _sessionMode == _SessionMode.flow ? 30.0 : 180.0;
    final divisions = _sessionMode == _SessionMode.flow ? 4 : 34;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Text(
              l10n.duration,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
            if (hasRecommendation) ...[
              const SizedBox(width: VigorSpacing.md),
              Container(
                width: 8,
                height: 8,
                decoration: BoxDecoration(
                  color: VigorColors.gold.withValues(alpha: 0.3),
                  borderRadius: BorderRadius.circular(2),
                  border: Border.all(color: VigorColors.gold, width: 1),
                ),
              ),
              const SizedBox(width: 4),
              Text(
                '${l10n.recommended}: $recLabel',
                style: VigorTypography.caption.copyWith(
                  color: VigorColors.gold,
                  fontSize: 11,
                ),
              ),
            ],
            const Spacer(),
            Text(
              '$_duration min',
              style: VigorTypography.data.copyWith(
                color: VigorColors.indigo,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
        LayoutBuilder(
          builder: (context, constraints) {
            const sliderPadding = 12.0;
            final trackWidth = constraints.maxWidth - (sliderPadding * 2);
            const minVal = 10.0;
            final range = maxDuration - minVal;

            Widget? rangeIndicator;
            if (hasRecommendation) {
              // ensure at least 20 min visual width: if range < 20, pad by 10 on each side
              final rawMin = rec[0];
              final rawMax = rec[1];
              final rangeWidth = rawMax - rawMin;
              final recMin = (rangeWidth < 20 ? rawMin - 10 : rawMin)
                  .clamp(10, maxDuration.toInt())
                  .toDouble();
              final recMax = (rangeWidth < 20 ? rawMax + 10 : rawMax)
                  .clamp(10, maxDuration.toInt())
                  .toDouble();
              final leftPos =
                  sliderPadding + ((recMin - minVal) / range) * trackWidth;
              final rightPos =
                  sliderPadding + ((recMax - minVal) / range) * trackWidth;
              final width = (rightPos - leftPos).clamp(4.0, trackWidth);

              rangeIndicator = Positioned(
                left: leftPos - 2,
                top: 12,
                child: IgnorePointer(
                  child: Container(
                    width: width + 4,
                    height: 24,
                    decoration: BoxDecoration(
                      color: VigorColors.gold.withValues(alpha: 0.25),
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(color: VigorColors.gold, width: 1.5),
                    ),
                  ),
                ),
              );
            }

            return Stack(
              clipBehavior: Clip.none,
              children: [
                // base slider (track only, thumb hidden)
                IgnorePointer(
                  child: SliderTheme(
                    data: SliderTheme.of(
                      context,
                    ).copyWith(thumbShape: SliderComponentShape.noThumb),
                    child: Slider(
                      value: _duration.toDouble().clamp(minVal, maxDuration),
                      min: minVal,
                      max: maxDuration,
                      divisions: divisions,
                      activeColor: VigorColors.indigo,
                      onChanged: (_) {},
                    ),
                  ),
                ),
                // recommendation indicator (middle layer)
                if (rangeIndicator != null) rangeIndicator,
                // interactive slider with thumb on top
                SliderTheme(
                  data: SliderTheme.of(context).copyWith(
                    trackShape: const _TransparentTrackShape(),
                    thumbColor: VigorColors.indigo,
                    overlayColor: VigorColors.indigo.withValues(alpha: 0.2),
                  ),
                  child: Slider(
                    value: _duration.toDouble().clamp(minVal, maxDuration),
                    min: minVal,
                    max: maxDuration,
                    divisions: divisions,
                    onChanged: (value) =>
                        setState(() => _duration = value.round()),
                  ),
                ),
              ],
            );
          },
        ),
      ],
    );
  }

  Widget _buildLoadingView() {
    final l10n = AppLocalizations.of(context);
    final statusText = _showingRetryMessage
        ? _getRetryMessage(l10n)
        : _currentStepMessage ??
              (_messagePool.isNotEmpty
                  ? _messagePool[_currentMessageIndex % _messagePool.length]
                  : l10n.thisMayTakeAMoment);

    return SizedBox(
      width: double.infinity,
      child: Padding(
        padding: VigorSpacing.paddingLg,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const AdaptiveLoadingIndicator(color: VigorColors.persimmon),
            const SizedBox(height: VigorSpacing.md),
            SizedBox(
              height: 24,
              child: ClipRect(
                child: AnimatedSwitcher(
                  duration: VigorAnimation.medium,
                  switchInCurve: VigorAnimation.entranceCurve,
                  switchOutCurve: VigorAnimation.exitCurve,
                  transitionBuilder: (child, animation) {
                    final isIncoming = child.key == ValueKey(statusText);
                    final slideOffset = Tween<Offset>(
                      begin: Offset(isIncoming ? 0.3 : 0.0, 0.0),
                      end: Offset(isIncoming ? 0.0 : -0.3, 0.0),
                    ).animate(animation);
                    return SlideTransition(
                      position: slideOffset,
                      child: FadeTransition(opacity: animation, child: child),
                    );
                  },
                  layoutBuilder: (currentChild, previousChildren) {
                    return Stack(
                      alignment: Alignment.center,
                      children: [
                        ...previousChildren,
                        if (currentChild != null) currentChild,
                      ],
                    );
                  },
                  child: Text(
                    statusText,
                    key: ValueKey(statusText),
                    style: VigorTypography.body.copyWith(
                      color: _showingRetryMessage
                          ? VigorColors.persimmon
                          : VigorColors.textSecondary(context),
                    ),
                    textAlign: TextAlign.center,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ),
            ),
            if (_sessionMode == _SessionMode.training) ...[
              const SizedBox(height: VigorSpacing.md),
              AdaptiveTextButton(
                onPressed: _cancelGeneration,
                child: Text(l10n.cancel),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildFormView() {
    final l10n = AppLocalizations.of(context);
    final resizeDuration = MediaQuery.disableAnimationsOf(context)
        ? _instantResize
        : VigorAnimation.medium;
    return Form(
      key: _formKey,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            // Across a mode switch the modal lengthens or
            // shortens with the content instead of jumping:
            // the switch and duration stay at the top, the
            // pinned buttons below ride the animated height.
            child: AnimatedSize(
              duration: resizeDuration,
              curve: VigorAnimation.defaultCurve,
              alignment: Alignment.topCenter,
              child: SingleChildScrollView(
                padding: VigorSpacing.paddingLg.copyWith(bottom: 0),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    // calibration hint — always at the very top while calibrating
                    if (_isCalibrating) ...[
                      _buildCalibrationHint(l10n),
                      const SizedBox(height: VigorSpacing.md),
                    ],

                    // session mode switch, Activity style: surface
                    // track, full-tab indicator at radiusSm, orange
                    // for training and the Generate green for
                    // mobility (locked during calibration)
                    SizedBox(
                      width: double.infinity,
                      child: VigorSegmentedControl<_SessionMode>(
                        items: [
                          VigorSegmentedControlItem(
                            value: _SessionMode.training,
                            label: l10n.trainingRoutines,
                            icon: Icons.fitness_center,
                            selectedColor: VigorColors.persimmon,
                          ),
                          // the plan tab exists only for users
                          // with at least one active plan on the
                          // profile; archived-only counts as none
                          if (_plans.isNotEmpty)
                            VigorSegmentedControlItem(
                              value: _SessionMode.plan,
                              label: l10n.planMode,
                              icon: Icons.assignment_outlined,
                              enabled: !_isCalibrating,
                              selectedColor: VigorColors.indigo,
                            ),
                          VigorSegmentedControlItem(
                            value: _SessionMode.flow,
                            label: l10n.sessionModeMobility,
                            icon: Icons.self_improvement,
                            enabled: !_isCalibrating,
                            selectedColor: VigorColors.byakurokuAdaptive(
                              context,
                            ),
                          ),
                        ],
                        selected: _sessionMode,
                        onSelected: (mode) => setState(() {
                          _sessionMode = mode;
                          if (_sessionMode == _SessionMode.flow &&
                              _duration > 30) {
                            _duration = 30;
                          }
                          // flow generation is out of scope for the
                          // default prompt: its toggle hides in flow
                          // mode and the custom field never held it
                        }),
                      ),
                    ),
                    const SizedBox(height: VigorSpacing.md),

                    // Duration slider with recommended range;
                    // plan mode blocks time selection, the
                    // prescription derives the duration
                    if (_sessionMode != _SessionMode.plan) ...[
                      _buildDurationSlider(l10n),
                      const SizedBox(height: VigorSpacing.md),
                    ],
                    if (_sessionMode == _SessionMode.plan) ...[
                      _buildPlanSection(),
                      const SizedBox(height: VigorSpacing.md),
                    ],

                    // Still-sore ask (training only): shown only
                    // while the last session is fresh; feedback, not
                    // tuning, so calibration does not lock it
                    if (_sessionMode == _SessionMode.training &&
                        _stillSoreCandidates.isNotEmpty) ...[
                      _buildStillSoreSection(),
                      const SizedBox(height: VigorSpacing.md),
                    ],

                    // Equipment mode selection (training only)
                    // stays enabled during calibration: gym and custom
                    // equipment are allowed alongside partner and duration
                    if (_sessionMode == _SessionMode.training) ...[
                      _buildEquipmentSection(),
                      const SizedBox(height: VigorSpacing.md),

                      // Partners section — stays enabled during calibration
                      _buildPartnersSection(),
                      const SizedBox(height: VigorSpacing.md),
                    ],

                    // Advanced settings collapsible
                    // (prompt, warmup, muscles, methodology, goals)
                    // locked during calibration; plan mode
                    // blocks every tuning surface whole
                    if (_sessionMode != _SessionMode.plan)
                      _buildLockedSection(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            _buildAdvancedHeader(),
                            AnimatedSize(
                              duration: resizeDuration,
                              curve: VigorAnimation.defaultCurve,
                              alignment: Alignment.topCenter,
                              child: _advancedExpanded
                                  ? Padding(
                                      padding: const EdgeInsets.only(
                                        top: VigorSpacing.md,
                                      ),
                                      child: _buildAdvancedContent(),
                                    )
                                  : const SizedBox.shrink(),
                            ),
                          ],
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
          // pinned action buttons
          Padding(
            padding: VigorSpacing.paddingLg.copyWith(top: VigorSpacing.md),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                AdaptiveTextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  child: Text(l10n.cancel),
                ),
                const SizedBox(width: VigorSpacing.sm),
                AdaptiveButton(
                  onPressed:
                      _sessionMode == _SessionMode.plan && _selectedPlan == null
                      ? null
                      : _generateTraining,
                  accentColor: _sessionMode == _SessionMode.flow
                      ? VigorColors.byakurokuAdaptive(context)
                      : null,
                  accentGlow: _sessionMode == _SessionMode.flow
                      ? VigorShadows.byakurokuGlow
                      : null,
                  child: Text(l10n.generate),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Transparent track shape so only the thumb is rendered
class _TransparentTrackShape extends RoundedRectSliderTrackShape {
  const _TransparentTrackShape();

  @override
  void paint(
    PaintingContext context,
    Offset offset, {
    required RenderBox parentBox,
    required SliderThemeData sliderTheme,
    required Animation<double> enableAnimation,
    required TextDirection textDirection,
    required Offset thumbCenter,
    Offset? secondaryOffset,
    bool isDiscrete = false,
    bool isEnabled = false,
    double additionalActiveTrackHeight = 0,
  }) {
    // don't paint anything - track is invisible
  }
}
