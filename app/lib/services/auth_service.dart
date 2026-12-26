import '../config/api_config.dart';
import '../models/api_response.dart';
import '../models/auth_tokens.dart';
import '../dto/get_auth_config_response.dart';
import '../dto/get_identities_response.dart';
import '../dto/identity_info.dart';
import '../dto/post_link_google_response.dart';
import '../models/user.dart';
import 'api_service.dart';
import 'app_logger.dart';
import 'secure_storage_service.dart';

class AuthService {
  final ApiService _apiService;
  final SecureStorageService _storageService;

  AuthService({ApiService? apiService, SecureStorageService? storageService})
    : _apiService = apiService ?? ApiService(),
      _storageService = storageService ?? SecureStorageService() {
    // Ensure storage is initialized if using default instance
    if (storageService == null && !_storageService.isHealthy) {
      throw StateError(
        'SecureStorageService must be initialized before creating AuthService. '
        'Either pass an initialized instance or call storage.initialize() first.',
      );
    }
  }

  /// The auth surface states of this instance. The email
  /// surface fails closed: an old backend without the
  /// endpoint, a network error, or a malformed answer all read
  /// as disabled, so the interface stays Google-only.
  /// Registrations read open when the field is missing or
  /// malformed, so an older backend keeps the create-account
  /// entry; the backend stays authoritative either way.
  Future<GetAuthConfigResponse> authConfig() async {
    final response = await _apiService.get(ApiConfig.authConfigEndpoint);
    if (!response.isSuccess || response.data == null) {
      return GetAuthConfigResponse(
        emailAuthEnabled: false,
        registrationsEnabled: true,
      );
    }
    final email = response.data!['email_auth_enabled'];
    final registrations = response.data!['registrations_enabled'];
    return GetAuthConfigResponse(
      emailAuthEnabled: email is bool ? email : false,
      registrationsEnabled: registrations is bool ? registrations : true,
    );
  }

  /// Whether the email surface exists on this instance.
  Future<bool> emailAuthEnabled() async =>
      (await authConfig()).emailAuthEnabled;

  /// Login with Google ID token
  /// Returns tokens on success, stores them securely
  Future<ApiResponse<AuthTokens>> loginWithGoogle({
    required String idToken,
  }) async {
    AppLogger.debug(
      '[AuthService] POST ${ApiConfig.googleAuthEndpoint} (token_len=${idToken.length})',
    );

    final response = await _apiService.post(
      ApiConfig.googleAuthEndpoint,
      body: {'id_token': idToken},
    );

    AppLogger.debug(
      '[AuthService] Response: status=${response.statusCode} success=${response.isSuccess}',
    );

    if (response.isSuccess && response.data != null) {
      try {
        final tokens = AuthTokens.fromJson(response.data!);
        AppLogger.info(
          '[AuthService] Tokens parsed: access=${tokens.accessToken.length}b refresh=${tokens.refreshToken.length}b',
        );

        // Store tokens securely
        try {
          await _storageService.saveTokens(
            accessToken: tokens.accessToken,
            refreshToken: tokens.refreshToken,
          );
          AppLogger.debug('[AuthService] Tokens stored successfully');
        } catch (e) {
          AppLogger.warning(
            '[AuthService] Token storage failed, continuing with in-memory tokens',
            e,
          );
          // Don't fail the login just because storage failed
          // The tokens are still in the response and will be passed to getCurrentUser
        }

        return ApiResponse.success(tokens, response.statusCode);
      } catch (e) {
        AppLogger.error('[AuthService] Failed to parse auth tokens', e);
        return ApiResponse.error('Failed to parse tokens', response.statusCode);
      }
    } else {
      AppLogger.error('[AuthService] Google login failed: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Google login failed',
        response.statusCode,
      );
    }
  }

