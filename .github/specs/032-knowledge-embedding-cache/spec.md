# Cycle 032: knowledge image build trigger

**Feature Branch**: `feat/032-embedding-cache`

**Created**: 2026-12-25

**Status**: RATIFIED, amended by owner decision 2026-12-26.
The owner rejected the embedding cache entirely. The whole
fix is the trigger: the knowledge image builds only when a
push touches `knowledge/features/**`, on branch and master
pushes alike, plus a manual `workflow_dispatch` launch.

**Input**: owner report of 25/12/2026: embedding spend on
the OpenRouter token named vigor is too high. The owner
asked whether the integration tests cause the spend. The
investigation below answers no and names the real cause.
On 26/12/2026 the owner set the fix shape: filter the
knowledge image build with a path filter on the knowledge
features, on every push type, and allow a manual launch.
No embedding cache.

## Context

Master is `392e4021`. The knowledge image carries a
pre-bootstrapped PostgreSQL database as `init.sql`. The
image build runs the knowledge bootstrap, and the bootstrap
embeds the whole catalog through OpenRouter
(`google/gemini-embedding-001`, 768 dimensions, $0.15 per
million input tokens). Cycle 027 (21/12/2026) made the
embedding texts per exercise and per language, ten
languages in total. One uncached build embeds about 2M
tokens, about $0.30. The hypothesis under test: the spend
is a build artifact cost, not a product runtime cost, and
building the image only when its feature data changes
removes nearly all of it, with no new machinery.

## Investigation

Findings on master `392e4021`, measured 25/12/2026:

- **The spend.** Embedding spend on the vigor token:
  $1.84 on 21/12, about $2.6 on 22/12, about $2.9 on
  23/12, about $1.25 by the afternoon of 25/12. Before
  21/12 the daily embedding spend was cents. The step
  coincides with cycle 027, not with any runtime change.
- **Not the integration tests.** The local integration
  suites load the knowledge core from the shipped JSON
  fixture and rank facts deterministically, without
  embedding. Reasoning runs on Limen. Jev is the only
  OpenRouter tier in those runs, and Jev is the small
  slice of the same chart ($0.395 on 21/12).
- **Not the production runtime.** A generation embeds
  short query texts only: the profile text, prompt
  mentions, movements, favorites. Even one hundred
  generations a day cost cents. Production never
  re-embeds the catalog; the vectors arrive inside the
  knowledge image.
- **The bootstrap embeds everything, every time.** Six
  bootstrap steps embed their full text set: exercises,
  equipment, goals, modifiers, facts, and alias
  embeddings. The text set is about 17,400 unique texts:
  14,110 exercise-language texts (1,411 exercises, ten
  languages), the alias forms, and the small
  vocabularies. The only reuse today is the Docker layer
  cache, which is all-or-nothing: a changed bootstrap
  binary or a changed feature file re-embeds the whole
  catalog.
- **The triggers overbuild.** In `push.yml` the `changes`
  job forces every output to true on master pushes,
  knowledge included, whatever the push changed. On
  branches the knowledge filter covers `knowledge/**`
  and three backend packages. A documentation merge, an
  app fix, or a backend-only amend all rebuild the
  knowledge image and re-embed the catalog.
- **The build count matches the spend.** The
  `knowledge-docker` job ran 17 times on 21/12, 11 times
  on 22/12, 14 times on 23/12, and 3 times by the
  afternoon of 25/12. Layer cache hits explain why the
  daily spend is less than builds times $0.30, and why
  it is not zero.
- **The image content is the features.** What a user
  sees from the knowledge image is the feature data:
  exercises, translations, aliases, equipment, goals,
  modifiers, facts, animations, stills. All of it lives
  under `knowledge/features/`. A push that touches no
  feature file cannot change the served data. It can
  only change the bootstrap code that loads the data.

## Verdict

Build the trigger, nothing else. The cause is proven:
the spend is the count of knowledge image builds times
one full catalog embed. The fix removes the builds that
cannot change the served data. An embedding cache was
designed and rejected by the owner on 26/12/2026: the
cache machinery, its file format, its persistence, and
its failure modes cost more complexity than the residual
spend is worth once the trigger is honest. A features
change still pays one full embed, about $0.30, and that
is accepted. Stub embeddings on branches stay rejected:
a branch that changes features must prove the image
builds before merge.

