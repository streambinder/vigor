import '../dto/exercise_catalog_item.dart';
import '../dto/get_exercises_response.dart';
import '../dto/get_plans_response.dart';
import '../dto/post_plan_generate_request.dart';
import '../dto/post_plan_generate_response.dart';
import '../dto/post_plan_request.dart';
import '../dto/post_claim_shared_plan_response.dart';
import '../dto/post_plan_response.dart';
import '../dto/post_share_plan_response.dart';
import '../dto/put_plan_request.dart';
import '../dto/put_plan_response.dart';
import '../models/api_response.dart';
import '../models/plan.dart';
import '../models/plan_day.dart';
import 'app_event.dart';
import 'app_logger.dart';
import 'authenticated_api_service.dart';
import 'secure_storage_service.dart';

/// Trainer plan library and fixed-plan generation
/// (cycle 028). The template carries catalog IDs and user
/// prescription data only; resolution stays server-side.
class PlanService {
  final AuthenticatedApiService _apiService;
  final void Function(AppEvent)? emitEvent;

  // the catalog is stable within a session: cache it so the
  // builder picker and name lookups do not refetch per open
  List<ExerciseCatalogItem>? _catalogCache;

  PlanService({
    AuthenticatedApiService? apiService,
    SecureStorageService? storageService,
    this.emitEvent,
  }) : _apiService =
           apiService ??
           AuthenticatedApiService(storageService: storageService);

