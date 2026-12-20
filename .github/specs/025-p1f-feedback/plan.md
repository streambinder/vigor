# Cycle 025 — plan

Status: RATIFIED 2026-12-20. The repository owner ratified
Q-001 to Q-012 as proposed, with no amendments.

## Decisions proposed in this plan

- Build the narrow version: challenge per trained primary muscle
  at completion, still-sore per muscle at generation start,
  joint-pain exception flag. No pump, no workload score, no
  soreness score at completion, no readiness questionnaire.
- Every signal acts through a deterministic channel. A signal
  that enters only Jev state or prompt text repeats the measured
  readiness failure and is not built.
- Effects reallocate inside the fixed time budget. Feedback never
  adds sets, never breaks duration, coverage threshold, MAV cap
  or hard floors.
- The explicit user request outranks feedback softly. Conflicts
  surface in copy and in the recorded reason, never silent.
- Recap lines render from deterministic decision reasons, shared
  by copy and judge. No free-text weekly recap.
- The no-feedback path stays behaviourally identical to today.
  Defaults are neutral; skips cost one tap; modal minimum stays
  2 touches.

## Phases

### Phase 0 — Anchor and probe evidence

Record before numbers in the spec: post-024 grid mean 85.89
(excl. 3 provider timeouts), 0 quality rejects, first-round judge
blocks 72/400, copy-truth first 56. Record probe outcomes: history
alone moves nothing, soreness text reallocates unproven, challenge
text is dead, low readiness does not modulate. No code changes.

### Phase 1 — Signal capture and persistence

Add challenge map and joint-pain flag to `TrainingFeedback`
(jsonb, AutoMigrate column, conditional upsert, backend validation
of keys and values — the existing activity-feedback map is
unvalidated; the new fields are not). Add still-sore to the
generation request, stored timestamped with the training it
informed. Regenerate the Dart model by codegen. App: challenge
section in the completion modal (trained primary muscles only,
neutral default), joint-pain conditional tap, still-sore chips at
generation start inside the freshness window, one-tap skip.
Unit and widget tests, including gesture counts.

### Phase 2 — Deterministic effects in the DAG

Still-sore rest in targeting and reservation, soft threshold
counts rested, explicit-element override with surfaced conflict.
Challenge emphasis in reservation priority inside budget, strength
per ratified Q-007. Precedence per R5, no double-apply with
exercise deload. Decision reasons recorded for every applied
effect; copy and judge receive the same record. Unit tests per
rule, including precedence collisions.

### Phase 3 — Readiness grounding (per Q-008)

Either deterministic post-load scaling from ANALYZE_RECOVERY
modifiers, deload-style, with reason line; or the copy bar that
forbids claiming unapplied modulation. Whichever the owner
ratifies, targeted low-readiness cells prove copy and programme
agree, judge copy-truth clean.

### Phase 4 — Targeted validation

Synthetic-history cells in the probe shape: sore rest 5/5 with
reason, explicit override surfaced 5/5, challenge emphasis vs
no-feedback arm, joint-pain per ratified scope, silent wins 0,
hallucinations 0. Local runs via Limen only; Jev on OpenRouter
only, as it exists only there.

### Phase 5 — Grid non-regression and converge

Grid 400 vs the post-024 anchor, floors held, judge blocks and
copy-truth without unexplained regression. Coverage at or above
90% per package. Converge: record deviations in the spec, one
signed commit, branch CI green on the exact head before the pull
request opens. Merge and deploy are the owner's.

## Risks

- Soreness tracks exercise novelty under rotation. The rest
  effect lasts one session and expires; it is never a lock.
- Challenge judgement is noisy for beginners. Neutral default,
  deviation-only storage, emphasis as a nudge, never a ramp.
- Secondary-muscle overlap confounds attribution. Ask primary
  muscles only, store per group.
- Feedback is health-adjacent user data. It stays in the per-user
  feedback row, enters prompts only as the named effect, and
  never reaches public surfaces.
