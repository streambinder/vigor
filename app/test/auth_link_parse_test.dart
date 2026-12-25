import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/utils/auth_link.dart';

void main() {
  group('parseAuthLink', () {
    test('verify link with fragment token', () {
      final link = parseAuthLink(
        Uri.parse('https://app.example.com/auth/verify#token=abc123'),
      );
      expect(link?.purpose, AuthLinkPurpose.verify);
      expect(link?.token, 'abc123');
    });

    test('reset link with fragment token', () {
      final link = parseAuthLink(
        Uri.parse('https://app.example.com/auth/reset#token=xyz'),
      );
      expect(link?.purpose, AuthLinkPurpose.reset);
      expect(link?.token, 'xyz');
    });

    test('query token is rejected', () {
      expect(
        parseAuthLink(
          Uri.parse('https://app.example.com/auth/verify?token=abc'),
        ),
        isNull,
      );
    });

    test('missing or empty token is rejected', () {
      expect(
        parseAuthLink(Uri.parse('https://app.example.com/auth/verify')),
        isNull,
      );
      expect(
        parseAuthLink(Uri.parse('https://app.example.com/auth/verify#token=')),
        isNull,
      );
    });

    test('other paths are rejected', () {
      expect(
        parseAuthLink(Uri.parse('https://app.example.com/t/abc#token=x')),
        isNull,
      );
      expect(
        parseAuthLink(
          Uri.parse('https://app.example.com/auth/verify/extra#token=x'),
        ),
        isNull,
      );
      expect(
        parseAuthLink(Uri.parse('https://app.example.com/auth/other#token=x')),
        isNull,
      );
    });
  });

  group('parsePastedAuthLink', () {
    test('tolerates surrounding prose and whitespace', () {
      final link = parsePastedAuthLink(
        '  open this: https://app.example.com/auth/reset#token=tok42 please ',
      );
      expect(link?.purpose, AuthLinkPurpose.reset);
      expect(link?.token, 'tok42');
    });

    test('rejects text without an auth link', () {
      expect(parsePastedAuthLink('hello world'), isNull);
      expect(parsePastedAuthLink('https://app.example.com/t/abc'), isNull);
      expect(parsePastedAuthLink(''), isNull);
    });
  });
}
