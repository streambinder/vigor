# Plan: cycle 028 scheda PT

Backend first, then app, then verification. One cycle, one
pull request, one signed commit.

1. Model: a scheda entity owns the template as canonical JSON
   data: days in sequence, fixed warmup, work and cooldown
   areas, work sections, blocks with repeats and rests, slots
   with alternatives in disjunction. Exercise references are
   catalog IDs only. Validation rejects an absent gym, an
   empty day list, an unknown exercise or modifier ID, a slot
   without alternatives, and a dose with both reps and
   duration or neither. The training entity gains additive
   scheda fields: scheda ID, day identity, generation-time
   snapshot, recorded deviations. AutoMigrate creates the
   canonical schema; no manual live migration.
2. Service: owner-only scheda create, read, update and
   archive. The list response carries the proposed next day
   per scheda, derived from the last completed scheda
   training. Generation resolves one day near-deterministically:
   the generator picks one alternative per slot by exact gym
   equipment, history and readiness, with a declared reason;
   the load engine of cycle 037 fills and progresses loads,
   a prescribed weight anchors the first generation;
   readiness scales load only, never sets or reps; very low
   readiness returns a postpone proposal and persists
   nothing. Safety feedback substitutes or skips a slot and
   records a deviation; the session still counts and the
   pointer advances. Empty areas produce no routine. The
   generated workout is a training object with the snapshot
   rooted at generation time. Calibration suppresses scheda
   generation. Nothing is shared.
3. Handler: authorized scheda routes beside the gym routes,
   generation under the scheda route, error mapping in the
   existing style. The activity shuffle of a scheda training
   swaps inside the slot alternatives of the snapshot and
   records a deviation.
4. App: scheda library in the profile, builder with the
   three fixed areas and addable work areas, catalog-only
   exercise picker by search, alternatives per slot, recap
   with days side by side and editable before persistence,
   edit and archive. Generation gains a scheda mode beside
   custom mode: scheda selector with the proposed next day,
   day override, time and gym and type and prompt controls
   blocked in scheda mode, no default scheda. Deviation
   recap in the session. All ten languages.
5. Tests: colocated unit tests per package at or above 90
   percent coverage, sequential targeted cells for rotation,
   alternative equipment, readiness load-only, snapshot
   immutability after edit, archived absence, empty areas
   and exact dose adherence outside deviations. Custom
   generation grid non-regression through Limen against the
   declared anchor, with the caveat stated if the anchor is
   stale. Formatters before push. Branch CI green on the
   exact head before the pull request opens.
