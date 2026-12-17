# Cycle 019 — tasks

Spec: `specs/019-external-workouts/spec.md` (ratified 16/12/2026).
Plan: `specs/019-external-workouts/plan.md`.
Branch: `feat/external-workouts`. One commit per phase, signed,
Conventional Commits, body lines ≤100 chars.

## Phase 0 — Anchor (before)

- [ ] T000 Run the full backend unit suite on this branch; record pass/fail per package.
- [ ] T001 Run the 23/23 training integration suite (road B, OpenRouter runner); record pass/fail, cost, duration.
- [ ] T002 Commit the anchor numbers in the plan (append a short "Anchor" section) or in the phase report to the coordinator.

## Phase 1 — Denylist filter point

- [ ] T010 Add `IsExcludedWorkoutType` in `backend/service/health.go` (18 types, amended 17/12/2026).
- [ ] T011 Unit tests: 18 excluded → true; 81 counted → false; unknown → false; `OTHER` → false.
- [ ] T012 `go vet`, gofumpt, unit suite green on touched packages.

## Phase 2 — Week, history, total counts

- [ ] T020 `computeCurrentWeek` adds valid unlinked external sessions (count, days in `loc`, average duration).
- [ ] T021 `computeHistory` applies the same rule to the 4 previous weeks.
- [ ] T022 `GetTrainingsCompleteCount` adds valid unlinked external sessions to the total.
- [ ] T023 `WeekProgress.ExternalDays []int` (`json:"external_days"`), filled from counted external sessions.
- [ ] T024 `MethodologiesUsed` stays Vigor-only (assert in test).
- [ ] T025 Seeded mini-eval tests: Monday case 0→1; external-only week; mixed week 3 sessions / 3 days; recorded walk 0 everywhere; 20-day-old session in history.
- [ ] T026 Integration suite still 23/23.

## Phase 3 — Retention 35 days

- [ ] T030 Split constants: `sessionRetentionDays = 35` (sync cutoff, unlinked deletion, manifest); `sessionWindowDays = 10` stays for `GetHealthDaily`.
- [ ] T031 `enrichmentMaxDays` 10 → 35.
- [ ] T032 Tests: unlinked session aged 11–28 days survives sync and is counted; older than 35 days is deleted; list window still 10 days.
- [ ] T033 Confirm in code: no schema migration needed; record it in the commit body.

## Phase 4 — Overlap dedup + plausibility

- [ ] T040 Rewrite `enrichTrainings`: overlap ≥50% of the shorter window, or gap ≤30 minutes; type plausibility via the family map; one-to-one; closest-duration tiebreak.
- [ ] T041 Encode the family map (strength/cardio/mobility/general) and the methodology → families table from the plan.
- [ ] T042 Tests: morning `RUNNING` vs evening Vigor strength does NOT link; few-minutes overlap does NOT link; midnight crossover links; two Vigor trainings one day count 2, not 3; a session counts once.
- [ ] T043 `TestEnrichTrainings_LinksPartnerTraining` still green.
- [ ] T044 Integration suite still 23/23.

## Phase 5 — Snapshot + readiness filter

- [ ] T050 Apply the denylist in `GetHealthSnapshot` external workouts.
- [ ] T051 Tests: walk-only week load equals an empty week; valid external session keeps its load; walk absent from the snapshot.
- [ ] T052 Integration suite still 23/23.

## Phase 6 — Week in the user timezone

- [ ] T060 `getWeeklyTarget` parses `X-Timezone` (empty → UTC fallback, invalid → 400).
- [ ] T061 `GetWeeklyTarget(userID, loc)`; compute functions take `loc` and `now`.
- [ ] T062 Tests: Sunday-night / Monday-morning session lands in the right week in `Europe/Rome` and `America/New_York`; empty header keeps server-time behavior.
- [ ] T063 Integration suite still 23/23.

## Phase 7 — App marking (R9)

- [ ] T070 Dart model for `WeekProgress` gains `external_days`.
- [ ] T071 `_buildWeekCalendar` marks external days as external.
- [ ] T072 `flutter analyze` clean (or flagged for CI verification if the toolchain is unavailable).

## Phase 8 — Verify and converge

- [ ] T080 Full backend unit suite green; coverage ≥90% on touched packages.
- [ ] T081 23/23 integration suite green (road B).
- [ ] T082 `go vet` and gofumpt clean.
- [ ] T083 Push the branch; verify the remote diff matches the local branch; check CI runs (draft PR only if no run triggers on push).
- [ ] T084 Converge report to the coordinator: commits, test numbers (suite, mini-eval before/after), deviations from the spec with reasons, what is left for Davide (PR, deploy — no manual migration).
