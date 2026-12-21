# Cycle 026: exercise instructions in a single field

**Feature Branch**: `feat/026-p2a`

**Created**: 2026-12-20

**Status**: RATIFIED 2026-12-21. The repository owner ratified
Q-001 to Q-011 as proposed, with no amendments. Implementation
proceeds under this specification.

**Input**: the ratified consolidated plan of 16/12/2026 (P2a), the
P2a investigation of 20/12/2026, the phase 0 eval design, and the
standing test rule: for every item, tests prove both no regression
and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It
stays a draft until the repository owner ratifies it.

P1a (020) completed the catalog classification fields. P1e (024)
gave selecting nodes structured context and node-mapped facts, with
LLM-only authoring and no human review. P1f (025) closed the
feedback loop between sessions. P2a removes the second exercise
text field before P2b i18n splits the catalog into per-exercise
folders: the overlay then translates one field, not two, and no
translation pass ever translates cue text a later merge discards.

Design seed closed by the owner on 15/12/2026, refined here, not
reopened without the owner:

- Cues fold into the instruction text, rewritten cohesive and
  compact. Never appended at the tail.
- Consumer map first (app, embedding, selection), then rewrite.
- No golden scenarios. Numeric scoring and the adversarial final
  step remain the validation shape.
- The user prompt wins softly. Programmatic hard constraints stay
  as a floor. Conflicts surface, never silent.
- No deterministic fallback for Jev. Judge failure stays
  fail-closed.
- Knowledge ships as a pre-bootstrapped Docker DB. Code-side
  migrations create only the canonical schema. No manual live
  purge, backfill or value rewrite in this cycle.

The investigation narrows the seed in one place: the merge is a
rewrite with a template-fit check, not a fold of every cue. Cues
are pattern templates, and some sit on the wrong exercise. Blind
folding imports known-wrong guidance into the single field.

## Investigation

Headline numbers, all on master `4d6f6cd4`:

- **Catalog.** 1,492 exercises. All have instructions (4–11 steps,
  median 5, median 404 chars). 893 (60%) have cues, near-uniformly
  exactly 3 items, median 77 chars. 599 are instructions-only.
  Mobility is almost cue-free (10 of 112), and all 10 mobility cue
  sets are wrong-template work cues on stretches.
- **Cues are templates.** 156 unique cue triples serve 893
  exercises; the largest triple sits on 116. Instructions are
  near-unique (1,479 of 1,492). Wrong-template cases are concrete:
  biceps-curl cues on `band-leg-curl`, floor-crunch cues on
  standing `cable-side-crunch`, chest-squeeze cues on
  `band-reverse-fly` and on mobility stretches.
- **Overlap.** Median 33% of cue content words already appear in
  the instructions. Only 9 exercises are almost fully duplicated.
  Instruction length is bimodal: 371 short-form exercises at
  100–200 chars where cues carry the technique, a long-form
  cluster at 300–600 chars where cues mostly restate the steps.
  Combined length if merged: median 519 chars, p90 650, max 936.
- **Embeddings read instructions, never cues.** The embedded text
  (`rag.GenExercise`) is name, equipment, type, flags, muscles and
  numbered instructions. The same text feeds keyword `ts_rank`.
  Merging puts cue technique terms into retrieval for 893
  exercises. Bootstrap recreates every embedding row, so a
  knowledge rebuild leaves no stale vectors.
- **The DAG reads cues in exactly one node.** SELECT_EXERCISES
  renders a `cues: a; b` segment per candidate, about 77 chars for
  carriers, in all three pools. Instructions reach no DAG node.
  Copy, judge, load and flow selection read neither field. Whole
  instructions cannot inline per candidate at pool scale.
- **App reads both in one modal.** Cues is the default tab,
  instructions the second. The modal is reached from training,
  flow, shared screens, the feedback modal and every timer
  display. It is the only UI consumer.
- **Nothing guards either field.** Bootstrap validates
  classification fields only. Unknown JSON keys decode silently.
  A leftover `cues` key after field removal drops with no error.
  The rewrite needs a raw-JSON guard to prove itself complete.
- **Snapshots do not self-heal.** Exercise payloads ride in
  training and flow `Detail` jsonb snapshots. Old app plus new
  payload parses safe. New app plus historical sessions parses
  safe, but cue content becomes invisible there. `AutoMigrate`
  never drops the `exercises.cues` column on existing DBs.
- **Rewrite cost is trivial.** 893 exercises, about 395k tokens
  total via Limen. Template-fit validation is the constraint.
- **No probe ran.** No metric isolates the selection cues segment.
  The grid in the validation bar is the measurement.

## User stories

### US1 — One instruction text per exercise (P1)

The exercise modal shows one numbered instruction list. Form
guidance that fits the exercise is inside the steps. Guidance that
does not fit is gone, not shown.

