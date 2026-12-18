# Cycle 023 — plan

Status: RATIFIED 18/12/2026, Q-008 amended (blocking from day
one). Implemented; converge numbers are in the spec.

## Decisions proposed in this plan

- The deterministic gate is completed, not rebuilt: validation,
  duration policy, loud cleanup and the service retry already run
  on every generation. The cycle adds the missing post-checks and
  the judge.
- The judge covers only what code cannot express: conflict
  mitigation, explicit-element adherence, copy truth, session
  coherence (Q-002). Deterministic criteria stay deterministic.
- Judge route is Jev first (Q-001): one `Decide` call per round,
  criteria as noul questions on one grounded state. The κ
  validation decides whether verdict-only is enough; an
  evidence-citing LLM judge is the fallback, not the start.
- Loop-back reuses the service retry with structured findings
  naming the responsible step (Q-003). Node-level resume is a
  later refinement if latency at cap demands it.
- Blocking from day one (Q-008 as amended): no signal-only phase.
  κ validation still runs and calibrates thresholds.
- Pins and reservations are never undone silently: judge-vs-pin
  records the residual, the pin wins.

## Phases

### Phase 0 — Anchor (before)

Record the before numbers in the spec: post-022 grid (mean 84.46
with the V2 artifact, 85.53 without, 85.34 on the shared 380),
rejects 0/400, probe cells S1–S5/P1–P3 outcomes, generation
latency ~14.3 s serial LLM. No code changes.

### Phase 1 — Measurement repair (R1)

Scorer: composition cells scored truthfully. Fix the
non-regression anchor on the true number. Re-run the conflict
subset; corrected before-numbers replace the artifact in the spec.

### Phase 2 — Deterministic gate completion (R2, R8)

Post-checks after `prepareGeneratedTraining`: equipment
feasibility, hard-constraint violations, coverage metric recorded.
Gate results recorded in the trajectory. Unit tests per check. No
judge yet, no behaviour change beyond recording and the existing
retry path.

### Phase 3 — Judge step, blocking (R3, R4, R5, R7, R8)

Judge call behind the gate, criteria per Q-002, thresholds per
Q-006, failure behaviour per Q-005. Blocking from the first deploy
(Q-008 as amended by Davide 18/12/2026): failed criteria become
structured findings in the retry feedback, cap per Q-004,
best-attempt fallback with residual recorded; pins and reservations
never undone silently. Verdicts, findings and rounds recorded per
generation. Probe cells S/P and the conflict subset run through the
judge end-to-end before the grid.

### Phase 4 — κ validation (R6)

Labelling file generated from runs (grid, conflict, S/P and edge
cells, failure-rich oversampled). Davide labels per Q-007. Judge
prompt and thresholds iterated on the dev set; κ measured once on
the held-out test set. Record model pin, prompt hash, κ per
criterion and overall. Blocking does not wait for κ (Q-008 as
amended); κ < 0.80 reopens the paid-judge fallback question
(Q-001), and thresholds are recalibrated from the dev set.

### Phase 5 — Loop-back verification (R4, R7)

Probe cells re-run end-to-end with the blocking judge live: S2/S4/P1
intercepted and mitigated or recorded, S1/S5/P3 untouched, false
positives on clean generations measured on the grid.

### Phase 6 — Verification and converge

Full grid against the R1 anchor, Q-006 floors, conflict cases
C1–C10 and V1–V4, 23-scenario suite, coverage gates, latency and
cost measured at cap. Converge section in the spec with final
numbers and deviations. Squash to one signed commit, branch CI
green on the exact head, then open the PR. Merge is Davide's.

## Risks

- Jev verdict-only may not reach κ ≥ 0.80 on mitigation or copy
  truth: the fallback is a paid evidence-citing judge, which needs
  its own justification against the Jev cost bar.
- Labelling effort is Davide's time: 240 binary judgements for the
  60-workout start. The protocol must stay a file, not a project.
- Loop-back latency: worst case at cap is ~3 generations. Measured
  in phase 6, cap revisited if over budget (Q-010).
- Judge false positives on clean generations would tax every
  request with retries: with blocking from day one (Q-008 as
  amended), the grid non-regression and the probe cells measure
  the false-positive rate before the PR, not in production.
