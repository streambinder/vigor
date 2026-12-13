import 'dart:async';

import 'package:flutter/physics.dart';
import 'package:material_ui/material_ui.dart';
import '../../design/tokens.dart';
import '../../utils/platform_helper.dart';

/// Platform-adaptive loading indicator.
///
/// On Material surfaces the indeterminate form is the Material 3 loading
/// indicator: a filled shape that morphs through seven shapes and rotates
/// one full turn every 4666 ms. Each morph takes 650 ms on the loading
/// spring (damping ratio 0.6, stiffness 200). With reduced motion the
/// indicator holds the first shape and does not rotate or morph. The
/// determinate form morphs from a circle to a soft burst as the value
/// goes from 0 to 1. The iOS branch is unchanged.
class AdaptiveLoadingIndicator extends StatelessWidget {
  final double? value;
  final Color? color;

  const AdaptiveLoadingIndicator({
    super.key,
    this.value,
    this.color,
  });

  @override
  Widget build(BuildContext context) {
    final indicatorColor = color ?? VigorColors.indigoAdaptive(context);

    if (PlatformHelper.useLiquidGlass) {
      return SizedBox(
        width: 24,
        height: 24,
        child: CircularProgressIndicator(
          value: value,
          strokeWidth: 2.5,
          color: indicatorColor,
        ),
      );
    }

    if (value != null) {
      return _DeterminateLoadingShape(
        value: value!.clamp(0.0, 1.0),
        color: indicatorColor,
      );
    }

    if (MediaQuery.disableAnimationsOf(context)) {
      return _LoadingShape(
        shape: MaterialShapeBorder(shape: _LoadingShapes.first),
        color: indicatorColor,
      );
    }

    return _IndeterminateLoadingShape(color: indicatorColor);
  }
}

/// The seven shapes of the Material 3 loading indicator, in morph order.
abstract final class _LoadingShapes {
  static final List<RoundedPolygon> sequence = [
    MaterialShapes.softBurst,
    MaterialShapes.cookie9Sided,
    MaterialShapes.pentagon,
    MaterialShapes.pill,
    MaterialShapes.sunny,
    MaterialShapes.cookie4Sided,
    MaterialShapes.oval,
  ];

  static RoundedPolygon get first => sequence.first;
}

/// One morph of the loading spring: damping ratio 0.6, stiffness 200.
/// There is no [Springs] token for this, so the spec values are spelled
/// out: damping is 2 * 0.6 * sqrt(200) for a unit mass.
const _loadingSpring = SpringDescription(
  mass: 1.0,
  stiffness: 200.0,
  damping: 16.97056274847714,
);

/// A filled shape of a fixed size, the Material loading indicator's body.
class _LoadingShape extends StatelessWidget {
  const _LoadingShape({required this.shape, required this.color});

  final ShapeBorder shape;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 36,
      height: 36,
      child: DecoratedBox(
        decoration: ShapeDecoration(shape: shape, color: color),
      ),
    );
  }
}

class _DeterminateLoadingShape extends StatelessWidget {
  const _DeterminateLoadingShape({required this.value, required this.color});

  final double value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final shape = ShapeBorder.lerp(
      MaterialShapeBorder(shape: MaterialShapes.circle),
      MaterialShapeBorder(shape: MaterialShapes.softBurst),
      value,
    )!;
    return _LoadingShape(shape: shape, color: color);
  }
}

class _IndeterminateLoadingShape extends StatefulWidget {
  const _IndeterminateLoadingShape({required this.color});

  final Color color;

  @override
  State<_IndeterminateLoadingShape> createState() => _IndeterminateLoadingShapeState();
}

class _IndeterminateLoadingShapeState extends State<_IndeterminateLoadingShape>
    with TickerProviderStateMixin {
  static const _morphDuration = Duration(milliseconds: 650);
  static const _turnDuration = Duration(milliseconds: 4666);

  late final AnimationController _rotationController;
  late final AnimationController _morphController;
  Timer? _morphTimer;
  int _morphIndex = 0;

  @override
  void initState() {
    super.initState();
    _rotationController = AnimationController(vsync: this, duration: _turnDuration)..repeat();
    _morphController = AnimationController(vsync: this);
    _morphTimer = Timer.periodic(_morphDuration, (_) {
      setState(() => _morphIndex = (_morphIndex + 1) % _LoadingShapes.sequence.length);
      _morphController.animateWith(SpringSimulation(_loadingSpring, 0, 1, 0));
    });
  }

  @override
  void dispose() {
    _morphTimer?.cancel();
    _morphController.dispose();
    _rotationController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: Listenable.merge([_rotationController, _morphController]),
      builder: (context, _) {
        final from = _LoadingShapes.sequence[_morphIndex];
        final to = _LoadingShapes.sequence[(_morphIndex + 1) % _LoadingShapes.sequence.length];
        final shape = ShapeBorder.lerp(
          MaterialShapeBorder(shape: from),
          MaterialShapeBorder(shape: to),
          _morphController.value.clamp(0.0, 1.0),
        )!;
        return RotationTransition(
          turns: _rotationController,
          child: _LoadingShape(shape: shape, color: widget.color),
        );
      },
    );
  }
}

/// Platform-adaptive centered loading screen
class AdaptiveLoadingScreen extends StatelessWidget {
  final String? message;

  const AdaptiveLoadingScreen({super.key, this.message});

  @override
  Widget build(BuildContext context) {
    final textColor = VigorColors.textPrimary(context);

    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const AdaptiveLoadingIndicator(),
          if (message != null) ...[
            const SizedBox(height: VigorSpacing.md),
            Text(
              message!,
              style: VigorTypography.body.copyWith(color: textColor),
            ),
          ],
        ],
      ),
    );
  }
}
