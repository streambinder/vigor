# Cycle 019: external workouts count as real training sessions

**Feature Branch**: `feat/external-workouts`

**Created**: 2026-12-16

**Status**: Ratified 2026-12-16, as proposed (Q-001–Q-015 with the
proposals as written), with the denylist postilla below. Implementation
may start.

## Ratification (16/12/2026)

Davide ratified the spec as proposed, with one postilla that changes
the filter design and wins over anything in this spec that contradicts
it:

- **No allowlist/mapper of what counts as training. Only an exclusion
  list**: the 19 types that do not count (including `OTHER`). Everything
  else counts as training by default — including future enum values
  that do not exist yet. When Davide or Tiro spot a new type that
  should not count, it is added to the exclusion list.
- The type table below stays valid as content (80 count, 19 do not),
  but the implementation is a denylist, not a mapper: the default for
  a type not in the list is "counts".
- R4, the test plan, and Q-010 are rewritten below to match: an
  unknown type counts by default, so it can be added to the exclusion
  list if it turns out not to be training.
  `OTHER` stays in the exclusion list, as proposed.

## Amendment (17/12/2026)

Davide reversed the `OTHER` exclusion: a real workout recorded by Google
Health as unclassifiable still counts as training. `OTHER` moves out of
the exclusion list (18 excluded, 81 counted). Everything else in the
ratification above stands.

**Input**: Davide's decision of 2026-12-16 on the investigation
`~/workspace/vigor-research/allenamenti-esterni-google-health.md`
(option C, walking excluded, full type check), plus his test rule of
16/12/2026: for every item of the plan, more tests and integration tests
of validation that prove two things — that nothing breaks (no regression)
and that the item really solves or improves what it set out to solve or
improve.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It stays a
draft until Davide ratifies it. No code changes in this step. The next
step after ratification is the plan, then tasks, then implementation,
then verification, then converge.

The problem is real and observed on Davide's own account. On Monday
14/12/2026 he did a gym session tracked only through Google Health
(Health Connect), not through Vigor. The session shows in the workout
list screen. The homepage says he did no workout this week. The sync
works. The counting does not.

Decisions of Davide that bind this spec (16/12/2026):

- External workouts from Google Health count as real Vigor training
  sessions everywhere: homepage, weekly metrics, the whole platform.
- Option C: current week counts plus 4-week history with retention of
  at least 28 days, a type filter in a single backend point (it applies
  to week, history, readiness load, and the generation snapshot), and
  overlap-based deduplication.
- Walking is excluded. Every Health session type was checked to decide
  what else to exclude (see the full table below). The filter is a
  denylist: only the listed types are excluded; everything else counts
  by default, including future types (ratification postilla, 16/12/2026).
- External sessions count as sessions (how many, when, how long), not
  as content. They carry no exercises, no muscles, no methodology.

## Investigation

The investigation is `~/workspace/vigor-research/allenamenti-esterni-google-health.md`
(16/12/2026). Hypothesis-first confirmed the mechanism. The findings
that bind this spec:

- The Health Connect pipeline exists and works. The app reads every
  `WORKOUT` record (no type filter in `buildSyncPayload`). The backend
  upserts on `(user_id, hc_record_id)` into `health_exercise_sessions`
  (`backend/model/health.go`). Passive walking never arrives: no
  `STEPS` permission is requested, only workouts recorded explicitly.
- The exact gap is one query. `computeCurrentWeek`
  (`backend/service/weekly_target.go:147`) reads only the `trainings`
  table. `health_exercise_sessions` is never queried. The same filter
  is in `computeHistory` (the 4 previous weeks, `weekly_target.go:216`).
  The list screen merges Vigor plus external sessions from
  `GET /health/daily` (`activity_screen.dart:553-598`).
- External sessions already count in two places, with no type filter:
  the 7-day readiness load (`backend/service/readiness.go:197`, all
  types, walking included) and the generation prompt snapshot
  (`backend/llm/dag.go:1993`, `ExternalWorkoutSummary`). The single
  filter point changes both behaviors. That is intended (option C).
- Deduplication exists through `training_id`: `enrichTrainings`
  (`backend/service/health.go:352`) links an external session to a
  Vigor training completed the same day (user timezone) with the
  closest duration. Linked sessions disappear from the external views.
  Three holes were verified in code: the link does not check the type
  (the comment promises a plausibility check the code does not do);
  two Vigor trainings on the same day leave the second training's
  counterpart counted twice; a midnight timezone crossover breaks the
  link.
