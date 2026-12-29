import 'dart:async';
import '../models/api_response.dart';
import '../models/activity.dart';
import '../models/activity_actual.dart';
import '../models/activity_actual_ext.dart';
import '../dto/partner_info.dart';
import '../models/finalization_notice.dart';
import '../models/training.dart';
import '../models/training_feedback.dart';
import 'api_service.dart';
import 'app_event.dart';
import 'app_logger.dart';
import 'authenticated_api_service.dart';
import 'secure_storage_service.dart';

/// Thrown when the backend reports a generation failure via an SSE error event.
/// [retryable] is false for deterministic client-side rejections
/// that would fail identically on every retry.
class TrainingGenerationException implements Exception {
  final String message;
  final bool retryable;
  final String? code;
  const TrainingGenerationException(this.message, {this.retryable = true, this.code});

  @override
  String toString() => 'TrainingGenerationException: $message';
}

/// Thrown inside the service when the user cancels an in-flight
/// generation: the SSE subscription is dropped (which closes the
/// connection and abandons the generation server-side) and the
/// pending request completes with this instead of a result.
class GenerationCancelledException implements Exception {
  const GenerationCancelledException();

  @override
  String toString() => 'GenerationCancelledException';
}

/// Internal control flow for the reattach poll: the training
/// list answered 401, so the poll ends at once.
class _PollUnauthorized implements Exception {
  const _PollUnauthorized();
}

class TrainingService {
  /// SSE error codes worth retrying. Any other explicit code is a
  /// deterministic rejection; an absent code means a legacy backend, which
  /// keeps the previous always-retry behavior.
  static const _retryableErrorCodes = {'malformed_training'};

  /// Reports whether an SSE error event carrying [code] is worth retrying.
  static bool isRetryableErrorCode(String? code) =>
      code == null || code.isEmpty || _retryableErrorCodes.contains(code);

  final AuthenticatedApiService _apiService;
  final void Function(AppEvent)? emitEvent;

  /// The in-flight generation's SSE subscription and completer, held so
  /// [cancelGeneration] can drop the stream and fail the pending call.
  StreamSubscription<SSEEvent>? _activeGenerationSub;
  Completer<Training?>? _activeGenerationCompleter;
  bool _generationCancelled = false;

  /// True while [generateTraining] is in its poll phase (the stream
  /// dropped and the client is waiting for the training to land):
  /// there is no subscription then, but the generation is still
  /// running server-side, so a cancel must still hit the endpoint.
  bool _isPolling = false;

  /// Status code reported for a user-cancelled generation, mirroring
  /// the backend's 499 so callers can tell a cancel from a failure.
  static const int cancelledStatusCode = 499;

  /// Status code of a generation refused because one is already in
  /// flight for the user (backend 409 `generation_in_progress`).
  static const int generationInProgressStatusCode = 409;

  /// Poll cadence and timeout for the reattach phase (ratified
  /// A-005, revised when the decision model became LLM-backed):
  /// one generation attempt measures about 100 s, the backend
  /// loop-back budget is 150 s, and a served generation lands by
  /// about 300 s in the worst judged path. The soft timeout sits
  /// past that; while the backend declares the generation still
  /// in progress the poll extends to the hard timeout instead of
  /// declaring a failure the backend has not reached. The hard
  /// timeout is the never-infinite bound: past it the outcome is
  /// reported as a failure even if the backend still claims to
  /// be working.
  static const Duration pollInterval = Duration(seconds: 2);
  static const Duration pollTimeout = Duration(seconds: 360);
  static const Duration pollHardTimeout = Duration(seconds: 600);

  /// Cancels the in-flight generation, if any: the backend is told
  /// explicitly via POST /training/cancel (the only path that aborts
  /// a generation server-side since cycle 012), the SSE connection
  /// is closed, and the pending [generateTraining] call returns a
  /// cancelled response instead of retrying. Safe to call when
  /// nothing is generating: no endpoint call is fired then.
  void cancelGeneration() {
    _generationCancelled = true;
    if (_activeGenerationCompleter != null || _isPolling) {
      // fire-and-forget: the endpoint is idempotent (204 with
      // nothing in flight), so a failed call needs no handling
      unawaited(_cancelOnBackend());
    }
    final completer = _activeGenerationCompleter;
    if (completer != null && !completer.isCompleted) {
      completer.completeError(const GenerationCancelledException());
    }
    _activeGenerationSub?.cancel();
  }