  /// Refresh access token using refresh token
  /// Returns new tokens on success, stores them securely
  Future<ApiResponse<AuthTokens>> refreshToken() async {
    final refreshToken = await _storageService.getRefreshToken();

    if (refreshToken == null) {
      return ApiResponse.error('No refresh token found', 401);
    }

    final response = await _apiService.post(
      ApiConfig.refreshEndpoint,
      body: {'refresh_token': refreshToken},
    );

    if (response.isSuccess && response.data != null) {
      try {
        final tokens = AuthTokens.fromJson(response.data!);

        // Store new tokens securely
        await _storageService.saveTokens(
          accessToken: tokens.accessToken,
          refreshToken: tokens.refreshToken,
        );

        return ApiResponse.success(tokens, response.statusCode);
      } catch (e) {
        return ApiResponse.error('Failed to parse tokens', response.statusCode);
      }
    } else {
      // If refresh fails, clear stored tokens
      await _storageService.deleteTokens();
      return ApiResponse.error(
        response.error ?? 'Token refresh failed',
        response.statusCode,
      );
    }
  }

  /// Logout user
  /// Revokes refresh token on server and clears local storage
  Future<ApiResponse<String>> logout() async {
    final refreshToken = await _storageService.getRefreshToken();

    if (refreshToken != null) {
      // Try to revoke token on server
      await _apiService.post(
        ApiConfig.logoutEndpoint,
        body: {'refresh_token': refreshToken},
      );
    }

    // Always clear local storage, even if server request fails
    await _storageService.deleteTokens();

    return ApiResponse.success('Logged out successfully', 200);
  }

  /// Get current user profile
  /// Requires valid access token
  /// If [useToken] is provided, it will be used instead of reading from storage
  /// [_refreshAttempts] tracks recursion depth to prevent infinite loops
  Future<ApiResponse<User>> getCurrentUser({
    String? useToken,
    int refreshAttempts = 0,
  }) async {
    AppLogger.debug('[AuthService] getCurrentUser (attempt=$refreshAttempts)');

    // Prevent infinite refresh loops
    if (refreshAttempts >= 3) {
      AppLogger.error(
        '[AuthService] Max refresh attempts reached, session expired',
      );
      return ApiResponse.error('Session expired - max refresh attempts', 401);
    }

    String? accessToken = useToken;
    if (accessToken == null) {
      try {
        accessToken = await _storageService.getAccessToken();
        AppLogger.debug(
          '[AuthService] Token retrieved from storage (len=${accessToken?.length ?? 0})',
        );
      } catch (e) {
        AppLogger.error('[AuthService] Failed to read token from storage', e);
        return ApiResponse.error('Failed to read authentication token', 500);
      }
    } else {
      AppLogger.debug(
        '[AuthService] Using provided token (len=${accessToken.length})',
      );
    }

    if (accessToken == null) {
      AppLogger.warning('[AuthService] No access token available');
      return ApiResponse.error('Not authenticated', 401);
    }

    AppLogger.debug('[AuthService] GET ${ApiConfig.userEndpoint}');

    final response = await _apiService.get(
      ApiConfig.userEndpoint,
      headers: {ApiConfig.authorizationHeader: 'Bearer $accessToken'},
    );

    AppLogger.debug(
      '[AuthService] Response: status=${response.statusCode} success=${response.isSuccess}',
    );

    if (response.isSuccess && response.data != null) {
      try {
        final user = User.fromJson(response.data!);
        AppLogger.info(
          '[AuthService] User retrieved: id=${user.id} email=${user.email}',
        );
        return ApiResponse.success(user, response.statusCode);
      } catch (e) {
        AppLogger.error('[AuthService] Failed to parse user data', e);
        return ApiResponse.error(
          'Failed to parse user data',
          response.statusCode,
        );
      }
    } else if (response.statusCode == 401) {
      AppLogger.warning(
        '[AuthService] Token expired (401), attempting refresh',
      );
      // Token expired, try to refresh
      final refreshResponse = await refreshToken();
      if (refreshResponse.isSuccess) {
        AppLogger.info(
          '[AuthService] Token refresh successful, retrying getCurrentUser',
        );
        // Retry with new token (don't pass useToken to force reading from storage)
        // Increment refresh attempts to prevent infinite loops
        return getCurrentUser(refreshAttempts: refreshAttempts + 1);
      } else {
        AppLogger.error('[AuthService] Token refresh failed');
        return ApiResponse.error('Session expired', 401);
      }
    } else {
      AppLogger.error('[AuthService] Get user failed: ${response.error}');
      return ApiResponse.error(
        response.error ?? 'Failed to get user',
        response.statusCode,
      );
    }
  }