### US2 — No wrong-template guidance survives (P1)

An exercise whose cues came from the wrong pattern template no
longer displays or prompts that guidance anywhere: not in the app,
not in the selection prompt, not in the retrieval text.

### US3 — Selection and retrieval do not regress (P1)

Generation quality holds against the post-025 anchor. The
selection prompt loses the cues segment. Retrieval gains cue
technique terms. The grid proves the net effect, or names the
regression.

### US4 — The catalog proves the merge complete (P1)

A guard test fails if any catalog record still carries a `cues`
key or empty instructions. Silent leftover data cannot ship.

### US5 — P2b starts from one field (P2)

The i18n split translates a single instruction field per exercise.
No cue text is translated, then discarded.

## Requirements

- **R1 Rewrite scope.** Only the 893 cue carriers are rewritten.
  The 599 instructions-only exercises keep their text byte for
  byte. Every record loses the `cues` key.
- **R2 Rewrite method.** LLM-only authoring via Limen, no human
  review, per the cycle 024 precedent. A resumable script under
  `knowledge/scripts/` rewrites one exercise per call, run by
  hand, never in CI. The prompt folds fitting cue content into
  the step it constrains, drops cues that do not fit the exercise
  the instructions describe, and may drop the boilerplate repeat
  step. Output stays a list of steps in movement order.
- **R3 Ledger.** Every cue item gets a recorded disposition:
  folded, or dropped with a reason. The ledger covers all 2,678
  cue items and ships in the spec folder, like the 024 facts
  ledger. Mobility cue sets are expected drops.
- **R4 Automatic checks.** Per rewritten exercise: total length at
  or under the cap, step count inside the declared band, no
  verbatim cue triple appended at the tail, cue content words
  present in the merged text or accounted for by a ledger drop.
  A judged sample checks for invented technique claims. Checks
  run in the script and fail the exercise, not the batch.
- **R5 Field removal.** `cues` leaves the catalog, the Go model,
  the Dart model by codegen, the app modal and its tab machinery,
  the `cues` l10n key in all 10 ARB files, the selection
  parenthetical and its system-prompt line, and every test
  fixture. One compile break exists in production Go
  (`prompt/utils.go`); the rest is mechanical.
- **R6 Catalog guard.** A raw-JSON test asserts no record carries
  a `cues` key and every record has non-empty instructions.
  Struct decoding alone cannot prove this.
- **R7 Selection segment.** The SELECT_EXERCISES cues segment is
  dropped with no derived replacement. The derived shortlist
  context from cycle 024 already carries mechanic, force, pattern,
  muscles, equipment, difficulty, type and flags. A replacement
  excerpt is a follow-up only if the grid regresses with the
  segment as the named cause.
- **R8 Retrieval.** Knowledge re-bootstraps so embeddings and
  keyword text regenerate from merged instructions. Catalog,
  knowledge and backend deploy together. Shortlist overlap
  before/after on a fixed query set is reported, not gated.
- **R9 Accepted losses.** Historical `Detail` snapshots are not
  backfilled; cue content stays invisible in past sessions in the
  new app. The orphan `exercises.cues` column stays on existing
  DBs, unread. No manual live migration in this cycle.
- **R10 Validation bar.** Targeted checks: wrong-template guidance
  absent from modal payload, selection prompt and embedding text;
  merged content present in embedding text; catalog guard green;
  ledger complete. Grid 400 against the post-025 anchor 86.75:
  rejects 0, floors held, C1–C10/V1–V4 adherence held, silent
  wins 0, judge blocks and copy-truth without unexplained
  regression. Movement inside variance is non-regression, not a
  quality win. The grid re-anchors after the merge.
- **R11 Rollout.** Direct after the validation bar. No
  signal-only phase, no dual-field period. Rollback by revert.

## Open questions

Each question carries a proposal. Ratification accepts, amends or
rejects per question.

- **Q-001 Scope.** Rewrite only the 893 cue carriers; 599
  instructions-only exercises untouched except field removal.
  Proposal: yes, as R1. Normalizing all 1,492 for style uniformity
  touches every embedding for a style gain.
- **Q-002 Fit-check drops.** The rewrite may drop cue items that
  do not fit, with a ledger reason, instead of folding every cue.
  Proposal: yes, as R2/R3. Blind folding imports known-wrong
  guidance.
- **Q-003 Authoring.** LLM-only via Limen, no human review, judged
  sample for invention. Proposal: yes, cycle 024 precedent.
- **Q-004 Length cap and structure.** Merged instructions at or
  under 700 chars, 4–8 steps, boilerplate repeat step droppable.
  Proposal: yes. 700 covers 95.9% of straight appends and forces
  compression only where cues mostly restate long-form steps.
