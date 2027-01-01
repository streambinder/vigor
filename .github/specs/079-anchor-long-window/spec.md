# Cycle 079: anchor long window

**Feature Branch**: `feat/079-anchor-long-window`

**Created**: 2027-01-01

**Status**: draft, ratification by the owner pending. Merge and
deploy stay with the owner. The parameters marked ratification
below are the decisions this draft asks the owner to ratify.

**Input**: owner decision of 2027-01-01: take X previous
sessions no matter what, maybe with time decay. An outdated
clue is better than no clue.

## Investigation outcome (hypothesis-first)

The load anchor is the last performed dose of an exercise,
with its latest rating, reduced flag, and impossible count
(`pipeline.LoadAnchor`). Extraction reads the recent window
only: completed trainings newer than 14 days, at most 5. The
same window feeds the history prompt state, the per-muscle
challenge and joint-pain signals, and the recency exclusion
that keeps a non-favorite exercise out of the retrieval pool
for 14 days. Load state reads 72 hours. The plan path is the
one exception: 90 days, at most 60 rows. No anchor field
carries age.

The recency exclusion and the anchor window are the same
14 days. A non-favorite exercise re-enters the pool exactly
when its anchor dies. It then restarts from a similar-exercise
prior at the declared fraction, and the chain decays. Novel
exercises are 62-97% of served work in the lifecycle sweep.
No sweep profile has an absence over 14 days, so the return
after weeks is uncovered: the first session back prices every
returning exercise as novel.

The hypothesis holds. The fix is a long anchor window with
decay, not a wider recent window: history state, challenge,
joint pain, and load state stay recent.

## Parameters for ratification

- X = 24 previous completed sessions, no age limit, for
  anchor, rating, and avoid extraction only.
- Decay factor = max(0.65, exp(-age_days / 700)). Reference
  points: 14 days 0.98, 28 days 0.96, 90 days 0.88,
  180 days 0.77, floor 0.65 from about 300 days.
- A rating older than 90 days degrades to unrated. Impossible
  and too-hard counts read only ratings at most 90 days old,
  so the avoid list expires at 90 days.
- Recency exemption: an exercise with a performed anchor and
  a fresh challenge 0 on a primary muscle leaves the recency
  exclusion, so a barely challenged muscle can repeat the
  anchored exercise and progress it. Contraindications, the
  avoid list, and rest still win downstream.
- The plan path keeps its 90-day, 60-row window and shares
  the decay arithmetic through the common extraction.

## Scope

- Service: load the last 24 completed sessions with feedback
  as the anchor window, beside the recent window. History
  prompt state, challenge, joint pain, load state, and weekly
  series keep the recent window unchanged.
- Extraction: each anchor records `AgeDays` and
  `DecayFactor`. Age is whole days since the performed dose,
  or since the rating or proposal when nothing was performed.
  A missing timestamp proves no staleness and ages zero.
- Pricing: decay scales the anchored weight target, rounded
  to the class granularity, and the bodyweight repetition
  target, floored at the rep-range minimum. The similar
  prior and the bodyweight-fraction prior do not decay; the
  prior only gains the longer clue set.
- Provenance: each priced anchor target records the anchor
  age, the decay factor, and the pre-decay weight, so a later
  demand cycle can tell a decayed serve from a capability
  drop and no silent ratchet forms. `price_load` returns the
  same fields, kind `anchor` included.
- Prompt: an anchor older than 14 days is named with its age
  and decay in the selection and load notes and in the
  harness context. A stale clue never presents as fresh.
  Copy facts name decay only when it is material, over 5%.
- Knowledge is untouched. No re-embed. No domain hardcoding:
  the constants are time arithmetic, not exercise or language
  data.

## Acceptance

- Single-generation regression: the last session 60 days ago
  anchored at 100 kg prices about 92 kg with age provenance,
  kind `anchor`, never `prior`. An avoid older than 90 days
  expires. A rating older than 90 days degrades to unrated.
  A recent anchor prices unchanged within class rounding.
  The recency exemption admits an anchored challenge-0
  exercise and refuses a contraindicated or avoided one.
- Lifecycle: no absence variant exists in the infrastructure
  (no gap mechanism, no length between 1 month and 6 months,
  no seeded training history), and building one is a new
  surface, not a variant. The multi-session fixture covers
  the return. Rerun experienced, advanced, and endurance,
  1 month, seed 42, challenge-only, suffix `_079`: complete,
  demand within 0.03 of the sweep.
- Unit coverage at least 90% on touched surfaces. Branch CI
  green on the exact head before the pull request opens.
