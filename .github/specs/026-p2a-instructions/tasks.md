# Cycle 026 — tasks

Status: RATIFIED 2026-12-21. The repository owner ratified
Q-001 to Q-011 as proposed, with no amendments.

## Phase 0 — Anchor and evidence

- [x] Verify spec number 026 is free on `origin/master`
- [x] Consumer map: app, embedding, selection, copy, judge,
      bootstrap, codegen, snapshots, tests
- [x] Catalog analysis: counts, lengths, overlap, duplication,
      hand sample, rewrite workload
- [x] Record before numbers in the spec: grid anchor, judge
      blocks, copy-truth findings
- [x] The repository owner ratifies Q-001 to Q-011, with
      amendments recorded

## Phase 1 — Rewrite script and ledger

- [x] Resumable rewrite script under `knowledge/scripts/`, one
      exercise per Limen call, run by hand, never in CI
- [x] Fit-check prompt: fold fitting cues, drop non-fitting with
      reason, drop boilerplate repeat step, keep movement order
- [x] Automatic checks: length cap, step band, no verbatim tail
      append, cue content-word accounting
- [x] Rewrite the 893 cue carriers; ledger covers all 2,678 cue
      items with folded/dropped disposition
- [x] Judged sample for invented technique claims

## Phase 2 — Field removal

- [x] Delete `cues` key from all 1,492 catalog records
- [x] Delete `Cues` from the Go model
- [x] Remove selection parenthetical cues segment and system
      prompt line; regenerate quicktemplate
- [x] Regenerate Dart models by codegen
- [x] Exercise modal: single numbered list, tab machinery deleted
- [x] Remove `cues` l10n key from all 10 ARB files; regenerate
      localizations
- [x] Test fixtures and fake-DB column lists updated
- [x] Raw-JSON catalog guard: no `cues` key, instructions
      non-empty for all

## Phase 3 — Targeted validation

- [x] Wrong-template guidance absent from modal payload,
      selection prompt and embedding text
- [x] Merged content present in embedding text
- [x] Catalog guard green; ledger complete
- [x] Retrieval shortlist overlap before/after reported

## Phase 4 — Grid non-regression and converge

- [x] Grid 400 vs post-025 anchor 86.75, floors held
- [x] Judge blocks and copy-truth without unexplained regression
- [x] Coverage at or above 90% per package
- [x] Deviations recorded in the spec (converge)
- [x] One signed commit, branch CI green on the exact head, then
      the pull request
