# Proceed with Jev Readiness Despite the Failed Calibration Gate

## Status

Decided by the repository owner (Davide, 2026-12-12).
The specification itself stays Draft until he ratifies
it in review (cycle 010, T006).

## Context and Problem Statement

Cycle 010 moves the readiness score from the reasoning
LLM to the decision model (Jev), with the summary as a
template in code. The calibration gate (plan phase 1)
required mean absolute difference ≤ 8 points and level
agreement ≥ 13/14 as a fraction against the LLM arm on
24 synthetic scenarios. No candidate passed: best was
the 5-level rubric with the compress mapping, mean 9.9,
agreement 17/24. The disagreement is structural: Jev
punishes sleep under 6 h with mid HRV and a single bad
HRV signal much harder than the LLM does, while it is
more generous on sleep-only-mid, recent hard load, and
RHR-only high. No monotonic mapping of one Jev score
reconciles the two arms.

## Considered Options

1. Stop: no implementation, no implementation pull
   request, as the gate prescribes.
2. Lower the bar and ship the best gate candidate
   (C1 compress, mean 9.9, agreement 17/24) unchanged.
3. Tune the Jev prompt to compensate for Jev's
   severity, then ship the best tuned combination with
   the residual deviation declared.
4. Redesign the Jev question (sub-scores per signal
   combined in code) before any implementation.

## Decision Outcome

Chosen option: option 3.

Davide ordered proceeding despite the failed gate, with
the Jev prompt adjusted to compensate for Jev's
severity. The post-gate tuning (`benchmark.md`, 144
calls, 0 failures) picks V3 on the 5-level rubric with
the lift mapping: mean absolute difference 6.9 points,
level agreement 19/24. The V3 instructions soften the
single-signal rule (one bad signal alone never pushes
the rating below the middle of the scale) and the
sleep-under-6 rule (under 6 h alone is a moderate
reduction; strong fatigue only when combined with
another negative signal). The lift mapping is piecewise
through (0, 0), (0.25, 32), (0.5, 56), (0.75, 79),
(1, 94), on the raw score divided by 4.

Justification: the gate bar was a proposal, not a law,
and the owner sets the bar. The tuning shows the gap
is mostly prompt wording, not judgment: the softened
rules fix the harsh side (scenarios 12, 16, and 22 now
agree) and the mean falls below the original bar of 8.
Option 4 stays open as later work if the residual
deviation proves wrong in production; option 1 would
discard a change whose remaining disagreement is
bounded and one-sided.

## Consequences

- Positive: the readiness probe leaves the single
  Limen session, runs about 4x faster, and gains a
  distribution and a confidence behind the score.
- Positive: the mean gap to the LLM arm (6.9 points)
  is below the original gate bar.
- Negative: agreement 19/24 stays below the original
  bar (≥ 23/24). The 5 residual flips are all yellow
  → green: users see a green hint where the LLM would
  show yellow, on single-signal-mid states (06, 09,
  10, 18, 21). The worst single gap is scenario 21
  (sleep-only-poor): Jev 73 vs LLM 48.
- Negative: no flip goes the other way on this set,
  so the error is one-sided and visible, not hidden.
- Neutral: the threshold the gate proposed is
  superseded by this decision. A-001 (5-level rubric,
  V3 instructions) and A-002 (proceed despite the
  gate) are decided in the spec.