- Unlinked sessions are deleted after 10 days
  (`sessionWindowDays = 10`, `backend/service/health.go`). The 4-week
  history needs retention of at least 28 days. Sessions already
  deleted are gone: no data migration can bring them back.
- The week is computed in server time (`weekly_target.go:236`,
  `startOfWeek`, no user timezone passed from
  `handler/progress.go:28`). Health dates use the user timezone. A
  session across Sunday/Monday night can land in the wrong week.
  This spec proposes computing the week in the user timezone.
  Ratification can cut it.

## User Scenarios & Testing

- **Davide's Monday session.** An external `STRENGTH_TRAINING`
  session on Monday 14/12/2026, no Vigor training that day. Before:
  homepage `sessionsCompleted` is 0 for the week, Monday is not a
  completed day. After: `sessionsCompleted` is 1, Monday is a
  completed day. This is the acceptance case of the cycle.
- **External-only week.** A week with two external sessions
  (`RUNNING`, `SWIMMING`) and no Vigor training. After: the week
  shows 2 sessions on the right days. The homepage no longer says
  the week is empty.
- **Mixed week.** Two Vigor trainings and one external session on
  three different days. After: 3 sessions, 3 completed days.
- **Recorded walk.** A `WALKING` workout recorded on the watch, no
  Vigor training that day. After: the day stays empty. The walk
  never counts, in week, history, readiness load, or snapshot.
- **Same session, two records.** A Vigor training tracked also by
  the phone in Health Connect. After: the session counts once, in
  the week and in the list. The external record links to the Vigor
  training and disappears from the external views.
- **Two Vigor trainings, one day.** Two Vigor trainings on the same
  day plus one external session that matches one of them. After: the
  day counts 2 sessions, not 3. The external record links to one
  training and does not add a count.
- **Midnight crossover.** A Vigor training completed at 23:40 and
  its Health Connect record starting at 00:05 the next day. After:
  the two records link and the session counts once.
- **Old external session.** An external session 20 days old, valid
  type, unlinked. Before: deleted after 10 days. After: still stored,
  and it counts in the 4-week history.

## Requirements

- **R1 — Current week counts valid external sessions.** `computeCurrentWeek`
  adds unlinked `health_exercise_sessions` of valid type (see the type
  table) to `sessionsCompleted`, `completedDays`, and average duration.
  A linked session (`training_id` set) never adds a count.
- **R2 — History counts them too.** `computeHistory` applies the same
  rule to the 4 previous weeks.
- **R3 — Retention of at least 28 days.** Unlinked external sessions
  are kept at least 28 days. Proposed value: 35 days (4 weeks of
  history plus 7 days of late-sync margin). The value is a ratification
  decision (see Q-004). Sessions already deleted stay deleted: no
  backfill is possible.
- **R4 — One filter point in the backend.** A single function owns the
  exclusion list (for example `IsExcludedWorkoutType` in
  `backend/service/health.go`, returning true only for the 19 listed
  types). Week, history, readiness load, and the generation snapshot
  all call it (counted = not excluded). No second copy of the list
  exists in the app or in another backend package. An unknown type
  (not in the enum, or a future enum value) counts by default and is
  logged for review, so it can be added to the exclusion list if it
  turns out not to be training. This is the ratification postilla
  (16/12/2026) and wins over the earlier allowlist wording.
- **R5 — Overlap-based deduplication.** The Vigor-to-external link
  uses time overlap between the external session
  (`started_at`/`ended_at`) and the Vigor training completion, not
  only same-day plus closest duration. The link also checks type
  plausibility: the external type must be plausible for the training
  methodology (the check the comment already promises). A linked
  session counts once, as the Vigor training.
- **R6 — Readiness load uses the same filter.** The 7-day external
  load in `readiness.go` counts only valid types. A recorded walk
  stops counting as load. The load value changes for users with
  recorded walks: that is intended, and the mini-eval measures it.
- **R7 — Generation snapshot uses the same filter.** The external
  workout snapshot in the recovery node (`dag.go:1993`) lists only
  valid types. A recorded walk stops appearing as recent training.
- **R8 — Week in the user timezone (proposed).** `GetWeeklyTarget`
  computes the week in the user timezone, like the health dates do.
  The handler passes the timezone. Ratification can cut this
  requirement (see Q-005).
- **R9 — External sessions stay visibly distinct.** Where a counted
  external session is shown (week calendar, list), it is marked as
  external, as the list already does (opacity 0.7). The user can tell
  a Vigor session from an external one.

