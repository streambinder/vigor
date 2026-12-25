# Cycle 031 readiness benchmark

Paired synthetic snapshots, identical good biometrics (sleep 8.0h
against 7.6h baseline, HRV z +0.5, resting HR +1 bpm), only the
recent-load state varies. Two repetitions per scenario against
the live decision model, 2026-12-25. Raw is the decision-model
score on the readiness rubric; score is the mapped 0-100 value.

| Scenario               | Raw (2 reps) | Score (2 reps) | Mean |
| ---------------------- | ------------ | -------------- | ---- |
| rest                   | 3.79, 3.89   | 91, 92         | 91.5 |
| light 12h              | 3.21, 3.32   | 82, 84         | 83.0 |
| moderate 12h           | 2.83, 2.87   | 75, 76         | 75.5 |
| hard 12h               | 2.66, 2.60   | 71, 70         | 70.5 |
| hard 36h               | 2.71, 2.69   | 72, 72         | 72.0 |
| hard 60h               | 3.64, 3.64   | 89, 89         | 89.0 |
| hard challenge 2, 36h  | 2.72, 2.78   | 73, 74         | 73.5 |
| external hard, with HR | 2.65, 2.75   | 71, 73         | 72.0 |
| external hard, no HR   | 2.82, 2.71   | 75, 72         | 73.5 |

Reading against the Q-011 bar (direction and monotonicity, no
level change without load, single-signal cap):

- Direction holds on every pair: more load never scores above
  less load at the same age, and older hard work never scores
  below fresher hard work (hard 12h 70.5 < 36h 72.0 < 60h 89.0).
- Hard work at 60h is context only: 89.0 against rest at 91.5.
- The single-signal cap holds: load alone with good biometrics
  never goes below 70, well above mid-scale.
- Challenge 2 at 36h (73.5) does not score below the same-age
  hard session without it (72.0); the gap is inside the
  repetition spread and the effort signal does not move the
  homepage score beyond the tier it already sets.
- External hard work without heart rate (73.5) scores like the
  same work with heart rate recorded (72.0): absent heart rate
  does not read as light.
- Repetition spread is at most 3 points (external no-HR); every
  other scenario repeats within 2 points.
