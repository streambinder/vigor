import 'package:material_ui/material_ui.dart';

import '../design/tokens.dart';

/// One option of a [VigorSegmentedControl].
class VigorSegmentedControlItem<T> {
  const VigorSegmentedControlItem({
    required this.value,
    required this.label,
    required this.selectedColor,
    this.icon,
    this.enabled = true,
  });

  final T value;
  final String label;
  final IconData? icon;
  final bool enabled;

  /// Indicator color while this item is selected.
  final Color selectedColor;
}

/// Segmented control in the Activity screen style: a surface
/// track with a full-tab indicator, both at [VigorRadius.radiusSm],
/// white label on the indicator and secondary label off it.
///
/// The Activity control itself stays a [TabBar], coupled to its
/// swipeable [TabBarView]; this widget carries the same style to
/// surfaces with no tab view, and animates the indicator position
/// and color together when the selection moves.
class VigorSegmentedControl<T> extends StatelessWidget {
  const VigorSegmentedControl({
    super.key,
    required this.items,
    required this.selected,
    required this.onSelected,
  });

  final List<VigorSegmentedControlItem<T>> items;
  final T selected;
  final ValueChanged<T> onSelected;

  static const indicatorKey = ValueKey('segmented-control-indicator');
  static const trackKey = ValueKey('segmented-control-track');

  @override
  Widget build(BuildContext context) {
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final selectedIndex = items.indexWhere((item) => item.value == selected);
    final duration = MediaQuery.disableAnimationsOf(context)
        ? Duration.zero
        : VigorAnimation.medium;
    return Container(
      key: trackKey,
      height: 48,
      decoration: BoxDecoration(
        color: isDark ? VigorColors.darkSurface : VigorColors.lightSurface,
        borderRadius: VigorRadius.radiusSm,
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final itemWidth = constraints.maxWidth / items.length;
          return Stack(
            children: [
              AnimatedPositioned(
                duration: duration,
                curve: VigorAnimation.defaultCurve,
                left: selectedIndex * itemWidth,
                top: 0,
                bottom: 0,
                width: itemWidth,
                child: AnimatedContainer(
                  key: indicatorKey,
                  duration: duration,
                  curve: VigorAnimation.defaultCurve,
                  decoration: BoxDecoration(
                    color: items[selectedIndex].selectedColor,
                    borderRadius: VigorRadius.radiusSm,
                  ),
                ),
              ),
              Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final item in items)
                    Expanded(child: _buildItem(context, item, duration)),
                ],
              ),
            ],
          );
        },
      ),
    );
  }

  Widget _buildItem(
    BuildContext context,
    VigorSegmentedControlItem<T> item,
    Duration duration,
  ) {
    final isSelected = item.value == selected;
    final color = isSelected
        ? Colors.white
        : item.enabled
        ? VigorColors.textSecondary(context)
        : VigorColors.textMuted(context);
    return Semantics(
      button: true,
      selected: isSelected,
      enabled: item.enabled,
      child: InkWell(
        borderRadius: VigorRadius.radiusSm,
        onTap: !item.enabled || isSelected
            ? null
            : () => onSelected(item.value),
        child: TweenAnimationBuilder<Color?>(
          duration: duration,
          curve: VigorAnimation.defaultCurve,
          tween: ColorTween(end: color),
          builder: (context, animatedColor, _) {
            // Expand to the whole segment: the icon and label
            // group centers in it, and the InkWell above takes
            // taps on the full segment, edges included, not
            // only on the icon and label strip.
            return SizedBox.expand(
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.center,
                children: [
                  if (item.icon != null) ...[
                    Icon(item.icon, size: 18, color: animatedColor),
                    const SizedBox(width: 6),
                  ],
                  Flexible(
                    child: Text(
                      item.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: VigorTypography.label.copyWith(
                        color: animatedColor,
                        fontWeight: isSelected
                            ? FontWeight.w600
                            : FontWeight.normal,
                      ),
                    ),
                  ),
                ],
              ),
            );
          },
        ),
      ),
    );
  }
}