  Future<void> _cancelOnBackend() async {
    try {
      await _apiService.post('/training/cancel');
    } catch (_) {
      // the generation already finished, or never started: nothing to do
    }
  }

  TrainingService({
    AuthenticatedApiService? apiService,
    SecureStorageService? storageService,
    this.emitEvent,
  }) : _apiService = apiService ??
            AuthenticatedApiService(storageService: storageService);

  Future<ApiResponse<Training>> generateTraining({
    int duration = 0,
    String gym = '',
    String? prompt,
    List<String>? equipment,
    List<String>? partners,
    bool? skipWarmupCooldown,
    bool disableGymPrompt = false,
    bool disableDefaultPrompt = false,
    String? methodology,
    List<String>? goals,
    List<String>? muscles,
    List<String>? stillSoreMuscles,
    String? type,
    void Function(int attempt)? onRetry,
    void Function(String step, FinalizationNotice? notice)? onStep,
    // fired once when the reattach poll learns from the backend
    // that the generation is still in progress past the dropped
    // stream, so the UI can say so instead of looking stuck
    void Function()? onStillGenerating,
    // reattach poll timing, injectable for tests; production uses the
    // ratified defaults (A-005) via [pollInterval]/[pollTimeout]
    Duration? pollIntervalOverride,
    Duration? pollTimeoutOverride,
    Duration? pollHardTimeoutOverride,
  }) async {
    // a non-empty prompt runs through the backend analyzer, which fills only
    // the tuning parameters left unset: everything rides in one body
    final body = <String, dynamic>{};
    body['duration'] = duration;
    body['gym'] = gym;
    if (prompt != null && prompt.isNotEmpty) body['prompt'] = prompt;
    if (equipment != null && equipment.isNotEmpty) body['equipment'] = equipment;
    if (partners != null && partners.isNotEmpty) body['partners'] = partners;
    if (skipWarmupCooldown == true) body['skipWarmupCooldown'] = true;
    if (disableGymPrompt) body['disableGymPrompt'] = true;
    if (disableDefaultPrompt) {
      body['disableDefaultPrompt'] = true;
    }
    if (methodology != null && methodology.isNotEmpty) body['methodology'] = methodology;
    if (goals != null && goals.isNotEmpty) body['goals'] = goals;
    if (muscles != null && muscles.isNotEmpty) body['muscles'] = muscles;
    // still-sore declaration (cycle 025): feedback, not a tuning
    // parameter; absent when the user selected nothing
    if (stillSoreMuscles != null && stillSoreMuscles.isNotEmpty) {
      body['stillSoreMuscles'] = stillSoreMuscles;
    }
    if (type != null && type.isNotEmpty) body['type'] = type;
    AppLogger.debug('[TrainingService] Generating training: ${body.keys.join(', ')}');

    const maxRetries = 2;
    _generationCancelled = false;

    // snapshot of the trainings known before this generation started:
    // a training UUID does not exist yet mid-generation, so the poll
    // detects the new one by exclusion (A-004). The request start
    // time is the fallback when the snapshot fetch itself fails.
    final requestStartedAt = DateTime.now();
    final knownIds = await _snapshotTrainingIds();
    final interval = pollIntervalOverride ?? pollInterval;
    final timeout = pollTimeoutOverride ?? pollTimeout;
    final hardTimeout = pollHardTimeoutOverride ?? pollHardTimeout;

    for (var attempt = 0; attempt <= maxRetries; attempt++) {
      if (_generationCancelled) {
        return ApiResponse.error('Generation cancelled', cancelledStatusCode);
      }
      // whether the attempt delivered any step event: a transport
      // failure after a step means the generation is running
      // server-side (poll); before any step it may never have arrived
      // (retry, the 409 guard makes a duplicate POST safe)
      var sawStep = false;
      try {
        final result = await _generateViaSSE(
          body,
          onStep: (step, notice) {
            sawStep = true;
            onStep?.call(step, notice);
          },
        );
        if (result != null) {
          emitEvent?.call(TrainingListChanged());
          return ApiResponse.success(result, 200);
        }
        // stream ended without a result: the generation may still be
        // running server-side — poll for the training, never a new POST
        AppLogger.warning('[TrainingService] SSE stream ended without result, polling for the training');
        return await _pollForTraining(
          knownIds,
          requestStartedAt,
          interval: interval,
          timeout: timeout,
          hardTimeout: hardTimeout,
          onStillGenerating: onStillGenerating,
        );
      } on GenerationCancelledException {
        // the user cancelled: never retry, never surface as a failure
        return ApiResponse.error('Generation cancelled', cancelledStatusCode);
      } on TrainingGenerationException catch (e) {
        if (e.code == 'cancelled') {
          // the backend abandoned the generation (connection dropped)
          return ApiResponse.error('Generation cancelled', cancelledStatusCode);
        }
        if (e.code == 'generation_in_progress') {
          // another generation is already running for this user:
          // deterministic, never retry
          AppLogger.error('[TrainingService] Generation already in progress');
          return ApiResponse.error('generation_in_progress', generationInProgressStatusCode);
        }
        if (!e.retryable) {
          // deterministic rejection: fail fast instead of
          // pointlessly retrying
          AppLogger.error('[TrainingService] Non-retryable error: ${e.message}');
          return ApiResponse.error(e.message, 422);
        }
        AppLogger.warning('[TrainingService] Retryable SSE error: ${e.message}');
      } catch (e) {
        if (sawStep) {
          // the stream broke mid-generation: same as a clean drop, poll
          AppLogger.warning('[TrainingService] SSE stream broke mid-generation, polling for the training');
          return await _pollForTraining(
            knownIds,
            requestStartedAt,
            interval: interval,
            timeout: timeout,
            hardTimeout: hardTimeout,
            onStillGenerating: onStillGenerating,
          );
        }
        AppLogger.warning('[TrainingService] SSE attempt failed: $e');
      }

      if (attempt < maxRetries) {
        AppLogger.warning('[TrainingService] Retrying (attempt ${attempt + 1})');
        onRetry?.call(attempt + 1);
        await Future.delayed(const Duration(seconds: 3));
      }
    }

    return ApiResponse.error('Failed to generate training after retries', 500);
  }

