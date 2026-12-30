import 'package:material_ui/material_ui.dart';
import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    hide GlobalMaterialLocalizations, GlobalCupertinoLocalizations;
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:vigor/dto/exercise_catalog_item.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/api_response.dart';
import 'package:vigor/models/plan.dart';
import 'package:vigor/models/plan_alternative.dart';
import 'package:vigor/models/plan_block.dart';
import 'package:vigor/models/plan_day.dart';
import 'package:vigor/models/plan_section.dart';
import 'package:vigor/models/plan_slot.dart';
import 'package:vigor/screens/plan_builder_screen.dart';
import 'package:vigor/services/preferences_service.dart';
import 'package:vigor/services/plan_service.dart';
import 'package:vigor/services/secure_storage_service.dart';
import 'package:vigor/services/service_locator.dart';
import 'package:vigor/widgets/adaptive/adaptive_text_field.dart';

ExerciseCatalogItem _item(
  String id,
  String name, {
  String mode = 'reps',
  bool? loadable,
}) => ExerciseCatalogItem(
  id: id,
  name: name,
  aliases: const [],
  equipment: const [],
  primaryMuscles: const ['chest'],
  mode: mode,
  type: 'free_weights',
  loadable: loadable,
);

class _FakePlanService extends PlanService {
  String? createdName;
  List<PlanDay>? createdDays;
  String? updatedId;
  List<PlanDay>? updatedDays;

  @override
  Future<ApiResponse<List<ExerciseCatalogItem>>> getExercises({
    bool forceRefresh = false,
  }) async => ApiResponse.success([
    _item('bench-press', 'Bench Press', loadable: true),
    _item('plank', 'Plank', mode: 'duration', loadable: false),
  ], 200);

  @override
  Future<ApiResponse<Plan>> createPlan({
    required String name,
    required List<PlanDay> days,
  }) async {
    createdName = name;
    createdDays = days;
    return ApiResponse.success(
      Plan(id: 'plan-1', name: name, archived: false, days: days),
      200,
    );
  }

  @override
  Future<ApiResponse<Plan>> updatePlan({
    required String id,
    String? name,
    bool? archived,
    List<PlanDay>? days,
  }) async {
    updatedId = id;
    updatedDays = days;
    return ApiResponse.success(
      Plan(
        id: id,
        name: name ?? '',
        archived: archived ?? false,
        days: days ?? const [],
      ),
      200,
    );
  }
}

class _TestServiceLocator extends ServiceLocator {
  final PlanService plan;

  // ignore: use_super_parameters — the superclass parameters are private
  _TestServiceLocator(
    SecureStorageService storage,
    PreferencesService prefs, {
    required this.plan,
  }) : super(storage, prefs);

  @override
  PlanService get planService => plan;
}

Plan _existingPlan() => Plan(
  id: 'plan-9',
  name: 'Block A',
  archived: false,
  nextDayId: 'day-1',
  days: [
    PlanDay(
      id: 'day-1',
      label: 'Legs',
      warmup: const [],
      work: [
        PlanSection(
          id: 'section-1',
          blocks: [
            PlanBlock(
              id: 'block-1',
              repeats: 4,
              rest: 90,
              slots: [
                PlanSlot(
                  id: 'slot-1',
                  alternatives: [
                    PlanAlternative(
                      exerciseId: 'bench-press',
                      reps: 8,
                      duration: 0,
                      weightKg: 60,
                      rest: 60,
                    ),
                  ],
                ),
              ],
            ),
          ],
        ),
      ],
      cooldown: const [],
    ),
  ],
);

