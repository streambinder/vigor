import 'dart:convert';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

class PreferencesService {
  static const String _defaultGymIdKey = 'default_gym_id';
  static const String _localeKey = 'app_locale';
  static const String _themeModeKey = 'theme_mode';
  static const String _defaultDurationKey = 'default_duration';
  static const String _intervalJingleKey = 'interval_jingle';
  static const String _duckOtherAudioKey = 'duck_other_audio';
  static const String _liveTimerNotificationKey = 'live_timer_notification';
  static const String _warmupCooldownKey = 'warmup_cooldown';
  static const String _useRecommendedDurationKey = 'use_recommended_duration';
  static const String _hcChangesTokenKey = 'hc_changes_token';
  static const String _hcLastSyncMsKey = 'hc_last_sync_ms';
  static const String _hcConnectedKey = 'hc_connected';
  static const String _hcOnboardingDismissedMsKey = 'hc_onboarding_dismissed_ms';
  static const String _hcTotalMetricsKey = 'hc_total_metrics';
  static const String _hcTotalSessionsKey = 'hc_total_sessions';
  static const String _hcDeviceSourcesKey = 'hc_device_sources';
  static const String _hcWasForcedKey = 'hc_was_forced';
  static const String _hcMetricsFromKey = 'hc_metrics_from';
  static const String _hcMetricsToKey = 'hc_metrics_to';
  static const String _hcSessionsFromKey = 'hc_sessions_from';
  static const String _hcSessionsToKey = 'hc_sessions_to';
  static const String _readinessDateKey = 'readiness_date';
  static const String _readinessJsonKey = 'readiness_json';
  static const String _exercisePlayerModelKey = 'exercise_player_model_id';
  static const String _healthTileSleepKey = 'health_tile_sleep';
  static const String _healthTileRestingHrKey = 'health_tile_resting_hr';
  static const String _healthTileHrvKey = 'health_tile_hrv';
  static const String _overrideDraftPrefix = 'override_draft_';
  static const int defaultDurationFallback = 60;

  SharedPreferences? _prefs;

  Future<void> initialize() async {
    _prefs = await SharedPreferences.getInstance();
  }

  String? get defaultGymId => _prefs?.getString(_defaultGymIdKey);

  Future<void> setDefaultGymId(String? id) async {
    if (id == null) {
      await _prefs?.remove(_defaultGymIdKey);
    } else {
      await _prefs?.setString(_defaultGymIdKey, id);
    }
  }

  /// persisted override draft JSON for one training (cycle
  /// 035), so an edit during the workout survives leaving the
  /// screen and restarting the app
  String? overrideDraft(String trainingId) =>
      _prefs?.getString('$_overrideDraftPrefix$trainingId');

  Future<void> setOverrideDraft(String trainingId, String? json) async {
    if (json == null || json.isEmpty || json == '{}') {
      await _prefs?.remove('$_overrideDraftPrefix$trainingId');
    } else {
      await _prefs?.setString('$_overrideDraftPrefix$trainingId', json);
    }
  }

  Future<void> clearDefaultGymIfMatches(String id) async {
    if (defaultGymId == id) {
      await setDefaultGymId(null);
    }
  }

  String? get exercisePlayerModelId =>
      _prefs?.getString(_exercisePlayerModelKey);

  Future<void> setExercisePlayerModelId(String? id) async {
    if (id == null) {
      await _prefs?.remove(_exercisePlayerModelKey);
    } else {
      await _prefs?.setString(_exercisePlayerModelKey, id);
    }
  }

  String? get locale => _prefs?.getString(_localeKey);

  Future<void> setLocale(String locale) async {
    await _prefs?.setString(_localeKey, locale);
  }

  // Theme mode: 'system' (default), 'light', 'dark'
  String get themeModeString => _prefs?.getString(_themeModeKey) ?? 'system';

  ThemeMode get themeMode {
    switch (themeModeString) {
      case 'light':
        return ThemeMode.light;
      case 'dark':
        return ThemeMode.dark;
      default:
        return ThemeMode.system;
    }
  }

  Future<void> setThemeMode(String mode) async {
    await _prefs?.setString(_themeModeKey, mode);
  }

