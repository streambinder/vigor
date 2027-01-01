import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
import '../generated/app_localizations.dart';
import '../models/api_response.dart';
import '../providers/auth_provider.dart';
import '../services/service_locator.dart';
import '../utils/knowledge_labels.dart';
import 'adaptive/adaptive.dart';
import 'exercise_thumbnail.dart';

/// Catalog-only exercise picker (cycle 028): search by name,
/// alias or muscle, tap to choose. Free-text exercises never
/// enter a plan or a performed record (cycle 043). The title
/// and key prefix belong to the caller: the plan builder and
/// the feedback swap share the selector, not the wording. The
/// activity edit modal embeds the selector itself (cycle
/// 080).
Future<ExerciseCatalogItem?> showExerciseCatalogPicker(
  BuildContext context, {
  String? title,
  String keyPrefix = 'plan',
}) {
  return showDialog<ExerciseCatalogItem>(
    context: context,
    builder: (_) => ExerciseCatalogPicker(title: title, keyPrefix: keyPrefix),
  );
}

class ExerciseCatalogPicker extends StatefulWidget {
  final String? title;
  final String keyPrefix;

  const ExerciseCatalogPicker({super.key, this.title, this.keyPrefix = 'plan'});

  @override
  State<ExerciseCatalogPicker> createState() => _ExerciseCatalogPickerState();
}

class _ExerciseCatalogPickerState extends State<ExerciseCatalogPicker> {
  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Dialog(
      insetPadding: const EdgeInsets.symmetric(
        horizontal: VigorSpacing.lg,
        vertical: VigorSpacing.xl,
      ),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 500, maxHeight: 600),
        child: Padding(
          padding: VigorSpacing.paddingLg,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                widget.title ?? l10n.planAddExercise,
                style: VigorTypography.headline.copyWith(
                  fontSize: 18,
                  color: VigorColors.textPrimary(context),
                ),
              ),
              const SizedBox(height: VigorSpacing.md),
              Flexible(
                child: ExerciseCatalogSelector(
                  keyPrefix: widget.keyPrefix,
                  onPick: (item) => Navigator.of(context).pop(item),
                ),
              ),
              const SizedBox(height: VigorSpacing.sm),
              Align(
                alignment: Alignment.centerRight,
                child: AdaptiveTextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  child: Text(l10n.cancel),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Search plus catalog list, tap to choose: the selector the
/// picker dialog wraps and the activity edit modal embeds.
class ExerciseCatalogSelector extends StatefulWidget {
  final String keyPrefix;
  final ValueChanged<ExerciseCatalogItem> onPick;

  const ExerciseCatalogSelector({
    super.key,
    this.keyPrefix = 'plan',
    required this.onPick,
  });

  @override
  State<ExerciseCatalogSelector> createState() =>
      _ExerciseCatalogSelectorState();
}

class _ExerciseCatalogSelectorState extends State<ExerciseCatalogSelector> {
  final _searchController = TextEditingController();
  List<ExerciseCatalogItem>? _catalog;
  bool _loadFailed = false;
  String _query = '';

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    final response = await context
        .read<ServiceLocator>()
        .planService
        .getExercises()
        .catchError(
          (_) => ApiResponse<List<ExerciseCatalogItem>>.error('catalog', 0),
        );
    if (!mounted) return;
    setState(() {
      if (response.isSuccess && response.data != null) {
        _catalog = response.data;
        _loadFailed = false;
      } else {
        _loadFailed = true;
      }
    });
  }

  /// profile gender for the still variant; the selector also
  /// opens where no auth provider is in scope
  String _gender(BuildContext context) {
    try {
      return context.read<AuthProvider>().currentUser?.profile.gender ?? '';
    } catch (_) {
      return '';
    }
  }

  List<ExerciseCatalogItem> get _filtered {
    final catalog = _catalog ?? const [];
    final query = _query.trim().toLowerCase();
    if (query.isEmpty) return catalog;
    return catalog.where((item) {
      if (item.name.toLowerCase().contains(query)) return true;
      if (item.id.toLowerCase().contains(query)) return true;
      if ((item.aliases ?? const []).any(
        (alias) => alias.toLowerCase().contains(query),
      )) {
        return true;
      }
      return item.primaryMuscles.any(
        (muscle) => muscle.toLowerCase().contains(query),
      );
    }).toList();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        AdaptiveTextField(
          key: ValueKey('${widget.keyPrefix}-catalog-search'),
          controller: _searchController,
          placeholder: l10n.searchByName,
          prefix: const Icon(Icons.search, size: 20),
          onChanged: (value) => setState(() => _query = value),
        ),
        const SizedBox(height: VigorSpacing.md),
        Flexible(child: _buildBody(l10n)),
      ],
    );
  }

  Widget _buildBody(AppLocalizations l10n) {
    if (_loadFailed) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            l10n.planCatalogLoadFailed,
            style: VigorTypography.body.copyWith(
              color: VigorColors.textSecondary(context),
            ),
          ),
          const SizedBox(height: VigorSpacing.sm),
          AdaptiveTextButton(
            onPressed: () {
              setState(() => _loadFailed = false);
              _load();
            },
            child: Text(l10n.retryAction),
          ),
        ],
      );
    }
    if (_catalog == null) {
      return const Center(child: AdaptiveLoadingIndicator());
    }
    final items = _filtered;
    if (items.isEmpty) {
      return Center(
        child: Text(
          l10n.planCatalogEmpty,
          style: VigorTypography.body.copyWith(
            color: VigorColors.textSecondary(context),
          ),
        ),
      );
    }
    return ListView.builder(
      shrinkWrap: true,
      itemCount: items.length,
      itemBuilder: (context, index) {
        final item = items[index];
        final subtitle = [
          ...item.primaryMuscles.map(
            (muscle) => KnowledgeLabels.muscleLabel(muscle, l10n),
          ),
          ...item.equipment.map(
            (equipment) => KnowledgeLabels.equipmentLabel(equipment, l10n),
          ),
        ].join(' · ');
        return ListTile(
          key: ValueKey('${widget.keyPrefix}-catalog-item-${item.id}'),
          contentPadding: EdgeInsets.zero,
          leading: ExerciseThumbnail(
            exercise: thumbnailExercise(
              id: item.id,
              name: item.name,
              equipment: item.equipment,
              muscles: item.primaryMuscles,
              mode: item.mode,
              type: item.type,
              loadable: item.loadable,
            ),
            playerService: context.read<ServiceLocator>().exercisePlayerService,
            gender: _gender(context),
            showPlayBadge: false,
            width: 40,
            height: 40,
            borderRadius: BorderRadius.circular(8),
          ),
          title: Text(
            item.name,
            style: VigorTypography.body.copyWith(
              color: VigorColors.textPrimary(context),
            ),
          ),
          subtitle: subtitle.isEmpty
              ? null
              : Text(
                  subtitle,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
                  ),
                ),
          onTap: () => widget.onPick(item),
        );
      },
    );
  }
}
