import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/models/flow_session.dart';
import 'package:vigor/models/trained_today.dart';
import 'package:vigor/models/week_progress.dart';

// Wednesday 2026-12-23, week starting Monday 2026-12-21: today is
// day index 2 in the backend completed-days contract (0=Mon).
final _now = DateTime(2026, 12, 23, 18);

WeekProgress _week({
  DateTime? weekStart,
  List<int> completedDays = const [],
}) => WeekProgress(
  weekStart: weekStart ?? DateTime(2026, 12, 21),
  daysCompleted: completedDays.length,
  daysRemaining: 4,
  methodologiesUsed: const [],
  avgDurationMins: 0,
  completedDays: completedDays,
  externalDays: const [],
);

FlowSession _flow({DateTime? completedAt}) => FlowSession(
  id: 'flow-1',
  name: 'Flow',
  description: '',
  duration: 600,
  muscles: const [],
  request: '',
  references: const [],
  factIndices: const [],
  poses: const [],
  completedAt: completedAt,
  createdAt: DateTime(2026, 12, 23, 9),
  updatedAt: DateTime(2026, 12, 23, 9),
  userId: 'user-1',
);

void main() {
  group('hasTrainedToday', () {
    test('today in completed days counts, internal or external', () {
      // completedDays already unions internal and valid external
      // sessions on the backend
      expect(
        hasTrainedToday(currentWeek: _week(completedDays: [0, 2]), now: _now),
        isTrue,
      );
    });

    test('other completed days do not count', () {
      expect(
        hasTrainedToday(currentWeek: _week(completedDays: [0, 1]), now: _now),
        isFalse,
      );
      expect(hasTrainedToday(currentWeek: _week(), now: _now), isFalse);
    });

    test('a stale week never counts for today', () {
      expect(
        hasTrainedToday(
          currentWeek: _week(
            weekStart: DateTime(2026, 12, 14),
            completedDays: [2],
          ),
          now: _now,
        ),
        isFalse,
      );
    });

    test('sunday is day index 6 of the same week', () {
      final sunday = DateTime(2026, 12, 27, 10);
      expect(
        hasTrainedToday(currentWeek: _week(completedDays: [6]), now: sunday),
        isTrue,
      );
      expect(
        hasTrainedToday(currentWeek: _week(completedDays: [5]), now: sunday),
        isFalse,
      );
    });

    test('a flow completed today counts as trained', () {
      expect(
        hasTrainedToday(
          flowSessions: [_flow(completedAt: DateTime(2026, 12, 23, 7, 30))],
          now: _now,
        ),
        isTrue,
      );
    });

    test('a flow completed another day, or not completed, does not', () {
      expect(
        hasTrainedToday(
          flowSessions: [_flow(completedAt: DateTime(2026, 12, 22, 23, 59))],
          now: _now,
        ),
        isFalse,
      );
      expect(hasTrainedToday(flowSessions: [_flow()], now: _now), isFalse);
    });

    test('no data means not trained', () {
      expect(hasTrainedToday(now: _now), isFalse);
      expect(hasTrainedToday(flowSessions: const [], now: _now), isFalse);
    });
  });
}
