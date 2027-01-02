# Cycle 088 plan

- Actor: `StateAction` closed schema and per-session skip
  toggle on `DayIntention`; vocabulary gains goals,
  equipment, modifiers, exercises and live gym names from
  knowledge and the live record; validation names the valid
  set for the provider correction loop; the system prompt
  enumerates the action kinds.
- Engine: live simulated state (gyms, default gym, profile
  fields, favorites, prompts) seeded from the profile,
  shown to the actor each week with goals capped at the
  backend maximum, disposed through the adapter, and used
  by the next generation. Seeded guarantee slots schedule
  the 088 exercises; accepted goal/gym/equipment events
  apply real actions.
- Adapter: `ApplyState` and `MaxGoals` on the engine
  adapter interface. Real persists via `CreateGym`,
  `UpdateGym`, `DeleteGym` and `UpdateProfile` as-is and
  seeds aversions through the limitations proxy; fake
  records actions and mirrors favorites and gyms.
- Oracle version 7: served modifier metrics and
  modifier-variant weight match rate; equipment subset
  assertion already judges the active gym with the explicit
  exemption.
- Coverage: counters from persisted state actions, skip
  toggle, served modifiers and seeded aversions; 088 rows
  enforced; matrix mirrors the registry.
- Unit tests beside the code, coverage at least 90 percent
  per lifecycle package, gofumpt and prettier clean,
  lifecycle suite with `-race`.
- Verification: stub/fake proof sweep with the coverage
  gate, then a light real rerun (1m, seed 42,
  challenge-only, isolated campaign infrastructure, no
  re-embed, Jev spend counted with a $5 stop) on profiles
  exercising gym CRUD, prompt edit and favorite change.
