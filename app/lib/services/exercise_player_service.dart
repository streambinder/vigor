import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_cache_manager/flutter_cache_manager.dart';

import '../config/api_config.dart';
import 'authenticated_api_service.dart';
import 'preferences_service.dart';

/// One renderable model, metadata only. The bytes travel separately.
class ExercisePlayerModel {
  final String id;
  final String displayName;
  final String licence;
  final String source;
  final String md5;

  const ExercisePlayerModel({
    required this.id,
    required this.displayName,
    required this.licence,
    required this.source,
    required this.md5,
  });

  factory ExercisePlayerModel.fromJson(Map<String, dynamic> json) {
    return ExercisePlayerModel(
      id: json['id'] as String,
      displayName: json['display_name'] as String,
      licence: json['licence'] as String,
      source: json['source'] as String,
      md5: json['md5'] as String,
    );
  }
}

/// Disk cache for still bytes, keyed by exercise and variant. The
/// production implementation is the shared image cache manager; tests
/// substitute an in-memory map.
abstract class StillDiskCache {
  Future<Uint8List?> read(String key);
  Future<void> write(String key, String url, Uint8List bytes, String? etag);
}

class _CacheManagerStillDiskCache implements StillDiskCache {
  @override
  Future<Uint8List?> read(String key) async {
    final cached = await DefaultCacheManager().getFileFromCache(key);
    if (cached == null || cached.validTill.isBefore(DateTime.now())) {
      return null;
    }
    return cached.file.readAsBytes();
  }

  @override
  Future<void> write(
    String key,
    String url,
    Uint8List bytes,
    String? etag,
  ) async {
    await DefaultCacheManager().putFile(
      url,
      bytes,
      key: key,
      eTag: etag,
      maxAge: const Duration(days: 365),
      fileExtension: 'webp',
    );
  }
}

/// Serves the exercise player data: exercise stills, animation
/// documents, and model bytes, all from the backend API.
///
/// Stills load lazily, one exercise at a time, and persist in the disk
/// cache: a training downloads only its own stills, once. Other fetches
/// are memoized per app run. A failed fetch clears its memo so the next
/// call retries instead of caching the failure. Absent data (404) reads
/// as null so callers fall back to the placeholder, never to an error
/// screen.
class ExercisePlayerService {
  final AuthenticatedApiService _api;
  final PreferencesService _prefs;
  final StillDiskCache _stillCache;

  Future<Map<String, String>>? _animatedFuture;
  final Map<String, Future<Uint8List?>> _stillFutures = {};
  Future<List<ExercisePlayerModel>>? _modelsFuture;
  final Map<String, Uint8List> _modelBytes = {};

  ExercisePlayerService({
    AuthenticatedApiService? api,
    required PreferencesService prefs,
    StillDiskCache? stillCache,
  })  : _api = api ?? AuthenticatedApiService(),
        _prefs = prefs,
        _stillCache = stillCache ?? _CacheManagerStillDiskCache();

  /// Animated exercise ids mapped to their stills (base64 WebP).
  Future<Map<String, String>> animatedExercises() {
    return _animatedFuture ??= _fetchAnimatedExercises();
  }

  Future<Map<String, String>> _fetchAnimatedExercises() async {
    try {
      final response = await _api.getBytes('/exercises/animated');
      if (!response.isSuccess || response.data == null) {
        // The real client reports failures as a non-success response,
        // never by throwing: clear the memo so the next call retries
        // instead of caching the empty result for the app session.
        _animatedFuture = null;
        return {};
      }
      final decoded = jsonDecode(utf8.decode(response.data!)) as List<dynamic>;
      return {
        for (final row in decoded)
          (row as Map<String, dynamic>)['exercise_id'] as String:
              row['still'] as String,
      };
    } catch (_) {
      _animatedFuture = null;
      rethrow;
    }
  }

  /// The still bytes for one exercise, in the profile gender variant
  /// (any gender other than female defaults to male, Q-006 decided
  /// 2026-12-14; the backend falls back to the other variant when the
  /// catalog has no still for the requested one). Null when the
  /// exercise has no still or the fetch failed; a failure clears the
  /// memo so the next call retries.
  Future<Uint8List?> still(String exerciseId, String gender) {
    final variant = gender == 'female' ? 'female' : 'male';
    final key = 'exercise-still/$exerciseId/$variant';
    return _stillFutures[key] ??= _fetchStill(exerciseId, variant, key);
  }

  Future<Uint8List?> _fetchStill(
    String exerciseId,
    String variant,
    String key,
  ) async {
    try {
      final cached = await _stillCache.read(key);
      if (cached != null) {
        return cached;
      }
    } catch (_) {
      // an unreadable disk cache is a miss, never a broken thumbnail
    }
    final endpoint = '/exercises/$exerciseId/still?variant=$variant';
    final response = await _api.getBytes(endpoint);
    if (!response.isSuccess || response.data == null) {
      if (response.statusCode != 404) {
        _stillFutures.remove(key);
      }
      return null;
    }
    final bytes = response.data!;
    try {
      await _stillCache.write(
        key,
        '${ApiConfig.baseUrl}$endpoint',
        bytes,
        response.headers['etag'],
      );
    } catch (_) {
      // the bytes still render; the next app run refetches
    }
    return bytes;
  }

  /// Whether the exercise has an animation (and therefore a still).
  Future<bool> isAnimated(String exerciseId) async {
    final animated = await animatedExercises();
    return animated.containsKey(exerciseId);
  }

  /// The animation document for the exercise, or null when absent or
  /// unreachable. Callers fall back to the GIF on null.
  Future<String?> animation(String exerciseId) async {
    final response = await _api.getBytes('/exercises/$exerciseId/animation');
    if (!response.isSuccess || response.data == null) {
      return null;
    }
    return utf8.decode(response.data!);
  }

  /// The model catalog, metadata only.
  Future<List<ExercisePlayerModel>> models() {
    return _modelsFuture ??= _fetchModels();
  }

  Future<List<ExercisePlayerModel>> _fetchModels() async {
    try {
      final response = await _api.getBytes('/exercises/models');
      if (!response.isSuccess || response.data == null) {
        _modelsFuture = null;
        return [];
      }
      final decoded = jsonDecode(utf8.decode(response.data!)) as List<dynamic>;
      return decoded
          .map((row) =>
              ExercisePlayerModel.fromJson(row as Map<String, dynamic>))
          .toList();
    } catch (_) {
      _modelsFuture = null;
      rethrow;
    }
  }

  /// The selected model id: the persisted choice when it is still in the
  /// catalog, otherwise the first model, otherwise null.
  Future<String?> selectedModelId() async {
    final catalog = await models();
    if (catalog.isEmpty) {
      return null;
    }
    final stored = _prefs.exercisePlayerModelId;
    if (stored != null && catalog.any((model) => model.id == stored)) {
      return stored;
    }
    return catalog.first.id;
  }

  /// Persists the model choice for the future picker UI.
  Future<void> setSelectedModelId(String id) {
    return _prefs.setExercisePlayerModelId(id);
  }

  /// The model bytes for the id, downloaded once and cached. Null when
  /// absent or unreachable, so callers fall back to the GIF.
  Future<Uint8List?> modelBytes(String modelId) async {
    final cached = _modelBytes[modelId];
    if (cached != null) {
      return cached;
    }
    final response = await _api.getBytes('/exercises/models/$modelId');
    if (!response.isSuccess || response.data == null) {
      return null;
    }
    _modelBytes[modelId] = response.data!;
    return response.data;
  }
}
