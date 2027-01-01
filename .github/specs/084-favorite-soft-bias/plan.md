# Plan: cycle 084 favorite soft bias

Stacked on `feat/083-explicit-equipment-bubble`. One pull
request, one signed commit, no merge, no deploy.

- `backend/model/exercise.go`: transient `Favorite` stamp,
  never persisted or serialized.
- `backend/service/training.go`: `injectFavoriteExercises`
  (equipment subset, Type, flags), called before the pool
  tables build and inside `runServableDrop`; explicit
  programs excluded.
- `backend/llm/favorite.go`: `markFavorites` stamps pool
  copies at generation entry.
- `backend/llm/mechanical.go`: candidate-filter recency
  exemption; favorite tie-break inside mechanic and pattern
  tiers of reservation, emphasis, pattern, and substitute
  picks.
- `backend/llm/muscle_coverage.go`: favorite-first coverage
  picks with the recency exemption.
- `backend/llm/harness.go`: search order pin, favorite, rest;
  favorites named in the precompute.
- `backend/llm/prompt/gen_training_harness.qtpl`: preference
  line with its rank; generated code regenerated with qtc.
- `lifecycle/oracle`, `lifecycle/report`: distinct-share,
  has-favorite, and count metrics with declared denominators;
  report means include them.
- Tests: single-generation regression cells per spec.
  Coverage stays at or above 90 percent.
- Verification: formatters, unit tests, branch CI green on
  the exact head before the pull request opens against
  `feat/083-explicit-equipment-bubble`; lifecycle rerun of
  young-novice, experienced, shift, and obese profiles, one
  month, seed 42, suffix `_084`, retention before and after
  against the sweep, demand guardrail; then the full
  sixteen-profile sweep on this head in three streams when
  infrastructure allows, under the campaign spend cap.
