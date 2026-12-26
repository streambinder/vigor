import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/auth_tokens.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/secure_storage_service.dart';

class _RefusingAuthService extends AuthService {
  _RefusingAuthService() : super(storageService: SecureStorageService());

  @override
  Future<void> clearTokens() async {}

  @override
  Future<ApiResponse<AuthTokens>> loginWithGoogle({
    required String idToken,
  }) async {
    return ApiResponse.error('registrations are disabled', 403);
  }

  @override
  Future<ApiResponse<String>> register({
    required String email,
    required String password,
    required String language,
  }) async {
    return ApiResponse.error('registrations are disabled', 403);
  }
}

void main() {
  test('google 403 records the closed-registrations refusal', () async {
    final provider = AuthProvider(authService: _RefusingAuthService());
    expect(provider.registrationsEnabled, isTrue);
    final success = await provider.loginWithGoogle(idToken: 'fake');
    expect(success, isFalse);
    expect(provider.registrationsDisabledError, isTrue);
    expect(provider.registrationsEnabled, isFalse);
  });

  test('register 403 returns the dedicated result', () async {
    final provider = AuthProvider(authService: _RefusingAuthService());
    final result = await provider.register(
      email: 'new@example.com',
      password: 'long-enough-password',
      language: 'en',
    );
    expect(result, AuthFlowResult.registrationsDisabled);
    expect(provider.registrationsEnabled, isFalse);
  });
}
