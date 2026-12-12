import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/services/api_service.dart';
import 'package:vigor/services/authenticated_api_service.dart';
import 'package:vigor/services/training_service.dart';

/// Scripted api service for the reattach tests: the SSE stream is a
/// controller the test drives, GET /training answers from a list the
/// test scripts, POST /training/cancel is recorded.
class _ScriptedApiService extends AuthenticatedApiService {
  int sseCalls = 0;
  int cancelCalls = 0;
  int getCalls = 0;
  final StreamController<SSEEvent> controller = StreamController<SSEEvent>();

  /// Trainings GET /training returns, in call order; when exhausted,
  /// the last list is repeated.
  final List<List<Map<String, dynamic>>> trainingLists = [];

  /// Fail the first GET (the snapshot): the poll then matches the new
  /// training by creation time instead of by id exclusion.
  bool failFirstGet = false;

  /// Answer every GET after the first with a training created right
  /// now, for the snapshot-failure test.
  bool serveNewTraining = false;

  @override
  Stream<SSEEvent> postSSE(String endpoint, {Map<String, dynamic>? body}) {
    sseCalls++;
    return controller.stream;
  }

  @override
  Future<ApiResponse<Map<String, dynamic>>> get(String endpoint) async {
    getCalls++;
    if (failFirstGet && getCalls == 1) throw StateError('snapshot failed');
    if (serveNewTraining) {
      return ApiResponse.success(
        {'trainings': [_trainingJson('t-new')]},
        200,
      );
    }
    final index = getCalls - 1;
    final list = trainingLists.isEmpty
        ? <Map<String, dynamic>>[]
        : trainingLists[index < trainingLists.length ? index : trainingLists.length - 1];
    return ApiResponse.success({'trainings': list}, 200);
  }

  @override
  Future<ApiResponse<Map<String, dynamic>>> post(
    String endpoint, {
    Map<String, dynamic>? body,
  }) async {
    if (endpoint == '/training/cancel') cancelCalls++;
    return ApiResponse.success({}, 200);
  }
}

Map<String, dynamic> _trainingJson(String id) => {
      'id': id,
      'duration': 30,
      'created_at': DateTime.now().toUtc().toIso8601String(),
      'has_health_session': false,
    };

void main() {
  test('a dropped stream polls for the training instead of a new POST',
      () async {
    final api = _ScriptedApiService();
    final service = TrainingService(apiService: api);
    api.trainingLists.add([]);
    api.trainingLists.add([_trainingJson('t-new')]);

    final future = service.generateTraining(
      duration: 30,
      pollIntervalOverride: const Duration(milliseconds: 10),
      pollTimeoutOverride: const Duration(seconds: 5),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(api.sseCalls, 1);

    // the app goes to the background: the stream drops with no result
    await api.controller.close();
    final response = await future;

    expect(response.isSuccess, isTrue);
    expect(response.data!.id, 't-new');
    // exactly one SSE call: no second POST was started
    expect(api.sseCalls, 1);
    expect(api.cancelCalls, 0);
  });

  test('a generation_in_progress error is returned at once, never retried',
      () async {
    final api = _ScriptedApiService();
    final service = TrainingService(apiService: api);

    final future = service.generateTraining(duration: 30);
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(api.sseCalls, 1);

    api.controller.add(SSEEvent('error', {
      'error': 'generation_in_progress',
      'code': 'generation_in_progress',
    }));
    final response = await future;

    expect(response.isSuccess, isFalse);
    expect(response.statusCode, TrainingService.generationInProgressStatusCode);
    expect(response.error, 'generation_in_progress');
    expect(api.sseCalls, 1);
    // the poll never started: no training list was fetched after the snapshot
    expect(api.getCalls, 1);

    await api.controller.close();
  });

  test('cancelling during the poll aborts it and calls the endpoint',
      () async {
    final api = _ScriptedApiService();
    final service = TrainingService(apiService: api);
    api.trainingLists.add([]);

    final future = service.generateTraining(
      duration: 30,
      pollIntervalOverride: const Duration(milliseconds: 10),
      pollTimeoutOverride: const Duration(seconds: 30),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(api.sseCalls, 1);

    await api.controller.close();
    // let the poll start, then cancel
    await Future<void>.delayed(const Duration(milliseconds: 50));
    service.cancelGeneration();
    final response = await future;

    expect(response.isSuccess, isFalse);
    expect(response.statusCode, TrainingService.cancelledStatusCode);
    expect(api.sseCalls, 1);
    expect(api.cancelCalls, 1);
  });

  test('a poll timeout errors without starting a new generation', () async {
    final api = _ScriptedApiService();
    final service = TrainingService(apiService: api);
    api.trainingLists.add([]);

    final future = service.generateTraining(
      duration: 30,
      pollIntervalOverride: const Duration(milliseconds: 10),
      pollTimeoutOverride: const Duration(milliseconds: 100),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    await api.controller.close();
    final response = await future;

    expect(response.isSuccess, isFalse);
    expect(response.statusCode, 500);
    expect(api.sseCalls, 1);
    expect(api.getCalls, greaterThan(1));
  });

  test('when the snapshot fails, the poll matches by creation time',
      () async {
    final api = _ScriptedApiService();
    api.failFirstGet = true;
    final service = TrainingService(apiService: api);

    final future = service.generateTraining(
      duration: 30,
      pollIntervalOverride: const Duration(milliseconds: 10),
      pollTimeoutOverride: const Duration(seconds: 5),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    expect(api.sseCalls, 1);

    api.serveNewTraining = true;
    await api.controller.close();
    final response = await future;

    expect(response.isSuccess, isTrue);
    expect(response.data!.id, 't-new');
    expect(api.sseCalls, 1);
  });
}
