import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/profile.dart';
import 'package:vigor/models/user.dart';
import 'package:vigor/providers/auth_provider.dart';
import 'package:vigor/providers/locale_provider.dart';
import 'package:vigor/screens/profile_edit_screen.dart';
import 'package:vigor/services/auth_service.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/secure_storage_service.dart';

class _CapturingAuthProvider extends AuthProvider {
  final User _user;
  String? capturedPrompt;
  bool updateCalled = false;

  _CapturingAuthProvider(this._user)
    : super(authService: AuthService(storageService: SecureStorageService()));

  @override
  User? get currentUser => _user;

  @override
  Future<bool> updateProfile({
    String? firstName,
    String? lastName,
    DateTime? birthdate,
    String? gender,
    String? language,
    double? height,
    double? weight,
    String? prompt,
    Map<String, dynamic>? data,
  }) async {
    updateCalled = true;
    capturedPrompt = prompt;
    return true;
  }
}

Profile _testProfile({String prompt = 'avoid high-impact jumps'}) => Profile(
  firstName: 'Test',
  lastName: 'User',
  birthdate: DateTime(1990, 5, 17),
  gender: 'male',
  language: 'english',
  height: 180,
  weight: 80,
  prompt: prompt,
  healthDisconnected: false,
  data: const {
    'goals': ['build-strength'],
  },
  userId: 'user-1',
);

void main() {
  late PreferencesService prefs;
  late _CapturingAuthProvider authProvider;

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    prefs = PreferencesService();
    await prefs.initialize();
    authProvider = _CapturingAuthProvider(
      User(id: 'user-1', email: 'user@example.com', profile: _testProfile()),
    );
  });

  Future<void> pumpEditScreen(WidgetTester tester) async {
    // tall viewport so every section builds at once: the screen is a
    // lazy ListView and the prompt section sits last
    tester.view.physicalSize = const Size(800, 3000);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<AuthProvider>.value(value: authProvider),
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
          home: ProfileEditScreen(profile: _testProfile()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Finder promptField() =>
      find.byWidgetPredicate((w) => w is TextField && w.maxLength == 500);

  String promptText(WidgetTester tester) =>
      tester.widget<TextField>(promptField()).controller!.text;

  testWidgets('shows the stored prompt and caps input at 500 characters', (
    tester,
  ) async {
    await pumpEditScreen(tester);

    expect(promptField(), findsOneWidget);
    expect(promptText(tester), 'avoid high-impact jumps');

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      'x' * 600,
    );
    await tester.pump();
    expect(promptText(tester).length, 500);
  });

  testWidgets('clearing the prompt saves an empty prompt', (tester) async {
    await pumpEditScreen(tester);

    await tester.enterText(
      find.descendant(of: promptField(), matching: find.byType(EditableText)),
      '',
    );
    await tester.pump();

    await tester.tap(find.byIcon(Icons.check));
    await tester.pumpAndSettle();

    expect(authProvider.updateCalled, isTrue);
    expect(authProvider.capturedPrompt, '');
  });
}
