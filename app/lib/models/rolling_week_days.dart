/// Weekday indexes of the rolling 7-day window that ends today,
/// oldest first, today last (cycle 040). Indexes follow the
/// backend contract: 0 is Monday and 6 is Sunday. Each weekday
/// occurs once in the window, so a completed or external mark
/// lands on exactly one position.
List<int> rollingWeekDayIndexes(DateTime today) {
  final todayIndex = today.weekday - 1;
  return List.generate(7, (i) => (todayIndex + 1 + i) % 7);
}