  /// Update user profile
  Future<ApiResponse<String>> updateProfile({
    String? firstName,
    String? lastName,
    DateTime? birthdate,
    String? gender,
    String? language,
    double? height,
    double? weight,
    String? prompt,
    Map<String, dynamic>? data,
  }) async {
    final accessToken = await _storageService.getAccessToken();

    if (accessToken == null) {
      return ApiResponse.error('Not authenticated', 401);
    }

    // Build update body with only provided fields
    final Map<String, dynamic> body = {};

    if (firstName != null) body['first_name'] = firstName;
    if (lastName != null) body['last_name'] = lastName;
    if (birthdate != null) {
      body['birthdate'] = birthdate.toIso8601String().split('T')[0];
    }
    if (gender != null) body['gender'] = gender;
    if (language != null) body['language'] = language;
    if (height != null) body['height'] = height;
    if (weight != null) body['weight'] = weight;
    if (prompt != null) body['prompt'] = prompt;
    if (data != null) body['data'] = data;

    final response = await _apiService.post(
      ApiConfig.updateUserEndpoint,
      headers: {ApiConfig.authorizationHeader: 'Bearer $accessToken'},
      body: body,
    );

    if (response.isSuccess) {
      final message = response.data?['message'] as String? ?? 'Profile updated';
      return ApiResponse.success(message, response.statusCode);
    } else if (response.statusCode == 401) {
      // Token expired, try to refresh
      final refreshResponse = await refreshToken();
      if (refreshResponse.isSuccess) {
        // Retry with new token
        return updateProfile(
          firstName: firstName,
          lastName: lastName,
          birthdate: birthdate,
          gender: gender,
          language: language,
          height: height,
          weight: weight,
          prompt: prompt,
          data: data,
        );
      } else {
        return ApiResponse.error('Session expired', 401);
      }
    } else {
      return ApiResponse.error(
        response.error ?? 'Failed to update profile',
        response.statusCode,
      );
    }
  }

  /// Delete user account
  Future<ApiResponse<String>> deleteAccount() async {
    String? accessToken;

    try {
      accessToken = await _storageService.getAccessToken();
    } catch (e) {
      AppLogger.error(
        '[AuthService] Failed to read token for account deletion',
        e,
      );
      // If we can't read the token, clear local storage and return error
      try {
        await _storageService.clearAll();
      } catch (clearError) {
        AppLogger.warning(
          '[AuthService] Failed to clear storage after token read error',
          clearError,
        );
      }
      return ApiResponse.error(
        'Storage error. Please log out and try again.',
        500,
      );
    }

    if (accessToken == null) {
      return ApiResponse.error('Not authenticated', 401);
    }

    AppLogger.info('[AuthService] Deleting user account');
    final response = await _apiService.post(
      ApiConfig.unregisterEndpoint,
      headers: {ApiConfig.authorizationHeader: 'Bearer $accessToken'},
    );

    if (response.isSuccess) {
      // Clear local storage
      try {
        await _storageService.deleteTokens();
        AppLogger.debug('[AuthService] Tokens cleared after account deletion');
      } catch (e) {
        AppLogger.warning(
          '[AuthService] Failed to clear tokens after deletion',
          e,
        );
        // Still return success since server deletion succeeded
      }
      final message = response.data?['message'] as String? ?? 'Account deleted';
      return ApiResponse.success(message, response.statusCode);
    } else {
      AppLogger.error(
        '[AuthService] Account deletion failed: ${response.error}',
      );
      return ApiResponse.error(
        response.error ?? 'Failed to delete account',
        response.statusCode,
      );
    }
  }

