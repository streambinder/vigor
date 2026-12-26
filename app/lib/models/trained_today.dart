import 'flow_session.dart';
import 'week_progress.dart';

/// Whether the user already trained today, for the Home well-done
/// state. The weekly target's completed days already union internal
/// sessions and valid external sessions (backend contract), so today
/// in that list covers both; a flow session completed today counts
/// too, derived here from the flow list the app already fetches.
/// A week progress from another week never counts: its day indexes
/// belong to that week, not to today.
bool hasTrainedToday({
  WeekProgress? currentWeek,
  List<FlowSession>? flowSessions,
  DateTime? now,
}) {
  final today = (now ?? DateTime.now()).toLocal();
  if (currentWeek != null && _isCurrentWeek(currentWeek.weekStart, today)) {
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

bool _isCurrentWeek(DateTime weekStart, DateTime today) {
  final start = weekStart.toLocal();
  final monday = DateTime(today.year, today.month, today.day - today.weekday + 1);
  return start.year == monday.year &&
      start.month == monday.month &&
      start.day == monday.day;
}
