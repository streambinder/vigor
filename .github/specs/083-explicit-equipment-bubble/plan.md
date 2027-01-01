# Plan: cycle 083 explicit equipment bubble-up

Stacked on `feat/082-readiness-acceleration`. One pull request,
one signed commit, no merge, no deploy.

- `backend/llm/pipeline/types.go`: additive conflict fields.
- `backend/llm/elements.go`: missing-equipment helper; explicit
  program and request-pin kept records in `resolveElements`;
  request pin pins the catalog exercise; gym-source hard floor
  enriched; deterministic kept/substituted sentences.
- `backend/llm/judge.go`: equipment gate exemption for
  request-rank pins; judge state and criteria text.
- `backend/model/plan.go`: `kept` deviation kind, additive
  missing equipment.
- `backend/service/plan.go`: gym equipment into plan
  resolution, kept deviation emission, description sentence.
- `app`: deviation model field, kept branch in the deviation
  text, ARB string in ten locales, regenerated localizations
  and model code.
- `lifecycle`: oracle equipment exemption class with separate
  `unservable_explicit` metric, version 5; adapter derives the
  exempt set from conflict records and kept plan deviations.
- Tests: single-generation regression cells per spec, oracle
  cell, gate cell. Coverage stays at or above 90 percent.
- Verification: formatters, unit tests, branch CI green on the
  exact head before the pull request opens against
  `feat/082-readiness-acceleration`; lifecycle rerun of
  plan-user, advanced and young-novice, one month, seed 42,
  suffix `_083`, under the campaign spend cap.