## Non-requirements

- **No muscle heat from external sessions.** External sessions carry
  no exercises, so they do not feed `CalculateMuscleImpact` (14-day
  muscle heat). The heat stays Vigor-only. The UI says so where it
  matters ("external session, muscles not tracked").
- **No proficiency from external sessions.** `GetProficiencies`
  reads only Vigor trainings. External sessions do not change any
  proficiency score.
- **No methodology from external sessions.** `MethodologiesUsed`
  reads only Vigor trainings. External sessions add no methodology.
- **No type-to-muscle map.** A coarse map (for example `RUNNING`
  implies legs) would pollute a metric that is precise today. It is
  explicitly out of this cycle.
- **No change to what the app syncs.** The app keeps reading every
  `WORKOUT` record and sending it. The filter lives in the backend
  only (R4). The sync payload does not change.
- **No backfill of deleted sessions.** Sessions deleted under the
  10-day rule are gone. This cycle does not recover them.

## Type table (complete)

Source: enum `HealthWorkoutActivityType`, package `health` 14.0.0
(`~/.pub-cache/hosted/pub.dev/health-14.0.0/lib/src/types/health_workout_activity_type.dart`).
99 values, checked one by one. The rule: a type counts when it is a
deliberate structured physical training session recorded as a workout.
A type does not count when it is walking (Davide's decision), a rest
or recovery marker, a non-physical activity, or a precision skill with
marginal exertion. `Yes (?)` and `No (?)` mark the doubtful cases:
the proposal is in the table, the decision is in the open questions.
Ratification postilla (16/12/2026): the table is the content decision,
but the implementation is a denylist of the 19 `No` types only —
everything else, including future types, counts by default.

| Type                             | Counted? | Why, in one line                                                     |
| -------------------------------- | -------- | -------------------------------------------------------------------- |
| AMERICAN_FOOTBALL                | Yes (?)  | Team sport, intense, recorded as a workout                           |
| ARCHERY                          | No (?)   | Precision skill, marginal exertion                                   |
| AUSTRALIAN_FOOTBALL              | Yes (?)  | Team sport, intense, recorded as a workout                           |
| BADMINTON                        | Yes (?)  | Racket sport, structured exertion                                    |
| BARRE                            | Yes      | Structured fitness class                                             |
| BASEBALL                         | Yes (?)  | Team sport, recorded as a workout                                    |
| BASKETBALL                       | Yes (?)  | Team sport, intense, recorded as a workout                           |
| BIKING                           | Yes (?)  | Cycling effort; commute vs training is invisible from the type alone |
| BIKING_STATIONARY                | Yes      | Structured cardio                                                    |
| BOWLING                          | No (?)   | Skill game, marginal exertion                                        |
| BOXING                           | Yes      | Combat training                                                      |
| CALISTHENICS                     | Yes      | Bodyweight strength training                                         |
| CARDIO_DANCE                     | Yes (?)  | Structured cardio class                                              |
| CLIMBING                         | Yes      | Full-body structured training                                        |
| COOLDOWN                         | No       | Cool-down marker, not a session                                      |
| CORE_TRAINING                    | Yes      | Structured strength training                                         |
| CRICKET                          | Yes (?)  | Team sport, recorded as a workout                                    |
| CROSS_COUNTRY_SKIING             | Yes      | Endurance sport                                                      |
| CROSS_TRAINING                   | Yes      | Structured mixed training                                            |
| CURLING                          | No (?)   | Precision skill, marginal exertion                                   |
| DANCING                          | Yes (?)  | Structured physical activity, recorded as a workout                  |
| DISC_SPORTS                      | Yes      | Active field sport                                                   |
| DOWNHILL_SKIING                  | Yes      | Alpine sport, real exertion                                          |
| ELLIPTICAL                       | Yes      | Structured cardio                                                    |
| EQUESTRIAN_SPORTS                | No (?)   | Most of the effort is the horse's                                    |
| FENCING                          | Yes      | Combat sport                                                         |
| FISHING                          | No       | Not physical exercise                                                |
| FITNESS_GAMING                   | Yes (?)  | Deliberate exergaming session                                        |
| FLEXIBILITY                      | Yes (?)  | Structured mobility session, like Vigor mobility                     |
| FRISBEE_DISC                     | Yes      | Active field sport                                                   |
| FUNCTIONAL_STRENGTH_TRAINING     | Yes      | Strength training                                                    |
| GOLF                             | No (?)   | Mostly walking with swings; walking is excluded                      |
| GUIDED_BREATHING                 | No       | Breathing, not physical exercise                                     |
| GYMNASTICS                       | Yes      | Structured bodyweight training                                       |
| HANDBALL                         | Yes (?)  | Team sport, intense                                                  |
| HAND_CYCLING                     | Yes      | Adaptive cycling                                                     |
| HIGH_INTENSITY_INTERVAL_TRAINING | Yes      | Structured interval training                                         |
| HIKING                           | Yes (?)  | Climbing with elevation gain is more than a flat walk                |
| HOCKEY                           | Yes (?)  | Team sport, intense                                                  |
| HUNTING                          | No       | Not physical exercise                                                |
| ICE_SKATING                      | Yes      | Skating sport                                                        |
| JUMP_ROPE                        | Yes      | Structured cardio                                                    |
| KICKBOXING                       | Yes      | Combat training                                                      |
| LACROSSE                         | Yes (?)  | Team sport, intense                                                  |
| MARTIAL_ARTS                     | Yes      | Combat training                                                      |
| MIND_AND_BODY                    | Yes (?)  | Structured mind-body class with a physical part                      |
| MIXED_CARDIO                     | Yes      | Structured cardio                                                    |
| OTHER                            | Yes      | Amended 17/12: an unclassifiable real workout still counts           |
| PADDLE_SPORTS                    | Yes      | Paddling sport                                                       |
| PARAGLIDING                      | No (?)   | Mostly passive flight, marginal exertion                             |
| PICKLEBALL                       | Yes (?)  | Racket sport                                                         |
| PILATES                          | Yes      | Structured class                                                     |
| PLAY                             | No       | Free play, not a structured session                                  |
| PREPARATION_AND_RECOVERY         | No       | Preparation marker, not a session                                    |
| RACQUETBALL                      | Yes (?)  | Racket sport                                                         |
| ROCK_CLIMBING                    | Yes      | Full-body structured training                                        |
| ROWING                           | Yes      | Endurance sport                                                      |
| ROWING_MACHINE                   | Yes      | Structured cardio                                                    |
| RUGBY                            | Yes (?)  | Team sport, intense                                                  |
| RUNNING                          | Yes      | Running                                                              |
| RUNNING_TREADMILL                | Yes      | Running, indoor                                                      |
| SAILING                          | Yes (?)  | Sailing sport with real physical effort, recorded as a workout       |
| SCUBA_DIVING                     | No (?)   | Recreational diving, exertion is not training-like                   |
| SKATING                          | Yes      | Skating sport                                                        |
| SKIING                           | Yes      | Alpine sport                                                         |
| SNOWBOARDING                     | Yes      | Snow sport                                                           |
| SNOWSHOEING                      | Yes      | Like hiking in snow                                                  |
| SNOW_SPORTS                      | Yes (?)  | Generic winter sports category                                       |
| SOCCER                           | Yes (?)  | Team sport, intense                                                  |
| SOCIAL_DANCE                     | Yes (?)  | Structured dance activity                                            |
| SOFTBALL                         | Yes (?)  | Team sport, recorded as a workout                                    |
| SQUASH                           | Yes (?)  | Racket sport, intense                                                |
| STAIRS                           | No (?)   | Stairs are vertical walking, not a structured session                |
| STAIR_CLIMBING                   | Yes (?)  | Deliberate stair training, unlike generic STAIRS                     |
| STAIR_CLIMBING_MACHINE           | Yes      | Structured cardio                                                    |
| STEP_TRAINING                    | Yes      | Structured class                                                     |
| STRENGTH_TRAINING                | Yes      | Strength training                                                    |
| SURFING                          | Yes      | Board sport                                                          |
| SWIMMING                         | Yes      | Swimming                                                             |
| SWIMMING_OPEN_WATER              | Yes      | Swimming                                                             |
| SWIMMING_POOL                    | Yes      | Swimming                                                             |
| TABLE_TENNIS                     | Yes (?)  | Racket sport                                                         |
| TAI_CHI                          | Yes (?)  | Structured mind-body session, like yoga                              |
| TENNIS                           | Yes (?)  | Racket sport                                                         |
| TRACK_AND_FIELD                  | Yes      | Athletics                                                            |
| TRADITIONAL_STRENGTH_TRAINING    | Yes      | Strength training                                                    |
| UNDERWATER_DIVING                | No (?)   | Recreational diving, exertion is not training-like                   |
| VOLLEYBALL                       | Yes (?)  | Team sport                                                           |
| WALKING                          | No       | Decided: walking is excluded (Davide, 16/12/2026)                    |
| WALKING_TREADMILL                | No       | Walking is excluded, treadmill or not                                |
| WATER_FITNESS                    | Yes      | Aqua fitness class                                                   |
| WATER_POLO                       | Yes (?)  | Team sport, intense                                                  |
| WATER_SPORTS                     | Yes (?)  | Generic water sports category                                        |
| WEIGHTLIFTING                    | Yes      | Strength training                                                    |
| WHEELCHAIR                       | Yes (?)  | Wheelchair physical activity, recorded as a workout                  |
| WHEELCHAIR_RUN_PACE              | Yes (?)  | Wheelchair running pace                                              |
| WHEELCHAIR_WALK_PACE             | No (?)   | Wheelchair walking pace is walking                                   |
| WRESTLING                        | Yes      | Combat sport                                                         |
| YOGA                             | Yes (?)  | Structured session, like Vigor mobility                              |

Count: 81 counted, 18 excluded (amended 17/12/2026; the proposal was
80 counted, 19 excluded). Doubtful cases are decided
in the open questions below; until ratified, the table above is the
proposal, not the decision.

## Test plan (provisional targets)

Davide's test rule applies: this cycle proves two things — no
regression, and the item really solves what it set out to solve.
The "before" is the current behavior on a seeded dataset. The "after"
is the same dataset after the change.

**Mini-eval before/after (seeded dataset, no live data).** Seed:
Davide's Monday case (external `STRENGTH_TRAINING`, Mon 14/12/2026,
no Vigor training); a recorded `WALKING` workout the same week; a
week with two Vigor trainings plus one external `RUNNING`; a Vigor
training with its own Health Connect record; two Vigor trainings one
day plus one matching external record; a midnight-crossover pair; an
external session 20 days old. Targets after the change:

- Monday case: `sessionsCompleted` 0 → 1, Monday is a completed day.
- Recorded walk: week count unchanged, walk contributes 0 everywhere.
- Mixed week: 3 sessions on 3 days, no double count.
- Same session twice: counts once.
- Two Vigor trainings one day: day counts 2, not 3.
- Midnight crossover: links and counts once.
- 20-day-old session: stored and counted in history.
- Readiness load: a week with only a recorded walk has the same load
  as a week with nothing (walk stops counting); a week with a valid
  external session keeps its load.

**Dedup and conflict cases.** External `RUNNING` in the morning
linked to an evening Vigor strength training by closest duration:
after the type-plausibility check (R5), the two must NOT link. An
external session overlapping a Vigor training by a few minutes only
must NOT link (tolerance is a plan decision, see below). An unknown
type (not in the enum, or a future enum value) counts by default and
is logged for review (ratification postilla), never silently dropped.

**Regression.** The training integration suite (18 + 5 scenarios,
23/23 green on `feat/flow-dag`) stays green: the change touches
weekly metrics and health sync, not generation. Existing health
sync tests stay green. `go vet` and gofumpt clean, coverage of the
touched packages stays at or above 90%.

**Measurements.** The plan fixes the exact assertions. Provisional
targets: 100% of valid unlinked external sessions counted in week
and history; 0% of excluded types counted anywhere; 0 double counts
in the dedup scenarios; 100% of unlinked sessions aged 11–28 days
still stored.