  Future<ApiResponse<List<Plan>>> getPlans() async {
    final response = await _apiService.get('/plan');
    if (response.isSuccess && response.data != null) {
      try {
        final plans = GetPlansResponse.fromJson(response.data!).plans;
        AppLogger.info('[PlanService] Fetched ${plans.length} plans');
        return ApiResponse.success(plans, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse plans', e);
        return ApiResponse.error('Failed to parse plans', response.statusCode);
      }
    }
    AppLogger.error('[PlanService] Failed to fetch plans: ${response.error}');
    return ApiResponse.error(
      response.error ?? 'Failed to fetch plans',
      response.statusCode,
    );
  }

  Future<ApiResponse<Plan>> getPlan(String id) async {
    final response = await _apiService.get('/plan/$id');
    if (response.isSuccess && response.data != null) {
      try {
        return ApiResponse.success(
          Plan.fromJson(response.data!),
          response.statusCode,
        );
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse plan', e);
        return ApiResponse.error('Failed to parse plan', response.statusCode);
      }
    }
    return ApiResponse.error(
      response.error ?? 'Failed to fetch plan',
      response.statusCode,
    );
  }

  Future<ApiResponse<Plan>> createPlan({
    required String name,
    required List<PlanDay> days,
  }) async {
    final body = PostPlanRequest(name: name, days: days);
    final response = await _apiService.post('/plan', body: body.toJson());
    if (response.isSuccess && response.data != null) {
      try {
        final plan = PostPlanResponse.fromJson(response.data!).plan;
        AppLogger.info('[PlanService] Created plan: ${plan.name}');
        emitEvent?.call(PlanListChanged());
        return ApiResponse.success(plan, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse created plan', e);
        return ApiResponse.error(
          'Failed to parse created plan',
          response.statusCode,
        );
      }
    }
    AppLogger.error('[PlanService] Failed to create plan: ${response.error}');
    return ApiResponse.error(
      response.error ?? 'Failed to create plan',
      response.statusCode,
    );
  }

  Future<ApiResponse<Plan>> updatePlan({
    required String id,
    String? name,
    bool? archived,
    List<PlanDay>? days,
  }) async {
    final body = PutPlanRequest(name: name, archived: archived, days: days);
    // omit nulls so a partial update (archive toggle) never
    // wipes the fields it does not carry
    final json = body.toJson()..removeWhere((_, value) => value == null);
    final response = await _apiService.put('/plan/$id', body: json);
    if (response.isSuccess && response.data != null) {
      try {
        final plan = PutPlanResponse.fromJson(response.data!).plan;
        AppLogger.info('[PlanService] Updated plan: ${plan.name}');
        emitEvent?.call(PlanListChanged());
        return ApiResponse.success(plan, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse updated plan', e);
        return ApiResponse.error(
          'Failed to parse updated plan',
          response.statusCode,
        );
      }
    }
    AppLogger.error('[PlanService] Failed to update plan: ${response.error}');
    return ApiResponse.error(
      response.error ?? 'Failed to update plan',
      response.statusCode,
    );
  }

  /// Resolves one plan day into a training. A null [dayId]
  /// takes the proposed next day; the response carries either
  /// the training or a postpone proposal at very low readiness.
  Future<ApiResponse<PostPlanGenerateResponse>> generatePlan({
    required String planId,
    String? dayId,
    String? gymId,
  }) async {
    final body = PostPlanGenerateRequest(dayId: dayId, gymId: gymId);
    final json = body.toJson()..removeWhere((_, value) => value == null);
    final response = await _apiService.post(
      '/plan/$planId/generate',
      body: json,
    );
    if (response.isSuccess && response.data != null) {
      try {
        final result = PostPlanGenerateResponse.fromJson(response.data!);
        if (result.training != null) {
          emitEvent?.call(TrainingListChanged());
          emitEvent?.call(PlanListChanged());
        }
        return ApiResponse.success(result, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse generation', e);
        return ApiResponse.error(
          'Failed to parse plan generation',
          response.statusCode,
        );
      }
    }
    AppLogger.error('[PlanService] Failed to generate plan: ${response.error}');
    return ApiResponse.error(
      response.error ?? 'Failed to generate plan training',
      response.statusCode,
    );
  }

  /// Creates (or returns) the share link of a plan template.
  Future<ApiResponse<PostSharePlanResponse>> sharePlan(String id) async {
    final response = await _apiService.post('/plan/share/$id');
    if (response.isSuccess && response.data != null) {
      try {
        return ApiResponse.success(
          PostSharePlanResponse.fromJson(response.data!),
          response.statusCode,
        );
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse share link', e);
        return ApiResponse.error(
          'Failed to parse share link',
          response.statusCode,
        );
      }
    }
    return ApiResponse.error(
      response.error ?? 'Failed to share plan',
      response.statusCode,
    );
  }

  /// Imports a shared plan as an independent copy. Import
  /// asks nothing about gym: gym is not a plan property.
  Future<ApiResponse<Plan>> claimSharedPlan(String token) async {
    final response = await _apiService.post('/plan/shared/$token/claim');
    if (response.isSuccess && response.data != null) {
      try {
        final plan = PostClaimSharedPlanResponse.fromJson(response.data!).plan;
        emitEvent?.call(PlanListChanged());
        return ApiResponse.success(plan, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse imported plan', e);
        return ApiResponse.error(
          'Failed to parse imported plan',
          response.statusCode,
        );
      }
    }
    return ApiResponse.error(
      response.error ?? 'Failed to import plan',
      response.statusCode,
    );
  }

  Future<ApiResponse<List<ExerciseCatalogItem>>> getExercises({
    bool forceRefresh = false,
  }) async {
    final cached = _catalogCache;
    if (cached != null && !forceRefresh) {
      return ApiResponse.success(cached, 200);
    }
    final response = await _apiService.get('/exercise');
    if (response.isSuccess && response.data != null) {
      try {
        final exercises = GetExercisesResponse.fromJson(
          response.data!,
        ).exercises;
        _catalogCache = exercises;
        AppLogger.info(
          '[PlanService] Fetched catalog: ${exercises.length} exercises',
        );
        return ApiResponse.success(exercises, response.statusCode);
      } catch (e) {
        AppLogger.error('[PlanService] failed to parse catalog', e);
        return ApiResponse.error(
          'Failed to parse exercise catalog',
          response.statusCode,
        );
      }
    }
    AppLogger.error('[PlanService] Failed to fetch catalog: ${response.error}');
    return ApiResponse.error(
      response.error ?? 'Failed to fetch exercise catalog',
      response.statusCode,
    );
  }
}
