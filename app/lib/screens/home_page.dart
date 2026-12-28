import 'dart:async';
import 'dart:math';

import 'package:material_ui/material_ui.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';
import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../models/muscle_progress.dart';
import '../models/muscle_impact.dart';
import '../models/weekly_target.dart';
import '../models/week_progress.dart';
import '../models/week_summary.dart';
import '../providers/auth_provider.dart';
import '../services/app_event.dart';
import '../services/app_logger.dart';
import '../services/preferences_service.dart';
import '../services/secure_storage_service.dart';
import '../utils/knowledge_labels.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/animated_number_text.dart';
import '../widgets/progress/progress.dart';
import '../widgets/readiness_metric_row.dart';
import '../models/flow_session.dart';
import '../models/progress.dart';
import '../models/rolling_week_days.dart';
import '../models/trained_today.dart';
import '../models/readiness_metrics.dart';
import '../models/readiness_summary.dart';
import '../services/progress_service.dart';
import '../services/service_locator.dart';
import '../services/readiness_retry.dart';
import '../widgets/vigor_logo.dart';
import 'health_permissions_screen.dart';
import 'main_navigation.dart';
import 'training_details_screen.dart';

class HomePage extends StatefulWidget {
  const HomePage({super.key});

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> with AppEventSubscriber<HomePage>, WidgetsBindingObserver {
  Progress? _progress;
  WeeklyTarget? _weeklyTarget;
  Map<String, dynamic>? _healthDaily;
  bool _isLoading = false;
  bool _hasLoadedOnce = false;
  bool _consumedInitialData = false;
  bool _subscribedToEvents = false;
  ValueNotifier<Map<String, dynamic>?>? _healthDailyNotifier;
  List<FlowSession>? _flowSessions;
  ValueNotifier<List<FlowSession>?>? _flowSessionsNotifier;
  // in-flight weekly target refetch, shared by the health sync event
  // and the load cycle so one sync triggers one request
  Future<void>? _weeklyRefetch;
  // bounded automatic retries for the readiness hint while the backend
  // answers 404 (this morning's sleep has not synced yet)
  Timer? _readinessRetryTimer;
  final ReadinessRetryPolicy _readinessRetryPolicy = ReadinessRetryPolicy();

  void _consumePreloadedData() {
    if (_consumedInitialData) return;
    _consumedInitialData = true;
    final serviceLocator = context.read<ServiceLocator>();
    // paint today's cached readiness hint on the first frame instead of
    // waiting for a load cycle that the preloaded path may never run
    serviceLocator.serveCachedReadiness();
    // the preloaded path never runs _loadProgress, so probe readiness here
    // too (mirrors the resume path); the sync completion refreshes it again
    _readinessRetryPolicy.reset();
    serviceLocator.refreshReadiness().then((ready) {
      if (!ready) _scheduleReadinessRetry();
    });
    if (serviceLocator.initialDataLoaded) {
      _progress = serviceLocator.initialProgress;
      _weeklyTarget = serviceLocator.initialWeeklyTarget;
      _healthDaily = serviceLocator.healthDailyNotifier.value;
      _hasLoadedOnce = true;
      serviceLocator.initialProgress = null;
      serviceLocator.initialWeeklyTarget = null;
    }
    if (!_subscribedToEvents) {
      _subscribedToEvents = true;
      subscribeToEvents(serviceLocator.events, _onAppEvent);
      // listen directly to the notifier so background refreshHealthDaily() updates propagate
      _healthDailyNotifier = serviceLocator.healthDailyNotifier;
      _healthDailyNotifier!.addListener(_onHealthDailyChanged);
      // a flow completed today counts as trained today: seed from the
      // shared notifier, keep listening, and refresh in the background
      _flowSessionsNotifier = serviceLocator.flowSessionsNotifier;
      _flowSessions = _flowSessionsNotifier!.value;
      _flowSessionsNotifier!.addListener(_onFlowSessionsChanged);
      serviceLocator.refreshFlowSessions();
    }
  }

  void _onFlowSessionsChanged() {
    if (!mounted) return;
    final updated = _flowSessionsNotifier?.value;
    if (updated != _flowSessions) setState(() => _flowSessions = updated);
  }

  void _onHealthDailyChanged() {
    if (!mounted) return;
    final updated = _healthDailyNotifier?.value;
    if (updated != null && updated != _healthDaily) setState(() => _healthDaily = updated);
    _persistHealthTileCache(updated);
  }

  /// caches the latest backend health values so the metric tiles can seed
  /// their counters from them on the next open instead of counting from 0
  void _persistHealthTileCache(Map<String, dynamic>? daily) {
    final metrics = daily?['metrics'] as List?;
    if (metrics == null || metrics.isEmpty) return;
    final today = metrics.first as Map<String, dynamic>;
    final prefs = context.read<PreferencesService>();
    final sleep = (today['sleep_hours'] as num?)?.toDouble() ?? 0;
    if (sleep > 0) prefs.setHealthTileSleep(sleep);
    final restingHr = (today['resting_hr'] as num?)?.toDouble() ?? 0;
    if (restingHr > 0) prefs.setHealthTileRestingHr(restingHr);
    final hrv = (today['hrv_rmssd'] as num?)?.toDouble() ?? 0;
    if (hrv > 0) prefs.setHealthTileHrv(hrv);
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    super.didChangeAppLifecycleState(state);
    // reopening the app must surface today's hint without a manual refresh:
    // serve the device cache at once, then probe the backend (which serves
    // its own day cache without recomputing)
    if (state != AppLifecycleState.resumed || !mounted) return;
    final locator = context.read<ServiceLocator>();
    locator.serveCachedReadiness();
    _readinessRetryPolicy.reset();
    locator.refreshReadiness().then((ready) {
      if (!ready) _scheduleReadinessRetry();
    });
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _readinessRetryTimer?.cancel();
    _healthDailyNotifier?.removeListener(_onHealthDailyChanged);
    _flowSessionsNotifier?.removeListener(_onFlowSessionsChanged);
    super.dispose();
  }

  void _onAppEvent(AppEvent event) {
    if (!mounted) return;
    if (event is TrainingCompleted || event is TrainingListChanged) {
      _loadProgress();
    }
    // an external session synced from the device lands in the weekly
    // target only on refetch: without it Home keeps inviting a user
    // who already trained today outside Vigor
    if (event is HealthSyncCompleted) {
      _refetchWeeklyTarget();
    }
  }

  /// Refetch only the weekly target, e.g. after a health sync may
  /// have added a valid external session for today. Concurrent
  /// callers share the in-flight request.
  Future<void> _refetchWeeklyTarget() {
    final progressService = context.read<ServiceLocator>().progressService;
    return _weeklyRefetch ??= () async {
      try {
        final response = await progressService.getWeeklyTarget();
        if (!mounted || !response.isSuccess || response.data == null) return;
        setState(() => _weeklyTarget = response.data);
      } finally {
        _weeklyRefetch = null;
      }
    }();
  }

  Future<void> _loadProgress({int retryCount = 0, bool userRefresh = false}) async {
    if (_isLoading) return;
    setState(() => _isLoading = true);
    _hasLoadedOnce = true;

    // on web, storage may need a moment to persist after login
    final storage = context.read<SecureStorageService>();
    final locator = context.read<ServiceLocator>();
    final progressService = locator.progressService;
    // show the device-cached readiness hint immediately instead of waiting
    // for the health sync to complete; the post-sync refresh updates it
    locator.serveCachedReadiness();
    // automatic readiness retries belong to a single load: restart them here
    _readinessRetryPolicy.reset();
    _readinessRetryTimer?.cancel();
    _readinessRetryTimer = null;
    if (!await storage.hasTokens()) {
      if (retryCount < 3) {
        await Future.delayed(const Duration(milliseconds: 100));
        if (mounted) {
          setState(() => _isLoading = false);
          _hasLoadedOnce = false;
          _loadProgress(retryCount: retryCount + 1);
        }
        return;
      }
    }

    try {
      // Only wait for progress and weekly target; health daily is fetched separately
      final futures = <Future>[
        progressService.getProgress(),
        progressService.getWeeklyTarget(),
      ];

      final results = await Future.wait(futures);

      // fire-and-forget health daily fetch — non-blocking
      locator.trainingService.getHealthDaily().then((response) {
        if (!mounted) return;
        if (response.isSuccess && response.data != null) {
          _healthDaily = response.data;
          locator.healthDailyNotifier.value = _healthDaily;
        }
      });

      // probe readiness right away, in parallel with the health sync: the
      // backend answers 404 until this morning's sleep has synced, so an
      // early probe cannot grade stale data — it just arms the retry chain
      locator.refreshReadiness(force: userRefresh).then((ready) {
        if (!ready && !userRefresh) _scheduleReadinessRetry();
      });

      // a flow completed today counts as trained today
      locator.refreshFlowSessions();

      // trigger incremental health metrics sync (fire-and-forget, server-throttled),
      // then re-probe so the hint reflects the freshly synced data
      if (locator.healthDataService != null) {
        AppLogger.debug('[HomePage] triggering health sync on refresh');
        locator.healthDataService!.syncToBackend().whenComplete(() async {
          // the sync may have added a valid external session for
          // today: the weekly target fetched above predates it
          _refetchWeeklyTarget();
          final ready = await locator.refreshReadiness(force: userRefresh);
          // no recovery data yet: retry on a bounded backoff instead of
          // leaving a manual pull-to-refresh as the only way to see the hint
          if (!ready && !userRefresh) _scheduleReadinessRetry();
        });
      }

      if (mounted) {
        final progressResponse = results[0];
        final weeklyTargetResponse = results[1];

        setState(() {
          if (progressResponse.isSuccess) {
            _progress = progressResponse.data as Progress?;
          }
          if (weeklyTargetResponse.isSuccess) {
            _weeklyTarget = weeklyTargetResponse.data as WeeklyTarget?;
          }
          _isLoading = false;
        });

        if (!progressResponse.isSuccess && progressResponse.error != null) {
          AdaptiveNotification.showError(
            context: context,
            message: AppLocalizations.of(context).failedToLoadProgress,
            rawError: progressResponse.error,
          );
        }
      }
    } catch (e) {
      if (mounted) {
        setState(() => _isLoading = false);
        AdaptiveNotification.showError(
          context: context,
          message: AppLocalizations.of(context).failedToLoadProgress,
          rawError: e.toString(),
        );
      }
    }
  }

  /// Automatic bounded retries for the readiness hint while the backend has
  /// no recovery data yet (this morning's sleep has not synced). Stops at
  /// the first success, when the attempts run out, or when the day rolls over.
  void _scheduleReadinessRetry() {
    _readinessRetryTimer?.cancel();
    _readinessRetryTimer = null;
    if (!mounted) return;
    final day = ServiceLocator.readinessDayKey();
    final delay = _readinessRetryPolicy.nextDelay();
    if (delay == null) return;
    _readinessRetryTimer = Timer(delay, () async {
      _readinessRetryTimer = null;
      if (!mounted) return;
      if (ServiceLocator.readinessDayKey() != day) return;
      final locator = context.read<ServiceLocator>();
      if (locator.readinessNotifier.value != null) return;
      // Probing the backend alone can never converge here: the startup
      // sync already ran and today's record was not in Health Connect
      // yet (Fitbit exports the night with a long lag). Re-read the
      // device first, then refresh the tiles and probe again.
      if (locator.healthDataService != null) {
        await locator.healthDataService!.syncToBackend();
        if (!mounted) return;
        _refetchWeeklyTarget();
        await locator.refreshHealthDaily();
      }
      final ready = await locator.refreshReadiness();
      if (!ready) _scheduleReadinessRetry();
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    _consumePreloadedData();
    // watch auth state to trigger load when authenticated
    final authState = context.watch<AuthProvider>().state;
    if (authState == AuthState.authenticated && !_hasLoadedOnce && !_isLoading) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _loadProgress());
    }

    return AdaptiveScaffold(
      appBar: AdaptiveAppBar(
        automaticallyImplyLeading: false,
        title: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const VigorLogo(size: 24),
            const SizedBox(width: VigorSpacing.sm),
            Text(l10n.appName.toUpperCase()),
          ],
        ),
        actions: const [],
      ),
      body: RefreshIndicator(
        onRefresh: () => _loadProgress(userRefresh: true),
        color: VigorColors.stone,
        // only show full-screen spinner on initial load; during refresh keep
        // existing data visible so the pull-to-refresh bubble is the only indicator
        child: _isLoading && _progress == null && _weeklyTarget == null
            ? const Center(child: AdaptiveLoadingIndicator())
            : _buildContent(l10n),
      ),
    );
  }

  Widget _buildContent(AppLocalizations l10n) {
    if (_progress == null) {
      return _buildEmptyState(l10n);
    }

    final muscleProficiency = ProgressService.parseMuscleProficiency(_progress!.muscleProficiency);
    final muscles = ProgressService.parseMuscles(_progress!.muscles);
    final trainings = _progress!.trainings;

    if (trainings == 0) {
      return _buildWelcomeState(l10n);
    }

    // check if any muscle is still under 100% calibration
    final isCalibrating = muscleProficiency.values.any((mp) => mp.calibration < 100.0);
    context.read<ServiceLocator>().updateCalibrationFromProgress(muscleProficiency);

    final sections = <Widget>[
      // hero stats — readiness glows on the counter circle itself
      Padding(
        padding: const EdgeInsets.only(bottom: VigorSpacing.xl),
        child: _buildHeroStats(l10n),
      ),
      // pending feedback card for partnered trainings missing user feedback
      if (_progress!.pendingFeedback.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
          child: _buildPendingFeedbackCard(l10n),
        ),
      // calibration card — only during calibration phase
      if (isCalibrating)
        Padding(
          padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
          child: _buildCalibrationCard(l10n, muscleProficiency),
        ),
      // health onboarding card — post-first-training, non-blocking
      if (_shouldShowHealthOnboarding())
        Padding(
          padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
          child: _buildHealthOnboardingCard(l10n),
        ),
      // weekly target card
      if (_weeklyTarget != null && _weeklyTarget!.goals.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
          child: _buildWeeklyTargetCard(context, l10n, _weeklyTarget!),
        ),
      // health metrics card — visible when health is connected on this
      // device, or when the backend already holds health data for the user:
      // on web nothing is pushed from here, but data synced by the phone
      // app must still show
      if (context.read<PreferencesService>().hcConnected || _hasHealthDailyData)
        Padding(
          padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
          child: _buildHealthMetricsCard(l10n),
        ),
      // muscle map section
      Padding(
        padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
        child: _buildMuscleMapSection(context, l10n, muscles),
      ),
      // capabilities section
      Padding(
        padding: const EdgeInsets.only(bottom: VigorSpacing.lg),
        child: _buildCapabilitiesSection(l10n, muscleProficiency),
      ),
    ];

    return ListView.builder(
      padding: VigorSpacing.paddingLg,
      itemCount: sections.length,
      itemBuilder: (context, index) => sections[index],
    );
  }

  /// whether the backend health payload holds any daily metric row — the
  /// display source for the metrics card on clients that never push (web)
  bool get _hasHealthDailyData {
    final metrics = _healthDaily?['metrics'] as List?;
    return metrics != null && metrics.isNotEmpty;
  }

  bool _shouldShowHealthOnboarding() {
    final locator = context.read<ServiceLocator>();
    final prefs = context.read<PreferencesService>();
    // don't show if no health service (web), already connected, or recently dismissed
    if (locator.healthDataService == null) return false;
    if (prefs.hcConnected) return false;
    if (prefs.hcOnboardingRecentlyDismissed) return false;
    return true;
  }

  Widget _buildHealthOnboardingCard(AppLocalizations l10n) {
    final accentColor = VigorColors.indigoAdaptive(context);
    return AdaptiveCard(
      padding: VigorSpacing.paddingLg,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.monitor_heart_outlined, size: 22, color: accentColor),
              const SizedBox(width: VigorSpacing.sm),
              Expanded(
                child: Text(
                  l10n.healthOnboardingTitle,
                  style: VigorTypography.headline.copyWith(fontSize: 16, color: VigorColors.textPrimary(context)),
                ),
              ),
            ],
          ),
          const SizedBox(height: VigorSpacing.sm),
          Text(
            l10n.healthOnboardingDescription,
            style: VigorTypography.body.copyWith(color: VigorColors.textSecondary(context), fontSize: 13),
          ),
          const SizedBox(height: VigorSpacing.md),
          Row(
            children: [
              Material(
                color: accentColor,
                borderRadius: VigorRadius.radiusSm,
                child: InkWell(
                  onTap: () async {
                    final connected = await Navigator.of(context).push<bool>(
                      MaterialPageRoute(builder: (_) => const HealthPermissionsScreen()),
                    );
                    if (connected == true && mounted) setState(() {});
                  },
                  borderRadius: VigorRadius.radiusSm,
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md, vertical: VigorSpacing.sm),
                    child: Text(
                      l10n.healthOnboardingConnect,
                      style: VigorTypography.label.copyWith(color: Colors.white, fontWeight: FontWeight.w600),
                    ),
                  ),
                ),
              ),
              const SizedBox(width: VigorSpacing.sm),
              TextButton(
                onPressed: () async {
                  final prefs = context.read<PreferencesService>();
                  await prefs.setHcOnboardingDismissedMs(DateTime.now().millisecondsSinceEpoch);
                  if (mounted) setState(() {});
                },
                child: Text(l10n.healthOnboardingDismiss, style: const TextStyle(color: VigorColors.stone)),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildHealthMetricsCard(AppLocalizations l10n) {
    final metrics = _healthDaily?['metrics'] as List?;
    final today = (metrics != null && metrics.isNotEmpty) ? metrics.first as Map<String, dynamic> : null;

    final sleepHours = (today?['sleep_hours'] as num?)?.toDouble() ?? 0;
    final restingHR = (today?['resting_hr'] as num?)?.toInt() ?? 0;
    final hrv = (today?['hrv_rmssd'] as num?)?.toDouble() ?? 0;

    // tiles seed their counters from the last shown values, so a reopen
    // with unchanged data renders statically instead of counting from 0
    final prefs = context.read<PreferencesService>();

    // always show all tiles — use — for missing values
    final tiles = <Widget>[
      _buildMetricTile(l10n.healthDailySleep, sleepHours > 0 ? sleepHours : null, 'h', _formatSleepHours, seedValue: prefs.healthTileSleep),
      _buildMetricTile(l10n.healthDailyRestingHr, restingHR > 0 ? restingHR.toDouble() : null, 'bpm', (v) => '${v.toInt()}', seedValue: prefs.healthTileRestingHr),
      _buildMetricTile(l10n.healthDailyHrv, hrv > 0 ? hrv : null, 'ms', (v) => '${v.toInt()}', seedValue: prefs.healthTileHrv),
    ];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Icon(Icons.monitor_heart, size: 24, color: VigorColors.stone),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.healthMetrics,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        AdaptiveCard(
          padding: VigorSpacing.paddingMd,
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceAround,
            children: tiles,
          ),
        ),
      ],
    );
  }

  Widget _buildMetricTile(String label, double? value, String unit, String Function(double) formatValue, {double? seedValue}) {
    final valueStyle = VigorTypography.data.copyWith(
      fontSize: 20,
      fontWeight: FontWeight.w600,
      color: VigorColors.textPrimary(context),
    );
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.baseline,
          textBaseline: TextBaseline.alphabetic,
          children: [
            AnimatedNumberText(
              value: value,
              seedValue: seedValue,
              formatValue: formatValue,
              style: valueStyle,
            ),
            if (unit.isNotEmpty) ...[
              const SizedBox(width: 2),
              Text(unit, style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
                fontSize: 10,
              )),
            ],
          ],
        ),
        const SizedBox(height: 2),
        Text(label, style: VigorTypography.caption.copyWith(
          color: VigorColors.textSecondary(context),
        )),
      ],
    );
  }

  String _formatSleepHours(double hours) {
    final h = hours.toInt();
    final m = ((hours - h) * 60).round();
    return '$h:${m.toString().padLeft(2, '0')}';
  }

  Widget _buildPendingFeedbackCard(AppLocalizations l10n) {
    final pending = _progress!.pendingFeedback;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Icon(Icons.rate_review, color: VigorColors.persimmon, size: 24),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.pendingFeedbacks,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        AdaptiveCard(
          padding: VigorSpacing.paddingMd,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                l10n.pendingFeedbacksDescription,
                style: VigorTypography.caption.copyWith(color: VigorColors.textSecondary(context)),
              ),
              const SizedBox(height: VigorSpacing.sm),
              for (final t in pending)
                InkWell(
                  onTap: () => _openPendingTraining(t.id),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: VigorSpacing.xs),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            t.name,
                            style: VigorTypography.body.copyWith(color: VigorColors.textPrimary(context)),
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        const Icon(Icons.chevron_right, color: VigorColors.stone, size: 20),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }

  Future<void> _openPendingTraining(String trainingId) async {
    final response = await context.read<ServiceLocator>().trainingService.getTrainings();
    if (!response.isSuccess || !mounted) return;
    final training = response.data?.where((t) => t.id == trainingId).firstOrNull;
    if (training == null || !mounted) return;
    Navigator.of(context).push(
      MaterialPageRoute(builder: (context) => TrainingDetailsScreen(training: training)),
    );
  }

  Widget _buildHeroStats(AppLocalizations l10n) {
    final trainings = _progress?.trainings ?? 0;
    final partnered = _progress?.trainingsPartnered ?? 0;

    return Center(
      child: LayoutBuilder(
        builder: (context, constraints) {
          // size circle based on content height, not viewport width
          const minSize = 220.0;
          final size = minSize;
          // the readiness glow overflows the circle edge; reserve paint room
          const glowPad = 28.0;
          return ValueListenableBuilder<Map<String, dynamic>?>(
            valueListenable: context.read<ServiceLocator>().readinessNotifier,
            builder: (context, readiness, _) {
              final score = (readiness?['score'] as num?)?.toInt() ?? 0;
              final metricsJson = readiness?['metrics'] as Map<String, dynamic>?;
              final metrics = metricsJson != null ? ReadinessMetrics.fromJson(metricsJson) : null;
              // the backend returns the score and the metric states as
              // data; the level and the summary are built here (A-006)
              final level = readinessLevelForScore(score);
              // already trained today (internal, valid external, or
              // flow): congratulate instead of inviting another
              // session, whatever the readiness level
              final trainedToday = hasTrainedToday(
                currentWeek: _weeklyTarget?.currentWeek,
                flowSessions: _flowSessions,
              );
              final summary = readinessSummary(
                l10n,
                score,
                metrics,
                trainedToday: trainedToday,
              );
              final badgeStyle = _readinessStyle(
                l10n,
                level,
                trainedToday: trainedToday,
              );
              // before readiness lands the effect runs in grey instead of hiding
              final glowColor =
                  readiness == null ? VigorColors.stone : _readinessStyle(l10n, level).$1;
              return SizedBox(
                width: size + glowPad * 2,
                height: size + glowPad * 2,
                child: Stack(
                  clipBehavior: Clip.none,
                  children: [
                    Positioned.fill(
                      child: _ReadinessGlow(
                        color: glowColor,
                        circleRadius: size / 2,
                      ),
                    ),
                    Center(
                      // tapping the counter opens Activity on the completed tab
                      child: GestureDetector(
                        behavior: HitTestBehavior.opaque,
                        onTap: () => MainNavigation.navigateToCompletedTrainings(),
                        child: Container(
                        width: size,
                        height: size,
                        padding: VigorSpacing.paddingLg,
                        decoration: BoxDecoration(
                          color: VigorColors.surface(context),
                          shape: BoxShape.circle,
                        ),
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            // main stat — JetBrains Mono for data
                            Text(
                              '$trainings',
                              style: VigorTypography.dataDisplay.copyWith(
                                fontSize: 72,
                                fontWeight: FontWeight.w700,
                                color: VigorColors.persimmon,
                                height: 1,
                              ),
                            ),
                            const SizedBox(height: VigorSpacing.xs),
                            Text(
                              l10n.completedTrainings,
                              style: VigorTypography.body.copyWith(
                                color: VigorColors.textSecondary(context),
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                            const SizedBox(height: VigorSpacing.sm),
                            // secondary stat - compact
                            Row(
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                Icon(Icons.people, color: VigorColors.indigoAdaptive(context), size: 18),
                                const SizedBox(width: VigorSpacing.xs),
                                Text(
                                  '$partnered',
                                  style: VigorTypography.data.copyWith(
                                    color: VigorColors.indigoAdaptive(context),
                                    fontSize: 18,
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
                      ),
                      ),
                    ),
                    // readiness badge - top right; the well-done badge
                    // shows even before readiness lands
                    // (no calibration badge: the dedicated calibration card covers it)
                    if (readiness != null || trainedToday)
                      Positioned(
                        top: glowPad + 8,
                        right: glowPad + 8,
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                          decoration: BoxDecoration(
                            color: VigorColors.surface(context),
                            borderRadius: VigorRadius.radiusFull,
                            border: Border.all(color: VigorColors.border(context)),
                          ),
                          child: GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onTap: readiness == null
                                ? null
                                : () => _showReadinessModal(context, l10n, score: score, level: level, summary: summary, metrics: metrics, trainedToday: trainedToday),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  badgeStyle.$2,
                                  size: 14,
                                  color: badgeStyle.$1,
                                ),
                                const SizedBox(width: 4),
                                Text(
                                  badgeStyle.$3,
                                  style: VigorTypography.caption.copyWith(
                                    color: VigorColors.textPrimary(context),
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                if (readiness != null) ...[
                                  const SizedBox(width: 2),
                                  const Icon(Icons.help_outline, size: 12, color: VigorColors.stone),
                                ],
                              ],
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              );
            },
          );
        },
      ),
    );
  }

  Widget _buildCalibrationCard(AppLocalizations l10n, Map<String, MuscleProgress> muscles) {
    final total = muscles.length;
    final calibrated = muscles.values.where((mp) => mp.calibration >= 100.0).length;
    final fraction = total == 0 ? 0.0 : (calibrated / total).clamp(0.0, 1.0);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Icon(Icons.tune, color: VigorColors.stone, size: 24),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.calibration,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        AdaptiveCard(
          onTap: () => _showCalibrationModal(context, l10n, muscles),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                l10n.calibrationDescription,
                style: VigorTypography.caption.copyWith(
                  color: VigorColors.textSecondary(context),
                ),
              ),
              const SizedBox(height: VigorSpacing.sm),
              ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: ExpressiveLinearProgress(
                  value: fraction,
                  minHeight: 8,
                  backgroundColor: Theme.of(context).brightness == Brightness.dark
                      ? Colors.white.withValues(alpha: 0.1)
                      : VigorColors.stone.withValues(alpha: 0.2),
                  color: VigorColors.indigoAdaptive(context),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  void _showCalibrationModal(BuildContext context, AppLocalizations l10n, Map<String, MuscleProgress> muscles) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) => _CalibrationModal(
        l10n: l10n,
        muscles: muscles,
      ),
    );
  }

  void _showReadinessModal(
    BuildContext context,
    AppLocalizations l10n, {
    required int score,
    required String level,
    required String summary,
    ReadinessMetrics? metrics,
    bool trainedToday = false,
  }) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) => _ReadinessModal(
        l10n: l10n,
        score: score,
        level: level,
        summary: summary,
        metrics: metrics,
        trainedToday: trainedToday,
      ),
    );
  }

  Widget _buildMuscleMapSection(BuildContext context, AppLocalizations l10n, Map<String, MuscleImpact> muscles) {
    final gender = context.read<AuthProvider>().currentUser?.profile.gender;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Icon(Icons.accessibility_new, color: VigorColors.stone, size: 24),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.muscleHeatMap,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        AdaptiveCard(
          padding: VigorSpacing.paddingMd,
          child: Column(
            children: [
              MuscleMapWidget(
                muscles: muscles,
                showToggle: false,
                height: 280,
                gender: gender,
              ),
              const SizedBox(height: VigorSpacing.md),
              _buildHeatLegend(context),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildHeatLegend(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Wrap(
      alignment: WrapAlignment.center,
      spacing: VigorSpacing.md,
      runSpacing: VigorSpacing.md,
      children: [
        _buildLegendItem(context, Colors.transparent, l10n.heatResting, showBorder: true),
        _buildLegendItem(context, VigorColors.persimmon.withValues(alpha: 0.90), l10n.heatHot),
      ],
    );
  }

  Widget _buildLegendItem(BuildContext context, Color color, String label, {bool showBorder = false}) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 12,
          height: 12,
          decoration: BoxDecoration(
            color: color,
            borderRadius: VigorRadius.radiusXs,
            border: showBorder ? Border.all(color: VigorColors.border(context)) : null,
          ),
        ),
        const SizedBox(width: VigorSpacing.xs),
        Text(
          label,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
      ],
    );
  }

  Widget _buildCapabilitiesSection(AppLocalizations l10n, Map<String, MuscleProgress> muscles) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            const Icon(Icons.show_chart, color: VigorColors.stone, size: 24),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.capabilities,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        AdaptiveCard(
          padding: VigorSpacing.paddingMd,
          child: MuscleProgressWidget(muscles: muscles),
        ),
      ],
    );
  }

  Widget _buildWeeklyTargetCard(BuildContext context, AppLocalizations l10n, WeeklyTarget weeklyTarget) {
    final current = weeklyTarget.currentWeek;
    final rec = weeklyTarget.recommendation;
    final minTarget = rec.sessionsPerWeek.isNotEmpty ? rec.sessionsPerWeek[0] : 0;
    final maxTarget = rec.sessionsPerWeek.length > 1 ? rec.sessionsPerWeek[1] : minTarget;
    final progress = maxTarget > 0
        ? (current.daysCompleted / maxTarget).clamp(0.0, 1.0)
        : 0.0;
    final targetAvg = ((minTarget + maxTarget) / 2).round();

    return GestureDetector(
      onTap: () => _showWeeklyTargetModal(context, l10n, weeklyTarget),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(Icons.event_note, color: VigorColors.stone, size: 24),
              const SizedBox(width: VigorSpacing.sm),
              Text(
                l10n.weeklyTarget,
                style: VigorTypography.headline.copyWith(
                  fontSize: 18,
                  color: VigorColors.textPrimary(context),
                ),
              ),
            ],
          ),
          const SizedBox(height: VigorSpacing.sm),
          AdaptiveCard(
            padding: VigorSpacing.paddingMd,
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                // circular progress on left with training days count inside
                Padding(
                  padding: const EdgeInsets.all(4),
                  child: SizedBox(
                    width: 72,
                    height: 72,
                    child: Stack(
                      alignment: Alignment.center,
                      children: [
                        SizedBox(
                          width: 72,
                          height: 72,
                          child: CircularProgressIndicator(
                            value: progress,
                            strokeWidth: 6,
                            backgroundColor: VigorColors.stone.withValues(alpha: 0.2),
                            valueColor: AlwaysStoppedAnimation(
                              current.daysCompleted >= minTarget
                                  ? VigorColors.persimmon
                                  : VigorColors.stone,
                            ),
                          ),
                        ),
                        if (current.daysCompleted > targetAvg)
                          const Icon(Icons.check, size: 28, color: VigorColors.persimmon)
                        else
                          Text.rich(
                            TextSpan(
                              children: [
                                TextSpan(
                                  text: '${current.daysCompleted}',
                                  style: VigorTypography.data.copyWith(
                                    fontSize: 14,
                                    fontWeight: FontWeight.w600,
                                    color: VigorColors.textPrimary(context),
                                  ),
                                ),
                                TextSpan(
                                  text: '/$targetAvg',
                                  style: VigorTypography.data.copyWith(
                                    fontSize: 14,
                                    fontWeight: FontWeight.w400,
                                    color: VigorColors.textSecondary(context),
                                  ),
                                ),
                              ],
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(width: VigorSpacing.lg),
                // right column: chips row, week days below
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      // goals chips left, days left chip right
                      Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Expanded(
                            child: Wrap(
                              alignment: WrapAlignment.start,
                              spacing: 6,
                              runSpacing: 6,
                              children: weeklyTarget.goals.map((g) => Container(
                                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                                decoration: BoxDecoration(
                                  color: VigorColors.surfaceElevated(context),
                                  borderRadius: VigorRadius.radiusFull,
                                ),
                                child: Text(
                                  KnowledgeLabels.goalLabel(g, l10n),
                                  style: VigorTypography.caption.copyWith(
                                    color: VigorColors.textSecondary(context),
                                    fontSize: 12,
                                  ),
                                ),
                              )).toList(),
                            ),
                          ),
                          const SizedBox(width: 6),
                          Icon(
                            Icons.open_in_new,
                            size: 14,
                            color: VigorColors.textSecondary(context),
                          ),
                        ],
                      ),
                      const SizedBox(height: VigorSpacing.md),
                      // week days indicator
                      _buildWeekDays(context, current.completedDays),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildWeekDays(BuildContext context, List<int> completedDays) {
    final locale = Localizations.localeOf(context).toString();
    // generate localized single-letter weekday labels by weekday index
    final dayLetters = List.generate(7, (i) {
      // DateTime weekday: 1=Mon...7=Sun; find a known Monday and offset
      final monday = DateTime(2024, 1, 1); // 2024-01-01 is a Monday
      return DateFormat.E(locale).format(monday.add(Duration(days: i)))[0].toUpperCase();
    });
    // rolling window, oldest first, today last (cycle 040)
    final order = rollingWeekDayIndexes(DateTime.now());

    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: List.generate(7, (position) {
        final i = order[position];
        final isCompleted = completedDays.contains(i);
        final isToday = position == 6;
        final isPast = position < 6;

        return Container(
          width: 24,
          height: 24,
          decoration: BoxDecoration(
            color: isCompleted
                ? VigorColors.persimmon
                : isToday
                    ? VigorColors.surface(context)
                    : Colors.transparent,
            shape: BoxShape.circle,
            border: isToday && !isCompleted
                ? Border.all(color: VigorColors.stone)
                : null,
          ),
          child: Center(
            child: isCompleted
                ? const Icon(Icons.check, size: 12, color: Colors.white)
                : Text(
                    dayLetters[i],
                    style: VigorTypography.caption.copyWith(
                      fontSize: 10,
                      color: isPast && !isCompleted
                          ? VigorColors.stone.withValues(alpha: 0.5)
                          : VigorColors.textSecondary(context),
                      fontWeight: isToday ? FontWeight.w600 : FontWeight.normal,
                    ),
                  ),
          ),
        );
      }),
    );
  }

  void _showWeeklyTargetModal(BuildContext context, AppLocalizations l10n, WeeklyTarget weeklyTarget) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) => _WeeklyTargetModal(l10n: l10n, weeklyTarget: weeklyTarget),
    );
  }

  Widget _buildEmptyState(AppLocalizations l10n) {
    return ListView(
      padding: VigorSpacing.paddingLg,
      children: [
        SizedBox(height: MediaQuery.of(context).size.height * 0.15),
        // simple icon container
        Center(
          child: Container(
            width: 120,
            height: 120,
            decoration: BoxDecoration(
              color: VigorColors.surface(context),
              shape: BoxShape.circle,
            ),
            child: const Icon(Icons.trending_up, size: 56, color: VigorColors.stone),
          ),
        ),
        const SizedBox(height: VigorSpacing.lg),
        Text(
          l10n.yourProgress,
          style: VigorTypography.title.copyWith(color: VigorColors.textPrimary(context)),
          textAlign: TextAlign.center,
        ),
        const SizedBox(height: VigorSpacing.sm),
        Text(
          l10n.noProgressYet,
          textAlign: TextAlign.center,
          style: VigorTypography.body.copyWith(color: VigorColors.textSecondary(context)),
        ),
      ],
    );
  }

  Widget _buildWelcomeState(AppLocalizations l10n) {
    return ListView(
      padding: VigorSpacing.paddingLg,
      children: [
        SizedBox(height: MediaQuery.of(context).size.height * 0.1),
        // welcome hero
        Center(
          child: Column(
            children: [
              // vigor logo — clean surface container
              Container(
                width: 100,
                height: 100,
                decoration: BoxDecoration(
                  color: VigorColors.surface(context),
                  shape: BoxShape.circle,
                ),
                child: const Center(child: VigorLogo(size: 48)),
              ),
              const SizedBox(height: VigorSpacing.lg),
              Text(
                l10n.readyToTrain,
                style: VigorTypography.title.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: VigorSpacing.sm),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.xl),
                child: Text(
                  l10n.noTrainingsCompletedYet,
                  textAlign: TextAlign.center,
                  style: VigorTypography.body.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: VigorSpacing.xxl),
        // info cards — stone borders, stone icons
        _buildInfoCard(
          icon: Icons.auto_awesome,
          title: 'AI-Powered',
          description: 'Personalized workouts generated by AI based on your goals and equipment',
        ),
        const SizedBox(height: VigorSpacing.md),
        _buildInfoCard(
          icon: Icons.trending_up,
          title: 'Track Progress',
          description: 'Monitor your capabilities across muscle groups as you train',
        ),
        const SizedBox(height: VigorSpacing.md),
        _buildInfoCard(
          icon: Icons.people,
          title: 'Train Together',
          description: 'Add partners to adjust workouts for group training sessions',
        ),
      ],
    );
  }

  Widget _buildInfoCard({
    required IconData icon,
    required String title,
    required String description,
  }) {
    return Container(
      padding: VigorSpacing.paddingMd,
      decoration: BoxDecoration(
        color: VigorColors.surface(context),
        borderRadius: VigorRadius.radiusMd,
      ),
      child: Row(
        children: [
          Container(
            width: 48,
            height: 48,
            decoration: BoxDecoration(
              color: VigorColors.surfaceElevated(context),
              borderRadius: VigorRadius.radiusSm,
            ),
            child: Icon(icon, color: VigorColors.stone, size: 24),
          ),
          const SizedBox(width: VigorSpacing.md),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: VigorTypography.headline.copyWith(
                    fontSize: 16,
                    color: VigorColors.textPrimary(context),
                  ),
                ),
                const SizedBox(height: VigorSpacing.xs),
                Text(
                  description,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Modal for calibration details
class _CalibrationModal extends StatelessWidget {
  final AppLocalizations l10n;
  final Map<String, MuscleProgress> muscles;

  const _CalibrationModal({
    required this.l10n,
    required this.muscles,
  });

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final total = muscles.length;
    final calibrated = muscles.values.where((mp) => mp.calibration >= 100.0).length;
    final overallCalibration = total == 0 ? 0.0 : calibrated / total * 100.0;

    return Container(
      margin: const EdgeInsets.all(VigorSpacing.md),
      decoration: BoxDecoration(
        color: VigorColors.surface(context),
        borderRadius: VigorRadius.radiusLg,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          // header
          Padding(
            padding: VigorSpacing.paddingMd,
            child: Row(
              children: [
                Icon(Icons.tune, color: VigorColors.indigoAdaptive(context), size: 24),
                const SizedBox(width: VigorSpacing.sm),
                Text(
                  l10n.calibration,
                  style: VigorTypography.headline.copyWith(
                    color: VigorColors.textPrimary(context),
                  ),
                ),
                const Spacer(),
                GestureDetector(
                  onTap: () => Navigator.pop(context),
                  child: const Icon(Icons.close, color: VigorColors.stone, size: 24),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: VigorColors.border(context)),
          // description
          Padding(
            padding: VigorSpacing.paddingMd,
            child: Text(
              l10n.calibrationDescription,
              style: VigorTypography.body.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
          ),
          // overall progress bar with Global label
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
            child: Row(
              children: [
                SizedBox(
                  width: 80,
                  child: Text(
                    l10n.calibrationGlobal,
                    style: VigorTypography.caption.copyWith(
                      color: VigorColors.textSecondary(context),
                    ),
                  ),
                ),
                Expanded(
                  child: _buildProgressBar(context, overallCalibration, isDark),
                ),
                const SizedBox(width: 8),
                SizedBox(
                  width: 44,
                  child: Text(
                    '$calibrated/$total',
                    textAlign: TextAlign.right,
                    style: VigorTypography.data.copyWith(
                      color: VigorColors.textPrimary(context),
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: VigorSpacing.md),
          Divider(height: 1, color: VigorColors.border(context)),
          const SizedBox(height: VigorSpacing.md),
          // per-muscle bars
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
            child: Column(
              children: _buildMuscleBars(context, isDark),
            ),
          ),
          const SizedBox(height: VigorSpacing.lg),
        ],
      ),
    );
  }

  Widget _buildProgressBar(BuildContext context, double value, bool isDark) {
    return Stack(
      children: [
        Container(
          height: 8,
          decoration: BoxDecoration(
            color: isDark ? Colors.white.withValues(alpha: 0.1) : VigorColors.stone.withValues(alpha: 0.2),
            borderRadius: BorderRadius.circular(4),
          ),
        ),
        FractionallySizedBox(
          widthFactor: value / 100,
          child: Container(
            height: 8,
            decoration: BoxDecoration(
              color: VigorColors.indigoAdaptive(context),
              borderRadius: BorderRadius.circular(4),
            ),
          ),
        ),
      ],
    );
  }

  List<Widget> _buildMuscleBars(BuildContext context, bool isDark) {
    final sortedMuscles = KnowledgeLabels.muscleDisplayOrder
        .where((m) => muscles.containsKey(m))
        .map((m) => MapEntry(m, muscles[m]!))
        .toList();

    // add any muscles not in the predefined order
    for (final entry in muscles.entries) {
      if (!KnowledgeLabels.muscleDisplayOrder.contains(entry.key)) {
        sortedMuscles.add(entry);
      }
    }

    return sortedMuscles.map((entry) {
      final label = KnowledgeLabels.muscleLabel(entry.key, l10n);
      final cal = entry.value.calibration.clamp(0.0, 100.0);

      return Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Row(
          children: [
            SizedBox(
              width: 80,
              child: Text(
                label,
                style: VigorTypography.caption.copyWith(
                  color: VigorColors.textSecondary(context),
                ),
              ),
            ),
            Expanded(
              child: _buildProgressBar(context, cal, isDark),
            ),
            const SizedBox(width: 8),
            SizedBox(
              width: 36,
              child: Text(
                cal > 0 ? '${cal.toInt()}%' : '–',
                textAlign: TextAlign.right,
                style: VigorTypography.data.copyWith(
                  color: VigorColors.textSecondary(context),
                ),
              ),
            ),
          ],
        ),
      );
    }).toList();
  }

}

/// Modal for weekly target details
class _WeeklyTargetModal extends StatelessWidget {
  final AppLocalizations l10n;
  final WeeklyTarget weeklyTarget;

  const _WeeklyTargetModal({required this.l10n, required this.weeklyTarget});

  @override
  Widget build(BuildContext context) {
    final rec = weeklyTarget.recommendation;
    final isDark = Theme.of(context).brightness == Brightness.dark;

    return Container(
      margin: const EdgeInsets.all(VigorSpacing.md),
      decoration: BoxDecoration(
        color: VigorColors.surface(context),
        borderRadius: VigorRadius.radiusLg,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          // header
          Padding(
            padding: VigorSpacing.paddingMd,
            child: Row(
              children: [
                const Icon(Icons.event_note, color: VigorColors.stone, size: 24),
                const SizedBox(width: VigorSpacing.sm),
                Text(
                  l10n.weeklyTarget,
                  style: VigorTypography.headline.copyWith(
                    color: VigorColors.textPrimary(context),
                  ),
                ),
                const Spacer(),
                GestureDetector(
                  onTap: () => Navigator.pop(context),
                  child: const Icon(Icons.close, color: VigorColors.stone, size: 24),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: VigorColors.border(context)),

          const SizedBox(height: VigorSpacing.md),

          // goals as chips
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
            child: Row(
              children: [
                const Icon(Icons.flag, color: VigorColors.stone, size: 18),
                const SizedBox(width: VigorSpacing.sm),
                Text(
                  l10n.goals,
                  style: VigorTypography.body.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
                const Spacer(),
                ...weeklyTarget.goals.map((g) => Padding(
                  padding: const EdgeInsets.only(left: 6),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                    decoration: BoxDecoration(
                      color: VigorColors.surfaceElevated(context),
                      borderRadius: VigorRadius.radiusFull,
                    ),
                    child: Text(
                      KnowledgeLabels.goalLabel(g, l10n),
                      style: VigorTypography.caption.copyWith(
                        color: VigorColors.textSecondary(context),
                        fontSize: 12,
                      ),
                    ),
                  ),
                )),
              ],
            ),
          ),
          const SizedBox(height: VigorSpacing.sm),

          // recommendations
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
            child: Column(
              children: [
                _buildRecommendationRow(
                  context,
                  Icons.repeat,
                  l10n.sessionsPerWeek,
                  _formatRange(rec.sessionsPerWeek),
                ),
                const SizedBox(height: VigorSpacing.sm),
                _buildRecommendationRow(
                  context,
                  Icons.timer,
                  l10n.sessionDuration,
                  '${_formatDurationRange(rec.sessionDurationMins)} min',
                ),
                if (rec.preferredHours.isNotEmpty) ...[
                  const SizedBox(height: VigorSpacing.sm),
                  _buildRecommendationRow(
                    context,
                    Icons.schedule,
                    l10n.recommendedTime,
                    _formatTimeRange(rec.preferredHours),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(height: VigorSpacing.sm),

          // methodology mix
          if (rec.methodologyMix.isNotEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    l10n.methodologyMix,
                    style: VigorTypography.caption.copyWith(
                      color: VigorColors.textSecondary(context),
                    ),
                  ),
                  const SizedBox(height: VigorSpacing.sm),
                  _buildMethodologyBars(context, _toDoubleMap(rec.methodologyMix), isDark),
                ],
              ),
            ),

          const SizedBox(height: VigorSpacing.md),
          Divider(height: 1, color: VigorColors.border(context)),
          const SizedBox(height: VigorSpacing.md),

          // rolling window
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  l10n.lastSevenDays,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
                const SizedBox(height: VigorSpacing.sm),
                _buildWeekCalendar(context, weeklyTarget.currentWeek),
              ],
            ),
          ),

          // history
          if (weeklyTarget.history.isNotEmpty) ...[
            const SizedBox(height: VigorSpacing.md),
            Divider(height: 1, color: VigorColors.border(context)),
            const SizedBox(height: VigorSpacing.md),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    l10n.pastWeeks,
                    style: VigorTypography.caption.copyWith(
                      color: VigorColors.textSecondary(context),
                    ),
                  ),
                  const SizedBox(height: VigorSpacing.sm),
                  ...weeklyTarget.history.map((week) => _buildHistoryRow(
                        context,
                        week,
                        rec.sessionsPerWeek.length > 1 ? rec.sessionsPerWeek[1] : (rec.sessionsPerWeek.isNotEmpty ? rec.sessionsPerWeek[0] : 1),
                        isDark,
                      )),
                ],
              ),
            ),
          ],

          const SizedBox(height: VigorSpacing.lg),
        ],
      ),
    );
  }

  Widget _buildRecommendationRow(
    BuildContext context,
    IconData icon,
    String label,
    String value,
  ) {
    return Row(
      children: [
        Icon(icon, color: VigorColors.stone, size: 18),
        const SizedBox(width: VigorSpacing.sm),
        Text(
          label,
          style: VigorTypography.body.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const Spacer(),
        Text(
          value,
          style: VigorTypography.data.copyWith(
            color: VigorColors.textPrimary(context),
            fontWeight: FontWeight.w500,
          ),
        ),
      ],
    );
  }

  Widget _buildMethodologyBars(
    BuildContext context,
    Map<String, double> mix,
    bool isDark,
  ) {
    final sorted = mix.entries.toList()
      ..sort((a, b) => b.value.compareTo(a.value));

    return Column(
      children: sorted.take(4).map((entry) {
        return Padding(
          padding: const EdgeInsets.only(bottom: 6),
          child: Row(
            children: [
              SizedBox(
                width: 80,
                child: Text(
                  KnowledgeLabels.methodologyLabel(entry.key, l10n),
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
              ),
              Expanded(
                child: Stack(
                  children: [
                    Container(
                      height: 6,
                      decoration: BoxDecoration(
                        color: isDark
                            ? Colors.white.withValues(alpha: 0.1)
                            : VigorColors.stone.withValues(alpha: 0.2),
                        borderRadius: BorderRadius.circular(3),
                      ),
                    ),
                    FractionallySizedBox(
                      widthFactor: entry.value,
                      child: Container(
                        height: 6,
                        decoration: BoxDecoration(
                          color: VigorColors.stone,
                          borderRadius: BorderRadius.circular(3),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              SizedBox(
                width: 36,
                child: Text(
                  '${(entry.value * 100).round()}%',
                  textAlign: TextAlign.right,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
              ),
            ],
          ),
        );
      }).toList(),
    );
  }

  Widget _buildWeekCalendar(BuildContext context, WeekProgress week) {
    final locale = Localizations.localeOf(context).toString();
    final monday = DateTime(2024, 1, 1);
    final days = List.generate(7, (i) => DateFormat.E(locale).format(monday.add(Duration(days: i))));
    // rolling window, oldest first, today last (cycle 040)
    final order = rollingWeekDayIndexes(DateTime.now());

    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: List.generate(7, (position) {
        final i = order[position];
        final isCompleted = week.completedDays.contains(i);
        // days with a counted external session (cycle 019): always
        // completed days too, marked with a dot so the user can tell a
        // Vigor session from an external one.
        final isExternal = week.externalDays.contains(i);
        final isToday = position == 6;

        return Column(
          children: [
            Text(
              days[i],
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
                fontSize: 10,
              ),
            ),
            const SizedBox(height: 4),
            Stack(
              children: [
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: isCompleted
                        ? VigorColors.persimmon
                        : VigorColors.surfaceElevated(context),
                    borderRadius: VigorRadius.radiusSm,
                    border: isToday && !isCompleted
                        ? Border.all(color: VigorColors.persimmon, width: 2)
                        : null,
                  ),
                  child: isCompleted
                      ? const Icon(Icons.check, size: 18, color: Colors.white)
                      : null,
                ),
                if (isExternal)
                  Positioned(
                    right: 2,
                    bottom: 2,
                    child: Container(
                      width: 8,
                      height: 8,
                      decoration: const BoxDecoration(
                        color: Colors.white,
                        shape: BoxShape.circle,
                      ),
                    ),
                  ),
              ],
            ),
          ],
        );
      }),
    );
  }

  Widget _buildHistoryRow(
    BuildContext context,
    WeekSummary week,
    int maxTarget,
    bool isDark,
  ) {
    final progress =
        maxTarget > 0 ? (week.daysCompleted / maxTarget).clamp(0.0, 1.0) : 0.0;
    final dateStr = _formatWeekDate(week.weekStart);

    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        children: [
          SizedBox(
            width: 110,
            child: Text(
              dateStr,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
                fontFamily: 'monospace',
                fontFamilyFallback: const ['Courier', 'Courier New'],
              ),
            ),
          ),
          Expanded(
            child: Stack(
              children: [
                Container(
                  height: 8,
                  decoration: BoxDecoration(
                    color: isDark
                        ? Colors.white.withValues(alpha: 0.1)
                        : VigorColors.stone.withValues(alpha: 0.2),
                    borderRadius: BorderRadius.circular(4),
                  ),
                ),
                FractionallySizedBox(
                  widthFactor: progress,
                  child: Container(
                    height: 8,
                    decoration: BoxDecoration(
                      color:
                          week.onTarget ? VigorColors.persimmon : VigorColors.stone,
                      borderRadius: BorderRadius.circular(4),
                    ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          SizedBox(
            width: 24,
            child: Text(
              '${week.daysCompleted}',
              textAlign: TextAlign.right,
              style: VigorTypography.data.copyWith(
                color: VigorColors.textPrimary(context),
              ),
            ),
          ),
          const SizedBox(width: 4),
          if (week.onTarget)
            const Icon(Icons.check_circle, size: 16, color: VigorColors.persimmon)
          else
            const SizedBox(width: 16),
        ],
      ),
    );
  }

  String _formatTimeRange(List<int> hours) {
    if (hours.length < 2) return '';
    return '${hours[0].toString().padLeft(2, '0')}:00 - ${hours[1].toString().padLeft(2, '0')}:00';
  }

  String _formatWeekDate(DateTime weekStart) {
    final weekEnd = weekStart.add(const Duration(days: 6));
    return '${weekStart.day.toString().padLeft(2, '0')}/${weekStart.month.toString().padLeft(2, '0')} – ${weekEnd.day.toString().padLeft(2, '0')}/${weekEnd.month.toString().padLeft(2, '0')}';
  }

  String _formatRange(List<int> values) {
    if (values.isEmpty) return '0';
    if (values.length == 1) return '${values[0]}';
    return '${values[0]}-${values[1]}';
  }

  String _formatDurationRange(List<int> values) {
    if (values.isEmpty) return '0';
    if (values.length == 1) return '${values[0]}';
    if (values[0] == values[1]) return '${values[0]}';
    return '${values[0]}-${values[1]}';
  }

  Map<String, double> _toDoubleMap(Map<String, dynamic> map) {
    return map.map((k, v) => MapEntry(k, (v as num).toDouble()));
  }
}

/// Shared color/icon/shortline mapping for a readiness level. A
/// user who already trained today gets the well-done shortline at
/// every level instead of an invitation to train again.
(Color, IconData, String) _readinessStyle(
  AppLocalizations l10n,
  String level, {
  bool trainedToday = false,
}) {
  if (trainedToday) {
    return (
      VigorColors.success,
      Icons.check_circle_outline,
      l10n.readinessWellDone,
    );
  }
  return switch (level) {
    'green' => (
        VigorColors.success,
        Icons.check_circle_outline,
        l10n.readinessGreen,
      ),
    'yellow' => (VigorColors.warning, Icons.speed, l10n.readinessYellow),
    _ => (VigorColors.error, Icons.hotel_outlined, l10n.readinessRed),
  };
}

/// Readiness glow painted around the training counter circle: concentric
/// rings brighten on the circle edge and fade outward, while a blurred
/// highlight keeps sweeping the perimeter.
class _ReadinessGlow extends StatefulWidget {
  final Color color;
  final double circleRadius;

  const _ReadinessGlow({required this.color, required this.circleRadius});

  @override
  State<_ReadinessGlow> createState() => _ReadinessGlowState();
}

class _ReadinessGlowState extends State<_ReadinessGlow> with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 4),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // fade the effect in on first paint, then cross-fade the color whenever
    // the target changes (grey placeholder -> readiness level color)
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0.0, end: 1.0),
      duration: const Duration(milliseconds: 600),
      curve: Curves.easeOut,
      builder: (context, fade, _) => Opacity(
        opacity: fade,
        child: TweenAnimationBuilder<Color?>(
          tween: ColorTween(begin: widget.color, end: widget.color),
          duration: const Duration(milliseconds: 600),
          builder: (context, color, _) => AnimatedBuilder(
            animation: _controller,
            builder: (context, _) => CustomPaint(
              painter: _ReadinessGlowPainter(
                color: color ?? widget.color,
                circleRadius: widget.circleRadius,
                angle: _controller.value * 2 * pi,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ReadinessGlowPainter extends CustomPainter {
  final Color color;
  final double circleRadius;
  final double angle;

  _ReadinessGlowPainter({
    required this.color,
    required this.circleRadius,
    required this.angle,
  });

  @override
  void paint(Canvas canvas, Size size) {
    final center = size.center(Offset.zero);

    // rings start on the circle edge and fade the further out they go
    for (var i = 0; i < 6; i++) {
      final t = i / 5;
      canvas.drawCircle(
        center,
        circleRadius + 2 + i * 4,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 5
          ..color = color.withValues(alpha: 0.32 * (1 - t))
          ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 3),
      );
    }

    // blurred bright arc traveling around the perimeter
    canvas.drawCircle(
      center,
      circleRadius + 10,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 8
        ..strokeCap = StrokeCap.round
        ..shader = SweepGradient(
          colors: [
            color.withValues(alpha: 0),
            color,
            color.withValues(alpha: 0),
          ],
          stops: const [0.0, 0.12, 0.24],
          transform: GradientRotation(angle),
        ).createShader(Rect.fromCircle(center: center, radius: circleRadius + 10))
        ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 5),
    );
  }

  @override
  bool shouldRepaint(_ReadinessGlowPainter oldDelegate) =>
      color != oldDelegate.color ||
      circleRadius != oldDelegate.circleRadius ||
      angle != oldDelegate.angle;
}

/// Signed percent chip for a metric deviation; null when it rounds to zero.
String? _pctChip(double? deviationPct) {
  if (deviationPct == null || deviationPct.round() == 0) return null;
  final rounded = deviationPct.round();
  return rounded > 0 ? '+$rounded%' : '$rounded%';
}

/// Signed bpm chip for the resting HR deviation; null when it rounds to zero.
String? _bpmChip(double? deviationBpm) {
  if (deviationBpm == null || deviationBpm.round() == 0) return null;
  final rounded = deviationBpm.round();
  return rounded > 0 ? '+$rounded bpm' : '$rounded bpm';
}

/// Modal for readiness details, sibling of [_CalibrationModal]
class _ReadinessModal extends StatelessWidget {
  final AppLocalizations l10n;
  final int score;
  final String level;
  final String summary;
  final ReadinessMetrics? metrics;
  final bool trainedToday;

  const _ReadinessModal({
    required this.l10n,
    required this.score,
    required this.level,
    required this.summary,
    this.metrics,
    this.trainedToday = false,
  });

  List<Widget> _metricRows(BuildContext context) {
    final m = metrics!;
    final rows = <Widget>[];
    final sleep = m.sleep;
    if (sleep != null) {
      rows.add(ReadinessMetricRow(
        icon: Icons.bedtime_outlined,
        label: l10n.readinessMetricSleep,
        detail: sleep.baselineHours != null
            ? '${l10n.readinessMetricBaseline} ${sleep.baselineHours!.toStringAsFixed(1)} h'
            : null,
        value: '${sleep.hours.toStringAsFixed(1)} h',
        chip: _pctChip(sleep.deviationPct),
        status: sleep.status,
      ));
    }
    final hrv = m.hRV;
    if (hrv != null) {
      final detail = <String>[
        if (hrv.recentAvgMs != null)
          '${l10n.readinessMetricAvg7Days} ${hrv.recentAvgMs!.round()} ms',
        if (hrv.baselineMs != null)
          '${l10n.readinessMetricBaseline} ${hrv.baselineMs!.round()} ms',
      ];
      rows.add(ReadinessMetricRow(
        icon: Icons.monitor_heart_outlined,
        label: l10n.readinessMetricHrv,
        detail: detail.isEmpty ? null : detail.join(' · '),
        value: '${hrv.todayMs.round()} ms',
        chip: _pctChip(hrv.deviationPct),
        status: hrv.status,
      ));
    }
    final rhr = m.restingHR;
    if (rhr != null) {
      rows.add(ReadinessMetricRow(
        icon: Icons.favorite_outline,
        label: l10n.readinessMetricRestingHr,
        detail: rhr.baselineBpm != null
            ? '${l10n.readinessMetricBaseline} ${rhr.baselineBpm!.round()} bpm'
            : null,
        value: '${rhr.todayBpm} bpm',
        chip: _bpmChip(rhr.deviationBpm),
        status: rhr.status,
      ));
    }
    final load = m.load;
    if (load != null) {
      rows.add(Padding(
        padding: const EdgeInsets.only(top: VigorSpacing.sm),
        child: Text(
          l10n.readinessMetricLoad,
          style: VigorTypography.caption.copyWith(
            color: VigorColors.textSecondary(context),
            fontWeight: FontWeight.w700,
          ),
        ),
      ));
      rows.add(ReadinessMetricRow(
        icon: Icons.fitness_center,
        label: l10n.readinessLoadVigor,
        detail: l10n.readinessLast3Days,
        value: '${load.vigorSessions}',
        status: load.status,
      ));
      rows.add(ReadinessMetricRow(
        icon: Icons.directions_run_outlined,
        label: l10n.readinessLoadExternal,
        detail: load.externalMinutes != null && load.externalMinutes! > 0
            ? '${l10n.readinessLast7Days} · ${load.externalMinutes} min'
            : l10n.readinessLast7Days,
        value: '${load.externalWorkouts}',
      ));
    }
    return rows;
  }

  @override
  Widget build(BuildContext context) {
    // the score keeps the level color as information; the shortline
    // congratulates a user who already trained today
    final color = _readinessStyle(l10n, level).$1;
    final (iconColor, icon, label) =
        _readinessStyle(l10n, level, trainedToday: trainedToday);

    return Container(
      margin: const EdgeInsets.all(VigorSpacing.md),
      decoration: BoxDecoration(
        color: VigorColors.surface(context),
        borderRadius: VigorRadius.radiusLg,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // header
          Padding(
            padding: VigorSpacing.paddingMd,
            child: Row(
              children: [
                Icon(icon, color: iconColor, size: 24),
                const SizedBox(width: VigorSpacing.sm),
                Text(
                  l10n.readinessTitle,
                  style: VigorTypography.headline.copyWith(
                    color: VigorColors.textPrimary(context),
                  ),
                ),
                const Spacer(),
                GestureDetector(
                  onTap: () => Navigator.pop(context),
                  child: const Icon(Icons.close, color: VigorColors.stone, size: 24),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: VigorColors.border(context)),
          // score + shortline verdict
          Padding(
            padding: VigorSpacing.paddingMd,
            child: Row(
              children: [
                Text(
                  '$score%',
                  style: VigorTypography.dataDisplay.copyWith(
                    fontSize: 32,
                    fontWeight: FontWeight.w700,
                    color: color,
                    height: 1,
                  ),
                ),
                const SizedBox(width: VigorSpacing.md),
                Expanded(
                  child: Text(
                    label,
                    style: VigorTypography.body.copyWith(
                      color: VigorColors.textPrimary(context),
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ),
          ),
          if (summary.isNotEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
              child: Text(
                summary,
                style: VigorTypography.body.copyWith(
                  color: VigorColors.textSecondary(context),
                ),
              ),
            ),
          if (metrics != null) ...[
            const SizedBox(height: VigorSpacing.md),
            Divider(height: 1, color: VigorColors.border(context)),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: _metricRows(context),
              ),
            ),
          ],
          const SizedBox(height: VigorSpacing.lg),
        ],
      ),
    );
  }
}
