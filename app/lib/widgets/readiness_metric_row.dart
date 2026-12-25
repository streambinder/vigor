import 'package:material_ui/material_ui.dart';

import '../design/tokens.dart';

/// One metric row in the readiness details: icon and label on the
/// left, the measured value on the right. The status colours the
/// deviation chip when the metric carries one; a metric without a
/// chip, recent load included, shows the status as a dot in the
/// same colours. An absent or unknown status renders neither.
class ReadinessMetricRow extends StatelessWidget {
  static const statusDotKey = ValueKey('readiness-metric-status-dot');

  final IconData icon;
  final String label;
  final String? detail;
  final String value;
  final String? chip;
  final String? status;

  const ReadinessMetricRow({
    super.key,
    required this.icon,
    required this.label,
    this.detail,
    required this.value,
    this.chip,
    this.status,
  });

  @override
  Widget build(BuildContext context) {
    final statusColor = switch (status) {
      'good' => VigorColors.success,
      'caution' => VigorColors.warning,
      'poor' => VigorColors.error,
      _ => null,
    };
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: VigorSpacing.sm),
      child: Row(
        children: [
          Icon(icon, size: 20, color: VigorColors.stone),
          const SizedBox(width: VigorSpacing.sm),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: VigorTypography.body.copyWith(
                    color: VigorColors.textPrimary(context),
                    fontWeight: FontWeight.w600,
                  ),
                ),
                if (detail != null)
                  Text(
                    detail!,
                    style: VigorTypography.caption.copyWith(
                      color: VigorColors.textSecondary(context),
                    ),
                  ),
              ],
            ),
          ),
          Text(
            value,
            style: VigorTypography.data.copyWith(
              color: VigorColors.textPrimary(context),
              fontWeight: FontWeight.w700,
            ),
          ),
          if (chip != null) ...[
            const SizedBox(width: VigorSpacing.sm),
            Text(
              chip!,
              style: VigorTypography.caption.copyWith(
                color: statusColor ?? VigorColors.stone,
                fontWeight: FontWeight.w700,
              ),
            ),
          ] else if (statusColor != null) ...[
            const SizedBox(width: VigorSpacing.sm),
            Container(
              key: statusDotKey,
              width: VigorSpacing.sm,
              height: VigorSpacing.sm,
              decoration: BoxDecoration(
                color: statusColor,
                shape: BoxShape.circle,
              ),
            ),
          ],
        ],
      ),
    );
  }
}