  /// IDs of the trainings known before the generation started, for the
  /// reattach poll. Null when the snapshot fetch failed: the poll then
  /// matches on creation time instead. A failed snapshot must never
  /// fail the generation itself.
  Future<Set<String>?> _snapshotTrainingIds() async {
    try {
      final response = await getTrainings();
      if (!response.isSuccess || response.data == null) return null;
      return response.data!.map((t) => t.id).toSet();
    } catch (_) {
      return null;
    }
  }

  /// Asks the backend whether a generation is still in flight
  /// for this user. True/false is the backend's declared state;
  /// null means the state is unknown (an older backend without
  /// the endpoint, or a failed fetch) and the poll falls back to
  /// its timeout alone.
  Future<bool?> _generationInProgress() async {
    try {
      final response = await _apiService.get('/training/generation-status');
      if (!response.isSuccess || response.data == null) return null;
      final inProgress = response.data!['in_progress'];
      return inProgress is bool ? inProgress : null;
    } catch (_) {
      return null;
    }
  }

  /// Polls GET /training until a training this generation produced
  /// appears: one whose id was not in [knownIds] (or, when the
  /// snapshot failed, created after [requestStartedAt]). A 401 ends
  /// the poll at once. The backend generation state decides the
  /// wait: while it declares the generation in progress the poll
  /// keeps waiting (past [timeout], up to [hardTimeout]) and
  /// reports [onStillGenerating] once, instead of declaring a
  /// failure the backend has not reached; when it declares no
  /// generation in progress and no training landed, the outcome
  /// is known and the poll errors at once. With the state unknown
  /// the soft [timeout] alone bounds the wait. Every error path
  /// returns with no new POST.
  Future<ApiResponse<Training>> _pollForTraining(
    Set<String>? knownIds,
    DateTime requestStartedAt, {
    required Duration interval,
    required Duration timeout,
    required Duration hardTimeout,
    void Function()? onStillGenerating,
  }) async {
    _isPolling = true;
    try {
      final pollStartedAt = DateTime.now();
      var deadline = pollStartedAt.add(timeout);
      final hardDeadline = pollStartedAt.add(hardTimeout);
      var stillGeneratingReported = false;

      Future<Training?> landedTraining() async {
        ApiResponse<List<Training>>? list;
        try {
          list = await getTrainings();
        } catch (_) {
          // fetch failure: keep polling, the training may still land
          return null;
        }
        if (list.statusCode == 401) {
          throw const _PollUnauthorized();
        }
        if (list.isSuccess && list.data != null) {
          for (final training in list.data!) {
            final isNew = knownIds != null
                ? !knownIds.contains(training.id)
                : training.createdAt.isAfter(requestStartedAt);
            if (isNew) return training;
          }
        }
        return null;
      }

      Future<ApiResponse<Training>?> landedResponse() async {
        Training? landed;
        try {
          landed = await landedTraining();
        } on _PollUnauthorized {
          return ApiResponse.error('Not authenticated', 401);
        }
        if (landed == null) return null;
        AppLogger.info('[TrainingService] Reattached to training ${landed.id}');
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(landed, 200);
      }

      while (true) {
        if (_generationCancelled) {
          return ApiResponse.error('Generation cancelled', cancelledStatusCode);
        }
        final landed = await landedResponse();
        if (landed != null) return landed;

        final inProgress = await _generationInProgress();
        if (inProgress == true) {
          // the backend is still working: extend the wait to
          // the hard bound and say so once, never a premature
          // failure while the generation runs
          deadline = hardDeadline;
          if (!stillGeneratingReported) {
            stillGeneratingReported = true;
            AppLogger.info('[TrainingService] Backend still generating, keeping the poll open');
            onStillGenerating?.call();
          }
        } else if (inProgress == false) {
          // known outcome: the generation ended and no training
          // landed (one last list check closes the race with a
          // training persisted between the two fetches)
          final lastCheck = await landedResponse();
          if (lastCheck != null) return lastCheck;
          AppLogger.warning('[TrainingService] Generation ended without a training');
          return ApiResponse.error('Failed to generate training after retries', 500);
        }
        if (DateTime.now().isAfter(deadline)) {
          AppLogger.warning('[TrainingService] Poll timed out waiting for the training');
          return ApiResponse.error('Failed to generate training after retries', 500);
        }
        await Future.delayed(interval);
      }
    } finally {
      _isPolling = false;
    }
  }

