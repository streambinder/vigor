import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/dto/identity_info.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/providers/locale_provider.dart';
import 'package:vigor/screens/auth_link_screen.dart';
import 'package:vigor/screens/auth_screen.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/utils/auth_link.dart';
import 'package:vigor/widgets/account_section.dart';

class _FakeAuthProvider extends AuthProvider {
  _FakeAuthProvider()
    : super(authService: AuthService(storageService: SecureStorageService()));

  bool emailEnabled = true;
  bool registrations = true;

  @override
  bool get emailAuthEnabled => emailEnabled;

  @override
  bool get registrationsEnabled => registrations;

  @override
  Future<void> loadAuthConfig() async {}

  AuthFlowResult loginResult = AuthFlowResult.invalidCredentials;
  AuthFlowResult registerResult = AuthFlowResult.ok;
  String? loginEmail;
  String? registeredEmail;
  String? registeredLanguage;
  int resendCount = 0;
  int verifyCount = 0;
  int resetCount = 0;
  List<IdentityInfo>? identities = [
    IdentityInfo(provider: 'google', verified: true, createdAt: DateTime(2026)),
  ];

  @override
  Future<AuthFlowResult> loginWithEmail({
    required String email,
    required String password,
  }) async {
    loginEmail = email;
    return loginResult;
  }

  @override
  Future<AuthFlowResult> register({
    required String email,
    required String password,
    required String language,
  }) async {
    registeredEmail = email;
    registeredLanguage = language;
    return registerResult;
  }

  @override
  Future<AuthFlowResult> resendVerification({required String email}) async {
    resendCount++;
    return AuthFlowResult.ok;
  }

  @override
  Future<AuthFlowResult> requestPasswordReset({required String email}) async {
    return AuthFlowResult.ok;
  }

  @override
  Future<AuthFlowResult> verifyEmail({required String token}) async {
    verifyCount++;
    return AuthFlowResult.ok;
  }

  @override
  Future<AuthFlowResult> resetPassword({
    required String token,
    required String password,
  }) async {
    resetCount++;
    return AuthFlowResult.ok;
  }

  @override
  Future<List<IdentityInfo>?> getIdentities() async => identities;
}