  int get defaultDuration => _prefs?.getInt(_defaultDurationKey) ?? defaultDurationFallback;

  Future<void> setDefaultDuration(int minutes) async {
    await _prefs?.setInt(_defaultDurationKey, minutes);
  }

  bool get intervalJingle => _prefs?.getBool(_intervalJingleKey) ?? true;

  Future<void> setIntervalJingle(bool enabled) async {
    await _prefs?.setBool(_intervalJingleKey, enabled);
  }

  bool get duckOtherAudio => _prefs?.getBool(_duckOtherAudioKey) ?? true;

  Future<void> setDuckOtherAudio(bool enabled) async {
    await _prefs?.setBool(_duckOtherAudioKey, enabled);
  }

  bool get liveTimerNotification => _prefs?.getBool(_liveTimerNotificationKey) ?? true;

  Future<void> setLiveTimerNotification(bool enabled) async {
    await _prefs?.setBool(_liveTimerNotificationKey, enabled);
  }

  bool get warmupCooldown => _prefs?.getBool(_warmupCooldownKey) ?? true;

  Future<void> setWarmupCooldown(bool enabled) async {
    await _prefs?.setBool(_warmupCooldownKey, enabled);
  }

  bool get useRecommendedDuration => _prefs?.getBool(_useRecommendedDurationKey) ?? true;

  Future<void> setUseRecommendedDuration(bool enabled) async {
    await _prefs?.setBool(_useRecommendedDurationKey, enabled);
  }

  // health connect sync state

  String? get hcChangesToken => _prefs?.getString(_hcChangesTokenKey);

  Future<void> setHcChangesToken(String? token) async {
    if (token == null) {
      await _prefs?.remove(_hcChangesTokenKey);
    } else {
      await _prefs?.setString(_hcChangesTokenKey, token);
    }
  }

  int? get hcLastSyncMs => _prefs?.getInt(_hcLastSyncMsKey);

  Future<void> setHcLastSyncMs(int? ms) async {
    if (ms == null) {
      await _prefs?.remove(_hcLastSyncMsKey);
    } else {
      await _prefs?.setInt(_hcLastSyncMsKey, ms);
    }
  }

  // persisted sync stats — survive app restarts
  int get hcTotalMetrics => _prefs?.getInt(_hcTotalMetricsKey) ?? 0;
  int get hcTotalSessions => _prefs?.getInt(_hcTotalSessionsKey) ?? 0;
  Map<String, ({int metrics, int sessions})> get hcDeviceSources {
    final raw = _prefs?.getString(_hcDeviceSourcesKey);
    if (raw == null || raw.isEmpty) return const {};
    final decoded = jsonDecode(raw) as Map<String, dynamic>;
    return decoded.map((k, v) => MapEntry(k, (metrics: (v as Map<String, dynamic>)['m'] as int, sessions: v['s'] as int)));
  }
  bool get hcWasForced => _prefs?.getBool(_hcWasForcedKey) ?? false;
  String? get hcMetricsFrom => _prefs?.getString(_hcMetricsFromKey);
  String? get hcMetricsTo => _prefs?.getString(_hcMetricsToKey);
  String? get hcSessionsFrom => _prefs?.getString(_hcSessionsFromKey);
  String? get hcSessionsTo => _prefs?.getString(_hcSessionsToKey);

  Future<void> setHcTotalMetrics(int count) async => _prefs?.setInt(_hcTotalMetricsKey, count);
  Future<void> setHcTotalSessions(int count) async => _prefs?.setInt(_hcTotalSessionsKey, count);
  Future<void> setHcDeviceSources(Map<String, ({int metrics, int sessions})> sources) async {
    final encoded = jsonEncode(sources.map((k, v) => MapEntry(k, {'m': v.metrics, 's': v.sessions})));
    await _prefs?.setString(_hcDeviceSourcesKey, encoded);
  }
  Future<void> setHcWasForced(bool forced) async => _prefs?.setBool(_hcWasForcedKey, forced);
  Future<void> setHcMetricsFrom(String? v) async { if (v == null) { await _prefs?.remove(_hcMetricsFromKey); } else { await _prefs?.setString(_hcMetricsFromKey, v); } }
  Future<void> setHcMetricsTo(String? v) async { if (v == null) { await _prefs?.remove(_hcMetricsToKey); } else { await _prefs?.setString(_hcMetricsToKey, v); } }
  Future<void> setHcSessionsFrom(String? v) async { if (v == null) { await _prefs?.remove(_hcSessionsFromKey); } else { await _prefs?.setString(_hcSessionsFromKey, v); } }
  Future<void> setHcSessionsTo(String? v) async { if (v == null) { await _prefs?.remove(_hcSessionsToKey); } else { await _prefs?.setString(_hcSessionsToKey, v); } }

