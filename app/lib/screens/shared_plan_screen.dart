import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import '../design/tokens.dart';
import '../dto/get_shared_plan_response.dart';
import '../dto/shared_plan.dart';
import '../generated/app_localizations.dart';
import '../models/plan_block.dart';
import '../providers/auth_provider.dart';
import '../services/service_locator.dart';
import '../services/share_service.dart';
import '../widgets/adaptive/adaptive.dart';
import '../main.dart';

/// Public view of a shared plan template: name and days, no
/// owner, no history. A signed-in recipient imports it as an
/// independent copy. Import asks nothing about gym.
class SharedPlanScreen extends StatefulWidget {
  final String token;

  const SharedPlanScreen({super.key, required this.token});

  @override
  State<SharedPlanScreen> createState() => _SharedPlanScreenState();
}

class _SharedPlanScreenState extends State<SharedPlanScreen> {
  final ShareService _shareService = ShareService();
  bool _loading = true;
  String? _error;
  SharedPlan? _plan;
  bool _importing = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final response = await _shareService.getSharedPlan(widget.token);
    if (!mounted) return;
    if (response.isSuccess && response.data != null) {
      try {
        final plan = GetSharedPlanResponse.fromJson(response.data!).plan;
        setState(() {
          _plan = plan;
          _loading = false;
        });
      } catch (_) {
        setState(() {
          _error = 'Failed to load plan';
          _loading = false;
        });
      }
    } else {
      setState(() {
        _error = response.error ?? 'Plan not found';
        _loading = false;
      });
    }
  }

  Future<void> _import() async {
    final l10n = AppLocalizations.of(context);
    final authProvider = context.read<AuthProvider>();
    if (authProvider.state != AuthState.authenticated) {
      final serviceLocator = context.read<ServiceLocator>();
      serviceLocator.pendingShareToken = widget.token;
      serviceLocator.pendingShareKind = 'plan';
      serviceLocator.pendingShareAutoClaim = false;
      Navigator.of(context).pushReplacement(
        MaterialPageRoute(builder: (_) => const AuthenticationWrapper()),
      );
      return;
    }
    setState(() => _importing = true);
    final serviceLocator = context.read<ServiceLocator>();
    final response = await serviceLocator.planService.claimSharedPlan(
      widget.token,
    );
    if (!mounted) return;
    setState(() => _importing = false);
    if (response.isSuccess && response.data != null) {
      await serviceLocator.refreshPlans();
      if (!mounted) return;
      AdaptiveNotification.show(
        context: context,
        message: l10n.planImportedSuccessfully,
      );
      Navigator.of(context).pop();
    } else {
      AdaptiveNotification.showError(
        context: context,
        message: l10n.planImportFailed,
        rawError: response.error,
      );
    }
  }

  String _exerciseName(String exerciseId) {
    for (final item in _plan?.exercises ?? const []) {
      if (item.id == exerciseId) return item.name;
    }
    return exerciseId;
  }

  Widget _blockLine(PlanBlock block) {
    final slots = block.slots
        .map(
          (slot) => slot.alternatives
              .map((alt) {
                final dose = alt.duration > 0
                    ? '${alt.duration}s'
                    : '${alt.reps}';
                return '${_exerciseName(alt.exerciseId)} $dose';
              })
              .join(' / '),
        )
        .join(' · ');
    return Padding(
      padding: const EdgeInsets.only(bottom: VigorSpacing.xs),
      child: Text(
        '×${block.repeats}  $slots',
        style: VigorTypography.body.copyWith(
          color: VigorColors.textPrimary(context),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final plan = _plan;
    return AdaptiveScaffold(
      appBar: AdaptiveAppBar(title: Text(plan?.name ?? '')),
      body: _loading
          ? const Center(child: AdaptiveLoadingIndicator())
          : _error != null || plan == null
          ? Center(child: Text(_error ?? 'Plan not found'))
          : ListView(
              padding: VigorSpacing.paddingLg,
              children: [
                Text(
                  l10n.planDaysCount(plan.days.length),
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
                const SizedBox(height: VigorSpacing.md),
                for (final day in plan.days) ...[
                  Text(
                    day.label,
                    style: VigorTypography.headline.copyWith(
                      fontSize: 16,
                      color: VigorColors.textPrimary(context),
                    ),
                  ),
                  const SizedBox(height: VigorSpacing.sm),
                  for (final block in day.warmup) _blockLine(block),
                  for (final section in day.work)
                    for (final block in section.blocks) _blockLine(block),
                  for (final block in day.cooldown) _blockLine(block),
                  const SizedBox(height: VigorSpacing.md),
                ],
                const SizedBox(height: VigorSpacing.lg),
                AdaptiveButton(
                  key: const ValueKey('shared-plan-import'),
                  onPressed: _importing ? null : _import,
                  child: Text(l10n.planImport),
                ),
              ],
            ),
    );
  }
}
