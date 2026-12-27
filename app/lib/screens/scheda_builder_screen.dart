import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:provider/provider.dart';
import 'package:uuid/uuid.dart';

import '../design/tokens.dart';
import '../dto/exercise_catalog_item.dart';
import '../generated/app_localizations.dart';
import '../models/api_response.dart';
import '../models/gym.dart';
import '../models/scheda.dart';
import '../models/scheda_alternative.dart';
import '../models/scheda_block.dart';
import '../models/scheda_day.dart';
import '../models/scheda_section.dart';
import '../models/scheda_slot.dart';
import '../services/service_locator.dart';
import '../widgets/adaptive/adaptive.dart';
import '../widgets/exercise_catalog_picker.dart';

/// Trainer scheda builder (cycle 028): name, mandatory gym,
/// ordered days with the three fixed areas, generic repeated
/// blocks, slots with OR alternatives picked from the catalog.
/// Nothing persists until the recap is confirmed.
class SchedaBuilderScreen extends StatefulWidget {
  final Scheda? scheda;
  final List<Gym> gyms;

  const SchedaBuilderScreen({super.key, this.scheda, required this.gyms});

  @override
  State<SchedaBuilderScreen> createState() => _SchedaBuilderScreenState();
}

class _SchedaBuilderScreenState extends State<SchedaBuilderScreen> {
  final _nameController = TextEditingController();
  String? _gymId;
  late final List<_DayDraft> _days;
  final Map<String, ExerciseCatalogItem> _catalogById = {};
  bool _showRecap = false;
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    final scheda = widget.scheda;
    if (scheda != null) {
      _nameController.text = scheda.name;
      _gymId = scheda.gymId;
      _days = scheda.days.map(_DayDraft.fromModel).toList();
    } else {
      _gymId = widget.gyms.length == 1 ? widget.gyms.first.id : null;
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
        .schedaService
        .getCatalog()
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
      return l10n.schedaValidationName;
    }
    if (_gymId == null || _gymId!.isEmpty) return l10n.schedaValidationGym;
    if (_days.isEmpty) return l10n.schedaValidationDayEmpty;
    for (final day in _days) {
      final blocks = day.allBlocks;
      if (blocks.isEmpty) return l10n.schedaValidationDayEmpty;
      for (final block in blocks) {
        if (block.slots.isEmpty) return l10n.schedaValidationBlockEmpty;
        for (final slot in block.slots) {
          if (slot.alternatives.isEmpty) {
            return l10n.schedaValidationBlockEmpty;
          }
          for (final alternative in slot.alternatives) {
            if (alternative.dose <= 0) return l10n.schedaValidationDose;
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
    final service = context.read<ServiceLocator>().schedaService;
    final days = _days.map((day) => day.toModel()).toList();
    final existing = widget.scheda;
    final response = existing == null
        ? await service.createScheda(
            name: _nameController.text.trim(),
            gymId: _gymId!,
            days: days,
          )
        : await service.updateScheda(
            id: existing.id,
            name: _nameController.text.trim(),
            gymId: _gymId,
            days: days,
          );
    if (!mounted) return;
    setState(() => _saving = false);
    if (response.isSuccess) {
      AdaptiveNotification.show(context: context, message: l10n.schedaSaved);
      Navigator.of(context).pop(true);
    } else {
      AdaptiveNotification.showError(
        context: context,
        message: l10n.schedaSaveFailed,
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
              ? l10n.schedaRecapTitle
              : widget.scheda == null
              ? l10n.schedaBuilderTitle
              : l10n.schedaEditTitle,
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
                        key: const ValueKey('scheda-recap-edit'),
                        isSecondary: true,
                        onPressed: _saving
                            ? null
                            : () => setState(() => _showRecap = false),
                        child: Text(l10n.schedaRecapEdit),
                      ),
                    ),
                    const SizedBox(width: VigorSpacing.md),
                    Expanded(
                      child: AdaptiveButton(
                        key: const ValueKey('scheda-confirm-save'),
                        onPressed: _saving ? null : _save,
                        child: _saving
                            ? const AdaptiveLoadingIndicator()
                            : Text(l10n.schedaConfirmSave),
                      ),
                    ),
                  ],
                )
              : AdaptiveButton(
                  key: const ValueKey('scheda-open-recap'),
                  onPressed: _openRecap,
                  child: Text(l10n.schedaRecapTitle),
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
          key: const ValueKey('scheda-name-field'),
          controller: _nameController,
          labelText: l10n.schedaName,
          placeholder: l10n.schedaNamePlaceholder,
        ),
        const SizedBox(height: VigorSpacing.md),
        if (widget.gyms.isEmpty)
          Text(
            l10n.noGymsDefinedCreateOne,
            style: VigorTypography.caption.copyWith(
              color: VigorColors.textSecondary(context),
              fontStyle: FontStyle.italic,
            ),
          )
        else
          DropdownButtonFormField<String>(
            key: const ValueKey('scheda-gym-dropdown'),
            initialValue: widget.gyms.any((gym) => gym.id == _gymId)
                ? _gymId
                : null,
            decoration: InputDecoration(
              labelText: l10n.gym,
              border: const OutlineInputBorder(),
              isDense: true,
            ),
            hint: Text(l10n.selectAGym),
            items: widget.gyms
                .map(
                  (gym) => DropdownMenuItem<String>(
                    value: gym.id,
                    child: Text(gym.name),
                  ),
                )
                .toList(),
            onChanged: (value) => setState(() => _gymId = value),
          ),
        const SizedBox(height: VigorSpacing.lg),
        for (var index = 0; index < _days.length; index++) ...[
          _buildDayEditor(l10n, _days[index], index),
          const SizedBox(height: VigorSpacing.lg),
        ],
        AdaptiveButton(
          key: const ValueKey('scheda-add-day'),
          isSecondary: true,
          onPressed: () => setState(() => _days.add(_DayDraft.empty())),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.add, size: 18),
              const SizedBox(width: VigorSpacing.xs),
              Text(l10n.schedaAddDay),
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
                  key: ValueKey('scheda-day-label-${day.id}'),
                  initialValue: day.label,
                  decoration: InputDecoration(
                    labelText: l10n.schedaDayLabel,
                    hintText: l10n.schedaDayLabelPlaceholder,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onChanged: (value) => day.label = value,
                ),
              ),
              IconButton(
                tooltip: l10n.schedaMoveUp,
                icon: const Icon(Icons.arrow_upward, size: 20),
                onPressed: index == 0
                    ? null
                    : () => setState(() {
                        _days.removeAt(index);
                        _days.insert(index - 1, day);
                      }),
              ),
              IconButton(
                tooltip: l10n.schedaMoveDown,
                icon: const Icon(Icons.arrow_downward, size: 20),
                onPressed: index == _days.length - 1
                    ? null
                    : () => setState(() {
                        _days.removeAt(index);
                        _days.insert(index + 1, day);
                      }),
              ),
              IconButton(
                tooltip: l10n.schedaRemoveDay,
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
            l10n.schedaWorkArea,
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
              key: ValueKey('scheda-add-section-${day.id}'),
              onPressed: () =>
                  setState(() => day.work.add(_SectionDraft.empty())),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.add, size: 16),
                  const SizedBox(width: VigorSpacing.xs),
                  Text(l10n.schedaAddWorkSection),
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
                  key: ValueKey('scheda-section-label-${section.id}'),
                  initialValue: section.label ?? '',
                  decoration: InputDecoration(
                    labelText: l10n.schedaWorkSectionLabel,
                    border: const OutlineInputBorder(),
                    isDense: true,
                  ),
                  onChanged: (value) =>
                      section.label = value.trim().isEmpty ? null : value,
                ),
              ),
              IconButton(
                tooltip: l10n.schedaRemove,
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
            l10n.schedaEmptyArea,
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
            key: ValueKey('scheda-add-block-$areaKey'),
            onPressed: () => setState(() => blocks.add(_BlockDraft.empty())),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.add, size: 16),
                const SizedBox(width: VigorSpacing.xs),
                Text(l10n.schedaAddBlock),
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
                l10n.schedaBlockRepeats,
                style: VigorTypography.label.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
              ),
              IconButton(
                key: ValueKey('scheda-repeats-minus-${block.id}'),
                icon: const Icon(Icons.remove_circle_outline, size: 20),
                onPressed: block.repeats <= 1
                    ? null
                    : () => setState(() => block.repeats--),
              ),
              Text(
                '${block.repeats}',
                key: ValueKey('scheda-repeats-value-${block.id}'),
                style: VigorTypography.data.copyWith(
                  color: VigorColors.textPrimary(context),
                ),
              ),
              IconButton(
                key: ValueKey('scheda-repeats-plus-${block.id}'),
                icon: const Icon(Icons.add_circle_outline, size: 20),
                onPressed: () => setState(() => block.repeats++),
              ),
              const Spacer(),
              IconButton(
                tooltip: l10n.schedaRemove,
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
            key: ValueKey('scheda-block-rest-${block.id}'),
            initialValue: block.rest?.toString() ?? '',
            keyboardType: TextInputType.number,
            inputFormatters: [FilteringTextInputFormatter.digitsOnly],
            decoration: InputDecoration(
              labelText: l10n.schedaBlockRestSeconds,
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
              key: ValueKey('scheda-add-exercise-${block.id}'),
              onPressed: () => _addSlot(block),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.add, size: 16),
                  const SizedBox(width: VigorSpacing.xs),
                  Text(l10n.schedaAddExercise),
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
                  l10n.schedaAlternativeOr.toUpperCase(),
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
                key: ValueKey('scheda-add-alternative-${slot.id}'),
                onPressed: () => _addAlternative(slot),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const Icon(Icons.add, size: 16),
                    const SizedBox(width: VigorSpacing.xs),
                    Text(l10n.schedaAddAlternative),
                  ],
                ),
              ),
              const Spacer(),
              AdaptiveTextButton(
                isDestructive: true,
                onPressed: () => setState(() => block.slots.remove(slot)),
                child: Text(l10n.schedaRemove),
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
                tooltip: l10n.schedaRemove,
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
                key: ValueKey(
                  'scheda-dose-${slot.id}-${alternative.exerciseId}',
                ),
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
                    'scheda-weight-${slot.id}-${alternative.exerciseId}',
                  ),
                  initialValue: alternative.weightKg?.toString() ?? '',
                  keyboardType: const TextInputType.numberWithOptions(
                    decimal: true,
                  ),
                  decoration: InputDecoration(
                    labelText: l10n.schedaWeightOptional,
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
                key: ValueKey(
                  'scheda-rest-${slot.id}-${alternative.exerciseId}',
                ),
                initialValue: alternative.rest?.toString() ?? '',
                keyboardType: TextInputType.number,
                inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                decoration: InputDecoration(
                  labelText: l10n.schedaRestOptionalSeconds,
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
    final gymName = widget.gyms
        .where((gym) => gym.id == _gymId)
        .map((gym) => gym.name)
        .firstOrNull;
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
              if (gymName != null)
                Text(
                  gymName,
                  style: VigorTypography.caption.copyWith(
                    color: VigorColors.textSecondary(context),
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
                    ? l10n.schedaSelectDay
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
                      : l10n.schedaWorkArea,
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
              l10n.schedaEmptyArea,
              style: VigorTypography.caption.copyWith(
                color: VigorColors.textSecondary(context),
              ),
            ),
          for (final block in blocks) ...[
            Text(
              '${block.repeats}× · ${block.rest != null ? l10n.restSeconds(block.rest!) : l10n.schedaRestByVigor}',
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
                      .join(' ${l10n.schedaAlternativeOr} '),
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
      alt.rest != null ? l10n.restSeconds(alt.rest!) : l10n.schedaRestByVigor,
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

  factory _DayDraft.fromModel(SchedaDay day) => _DayDraft(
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

  SchedaDay toModel() => SchedaDay(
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

  factory _SectionDraft.fromModel(SchedaSection section) => _SectionDraft(
    id: section.id,
    label: section.label,
    blocks: section.blocks.map(_BlockDraft.fromModel).toList(),
  );

  SchedaSection toModel() => SchedaSection(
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

  factory _BlockDraft.fromModel(SchedaBlock block) => _BlockDraft(
    id: block.id,
    repeats: block.repeats,
    rest: block.rest,
    slots: block.slots.map(_SlotDraft.fromModel).toList(),
  );

  SchedaBlock toModel() => SchedaBlock(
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

  factory _SlotDraft.fromModel(SchedaSlot slot) => _SlotDraft(
    id: slot.id,
    alternatives: slot.alternatives.map(_AlternativeDraft.fromModel).toList(),
  );

  SchedaSlot toModel() => SchedaSlot(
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

  factory _AlternativeDraft.fromModel(SchedaAlternative alternative) =>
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

  SchedaAlternative toModel() => SchedaAlternative(
    exerciseId: exerciseId,
    reps: isDuration ? 0 : dose,
    duration: isDuration ? dose : 0,
    weightKg: weightKg,
    rest: rest,
    modifiers: modifiers,
  );
}
