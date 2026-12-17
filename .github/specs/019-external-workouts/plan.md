# Cycle 019 — plan: external workouts count as real training sessions

Spec: `specs/019-external-workouts/spec.md` (ratified 16/12/2026 as
proposed, with the denylist postilla: only the 19 listed types are
excluded; everything else counts by default, including future types).
Investigation: `~/workspace/vigor-research/allenamenti-esterni-google-health.md`.

Branch: `feat/external-workouts`, worktree
`~/workspace/vigor-esterni-worktree`. Base: `origin/master` 69be2cc5
(includes merged PR #362). No PR until the cycle converges. No deploy,
no imperium change, no live-DB work. Merges are Davide's.

## Decisions fixed in this plan

- **Denylist (ratification postilla).** One function,
  `IsExcludedWorkoutType(exerciseType string) bool`, in
  `backend/service/health.go`, returning true only for the 18 excluded
  types (amended 17/12/2026: `OTHER` counts now). Counted = not excluded. No second set: a type not in the
  exclusion list counts by default, including future enum values.
- **Overlap tolerance (Q-015, fixed here).** A link needs time overlap
  of at least 50% of the shorter window, OR a gap between the windows
  of at most 30 minutes (covers the midnight crossover: 23:40 vs
  00:05 is a 25-minute gap, and a watch that starts late). Type
  plausibility must also hold. One-to-one matching stays (a training
  links at most one session, a session at most one training); among
  candidates the closest duration wins (existing tiebreak). The
  training window is `[completed_at - actualDuration, completed_at]`,
  where actualDuration is `CompletedIn` when set, else `Duration`
  (the rule the current code already uses). When a training has no
  usable duration, its window is a point and only the gap rule can
  link it.
- **Type plausibility (R5).** Each counted type belongs to exactly one
  family — strength, cardio, mobility, general — as listed below.
  General types are plausible for any methodology. Otherwise the
  family must match the training methodology:
  - strength, supersets → strength + general
  - endurance → cardio + general
  - circuit, hiit, emom, amrap, for_time → strength + cardio + general
  - mobility → mobility + general
  - empty or unknown methodology → general only
  - Families (81 counted types, from the spec table as amended 17/12/2026):
    - strength (17): BARRE, BOXING, CALISTHENICS, CLIMBING,
      CORE_TRAINING, FENCING, FUNCTIONAL_STRENGTH_TRAINING,
      GYMNASTICS, KICKBOXING, MARTIAL_ARTS, PILATES, ROCK_CLIMBING,
      STEP_TRAINING, STRENGTH_TRAINING,
      TRADITIONAL_STRENGTH_TRAINING, WEIGHTLIFTING, WRESTLING
    - cardio (26): BIKING, BIKING_STATIONARY, CROSS_COUNTRY_SKIING,
      DOWNHILL_SKIING, ELLIPTICAL, HAND_CYCLING, HIKING, ICE_SKATING,
      JUMP_ROPE, PADDLE_SPORTS, ROWING, ROWING_MACHINE, RUNNING,
      RUNNING_TREADMILL, SAILING, SKATING, SKIING, SNOWBOARDING,
      SNOWSHOEING, STAIR_CLIMBING, STAIR_CLIMBING_MACHINE, SURFING,
      SWIMMING, SWIMMING_OPEN_WATER, SWIMMING_POOL, WATER_FITNESS
    - mobility (7): CARDIO_DANCE, DANCING, FLEXIBILITY, MIND_AND_BODY,
      SOCIAL_DANCE, TAI_CHI, YOGA
    - general (30): AMERICAN_FOOTBALL, AUSTRALIAN_FOOTBALL, BADMINTON,
      BASEBALL, BASKETBALL, CRICKET, CROSS_TRAINING, DISC_SPORTS,
      FITNESS_GAMING, FRISBEE_DISC, HANDBALL,
      HIGH_INTENSITY_INTERVAL_TRAINING, HOCKEY, LACROSSE, MIXED_CARDIO,
      PICKLEBALL, RACQUETBALL, RUGBY, SNOW_SPORTS, SOCCER, SOFTBALL,
      SQUASH, TABLE_TENNIS, TENNIS, TRACK_AND_FIELD, VOLLEYBALL,
      WATER_POLO, WATER_SPORTS, WHEELCHAIR, WHEELCHAIR_RUN_PACE
- **Retention (R3, Q-013 = 35 days).** Split the constant: new
  `sessionRetentionDays = 35` governs the sync cutoff, the unlinked
  deletion, and the manifest; `sessionWindowDays = 10` stays as the
  `GetHealthDaily` list window (the list scope does not change).
  `enrichmentMaxDays` 10 → 35, so sessions already stored re-link on
  the next sync inside the window. No schema migration: no column is
  added or changed. Sessions deleted under the old 10-day rule stay
  deleted; that is recorded in the PR body.
- **Week timezone (R8, Q-014 = yes).** `getWeeklyTarget` parses the
  `X-Timezone` header like the health handlers do; an empty header
  falls back to UTC (current behavior, so existing clients keep
  working); an invalid header is a 400. `GetWeeklyTarget(userID, loc)`
  and the compute functions take the location; `now` is
  `time.Now().In(loc)`; the day-of-week of a session is computed from
  the timestamp in `loc`. Internal compute functions take `now` as a
  parameter so the mini-eval can seed a fixed week.
- **Total count (Q-012 = yes).** `GetTrainingsCompleteCount` adds valid
  unlinked external sessions (all time, not only the current week).
- **List (Q-011 = show everything, count only the valid ones).** No
  change to `GetHealthDaily` or the activity screen: the list stays a
  complete register; the filter applies only to counts, load, and
  snapshot.
- **External marking (R9).** `WeekProgress` gains `ExternalDays []int`
  (`json:"external_days"`, 0=Mon, 6=Sun, like `CompletedDays`). The app
  marks those days in the week calendar. Nothing else in the app
  changes: the backend owns the counts.
- **No manual step for Davide.** Retention is a constant change; no
  migration, no command to run on the live DB. Deploy stays his, as
  always.

## Phases (one commit per phase)

- **Phase 0 — Anchor.** Run the full unit suite and the 23/23
  training integration suite (road B, OpenRouter runner) on this
  branch before any change. Record the numbers (pass/fail, cost,
  duration) as the "before". The integration suite must stay 23/23
  after every phase.
- **Phase 1 — Denylist filter point.** `IsExcludedWorkoutType`,
  with unit tests: all 18 excluded types excluded, all 81 counted
  types counted, an unknown type counts by default, `OTHER` counted
  (amended 17/12/2026).
  No caller yet, no behavior change.
- **Phase 2 — Week, history, total counts.** `computeCurrentWeek`
  and `computeHistory` add valid unlinked external sessions (count,
  days, average duration); `GetTrainingsCompleteCount` adds them to
  the total; `ExternalDays` on `WeekProgress`. Seeded mini-eval tests
  (SQLite, same helper as `fake_db_test.go`): the Monday case
  (0 → 1, Monday completed), external-only week, mixed week,
  recorded walk (0 everywhere), 20-day-old session counted in
  history. `MethodologiesUsed` stays Vigor-only.
- **Phase 3 — Retention 35 days.** Split the constants as decided
  above; `enrichmentMaxDays` 35. Tests: an unlinked session aged
  11–28 days survives sync and is counted; a session older than 35
  days is deleted; the list window is still 10 days.
- **Phase 4 — Overlap dedup + plausibility.** Rewrite
  `enrichTrainings` on overlap-or-30-minute-gap plus the family map.
  Tests: morning `RUNNING` vs evening Vigor strength does NOT link;
  a few-minutes overlap does NOT link; the midnight crossover links;
  two Vigor trainings one day count 2, not 3; a session counts once.
  Existing `TestEnrichTrainings_LinksPartnerTraining` stays green.
- **Phase 5 — Snapshot + readiness filter.** Apply the filter in
  `GetHealthSnapshot` (external workouts list). The readiness load
  follows automatically (`readinessMetrics` counts
  `len(snapshot.ExternalWorkouts)`). Tests: a week with only a
  recorded walk has the same load as a week with nothing; a week
  with a valid external session keeps its load; a walk stops
  appearing in the snapshot.
- **Phase 6 — Week in the user timezone.** Handler passes the
  location; compute functions take `loc` and `now`. Tests: a session
  on Sunday night / Monday morning lands in the right week in
  `Europe/Rome` and in `America/New_York`; an empty `X-Timezone`
  keeps the current server-time behavior.
- **Phase 7 — App marking (R9).** Dart model for `WeekProgress`
  gains `external_days`; `_buildWeekCalendar` marks those days as
  external. Minimal change, no new screens. `flutter analyze` clean;
  if the Flutter toolchain is unavailable in the worktree
  environment, the change is made carefully and flagged for CI
  verification on the draft PR.
- **Phase 8 — Verify and converge.** Full unit suite, 23/23
  integration suite, coverage ≥90% on touched packages
  (`backend/service`, `backend/handler` if touched), `go vet` and
  gofumpt clean. Mini-eval before/after numbers in the phase report.
  Push the branch, check that CI runs on it (push.yml triggers);
  if no run triggers on a bare branch push, open a DRAFT PR to run
  CI (draft only, not for review). Converge report to the
  coordinator with the PR link ready. No merge: merges are Davide's.

## Test rules (Davide, 16/12/2026)

Every phase proves two things: no regression, and the item really
solves what it set out to solve. The mini-eval is the "after" of the
seeded dataset from the spec test plan; Phase 0 is the "before".
Targets: 100% of valid unlinked external sessions counted in week
and history; 0% of excluded types counted anywhere; 0 double counts
in the dedup scenarios; 100% of unlinked sessions aged 11–28 days
still stored.