  /// readiness hint cached per calendar day (yyyy-mm-dd device-local date)
  String? get readinessDate => _prefs?.getString(_readinessDateKey);

  Map<String, dynamic>? get readinessJson {
    final raw = _prefs?.getString(_readinessJsonKey);
    if (raw == null || raw.isEmpty) return null;
    try {
      final decoded = jsonDecode(raw);
      return decoded is Map<String, dynamic> ? decoded : null;
    } catch (_) {
      return null;
    }
  }

  Future<void> setReadiness(String date, Map<String, dynamic>? json) async {
    await _prefs?.setString(_readinessDateKey, date);
    if (json == null) {
      await _prefs?.remove(_readinessJsonKey);
    } else {
      await _prefs?.setString(_readinessJsonKey, jsonEncode(json));
    }
  }

  /// clear all health-related keys (called on logout for multi-user scoping)
  Future<void> clearHealthData() async {
    await _prefs?.remove(_readinessDateKey);
    await _prefs?.remove(_readinessJsonKey);
    await _prefs?.remove(_hcChangesTokenKey);
    await _prefs?.remove(_hcLastSyncMsKey);
    await _prefs?.remove(_hcConnectedKey);
    await _prefs?.remove(_hcOnboardingDismissedMsKey);
    await _prefs?.remove(_hcTotalMetricsKey);
    await _prefs?.remove(_hcTotalSessionsKey);
    await _prefs?.remove(_hcDeviceSourcesKey);
    await _prefs?.remove(_hcWasForcedKey);
    await _prefs?.remove(_hcMetricsFromKey);
    await _prefs?.remove(_hcMetricsToKey);
    await _prefs?.remove(_hcSessionsFromKey);
    await _prefs?.remove(_hcSessionsToKey);
    await _prefs?.remove(_healthTileSleepKey);
    await _prefs?.remove(_healthTileRestingHrKey);
    await _prefs?.remove(_healthTileHrvKey);
  }

  // last health values shown by the homepage metric tiles: the tiles seed
  // their counters from these, so reopening never counts up from zero

  double? get healthTileSleep => _prefs?.getDouble(_healthTileSleepKey);

  Future<void> setHealthTileSleep(double value) async {
    await _prefs?.setDouble(_healthTileSleepKey, value);
  }

  double? get healthTileRestingHr => _prefs?.getDouble(_healthTileRestingHrKey);

  Future<void> setHealthTileRestingHr(double value) async {
    await _prefs?.setDouble(_healthTileRestingHrKey, value);
  }

  double? get healthTileHrv => _prefs?.getDouble(_healthTileHrvKey);

  Future<void> setHealthTileHrv(double value) async {
    await _prefs?.setDouble(_healthTileHrvKey, value);
  }

  // health connect connection state

  bool get hcConnected => _prefs?.getBool(_hcConnectedKey) ?? false;

  Future<void> setHcConnected(bool connected) async {
    await _prefs?.setBool(_hcConnectedKey, connected);
  }

  // health onboarding dismissal

  int? get hcOnboardingDismissedMs => _prefs?.getInt(_hcOnboardingDismissedMsKey);

  Future<void> setHcOnboardingDismissedMs(int ms) async {
    await _prefs?.setInt(_hcOnboardingDismissedMsKey, ms);
  }

  /// true if onboarding was dismissed less than 30 days ago
  bool get hcOnboardingRecentlyDismissed {
    final dismissedMs = hcOnboardingDismissedMs;
    if (dismissedMs == null) return false;
    final elapsed = DateTime.now().millisecondsSinceEpoch - dismissedMs;
    return elapsed < const Duration(days: 30).inMilliseconds;
  }
}
