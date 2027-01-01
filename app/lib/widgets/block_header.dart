import 'package:material_ui/material_ui.dart';

import '../design/tokens.dart';
import '../generated/app_localizations.dart';

/// Header row of one training block: the block label on the
/// left, the block-level chips (rounds, rest) on the right.
/// It renders once per block, before the exercise list, so a
/// long exercise title never runs under the chips. A routine
/// with one block shows the plain label; with more blocks the
/// label carries the block number within the routine. Chip
/// visibility matches the former overlay: rounds only above
/// one, rest only above zero seconds.
class BlockHeader extends StatelessWidget {
  final int blockNumber;
  final int totalBlocks;
  final int repeats;
  final int rest;

  const BlockHeader({
    super.key,
    required this.blockNumber,
    required this.totalBlocks,
    required this.repeats,
    required this.rest,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Row(
      children: [
        Expanded(
          child: Text(
            totalBlocks > 1 ? l10n.blockNumber(blockNumber) : l10n.blockLabel,
            style: VigorTypography.body.copyWith(
              fontWeight: FontWeight.w600,
              color: VigorColors.textPrimary(context),
            ),
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (repeats > 1) _chip(Icons.repeat, l10n.blockRounds(repeats)),
        if (repeats > 1 && rest > 0) const SizedBox(width: VigorSpacing.xs),
        if (rest > 0) _chip(Icons.hourglass_bottom, l10n.restSeconds(rest)),
      ],
    );
  }

  Widget _chip(IconData icon, String label) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: VigorSpacing.sm,
        vertical: VigorSpacing.xs,
      ),
      decoration: BoxDecoration(
        color: VigorColors.stone.withValues(alpha: 0.1),
        borderRadius: VigorRadius.radiusSm,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: VigorColors.stone),
          const SizedBox(width: VigorSpacing.xs),
          Text(
            label,
            style: VigorTypography.data.copyWith(
              fontWeight: FontWeight.bold,
              color: VigorColors.stone,
            ),
          ),
        ],
      ),
    );
  }
}
