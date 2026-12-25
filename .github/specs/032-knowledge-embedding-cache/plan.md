# Cycle 032 plan: knowledge image build trigger

Status: owner decisions of 2026-12-26. No embedding cache.
The knowledge image builds only on `knowledge/features/**`
pushes, branch and master alike, plus manual dispatch.

## Approach

Change one job output in `push.yml` and nothing else. The
`changes` job already runs a paths filter; the knowledge
output stops taking the master force and takes a single
features path instead of the broad knowledge and backend
paths. A `workflow_dispatch` event forces the output, so a
human can always rebuild the image by hand.

## Changes

- `push.yml`, `changes` job outputs: the knowledge output
  is the paths filter result or a `workflow_dispatch`
  event. The `go`, `app`, and `cockpit` outputs do not
  change.
- `push.yml`, paths filter: the knowledge filter is
  `knowledge/features/**` only. The base is the
  merge-base with master on branch pushes and
  `github.event.before` on master pushes, because the
  merge-base diff on master is empty.
- Comments in the `changes` job state the rule and the
  reason: a merge that touches no feature keeps the
  current image instead of re-embedding the catalog.

No code, no Dockerfile, no bootstrap change. The image
content is byte-identical for a given tree; only the
decision to build it changes.

## Verification

- Branch CI on the exact head: `knowledge-docker`
  skipped, because this cycle touches no feature file;
  every other job green. The skip proves FR-1 and FR-2.
- After merge, the first features-changing build and one
  manual dispatch prove FR-3 and the build path. Both
  are owner-gated observations, recorded in the pull
  request.
- Spend watch over the first week after merge on the
  OpenRouter chart: embedding spend only on
  features-changing builds.

## Rollout

One pull request, one signed commit, spec and
implementation together. Branch CI green on the exact
head before opening. Merge and deploy on the owner word.
The merge itself builds no knowledge image, because it
touches no feature file; the current image stays live.
