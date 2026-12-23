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
/// The outer corners of the selected item round to a pill while
/// the inner corners keep a small radius, and the unselected
/// items keep the small radius on every corner. A plain rounded
/// rectangle carries the shape: a relative material shape scaled
/// its rounding against the button box and rendered the selected
/// item as a blob over its own label.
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

  static const _outerRadius = Radius.circular(999);
  static const _innerRadius = Radius.circular(12);

  RoundedRectangleBorder _shapeFor({
    required int index,
    required bool isSelected,
  }) {
    final isFirst = index == 0;
    final isLast = index == items.length - 1;
    return RoundedRectangleBorder(
      borderRadius: BorderRadius.only(
        topLeft: isFirst && isSelected ? _outerRadius : _innerRadius,
        bottomLeft: isFirst && isSelected ? _outerRadius : _innerRadius,
        topRight: isLast && isSelected ? _outerRadius : _innerRadius,
        bottomRight: isLast && isSelected ? _outerRadius : _innerRadius,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        for (var i = 0; i < items.length; i++) ...[
          if (i > 0) const SizedBox(width: 2),
          Expanded(child: _buildItem(context, items[i], i)),
        ],
      ],
    );
  }

  Widget _buildItem(
    BuildContext context,
    ExpressiveButtonGroupItem<T> item,
    int index,
  ) {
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
        : OutlinedButton(onPressed: onPressed, style: style, child: item.label);
  }
}
