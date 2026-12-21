# Cycle 026 — plan

Status: RATIFIED 2026-12-21. The repository owner ratified
Q-001 to Q-011 as proposed, with no amendments.

## Decisions proposed in this plan

- Rewrite only the 893 cue carriers. The 599 instructions-only
  exercises keep their text. Every record loses the `cues` key.
- LLM-only rewrite via Limen with a template-fit check. Every cue
  item is folded or dropped with a ledger reason. No human review,
  per the cycle 024 precedent. A judged sample checks invention.
- Merged instructions stay a step list in movement order, at or
  under 700 chars and 4–8 steps. The boilerplate repeat step may
  drop. No verbatim cue triple at the tail.
- The SELECT_EXERCISES cues segment drops with no replacement.
  The grid is the test. A derived excerpt is a follow-up only on
  a named-cause regression.
- Historical snapshots are not backfilled. The orphan DB column
  stays. No manual live migration in this cycle.
- Catalog, knowledge and backend deploy together. Embeddings
  regenerate at knowledge bootstrap. The grid re-anchors after.

## Phases

### Phase 0 — Anchor and evidence

Record before numbers in the spec: post-025 grid mean 86.75,
rejects 0, first-round judge blocks 49/400, copy-truth first 26.
Record consumer map and catalog analysis outcomes. No code
changes. The owner ratifies Q-001 to Q-011.

### Phase 1 — Rewrite script and ledger

Resumable per-exercise rewrite script under `knowledge/scripts/`,
run by hand via Limen, never in CI. Prompt: fold fitting cue
content into the step it constrains, drop non-fitting cues with a
reason, drop the boilerplate repeat step, keep movement order.
Automatic per-exercise checks: length cap, step band, no verbatim
tail append, cue content-word accounting against the ledger.
Output: rewritten catalog records plus the keep/drop ledger for
all 2,678 cue items. Judged sample for invented technique claims.

### Phase 2 — Field removal

Delete `Cues` from the Go model. Remove the selection
parenthetical segment and its system-prompt line; regenerate
quicktemplate. Regenerate Dart models by the `go generate` chain.
Rewrite the exercise modal to a single numbered list; delete tab
machinery. Remove the `cues` l10n key from all 10 ARB files and
regenerate localizations. Update test fixtures and fake-DB column
lists. Add the raw-JSON catalog guard: no `cues` key, instructions
non-empty for all 1,492 records.

### Phase 3 — Targeted validation

Wrong-template guidance absent from modal payload, selection
prompt and embedding text, on the known cases. Merged content
present in `GenExercise` text. Catalog guard green. Ledger
complete. Retrieval shortlist overlap before/after on a fixed
query set, reported.

### Phase 4 — Grid non-regression and converge

Grid 400 against the post-025 anchor 86.75, floors held,
C1–C10/V1–V4 adherence held, silent wins 0, judge blocks and
copy-truth without unexplained regression. Coverage at or above
90% per package. Deviations recorded in the spec. One signed
commit, branch CI green on the exact head, then the pull request.
Re-anchor the grid after merge and deploy.
