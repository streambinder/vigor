import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/models/finalization_notice.dart';

void main() {
  test('parses the SSE notice payload', () {
    final notice = FinalizationNotice.fromJson({
      'criterion': 'conflict_mitigation',
      'severity': 'blocker',
      'responsible_step': 'PROGRAM_LOAD',
      'restart_step': 'SELECT_EXERCISES',
      'attempt': 1,
      'next_attempt': 2,
    });
    expect(notice, isNotNull);
    expect(notice!.criterion, 'conflict_mitigation');
    expect(notice.severity, 'blocker');
    expect(notice.responsibleStep, 'PROGRAM_LOAD');
    expect(notice.restartStep, 'SELECT_EXERCISES');
    expect(notice.attempt, 1);
    expect(notice.nextAttempt, 2);
  });

  test('absent or malformed notice parses to null', () {
    expect(FinalizationNotice.fromJson(null), isNull);
    expect(FinalizationNotice.fromJson('nope'), isNull);
    expect(FinalizationNotice.fromJson({'criterion': 'copy_truth'}), isNull);
  });
}
