import 'package:flutter/foundation.dart';

import '../models/user.dart';
import '../services/app_event.dart';
import '../services/app_logger.dart';
import '../services/auth_service.dart';
import '../services/health_data_service.dart';
import '../services/secure_storage_service.dart';

/// Authentication state
enum AuthState {
  initial,
  authenticated,
  unauthenticated,
  loading,
}

/// Authentication provider for managing auth state
class AuthProvider with ChangeNotifier {
  final AuthService _authService;

  AuthState _state = AuthState.initial;
  User? _currentUser;
  String? _errorMessage;

  /// event callback set by ServiceLocator after creation
  void Function(AppEvent)? emitEvent;

  /// set by main.dart after service locator is ready — used to write
  /// height/weight back to the health platform on profile update
  HealthDataService? healthDataService;

  AuthProvider({
    AuthService? authService,
    SecureStorageService? storage,
  }) : _authService = authService ?? AuthService(storageService: storage);

  // Getters
  AuthState get state => _state;
  User? get currentUser => _currentUser;
  String? get errorMessage => _errorMessage;
  bool get isAuthenticated => _state == AuthState.authenticated;
  bool get isLoading => _state == AuthState.loading;

  /// Initialize authentication state
  /// Checks if user has stored tokens and attempts to refresh them
  Future<void> initialize() async {
    _setState(AuthState.loading);
    _errorMessage = null;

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
  Future<bool> loginWithGoogle({
    required String idToken,
  }) async {
    _setState(AuthState.loading);
    _errorMessage = null;

    try {
      // Clear any old tokens first to prevent nil UUID issues
      AppLogger.debug('[AuthProvider] clearing stale tokens before login');
      await _authService.clearTokens();

      final response = await _authService.loginWithGoogle(
        idToken: idToken,
      );

      if (response.isSuccess) {
        // Load user data using the access token we just received
        // This avoids reading from storage immediately after writing (web timing issue)
        final accessToken = response.data?.accessToken;
        AppLogger.debug('[AuthProvider] using token from response for getCurrentUser (len=${accessToken?.length ?? 0})');

        final userResponse = await _authService.getCurrentUser(
          useToken: accessToken,
        );

        if (userResponse.isSuccess && userResponse.data != null) {
          _currentUser = userResponse.data;
          _setState(AuthState.authenticated);
          AppLogger.info('[AuthProvider] login successful: user=${_currentUser?.email}');
          return true;
        } else {
          _errorMessage = 'Failed to load user data: ${userResponse.error}';
          _setState(AuthState.unauthenticated);
          AppLogger.error('[AuthProvider] failed to load user after login: ${userResponse.error}');
          return false;
        }
      } else {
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
        final changedHeight = height != null && height != prevHeight ? height : null;
        final changedWeight = weight != null && weight != prevWeight ? weight : null;
        if (changedHeight != null || changedWeight != null) {
          healthDataService?.writeBodyMetrics(height: changedHeight, weight: changedWeight);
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
