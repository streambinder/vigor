/// A verification or password-reset link from an email.
///
/// The token rides in the URL fragment, so it never reaches a
/// server log. Opening a link consumes nothing: the confirmation
/// screen posts the token only after an explicit tap.
class AuthLink {
  final AuthLinkPurpose purpose;
  final String token;

  const AuthLink({required this.purpose, required this.token});

  @override
  bool operator ==(Object other) =>
      other is AuthLink && other.purpose == purpose && other.token == token;

  @override
  int get hashCode => Object.hash(purpose, token);
}

enum AuthLinkPurpose { verify, reset }

/// Parses [uri] as an auth link, or returns null.
///
/// Accepts only `/auth/verify` and `/auth/reset` paths with the
/// token in the fragment. A token in the query string is
/// rejected: it would land in server logs.
AuthLink? parseAuthLink(Uri uri) {
  final segments = uri.pathSegments;
  if (segments.length != 2 || segments[0] != 'auth') return null;
  final purpose = switch (segments[1]) {
    'verify' => AuthLinkPurpose.verify,
    'reset' => AuthLinkPurpose.reset,
    _ => null,
  };
  if (purpose == null) return null;
  if (uri.queryParameters.containsKey('token')) return null;
  final token = Uri.splitQueryString(uri.fragment)['token'];
  if (token == null || token.isEmpty) return null;
  return AuthLink(purpose: purpose, token: token);
}

/// Parses a pasted link. Surrounding whitespace and prose are
/// tolerated: the first URL-like token in the text is tried.
AuthLink? parsePastedAuthLink(String text) {
  for (final word in text.trim().split(RegExp(r'\s+'))) {
    final uri = Uri.tryParse(word);
    if (uri == null) continue;
    final link = parseAuthLink(uri);
    if (link != null) return link;
  }
  return null;
}