## Open questions — ratified 16/12/2026

All questions below are ratified as proposed, except Q-010, which the
denylist postilla resolves (see the Ratification section). The answers
below are decisions, not proposals.

- **Q-001 — Team sports: count or not?** Proposal: yes (they are
  intense, recorded as workouts). Types: `AMERICAN_FOOTBALL`,
  `AUSTRALIAN_FOOTBALL`, `BASEBALL`, `BASKETBALL`, `CRICKET`,
  `HANDBALL`, `HOCKEY`, `LACROSSE`, `RUGBY`, `SOCCER`, `SOFTBALL`,
  `VOLLEYBALL`, `WATER_POLO`. One answer covers the group, or
  Davide can split it.
- **Q-002 — Racket sports: count or not?** Proposal: yes. Types:
  `BADMINTON`, `PICKLEBALL`, `RACQUETBALL`, `SQUASH`, `TABLE_TENNIS`,
  `TENNIS`.
- **Q-003 — Hiking: count or not?** Proposal: yes (elevation gain
  makes it more than a flat walk). If no, `HIKING` joins the walking
  exclusion.
- **Q-004 — Biking: count or not?** Proposal: yes (a commute recorded
  as a workout is still cycling effort). The type alone cannot tell a
  commute from training. If no, both `BIKING` and `BIKING_STATIONARY`
  stay, or only the stationary one stays.
