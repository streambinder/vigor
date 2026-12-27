import '../dto/exercise_catalog_item.dart';
import '../dto/get_exercise_catalog_response.dart';
import '../dto/get_schede_response.dart';
import '../dto/post_scheda_generate_request.dart';
import '../dto/post_scheda_generate_response.dart';
import '../dto/post_scheda_request.dart';
import '../dto/post_scheda_response.dart';
import '../dto/put_scheda_request.dart';
import '../dto/put_scheda_response.dart';
import '../models/api_response.dart';
import '../models/scheda.dart';
import '../models/scheda_day.dart';
import 'app_event.dart';
import 'app_logger.dart';
import 'authenticated_api_service.dart';
import 'secure_storage_service.dart';

/// Trainer scheda library and fixed-scheda generation
/// (cycle 028). The template carries catalog IDs and user
/// prescription data only; resolution stays server-side.
class SchedaService {
  final AuthenticatedApiService _apiService;
  final void Function(AppEvent)? emitEvent;

  // the catalog is stable within a session: cache it so the
  // builder picker and name lookups do not refetch per open
  List<ExerciseCatalogItem>? _catalogCache;

  SchedaService({
    AuthenticatedApiService? apiService,
    SecureStorageService? storageService,
    this.emitEvent,
  }) : _apiService =
           apiService ??
           AuthenticatedApiService(storageService: storageService);

  Future<ApiResponse<List<Scheda>>> getSchede() async {
    final response = await _apiService.get('/scheda');
    if (response.isSuccess && response.data != null) {
      try {
        final schede = GetSchedeResponse.fromJson(response.data!).schede;
        AppLogger.info('[SchedaService] Fetched ${schede.length} schede');
        return ApiResponse.success(schede, response.statusCode);
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse schede', e);
        return ApiResponse.error('Failed to parse schede', response.statusCode);
      }
    }
    AppLogger.error(
      '[SchedaService] Failed to fetch schede: ${response.error}',
    );
    return ApiResponse.error(
      response.error ?? 'Failed to fetch schede',
      response.statusCode,
    );
  }

  Future<ApiResponse<Scheda>> getScheda(String id) async {
    final response = await _apiService.get('/scheda/$id');
    if (response.isSuccess && response.data != null) {
      try {
        return ApiResponse.success(
          Scheda.fromJson(response.data!),
          response.statusCode,
        );
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse scheda', e);
        return ApiResponse.error('Failed to parse scheda', response.statusCode);
      }
    }
    return ApiResponse.error(
      response.error ?? 'Failed to fetch scheda',
      response.statusCode,
    );
  }

  Future<ApiResponse<Scheda>> createScheda({
    required String name,
    required String gymId,
    required List<SchedaDay> days,
  }) async {
    final body = PostSchedaRequest(name: name, gymId: gymId, days: days);
    final response = await _apiService.post('/scheda', body: body.toJson());
    if (response.isSuccess && response.data != null) {
      try {
        final scheda = PostSchedaResponse.fromJson(response.data!).scheda;
        AppLogger.info('[SchedaService] Created scheda: ${scheda.name}');
        emitEvent?.call(SchedaListChanged());
        return ApiResponse.success(scheda, response.statusCode);
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse created scheda', e);
        return ApiResponse.error(
          'Failed to parse created scheda',
          response.statusCode,
        );
      }
    }
    AppLogger.error(
      '[SchedaService] Failed to create scheda: ${response.error}',
    );
    return ApiResponse.error(
      response.error ?? 'Failed to create scheda',
      response.statusCode,
    );
  }

  Future<ApiResponse<Scheda>> updateScheda({
    required String id,
    String? name,
    String? gymId,
    bool? archived,
    List<SchedaDay>? days,
  }) async {
    final body = PutSchedaRequest(
      name: name,
      gymId: gymId,
      archived: archived,
      days: days,
    );
    // omit nulls so a partial update (archive toggle) never
    // wipes the fields it does not carry
    final json = body.toJson()..removeWhere((_, value) => value == null);
    final response = await _apiService.put('/scheda/$id', body: json);
    if (response.isSuccess && response.data != null) {
      try {
        final scheda = PutSchedaResponse.fromJson(response.data!).scheda;
        AppLogger.info('[SchedaService] Updated scheda: ${scheda.name}');
        emitEvent?.call(SchedaListChanged());
        return ApiResponse.success(scheda, response.statusCode);
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse updated scheda', e);
        return ApiResponse.error(
          'Failed to parse updated scheda',
          response.statusCode,
        );
      }
    }
    AppLogger.error(
      '[SchedaService] Failed to update scheda: ${response.error}',
    );
    return ApiResponse.error(
      response.error ?? 'Failed to update scheda',
      response.statusCode,
    );
  }

  /// Resolves one scheda day into a training. A null [dayId]
  /// takes the proposed next day; the response carries either
  /// the training or a postpone proposal at very low readiness.
  Future<ApiResponse<PostSchedaGenerateResponse>> generateScheda({
    required String schedaId,
    String? dayId,
  }) async {
    final body = PostSchedaGenerateRequest(dayId: dayId);
    final json = body.toJson()..removeWhere((_, value) => value == null);
    final response = await _apiService.post(
      '/scheda/$schedaId/generate',
      body: json,
    );
    if (response.isSuccess && response.data != null) {
      try {
        final result = PostSchedaGenerateResponse.fromJson(response.data!);
        if (result.training != null) {
          emitEvent?.call(TrainingListChanged());
          emitEvent?.call(SchedaListChanged());
        }
        return ApiResponse.success(result, response.statusCode);
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse generation', e);
        return ApiResponse.error(
          'Failed to parse scheda generation',
          response.statusCode,
        );
      }
    }
    AppLogger.error(
      '[SchedaService] Failed to generate scheda: ${response.error}',
    );
    return ApiResponse.error(
      response.error ?? 'Failed to generate scheda training',
      response.statusCode,
    );
  }

  Future<ApiResponse<List<ExerciseCatalogItem>>> getCatalog({
    bool forceRefresh = false,
  }) async {
    final cached = _catalogCache;
    if (cached != null && !forceRefresh) {
      return ApiResponse.success(cached, 200);
    }
    final response = await _apiService.get('/exercises/catalog');
    if (response.isSuccess && response.data != null) {
      try {
        final exercises = GetExerciseCatalogResponse.fromJson(
          response.data!,
        ).exercises;
        _catalogCache = exercises;
        AppLogger.info(
          '[SchedaService] Fetched catalog: ${exercises.length} exercises',
        );
        return ApiResponse.success(exercises, response.statusCode);
      } catch (e) {
        AppLogger.error('[SchedaService] failed to parse catalog', e);
        return ApiResponse.error(
          'Failed to parse exercise catalog',
          response.statusCode,
        );
      }
    }
    AppLogger.error(
      '[SchedaService] Failed to fetch catalog: ${response.error}',
    );
    return ApiResponse.error(
      response.error ?? 'Failed to fetch exercise catalog',
      response.statusCode,
    );
  }
}
