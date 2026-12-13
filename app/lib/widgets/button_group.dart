import 'package:material_ui/material_ui.dart';

/// One option of an [ExpressiveButtonGroup].
class ExpressiveButtonGroupItem<T> {
  const ExpressiveButtonGroupItem({
    required this.value,
    required this.label,
    this.icon,
    this.enabled = true,
  });

  final T value;
  final Widget label;
  final IconData? icon;
  final bool enabled;
}

/// Connected button group, the Expressive-native alternative to
/// [SegmentedButton], which has no Expressive form.
///
/// The selected item is a tonal filled button, the others are outlined.
/// Selection is required: tapping the selected item does nothing, so the
/// group never has an empty selection.
///
/// The shape morphs with the selection: the outer corners of the selected
/// item round to a pill while the inner corners square off, and the
/// unselected items keep a small corner radius. The morph is the button
/// theme's own style interpolation, the same accepted loss as the press
/// morph (plan F-2): a tween, not a spring.
class ExpressiveButtonGroup<T> extends StatelessWidget {
  const ExpressiveButtonGroup({
    super.key,
    required this.items,
    required this.selected,
    required this.onSelected,
  });

  final List<ExpressiveButtonGroupItem<T>> items;
  final T selected;
  final ValueChanged<T> onSelected;

  static const _outerRadius = 0.5;
  static const _unselectedRadius = 0.15;

  MaterialShapeBorder _shapeFor({required int index, required bool isSelected}) {
    final isFirst = index == 0;
    final isLast = index == items.length - 1;
    // RoundedPolygon.rectangle vertices are ordered bottom-right,
    // bottom-left, top-left, top-right.
    final rounding = <CornerRounding>[
      CornerRounding(radius: isLast && isSelected ? _outerRadius : _unselectedRadius),
      CornerRounding(radius: isFirst && isSelected ? _outerRadius : _unselectedRadius),
      CornerRounding(radius: isFirst && isSelected ? _outerRadius : _unselectedRadius),
      CornerRounding(radius: isLast && isSelected ? _outerRadius : _unselectedRadius),
    ];
    // A single item rounds all four corners when selected.
    if (items.length == 1 && isSelected) {
      for (var i = 0; i < rounding.length; i++) {
        rounding[i] = const CornerRounding(radius: _outerRadius);
      }
    }
    return MaterialShapeBorder(
      shape: RoundedPolygon.rectangle(
        width: 1,
        height: 1,
        center: const Offset(0.5, 0.5),
        perVertexRounding: rounding,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        for (var i = 0; i < items.length; i++) ...[
          if (i > 0) const SizedBox(width: 2),
          Expanded(
            child: _buildItem(context, items[i], i),
          ),
        ],
      ],
    );
  }

  Widget _buildItem(BuildContext context, ExpressiveButtonGroupItem<T> item, int index) {
    final isSelected = item.value == selected;
    final shape = _shapeFor(index: index, isSelected: isSelected);
    // Selection is required: the selected item stays enabled-looking and
    // tapping it is a no-op, so the group never clears its selection.
    final onPressed = !item.enabled
        ? null
        : isSelected
            ? () {}
            : () => onSelected(item.value);
    // Reduced-motion gate: the selection morph rides the button's own
    // AnimatedTheme, which has no platform gate of its own, so the
    // transition is made instant by zeroing its animation duration.
    final style = ButtonStyle(
      shape: WidgetStateProperty.all<OutlinedBorder>(shape),
      animationDuration: MediaQuery.disableAnimationsOf(context)
          ? Duration.zero
          : null,
    );

    if (item.icon != null) {
      return isSelected
          ? FilledButton.tonalIcon(
              onPressed: onPressed,
              style: style,
              icon: Icon(item.icon),
              label: item.label,
            )
          : OutlinedButton.icon(
              onPressed: onPressed,
              style: style,
              icon: Icon(item.icon),
              label: item.label,
            );
    }
    return isSelected
        ? FilledButton.tonal(
            onPressed: onPressed,
            style: style,
            child: item.label,
          )
        : OutlinedButton(
            onPressed: onPressed,
            style: style,
            child: item.label,
          );
  }
}
