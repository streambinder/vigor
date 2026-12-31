# Plan 070: lifecycle actor constraints, vocabulary, plan fixture

1. `lifecycle/actor/actor.go`: `DayIntention` gains `WithPartner`,
   `DisableDefault`, `DisableGym`; new `Vocabulary` type carried
   on `Request`; `Validate(plan, vocab)` checks type, methodology
   and flags against the vocabulary when present, naming the
   valid set; `systemPrompt(vocab)` enumerates the vocabulary and
   the boolean fields, flags declared exercise-only.
2. `lifecycle/actor/provider.go`: prompt and `parsePlan` take the
   request vocabulary; the existing two-correction loop repairs
   vocabulary errors unchanged.
3. `lifecycle/actor/stub.go`: validates against the request
   vocabulary; sets `with_partner` on one train day when the
   profile has a partner.
4. `lifecycle/engine/engine.go`: sorted vocabulary from the
   loaded catalog into every actor request; `ErrTypeUnavailable`
   and `ErrFlagUnavailable` sentinels; `trainDay` builds the
   request from the intention booleans (partner gated on profile
   availability, recorded when asked but unavailable), re-plans
   at most twice on availability errors relaxing one dimension
   in the declared order, records `re-plan` events and diary
   notes; identical `ErrGeneration` retry unchanged.
5. `lifecycle/vigor/vigor.go`: `generationError` maps the typed
   service availability errors to the engine sentinels via
   `errors.As`; seed loads the exercise catalog from the
   knowledge database for the plan fixture; `planDays` builds
   duration-scaled main/accessory/finisher sections with
   same-primary-muscle OR alternatives and warmup/cooldown
   unless skipped, with a duration estimate mirroring backend
   work/rest semantics.
6. Tests: actor vocabulary regression (partner flag rejected,
   booleans accepted) against the real knowledge catalog; prompt
   enumeration; stub partner day; engine re-plan fixture (typed
   error once, second request type-free, methodology kept,
   events and diary carry the correction), flag re-plan and
   re-plan exhaustion; partner/disable plumbing; adapter error
   mapping; plan fixture duration in band with alternatives and
   warmup/cooldown, skip-profile form.
7. Formatters, lint, coverage at least 90% on touched surfaces
   (lifecycle module gate), one signed commit, PR stacked on
   `feat/069-opener-missing-weight` unless it has merged, CI
   green on the exact head. No merge, no deploy, no lifecycle
   rerun in this cycle.