void main() {
  late AppLocalizations l10n;
  late PreferencesService prefs;
  late _FakePlanService planService;
  late _TestServiceLocator locator;

  setUpAll(() async {
    l10n = await AppLocalizations.delegate.load(const Locale('en'));
  });

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    prefs = PreferencesService();
    await prefs.initialize();
    planService = _FakePlanService();
    locator = _TestServiceLocator(
      SecureStorageService(),
      prefs,
      plan: planService,
    );
  });

  tearDown(() {
    locator.dispose();
  });

  Future<void> pumpBuilder(WidgetTester tester, {Plan? plan}) async {
    tester.view.physicalSize = const Size(900, 1600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    await tester.pumpWidget(
      MultiProvider(
        providers: [
          ChangeNotifierProvider<ServiceLocator>.value(value: locator),
          Provider<PreferencesService>.value(value: prefs),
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
          home: PlanBuilderScreen(plan: plan),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('builder builds a day with OR alternatives, recap saves', (
    tester,
  ) async {
    await pumpBuilder(tester);

    // three fixed areas, empty at start
    expect(find.text(l10n.routineWarmup), findsOneWidget);
    expect(find.text(l10n.planWorkArea), findsOneWidget);
    expect(find.text(l10n.routineCooldown), findsOneWidget);

    await tester.enterText(
      find.descendant(
        of: find.byKey(const ValueKey('plan-name-field')),
        matching: find.byType(EditableText),
      ),
      'Block A',
    );

    // add a block to the work section (second add-block button)
    final addBlock = find.text(l10n.planAddBlock).at(1);
    await tester.ensureVisible(addBlock);
    await tester.tap(addBlock);
    await tester.pumpAndSettle();

    // repeats stepper: 1 -> 2
    await tester.tap(find.byIcon(Icons.add_circle_outline));
    await tester.pumpAndSettle();
    expect(find.text('2'), findsOneWidget);

    // pick an exercise from the catalog by search
    await tester.ensureVisible(find.text(l10n.planAddExercise));
    await tester.tap(find.text(l10n.planAddExercise));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.descendant(
        of: find.byKey(const ValueKey('plan-catalog-search')),
        matching: find.byType(EditableText),
      ),
      'bench',
    );
    await tester.pumpAndSettle();
    expect(find.text('Plank'), findsNothing);
    await tester.tap(find.text('Bench Press'));
    await tester.pumpAndSettle();
    expect(find.text('Bench Press'), findsOneWidget);

    // add an OR alternative
    await tester.ensureVisible(find.text(l10n.planAddAlternative));
    await tester.tap(find.text(l10n.planAddAlternative));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Plank'));
    await tester.pumpAndSettle();
    expect(find.text(l10n.planAlternativeOr.toUpperCase()), findsOneWidget);

    // recap shows the day side by side, nothing persisted yet
    await tester.tap(find.byKey(const ValueKey('plan-open-recap')));
    await tester.pumpAndSettle();
    expect(find.text(l10n.planRecapTitle), findsWidgets);
    expect(find.textContaining('Bench Press'), findsOneWidget);
    expect(find.textContaining('Plank'), findsOneWidget);
    expect(planService.createdName, isNull);

    // recap is editable: back, then confirm
    await tester.tap(find.byKey(const ValueKey('plan-recap-edit')));
    await tester.pumpAndSettle();
    expect(find.text(l10n.planAddDay), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('plan-open-recap')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('plan-confirm-save')));
    await tester.pumpAndSettle();

    expect(planService.createdName, 'Block A');
    final day = planService.createdDays!.single;
    expect(day.warmup, isEmpty);
    expect(day.cooldown, isEmpty);
    final block = day.work.single.blocks.single;
    expect(block.repeats, 2);
    final alternatives = block.slots.single.alternatives;
    expect(alternatives, hasLength(2));
    expect(alternatives[0].exerciseId, 'bench-press');
    expect(alternatives[0].reps, 10);
    expect(alternatives[0].duration, 0);
    expect(alternatives[1].exerciseId, 'plank');
    expect(alternatives[1].duration, 30);
    expect(alternatives[1].reps, 0);

    // flush the success notification timer
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('recap is blocked until name and blocks are set', (tester) async {
    await pumpBuilder(tester);
    await tester.tap(find.byKey(const ValueKey('plan-open-recap')));
    await tester.pumpAndSettle();
    expect(find.text(l10n.planValidationName), findsOneWidget);
    expect(find.byKey(const ValueKey('plan-confirm-save')), findsNothing);

    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('editing keeps day identity and updates in place', (
    tester,
  ) async {
    await pumpBuilder(tester, plan: _existingPlan());

    final nameField = tester.widget<AdaptiveTextField>(
      find.byKey(const ValueKey('plan-name-field')),
    );
    expect(nameField.controller!.text, 'Block A');
    expect(find.text('Bench Press'), findsOneWidget);
    expect(find.text('4'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('plan-open-recap')));
    await tester.pumpAndSettle();
    expect(find.text('Legs'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('plan-confirm-save')));
    await tester.pumpAndSettle();

    expect(planService.updatedId, 'plan-9');
    expect(planService.updatedDays!.single.id, 'day-1');
    expect(
      planService.updatedDays!.single.work.single.blocks.single.repeats,
      4,
    );

    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
  });

  testWidgets('slot removal is a trash icon, alternative label is plain', (
    tester,
  ) async {
    await pumpBuilder(tester, plan: _existingPlan());

    expect(find.text('Add alternative'), findsOneWidget);
    expect(find.text(l10n.planRemove), findsNothing);
    final removeSlot = find.byKey(const ValueKey('plan-remove-slot-slot-1'));
    await tester.ensureVisible(removeSlot);
    expect(
      find.descendant(
        of: removeSlot,
        matching: find.byIcon(Icons.delete_outline),
      ),
      findsOneWidget,
    );

    await tester.tap(removeSlot);
    await tester.pumpAndSettle();
    expect(find.text('Bench Press'), findsNothing);
  });
}
