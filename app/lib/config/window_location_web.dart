import 'dart:js_interop';

@JS('window.location.hash')
external JSString? get _hash;

@JS('window.location.pathname')
external JSString? get _pathname;

@JS('window.history.replaceState')
external void _replaceState(JSAny? state, JSString title, JSString url);

/// The current URL fragment, including the leading `#`.
String? getWindowHash() {
  try {
    return _hash?.toDart;
  } catch (_) {
    return null;
  }
}

/// Removes the fragment from the address bar without a reload,
/// so an auth token does not sit in history or screenshots.
void scrubWindowHash() {
  try {
    final path = _pathname?.toDart ?? '/';
    _replaceState(null, ''.toJS, path.toJS);
  } catch (_) {}
}
