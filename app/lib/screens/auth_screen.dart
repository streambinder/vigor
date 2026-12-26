import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:google_sign_in/google_sign_in.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../providers/auth_provider.dart';
import '../providers/locale_provider.dart';
import '../services/app_logger.dart';
import '../services/google_sign_in_service.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/auth_fields.dart';
import '../widgets/vigor_logo.dart';
import 'auth_link_screen.dart';

enum _AuthMode { entry, login, register, checkMail, resetRequest }

/// Unauthenticated entry: Google, email sign-in, registration,
/// password reset, and the paste-a-link fallback. Modes switch
/// in place, so a successful sign-in swaps the whole screen for
/// home with no pushed route left on top.
class AuthScreen extends StatefulWidget {
  const AuthScreen({super.key});

  @override
  State<AuthScreen> createState() => _AuthScreenState();
}

class _AuthScreenState extends State<AuthScreen> {
  final _formKey = GlobalKey<FormState>();
  final _email = TextEditingController();
  final _password = TextEditingController();
  final _confirm = TextEditingController();

  _AuthMode _mode = _AuthMode.entry;
  bool _googleReady = false;
  bool _busy = false;
  bool _resendSent = false;
  String? _error;
  StreamSubscription<String>? _webTokens;

  @override
  void initState() {
    super.initState();
    _initializeGoogle();
    context.read<AuthProvider>().loadAuthConfig();
  }

  @override
  void dispose() {
    _webTokens?.cancel();
    _email.dispose();
    _password.dispose();
    _confirm.dispose();
    super.dispose();
  }

  Future<void> _initializeGoogle() async {
    try {
      await GoogleSignInService.instance.initialize();
      if (kIsWeb) {
        _webTokens = GoogleSignInService.instance.idTokens.listen(
          _signInWithGoogleToken,
          onError: (Object error, StackTrace stack) {
            if (error is GoogleSignInException &&
                error.code == GoogleSignInExceptionCode.canceled) {
              return;
            }
            if (mounted) {
              setState(
                () => _error = AppLocalizations.of(
                  context,
                ).signInError(error.toString()),
              );
            }
          },
        );
      }
      if (mounted) setState(() => _googleReady = true);
    } catch (e) {
      AppLogger.error('[AuthScreen] Google init failed: $e');
      if (mounted) {
        setState(() {
          _error = AppLocalizations.of(context).failedToInitializeGoogleSignIn;
        });
      }
    }
  }

