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

ReadinessMetrics _loadMetrics({
  String? sleepStatus = 'good',
  String? hrvStatus = 'good',
  String? rhrStatus = 'good',
  String? loadStatus,
  int vigorSessions = 1,
  int externalWorkouts = 0,
}) => ReadinessMetrics(
  sleep: ReadinessSleepMetric(hours: 8.0, status: sleepStatus),
  hRV: ReadinessHRVMetric(todayMs: 55, status: hrvStatus),
  restingHR: ReadinessRHRMetric(todayBpm: 57, status: rhrStatus),
  load: ReadinessLoadMetric(
    vigorSessions: vigorSessions,
    externalWorkouts: externalWorkouts,
    status: loadStatus,
  ),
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

    test('poor load drives over a caution biometric, green included', () {
      final load = _loadMetrics(sleepStatus: 'caution', loadStatus: 'poor');
      expect(
        readinessSummary(en, 56, load),
        'Take it easy today: the load of the last few days was demanding.',
      );
      expect(
        readinessSummary(en, 80, load),
        "You're ready to train today, even though "
        'the load of the last few days was demanding.',
      );
      expect(
        readinessSummary(it, 56, load),
        'Oggi allenati con calma: '
        'il carico degli ultimi giorni è stato impegnativo.',
      );
    });

    test('caution load drives when no biometric is worse', () {
      final load = _loadMetrics(loadStatus: 'caution');
      expect(
        readinessSummary(en, 56, load),
        'Take it easy today: the load of the last few days was demanding.',
      );
      expect(
        readinessSummary(en, 80, load),
        "You're ready to train today, even though "
        'the load of the last few days was demanding.',
      );
      // a poor biometric still outranks a caution load
      final poorSleep = _loadMetrics(
        sleepStatus: 'poor',
        loadStatus: 'caution',
      );
      expect(
        readinessSummary(en, 56, poorSleep),
        'Take it easy today: you slept poorly.',
      );
    });

    test('load loses every tie against the biometric drivers', () {
      final cases = <(ReadinessMetrics, String)>[
        (
          _loadMetrics(sleepStatus: 'poor', loadStatus: 'poor'),
          'Take it easy today: you slept poorly.',
        ),
        (
          _loadMetrics(hrvStatus: 'caution', loadStatus: 'caution'),
          'Take it easy today: heart rate variability is a little low.',
        ),
        (
          _loadMetrics(rhrStatus: 'caution', loadStatus: 'caution'),
          'Take it easy today: resting heart rate is a little high.',
        ),
      ];
      for (final (metrics, summary) in cases) {
        expect(readinessSummary(en, 56, metrics), summary);
      }
    });

    test('good load never drives, whatever the level', () {
      final load = _loadMetrics(loadStatus: 'good', vigorSessions: 2);
      expect(
        readinessSummary(en, 56, load),
        'Take it easy today: recovery is not complete.',
      );
      expect(
        readinessSummary(en, 80, load),
        "You're ready to train today — recovery looks solid.",
      );
    });

    test('load without status keeps the old snapshot fallback', () {
      // a snapshot stored before the load status existed
      final load = _loadMetrics();
      expect(
        readinessSummary(en, 56, load),
        'Take it easy today: the load of the last few days was demanding.',
      );
      // the fallback never drives a green hint
      expect(
        readinessSummary(en, 80, load),
        "You're ready to train today — recovery looks solid.",
      );
      // an empty status is the same absence, external work included
      final external = _loadMetrics(
        loadStatus: '',
        vigorSessions: 0,
        externalWorkouts: 2,
      );
      expect(
        readinessSummary(en, 56, external),
        'Take it easy today: the load of the last few days was demanding.',
      );
      // a biometric off still wins over the fallback
      final cautionSleep = _loadMetrics(sleepStatus: 'caution');
      expect(
        readinessSummary(en, 56, cautionSleep),
        'Take it easy today: sleep was a little short.',
      );
      // no recorded load, no fallback driver
      final noLoad = _loadMetrics(vigorSessions: 0);
      expect(
        readinessSummary(en, 56, noLoad),
        'Take it easy today: recovery is not complete.',
      );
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

    test('trained today congratulates at every level, no invitation', () {
      expect(
        readinessSummary(en, 93, _goodMetrics(), trainedToday: true),
        "Well done — you've already trained today, "
        'and recovery looks solid.',
      );
      expect(
        readinessSummary(en, 56, _poorSleepMetrics(), trainedToday: true),
        "Well done — you've already trained today. "
        'Recovery is not complete yet.',
      );
      expect(
        readinessSummary(en, 18, _poorSleepMetrics(), trainedToday: true),
        "Well done — you've already trained today. "
        'Recovery is low, so rest now.',
      );
      expect(
        readinessSummary(it, 93, _goodMetrics(), trainedToday: true),
        'Ben fatto: hai già fatto il tuo allenamento di oggi '
        'e il recupero è solido.',
      );
      for (final score in [93, 56, 18]) {
        final summary = readinessSummary(
          it,
          score,
          _poorSleepMetrics(),
          trainedToday: true,
        );
        expect(summary, isNot(contains('Allenati')));
        expect(summary, isNot(contains('allenarti')));
      }
    });

    test('a translated locale answers in its own language', () async {
      final fr = await AppLocalizations.delegate.load(const Locale('fr'));
      expect(
        readinessSummary(fr, 93, _goodMetrics()),
        "Vous êtes prêt à vous entraîner aujourd'hui : "
        'la récupération est solide.',
      );
    });
  });
}
