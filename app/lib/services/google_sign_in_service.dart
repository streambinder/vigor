import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/widgets.dart';
import 'package:google_sign_in/google_sign_in.dart';

import '../stubs/web_only_stub.dart' as web_only;
import 'app_logger.dart';

/// One owner for Google Sign-In initialization and token
/// extraction, shared by the entry screen and settings linking.
///
/// On native, [authenticate] runs the account picker. On web
/// there is no picker call: the rendered button fires
/// [idTokens] instead.
class GoogleSignInService {
  static const String _clientId =
      '559332153701-0auu2d1c1q43u7kf5k12akdllo060flh.apps.googleusercontent.com';

  static final GoogleSignInService instance = GoogleSignInService._();

  GoogleSignInService._();

  bool _initialized = false;
  bool get isInitialized => _initialized;

  final StreamController<String> _idTokens =
      StreamController<String>.broadcast();

  /// ID tokens from the web button. Native uses [authenticate].
  Stream<String> get idTokens => _idTokens.stream;

  StreamSubscription<GoogleSignInAuthenticationEvent>? _events;

  Future<void> initialize() async {
    if (_initialized || _events != null) return;
    if (kIsWeb) {
      await GoogleSignIn.instance.initialize(clientId: _clientId);
      _events = GoogleSignIn.instance.authenticationEvents.listen(
        (event) {
          if (event is GoogleSignInAuthenticationEventSignIn) {
            final token = event.user.authentication.idToken;
            if (token != null) _idTokens.add(token);
          }
        },
        onError: (Object error, StackTrace stack) {
          AppLogger.error('[GoogleSignIn] authentication error', error, stack);
          _idTokens.addError(error, stack);
        },
      );
    } else {
      await GoogleSignIn.instance.initialize(serverClientId: _clientId);
    }
    _initialized = true;
  }

  /// Native account picker. Returns the ID token, or null when
  /// Google handed back no token. Throws [GoogleSignInException]
  /// on cancellation and errors.
  Future<String?> authenticate() async {
    final account = await GoogleSignIn.instance.authenticate(
      scopeHint: ['email', 'profile'],
    );
    return account.authentication.idToken;
  }

  /// Signs out of Google so the next picker cannot silently
  /// reuse the previous account. Linking depends on this.
  Future<void> signOut() async {
    try {
      await GoogleSignIn.instance.signOut();
    } catch (e) {
      AppLogger.warning('[GoogleSignIn] sign-out failed', e);
    }
  }

  /// The web sign-in button. Call only on web.
  Widget buildWebButton() {
    return web_only.renderButton(
      configuration: const web_only.GSIButtonConfiguration(
        type: web_only.GSIButtonType.standard,
        theme: web_only.GSIButtonTheme.outline,
        size: web_only.GSIButtonSize.large,
        text: web_only.GSIButtonText.signinWith,
        shape: web_only.GSIButtonShape.rectangular,
      ),
    );
  }
}
