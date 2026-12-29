import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/dto/post_activity_swap_request.dart';

void main() {
  group('workout swap strings', () {
    test('all ten locales carry the workout swap keys', () {
      const keys = ['exerciseSwapped', 'failedToSwapExercise'];
      for (final locale in [
        'de',
        'en',
        'es',
        'fr',
        'it',
        'ja',
        'ko',
        'pt',
        'ru',
        'zh',
      ]) {
        final arb =
            jsonDecode(File('l10n/app_$locale.arb').readAsStringSync())
                as Map<String, dynamic>;
        for (final key in keys) {
          expect(arb[key], isA<String>(), reason: '$locale $key');
          expect(
            (arb[key] as String).isNotEmpty,
            isTrue,
            reason: '$locale $key',
          );
        }
      }
    });
  });

  group('workout swap request', () {
    test('serializes the chosen canonical exercise id', () {
      final request = PostActivitySwapRequest(exerciseId: 'deadlift');
      expect(request.toJson(), {'exercise_id': 'deadlift'});
      final roundTrip = PostActivitySwapRequest.fromJson(request.toJson());
      expect(roundTrip.exerciseId, 'deadlift');
    });
  });
}
