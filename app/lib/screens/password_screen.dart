import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../generated/app_localizations.dart';
import '../providers/auth_provider.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/auth_fields.dart';

/// Sets the first password or changes the current one.
/// Returns true through the navigator when the password changed.
class PasswordScreen extends StatefulWidget {
  final bool hasPassword;

  const PasswordScreen({super.key, required this.hasPassword});

  @override
  State<PasswordScreen> createState() => _PasswordScreenState();
}

class _PasswordScreenState extends State<PasswordScreen> {
  final _formKey = GlobalKey<FormState>();
  final _current = TextEditingController();
  final _new = TextEditingController();
  final _confirm = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _current.dispose();
    _new.dispose();
    _confirm.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final l10n = AppLocalizations.of(context);
    setState(() {
      _busy = true;
      _error = null;
    });
    final result = await context.read<AuthProvider>().setPassword(
      currentPassword: widget.hasPassword ? _current.text : null,
      newPassword: _new.text,
    );
    if (!mounted) return;
    if (result == AuthFlowResult.ok) {
      Navigator.of(context).pop(true);
      return;
    }
    setState(() {
      _busy = false;
      _error = switch (result) {
        AuthFlowResult.invalidCredentials => l10n.invalidCredentials,
        AuthFlowResult.freshSignInRequired => l10n.freshSignInRequired,
        AuthFlowResult.invalidInput => l10n.passwordLengthRule,
        _ => l10n.genericAuthError,
      };
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final email = context.read<AuthProvider>().currentUser?.email ?? '';
    return AdaptiveScaffold(
      appBar: AdaptiveAppBar(
        title: Text(
          widget.hasPassword
              ? l10n.changePasswordAction
              : l10n.setPasswordAction,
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
                      if (widget.hasPassword) ...[
                        PasswordField(
                          controller: _current,
                          label: l10n.currentPasswordLabel,
                          textInputAction: TextInputAction.next,
                          validator: (value) => (value == null || value.isEmpty)
                              ? l10n.required
                              : null,
                        ),
                        const SizedBox(height: VigorSpacing.md),
                      ],
                      PasswordField(
                        controller: _new,
                        label: l10n.newPasswordLabel,
                        isNewPassword: true,
                        textInputAction: TextInputAction.next,
                        validator: (value) =>
                            validateNewPassword(l10n, value, email: email),
                      ),
                      const SizedBox(height: VigorSpacing.md),
                      PasswordField(
                        controller: _confirm,
                        label: l10n.confirmPasswordLabel,
                        isNewPassword: true,
                        onSubmitted: (_) => _submit(),
                        validator: (value) =>
                            value == _new.text ? null : l10n.passwordMismatch,
                      ),
                      if (_error != null) ...[
                        const SizedBox(height: VigorSpacing.md),
                        Text(
                          _error!,
                          style: VigorTypography.body.copyWith(
                            color: VigorColors.error,
                          ),
                          textAlign: TextAlign.center,
                        ),
                      ],
                      const SizedBox(height: VigorSpacing.lg),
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
                                widget.hasPassword
                                    ? l10n.changePasswordAction
                                    : l10n.setPasswordAction,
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
