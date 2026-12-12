import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/readiness_hrv_metric.dart';
import 'package:vigor/models/readiness_load_metric.dart';
import 'package:vigor/models/readiness_metrics.dart';
import 'package:vigor/models/readiness_rhr_metric.dart';
import 'package:vigor/models/readiness_sleep_metric.dart';
import 'package:vigor/models/readiness_summary.dart';

ReadinessMetrics _goodMetrics() => ReadinessMetrics(
  sleep: ReadinessSleepMetric(hours: 8.0, baselineHours: 7.6, status: 'good'),
  hRV: ReadinessHRVMetric(todayMs: 55, zScore: 0.5, status: 'good'),
  restingHR: ReadinessRHRMetric(todayBpm: 57, baselineBpm: 57, status: 'good'),
);

ReadinessMetrics _poorSleepMetrics() => ReadinessMetrics(
  sleep: ReadinessSleepMetric(
    hours: 5.5,
    baselineHours: 7.5,
    deviationPct: -26.7,
    status: 'poor',
  ),
  hRV: ReadinessHRVMetric(todayMs: 38, zScore: -1.3, status: 'poor'),
  restingHR: ReadinessRHRMetric(
    todayBpm: 63,
    baselineBpm: 58,
    deviationBpm: 4,
    status: 'caution',
  ),
);

void main() {
  test('readinessLevelForScore keeps the 67 and 34 boundaries', () {
    expect(readinessLevelForScore(100), 'green');
    expect(readinessLevelForScore(67), 'green');
    expect(readinessLevelForScore(66), 'yellow');
    expect(readinessLevelForScore(34), 'yellow');
    expect(readinessLevelForScore(33), 'red');
    expect(readinessLevelForScore(0), 'red');
  });

  group('readinessSummary', () {
    late AppLocalizations en;
    late AppLocalizations it;

    setUpAll(() async {
      en = await AppLocalizations.delegate.load(const Locale('en'));
      it = await AppLocalizations.delegate.load(const Locale('it'));
    });

    test('green with all signals good names no driver', () {
      expect(
        readinessSummary(en, 93, _goodMetrics()),
        "You're ready to train today — recovery looks solid.",
      );
      expect(
        readinessSummary(it, 93, _goodMetrics()),
        'Sei pronto per allenarti oggi: il recupero è solido.',
      );
    });

    test('green with a caution signal names it mildly', () {
      final sleepCaution = ReadinessMetrics(
        sleep: ReadinessSleepMetric(
          hours: 6.5,
          baselineHours: 7.4,
          status: 'caution',
        ),
      );
      expect(
        readinessSummary(en, 72, sleepCaution),
        "You're ready to train today, even though sleep was a little short.",
      );
      expect(
        readinessSummary(it, 72, sleepCaution),
        'Sei pronto per allenarti oggi, anche se il sonno è stato un po\' corto.',
      );
    });

    test('yellow with poor sleep names sleep as the driver', () {
      expect(
        readinessSummary(en, 56, _poorSleepMetrics()),
        'Take it easy today: you slept poorly.',
      );
      expect(
        readinessSummary(it, 56, _poorSleepMetrics()),
        'Oggi allenati con calma: hai dormito poco.',
      );
    });

    test('yellow with cautious HRV names it mildly', () {
      final hrvCaution = ReadinessMetrics(
        hRV: ReadinessHRVMetric(todayMs: 40, zScore: -0.7, status: 'caution'),
      );
      expect(
        readinessSummary(en, 56, hrvCaution),
        'Take it easy today: heart rate variability is a little low.',
      );
    });

    test('yellow with high resting HR names it strongly', () {
      final rhrPoor = ReadinessMetrics(
        restingHR: ReadinessRHRMetric(
          todayBpm: 64,
          baselineBpm: 58,
          deviationBpm: 6,
          status: 'poor',
        ),
      );
      expect(
        readinessSummary(it, 56, rhrPoor),
        'Oggi allenati con calma: la frequenza cardiaca a riposo è alta.',
      );
    });

    test('yellow with load and no metric off names the load', () {
      final load = ReadinessMetrics(
        sleep: ReadinessSleepMetric(hours: 8.0, status: 'good'),
        hRV: ReadinessHRVMetric(todayMs: 55, status: 'good'),
        restingHR: ReadinessRHRMetric(todayBpm: 57, status: 'good'),
        load: ReadinessLoadMetric(vigorSessions: 1, externalWorkouts: 0),
      );
      expect(
        readinessSummary(en, 56, load),
        'Take it easy today: the load of the last few days was demanding.',
      );
      // load never drives a green hint
      expect(readinessSummary(en, 80, load), contains('ready to train'));
    });

    test('yellow with no driver states the recovery is incomplete', () {
      expect(
        readinessSummary(en, 56, _goodMetrics()),
        'Take it easy today: recovery is not complete.',
      );
    });

    test('red with poor sleep names sleep as the driver', () {
      expect(
        readinessSummary(en, 18, _poorSleepMetrics()),
        'Better to rest today: you slept poorly.',
      );
      expect(
        readinessSummary(it, 18, _poorSleepMetrics()),
        'Oggi meglio riposare: hai dormito poco.',
      );
    });

    test('red with no driver states the recovery is not enough', () {
      expect(
        readinessSummary(en, 18, _goodMetrics()),
        'Better to rest today: recovery is not enough.',
      );
      expect(
        readinessSummary(en, 18, null),
        'Better to rest today: recovery is not enough.',
      );
    });

    test('a missing metric is never named', () {
      final sleepOnly = ReadinessMetrics(
        sleep: ReadinessSleepMetric(hours: 5.4, status: 'poor'),
      );
      final summary = readinessSummary(en, 72, sleepOnly);
      expect(
        summary,
        "You're ready to train today, even though you slept poorly.",
      );
      expect(summary, isNot(contains('variability')));
      expect(summary, isNot(contains('resting')));
    });

    test('the summary never names a raw metric value', () {
      for (final l10n in [en, it]) {
        final summary = readinessSummary(l10n, 56, _poorSleepMetrics());
        expect(summary, isNot(contains('5.5')));
        expect(summary, isNot(contains('38')));
        expect(summary, isNot(contains('63')));
      }
    });

    test('an untranslated locale falls back to English', () async {
      final fr = await AppLocalizations.delegate.load(const Locale('fr'));
      expect(
        readinessSummary(fr, 93, _goodMetrics()),
        "You're ready to train today — recovery looks solid.",
      );
    });
  });
}
