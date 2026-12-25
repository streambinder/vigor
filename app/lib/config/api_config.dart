import 'window_env_stub.dart'
    if (dart.library.js_interop) 'window_env_web.dart';

class ApiConfig {
  static String? _cachedBaseUrl;

  /// API URL with multi-platform support:
  /// - Web: window.ENV.API_URL (injected at Docker runtime via config.js)
  /// - Mobile: --dart-define=API_URL at build time
  /// - Default: http://localhost:8000
  static String get baseUrl {
    if (_cachedBaseUrl != null) return _cachedBaseUrl!;

    final windowUrl = getApiUrlFromWindow();
    const compileUrl = String.fromEnvironment('API_URL');

    _cachedBaseUrl =
        windowUrl ??
        (compileUrl.isNotEmpty ? compileUrl : 'http://localhost:8000');

    return _cachedBaseUrl!;
  }

  // Authentication endpoints
  static const String authConfigEndpoint = '/auth/config';
  static const String googleAuthEndpoint = '/auth/google';
  static const String linkGoogleEndpoint = '/auth/google/link';
  static const String loginEndpoint = '/login';
  static const String registerEndpoint = '/register';
  static const String resendVerificationEndpoint = '/auth/email/resend';
  static const String verifyEmailEndpoint = '/auth/email/verify';
  static const String resetPasswordEndpoint = '/auth/password/reset';
  static const String resetPasswordConfirmEndpoint =
      '/auth/password/reset/confirm';
  static const String identitiesEndpoint = '/auth/identities';
  static const String setPasswordEndpoint = '/auth/password';
  static const String refreshEndpoint = '/refresh';
  static const String logoutEndpoint = '/logout';

  // User endpoints
  static const String userEndpoint = '/user';
  static const String updateUserEndpoint = '/user/update';
  static const String unregisterEndpoint = '/unregister';

  // Avatar endpoints
  static const String avatarEndpoint = '/user/avatar';
  static String avatarUrl(String userId) => '$baseUrl/user/avatar/$userId';

  // Token configuration
  static const Duration accessTokenExpiry = Duration(hours: 2);
  static const Duration refreshTokenExpiry = Duration(days: 7);

  // HTTP headers
  static const String authorizationHeader = 'Authorization';
  static const String contentTypeHeader = 'Content-Type';
  static const String contentTypeJson = 'application/json';
}
