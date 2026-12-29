# Cycle 046 plan: lifecycle simulation

1. Add `backend/clock`: real time by default, installable fake,
   concurrent-safe. Switch the 31 domain call sites and the user
   database GORM `NowFunc`. Keep latency, provider, logging, and
   authentication time real.
2. Create the `lifecycle/` module with replace to `../backend`.
   Encode the sixteen seed profiles as typed Go data. Validate
   every canonical ID against `knowledge/features` and the
   exercise catalog.
3. Implement the actor client: environment-configured Limen
   endpoint, model, and token; structured weekly intentions;
   schema validation with at most two named-error corrections,
   then fail loud. Add the explicit deterministic stub actor.
4. Implement the latent athlete: demand from canonical metadata
   and served dose, execution actuals, challenge, joint pain,
   fatigue, soreness, adaptation, detraining, skill growth.
5. Implement the health generator: baselines, variability,
   missingness, sync delay, pre-roll, external sessions, weight
   trend, device modes including disconnected.
6. Implement the engine: seeded streams per subsystem and day,
   event budgets with caps, cooldowns, and coverage floors,
   weekly actor loop, day stepping on the fake clock, evidence
   recording of proposals, decisions, and draws.
7. Implement the Vigor adapter over the real service paths: user,
   profile, gyms, health sync, readiness, generation, completion
   with feedback, plan, partner. Add the explicit fake adapter
   for hermetic tests and the stub proof.
8. Implement the oracle and the report writer: manifest, events,
   sessions, Markdown report, trajectory references.
9. Wire CI for the lifecycle module unit tests only: path filter,
   gofumpt, golangci-lint, test step, per-package coverage gate,
   Dependabot. No workflow step launches a run. Gitignore
   `lifecycle/runs/` and the built binary.
10. Prove the engine with the stub actor and fake adapter for one
    simulated month; record exact commands and output. State what
    blocks the real pilot. Branch CI green on the exact head
    before the PR; one signed commit, spec and implementation
    together.