- **Q-005 — Yoga, tai chi, mind-body, flexibility, dance: count or
  not?** Proposal: yes (structured sessions, like Vigor mobility).
  Types: `YOGA`, `TAI_CHI`, `MIND_AND_BODY`, `FLEXIBILITY`, `DANCING`,
  `SOCIAL_DANCE`, `CARDIO_DANCE`.
- **Q-006 — Golf, sailing, scuba, equestrian, archery, bowling,
  curling, paragliding: count or not?** Proposal: golf no (mostly
  walking); sailing yes (real effort, recorded as a workout); scuba
  and underwater diving no (recreation, not training); equestrian no
  (most effort is the horse's); archery, bowling, curling no
  (precision skills, marginal exertion); paragliding no (mostly
  passive flight).
- **Q-007 — Stairs: where is the line?** Proposal: `STAIR_CLIMBING`
  yes (deliberate stair training), `STAIRS` no (generic stairs, like
  walking). If Davide disagrees, both go the same way.
- **Q-008 — Wheelchair types?** Proposal: `WHEELCHAIR` and
  `WHEELCHAIR_RUN_PACE` yes, `WHEELCHAIR_WALK_PACE` no (it is
  walking).
- **Q-009 — Generic categories?** Proposal: `SNOW_SPORTS` and
  `WATER_SPORTS` yes (they group real sports). `FITNESS_GAMING` yes
  (deliberate exergaming).
- **Q-010 — `OTHER` and future types?** RESOLVED by the ratification
  postilla (16/12/2026): `OTHER` is in the exclusion list; future
  types count by default and are logged for review. The earlier
  proposal (excluded by default, or counted when lasting at least
  20 minutes) is superseded. Amended 17/12/2026: `OTHER` counts now —
  a real workout recorded as unclassifiable is still a workout.
- **Q-011 — Does the list stay a complete register?** Today the list
  shows everything, walking included. With the filter, does the list
  show only valid types, or does it show everything and count only
  the valid ones? Proposal: show everything, count only the valid
  ones (the list is a register; the metrics are the filter).
- **Q-012 — Does the total count include external sessions?**
  `GetTrainingsCompleteCount` (used by `GET /progress` and the
  activity screen) counts Vigor trainings today. Proposal: include
  valid unlinked external sessions, so the total matches the weekly
  counts. It changes a historical number.
- **Q-013 — Retention value?** Requirement is at least 28 days.
  Proposed value: 35 days (4 weeks plus 7 days of late-sync margin).
  Davide confirms 35 or picks another number.
- **Q-014 — Week in the user timezone?** Proposal: yes (R8). Davide
  can cut it; the rest of the cycle does not depend on it.
- **Q-015 — Overlap tolerance for the link?** R5 needs a number: how
  much must an external session overlap a Vigor training to link?
  Proposal for the plan: any overlap at all links, with a minimum
  overlap to be fixed in plan (for example 50% of the shorter
  session). The plan decides the number; ratification confirms the
  rule.

## Conflicts and decisions to open in plan

- **Filter point location.** R4 names `backend/service/health.go`
  as the example home. The plan confirms the package and the function
  name, and checks that no app-side copy of the list is needed.
- **Retention as a constant vs a setting.** R3 is a constant change
  (`sessionWindowDays` 10 → 35). No schema migration is needed:
  `exercise_type`, `started_at`, `ended_at`, `training_id` already
  exist. The plan confirms there is no migration, and records that
  sessions deleted under the old rule stay deleted.
- **Overlap link implementation.** R5 replaces same-day plus closest
  duration with time overlap plus type plausibility. The plan defines
  the plausibility map (external type vs training methodology) and
  the overlap threshold (Q-015), and the migration of the link for
  sessions already stored: the link runs on sync, so old sessions
  re-link on the next sync of their day window, or not at all if the
  window passed. The plan states which one.
- **Readiness load change.** R6 lowers the load for users with
  recorded walks. The plan measures the change on the seeded dataset
  and states it in the PR body, so the behavior change is explicit.
- **App work.** R9 needs the week calendar and any new count display
  to mark external sessions. The plan lists the app screens touched
  (`home_page.dart` week calendar, activity screen if Q-011 changes
  it) and keeps the app change minimal: the backend owns the counts,
  the app only displays them.
