import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:provider/provider.dart';
import 'package:uuid/uuid.dart';

import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
import '../generated/app_localizations.dart';
import '../models/api_response.dart';
import '../models/plan.dart';
import '../models/plan_alternative.dart';
import '../models/plan_block.dart';
import '../models/plan_day.dart';
import '../models/plan_section.dart';
import '../models/plan_slot.dart';
import '../services/service_locator.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/exercise_catalog_picker.dart';

/// Trainer plan builder (cycle 028): name, ordered days with the three fixed areas, generic repeated
/// blocks, slots with OR alternatives picked from the catalog.
/// Nothing persists until the recap is confirmed.
class PlanBuilderScreen extends StatefulWidget {
  final Plan? plan;

  const PlanBuilderScreen({super.key, this.plan});

  @override
  State<PlanBuilderScreen> createState() => _PlanBuilderScreenState();
}

class _PlanBuilderScreenState extends State<PlanBuilderScreen> {
  final _nameController = TextEditingController();
  late final List<_DayDraft> _days;
  final Map<String, ExerciseCatalogItem> _catalogById = {};
  bool _showRecap = false;
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    final plan = widget.plan;
    if (plan != null) {
      _nameController.text = plan.name;
      _days = plan.days.map(_DayDraft.fromModel).toList();
    } else {
      _days = [_DayDraft.empty()];
    }
    _loadCatalogNames();
  }

  @override
  void dispose() {
    _nameController.dispose();
    super.dispose();
  }

  Future<void> _loadCatalogNames() async {
    final response = await context
        .read<ServiceLocator>()
        .planService
        .getExercises()
        .catchError(
          (_) => ApiResponse<List<ExerciseCatalogItem>>.error('catalog', 0),
        );
    if (!mounted || !response.isSuccess || response.data == null) return;
    setState(() {
      for (final item in response.data!) {
        _catalogById[item.id] = item;
      }
    });
  }

  String _exerciseName(String exerciseId) =>
      _catalogById[exerciseId]?.name ?? exerciseId;

  String? _validationError(AppLocalizations l10n) {
    if (_nameController.text.trim().isEmpty) {
      return l10n.planValidationName;
    }
    if (_days.isEmpty) return l10n.planValidationDayEmpty;
    for (final day in _days) {
      final blocks = day.allBlocks;
      if (blocks.isEmpty) return l10n.planValidationDayEmpty;
      for (final block in blocks) {
        if (block.slots.isEmpty) return l10n.planValidationBlockEmpty;
        for (final slot in block.slots) {
          if (slot.alternatives.isEmpty) {
            return l10n.planValidationBlockEmpty;
          }
          for (final alternative in slot.alternatives) {
            if (alternative.dose <= 0) return l10n.planValidationDose;
          }
        }
      }
    }
    return null;
  }

  void _openRecap() {
    final l10n = AppLocalizations.of(context);
    final error = _validationError(l10n);
    if (error != null) {
      AdaptiveNotification.showError(context: context, message: error);
      return;
    }
    setState(() => _showRecap = true);
  }

  Future<void> _save() async {
    final l10n = AppLocalizations.of(context);
    final error = _validationError(l10n);
    if (error != null) {
      AdaptiveNotification.showError(context: context, message: error);
      setState(() => _showRecap = false);
      return;
    }
    setState(() => _saving = true);
    final service = context.read<ServiceLocator>().planService;
    final days = _days.map((day) => day.toModel()).toList();
    final existing = widget.plan;
    final response = existing == null
        ? await service.createPlan(
            name: _nameController.text.trim(),
            days: days,
          )
        : await service.updatePlan(
            id: existing.id,
            name: _nameController.text.trim(),
            days: days,
          );
    if (!mounted) return;
    setState(() => _saving = false);
    if (response.isSuccess) {
      AdaptiveNotification.show(context: context, message: l10n.planSaved);
      Navigator.of(context).pop(true);
    } else {
      AdaptiveNotification.showError(
        context: context,
        message: l10n.planSaveFailed,
        rawError: response.error,
      );
    }
  }

  Future<void> _addSlot(_BlockDraft block) async {
    final item = await showExerciseCatalogPicker(context);
    if (item == null || !mounted) return;
    setState(() {
      _catalogById[item.id] = item;
      block.slots.add(
        _SlotDraft(alternatives: [_AlternativeDraft.fromCatalog(item)]),
      );
    });
  }

  Future<void> _addAlternative(_SlotDraft slot) async {
    final item = await showExerciseCatalogPicker(context);
    if (item == null || !mounted) return;
    setState(() {
      _catalogById[item.id] = item;
      slot.alternatives.add(_AlternativeDraft.fromCatalog(item));
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AdaptiveScaffold(
      appBar: AdaptiveAppBar(
        title: Text(
          _showRecap
              ? l10n.planRecapTitle
              : widget.plan == null
              ? l10n.planBuilderTitle
              : l10n.planEditTitle,
        ),
        leading: IconButton(
          icon: const Icon(Icons.arrow_back_ios, color: VigorColors.stone),
          onPressed: () {
            if (_showRecap) {
              setState(() => _showRecap = false);
            } else {
              Navigator.of(context).pop();
            }
          },
        ),
      ),
      body: _showRecap ? _buildRecap(l10n) : _buildForm(l10n),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: VigorSpacing.paddingLg,
          child: _showRecap
              ? Row(
                  children: [
                    Expanded(
                      child: AdaptiveButton(
                        key: const ValueKey('plan-recap-edit'),
                        isSecondary: true,
                        onPressed: _saving
                            ? null
                            : () => setState(() => _showRecap = false),
                        child: Text(l10n.planRecapEdit),
                      ),
                    ),
                    const SizedBox(width: VigorSpacing.md),
                    Expanded(
                      child: AdaptiveButton(
                        key: const ValueKey('plan-confirm-save'),
                        onPressed: _saving ? null : _save,
                        child: _saving
                            ? const AdaptiveLoadingIndicator()
                            : Text(l10n.planConfirmSave),
                      ),
                    ),
                  ],
                )
              : AdaptiveButton(
                  key: const ValueKey('plan-open-recap'),
                  onPressed: _openRecap,
                  child: Text(l10n.planRecapTitle),
                ),
        ),
      ),
    );
  }

  Widget _buildForm(AppLocalizations l10n) {
    return ListView(
      padding: VigorSpacing.paddingLg,
      children: [
        AdaptiveTextField(
          key: const ValueKey('plan-name-field'),
          controller: _nameController,
          labelText: l10n.planName,
          placeholder: l10n.planNamePlaceholder,
        ),
        const SizedBox(height: VigorSpacing.md),
        const SizedBox(height: VigorSpacing.lg),
        for (var index = 0; index < _days.length; index++) ...[
          _buildDayEditor(l10n, _days[index], index),
          const SizedBox(height: VigorSpacing.lg),
        ],
        AdaptiveButton(
          key: const ValueKey('plan-add-day'),
          isSecondary: true,
          onPressed: () => setState(() => _days.add(_DayDraft.empty())),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.add, size: 18),
              const SizedBox(width: VigorSpacing.xs),
              Text(l10n.planAddDay),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildDayEditor(AppLocalizations l10n, _DayDraft day, int index) {
    return Container(
      padding: VigorSpacing.paddingMd,
      decoration: BoxDecoration(
        color: VigorColors.surface(context),
        borderRadius: VigorRadius.radiusMd,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextFormField(
                  key: ValueKey('plan-day-label-${day.id}'),
                  initialValue: day.label,
                  decoration: InputDecoration(
                    labelText: l10n.planDayLabel,
                    hintText: l10n.planDayLabelPlaceholder,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onChanged: (value) => day.label = value,
                ),
              ),
              IconButton(
                tooltip: l10n.planMoveUp,
                icon: const Icon(Icons.arrow_upward, size: 20),
                onPressed: index == 0
                    ? null
                    : () => setState(() {
                        _days.removeAt(index);
                        _days.insert(index - 1, day);
                      }),
              ),
              IconButton(
                tooltip: l10n.planMoveDown,
                icon: const Icon(Icons.arrow_downward, size: 20),
                onPressed: index == _days.length - 1
                    ? null
                    : () => setState(() {
                        _days.removeAt(index);
                        _days.insert(index + 1, day);
                      }),
              ),
              IconButton(
                tooltip: l10n.planRemoveDay,
                icon: const Icon(
                  Icons.delete_outline,
                  size: 20,
                  color: VigorColors.error,
                ),
                onPressed: _days.length == 1
                    ? null
                    : () => setState(() => _days.remove(day)),
              ),
            ],
          ),
          const SizedBox(height: VigorSpacing.md),
          _buildAreaEditor(
            l10n,
            title: l10n.routineWarmup,
            areaKey: 'warmup-${day.id}',
            blocks: day.warmup,
          ),
          const SizedBox(height: VigorSpacing.md),
          Text(
            l10n.planWorkArea,
            style: VigorTypography.headline.copyWith(
              fontSize: 16,
              color: VigorColors.textPrimary(context),
            ),
          ),
          const SizedBox(height: VigorSpacing.sm),
          for (final section in day.work) ...[
            _buildSectionEditor(l10n, day, section),
            const SizedBox(height: VigorSpacing.sm),
          ],
          Align(
            alignment: Alignment.centerLeft,
            child: AdaptiveTextButton(
              key: ValueKey('plan-add-section-${day.id}'),
              onPressed: () =>
                  setState(() => day.work.add(_SectionDraft.empty())),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.add, size: 16),
                  const SizedBox(width: VigorSpacing.xs),
                  Text(l10n.planAddWorkSection),
                ],
              ),
            ),
          ),
          const SizedBox(height: VigorSpacing.md),
          _buildAreaEditor(
            l10n,
            title: l10n.routineCooldown,
            areaKey: 'cooldown-${day.id}',
            blocks: day.cooldown,
          ),
        ],
      ),
    );
  }

  Widget _buildSectionEditor(
    AppLocalizations l10n,
    _DayDraft day,
    _SectionDraft section,
  ) {
    return Container(
      padding: VigorSpacing.paddingSm,
      decoration: BoxDecoration(
        border: Border.all(color: VigorColors.border(context)),
        borderRadius: VigorRadius.radiusSm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextFormField(
                  key: ValueKey('plan-section-label-${section.id}'),
                  initialValue: section.label ?? '',
                  decoration: InputDecoration(
                    labelText: l10n.planWorkSectionLabel,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onChanged: (value) =>
                      section.label = value.trim().isEmpty ? null : value,
                ),
              ),
              IconButton(
                tooltip: l10n.planRemove,
                icon: const Icon(Icons.delete_outline, size: 20),
                onPressed: day.work.length == 1
                    ? null
                    : () => setState(() => day.work.remove(section)),
              ),
            ],
          ),
          const SizedBox(height: VigorSpacing.sm),
          _buildBlocksEditor(
            l10n,
            areaKey: 'section-${section.id}',
            blocks: section.blocks,
          ),
        ],
      ),
    );
  }

  Widget _buildAreaEditor(
    AppLocalizations l10n, {
    required String title,
    required String areaKey,
    required List<_BlockDraft> blocks,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          title,
          style: VigorTypography.headline.copyWith(
            fontSize: 16,
            color: VigorColors.textPrimary(context),
          ),
        ),
        const SizedBox(height: VigorSpacing.sm),
        if (blocks.isEmpty)
          Text(
            l10n.planEmptyArea,
            style: VigorTypography.caption.copyWith(
              color: VigorColors.textSecondary(context),
            ),
          ),
        _buildBlocksEditor(l10n, areaKey: areaKey, blocks: blocks),
      ],
    );
  }

  Widget _buildBlocksEditor(
    AppLocalizations l10n, {
    required String areaKey,
    required List<_BlockDraft> blocks,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final block in blocks) ...[
          _buildBlockEditor(l10n, blocks, block),
          const SizedBox(height: VigorSpacing.sm),
        ],
        Align(
          alignment: Alignment.centerLeft,
          child: AdaptiveTextButton(
            key: ValueKey('plan-add-block-$areaKey'),
            onPressed: () => setState(() => blocks.add(_BlockDraft.empty())),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.add, size: 16),
                const SizedBox(width: VigorSpacing.xs),
                Text(l10n.planAddBlock),
              ],
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildBlockEditor(
    AppLocalizations l10n,
    List<_BlockDraft> blocks,
    _BlockDraft block,
  ) {
    return Container(
      padding: VigorSpacing.paddingSm,
      decoration: BoxDecoration(
        color: VigorColors.stone.withValues(alpha: 0.06),
        borderRadius: VigorRadius.radiusSm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Text(
                l10n.planBlockRepeats,
                style: VigorTypography.label.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
              ),
              IconButton(
                key: ValueKey('plan-repeats-minus-${block.id}'),
                icon: const Icon(Icons.remove_circle_outline, size: 20),
                onPressed: block.repeats <= 1
                    ? null
                    : () => setState(() => block.repeats--),
              ),
              Text(
                '${block.repeats}',
                key: ValueKey('plan-repeats-value-${block.id}'),
                style: VigorTypography.data.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
              ),
              IconButton(
                key: ValueKey('plan-repeats-plus-${block.id}'),
                icon: const Icon(Icons.add_circle_outline, size: 20),
                onPressed: () => setState(() => block.repeats++),
              ),
              const Spacer(),
              IconButton(
                tooltip: l10n.planRemove,
                icon: const Icon(
                  Icons.delete_outline,
                  size: 20,
                  color: VigorColors.error,
                ),
                onPressed: () => setState(() => blocks.remove(block)),
              ),
            ],
          ),
          TextFormField(
            key: ValueKey('plan-block-rest-${block.id}'),
            initialValue: block.rest?.toString() ?? '',
            keyboardType: TextInputType.number,
            inputFormatters: [FilteringTextInputFormatter.digitsOnly],
            decoration: InputDecoration(
              labelText: l10n.planBlockRestSeconds,
              border: const OutlineInputBorder(),
              isDense: true,
            ),
            onChanged: (value) => block.rest = int.tryParse(value),
          ),
          const SizedBox(height: VigorSpacing.sm),
          for (final slot in block.slots) ...[
            _buildSlotEditor(l10n, block, slot),
            const SizedBox(height: VigorSpacing.sm),
          ],
          Align(
            alignment: Alignment.centerLeft,
            child: AdaptiveTextButton(
              key: ValueKey('plan-add-exercise-${block.id}'),
              onPressed: () => _addSlot(block),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.add, size: 16),
                  const SizedBox(width: VigorSpacing.xs),
                  Text(l10n.planAddExercise),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildSlotEditor(
    AppLocalizations l10n,
    _BlockDraft block,
    _SlotDraft slot,
  ) {
    return Container(
      padding: VigorSpacing.paddingSm,
      decoration: BoxDecoration(
        border: Border.all(color: VigorColors.border(context)),
        borderRadius: VigorRadius.radiusSm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (var index = 0; index < slot.alternatives.length; index++) ...[
            if (index > 0)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: VigorSpacing.xs),
                child: Text(
                  l10n.planAlternativeOr.toUpperCase(),
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.persimmon,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            _buildAlternativeEditor(l10n, slot, slot.alternatives[index]),
          ],
          Row(
            children: [
              AdaptiveTextButton(
                key: ValueKey('plan-add-alternative-${slot.id}'),
                onPressed: () => _addAlternative(slot),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const Icon(Icons.add, size: 16),
                    const SizedBox(width: VigorSpacing.xs),
                    Text(l10n.planAddAlternative),
                  ],
                ),
              ),
              const Spacer(),
              IconButton(
                key: ValueKey('plan-remove-slot-${slot.id}'),
                tooltip: l10n.planRemove,
                icon: const Icon(
                  Icons.delete_outline,
                  size: 20,
                  color: VigorColors.error,
                ),
                onPressed: () => setState(() => block.slots.remove(slot)),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildAlternativeEditor(
    AppLocalizations l10n,
    _SlotDraft slot,
    _AlternativeDraft alternative,
  ) {
    final item = _catalogById[alternative.exerciseId];
    final showWeight = item?.loadable != false;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                _exerciseName(alternative.exerciseId),
                style: VigorTypography.body.copyWith(
                  color: VigorColors.textPrimary(context),
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
            if (slot.alternatives.length > 1)
              IconButton(
                tooltip: l10n.planRemove,
                icon: const Icon(Icons.close, size: 18),
                onPressed: () =>
                    setState(() => slot.alternatives.remove(alternative)),
              ),
          ],
        ),
        if ((alternative.modifiers ?? const []).isNotEmpty)
          Wrap(
            spacing: VigorSpacing.xs,
            children: alternative.modifiers!
                .map((modifier) => Chip(label: Text(modifier)))
                .toList(),
          ),
        const SizedBox(height: VigorSpacing.xs),
        Row(
          children: [
            ChoiceChip(
              label: Text(l10n.repsLabel),
              selected: !alternative.isDuration,
              onSelected: (_) => setState(() => alternative.isDuration = false),
            ),
            const SizedBox(width: VigorSpacing.sm),
            ChoiceChip(
              label: Text(l10n.durationSecondsLabel),
              selected: alternative.isDuration,
              onSelected: (_) => setState(() => alternative.isDuration = true),
            ),
            const SizedBox(width: VigorSpacing.sm),
            Expanded(
              child: TextFormField(
                key: ValueKey('plan-dose-${slot.id}-${alternative.exerciseId}'),
                initialValue: alternative.dose > 0 ? '${alternative.dose}' : '',
                keyboardType: TextInputType.number,
                inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                decoration: InputDecoration(
                  labelText: alternative.isDuration
                      ? l10n.durationSecondsLabel
                      : l10n.repsLabel,
                  border: const OutlineInputBorder(),
                  isDense: true,
                ),
                onChanged: (value) =>
                    alternative.dose = int.tryParse(value) ?? 0,
              ),
            ),
          ],
        ),
        const SizedBox(height: VigorSpacing.sm),
        Row(
          children: [
            if (showWeight) ...[
              Expanded(
                child: TextFormField(
                  key: ValueKey(
                    'plan-weight-${slot.id}-${alternative.exerciseId}',
                  ),
                  initialValue: alternative.weightKg?.toString() ?? '',
                  keyboardType: const TextInputType.numberWithOptions(
                    decimal: true,
                  ),
                  decoration: InputDecoration(
                    labelText: l10n.planWeightOptional,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onChanged: (value) => alternative.weightKg = double.tryParse(
                    value.replaceAll(',', '.'),
                  ),
                ),
              ),
              const SizedBox(width: VigorSpacing.sm),
            ],
            Expanded(
              child: TextFormField(
                key: ValueKey('plan-rest-${slot.id}-${alternative.exerciseId}'),
                initialValue: alternative.rest?.toString() ?? '',
                keyboardType: TextInputType.number,
                inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                decoration: InputDecoration(
                  labelText: l10n.planRestOptionalSeconds,
                  border: const OutlineInputBorder(),
                  isDense: true,
                ),
                onChanged: (value) => alternative.rest = int.tryParse(value),
              ),
            ),
          ],
        ),
      ],
    );
  }

  /// Recap: days side by side, one column per day. Editable
  /// through the back-to-edit action; persistence happens only
  /// on confirm. Absent rests read as Vigor values, distinct
  /// from trainer values (Q-004).
  Widget _buildRecap(AppLocalizations l10n) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            VigorSpacing.lg,
            VigorSpacing.lg,
            VigorSpacing.lg,
            VigorSpacing.sm,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _nameController.text.trim(),
                style: VigorTypography.headline.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
              ),
            ],
          ),
        ),
        Expanded(
          child: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: VigorSpacing.lg),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final day in _days) ...[
                  _buildRecapDay(l10n, day),
                  const SizedBox(width: VigorSpacing.md),
                ],
              ],
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildRecapDay(AppLocalizations l10n, _DayDraft day) {
    return SizedBox(
      width: 260,
      child: SingleChildScrollView(
        child: Container(
          padding: VigorSpacing.paddingMd,
          decoration: BoxDecoration(
            color: VigorColors.surface(context),
            borderRadius: VigorRadius.radiusMd,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                day.label.trim().isEmpty
                    ? l10n.planSelectDay
                    : day.label.trim(),
                style: VigorTypography.headline.copyWith(
                  fontSize: 16,
                  color: VigorColors.textPrimary(context),
                ),
              ),
              const SizedBox(height: VigorSpacing.sm),
              _buildRecapArea(l10n, l10n.routineWarmup, day.warmup),
              for (final section in day.work)
                _buildRecapArea(
                  l10n,
                  section.label?.trim().isNotEmpty == true
                      ? section.label!.trim()
                      : l10n.planWorkArea,
                  section.blocks,
                ),
              _buildRecapArea(l10n, l10n.routineCooldown, day.cooldown),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildRecapArea(
    AppLocalizations l10n,
    String title,
    List<_BlockDraft> blocks,
  ) {
    return Padding(
      padding: const EdgeInsets.only(bottom: VigorSpacing.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: VigorTypography.label.copyWith(
              color: VigorColors.stone,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: VigorSpacing.xs),
          if (blocks.isEmpty)
            Text(
              l10n.planEmptyArea,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
          for (final block in blocks) ...[
            Text(
              '${block.repeats}× · ${block.rest != null ? l10n.restSeconds(block.rest!) : l10n.planRestByVigor}',
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
            for (final slot in block.slots)
              Padding(
                padding: const EdgeInsets.only(
                  left: VigorSpacing.sm,
                  top: VigorSpacing.xs,
                ),
                child: Text(
                  slot.alternatives
                      .map(
                        (alternative) => _recapAlternative(l10n, alternative),
                      )
                      .join(' ${l10n.planAlternativeOr} '),
                  style: VigorTypography.body.copyWith(
                    color: VigorColors.textPrimary(context),
                  ),
                ),
              ),
            const SizedBox(height: VigorSpacing.sm),
          ],
        ],
      ),
    );
  }

  String _recapAlternative(AppLocalizations l10n, _AlternativeDraft alt) {
    final dose = alt.isDuration
        ? l10n.durationSeconds(alt.dose)
        : l10n.repsCount(alt.dose);
    final parts = <String>['${_exerciseName(alt.exerciseId)} $dose'];
    if (alt.weightKg != null) parts.add(l10n.weightKgValue(alt.weightKg!));
    parts.add(
      alt.rest != null ? l10n.restSeconds(alt.rest!) : l10n.planRestByVigor,
    );
    return parts.join(' · ');
  }
}

String _newId() => const Uuid().v4();

class _DayDraft {
  final String id;
  String label;
  final List<_BlockDraft> warmup;
  final List<_SectionDraft> work;
  final List<_BlockDraft> cooldown;

  _DayDraft({
    required this.id,
    required this.label,
    required this.warmup,
    required this.work,
    required this.cooldown,
  });

  factory _DayDraft.empty() => _DayDraft(
    id: _newId(),
    label: '',
    warmup: [],
    work: [_SectionDraft.empty()],
    cooldown: [],
  );

  factory _DayDraft.fromModel(PlanDay day) => _DayDraft(
    id: day.id,
    label: day.label,
    warmup: day.warmup.map(_BlockDraft.fromModel).toList(),
    work: day.work.isEmpty
        ? [_SectionDraft.empty()]
        : day.work.map(_SectionDraft.fromModel).toList(),
    cooldown: day.cooldown.map(_BlockDraft.fromModel).toList(),
  );

  List<_BlockDraft> get allBlocks => [
    ...warmup,
    for (final section in work) ...section.blocks,
    ...cooldown,
  ];

  PlanDay toModel() => PlanDay(
    id: id,
    label: label.trim(),
    warmup: warmup.map((block) => block.toModel()).toList(),
    work: work.map((section) => section.toModel()).toList(),
    cooldown: cooldown.map((block) => block.toModel()).toList(),
  );
}

class _SectionDraft {
  final String id;
  String? label;
  final List<_BlockDraft> blocks;

  _SectionDraft({required this.id, this.label, required this.blocks});

  factory _SectionDraft.empty() => _SectionDraft(id: _newId(), blocks: []);

  factory _SectionDraft.fromModel(PlanSection section) => _SectionDraft(
    id: section.id,
    label: section.label,
    blocks: section.blocks.map(_BlockDraft.fromModel).toList(),
  );

  PlanSection toModel() => PlanSection(
    id: id,
    label: label,
    blocks: blocks.map((block) => block.toModel()).toList(),
  );
}

class _BlockDraft {
  final String id;
  int repeats;
  int? rest;
  final List<_SlotDraft> slots;

  _BlockDraft({
    required this.id,
    required this.repeats,
    this.rest,
    required this.slots,
  });

  factory _BlockDraft.empty() =>
      _BlockDraft(id: _newId(), repeats: 1, slots: []);

  factory _BlockDraft.fromModel(PlanBlock block) => _BlockDraft(
    id: block.id,
    repeats: block.repeats,
    rest: block.rest,
    slots: block.slots.map(_SlotDraft.fromModel).toList(),
  );

  PlanBlock toModel() => PlanBlock(
    id: id,
    repeats: repeats,
    rest: rest,
    slots: slots.map((slot) => slot.toModel()).toList(),
  );
}

class _SlotDraft {
  final String id;
  final List<_AlternativeDraft> alternatives;

  _SlotDraft({String? id, required this.alternatives}) : id = id ?? _newId();

  factory _SlotDraft.fromModel(PlanSlot slot) => _SlotDraft(
    id: slot.id,
    alternatives: slot.alternatives.map(_AlternativeDraft.fromModel).toList(),
  );

  PlanSlot toModel() => PlanSlot(
    id: id,
    alternatives: alternatives.map((alt) => alt.toModel()).toList(),
  );
}

class _AlternativeDraft {
  final String exerciseId;
  bool isDuration;
  int dose;
  double? weightKg;
  int? rest;
  final List<String>? modifiers;

  _AlternativeDraft({
    required this.exerciseId,
    required this.isDuration,
    required this.dose,
    this.weightKg,
    this.rest,
    this.modifiers,
  });

  factory _AlternativeDraft.fromCatalog(ExerciseCatalogItem item) {
    final mode = item.mode.toLowerCase();
    final isDuration = mode.contains('duration') || mode.contains('time');
    return _AlternativeDraft(
      exerciseId: item.id,
      isDuration: isDuration,
      dose: isDuration ? 30 : 10,
    );
  }

  factory _AlternativeDraft.fromModel(PlanAlternative alternative) =>
      _AlternativeDraft(
        exerciseId: alternative.exerciseId,
        isDuration: alternative.duration > 0,
        dose: alternative.duration > 0
            ? alternative.duration
            : alternative.reps,
        weightKg: alternative.weightKg,
        rest: alternative.rest,
        modifiers: alternative.modifiers,
      );

  PlanAlternative toModel() => PlanAlternative(
    exerciseId: exerciseId,
    reps: isDuration ? 0 : dose,
    duration: isDuration ? dose : 0,
    weightKg: weightKg,
    rest: rest,
    modifiers: modifiers,
  );
}
