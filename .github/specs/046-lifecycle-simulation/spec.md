# Cycle 046: lifecycle simulation

**Feature Branch**: `feat/046-lifecycle-simulation`

**Created**: 2026-12-29

**Status**: design ratified by the owner on 2026-12-29. The owner
ordered cycle 046 started at once. This spec records the ratified
design and the implementation as built. The owner ratified the pull
request and ordered the merge on 2026-12-29.

**Input**: test Vigor over a simulated user life, from a cold start
toward advanced use, without turning the test into a fixed case
that development can fine-tune against. The run is manual and
expensive. It never runs in CI. The owner asks for a run pointwise.

## Investigation outcome (hypothesis-first)

Three hypotheses were challenged on the real code at base
`e498419d` before implementation.

First, fake time. No domain clock exists. One auth-only seam exists
in email authentication. Thirty-one explicit domain call sites read
real time: readiness, health windows and retention, recent-training
windows, rolling week, proficiency decay, progress, flow, plan,
completion stamps, profile age, history rendering, daily partition
maintenance, and two generation-internal load-state reads. GORM
auto-timestamps are the hidden path: proficiency rows carry no
explicit timestamp, so decay recency is the GORM-filled
`created_at`. The pure cores already take `now` as a parameter.
The seam therefore replaces only the places that obtain now, plus
the GORM `NowFunc` for the user database. Latency budgets, provider
timeouts, logging, and authentication stay on real time: a frozen
fake would never expire a budget, and fake-issued tokens would not
parse. Daily partition maintenance drops partitions older than
fake today minus the retention window, so a lifecycle run requires
an isolated database. This is a safety property, not a detail.

Second, the runner wiring. There is no dependency injection and no
client struct. Entrypoints are package-level functions in
`backend/service` over two package globals, `database.DB` and
`database.Knowledge`. Providers register in `init()` from
environment variables, so environment is set before process start
and one process holds one provider configuration. No `internal/`
directory blocks a separate module. The satellite-module shape
already exists twice in this repository, with a replace directive
to `../backend`. A separate root module therefore loses nothing:
every needed entrypoint is exported. Real generation needs
Postgres with pgvector for knowledge, seeded by the knowledge
bootstrap with vectors from the same embedding provider the runner
queries with, plus a user database the runner owns. No test today
boots real Postgres; unit tests use SQLite and a fake knowledge
wire driver, and integration trajectories bypass service and
database entirely.

Third, continuous integration. A new root Go module is invisible
to the pipeline today: no path filter matches it, gofumpt names
its directories, golangci-lint runs only in `backend`, and the
coverage gate runs per module with a per-package 90% floor. The
cycle adds the lifecycle module to the path filter, the formatter,
the linter, the unit-test step, the coverage gate, and Dependabot.
No workflow step launches a lifecycle run. Unit tests are hermetic:
fakes and stubs only, no provider, no database server.

Catalog facts on this base: 8 goals, 7 muscles, 14 patterns,
5 types, 9 flags, 9 methodologies, 5 load classes, 83 equipment
IDs, and 1,411 exercises with difficulty, primary and secondary
muscles, movement pattern, mechanic, type, flags, and mode. No
load-class field sits on the exercise; load class derives from
mechanic, primary muscles, and type. Profile seed IDs validate
against these catalogs at run start and in unit tests.

## Absolute principle

Knowledge stays in `knowledge/features`. Profiles, engine, and
oracle name canonical IDs only. No exercise, muscle, language, or
methodology is special-cased in engine code. Latent capacity and
recovery are explicit profile parameters; code never derives them
from gender, age, or body-composition labels. Archetypes are
generic and carry no personal data.

## Ratified design

The boundary is: the LLM proposes, the engine disposes.

- Sixteen hand-coded deterministic seed profiles, all core, no
  holdouts. Each profile declares visible Vigor data, work and life
  context, request and feedback behaviour, health-device mode,
  external load, hidden latent body, and event priors.
- An actor LLM interprets one profile. It plans one week at a time
  and reacts to material deviations. It sees only user-visible
  information: visible profile, persona brief, recent diary,
  reported sensations, readiness, served trainings, and visible
  health summaries. It never sees latent capacity, oracle results,
  event budgets, source code, or remaining run length.
- The actor returns structured intentions only. It never writes
  the database, invents raw health numbers, or evaluates itself.
- A deterministic engine validates intentions against schema,
  profile state, and event budgets; samples seeded events; emits
  health data; executes served trainings against latent capacity
  and fatigue; derives actuals, feedback, pain, and soreness;
  updates adaptation, detraining, and weight; calls Vigor through
  the real service paths; and records every proposal, decision,
  random draw, and state transition.
