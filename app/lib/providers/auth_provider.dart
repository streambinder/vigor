import 'dart:async';

import 'package:flutter/foundation.dart';

import '../dto/identity_info.dart';
import '../models/user.dart';
import '../services/app_event.dart';
import '../services/app_logger.dart';
import '../services/auth_service.dart';
import '../services/health_data_service.dart';
import '../services/secure_storage_service.dart';

/// Authentication state
enum AuthState { initial, authenticated, unauthenticated, loading }

/// Authentication provider for managing auth state
class AuthProvider with ChangeNotifier {
  final AuthService _authService;

  AuthState _state = AuthState.initial;
  User? _currentUser;
  String? _errorMessage;
  bool _emailAuthEnabled = false;
  bool _registrationsEnabled = true;
  bool _registrationsDisabledError = false;

  /// event callback set by ServiceLocator after creation
  void Function(AppEvent)? emitEvent;

  /// set by main.dart after service locator is ready — used to write
  /// height/weight back to the health platform on profile update
  HealthDataService? healthDataService;

  AuthProvider({AuthService? authService, SecureStorageService? storage})
    : _authService = authService ?? AuthService(storageService: storage);

  // Getters
  AuthState get state => _state;
  User? get currentUser => _currentUser;
  String? get errorMessage => _errorMessage;
  bool get isAuthenticated => _state == AuthState.authenticated;
  bool get isLoading => _state == AuthState.loading;

  /// Whether the backend instance exposes the email surface.
  /// False until the config answer proves otherwise, so the
  /// interface is Google-only by default.
  bool get emailAuthEnabled => _emailAuthEnabled;

  /// Whether new accounts may register on this instance. True
  /// until the config answer proves otherwise, so an older
  /// backend keeps the create-account entry.
  bool get registrationsEnabled => _registrationsEnabled;

  /// Whether the last Google sign-in was refused because
  /// registrations are closed. The screen renders the
  /// localized message instead of the raw backend error.
  bool get registrationsDisabledError => _registrationsDisabledError;

  /// Refreshes the auth surface states from the backend
  /// config. Screens call it on entry, so a changed state
  /// reaches an open app at the next screen.
  Future<void> loadAuthConfig() async {
    final config = await _authService.authConfig();
    if (config.emailAuthEnabled != _emailAuthEnabled ||
        config.registrationsEnabled != _registrationsEnabled) {
      _emailAuthEnabled = config.emailAuthEnabled;
      _registrationsEnabled = config.registrationsEnabled;
      notifyListeners();
    }
  }

  /// Initialize authentication state
  /// Checks if user has stored tokens and attempts to refresh them
  Future<void> initialize() async {
    _setState(AuthState.loading);
    _errorMessage = null;
    // The flag never blocks session restore or Google sign-in.
    unawaited(loadAuthConfig());

    try {
      final hasTokens = await _authService.isAuthenticated();

      if (hasTokens) {
        // Try to refresh token to ensure it's still valid
        final refreshResponse = await _authService.refreshToken();

        if (refreshResponse.isSuccess) {
          // Load user data
          final userResponse = await _authService.getCurrentUser();

          if (userResponse.isSuccess && userResponse.data != null) {
            _currentUser = userResponse.data;
            _setState(AuthState.authenticated);
            return;
          }
        }
      }

      // No valid session found
      _setState(AuthState.unauthenticated);
    } catch (e) {
      _errorMessage = 'Failed to initialize: ${e.toString()}';
      _setState(AuthState.unauthenticated);
    }
  }

  /// Login with Google ID token
  Future<bool> loginWithGoogle({required String idToken}) async {
    _setState(AuthState.loading);
    _errorMessage = null;
    _registrationsDisabledError = false;

    try {
      // Clear any old tokens first to prevent nil UUID issues
      AppLogger.debug('[AuthProvider] clearing stale tokens before login');
      await _authService.clearTokens();

      final response = await _authService.loginWithGoogle(idToken: idToken);

      if (response.isSuccess) {
        // Load user data using the access token we just received
        // This avoids reading from storage immediately after writing (web timing issue)
        final accessToken = response.data?.accessToken;
        AppLogger.debug(
          '[AuthProvider] using token from response for getCurrentUser (len=${accessToken?.length ?? 0})',
        );

        final userResponse = await _authService.getCurrentUser(
          useToken: accessToken,
        );

        if (userResponse.isSuccess && userResponse.data != null) {
          _currentUser = userResponse.data;
          _setState(AuthState.authenticated);
          AppLogger.info(
            '[AuthProvider] login successful: user=${_currentUser?.email}',
          );
          return true;
        } else {
          _errorMessage = 'Failed to load user data: ${userResponse.error}';
          _setState(AuthState.unauthenticated);
          AppLogger.error(
            '[AuthProvider] failed to load user after login: ${userResponse.error}',
          );
          return false;
        }
      } else {
        // A 403 is the closed-registrations refusal of a new
        // account. Record the kind for the localized message
        // and close the create-account entry right away.
        _registrationsDisabledError = response.statusCode == 403;
        if (_registrationsDisabledError) {
          _registrationsEnabled = false;
        }
        _errorMessage = response.error ?? 'Google login failed';
        _setState(AuthState.unauthenticated);
        AppLogger.error('[AuthProvider] login failed: $_errorMessage');
        return false;
      }
    } catch (e) {
      _errorMessage = 'Google login error: ${e.toString()}';
      _setState(AuthState.unauthenticated);
      AppLogger.error('[AuthProvider] exception during login', e);
      return false;
    }
  }

