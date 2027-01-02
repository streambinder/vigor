# Lifecycle simulation

Manual, expensive simulation of a fake user life against Vigor.
No CI workflow launches a run; CI runs the unit tests only.

## Knowledge database

The knowledge database comes from the prebuilt image, never from
a local bootstrap: embedding the catalog locally repeats paid
work the image already carries. Start the image tagged with the
launch code commit:

```sh
docker run -d --name vigor-lifecycle-knowledge \
  -e POSTGRES_PASSWORD=<local-password> \
  -p 5433:5432 \
  ghcr.io/streambinder/vigor/knowledge:<launch-code-sha>
```

The image publishes on master commits that change the knowledge
features. When the launch commit did not change knowledge, the
identical catalog is the most recent earlier knowledge tag; use
that tag and record it with the run. Point `KNOWLEDGE_URL` at the
container:

```sh
KNOWLEDGE_URL=postgres://user:<local-password>@localhost:5433/db?sslmode=disable
```

## Run

Real run, from this directory, with an isolated user database and
the knowledge container above:

```sh
DATABASE_URL=postgres://... \
KNOWLEDGE_URL=postgres://user:...@localhost:5433/db?sslmode=disable \
OPENAI_ENDPOINT=https://... OPENAI_MODEL=... OPENAI_TOKEN=... \
LIFECYCLE_ACTOR_ENDPOINT=https://... \
LIFECYCLE_ACTOR_MODEL=vigor_actor \
LIFECYCLE_ACTOR_TOKEN=... \
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture -length 1m -seed 42 -actor provider
```

`-actor provider` is the default. The actor queries the
backend provider client directly, one stateless single query
per attempt, with no conversation, memory or tools. Its
isolation is the `LIFECYCLE_ACTOR_*` configuration: a
dedicated endpoint, volatile model and token, never the
generation pool.

The user database must be isolated. Fake-time partition
maintenance drops partitions older than fake today minus the
retention window. Never point a run at production data.

Feedback submits both channels the app collects, the per-exercise
slider and the per-muscle challenge. The explicit slider-only
variant withholds the muscle challenge; the explicit
challenge-only variant withholds the per-exercise slider, so
served work stays unrated:

```sh
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture \
  -length 1m -seed 42 -feedback slider-only
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture \
  -length 1m -seed 42 -feedback challenge-only
```

Engine proof without provisioned models, explicitly labelled in
the manifest:

```sh
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture \
  -length 1m -seed 42 -actor stub -vigor fake
```

Lengths are `1w`, `1m`, `6m`, and `1y`. Output lands in
`runs/<profile>-<length>-<seed>/` unless `-out` says otherwise:
`manifest.json`, `events.jsonl`, `sessions.jsonl`, `report.md`.
Each trained day in `sessions.jsonl` carries the full served
training structure, so a finding replays offline from the
evidence alone.

## Design

Cycle 046 spec: `.github/specs/046-lifecycle-simulation/`.
Fidelity rule, cycle 051: `.github/specs/051-lifecycle-fidelity/`.
The actor LLM proposes structured life intentions. The
deterministic engine validates and quantifies body, health,
fatigue, execution, and feedback. Vigor generates through the
real service paths and the harness consumes the backend as-is:
served structure, duration, effective rest, load classes and the
feedback vocabulary are the backend's, never a second copy. A
deterministic oracle measures the result.

## Feature coverage census (permanent rule)

Every Vigor change censuses its lifecycle coverage impact
before the cycle closes. New or changed app features get
lifecycle coverage wherever an actor fits (custom gyms,
sticky and gym prompts, mobility, favorites of exercises,
equipment and modifiers, every generation variant), in the
same cycle or a declared follow-up cycle. Features without
actor fit are declared with the reason and their alternative
coverage, never silently omitted. The registry in
`coverage/registry.go` and `coverage/matrix.md` is the
record: the cycle that lands a feature flips it to enforced
there, in the same change.

The sweep gate re-derives feature counters from the
`sessions.jsonl` evidence of complete runs and fails when
an enforced feature has zero exercises:

```sh
go run ./cmd/lifecycle -coverage-check runs/<a>,runs/<b>,...
```

Pending features print with their closing cycle. A pending
feature is declared work, never covered work.

## Actor state actions (cycle 088)

The actor proposes closed-schema state edits on a day
intention (gym create/edit/delete/default, gym prompt and
modifier variants, sticky prompt, favorite exercise and
equipment add/remove, profile goals, limitations,
conditions and injury, ad hoc custom location) plus a
per-session skip warmup/cooldown toggle. The engine
validates each action against the live simulated state and
persists it through the backend service layer as-is; the
default gym is app-local state the next generation reads.
Seeded guarantee slots schedule the state exercises on
fixed simulated days in runs of at least 30 days, so
coverage never depends on actor whim. Applied actions, the
active gym and its equipment persist in `sessions.jsonl`.
Profile goals cap at the backend maximum before the actor
sees them, and aversions seed to the backend through the
limitations proxy, declared in the cycle 088 spec.

## Generation variants (cycle 089)

The actor proposes closed-schema generation variants on a
day intention (flow, refine, alternative random and
catalog swap, edit override, copy of an own training,
partner add, delete training, plan create, edit, archive
and restore, plan day choice, progress read) plus session
goals for one generation. Seeded guarantee slots schedule
every variant in runs of at least 30 days: session variants
queue on train days in a declared order, standalone
variants land on fixed simulated days, and the profile
refine and swap propensities drive bounded repeats after
the queue. A social seed partner exists for every profile,
declared in the cycle 089 spec, so partner generation and
partner add exercise the pair paths across profiles. A
plan is created mid-run for profiles without one and
archives again after the queue; the seed plan profile
keeps its cadence. Plan postpone at low readiness is an
outcome day, not a generation failure. Applied variant
actions and their metrics persist in `sessions.jsonl`.
