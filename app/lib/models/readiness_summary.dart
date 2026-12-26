import '../generated/app_localizations.dart';
import 'readiness_metrics.dart';

/// Level thresholds for the readiness score, the app side of the
/// backend contract (cycle 010, A-006): green >= 67, yellow >= 34,
/// red below. The backend returns the score only; the app owns
/// the bucket.
String readinessLevelForScore(int score) {
  if (score >= 67) return 'green';
  if (score >= 34) return 'yellow';
  return 'red';
}

/// The metric the summary names as the reason behind the score:
/// the worst status among the measured signals, sleep first on
/// ties, then HRV, then resting HR, then recent load. A status
/// of good never drives the summary. A load without a status
/// comes from a snapshot stored before the load status
/// existed (cycle 031), or from external work alone: it keeps
/// the old fallback and drives only when no metric is off, the
/// level is not green, and some load is recorded. The ranks
/// mirror the thresholds of the backend `readinessMetrics`:
/// the metric states arrive as data, the sentence is built here.
({String driver, bool strong}) _readinessDriver(
  ReadinessMetrics? metrics,
  String level,
) {
  int rank(String? status) => switch (status) {
    'poor' => 2,
    'caution' => 1,
    _ => 0,
  };
  final sleepRank = rank(metrics?.sleep?.status);
  final hrvRank = rank(metrics?.hRV?.status);
  final rhrRank = rank(metrics?.restingHR?.status);
  final loadRank = rank(metrics?.load?.status);
  final worst = [
    sleepRank,
    hrvRank,
    rhrRank,
    loadRank,
  ].reduce((a, b) => a > b ? a : b);
  if (worst > 0) {
    if (sleepRank == worst) return (driver: 'sleep', strong: worst == 2);
    if (hrvRank == worst) return (driver: 'hrv', strong: worst == 2);
    if (rhrRank == worst) return (driver: 'rhr', strong: worst == 2);
    return (driver: 'load', strong: worst == 2);
  }
  final load = metrics?.load;
  final hasLoad =
      load != null && (load.vigorSessions > 0 || load.externalWorkouts > 0);
  final loadStatusAbsent = load?.status == null || load!.status!.isEmpty;
  if (level != 'green' && hasLoad && loadStatusAbsent) {
    return (driver: 'load', strong: true);
  }
  return (driver: '', strong: false);
}

/// The readiness summary for a score, in the user's language
/// (English fallback comes from the generated localizations).
/// It names the driving signal without naming raw metric values,
/// and stays one sentence. When the user already trained today the
/// summary congratulates instead of inviting another session,
/// whatever the level: the recovery state stays as information,
/// the driver detail remains in the metric rows.
String readinessSummary(
  AppLocalizations l10n,
  int score,
  ReadinessMetrics? metrics, {
  bool trainedToday = false,
}) {
  final level = readinessLevelForScore(score);
  if (trainedToday) {
    return switch (level) {
      'green' => l10n.readinessSummaryWellDoneGreen,
      'yellow' => l10n.readinessSummaryWellDoneYellow,
      _ => l10n.readinessSummaryWellDoneRed,
    };
  }
  final (:driver, :strong) = _readinessDriver(metrics, level);
  final phrase = switch ((driver, strong)) {
    ('sleep', true) => l10n.readinessDriverSleepStrong,
    ('sleep', false) => l10n.readinessDriverSleepMild,
    ('hrv', true) => l10n.readinessDriverHrvStrong,
    ('hrv', false) => l10n.readinessDriverHrvMild,
    ('rhr', true) => l10n.readinessDriverRhrStrong,
    ('rhr', false) => l10n.readinessDriverRhrMild,
    ('load', _) => l10n.readinessDriverLoad,
    _ => '',
  };
  return switch (level) {
    'green' =>
      phrase.isEmpty
          ? l10n.readinessSummaryGreen
          : l10n.readinessSummaryGreenDriver(phrase),
    'yellow' =>
      phrase.isEmpty
          ? l10n.readinessSummaryYellow
          : l10n.readinessSummaryYellowDriver(phrase),
    _ =>
      phrase.isEmpty
          ? l10n.readinessSummaryRed
          : l10n.readinessSummaryRedDriver(phrase),
  };
}
