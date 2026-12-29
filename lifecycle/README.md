# Lifecycle simulation

Manual, expensive simulation of a fake user life against Vigor.
No CI workflow launches a run; CI runs the unit tests only.

## Run

Real run, from this directory, with an isolated user database and
a seeded knowledge database:

```sh
DATABASE_URL=postgres://... \
KNOWLEDGE_URL=postgres://... \
OPENAI_ENDPOINT=https://... OPENAI_MODEL=... OPENAI_TOKEN=... \
LIFECYCLE_ACTOR_ENDPOINT=https://... \
LIFECYCLE_ACTOR_MODEL=vigor_actor \
LIFECYCLE_ACTOR_TOKEN=... \
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture -length 1m -seed 42
```

The user database must be isolated. Fake-time partition
maintenance drops partitions older than fake today minus the
retention window. Never point a run at production data.

Engine proof without provisioned models, explicitly labelled in
the manifest:

```sh
go run ./cmd/lifecycle -profile experienced-hypertrophy-posture \
  -length 1m -seed 42 -actor stub -vigor fake
```

Lengths are `1w`, `1m`, `6m`, and `1y`. Output lands in
`runs/<profile>-<length>-<seed>/` unless `-out` says otherwise:
`manifest.json`, `events.jsonl`, `sessions.jsonl`, `report.md`.

## Design

Cycle 046 spec: `.github/specs/046-lifecycle-simulation/`.
The actor LLM proposes structured life intentions. The
deterministic engine validates and quantifies body, health,
fatigue, execution, and feedback. Vigor generates through the
real service paths. A deterministic oracle measures the result.
