import 'flow_session.dart';
import 'week_progress.dart';

/// Whether the user already trained today, for the Home well-done
/// state. The weekly target's completed days already union internal
/// sessions and valid external sessions (backend contract), so today
/// in that list covers both; a flow session completed today counts
/// too, derived here from the flow list the app already fetches.
/// The weekly window rolls (cycle 040): a window that does not
/// contain today never counts, because its day indexes belong to
/// other days.
bool hasTrainedToday({
  WeekProgress? currentWeek,
  List<FlowSession>? flowSessions,
  DateTime? now,
}) {
  final today = (now ?? DateTime.now()).toLocal();
  if (currentWeek != null && _windowContains(currentWeek.weekStart, today)) {
    if (currentWeek.completedDays.contains(today.weekday - 1)) return true;
  }
  for (final session in flowSessions ?? const <FlowSession>[]) {
    final completedAt = session.completedAt?.toLocal();
    if (completedAt != null &&
        completedAt.year == today.year &&
        completedAt.month == today.month &&
        completedAt.day == today.day) {
      return true;
    }
  }
  return false;
}

bool _windowContains(DateTime weekStart, DateTime today) {
  final start = weekStart.toLocal();
  // UTC dates: local midnights shift by an hour at DST changes
  final first = DateTime.utc(start.year, start.month, start.day);
  final day = DateTime.utc(today.year, today.month, today.day);
  final offset = day.difference(first).inDays;
  return offset >= 0 && offset < 7;
}
