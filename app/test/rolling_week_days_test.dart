import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/models/rolling_week_days.dart';

// Cycle 040: the day row shows the rolling window oldest first,
// today last. Indexes are weekday indexes (0=Mon...6=Sun).
void main() {
  group('rollingWeekDayIndexes', () {
    test('monday is last, tuesday first', () {
      // Monday 2026-12-28: window Tuesday 22/12 to Monday 28/12
      expect(rollingWeekDayIndexes(DateTime(2026, 12, 28)), [
        1,
        2,
        3,
        4,
        5,
        6,
        0,
      ]);
    });

    test('wednesday is last, thursday first', () {
      // Wednesday 2026-12-23: window Thursday 17/12 to Wednesday 23/12
      expect(rollingWeekDayIndexes(DateTime(2026, 12, 23)), [
        3,
        4,
        5,
        6,
        0,
        1,
        2,
      ]);
    });

    test('sunday is last, monday first', () {
      // Sunday 2026-12-27: window Monday 21/12 to Sunday 27/12
      expect(rollingWeekDayIndexes(DateTime(2026, 12, 27)), [
        0,
        1,
        2,
        3,
        4,
        5,
        6,
      ]);
    });

    test('every weekday occurs once, today last', () {
      for (var day = 21; day <= 27; day++) {
        final today = DateTime(2026, 12, day);
        final order = rollingWeekDayIndexes(today);
        expect(order.toSet(), {0, 1, 2, 3, 4, 5, 6});
        expect(order.last, today.weekday - 1);
      }
    });
  });
}
