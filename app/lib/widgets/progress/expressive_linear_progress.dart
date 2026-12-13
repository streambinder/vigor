import 'package:flutter/physics.dart';
import 'package:material_ui/material_ui.dart';

/// Determinate linear progress whose value changes ride the Expressive
/// default spatial spring.
///
/// The standard [LinearProgressIndicator] is kept, flat as Expressive
/// wants it: there is no sine wave on a linear progress. Only the value
/// moves, on [Springs.expressiveDefaultSpatial]. With reduced motion the
/// value jumps straight to its target.
class ExpressiveLinearProgress extends StatefulWidget {
  const ExpressiveLinearProgress({
    super.key,
    required this.value,
    this.color,
    this.backgroundColor,
    this.minHeight = 5,
  });

  final double value;
  final Color? color;
  final Color? backgroundColor;
  final double minHeight;

  @override
  State<ExpressiveLinearProgress> createState() => _ExpressiveLinearProgressState();
}

class _ExpressiveLinearProgressState extends State<ExpressiveLinearProgress>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  double _displayed = 0;

  @override
  void initState() {
    super.initState();
    _displayed = widget.value.clamp(0.0, 1.0);
    _controller = AnimationController(vsync: this)
      ..addListener(() => setState(() => _displayed = _controller.value));
  }

  @override
  void didUpdateWidget(ExpressiveLinearProgress oldWidget) {
    super.didUpdateWidget(oldWidget);
    final target = widget.value.clamp(0.0, 1.0);
    if (target == _displayed) return;
    if (MediaQuery.disableAnimationsOf(context)) {
      _controller.stop();
      setState(() => _displayed = target);
      return;
    }
    _controller.animateWith(
      SpringSimulation(
        Springs.expressiveDefaultSpatial,
        _displayed,
        target,
        0,
      ),
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return LinearProgressIndicator(
      value: _displayed,
      minHeight: widget.minHeight,
      backgroundColor: widget.backgroundColor,
      valueColor: widget.color == null ? null : AlwaysStoppedAnimation<Color>(widget.color!),
    );
  }
}