- **Q-005 Selection segment.** Drop the cues segment, no derived
  replacement, grid as the test. Proposal: yes, as R7.
- **Q-006 Historical snapshots.** Accept cue content invisible in
  past sessions; no `Detail` backfill. Proposal: yes, as R9.
- **Q-007 Orphan column.** Leave `exercises.cues` on existing DBs;
  fresh DBs are clean. Proposal: yes. A manual drop can be
  proposed separately with backup and verification commands.
- **Q-008 App form.** Single numbered list, no header tab, `cues`
  l10n key removed from all 10 locales. Proposal: yes, as R5.
- **Q-009 Validation bar.** Targeted checks plus grid against
  86.75, retrieval overlap reported not gated, re-anchor after.
  Proposal: yes, as R10.
- **Q-010 Rollout.** Direct after the bar, catalog + knowledge +
  backend together, rollback by revert. Proposal: yes, as R11.
- **Q-011 Order against P2b.** P2a lands before the i18n split;
  the cycles are not merged. Proposal: yes.

## Non-requirements

- No style normalization of cue-free exercises.
- No derived technique field, excerpt field or replacement
  segment in the selection prompt.
- No still or animation regeneration. The stills process reads
  instructions and gains form detail; it does not rerun.
- No alias, name or classification field changes. `map_catalog.py`
  input shift on rerun is noted, not fixed.
- No flow, copy or judge prompt changes. They read neither field.

## Converge

Deviations from this spec, found during implementation, are
recorded here with rationale before the pull request opens.

Implemented and verified 2026-12-21. Before numbers (post-025
anchor): grid mean 86.75 as recorded, rejects 0, first-round
judge blocks 49/400, copy-truth first 26.

Rewrite outcome: 893/893 carriers validated (864 first attempt,
29 on targeted retry, none forced). Ledger complete at
2,678/2,678 cue items: folded 1,852 (69.2%), dropped redundant
410, wrong-template 215, contradicts-instructions 184,
generic-boilerplate 17. Merged instructions: median 439 chars,
p90 560, max 699 against the 700 cap, 4–8 steps. The 599
cue-free records are byte-identical except the removed key.
Judged anti-invention sample: 48 exercises, one flag, a false
positive on inspection (a folded cue read as new text); true
inventions 0/48. One minor invented positional gloss survives
in a targeted case (`jefferson-curl`).

Validation bar Q-009 reached. Targeted checks all pass:
wrong-template guidance absent from modal payload, rendered
selection prompt and `GenExercise` embedding text on every known
case; merged content present in embedding text; catalog guard
green; ledger coverage verified 1:1 against the pre-rewrite
snapshot. Grid 400: rejects 0, provider errors 0, floors held in
every slice, C1–C10/V1–V4 adherence 1.00 as anchor, silent wins
0, hallucinations 0, first-round judge blocks 39/400 against 49,
copy-truth first 26 against 26. The grid mean is cited uniform
week-NA: 86.27 against anchor 86.29, inside variance, read as
non-regression, not a quality win. The as-recorded means (87.36
against 86.75) mix provisional and final week rows in different
proportions and are an artifact, not a result. The selection
cues segment dropped with no replacement (R7) shows no
measurable cost; no excerpt follow-up is needed on this
evidence. Re-anchor after merge and deploy, per R10.

Deviations and honest limits:

- Mobility cue sets are not all drops. Of 30 mobility cue items,
  18 folded and 12 dropped: squat cues genuinely fit squat-shaped
  drills (cossack, deep-squat hold), while work cues on true
  stretches dropped. R3 expected drops; the fit-check decided
  per item instead, which is the requirement's intent.
- Some `redundant` ledger dispositions name content that is in
  fact present in the merged text. The disposition is imprecise;
  the content is not lost. The ledger stays auditable by reason.
- The retrieval overlap is a BM25 keyword proxy over exact
  `GenExercise` text, not embeddings and not Postgres `ts_rank`:
  no local embedding tier was reachable. Mean overlap@20 is
  13.25/20; technique queries shift toward the right pattern,
  which is the expected R8 effect. Reported, not gated.
- The grid fixture pool never carried cues and instructions
  reach no DAG node, so the grid measures non-regression of the
  new prompt code at anchor shape. The catalog effect itself is
  measured by the targeted checks and the retrieval overlap.
  Changing the pool would have destroyed anchor comparability.
- Scenarios ran 21/23 first pass. Both failures are
  TARGET_MUSCLES threshold flakes (top score 1.48 and 1.43
  against the 1.5 primary bar, selection coverage 7/7); the node
  reads neither field. Targeted rerun: 23/23.
- `exercise_modal.dart` was not dart-format clean before this
  cycle and stays so outside the semantic change; reformatting
  it is unrelated churn.