  /// Login with email and password.
  Future<AuthFlowResult> loginWithEmail({
    required String email,
    required String password,
  }) async {
    _errorMessage = null;
    try {
      await _authService.clearTokens();
      final response = await _authService.loginWithEmail(
        email: email,
        password: password,
      );
      if (!response.isSuccess) {
        _setState(AuthState.unauthenticated);
        return AuthFlowResult.invalidCredentials;
      }
      final userResponse = await _authService.getCurrentUser(
        useToken: response.data?.accessToken,
      );
      if (userResponse.isSuccess && userResponse.data != null) {
        _currentUser = userResponse.data;
        _setState(AuthState.authenticated);
        return AuthFlowResult.ok;
      }
      _setState(AuthState.unauthenticated);
      return AuthFlowResult.error;
    } catch (e) {
      AppLogger.error('[AuthProvider] email login exception', e);
      _setState(AuthState.unauthenticated);
      return AuthFlowResult.error;
    }
  }

  /// Pending registration. Generic by design: ok means the
  /// request was accepted, whatever the address state.
  Future<AuthFlowResult> register({
    required String email,
    required String password,
    required String language,
  }) async {
    final response = await _authService.register(
      email: email,
      password: password,
      language: language,
    );
    if (response.statusCode == 403) {
      _registrationsEnabled = false;
      notifyListeners();
      return AuthFlowResult.registrationsDisabled;
    }
    return _mailResult(response.statusCode, response.isSuccess);
  }

  Future<AuthFlowResult> resendVerification({required String email}) async {
    final response = await _authService.resendVerification(email: email);
    return _mailResult(response.statusCode, response.isSuccess);
  }

  Future<AuthFlowResult> requestPasswordReset({required String email}) async {
    final response = await _authService.requestPasswordReset(email: email);
    return _mailResult(response.statusCode, response.isSuccess);
  }

  AuthFlowResult _mailResult(int statusCode, bool isSuccess) {
    if (isSuccess) return AuthFlowResult.ok;
    if (statusCode == 400) return AuthFlowResult.invalidInput;
    return AuthFlowResult.error;
  }

  /// Confirms a verification link. Does not sign in.
  Future<AuthFlowResult> verifyEmail({required String token}) async {
    final response = await _authService.verifyEmail(token: token);
    if (response.isSuccess) {
      return response.data == 'already_registered'
          ? AuthFlowResult.alreadyRegistered
          : AuthFlowResult.ok;
    }
    if (response.statusCode == 400) return AuthFlowResult.invalidLink;
    return AuthFlowResult.error;
  }

  /// Confirms a reset link. On success the local session is
  /// cleared: the server revoked every refresh token.
  Future<AuthFlowResult> resetPassword({
    required String token,
    required String password,
  }) async {
    final response = await _authService.resetPassword(
      token: token,
      password: password,
    );
    if (response.isSuccess) {
      await _authService.clearTokens();
      _currentUser = null;
      _setState(AuthState.unauthenticated);
      return AuthFlowResult.ok;
    }
    if (response.statusCode == 400) return AuthFlowResult.invalidLink;
    return AuthFlowResult.error;
  }

  /// Linked sign-in methods, or null when loading failed.
  Future<List<IdentityInfo>?> getIdentities() async {
    final response = await _authService.getIdentities();
    return response.isSuccess ? response.data : null;
  }

  Future<AuthFlowResult> setPassword({
    String? currentPassword,
    required String newPassword,
  }) async {
    final response = await _authService.setPassword(
      currentPassword: currentPassword,
      newPassword: newPassword,
    );
    if (response.isSuccess) return AuthFlowResult.ok;
    return switch (response.statusCode) {
      400 => AuthFlowResult.invalidInput,
      401 => AuthFlowResult.invalidCredentials,
      403 => AuthFlowResult.freshSignInRequired,
      _ => AuthFlowResult.error,
    };
  }

