import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
import '../generated/app_localizations.dart';
import '../models/api_response.dart';
import '../services/service_locator.dart';
import '../utils/knowledge_labels.dart';
import 'adaptive/adaptive.dart';

/// Catalog-only exercise picker (cycle 028): search by name,
/// alias or muscle, tap to choose. Free-text exercises never
/// enter a scheda.
Future<ExerciseCatalogItem?> showExerciseCatalogPicker(BuildContext context) {
  return showDialog<ExerciseCatalogItem>(
    context: context,
    builder: (_) => const ExerciseCatalogPicker(),
  );
}

class ExerciseCatalogPicker extends StatefulWidget {
  const ExerciseCatalogPicker({super.key});

  @override
  State<ExerciseCatalogPicker> createState() => _ExerciseCatalogPickerState();
}

class _ExerciseCatalogPickerState extends State<ExerciseCatalogPicker> {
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
        .schedaService
        .getCatalog()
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
                l10n.schedaAddExercise,
                style: VigorTypography.headline.copyWith(
                  fontSize: 18,
                  color: VigorColors.textPrimary(context),
                ),
              ),
              const SizedBox(height: VigorSpacing.md),
              AdaptiveTextField(
                key: const ValueKey('scheda-catalog-search'),
                controller: _searchController,
                placeholder: l10n.searchByName,
                prefix: const Icon(Icons.search, size: 20),
                onChanged: (value) => setState(() => _query = value),
              ),
              const SizedBox(height: VigorSpacing.md),
              Flexible(child: _buildBody(l10n)),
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

  Widget _buildBody(AppLocalizations l10n) {
    if (_loadFailed) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            l10n.schedaCatalogLoadFailed,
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
          l10n.schedaCatalogEmpty,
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
          key: ValueKey('scheda-catalog-item-${item.id}'),
          contentPadding: EdgeInsets.zero,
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
          onTap: () => Navigator.of(context).pop(item),
        );
      },
    );
  }
}