## Scope

In scope:

- The `knowledge-docker` trigger in `push.yml`: a path
  filter on `knowledge/features/**`, identical on branch
  and master pushes, no master force.
- A manual `workflow_dispatch` launch that forces the
  knowledge build.

Out of scope:

- Any embedding cache, in the bootstrap or in CI.
- The bootstrap, the Dockerfile, the embedding model,
  the dimensions, and the embedding text composition.
  The image content does not change.
- The runtime query embedding path.
- The other master-forced jobs (`go`, `app`, `cockpit`).
  They cost CI minutes, not provider spend.

## Functional requirements

- **FR-1** The `changes` job sets the knowledge output
  from one path filter only: `knowledge/features/**`.
  The filter is identical on branch pushes and master
  pushes.
- **FR-2** No master force applies to the knowledge
  output. A master push that touches no feature file
  skips `knowledge-docker`, and the deploy keeps the
  current knowledge image.
- **FR-3** A `workflow_dispatch` run forces the
  knowledge output to true, whatever the diff. The
  manual launch is the escape hatch for a change that
  touches only bootstrap code or the Dockerfile.
- **FR-4** The paths-filter base is the merge-base with
  master on branch pushes, and the previous master head
  (`github.event.before`) on master pushes. On a master
  push the merge-base is HEAD itself and the diff is
  empty, so the previous head gives the real diff of
  the push.
- **FR-5** Nothing else in `push.yml` changes. The
  `go`, `app`, and `cockpit` outputs keep their current
  filters and their master force. The `knowledge-docker`
  job keeps its steps, tags, build arguments, and
  secret.
- **FR-6** No code changes. The bootstrap, the
  Dockerfile, and the backend stay byte-identical to
  master.

## Validation bar

- This cycle push touches no feature file, so its CI
  run skips `knowledge-docker` and every other job is
  green. The skip is the trigger proof, at zero
  embedding spend.
- A branch push that touches `knowledge/features/**`
  runs `knowledge-docker` as today, one full embed.
  The first such build after merge is the live proof.
- A manual `workflow_dispatch` run builds the knowledge
  image. The owner launches it once after merge, or
  accepts the first features build as the proof.
- Spend expectation: embedding spend occurs only on
  features-changing builds, about one cold embed each,
  plus the small runtime query slice. The owner reads
  the number on the same OpenRouter chart that raised
  the report, over the first week after merge.
- No eval grid rerun: no vector, text, or code changes.

## Risks

- **Bootstrap-code-only changes wait.** A change to the
  bootstrap, the Dockerfile, or the backend packages
  the bootstrap imports does not rebuild the image. It
  ships at the next features change or at a manual
  dispatch. The owner accepted this on 26/12/2026: the
  served data is the features, and the manual launch
  covers the urgent case. The failure mode is a stale
  loader, never stale data, and it is visible in the
  workflow run as a skipped job.
- **A features change still pays in full.** One catalog
  embed, about $0.30, per features-changing build,
  branch amends included. A catalog branch that amends
  often pays per amend. Accepted with the cache
  rejection; the weekly facts automation and catalog
  cycles are the expected payers.
- **Force-push diff base.** On a master force-push,
  `github.event.before` can name a head that no longer
  exists in the clone. The paths filter then errors or
  matches broadly. Master force-pushes are already
  forbidden by standing discipline, and a manual
  dispatch repairs any missed build.

## Owner decisions

- **2026-12-26, no embedding cache.** The cache design
  of the first draft is rejected in full. No cache
  code, no cache file, no CI persistence.
- **2026-12-26, features-only filter.** The knowledge
  image builds only when a push impacts
  `knowledge/features/**`, on every push type. No
  precise import-closure filter, no closure check.
- **2026-12-26, manual launch.** `workflow_dispatch`
  forces the build, as the escape hatch for
  bootstrap-code-only changes.
- **Rollout.** One pull request, one signed commit,
  spec and implementation together, branch CI green on
  the exact head before opening, merge and deploy on
  the owner word. Standing discipline.
