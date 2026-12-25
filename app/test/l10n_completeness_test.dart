import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// gen-l10n falls back to the template for missing keys, so
/// completeness needs its own gate: every locale carries
/// exactly the template key set.
void main() {
  test('all locales carry the template key set', () {
    Set<String> keysOf(String locale) {
      final decoded =
          jsonDecode(File('l10n/app_$locale.arb').readAsStringSync())
              as Map<String, dynamic>;
      return decoded.keys.where((key) => !key.startsWith('@')).toSet();
    }

    final template = keysOf('en');
    for (final locale in [
      'it',
      'es',
      'fr',
      'de',
      'pt',
      'ru',
      'zh',
      'ja',
      'ko',
    ]) {
      final keys = keysOf(locale);
      expect(
        keys.difference(template),
        isEmpty,
        reason: '$locale has keys the template lacks',
      );
      expect(
        template.difference(keys),
        isEmpty,
        reason: '$locale misses template keys',
      );
    }
  });
}