  Future<void> _handleGoogleButton() async {
    final l10n = AppLocalizations.of(context);
    if (!_googleReady) {
      setState(() => _error = l10n.googleSignInInitializing);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final token = await GoogleSignInService.instance.authenticate();
      if (token == null) {
        if (mounted) {
          setState(() {
            _busy = false;
            _error = l10n.failedToGetAuthToken;
          });
        }
        return;
      }
      await _signInWithGoogleToken(token);
    } on GoogleSignInException catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = e.code == GoogleSignInExceptionCode.canceled
              ? null
              : l10n.signInError(e.description ?? e.code.toString());
        });
      }
      await GoogleSignInService.instance.signOut();
    } catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = l10n.errorProcessingSignIn(e.toString());
        });
      }
      await GoogleSignInService.instance.signOut();
    }
  }

  Future<void> _signInWithGoogleToken(String idToken) async {
    if (_busy && _mode != _AuthMode.entry) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final provider = context.read<AuthProvider>();
    final success = await provider.loginWithGoogle(idToken: idToken);
    if (!success) {
      await GoogleSignInService.instance.signOut();
      if (mounted) {
        final l10n = AppLocalizations.of(context);
        setState(() {
          _busy = false;
          _error = provider.registrationsDisabledError
              ? l10n.registrationsDisabled
              : provider.errorMessage ?? l10n.googleSignInFailed;
        });
      }
    }
    // On success the wrapper swaps this screen for home.
  }

  void _switchMode(_AuthMode mode) {
    setState(() {
      _mode = mode;
      _error = null;
      _resendSent = false;
    });
  }

  Future<void> _submitLogin() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    final result = await context.read<AuthProvider>().loginWithEmail(
      email: _email.text.trim(),
      password: _password.text,
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      _error = switch (result) {
        AuthFlowResult.ok => null,
        AuthFlowResult.invalidCredentials => l10n.invalidCredentials,
        _ => l10n.genericAuthError,
      };
    });
  }

  Future<void> _submitRegister() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    final language = context.read<LocaleProvider>().locale.languageCode;
    final result = await context.read<AuthProvider>().register(
      email: _email.text.trim(),
      password: _password.text,
      language: language,
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (result == AuthFlowResult.ok) {
        _mode = _AuthMode.checkMail;
        _resendSent = false;
      } else {
        _error = switch (result) {
          AuthFlowResult.invalidInput => l10n.invalidEmail,
          AuthFlowResult.registrationsDisabled => l10n.registrationsDisabled,
          _ => l10n.genericAuthError,
        };
      }
    });
  }

  Future<void> _submitResetRequest() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    final result = await context.read<AuthProvider>().requestPasswordReset(
      email: _email.text.trim(),
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (result == AuthFlowResult.ok) {
        _mode = _AuthMode.checkMail;
        _resendSent = false;
      } else {
        _error = result == AuthFlowResult.invalidInput
            ? l10n.invalidEmail
            : l10n.genericAuthError;
      }
    });
  }

  Future<void> _resend() async {
    setState(() => _busy = true);
    await context.read<AuthProvider>().resendVerification(
      email: _email.text.trim(),
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      _resendSent = true;
    });
  }

  Future<void> _pasteLink() async {
    final link = await showPasteAuthLinkDialog(context);
    if (link == null || !mounted) return;
    await Navigator.of(
      context,
    ).push(MaterialPageRoute(builder: (_) => AuthLinkScreen(link: link)));
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AdaptiveScaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: VigorSpacing.paddingLg,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Form(
                key: _formKey,
                child: AutofillGroup(
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      const VigorLogo(size: 80),
                      const SizedBox(height: VigorSpacing.md),
                      Text(
                        l10n.appName.toUpperCase(),
                        style: VigorTypography.display.copyWith(
                          color: VigorColors.textPrimary(context),
                          letterSpacing: 4,
                        ),
                        textAlign: TextAlign.center,
                      ),
                      const SizedBox(height: VigorSpacing.sm),
                      Text(
                        l10n.appTagline,
                        style: VigorTypography.body.copyWith(
                          color: VigorColors.textSecondary(context),
                        ),
                        textAlign: TextAlign.center,
                      ),
                      const SizedBox(height: VigorSpacing.xxl),
                      ..._modeBody(l10n),
                      if (_error != null) ...[
                        const SizedBox(height: VigorSpacing.md),
                        Container(
                          padding: VigorSpacing.paddingMd,
                          decoration: BoxDecoration(
                            color: VigorColors.error.withValues(alpha: 0.1),
                            borderRadius: VigorRadius.radiusMd,
                            border: Border.all(
                              color: VigorColors.error.withValues(alpha: 0.3),
                            ),
                          ),
                          child: Text(
                            _error!,
                            style: VigorTypography.body.copyWith(
                              color: VigorColors.error,
                            ),
                            textAlign: TextAlign.center,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _modeBody(AppLocalizations l10n) {
    final provider = context.watch<AuthProvider>();
    // With the email surface gated off on the instance, the
    // entry is Google-only and every email mode is unreachable.
    if (!provider.emailAuthEnabled) {
      return _entryBody(l10n, emailEnabled: false);
    }
    // Closed registrations hide create-account and make the
    // register mode unreachable; sign-in modes stay.
    final registrationsEnabled = provider.registrationsEnabled;
    return switch (_mode) {
      _AuthMode.entry => _entryBody(
        l10n,
        registrationsEnabled: registrationsEnabled,
      ),
      _AuthMode.login => _loginBody(l10n),
      _AuthMode.register =>
        registrationsEnabled
            ? _registerBody(l10n)
            : _entryBody(l10n, registrationsEnabled: false),
      _AuthMode.resetRequest => _resetBody(l10n),
      _AuthMode.checkMail => _checkMailBody(l10n),
    };
  }

  Widget _busyOrLabel(String label) {
    if (!_busy) return Text(label);
    return const SizedBox(
      height: 20,
      width: 20,
      child: AdaptiveLoadingIndicator(color: Colors.white),
    );
  }

  List<Widget> _entryBody(
    AppLocalizations l10n, {
    bool emailEnabled = true,
    bool registrationsEnabled = true,
  }) {
    return [
      if (!_googleReady)
        const Center(child: AdaptiveLoadingIndicator())
      else if (kIsWeb)
        Center(child: GoogleSignInService.instance.buildWebButton())
      else
        AdaptiveButton(
          onPressed: _busy ? null : _handleGoogleButton,
          useGradient: true,
          child: _busy
              ? Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    const SizedBox(
                      height: 20,
                      width: 20,
                      child: AdaptiveLoadingIndicator(color: Colors.white),
                    ),
                    const SizedBox(width: VigorSpacing.sm),
                    Text(l10n.signingIn),
                  ],
                )
              : Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    const Icon(Icons.login, size: 24, color: Colors.white),
                    const SizedBox(width: VigorSpacing.sm),
                    Text(l10n.signInWithGoogle),
                  ],
                ),
        ),
      if (emailEnabled) ...[
        const SizedBox(height: VigorSpacing.md),
        AdaptiveButton(
          onPressed: _busy ? null : () => _switchMode(_AuthMode.login),
          isSecondary: true,
          child: Text(l10n.signInWithEmail),
        ),
        if (registrationsEnabled) ...[
          const SizedBox(height: VigorSpacing.sm),
          AdaptiveTextButton(
            onPressed: _busy ? null : () => _switchMode(_AuthMode.register),
            child: Text(l10n.createAccount),
          ),
        ],
        AdaptiveTextButton(
          onPressed: _busy ? null : _pasteLink,
          child: Text(l10n.haveAuthLink),
        ),
      ],
    ];
  }

  List<Widget> _loginBody(AppLocalizations l10n) {
    return [
      EmailField(controller: _email),
      const SizedBox(height: VigorSpacing.md),
      PasswordField(
        controller: _password,
        label: l10n.passwordLabel,
        onSubmitted: (_) => _submitLogin(),
        validator: (value) =>
            (value == null || value.isEmpty) ? l10n.required : null,
      ),
      const SizedBox(height: VigorSpacing.lg),
      AdaptiveButton(
        onPressed: _busy ? null : _submitLogin,
        useGradient: true,
        child: _busyOrLabel(l10n.signInAction),
      ),
      const SizedBox(height: VigorSpacing.sm),
      AdaptiveTextButton(
        onPressed: _busy ? null : () => _switchMode(_AuthMode.resetRequest),
        child: Text(l10n.forgotPassword),
      ),
      AdaptiveTextButton(
        onPressed: _busy ? null : () => _switchMode(_AuthMode.entry),
        child: Text(l10n.backToSignIn),
      ),
    ];
  }

  List<Widget> _registerBody(AppLocalizations l10n) {
    return [
      EmailField(controller: _email),
      const SizedBox(height: VigorSpacing.md),
      PasswordField(
        controller: _password,
        label: l10n.passwordLabel,
        isNewPassword: true,
        textInputAction: TextInputAction.next,
        validator: (value) =>
            validateNewPassword(l10n, value, email: _email.text),
      ),
      const SizedBox(height: VigorSpacing.md),
      PasswordField(
        controller: _confirm,
        label: l10n.confirmPasswordLabel,
        isNewPassword: true,
        onSubmitted: (_) => _submitRegister(),
        validator: (value) =>
            value == _password.text ? null : l10n.passwordMismatch,
      ),
      const SizedBox(height: VigorSpacing.lg),
      AdaptiveButton(
        onPressed: _busy ? null : _submitRegister,
        useGradient: true,
        child: _busyOrLabel(l10n.createAccount),
      ),
      const SizedBox(height: VigorSpacing.sm),
      AdaptiveTextButton(
        onPressed: _busy ? null : () => _switchMode(_AuthMode.entry),
        child: Text(l10n.backToSignIn),
      ),
    ];
  }

  List<Widget> _resetBody(AppLocalizations l10n) {
    return [
      Text(
        l10n.resetPasswordTitle,
        style: VigorTypography.headline.copyWith(
          color: VigorColors.textPrimary(context),
        ),
        textAlign: TextAlign.center,
      ),
      const SizedBox(height: VigorSpacing.md),
      EmailField(
        controller: _email,
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => _submitResetRequest(),
      ),
      const SizedBox(height: VigorSpacing.lg),
      AdaptiveButton(
        onPressed: _busy ? null : _submitResetRequest,
        useGradient: true,
        child: _busyOrLabel(l10n.sendResetLink),
      ),
      const SizedBox(height: VigorSpacing.sm),
      AdaptiveTextButton(
        onPressed: _busy ? null : () => _switchMode(_AuthMode.login),
        child: Text(l10n.backToSignIn),
      ),
    ];
  }

  List<Widget> _checkMailBody(AppLocalizations l10n) {
    return [
      Icon(
        Icons.mark_email_unread,
        size: 48,
        color: VigorColors.indigoAdaptive(context),
      ),
      const SizedBox(height: VigorSpacing.md),
      Text(
        l10n.checkMailTitle,
        style: VigorTypography.headline.copyWith(
          color: VigorColors.textPrimary(context),
        ),
        textAlign: TextAlign.center,
      ),
      const SizedBox(height: VigorSpacing.sm),
      Text(
        l10n.checkMailBody,
        style: VigorTypography.body.copyWith(
          color: VigorColors.textSecondary(context),
        ),
        textAlign: TextAlign.center,
      ),
      if (_resendSent) ...[
        const SizedBox(height: VigorSpacing.md),
        Text(
          l10n.resendSent,
          style: VigorTypography.body.copyWith(
            color: VigorColors.byakurokuAdaptive(context),
          ),
          textAlign: TextAlign.center,
        ),
      ],
      const SizedBox(height: VigorSpacing.lg),
      AdaptiveButton(
        onPressed: _busy ? null : _resend,
        isSecondary: true,
        child: _busyOrLabel(l10n.resendEmail),
      ),
      const SizedBox(height: VigorSpacing.sm),
      AdaptiveTextButton(
        onPressed: _busy ? null : _pasteLink,
        child: Text(l10n.haveAuthLink),
      ),
      AdaptiveTextButton(
        onPressed: _busy ? null : () => _switchMode(_AuthMode.login),
        child: Text(l10n.backToSignIn),
      ),
    ];
  }
}
