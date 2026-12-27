# Plan: cycle 028 trainer plan

Backend first, then app, then verification. One cycle, one
pull request, one signed commit.

1. Model: a plan entity owns the template as canonical JSON
   data: days in sequence, fixed warmup, work and cooldown
   areas, work sections, blocks with repeats and rests, slots
   with alternatives in disjunction. Exercise references are
   catalog IDs only. Gym is not a plan property. Validation
   rejects an empty day list, an unknown exercise or modifier ID, a slot
   without alternatives, and a dose with both reps and
   duration or neither. The training entity gains additive
   plan fields: plan ID, day identity, generation-time
   snapshot, recorded deviations. AutoMigrate creates the
   canonical schema; no manual live migration.
2. Service: user-owned plan create, read, update and
   archive. The list response carries the proposed next day
   per plan, derived from the last completed plan
   training. Generation resolves one day near-deterministically:
   the generator picks one alternative per slot by history
   and readiness, first otherwise, with a declared reason;
   the load engine of cycle 037 fills and progresses loads,
   a prescribed weight anchors the first generation;
   readiness scales load only, never sets or reps; very low
   readiness returns a postpone proposal and persists
   nothing. Safety feedback substitutes or skips a slot and
   records a deviation; the session still counts and the
   pointer advances. Empty areas produce no routine. The
   generated workout is a training object with the snapshot
   rooted at generation time. Calibration suppresses plan
   generation. The plan template shares by link and imports
   as an independent copy with fresh element identities. A
   plan-generated training shares and claims like a custom
   training, with plan state stripped from the public view
   and from the claimed copy.
3. Handler: authorized plan routes, share and import routes,
   generation under the plan route, error mapping in the
   existing style. The activity shuffle of a plan training
   swaps inside the slot alternatives of the snapshot and
   records a deviation.
4. App: plan library in the profile, builder with the
   three fixed areas and addable work areas, catalog-only
   exercise picker by search, alternatives per slot, recap
   with days side by side and editable before persistence,
   edit and archive. Generation gains a plan mode beside
   custom mode: plan selector with the proposed next day,
   day override, time and type and prompt controls
   blocked in plan mode, no default plan. Deviation
   recap in the session. All ten languages.
5. Tests: colocated unit tests per package at or above 90
   percent coverage, sequential targeted cells for rotation,
   alternative choice, readiness load-only, snapshot
   immutability after edit, archived absence, empty areas
   and exact dose adherence outside deviations. Custom
   generation grid non-regression through Limen against the
   declared anchor, with the caveat stated if the anchor is
   stale. Formatters before push. Branch CI green on the
   exact head before the pull request opens.
