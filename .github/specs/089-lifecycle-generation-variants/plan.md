# Cycle 089 plan

- Actor: `VariantAction` closed schema and session `Goals`
  on `DayIntention`; validation against the knowledge
  vocabulary names the valid set for the provider correction
  loop; the system prompt enumerates the variant kinds.
- Engine: variant disposition beside the 088 live state.
  Seeded guarantee queue on train days (session goals,
  partner, refine with original delete, alternative random
  plus catalog swap plus edit overrides, partner add, plan,
  plan day choice with gym context, copy, plan after
  restore, weekly-target duration) and standalone slots on
  fixed days (flow, progress read, plan create, edit,
  archive, restore). Propensity draws repeat refine and
  swap after the guarantee. Plan postpone records an
  outcome day, never a generation failure.
- Adapter: one `Variant` disposition on the engine adapter
  interface, plus session goals and plan day choice on
  `GenerateRequest`. Real consumes `GenerateFlow`,
  `GetFlowSessions`, `CompleteFlowSession`,
  `DeleteFlowSession`, `RefineTraining`,
  `RandomAlternativeFor`, `CopyTraining`,
  `AddTrainingPartner`, `CreatePlan`, `UpdatePlan`,
  `GetWeeklyTarget`, `GetProgress` and `DeleteTraining`
  as-is, seeds a social partner for every profile, and adds
  pattern-matched slot modifiers to the plan fixture; fake
  mirrors every outcome.
- Oracle version 8: session-goals adherence, plan slot
  modifier metrics, flow checks, variant outcome metrics.
- Coverage: counters from persisted variant actions,
  session goals, plan snapshot modifiers and progress
  metrics; 089 rows enforced except the readiness-
  conditional plan postpone, declared; matrix mirrors the
  registry.
- Unit tests beside the code, coverage at least 90 percent
  per lifecycle package, gofumpt and prettier clean,
  lifecycle suite with `-race`.
- Verification: stub/fake proof sweep with the coverage
  gate, then a light real rerun (1m, seed 42,
  challenge-only, isolated campaign infrastructure, no
  re-embed, Jev spend counted with a $5 stop) on profiles
  exercising flow, refine, plan and partner variants.
