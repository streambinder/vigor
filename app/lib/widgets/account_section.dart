import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:google_sign_in/google_sign_in.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../dto/identity_info.dart';
import '../generated/app_localizations.dart';
import '../providers/auth_provider.dart';
import '../screens/password_screen.dart';
import '../services/google_sign_in_service.dart';
import 'adaptive/adaptive.dart';

/// Settings account section: linked sign-in methods, password
/// state, set/change password, and explicit Google linking.
/// Loading and error states stay visible, never silently absent.
class AccountSection extends StatefulWidget {
  const AccountSection({super.key});

  @override
  State<AccountSection> createState() => _AccountSectionState();
}

class _AccountSectionState extends State<AccountSection> {
  List<IdentityInfo>? _identities;
  bool _loading = true;
  bool _busy = false;
  String? _notice;
  bool _noticeIsError = false;
  StreamSubscription<String>? _webTokens;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _webTokens?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    final provider = context.read<AuthProvider>();
    await provider.loadEmailAuthConfig();
    if (!mounted) return;
    if (!provider.emailAuthEnabled) {
      // The email surface is gated off on the instance: the
      // section renders nothing and asks for no identities.
      setState(() => _loading = false);
      return;
    }
    final identities = await provider.getIdentities();
    if (!mounted) return;
    setState(() {
      _loading = false;
      _identities = identities;
    });
    if (kIsWeb && identities != null && !_hasGoogle) {
      // The rendered web button fires the token stream; listen
      // before the user can tap it.
      await GoogleSignInService.instance.initialize();
      _webTokens ??= GoogleSignInService.instance.idTokens.listen(
        (token) => _linkWithToken(token, confirmDifferent: false),
        onError: (Object error, StackTrace stack) {
          if (mounted) {
            setState(() {
              _busy = false;
              _notice = AppLocalizations.of(context).genericAuthError;
              _noticeIsError = true;
            });
          }
        },
      );
    }
  }

  bool get _hasPassword =>
      _identities?.any((identity) => identity.provider == 'local') ?? false;

  bool get _hasGoogle =>
      _identities?.any((identity) => identity.provider == 'google') ?? false;

  Future<void> _openPasswordScreen() async {
    final changed = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => PasswordScreen(hasPassword: _hasPassword),
      ),
    );
    if (changed == true && mounted) {
      setState(() {
        _notice = AppLocalizations.of(context).passwordUpdated;
        _noticeIsError = false;
      });
      await _load();
    }
  }

  Future<void> _linkGoogle() async {
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _notice = null;
    });
    try {
      await GoogleSignInService.instance.initialize();
      // Sign out first so the picker cannot silently reuse a
      // previous Google account.
      await GoogleSignInService.instance.signOut();
      final token = await GoogleSignInService.instance.authenticate();
      if (token == null) {
        if (mounted) {
          setState(() {
            _busy = false;
            _notice = l10n.failedToGetAuthToken;
            _noticeIsError = true;
          });
        }
        return;
      }
      await _linkWithToken(token, confirmDifferent: false);
    } on GoogleSignInException catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _notice = e.code == GoogleSignInExceptionCode.canceled
              ? null
              : l10n.signInError(e.description ?? e.code.toString());
          _noticeIsError = true;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _busy = false;
          _notice = l10n.genericAuthError;
          _noticeIsError = true;
        });
      }
    }
  }

  Future<void> _linkWithToken(
    String idToken, {
    required bool confirmDifferent,
  }) async {
    final l10n = AppLocalizations.of(context);
    setState(() => _busy = true);
    final provider = context.read<AuthProvider>();
    final result = await provider.linkGoogle(
      idToken: idToken,
      confirmDifferent: confirmDifferent,
    );
    if (!mounted) return;
    switch (result.outcome) {
      case LinkGoogleOutcome.linked:
        setState(() {
          _busy = false;
          _notice = l10n.googleLinked;
          _noticeIsError = false;
        });
        await _load();
      case LinkGoogleOutcome.confirmationRequired:
        setState(() => _busy = false);
        final accountEmail = provider.currentUser?.email ?? '';
        final confirmed = await AdaptiveAlertDialog.show<bool>(
          context: context,
          title: l10n.linkDifferentEmailTitle,
          content: l10n.linkDifferentEmailBody(
            result.googleEmail,
            accountEmail,
          ),
          actions: [
            AdaptiveDialogAction(
              label: l10n.cancel,
              onPressed: () => Navigator.of(context).pop(false),
            ),
            AdaptiveDialogAction(
              label: l10n.linkGoogleConfirmAction,
              onPressed: () => Navigator.of(context).pop(true),
            ),
          ],
        );
        if (confirmed == true && mounted) {
          await _linkWithToken(idToken, confirmDifferent: true);
        }
      case LinkGoogleOutcome.conflict:
        setState(() {
          _busy = false;
          _notice = l10n.linkGoogleConflict;
          _noticeIsError = true;
        });
      case LinkGoogleOutcome.error:
        setState(() {
          _busy = false;
          _notice = l10n.genericAuthError;
          _noticeIsError = true;
        });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!context.watch<AuthProvider>().emailAuthEnabled) {
      return const SizedBox.shrink();
    }
    final l10n = AppLocalizations.of(context);
    final isDark = Theme.of(context).brightness == Brightness.dark;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Container(
              padding: VigorSpacing.paddingSm,
              decoration: BoxDecoration(
                color: VigorColors.indigoAdaptive(
                  context,
                ).withValues(alpha: 0.15),
                borderRadius: VigorRadius.radiusSm,
              ),
              child: Icon(
                Icons.account_circle,
                color: VigorColors.indigoAdaptive(context),
                size: 20,
              ),
            ),
            const SizedBox(width: VigorSpacing.sm),
            Text(
              l10n.accountSection,
              style: VigorTypography.headline.copyWith(
                fontSize: 18,
                color: VigorColors.textPrimary(context),
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.md),
        Material(
          color: isDark ? VigorColors.darkSurface : VigorColors.lightSurface,
          borderRadius: VigorRadius.radiusMd,
          clipBehavior: Clip.antiAlias,
          child: Padding(padding: VigorSpacing.paddingMd, child: _body(l10n)),
        ),
      ],
    );
  }

  Widget _body(AppLocalizations l10n) {
    if (_loading) {
      return const Center(child: AdaptiveLoadingIndicator());
    }
    if (_identities == null) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            l10n.identitiesLoadError,
            style: VigorTypography.body.copyWith(color: VigorColors.error),
          ),
          const SizedBox(height: VigorSpacing.sm),
          AdaptiveButton(
            onPressed: _load,
            isSecondary: true,
            child: Text(l10n.retryAction),
          ),
        ],
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          l10n.signInMethods,
          style: VigorTypography.label.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        for (final identity in _identities!)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: Icon(
              identity.provider == 'google' ? Icons.login : Icons.mail,
              color: VigorColors.indigoAdaptive(context),
            ),
            title: Text(
              identity.provider == 'google'
                  ? l10n.methodGoogle
                  : l10n.methodEmailPassword,
            ),
            trailing: identity.verified
                ? Chip(
                    avatar: const Icon(Icons.verified, size: 16),
                    label: Text(l10n.verifiedLabel),
                  )
                : null,
          ),
        ListTile(
          contentPadding: EdgeInsets.zero,
          leading: Icon(
            Icons.password,
            color: VigorColors.indigoAdaptive(context),
          ),
          title: Text(_hasPassword ? l10n.passwordSet : l10n.noPasswordSet),
        ),
        if (_notice != null) ...[
          const SizedBox(height: VigorSpacing.sm),
          Text(
            _notice!,
            style: VigorTypography.body.copyWith(
              color: _noticeIsError
                  ? VigorColors.error
                  : VigorColors.byakurokuAdaptive(context),
            ),
          ),
        ],
        const SizedBox(height: VigorSpacing.md),
        AdaptiveButton(
          onPressed: _busy ? null : _openPasswordScreen,
          isSecondary: true,
          child: Text(
            _hasPassword ? l10n.changePasswordAction : l10n.setPasswordAction,
          ),
        ),
        if (!_hasGoogle) ...[
          const SizedBox(height: VigorSpacing.sm),
          if (kIsWeb)
            Center(child: GoogleSignInService.instance.buildWebButton())
          else
            AdaptiveButton(
              onPressed: _busy ? null : _linkGoogle,
              isSecondary: true,
              child: Text(l10n.linkGoogleAction),
            ),
        ],
      ],
    );
  }
}