  /// Login with email and password. Failure is one generic
  /// class for unknown, unverified, Google-only, and wrong
  /// password alike; the interface shows one message.
  Future<ApiResponse<AuthTokens>> loginWithEmail({
    required String email,
    required String password,
  }) async {
    final response = await _apiService.post(
      ApiConfig.loginEndpoint,
      body: {'email': email, 'password': password},
    );
    return _tokensFrom(response);
  }

  Future<ApiResponse<AuthTokens>> _tokensFrom(
    ApiResponse<Map<String, dynamic>> response,
  ) async {
    if (!response.isSuccess || response.data == null) {
      return ApiResponse.error(
        response.error ?? 'Login failed',
        response.statusCode,
      );
    }
    try {
      final tokens = AuthTokens.fromJson(response.data!);
      try {
        await _storageService.saveTokens(
          accessToken: tokens.accessToken,
          refreshToken: tokens.refreshToken,
        );
      } catch (e) {
        AppLogger.warning(
          '[AuthService] Token storage failed, continuing in memory',
          e,
        );
      }
      return ApiResponse.success(tokens, response.statusCode);
    } catch (e) {
      AppLogger.error('[AuthService] Failed to parse auth tokens', e);
      return ApiResponse.error('Failed to parse tokens', response.statusCode);
    }
  }

  /// Starts a pending registration. The answer is generic for
  /// every address state; only the status code is meaningful
  /// (400 invalid input, 500 mail not configured).
  Future<ApiResponse<String>> register({
    required String email,
    required String password,
    required String language,
  }) {
    return _genericMail(ApiConfig.registerEndpoint, {
      'email': email,
      'password': password,
      'language': language,
    });
  }

  Future<ApiResponse<String>> resendVerification({required String email}) {
    return _genericMail(ApiConfig.resendVerificationEndpoint, {'email': email});
  }

  Future<ApiResponse<String>> requestPasswordReset({required String email}) {
    return _genericMail(ApiConfig.resetPasswordEndpoint, {'email': email});
  }

  Future<ApiResponse<String>> _genericMail(
    String endpoint,
    Map<String, dynamic> body,
  ) async {
    final response = await _apiService.post(endpoint, body: body);
    if (response.isSuccess) {
      return ApiResponse.success('ok', response.statusCode);
    }
    return ApiResponse.error(
      response.error ?? 'Request failed',
      response.statusCode,
    );
  }

  /// Confirms a verification link token. Data is the status:
  /// `verified` or `already_registered`.
  Future<ApiResponse<String>> verifyEmail({required String token}) async {
    final response = await _apiService.post(
      ApiConfig.verifyEmailEndpoint,
      body: {'token': token},
    );
    if (response.isSuccess && response.data != null) {
      return ApiResponse.success(
        response.data!['status'] as String? ?? '',
        response.statusCode,
      );
    }
    return ApiResponse.error(
      response.error ?? 'Verification failed',
      response.statusCode,
    );
  }

  /// Confirms a reset link token with the new password. The
  /// server revokes every refresh token; no session is issued.
  Future<ApiResponse<String>> resetPassword({
    required String token,
    required String password,
  }) {
    return _genericMail(ApiConfig.resetPasswordConfirmEndpoint, {
      'token': token,
      'password': password,
    });
  }

