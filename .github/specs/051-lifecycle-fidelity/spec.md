# Cycle 051: lifecycle fidelity

**Feature Branch**: `feat/051-lifecycle-fidelity`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The owner ordered
the merge of this cycle and the opening of the slider-only
progression cycle after it.

**Input**: the one-month lifecycle pilot produced findings the
harness itself manufactured. The owner ordered a fidelity cycle
before any further run: the harness uses the Vigor backend as-is
wherever possible, carries no product logic of its own, and
minimizes its false-positive surface. Duplicated product
semantics inside the lifecycle module are defects to remove, not
to fix in place. A slider-only progression scenario is a later
cycle; this cycle only makes the variant explicit and selectable.

## Investigation outcome (hypothesis-first)

The pilot evidence confirms the harness, not the product, owns
three classes of finding.

First, duration. The adapter flattened each served training into
activities and kept only the activity rest. The block rest, which
carries the rest between straight sets, was discarded. The oracle
then measured work plus activity rest with its own formula, three
seconds per repetition. Served sessions requested at 50 to 60
minutes read as 14 to 16 minutes on the days the program used
straight sets with block rest. The athlete consumed the same
flattened rest, so its density model saw zero-rest work where the
served program declared long rests. The backend already owns the
served duration: `Training.CalculateDuration` builds the same
intervals the app plays, with rest merging, block-rest preference
at the end of a repeat, routine rests, and the methodology
routing for timed formats. No lifecycle formula can stay equal to
it by maintenance.

Second, feedback. The engine submitted the per-muscle challenge
and an empty per-exercise feedback map. The real app collects
both channels at completion: a difficulty slider per unique work
exercise, defaulting to `ok` and always sent, keyed by exercise ID
with the backend vocabulary `impossible`, `too_hard`, `ok`,
`easy`, `too_easy`; and the per-muscle challenge over trained
primary muscles, neutral by default, deviation only. A harness
that sends one channel measures a progression loop no user
produces. The actuals shape also drifted: the harness sent every
activity including warmup and cooldown, with full performed
values; the app records work activities only and only the fields
that deviate from the prescription, plus the skipped flag.

Third, knowledge provenance. Run instructions left the knowledge
database source open, and a local bootstrap embeds the catalog
again at paid cost. The prebuilt knowledge image already carries
the embedded catalog for a master commit. A run must start from
that image at the launch code, never from a local embedding
bootstrap.

The audit found more duplicated semantics on the same surface:

- The compound rest floor summed activity rest plus block rest.
  The interval semantics prefer the block rest at the end of a
  repeat and never sum the two. The floor and the served duration
  disagreed about the same rest.
- The athlete derived the load class from mechanic, muscles and
  type with hardcoded muscle sets. The backend already matches
  declared load classes over canonical traits, and the classes
  themselves are knowledge data.
- The athlete scaled demand by a hardcoded methodology density
  table. With the effective rest interval served as-is, the
  table double-counts density and names methodologies in code.
- The muscle vocabulary was copied into the profiles package.
  The backend owns the canonical groups.
- Joint pain could report a site outside the canonical muscle
  groups, which the completion path rejects.

## Design

- The served training travels as-is. The adapter returns the full
  backend training structure beside the flattened activities the
  latent model consumes. The oracle measures duration with
  `Training.CalculateDuration` on that structure. No lifecycle
  duration formula remains.
- Effective rest has one source in the backend model.
  `Block.EffectiveRestAfter` states the rest that follows one
  activity occurrence: the block rest at the end of a repeat when
  declared, else the activity rest; the activity rest inside a
  repeat. `Block.EffectiveInterval` states the seconds between
  the end of one set and the start of the next set of the same
  activity in the block rotation, other stations included. The
  duration builder, the compound rest floor, the judge note and
  the lifecycle adapter all read these accessors. The work
  seconds of one set come from the same backend accessor the
  duration builder uses.
- The flattened activity carries backend-derived values only:
  work seconds, effective rest after the occurrence, effective
  interval, and the canonical load-class ID matched by the
  backend over the declared classes. The athlete density reads
  the effective interval. The load anchor reads the declared
  class ID. No methodology table remains.
- Feedback fidelity: the athlete rates every unique work
  exercise from its execution, in the backend vocabulary, with
  the app default of `ok` when the simulated user does not engage
  the slider. The engine submits both channels by default. An
  explicit slider-only variant (`-feedback slider-only`) submits
  the per-exercise slider and withholds the muscle challenge;
  the manifest records the variant. Actuals follow the app
  shape: work activities only, deviation fields only, skipped
  flag. Challenge and joint-pain values pass only in the
  canonical muscle vocabulary.
- Replay: `sessions.jsonl` persists the full served training
  structure per trained day, so a finding replays offline from
  the evidence alone. The generation trajectory and user linkage
  do not ride along; the structure is the evidence.
- Knowledge provenance: the run documentation starts the
  knowledge database from the prebuilt image tagged with the
  launch code commit and removes local bootstrap instructions.
  Embedding the catalog locally is never a run step.

## What remains lifecycle-owned, and why

- The latent profile and body model: capacity, skill, fatigue,
  soreness, load anchors, demand ratio, completion, adaptation.
  No backend equivalent exists; this is the simulated user.
- The actor and the event budgets: life intentions and their
  seeded allowances. The product has no life to propose.
- The health generator: simulated sleep, recovery and sessions
  fed through the real sync path.
- Longitudinal metrics and oracle invariants: favorite
  retention, muscle set counts, challenge rates, readiness
  coherence, unmixed work type, equipment servability, phase
  presence. These measure the served structure; they do not
  re-derive it. Their inputs are backend values.
- The translation from latent execution to the two feedback
  channels: the vocabulary and shape are the app's, the rating
  thresholds are the latent model's.

## Absolute principle

Knowledge stays in `knowledge/features`. Code reads canonical
metadata only. No exercise, muscle, language or methodology is
named in lifecycle code. Where the backend or the app already
states a semantic, the harness calls it or mirrors its shape
exactly; it never maintains a second copy.

## Open decisions for the owner

- The knowledge image tag exists only for master commits that
  changed the knowledge features. When the launch commit did not
  change knowledge, the identical catalog is the most recent
  earlier knowledge tag. The documentation states both; a
  dispatch that publishes an image per launch commit is the
  alternative.
- The compound rest floor now counts rotation work at the
  backend work seconds per repetition instead of its former
  private estimate, and a single-station deficit lands on the
  rest that is effective. Both follow the single source; the
  floor values in knowledge are unchanged.
- Sessions evidence grows by one full training structure per
  trained day. The alternative is a sidecar file per session;
  one JSONL stream keeps replay tooling trivial.

## Out of scope

- The slider-only progression scenario itself (cycle A): this
  cycle only adds the explicit variant switch.
- Under-challenge, work-type and favorite-retention findings
  from the pilot: they are re-measured after fidelity lands.
- Resume or extension of simulation runs.
- Any paid run. Acceptance is fixture-based.