  /// Links Google to the signed-in user without touching auth
  /// state. Confirmation-required carries the Google email.
  Future<LinkGoogleResult> linkGoogle({
    required String idToken,
    bool confirmDifferent = false,
  }) async {
    final response = await _authService.linkGoogle(
      idToken: idToken,
      confirmDifferent: confirmDifferent,
    );
    if (response.isSuccess) return const LinkGoogleResult.linked();
    final data = response.data;
    if (response.statusCode == 409 &&
        data != null &&
        data.status == 'confirmation_required') {
      return LinkGoogleResult.confirmationRequired(data.googleEmail ?? '');
    }
    if (response.statusCode == 409) return const LinkGoogleResult.conflict();
    return const LinkGoogleResult.error();
  }

  /// Logout user
  Future<void> logout() async {
    _setState(AuthState.loading);
    _errorMessage = null;

    try {
      await _authService.logout();
      _currentUser = null;
      _setState(AuthState.unauthenticated);
    } catch (e) {
      _errorMessage = 'Logout error: ${e.toString()}';
      // Still log out locally even if server request fails
      _currentUser = null;
      _setState(AuthState.unauthenticated);
    }
  }

  /// Refresh current user data
  Future<bool> refreshUserData() async {
    if (_state != AuthState.authenticated) {
      return false;
    }

    try {
      final userResponse = await _authService.getCurrentUser();

      if (userResponse.isSuccess && userResponse.data != null) {
        _currentUser = userResponse.data;
        notifyListeners();
        return true;
      } else {
        _errorMessage = 'Failed to refresh user data';
        return false;
      }
    } catch (e) {
      _errorMessage = 'Refresh error: ${e.toString()}';
      return false;
    }
  }

  /// Update user profile
  Future<bool> updateProfile({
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
    if (_state != AuthState.authenticated) {
      _errorMessage = 'Not authenticated';
      return false;
    }

    try {
      // capture old values before update for change detection
      final prevHeight = _currentUser?.profile.height;
      final prevWeight = _currentUser?.profile.weight;

      final response = await _authService.updateProfile(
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

      if (response.isSuccess) {
        // Refresh user data to get updated profile
        await refreshUserData();
        emitEvent?.call(ProfileUpdated());

        // write changed height/weight to health platform (fire-and-forget)
        final changedHeight = height != null && height != prevHeight
            ? height
            : null;
        final changedWeight = weight != null && weight != prevWeight
            ? weight
            : null;
        if (changedHeight != null || changedWeight != null) {
          healthDataService?.writeBodyMetrics(
            height: changedHeight,
            weight: changedWeight,
          );
        }

        return true;
      } else {
        _errorMessage = response.error ?? 'Failed to update profile';
        return false;
      }
    } catch (e) {
      _errorMessage = 'Update error: ${e.toString()}';
      return false;
    }
  }

  /// Delete user account
  Future<bool> deleteAccount() async {
    if (_state != AuthState.authenticated) {
      _errorMessage = 'Not authenticated';
      return false;
    }

    try {
      final response = await _authService.deleteAccount();

      if (response.isSuccess) {
        _currentUser = null;
        _setState(AuthState.unauthenticated);
        return true;
      } else {
        _errorMessage = response.error ?? 'Failed to delete account';
        return false;
      }
    } catch (e) {
      _errorMessage = 'Delete error: ${e.toString()}';
      return false;
    }
  }

  /// Clear error message
  void clearError() {
    _errorMessage = null;
    notifyListeners();
  }

  /// Set authentication state and notify listeners
  void _setState(AuthState newState) {
    _state = newState;
    notifyListeners();
  }
}

/// Outcome classes for email authentication flows.
enum AuthFlowResult {
  ok,
  invalidCredentials,
  invalidInput,
  invalidLink,
  alreadyRegistered,
  freshSignInRequired,
  registrationsDisabled,
  error,
}

/// Outcome of an explicit Google link attempt.
class LinkGoogleResult {
  final LinkGoogleOutcome outcome;
  final String googleEmail;

  const LinkGoogleResult.linked()
    : outcome = LinkGoogleOutcome.linked,
      googleEmail = '';

  const LinkGoogleResult.confirmationRequired(this.googleEmail)
    : outcome = LinkGoogleOutcome.confirmationRequired;

  const LinkGoogleResult.conflict()
    : outcome = LinkGoogleOutcome.conflict,
      googleEmail = '';

  const LinkGoogleResult.error()
    : outcome = LinkGoogleOutcome.error,
      googleEmail = '';
}

enum LinkGoogleOutcome { linked, confirmationRequired, conflict, error }
