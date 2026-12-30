# Cycle 064: progression that compounds

**Feature Branch**: `feat/064-progression-compounds`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, defaults as
implemented. Bodyweight progression reads challenge only and
applies to unrated work only. Continuity is prompt and pinned
fact. The favorite recent exemption is included. The novel
prior is unchanged. The selection fact cap rises from 4 to 5.

**Input**: the oracle-v2 one-month lifecycle pilot (seed 42)
shows demand roughly flat in the second half. The headline
fall is mostly sample composition. Two real defects remain.
Rotation serves many unique exercises, so the per-exercise
anchor progression of cycle 053 has little surface. A novel
exercise prices from a similar anchor, not from the class
anchor, and the served median sits far below that anchor.
Bodyweight work does not progress at all: repeated sessions
reset or hold the same repetition dose far below capability.
Favorite retention is low, and the favorites are exactly the
non-progressing exercises.

## Investigation outcome (hypothesis-first)

1. **The bodyweight anchor is never recorded.**
   `collectExerciseSignals` marks an exercise performed only
   when the performed weight is positive. A bodyweight dose
   carries repetitions and no weight, so its anchor stays
   unperformed with zero repetitions. No later rule can
   progress a dose the history extraction dropped.
2. **Load targets require a load.** `extractLoadTargets`
   skips every exercise that is not loadable, and every
   anchored branch requires a positive last weight. The
   challenge-only channel of cycle 053 therefore has no
   repetition path: a fresh challenge 0 moves weighted work
   and leaves bodyweight work to invention, which resets.
3. **Selection prefers novelty over re-exposure.** The
   selection prompt prefers non-recent exercises for variety.
   The retrieval pool excludes every exercise performed in
   the recent window, favorites included. Progression needs
   the opposite surface: the same exercise again, at a dose
   anchored to the executed dose. The knowledge fact on
   exercise variation already warns against high-frequency
   random rotation, but it is not pinned at selection and
   the prompt rule contradicts it.
4. **The favorite exclusion is the same mechanism.**
   Favorites leave the pool through the same recent-window
   exclusion as every other exercise. Exempting favorites
   from that one exclusion is small and is the continuity
   mechanism itself, so this cycle includes it. The type
   exclusion in retrieval stays: a favorite of another type
   still leaves a typed pool.
5. **The lifecycle evidence cannot prove adaptation.**
   `sessions.jsonl` persists the served training and oracle
   metrics, but not the latent adaptation, soreness, the
   still-sore declaration sent live, or the per-muscle
   challenge values, acceptable values included. A demand
   plateau cannot be attributed from the evidence alone.

## Design

The smallest form extends the cycle 053 semantics to the
no-load channel and gives selection the re-exposure surface.
Steps, increments, and ceilings stay knowledge data. The code
applies generic rules over canonical IDs. No exercise, muscle,
or language is special-cased. No deterministic filter replaces
selection judgment.

- **Bodyweight anchor.** A performed dose with repetitions
  records the anchor, weight or not. The performed flag then
  means an executed dose exists, in either channel.
- **Bodyweight progression from challenge.** An unrated,
  non-loadable, repetition-mode work exercise with a performed
  anchor receives an exact repetition target, weight zero:
  fresh primary-muscle challenge 0 adds the declared easy
  repetition increment, capped at the declared rep-range
  ceiling; challenge 2 holds the executed repetitions and
  wins over challenge 0, as in cycle 053. No fresh signal and
  every rated exercise keep the current behavior: no target.
  The load prompt states the repetition target as exact, with
  weight zero. At the ceiling the target holds the ceiling
  repetitions and its kind records the ceiling.
- **Ceiling variant line.** When an unrated bodyweight anchor
  already sits at the declared ceiling and its primary muscle
  is barely challenged, the selection and load notes name the
  exercise and its executed repetitions: prefer a harder
  same-pattern variant from the pool over repeating it, and
  anchor the variant dose to the previous executed dose. The
  line informs judgment; no rule swaps the exercise.
