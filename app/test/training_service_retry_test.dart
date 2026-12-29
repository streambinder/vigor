import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/services/training_service.dart';

void main() {
  test('absent code keeps the legacy always-retry behavior', () {
    expect(TrainingService.isRetryableErrorCode(null), isTrue);
    expect(TrainingService.isRetryableErrorCode(''), isTrue);
  });

  test('malformed training is retryable', () {
    expect(TrainingService.isRetryableErrorCode('malformed_training'), isTrue);
  });

  test('deterministic rejections are not retried', () {
    expect(
      TrainingService.isRetryableErrorCode('invalid_exercise_type'),
      isFalse,
    );
    expect(TrainingService.isRetryableErrorCode('some_future_code'), isFalse);
  });

  test('generation_in_progress is not retryable', () {
    expect(
      TrainingService.isRetryableErrorCode('generation_in_progress'),
      isFalse,
    );
  });

  test('non-retryable exception carries its message', () {
    const e = TrainingGenerationException(
      'invalid exercise type',
      retryable: false,
    );
    expect(e.retryable, isFalse);
    expect(e.message, 'invalid exercise type');
  });
}