  /// streams SSE events from POST /training, calls onStep for each step event,
  /// returns the training on "done", throws [TrainingGenerationException] on
  /// "error", returns null when the stream ends without a result.
  Future<Training?> _generateViaSSE(
    Map<String, dynamic> body, {
    void Function(String step, FinalizationNotice? notice)? onStep,
  }) async {
    final completer = Completer<Training?>();
    late final StreamSubscription<SSEEvent> sub;
    sub = _apiService.postSSE('/training', body: body).listen(
      (event) {
        switch (event.event) {
          case 'step':
            final step = event.data['step'] as String?;
            if (step != null) {
              AppLogger.debug('[TrainingService] SSE step: $step');
              onStep?.call(
                step,
                FinalizationNotice.fromJson(event.data['notice']),
              );
            }
          case 'done':
            final training = Training.fromJson(event.data);
            AppLogger.info('[TrainingService] Generated training: ${training.id}');
            if (!completer.isCompleted) completer.complete(training);
          case 'error':
            final msg = event.data['error'] as String? ?? 'Unknown error';
            final code = event.data['code'] as String?;
            if (!completer.isCompleted) {
              completer.completeError(
                TrainingGenerationException(msg, retryable: isRetryableErrorCode(code), code: code),
              );
            }
        }
      },
      onError: (Object e) {
        if (!completer.isCompleted) completer.completeError(e);
      },
      onDone: () {
        // stream ended without a result: transient, the caller retries
        if (!completer.isCompleted) completer.complete(null);
      },
    );
    _activeGenerationSub = sub;
    _activeGenerationCompleter = completer;
    try {
      return await completer.future;
    } finally {
      if (identical(_activeGenerationSub, sub)) _activeGenerationSub = null;
      if (identical(_activeGenerationCompleter, completer)) _activeGenerationCompleter = null;
      await sub.cancel();
    }
  }

