import 'package:material_ui/material_ui.dart';

import '../generated/app_localizations.dart';

/// Email field with autofill, shared by every auth form.
class EmailField extends StatelessWidget {
  final TextEditingController controller;
  final TextInputAction textInputAction;
  final ValueChanged<String>? onSubmitted;

  const EmailField({
    super.key,
    required this.controller,
    this.textInputAction = TextInputAction.next,
    this.onSubmitted,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return TextFormField(
      controller: controller,
      keyboardType: TextInputType.emailAddress,
      textInputAction: textInputAction,
      autofillHints: const [AutofillHints.email, AutofillHints.username],
      autocorrect: false,
      enableSuggestions: false,
      onFieldSubmitted: onSubmitted,
      decoration: InputDecoration(
        labelText: l10n.emailLabel,
        border: const OutlineInputBorder(),
      ),
      validator: (value) {
        final email = (value ?? '').trim();
        final at = email.indexOf('@');
        final valid =
            at > 0 &&
            at == email.lastIndexOf('@') &&
            email.substring(at + 1).contains('.') &&
            !email.contains(' ');
        return valid ? null : l10n.invalidEmail;
      },
    );
  }
}

/// Password field with show/hide toggle and autofill. Paste and
/// password managers stay welcome: no input formatters.
class PasswordField extends StatefulWidget {
  final TextEditingController controller;
  final String label;
  final bool isNewPassword;
  final TextInputAction textInputAction;
  final ValueChanged<String>? onSubmitted;
  final String? Function(String?)? validator;

  const PasswordField({
    super.key,
    required this.controller,
    required this.label,
    this.isNewPassword = false,
    this.textInputAction = TextInputAction.done,
    this.onSubmitted,
    this.validator,
  });

  @override
  State<PasswordField> createState() => _PasswordFieldState();
}

class _PasswordFieldState extends State<PasswordField> {
  bool _obscured = true;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return TextFormField(
      controller: widget.controller,
      obscureText: _obscured,
      textInputAction: widget.textInputAction,
      autofillHints: [
        widget.isNewPassword
            ? AutofillHints.newPassword
            : AutofillHints.password,
      ],
      autocorrect: false,
      enableSuggestions: false,
      onFieldSubmitted: widget.onSubmitted,
      decoration: InputDecoration(
        labelText: widget.label,
        border: const OutlineInputBorder(),
        suffixIcon: IconButton(
          icon: Icon(_obscured ? Icons.visibility : Icons.visibility_off),
          tooltip: _obscured ? l10n.showPassword : l10n.hidePassword,
          onPressed: () => setState(() => _obscured = !_obscured),
        ),
      ),
      validator: widget.validator,
    );
  }
}

/// Client mirror of the server password policy: 12 to 128
/// characters, no composition rules, not the email name.
/// The server stays authoritative.
String? validateNewPassword(
  AppLocalizations l10n,
  String? value, {
  String email = '',
}) {
  final password = value ?? '';
  final length = password.runes.length;
  if (length < 12 || length > 128) return l10n.passwordLengthRule;
  final local = email.trim().split('@').first.toLowerCase();
  if (local.isNotEmpty && password.toLowerCase() == local) {
    return l10n.passwordEqualsEmail;
  }
  return null;
}
