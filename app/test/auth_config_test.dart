import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vigor/services/api_service.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/secure_storage_service.dart';

AuthService serviceAnswering(http.Response response) {
  return AuthService(
    apiService: ApiService(client: MockClient((request) async => response)),
    storageService: SecureStorageService(),
  );
}

void main() {
  test('config true enables the email surface', () async {
    final service = serviceAnswering(
      http.Response('{"email_auth_enabled":true}', 200),
    );
    expect(await service.emailAuthEnabled(), isTrue);
  });

  test('config false keeps the surface hidden', () async {
    final service = serviceAnswering(
      http.Response('{"email_auth_enabled":false}', 200),
    );
    expect(await service.emailAuthEnabled(), isFalse);
  });

  test('an old backend without the endpoint fails closed', () async {
    final service = serviceAnswering(http.Response('not found', 404));
    expect(await service.emailAuthEnabled(), isFalse);
  });

  test('a malformed answer fails closed', () async {
    for (final body in [
      '{"email_auth_enabled":"true"}',
      '{"email_auth_enabled":1}',
      '{}',
      'not json',
    ]) {
      final service = serviceAnswering(http.Response(body, 200));
      expect(await service.emailAuthEnabled(), isFalse, reason: body);
    }
  });

  test('config reports both surface states', () async {
    final service = serviceAnswering(
      http.Response(
        '{"email_auth_enabled":true,"registrations_enabled":false}',
        200,
      ),
    );
    final config = await service.authConfig();
    expect(config.emailAuthEnabled, isTrue);
    expect(config.registrationsEnabled, isFalse);
  });

  test('a missing registrations field reads as open', () async {
    final service = serviceAnswering(
      http.Response('{"email_auth_enabled":true}', 200),
    );
    final config = await service.authConfig();
    expect(config.emailAuthEnabled, isTrue);
    expect(config.registrationsEnabled, isTrue);
  });

  test('a malformed registrations field reads as open', () async {
    for (final body in [
      '{"email_auth_enabled":true,"registrations_enabled":"false"}',
      '{"email_auth_enabled":true,"registrations_enabled":0}',
      '{"email_auth_enabled":true,"registrations_enabled":null}',
    ]) {
      final service = serviceAnswering(http.Response(body, 200));
      final config = await service.authConfig();
      expect(config.emailAuthEnabled, isTrue, reason: body);
      expect(config.registrationsEnabled, isTrue, reason: body);
    }
  });

  test('an old backend reads email closed and registrations open', () async {
    final service = serviceAnswering(http.Response('not found', 404));
    final config = await service.authConfig();
    expect(config.emailAuthEnabled, isFalse);
    expect(config.registrationsEnabled, isTrue);
  });

  test('a network error fails closed', () async {
    final service = AuthService(
      apiService: ApiService(
        client: MockClient((request) async {
          throw http.ClientException('boom');
        }),
      ),
      storageService: SecureStorageService(),
    );
    expect(await service.emailAuthEnabled(), isFalse);
  });
}
