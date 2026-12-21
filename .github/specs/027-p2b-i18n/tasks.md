# Cycle 027 — tasks

Status: RATIFIED 2026-12-21 with amendments (all languages in
cycle, still/motion colocation, no human sample, aliases
split per language, embeddings include translations). See
spec.md status block. This list is the amended design.

## Phase 0 — Anchor, evidence, feasibility

- [x] Verify spec number 027 is free on `origin/master`
- [x] Consumer map: loader, snapshot, DAG, judge, embedding,
      aliases, stills, animations, models, app, Docker, ADR 0009
- [x] Data analysis: translatable volume, translation sizing,
      human-control options, vocabulary, fallback, repository shape
- [x] Alternatives: single-file overlay, DB table as source,
      data-only split, full colocation
- [x] The repository owner ratifies Q-001 to Q-012, with
      amendments recorded
- [x] Feasibility: alias split classification, still/motion
      move paths, recipe discovery, Limen batch/concurrency
      throughput probe, per-language embedding shape
- [x] Record before numbers: grid anchor, judge blocks,
      copy-truth, pinning, non-English search and retrieval
      baselines

## Phase 1 — Split, media move, loader

- [x] Mechanical split into `exercises/<exercise-id>/en.json`, aliases
      classified into per-language overlay stubs, IDs and
      records unchanged, count 1,492 verified
- [x] Stills move to `exercises/<exercise-id>/still/`, recipes to
      `exercises/<exercise-id>/motion/<module>.py`, `git mv`, bytes
      unchanged; new ADR supersedes ADR 0009 path, amends
      ADR 0002 discovery
- [x] Loader walks folders; overlay validation (fields, ID,
      unknown keys); raw-JSON guard over folders and overlays
- [x] Derived `exercise_translations` table, bootstrap writer;
      stills bootstrap reads exercise folders, blob_id same
- [x] Animation discovery reads `motion/`; biome exclusion
      extended to `exercises/**`; Dockerfile adapted
- [x] English behaviour byte-equal: rows, English snapshots

## Phase 2 — Translation, all nine languages

- [x] Batch/concurrency throughput probe on Limen gates the
      schedule
- [x] Glossary per language before names; no human sample
- [x] Batched translation from tooling outside the repository: it,
      es, fr, de, pt, ru, zh, ja, ko complete, at least 95%
      coverage per language, target 100%
- [x] Deterministic checks on every item; judged sample per
      language; ledger per exercise-language in the spec folder
- [x] Overlays carry per-field English source hash

## Phase 3 — Localization, vocabulary, embeddings

- [x] Backend profile-language to ISO code map
- [x] Snapshot localization at generation, refine, shuffle,
      flow; per-field English fallback; step mismatch discards
      the instructions overlay
- [x] `aliases` column derived from overlay names, per-language
      aliases and English name; matching consumers unchanged
- [x] Pinning and non-English name search parity measured
      against baseline
- [x] Per-language embedding rows, unique (exercise_id, lang);
      retrieval best-row deduplication; keyword rank on
      per-language text
- [x] Non-English retrieval measured before/after; English
      retrieval not regressed

## Phase 4 — Validation and converge

- [x] Targeted checks per R10: fallback, localized snapshot
      (Italian and one non-Latin), search sample, pinning
      parity, guard, counts, still/motion resolution, coverage
      per language
- [x] English grid 400 against the anchor; non-English subset
      within 5 points; floors, adherence, silent wins, judge
      blocks and copy-truth without unexplained regression
- [x] Coverage at or above 90% per touched package; app suite
      green; deviations recorded in the spec converge section
- [x] One signed commit, branch CI green on the exact head,
      pull request opened
- [ ] Grid re-anchored after merge/deploy
