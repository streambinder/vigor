# Cycle 088: lifecycle actor state actions

**Feature Branch**: `feat/088-lifecycle-actor-state`

**Created**: 2027-01-02

**Status**: draft, ratification by the owner pending. Stacked
on cycle 087 (`feat/087-lifecycle-feature-coverage`). The
owner ordered the campaign on 2027-01-02: every app feature
with actor fit is exercised in lifecycle tests, and every
Vigor change censuses its lifecycle coverage impact before
the cycle closes.

**Input**: the 087 registry rows closing in 088: custom gym
create, gym edit/delete/default switch, gym prompt
create/edit, modifier variants, sticky prompt edit, favorite
exercise and equipment change, profile goals, limitations,
conditions and injuries change, aversions seeded to the
backend, custom equipment location, per-session skip
warmup/cooldown toggle. Favorite modifier does not exist in
the product: modifier coverage is gym modifier variants plus
served modifiers. Pin and avoid have no app surface and stay
declared. Workout evaluation and issue reporting stay
removed (cycles 078 and 086).

## Investigation outcome (hypothesis-first)

The census gaps are real and mechanical. The actor schema
has no state action: gyms are seed bundles only, prompts and
favorites are seed-only, and the goal-change, gym-change and
equipment-unavailable events change no backend state. Three
profiles declare three goals while the backend accepts
`service.MaxGoals` and the seed silently truncates, so the
actor plans against a goal the backend never received.
Aversions reach the actor prompt only; the backend profile
has no aversion field, so the existing proxy is the
limitations text the conditions reader already consumes.
The default gym is an app-local preference, not a backend
record: the engine holds it as simulated app state and the
next generation uses it. Modifier variants exist on the gym
record and reach the load prompt; no lifecycle gym declares
any, and served modifiers are not measured.

## Scope

- Closed state-action schema on the day intention: gym
  create, gym equipment edit, gym delete, gym default
  switch, gym prompt create/edit, modifier variants edit,
  sticky prompt edit, favorite exercise add/remove, favorite
  equipment add/remove, profile goals, limitations,
  conditions and injury edits, ad hoc custom location
  create. A per-session skip warmup/cooldown toggle rides
  the intention. Vocabularies (equipment, goals, modifiers,
  exercises, gym names) come from knowledge or the live
  backend record, never a hardcoded domain or language list.
- The engine disposes: it validates each action against the
  live simulated state, applies it there, and persists it
  through the adapter. The real adapter consumes the backend
  service layer as-is (`CreateGym`, `UpdateGym`,
  `DeleteGym`, `UpdateProfile`); no product logic is
  duplicated. The fake adapter records the same actions for
  hermetic proofs.
- Seeded guarantee slots, declared here: in a run of at
  least 30 days the engine schedules state actions on fixed
  simulated days (custom gym create with modifier variants
  and default switch, equipment and gym prompt edit, sticky
  prompt edit, favorite add then remove, profile edits,
  default switch back and gym delete, ad hoc location used
  by the next session then deleted, one flipped skip
  toggle on a train day), framed by the actor's week. A
  shorter run exercises actor-proposed actions only.
  Coverage never depends on actor whim.
- The next generation uses the live gym, its equipment and
  variants, the edited prompts and favorites, and the
  edited profile. The oracle asserts served equipment is a
  subset of the active gym, with the explicit class exempt
  by design (cycle 083), and measures served modifiers and
  modifier-variant weight matches. Oracle version 7: the
  new modifier metrics are not comparable with version 6.
- Profile goals respect the backend `MaxGoals`, read from
  the adapter (the service constant on the real path). The
  actor sees only the goals the backend received. A goal
  edit replaces within the cap, never truncates silently.
- Aversions seed to the backend through the limitations
  proxy, declared: each aversion rides the limitations text
  the conditions reader consumes, preserved across profile
  edits. No dedicated field is invented.
- Accepted goal-change, gym-change and
  equipment-unavailable events apply a real state action
  that day; they are never no-ops.
- Applied state actions, the active gym and its equipment
  persist in `sessions.jsonl`; feature counters derive from
  that evidence. The 088 registry rows flip to enforced in
  the same change; the sweep gate fails at zero exercises.

## Out of scope, declared pending

- 089: flow, refine, alternative/edit, copy, partner add,
  plan edit/archive/day/postpone outcome, session goals,
  weekly-target duration, progress read, delete training.
- 090: vocabulary guarantee slots, health external
  sessions, steps, sync delay, disconnect, feedback update,
  message always, actor prompt language.

## Rules

The actor schema stays closed. The engine consumes the
backend as-is and duplicates no product logic. A defect the
rerun finds on one generation gets a single-generation
regression test, per the standing lifecycle rule; a product
fix is declared as its own cycle unless it is
lifecycle-side.
