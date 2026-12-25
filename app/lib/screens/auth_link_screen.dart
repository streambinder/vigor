import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../providers/auth_provider.dart';
import '../utils/auth_link.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/auth_fields.dart';

/// Confirmation screen for a verification or reset link.
///
/// Opening the link consumes nothing: the token posts only on
/// the explicit tap, so mail scanners that prefetch links
/// cannot burn it.
class AuthLinkScreen extends StatefulWidget {
  final AuthLink link;

  const AuthLinkScreen({super.key, required this.link});

  @override
  State<AuthLinkScreen> createState() => _AuthLinkScreenState();
}

class _AuthLinkScreenState extends State<AuthLinkScreen> {
  final _formKey = GlobalKey<FormState>();
  final _password = TextEditingController();
  final _confirm = TextEditingController();
  bool _busy = false;
  String? _notice;
  bool _done = false;

  bool get _isVerify => widget.link.purpose == AuthLinkPurpose.verify;

  @override
  void dispose() {
    _password.dispose();
    _confirm.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final l10n = AppLocalizations.of(context);
    if (!_isVerify && !(_formKey.currentState?.validate() ?? false)) return;
    setState(() {
      _busy = true;
      _notice = null;
    });
    final provider = context.read<AuthProvider>();
    final result = _isVerify
        ? await provider.verifyEmail(token: widget.link.token)
        : await provider.resetPassword(
            token: widget.link.token,
            password: _password.text,
          );
    if (!mounted) return;
    setState(() {
      _busy = false;
      switch (result) {
        case AuthFlowResult.ok:
          _done = true;
          _notice = _isVerify ? l10n.verifyEmailDone : l10n.resetPasswordDone;
        case AuthFlowResult.alreadyRegistered:
          _done = true;
          _notice = l10n.alreadyRegisteredNotice;
        case AuthFlowResult.invalidLink:
          _notice = l10n.authLinkInvalid;
        default:
          _notice = l10n.genericAuthError;
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AdaptiveScaffold(
      appBar: AdaptiveAppBar(
        title: Text(
          _isVerify ? l10n.verifyEmailTitle : l10n.resetPasswordTitle,
        ),
      ),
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
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Icon(
                        _isVerify ? Icons.mark_email_read : Icons.lock_reset,
                        size: 48,
                        color: VigorColors.indigoAdaptive(context),
                      ),
                      const SizedBox(height: VigorSpacing.md),
                      Text(
                        _isVerify ? l10n.verifyEmailBody : l10n.resetLinkBody,
                        style: VigorTypography.body.copyWith(
                          color: VigorColors.textPrimary(context),
                        ),
                        textAlign: TextAlign.center,
                      ),
                      if (!_isVerify && !_done) ...[
                        const SizedBox(height: VigorSpacing.lg),
                        PasswordField(
                          controller: _password,
                          label: l10n.newPasswordLabel,
                          isNewPassword: true,
                          textInputAction: TextInputAction.next,
                          validator: (value) =>
                              validateNewPassword(l10n, value),
                        ),
                        const SizedBox(height: VigorSpacing.md),
                        PasswordField(
                          controller: _confirm,
                          label: l10n.confirmPasswordLabel,
                          isNewPassword: true,
                          onSubmitted: (_) => _submit(),
                          validator: (value) => value == _password.text
                              ? null
                              : l10n.passwordMismatch,
                        ),
                      ],
                      if (_notice != null) ...[
                        const SizedBox(height: VigorSpacing.md),
                        Text(
                          _notice!,
                          style: VigorTypography.body.copyWith(
                            color: _done
                                ? VigorColors.byakurokuAdaptive(context)
                                : VigorColors.error,
                          ),
                          textAlign: TextAlign.center,
                        ),
                      ],
                      const SizedBox(height: VigorSpacing.lg),
                      if (_done)
                        AdaptiveButton(
                          onPressed: () => Navigator.of(context).pop(),
                          useGradient: true,
                          child: Text(l10n.backToSignIn),
                        )
                      else
                        AdaptiveButton(
                          onPressed: _busy ? null : _submit,
                          useGradient: true,
                          child: _busy
                              ? const SizedBox(
                                  height: 20,
                                  width: 20,
                                  child: AdaptiveLoadingIndicator(
                                    color: Colors.white,
                                  ),
                                )
                              : Text(
                                  _isVerify
                                      ? l10n.verifyEmailAction
                                      : l10n.resetPasswordAction,
                                ),
                        ),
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
}

/// Paste-a-link fallback, for mail read on another device.
/// Returns the parsed link, or null when cancelled.
Future<AuthLink?> showPasteAuthLinkDialog(BuildContext context) {
  final l10n = AppLocalizations.of(context);
  final controller = TextEditingController();
  String? error;
  return showDialog<AuthLink>(
    context: context,
    builder: (context) => StatefulBuilder(
      builder: (context, setState) => AlertDialog(
        title: Text(l10n.pasteLinkTitle),
        content: TextField(
          controller: controller,
          autofocus: true,
          autocorrect: false,
          enableSuggestions: false,
          decoration: InputDecoration(
            labelText: l10n.pasteLinkHint,
            errorText: error,
            border: const OutlineInputBorder(),
          ),
        ),
        actions: [
          AdaptiveTextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(l10n.cancel),
          ),
          AdaptiveTextButton(
            onPressed: () {
              final link = parsePastedAuthLink(controller.text);
              if (link == null) {
                setState(() => error = l10n.pasteLinkInvalid);
                return;
              }
              Navigator.of(context).pop(link);
            },
            child: Text(l10n.pasteLinkAction),
          ),
        ],
      ),
    ),
  );
}