  /// Linked sign-in methods for the signed-in user.
  Future<ApiResponse<List<IdentityInfo>>> getIdentities() async {
    final response = await _authedGet(ApiConfig.identitiesEndpoint);
    if (response.isSuccess && response.data != null) {
      try {
        final parsed = GetIdentitiesResponse.fromJson(response.data!);
        return ApiResponse.success(parsed.identities, response.statusCode);
      } catch (e) {
        AppLogger.error('[AuthService] Failed to parse identities', e);
        return ApiResponse.error('Failed to parse identities', 500);
      }
    }
    return ApiResponse.error(
      response.error ?? 'Failed to load identities',
      response.statusCode,
    );
  }

  /// Sets the first password or changes the current one. The
  /// current refresh token rides along so this session survives
  /// while every other session is revoked. Status 403 means a
  /// fresh sign-in is required first; 401 a wrong current
  /// password.
  Future<ApiResponse<String>> setPassword({
    String? currentPassword,
    required String newPassword,
  }) async {
    final refreshToken = await _storageService.getRefreshToken();
    final response = await _authedPost(ApiConfig.setPasswordEndpoint, {
      'current_password': currentPassword ?? '',
      'new_password': newPassword,
      'refresh_token': refreshToken ?? '',
    });
    if (response.isSuccess) {
      return ApiResponse.success('ok', response.statusCode);
    }
    return ApiResponse.error(
      response.error ?? 'Failed to set password',
      response.statusCode,
    );
  }

  /// Links a Google identity to the signed-in user. A 409 with
  /// status `confirmation_required` carries the Google email in
  /// the data; a 409 without it is a conflict with another
  /// account.
  Future<ApiResponse<PostLinkGoogleResponse>> linkGoogle({
    required String idToken,
    bool confirmDifferent = false,
  }) async {
    final response = await _authedPost(ApiConfig.linkGoogleEndpoint, {
      'id_token': idToken,
      'confirm_different': confirmDifferent,
    });
    final data = response.data;
    if (data != null && data['status'] is String) {
      final parsed = PostLinkGoogleResponse.fromJson(data);
      if (response.isSuccess) {
        return ApiResponse.success(parsed, response.statusCode);
      }
      return ApiResponse.error(
        response.error ?? 'Linking failed',
        response.statusCode,
        data: parsed,
      );
    }
    return ApiResponse.error(
      response.error ?? 'Linking failed',
      response.statusCode,
    );
  }

  Future<ApiResponse<Map<String, dynamic>>> _authedGet(String endpoint) {
    return _authed((headers) => _apiService.get(endpoint, headers: headers));
  }

  Future<ApiResponse<Map<String, dynamic>>> _authedPost(
    String endpoint,
    Map<String, dynamic> body,
  ) {
    return _authed(
      (headers) => _apiService.post(endpoint, headers: headers, body: body),
    );
  }

  /// One authenticated call with a single refresh retry on 401.
  Future<ApiResponse<Map<String, dynamic>>> _authed(
    Future<ApiResponse<Map<String, dynamic>>> Function(
      Map<String, String> headers,
    )
    call,
  ) async {
    final accessToken = await _storageService.getAccessToken();
    if (accessToken == null) {
      return ApiResponse.error('Not authenticated', 401);
    }
    var response = await call({
      ApiConfig.authorizationHeader: 'Bearer $accessToken',
    });
    if (response.statusCode == 401) {
      final refreshed = await refreshToken();
      if (refreshed.isSuccess) {
        final newToken = await _storageService.getAccessToken();
        if (newToken != null) {
          response = await call({
            ApiConfig.authorizationHeader: 'Bearer $newToken',
          });
        }
      }
    }
    return response;
  }

  /// Check if user is authenticated (has valid tokens)
  Future<bool> isAuthenticated() async {
    return await _storageService.hasTokens();
  }

  /// Get stored access token
  Future<String?> getAccessToken() async {
    return await _storageService.getAccessToken();
  }

  /// Get stored refresh token
  Future<String?> getRefreshToken() async {
    return await _storageService.getRefreshToken();
  }

  /// Clear all tokens (used before login to prevent stale token issues)
  Future<void> clearTokens() async {
    await _storageService.deleteTokens();
  }
}
