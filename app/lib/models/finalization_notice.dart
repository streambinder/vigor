/// Why a finished generation attempt went back: the finalization
/// step (deterministic gate or adversarial judge) rejected it and
/// the generation restarts from [restartStep] instead of from the
/// beginning. The modal renders the reason in the user's language
/// from [criterion]; [severity] and [responsibleStep] name the
/// finding that blocked, [attempt] the attempt that failed and
/// [nextAttempt] the one about to run.
class FinalizationNotice {
  final String criterion;
  final String severity;
  final String responsibleStep;
  final String restartStep;
  final int attempt;
  final int nextAttempt;

  const FinalizationNotice({
    required this.criterion,
    required this.severity,
    required this.responsibleStep,
    required this.restartStep,
    required this.attempt,
    required this.nextAttempt,
  });

  static FinalizationNotice? fromJson(Object? json) {
    if (json is! Map<String, dynamic>) return null;
    final criterion = json['criterion'] as String?;
    final restartStep = json['restart_step'] as String?;
    if (criterion == null || restartStep == null) return null;
    return FinalizationNotice(
      criterion: criterion,
      severity: json['severity'] as String? ?? '',
      responsibleStep: json['responsible_step'] as String? ?? '',
      restartStep: restartStep,
      attempt: (json['attempt'] as num?)?.toInt() ?? 0,
      nextAttempt: (json['next_attempt'] as num?)?.toInt() ?? 0,
    );
  }
}