  Future<ApiResponse<List<Training>>> getTrainings() async {
    AppLogger.debug('[TrainingService] Fetching trainings');

    final response = await _apiService.get('/training');

    if (response.isSuccess && response.data != null) {
      try {
        final trainingsJson = response.data!['trainings'] as List;
        final trainings = trainingsJson.map((json) => Training.fromJson(json)).toList();
        AppLogger.info('[TrainingService] Fetched ${trainings.length} trainings');
        return ApiResponse.success(trainings, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse trainings', e);
        return ApiResponse.error('Failed to parse trainings', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to fetch trainings: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to fetch trainings',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<String>> deleteTraining(String trainingId) async {
    AppLogger.debug('[TrainingService] Deleting training: $trainingId');

    final response = await _apiService.delete('/training/$trainingId');

    if (response.isSuccess) {
      final message = response.data?['message'] as String? ?? 'Training deleted';
      AppLogger.info('[TrainingService] Deleted training: $trainingId');
      emitEvent?.call(TrainingListChanged());
      return ApiResponse.success(message, response.statusCode);
    } else {
      AppLogger.error('[TrainingService] Failed to delete training: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to delete training',
        response.statusCode,
      );
    }
  }

  /// Per-muscle feedback fields (cycle 025) ride the feedback
  /// object: a null field stays out of the body (the backend
  /// leaves the stored value untouched), a non-null one — empty
  /// included — replaces it, so an explicit clear survives.
  static void _addMuscleFeedback(
    Map<String, dynamic> body,
    TrainingFeedback feedback,
  ) {
    if (feedback.muscleChallenge != null) {
      body['muscleChallenge'] = feedback.muscleChallenge;
    }
    if (feedback.jointPainMuscles != null) {
      body['jointPainMuscles'] = feedback.jointPainMuscles;
    }
  }

  Future<ApiResponse<Training>> completeTraining(
    String trainingId, {
    TrainingFeedback? feedback,
    Map<String, String>? activityFeedback,
    Map<String, ActivityActual>? activityActuals,
    List<String>? activityReports,
    int? completedIn,
  }) async {
    AppLogger.debug('[TrainingService] Completing training: $trainingId');

    final body = <String, dynamic>{};
    if (feedback != null) {
      body['quality'] = feedback.quality;
      body['qualityReason'] = feedback.qualityReason;
      body['message'] = feedback.message;
      _addMuscleFeedback(body, feedback);
    }
    if (activityFeedback != null && activityFeedback.isNotEmpty) {
      body['activityFeedback'] = activityFeedback;
    }
    if (activityActuals != null) {
      body['activityActuals'] = activityActuals.map((key, value) => MapEntry(key, value.toApiJson()));
    }
    if (activityReports != null && activityReports.isNotEmpty) {
      body['activityReports'] = activityReports;
    }
    if (completedIn != null) {
      body['completedIn'] = completedIn;
    }

    final response = await _apiService.post('/training/complete/$trainingId', body: body.isNotEmpty ? body : null);

    if (response.isSuccess && response.data != null) {
      try {
        final training = Training.fromJson(response.data!['training']);
        AppLogger.info('[TrainingService] Completed training: $trainingId');
        emitEvent?.call(TrainingCompleted(trainingId));
        return ApiResponse.success(training, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse completed training', e);
        return ApiResponse.error('Failed to parse completed training', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to complete training: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to complete training',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Training>> updateFeedback(
    String trainingId, {
    TrainingFeedback? feedback,
    Map<String, String>? activityFeedback,
    Map<String, ActivityActual>? activityActuals,
    int? completedIn,
  }) async {
    AppLogger.debug('[TrainingService] Updating feedback for training: $trainingId');

    final body = <String, dynamic>{};
    if (feedback != null) {
      body['quality'] = feedback.quality;
      body['qualityReason'] = feedback.qualityReason;
      body['message'] = feedback.message;
      _addMuscleFeedback(body, feedback);
    }
    if (activityFeedback != null) {
      body['activityFeedback'] = activityFeedback;
    }
    if (activityActuals != null) {
      body['activityActuals'] = activityActuals.map((key, value) => MapEntry(key, value.toApiJson()));
    }
    if (completedIn != null) {
      body['completedIn'] = completedIn;
    }

    final response = await _apiService.put('/training/feedback/$trainingId', body: body);

    if (response.isSuccess && response.data != null) {
      try {
        final training = Training.fromJson(response.data!['training']);
        AppLogger.info('[TrainingService] Updated feedback for training: $trainingId');
        emitEvent?.call(FeedbackSubmitted(trainingId));
        return ApiResponse.success(training, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse updated training', e);
        return ApiResponse.error('Failed to parse updated training', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to update feedback: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to update feedback',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<TrainingFeedback?>> getUserFeedback(String trainingId) async {
    final response = await _apiService.get('/training/feedback/$trainingId');

    if (response.isSuccess && response.data != null) {
      try {
        return ApiResponse.success(TrainingFeedback.fromJson(response.data!), response.statusCode);
      } catch (e) {
        return ApiResponse.error('Failed to parse feedback', response.statusCode);
      }
    }
    // 404 = no feedback yet, not an error
    if (response.statusCode == 404) {
      return ApiResponse.success(null, response.statusCode);
    }
    return ApiResponse.error(response.error ?? 'Failed to fetch feedback', response.statusCode);
  }

  /// fetch linked health exercise session for a training (HR samples, avg/max, zones)
  Future<ApiResponse<Map<String, dynamic>?>> getHealthSession(String trainingId) async {
    final response = await _apiService.get('/health/session/$trainingId');
    if (response.isSuccess && response.data != null) {
      return ApiResponse.success(response.data, response.statusCode);
    }
    // 404 = no linked session
    if (response.statusCode == 404) {
      return ApiResponse.success(null, response.statusCode);
    }
    return ApiResponse.error(response.error ?? 'Failed to fetch health session', response.statusCode);
  }

  /// fetch last 7 days of health metrics + unlinked exercise sessions
  Future<ApiResponse<Map<String, dynamic>>> getHealthDaily() async {
    final response = await _apiService.get('/health/daily');
    if (response.isSuccess && response.data != null) {
      return ApiResponse.success(response.data!, response.statusCode);
    }
    return ApiResponse.error(response.error ?? 'Failed to fetch health daily', response.statusCode);
  }

  /// daily training-readiness hint. a 404 (no recovery data available) is not
  /// an error for the caller: it simply means the hint must stay hidden.
  Future<ApiResponse<Map<String, dynamic>?>> getReadinessToday({bool force = false}) async {
    final response = await _apiService.get('/health/readiness/today${force ? '?refresh=1' : ''}');
    if (response.isSuccess) {
      return ApiResponse.success(response.data, response.statusCode);
    }
    if (response.statusCode == 404) {
      return ApiResponse.success(null, response.statusCode);
    }
    return ApiResponse.error(response.error ?? 'Failed to fetch readiness', response.statusCode);
  }

  Future<ApiResponse<String>> addPartner(String trainingId, String partner) async {
    AppLogger.debug('[TrainingService] Adding partner to training: $trainingId');

    final response = await _apiService.post(
      '/training/partner/$trainingId',
      body: {'partner': partner},
    );

    if (response.isSuccess) {
      final message = response.data?['message'] as String? ?? 'Partner added';
      AppLogger.info('[TrainingService] Added partner to training: $trainingId');
      return ApiResponse.success(message, response.statusCode);
    } else {
      AppLogger.error('[TrainingService] Failed to add partner: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to add partner',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Training>> copyTraining(String trainingId, String target) async {
    AppLogger.debug('[TrainingService] Copying training: $trainingId to $target');

    final response = await _apiService.post(
      '/training/copy/$trainingId',
      body: {'target': target},
    );

    if (response.isSuccess && response.data != null) {
      try {
        final training = Training.fromJson(response.data!);
        AppLogger.info('[TrainingService] Copied training: $trainingId');
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(training, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse copied training', e);
        return ApiResponse.error('Failed to parse copied training', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to copy training: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to copy training',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Training>> refineTraining(String trainingId, String critique) async {
    AppLogger.debug('[TrainingService] Refining training: $trainingId');

    final response = await _apiService.post(
      '/training/refine/$trainingId',
      body: {'critique': critique},
    );

    if (response.isSuccess && response.data != null) {
      try {
        final training = Training.fromJson(response.data!);
        AppLogger.info('[TrainingService] Refined training: $trainingId');
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(training, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse refined training', e);
        return ApiResponse.error('Failed to parse refined training', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to refine training: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to refine training',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<List<PartnerInfo>>> getPartners(String trainingId) async {
    AppLogger.debug('[TrainingService] Fetching partners for training: $trainingId');

    final response = await _apiService.get('/training/partners/$trainingId');

    if (response.isSuccess && response.data != null) {
      try {
        final partnersJson = response.data!['partners'] as List;
        final partners = partnersJson.map((json) => PartnerInfo.fromJson(json)).toList();
        AppLogger.info('[TrainingService] Fetched ${partners.length} partners');
        return ApiResponse.success(partners, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse partners', e);
        return ApiResponse.error('Failed to parse partners', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to fetch partners: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to fetch partners',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<void>> createReport(String trainingId, String content) async {
    AppLogger.debug('[TrainingService] Creating report for training: $trainingId');

    final response = await _apiService.post('/report', body: {
      'training_id': trainingId,
      'content': content,
    });

    if (response.isSuccess) {
      AppLogger.info('[TrainingService] Created report for training: $trainingId');
      return ApiResponse.success(null, response.statusCode);
    } else {
      AppLogger.error('[TrainingService] Failed to create report: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to create report',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Activity>> shuffleActivity(String activityId) async {
    AppLogger.debug('[TrainingService] Shuffling activity: $activityId');

    final response = await _apiService.post('/activity/shuffle/$activityId');

    if (response.isSuccess && response.data != null) {
      try {
        final activity = Activity.fromJson(response.data!);
        AppLogger.info('[TrainingService] Shuffled activity: $activityId');
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(activity, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse shuffled activity', e);
        return ApiResponse.error('Failed to parse shuffled activity', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to shuffle activity: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to shuffle activity',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Activity>> swapActivity(
    String activityId,
    String exerciseId,
  ) async {
    AppLogger.debug('[TrainingService] Swapping activity: $activityId');

    final response = await _apiService.post(
      '/activity/swap/$activityId',
      body: {'exercise_id': exerciseId},
    );

    if (response.isSuccess && response.data != null) {
      try {
        final activity = Activity.fromJson(response.data!);
        AppLogger.info('[TrainingService] Swapped activity: $activityId');
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(activity, response.statusCode);
      } catch (e) {
        AppLogger.error('[TrainingService] failed to parse swapped activity', e);
        return ApiResponse.error('Failed to parse swapped activity', response.statusCode);
      }
    } else {
      AppLogger.error('[TrainingService] Failed to swap activity: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to swap activity',
        response.statusCode,
      );
    }
  }

  Future<ApiResponse<Map<String, String>>> shareTraining(String trainingId) async {
    final response = await _apiService.post('/training/share/$trainingId');
    if (response.isSuccess && response.data != null) {
      try {
        return ApiResponse.success({
          'token': response.data!['token'] as String,
          'url': response.data!['url'] as String,
        }, response.statusCode);
      } catch (e) {
        return ApiResponse.error('Failed to parse share link', response.statusCode);
      }
    }
    return ApiResponse.error(response.error ?? 'Failed to share training', response.statusCode);
  }

  Future<ApiResponse<Training>> claimSharedTraining(String token) async {
    final response = await _apiService.post('/training/shared/$token/claim');
    if (response.isSuccess && response.data != null) {
      try {
        final training = Training.fromJson(response.data!);
        emitEvent?.call(TrainingListChanged());
        return ApiResponse.success(training, response.statusCode);
      } catch (e) {
        return ApiResponse.error('Failed to parse claimed training', response.statusCode);
      }
    }
    return ApiResponse.error(response.error ?? 'Failed to claim training', response.statusCode);
  }
}
