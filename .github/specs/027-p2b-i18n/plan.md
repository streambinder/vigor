# Cycle 027 — plan

Status: RATIFIED 2026-12-21 with amendments (all languages in
cycle, still/motion colocation, no human sample, aliases
split per language, embeddings include translations). See
spec.md status block. This plan is the amended design.

## Decisions

- One folder per exercise: `en.json` full record minus aliases,
  overlays `<lang>.json` with name, instructions, per-language
  aliases and source hash. All nine overlays ship complete.
- Media colocates: `still/female.webp` + `still/male.webp`,
  `motion/<module>.py` for the 36 recipe exercises. Shared
  machinery and the shared model stay. A new ADR supersedes
  ADR 0009's path and amends ADR 0002 discovery; blob table,
  blob_id and backend/app contracts unchanged.
- LLM translation via Limen, batched, tooling outside the
  repository. No human sample. Glossary per language,
  deterministic checks on every item, judged sample per
  language, ledger per exercise-language.
- Legacy aliases split per language into the overlays (fixed
  order on 1,181 exercises, script and LLM classification for
  the rest). The `aliases` column is derived at bootstrap as
  the union of names and per-language aliases.
- Embeddings per exercise-language, unique (exercise_id, lang),
  retrieval deduplicates best row per exercise, keyword rank on
  the same text. Non-English retrieval measured before/after.
- Loader walks folders, guard raw-JSON extended, translations
  land in an image-owned `exercise_translations` table,
  bootstrap the only writer.
- Localization at snapshot time from profile language, per-field
  English fallback, `Detail` single-language. Canonical English
  names stay in pools, DAG, judge and matching.
- Catalog, knowledge, backend and app deploy together. The grid
  re-anchors after merge and deploy.

## Phases

### Phase 0 — Anchor, evidence, feasibility

Record before numbers in the spec: grid anchor 86.29 uniform
week-NA (86.75 as-recorded), rejects 0, first-round judge blocks
49/400, copy-truth first 26; alias pinning, non-English name
search and non-English retrieval baselines. Feasibility on the
amended points: stills move and bootstrap path, recipe
discovery from folders, alias language split, translation
batch/concurrency throughput on Limen, per-language embedding
shape. Owner ratification with amendments recorded.

### Phase 1 — Split, media move, loader

Mechanical split of `exercises.json` into per-exercise folders
with aliases classified into overlays, IDs unchanged, count
verified 1,492 = 1,492. Stills and recipes move into `still/`
and `motion/` with `git mv`, bytes unchanged. Loader walks
folders; overlay validation and raw-JSON guard; derived
`exercise_translations` table; stills bootstrap reads folders;
animation discovery reads `motion/`; biome exclusion extended;
Dockerfile adapted. English behaviour byte-equal before
translation lands: same rows, same snapshots for English
profiles.

### Phase 2 — Translation, all nine languages

Batch/concurrency probe gates the schedule. Glossary per
language, then batched translation via Limen from tooling
outside the repository: it, es, fr, de, pt, ru, zh, ja, ko complete.
Deterministic checks on every item, judged sample per
language, ledger. Overlays carry per-field source hash.

### Phase 3 — Localization, vocabulary, embeddings

Backend profile-language to ISO map; snapshot localization at
generation, refine, shuffle and flow with per-field fallback.
`aliases` column derived from overlay names and per-language
aliases; pinning and non-English search measured against the
Phase 0 baseline. Per-language embedding rows and retrieval
deduplication; non-English retrieval measured against baseline.

### Phase 4 — Validation and converge

Targeted checks per R10, English grid 400 against the anchor,
non-English generation subset within 5 points. Coverage at or
above 90% per package. Deviations recorded in the spec. One
signed commit, branch CI green on the exact head, then the
pull request. Re-anchor the grid after merge and deploy.