- A deterministic oracle measures hard invariants per session and
  longitudinal behaviour over rolling windows.

Inputs are profile, length, and seed. Length is 1 week, 1 month,
6 months, or 1 year: 7, 30, 182, and 365 simulated days. Length is
a stop condition, never actor information.

## Actor model

The actor is a dedicated Limen volatile model named
`vigor_actor`, purge delete, scoped token, infrastructure prompt, no
owner memory, no tools. It does not reuse the scratch, main, or
generation models. Provisioning that model and its vaulted token
is a separate step for the owner. This cycle implements the actor
client configured by environment — endpoint, model, token — and
fails loud when unconfigured. Actor output is schema-validated;
invalid output gets at most two correction attempts naming the
schema error, then the run fails loud. A deterministic stub actor
exists for unit tests and for proving the engine without the
provisioned model. The stub is explicit in the manifest and is
never a fallback.

## Latent body model

State per profile: capacity 0–100 per canonical muscle group,
skill 0–100 per movement pattern, fatigue and soreness 0–100 per
muscle group, load anchors per load class, and bodyweight
reference performance. Exercise demand comes only from canonical
metadata and the served dose. The demand to effective-capacity
ratio drives completion, actuals, muscle challenge, and
abandonment. Joint pain samples when joint stress exceeds the
profile threshold; reporting traits decide whether it reaches
feedback. Fatigue decays with the profile half-life, modified by
sleep, illness, stress, and external load. Soreness peaks later
than fatigue and drives still-sore declarations. Adaptation moves
capacity and load anchors toward a ceiling under recoverable
stimulus; skill grows with successful exposures; detraining decays
toward a floor during absence.

## Event budgets

Events are sampled, not scripted. Base rates per 30 simulated days
before the profile multiplier: poor-sleep night 4.0, life-stress
period 2.0, schedule disruption 2.0, equipment unavailable 1.0,
health-device gap 1.0, travel 0.5, pain flare 0.5, illness 0.35,
incident or injury 0.08, goal or profile change 0.05, gym or
equipment change 0.03, major life change 0.02. Hard external
sessions follow the profile calendar. Caps and cooldowns bound
each class. Coverage floors keep short runs informative: one month
guarantees a poor-sleep night, a schedule disruption, and one of
travel, equipment unavailable, or hard external session; six
months adds illness or pain flare and travel; one year adds one of
injury, goal change, gym change, or major life change. Coverage
events land in seeded windows, never on fixed dates. A floor that
cannot be placed without breaking a cooldown records the miss.

## Repository shape

All simulation code lives in `lifecycle/` at the repository root,
a separate Go module with a replace directive to `../backend`.
Packages: `profiles`, `actor`, `athlete`, `health`, `engine`,
`oracle`, `report`, `vigor`, and `cmd/lifecycle`. Run output
lives in `lifecycle/runs/`, gitignored. The only production-code
seam is the domain clock in `backend/clock`, additive and
behaviour-preserving by default: unset, it returns real time.

## Report

Markdown first, machine-readable evidence beside it. Each run
directory holds `manifest.json`, `events.jsonl`, `sessions.jsonl`,
and `report.md`, with trajectory references per generated
training. No HTML in this cycle. Resume and extension land after
the pilot, not in this cycle; the manifest and evidence written
now carry the state record that work needs.

## Pilot acceptance

The first target is the experienced hypertrophy and posture
profile for one month. It proves fake time controls date-sensitive
decisions, a plausible non-ideal actor month without raw state
writes, internally consistent health, execution, feedback, and
adaptation, report signal, and measured runtime, cost, and failure
behaviour. Until the actor model is provisioned, the engine proof
runs with the stub actor and a fake Vigor adapter, labelled as
such in the manifest; no pilot result is faked. That proof ran on
2026-12-29: one simulated month, 18 sessions, 0 oracle anomalies,
manifest labelled actor stub and Vigor fake. It proves engine
mechanics only. The real pilot still needs the provisioned actor
model, an isolated user database, and a seeded knowledge
database.

## Migration

None. No schema change. The clock seam is additive; production
behaviour is unchanged while no fake is installed.

## Open decisions for the owner

- Provision the dedicated actor model and token in the fleet
  configuration, then run the real one-month pilot.
- Resume and extension after the pilot signal is reviewed.

## Out of scope

- Running any lifecycle simulation in CI.
- HTML reporting.
- Resume and extension in this cycle.
- Production data writes of any kind.