- **Selection continuity.** The exercise-variation fact is
  pinned at selection and states the re-exposure rule:
  progression compounds on re-exposure, so when a muscle was
  barely challenged, an exercise with an executed anchor
  (recent or favorite) beats a novel equivalent. The selection
  prompt rule says the same and scopes the variety preference
  to muscles without that signal. Prompt and fact form only.
  The selection fact cap rises by one slot: the pinned core
  grows by this fact and the semantic slot stays, as the
  knowledge validation requires.
- **Favorite recent exemption.** Favorite exercises leave the
  recent-window retrieval exclusion. They stay in the recent
  list the generation reads, so annotations and compensation
  keep their facts. Type, equipment, proficiency, and every
  other retrieval rule apply unchanged.
- **Lifecycle evidence.** Each session record persists the
  end-of-day latent capacity and load anchors (adaptation),
  per-muscle soreness, the still-sore muscles declared live
  at generation, and the per-muscle challenge values of the
  execution, acceptable values included. The harness still
  consumes the backend as-is; the oracle still measures
  outputs. Evidence only, no behavior change.

Boundaries stay as they are. The plan path carries no
challenge context and gains no bodyweight target. Explicit
programs stay literal. Duration-kind methodologies declare no
rep range and gain no repetition target. The novel prior keeps
the cycle 053 rule; a more aggressive prior is an open
question, not a default.

Knowledge changes: one fact amended and pinned in
`knowledge/features/facts.json`. A knowledge change re-embeds
on master only after merge; branch CI never re-embeds, and no
local embedding bootstrap runs in this cycle.

## Defaults ratified on 2026-12-30

1. Bodyweight progression reads challenge only, unrated only,
   on the declared easy increment, capped at the declared
   rep-range ceiling. Challenge 2 holds. No signal, no target.
2. Continuity is prompt and pinned fact, never a filter.
3. The favorite recent exemption is included, as the same
   continuity mechanism. The type exclusion stays.
4. The novel prior is unchanged. Twice-running challenge 0
   does not make it more aggressive in this cycle.
5. The selection fact cap rises from 4 to 5. Every pinned
   fact stays.

## Open questions, resolved as the defaults

1. Novel prior: should twice-running challenge 0 price a novel
   exercise above the similar anchor, toward the class anchor?
   Default: no, cycle 053 rule stands.
2. Favorite exemption: keep it scoped to favorites, or extend
   the recent exemption to every anchored exercise of a
   barely challenged muscle? Default: favorites only.
3. Bodyweight ceiling: is the methodology rep-range ceiling
   the right ceiling, or should knowledge declare a separate
   bodyweight ceiling per methodology? Default: rep range.
4. Rated bodyweight work: should the rated path also gain an
   exact repetition target? Default: no, challenge channel
   only, as ordered.
5. Selection fact cap: raise it by one slot for the pinned
   continuity fact, or unpin another selection fact instead?
   Default: raise the cap, every pinned fact stays.

## Acceptance

Fixture tests beside the code, on shipped knowledge data
where a declared value is read:

- Bodyweight anchor records performed repetitions at weight
  zero; a skipped dose records nothing.
- Unrated bodyweight under fresh challenge 0 progresses by
  the declared easy increment toward the ceiling, caps at the
  ceiling with the ceiling kind, and never resets. Challenge
  2 holds the executed repetitions and wins over challenge 0.
  Rated, no-signal, duration-mode, and loadable exercises gain
  no bodyweight target.
- The load prompt states a bodyweight target as exact
  repetitions at weight zero.
- The ceiling line names the exercise and executed repetitions
  only at the ceiling under challenge 0.
- The continuity fact is pinned at selection and states the
  re-exposure preference; the selection prompt carries it.
- Favorites leave the recent retrieval exclusion and nothing
  else changes in that list.
- Session records persist adaptation, soreness, still-sore,
  and per-muscle challenge, acceptable values included.

Pilot acceptance, defined here and run only on the owner
order after merge, never in CI and never as a paid run in
this cycle: the same profile, one month, seed 42,
challenge-only feedback, knowledge from the prebuilt image at
the launch commit, never a local embedding bootstrap. The run
passes when bodyweight favorite repetitions rise across
exposures without a reset after the peak, the anchored-slot
share rises across the month, second-half demand is at or
above the first half on a composition-adjusted basis, the
second-half easy rate is below 0.87, and `too_hard` ratings
do not explode against the oracle-v2 baseline.