void main() {
  late PreferencesService prefs;
  late _FakeAuthProvider provider;

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    prefs = PreferencesService();
    await prefs.initialize();
    provider = _FakeAuthProvider();
  });

  Future<void> pump(WidgetTester tester, Widget home) async {
    tester.view.physicalSize = const Size(800, 1600);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<AuthProvider>.value(value: provider),
          ChangeNotifierProvider<LocaleProvider>.value(
            value: LocaleProvider(prefs),
          ),
        ],
        child: MaterialApp(
          locale: const Locale('en'),
          localizationsDelegates: const [
            AppLocalizations.delegate,
            GlobalMaterialLocalizations.delegate,
            GlobalWidgetsLocalizations.delegate,
            GlobalCupertinoLocalizations.delegate,
          ],
          supportedLocales: AppLocalizations.supportedLocales,
          home: home,
        ),
      ),
    );
    await tester.pump();
  }

  Finder fieldByLabel(String label) =>
      find.ancestor(of: find.text(label), matching: find.byType(TextFormField));

  Future<void> enter(WidgetTester tester, String label, String text) async {
    await tester.enterText(
      find.descendant(
        of: fieldByLabel(label),
        matching: find.byType(EditableText),
      ),
      text,
    );
    await tester.pump();
  }

  testWidgets('entry offers email sign-in and registration', (tester) async {
    await pump(tester, const AuthScreen());
    expect(find.text('Sign in with email'), findsOneWidget);
    expect(find.text('Create account'), findsOneWidget);
    expect(find.text('I have a link from an email'), findsOneWidget);
  });

  testWidgets('entry hides the email surface when gated off', (tester) async {
    provider.emailEnabled = false;
    await pump(tester, const AuthScreen());
    expect(find.text('Sign in with email'), findsNothing);
    expect(find.text('Create account'), findsNothing);
    expect(find.text('I have a link from an email'), findsNothing);
  });

  testWidgets('closed registrations hide create-account only', (tester) async {
    provider.registrations = false;
    await pump(tester, const AuthScreen());
    expect(find.text('Create account'), findsNothing);
    expect(find.text('Sign in with email'), findsOneWidget);
    expect(find.text('I have a link from an email'), findsOneWidget);
  });

  testWidgets('closed registrations refusal is one clear message', (
    tester,
  ) async {
    provider.registerResult = AuthFlowResult.registrationsDisabled;
    await pump(tester, const AuthScreen());
    await tester.tap(find.text('Create account'));
    await tester.pump();
    await enter(tester, 'Email', 'new@example.com');
    await enter(tester, 'Password', 'long-enough-password');
    await enter(tester, 'Confirm password', 'long-enough-password');
    await tester.tap(find.text('Create account'));
    await tester.pump();
    expect(
      find.text('Registrations are closed. Sign in with an existing account.'),
      findsOneWidget,
    );
  });

  testWidgets('email login failure is one generic message', (tester) async {
    await pump(tester, const AuthScreen());
    await tester.tap(find.text('Sign in with email'));
    await tester.pump();
    await enter(tester, 'Email', 'user@example.com');
    await enter(tester, 'Password', 'secret-password');
    await tester.tap(find.text('Sign in'));
    await tester.pump();
    expect(provider.loginEmail, 'user@example.com');
    expect(find.text('Email or password not recognized.'), findsOneWidget);
  });

  testWidgets('registration lands on the generic check-mail state', (
    tester,
  ) async {
    await pump(tester, const AuthScreen());
    await tester.tap(find.text('Create account'));
    await tester.pump();
    await enter(tester, 'Email', 'new@example.com');
    await enter(tester, 'Password', 'long-enough-password');
    await enter(tester, 'Confirm password', 'long-enough-password');
    await tester.tap(find.text('Create account'));
    await tester.pump();
    expect(provider.registeredEmail, 'new@example.com');
    expect(find.text('Check your email'), findsOneWidget);
    await tester.tap(find.text('Send again'));
    await tester.pump();
    expect(provider.resendCount, 1);
  });

  testWidgets('registration rejects a short password locally', (tester) async {
    await pump(tester, const AuthScreen());
    await tester.tap(find.text('Create account'));
    await tester.pump();
    await enter(tester, 'Email', 'new@example.com');
    await enter(tester, 'Password', 'short');
    await enter(tester, 'Confirm password', 'short');
    await tester.tap(find.text('Create account'));
    await tester.pump();
    expect(provider.registeredEmail, isNull);
    expect(find.text('Use 12 to 128 characters.'), findsWidgets);
  });

  testWidgets('verify link consumes nothing until the tap', (tester) async {
    await pump(
      tester,
      const AuthLinkScreen(
        link: AuthLink(purpose: AuthLinkPurpose.verify, token: 'tok'),
      ),
    );
    expect(provider.verifyCount, 0);
    await tester.tap(find.text('Verify email'));
    await tester.pump();
    expect(provider.verifyCount, 1);
    expect(find.text('Email verified. Sign in to continue.'), findsOneWidget);
  });

  testWidgets('reset link validates the new password first', (tester) async {
    await pump(
      tester,
      const AuthLinkScreen(
        link: AuthLink(purpose: AuthLinkPurpose.reset, token: 'tok'),
      ),
    );
    await enter(tester, 'New password', 'short');
    await enter(tester, 'Confirm password', 'short');
    await tester.tap(find.text('Set new password'));
    await tester.pump();
    expect(provider.resetCount, 0);
    await enter(tester, 'New password', 'long-enough-password');
    await enter(tester, 'Confirm password', 'long-enough-password');
    await tester.tap(find.text('Set new password'));
    await tester.pump();
    expect(provider.resetCount, 1);
  });

  testWidgets('account section states no password plainly', (tester) async {
    await pump(tester, const Scaffold(body: AccountSection()));
    await tester.pump();
    expect(find.text('Google'), findsOneWidget);
    expect(find.text('Verified'), findsOneWidget);
    expect(find.text('No password set'), findsOneWidget);
    expect(find.text('Set password'), findsOneWidget);
  });

  testWidgets('account section hides when gated off', (tester) async {
    provider.emailEnabled = false;
    await pump(tester, const Scaffold(body: AccountSection()));
    await tester.pump();
    expect(find.text('Account'), findsNothing);
    expect(find.text('Set password'), findsNothing);
    expect(find.text('Sign-in methods could not be loaded.'), findsNothing);
  });

  testWidgets('account section error state stays visible', (tester) async {
    provider.identities = null;
    await pump(tester, const Scaffold(body: AccountSection()));
    await tester.pump();
    expect(find.text('Sign-in methods could not be loaded.'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });
}
