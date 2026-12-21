# Cycle 027: exercise i18n, per-exercise folders with language overlays

**Feature Branch**: `feat/027-p2b`

**Created**: 2026-12-21

**Status**: RATIFIED 2026-12-21 with amendments. The repository
owner ratified the open questions with these amendments, which
override the proposals where they differ:

- Q-001 amended: all languages land in this cycle, not Italian
  plus a pilot.
- Q-002 amended: stills and animations colocate inside the
  exercise folder, at `knowledge/features/exercises/<exercise-id>/still`
  and `knowledge/features/exercises/<exercise-id>/motion`.
- Q-003 amended: no human sample at all. LLM-only authoring with
  deterministic checks and a judged sample.
- Q-006 amended: aliases split per language.
- Q-008 amended: embeddings include translations, so retrieval
  works for a user in another language.

The remaining questions stand as proposed. Implementation
proceeds under this specification as amended; the spec, plan and
tasks are updated to the amended design before implementation.

**Input**: the ratified consolidated plan of 16/12/2026 (P2b), the
P2b investigation of 21/12/2026, the phase 0 eval design P2b
criteria, ADR 0002/0004/0009, and the standing test rule: for every
item, tests prove both no regression and real improvement.

## Context

Vigor is SDD-onboarded. This spec is step one of the cycle. It
stays a draft until the repository owner ratifies it.

P2a (026) merged exercise instructions into a single field, so the
i18n split translates one text field per exercise, not two. P2b is
the last catalog-structure item in the consolidated plan. The app
already ships 10 ARB locales (en, it, es, fr, de, pt, ru, zh, ja,
ko); exercise name and instructions are the remaining English-only
user text.

Design seed closed by the owner on 15/12/2026, refined here, not
reopened without the owner:

- One folder per exercise,
  `knowledge/features/exercises/<exercise-id>/`. `en.json` is canonical,
  language overlays (`it.json`, …) carry translated name and
  instructions, English is the fallback. IDs stay stable.
- Stills, models and animations live in the same folder.
- Automatic translation plus human control.
- Aliases are eliminated; translations are the vocabulary.
- No golden scenarios. Numeric scoring and the adversarial final
  step remain the validation shape.
- The user prompt wins softly. Programmatic hard constraints stay
  as a floor. Conflicts surface, never silent.
- No deterministic fallback for Jev. Judge failure stays
  fail-closed.
- Knowledge ships as a pre-bootstrapped Docker DB. Code-side
  migrations create only the canonical schema. No manual live
  purge, backfill or value rewrite in this cycle.
- One-off scripts stay out of the repository (owner, 21/12/2026).
  Specs state where to arrive, not how. The translation tooling
  lives outside the repository; the repository keeps the result and the
  decision record.

The investigation narrowed the seed in three places: media
colocation, human control, and alias deletion. Ratification
amended all three back toward the seed, with the investigation
numbers on record: media colocates, no human sample runs, and
aliases split per language instead of being deleted. All nine
overlays land in this cycle and embeddings include translations.

## Investigation

Headline numbers, all on master `e04703d9`:

- **Catalog.** 1,492 exercises in `exercises.json` (1.8 MB). User
  text is only `name` + `instructions` (a list of 4–9 steps):
  602,119 chars total, about 140–150k tokens per language. Every
  other field is structural, with vocabularies of 2–32 values
  already labelled in the app via ARB.
- **Aliases are load-bearing.** 11,763 alias strings on 1,321
  exercises, no language tag: true synonyms (`trazioni`,
  `panca piana`), ASCII variants, and word-by-word translations
  in the 9 non-English app languages, low quality. They pin the
  exercise named in an explicit program, with a dedicated
  multilingual test. Translated names as vocabulary give 1,492
  forms per language at 100% coverage, but lose the short generic
  forms users actually type (168 one-word aliases). No examined
  project (wger, MoveKit) deletes aliases in favour of
  translations.
- **No catalog endpoint.** Name and instructions reach the app
  only as snapshots: `Activity.Name` plus `Detail`, the whole
  exercise marshalled into JSONB at generation, refine, shuffle
  and flow. Localization therefore happens at snapshot time or
  `Detail` carries every language. The profile language to ISO
  code map exists only in Dart today.
- **The DAG reads IDs, almost everywhere.** Selection, load and
  copy prompts carry IDs and annotations, never name or
  instructions. The adversarial judge, flow pose selection,
  contraindication matching, explicit-element resolution and
  refine read the name. `model.Exercise.Name` in the pools must
  stay canonical English; localization lives at the snapshot
  border, never in the pool.
- **Embeddings are English-only, alias-free.** The embedded text
  is name, equipment, type, flags, muscles and numbered
  instructions; the same text feeds keyword `ts_rank`. One
  embedding row per exercise, unique-indexed. Staying
  English-only leaves retrieval and the grid unchanged; Italian
  keyword matching stays as weak as today. Per-language
  embeddings mean about 14,920 texts and a retrieval re-validation.
- **Media does not match the seed.** Stills: 2,978 WebP, 1,489
  exercises with both variants, 3 without, stored flat plus blob
  DB per ADR 0009 (ratified 14/12/2026). Animations: 36 Python
  recipes discovered by module name (ADR 0002). Models: one
  shared GLB (ADR 0004). Only stills move cleanly, and moving
  them amends ADR 0009 for an organizational gain.
- **Translation cost is time, not money.** Probe measured on
  Limen: 5 exercises en→it, one call each, 10.3–14.4 s, valid
  JSON and step counts preserved 5/5. Serial: about 5.0 h per
  language, about 45 h for 9 overlays. Batching is mandatory and
  unmeasured; batch-10 scenarios give 1.25–2.5 h per language.
- **Human control is the expensive part.** Full review about
  75 h per language; names only 8–12 h; a 100-item sample about
  5 h; the phase 0 criterion (20% of `it`, about 300 exercises)
  about 15 h for Italian alone. For zh/ja/ko/ru in-house human
  control is impossible. A 200–300 term glossary per language
  fixes terminology more than name-by-name review: the top 300
  name tokens cover 93% of occurrences.
- **Vocabulary aliases are mostly dead.** Muscles aliases have no
  reader. Goals, equipment and modifiers alias embeddings are
  written and never read. Live uses: type/flag labels assuming
  `aliases[0]=en, [1]=it`, and equipment aliases in app search.
  Alias elimination outside exercises is a separate cleanup.
- **Repository shape.** At 10 languages: 14,920 JSON files, tracked
  files 3,962 to about 18,900. Super-linter validates the whole
  codebase on branch pushes; biome excludes only
  `exercises.json` today. The exclusion must extend to
  `exercises/**`.
- **Fallback needs a staleness guard.** An overlay ages silently
  when the English source changes (026 rewrote 893 carriers).
  The overlay carries a per-field source hash; coverage and
  staleness are reported, never silent.

## User stories

### US1 — Exercises in the profile language (P1)

A user whose profile language is Italian sees Italian exercise
names and instructions in training, flow, shared screens and the
exercise modal. Missing or stale overlay fields fall back to
English per field, never blank, never mixed inside one field.

### US2 — The catalog is one folder per exercise (P1)

Each exercise is a folder with a canonical `en.json` and language
overlays. IDs, classification fields, stills and provenance are
unchanged. A guard proves the split complete: no exercise lost,
no orphan overlay, no structural field in an overlay.

### US3 — Translations are the vocabulary, measurably (P1)

Naming an exercise in Italian in an explicit program or a prompt
pins the same exercise the alias vocabulary pinned before, or the
loss is measured and named before source aliases are deleted.

### US4 — Generation does not regress (P1)

English generation holds against the current anchor. Italian
generation lands within 5 points of English on the measured
subset, per the phase 0 criterion.

### US5 — Adding an exercise stays cheap (P2)

A new exercise ships with `en.json` only. Missing overlays warn
on coverage; they never block bootstrap or merge.

## Requirements

- **R1 Split.** `exercises.json` splits mechanically into
  `knowledge/features/exercises/<exercise-id>/en.json`, the full current
  record minus the alias field (R6), IDs unchanged, 1,492
  folders. Overlays `<lang>.json` carry only `name`,
  `instructions`, per-language `aliases` (R6) and a per-field
  English source hash. Structural fields never appear in an
  overlay.
- **R2 Languages.** All nine overlays (it, es, fr, de, pt, ru,
  zh, ja, ko) ship complete in this cycle, at least 95% of
  exercises per language, target 100%. No pilot, no follow-up
  language.
- **R3 Translation method.** LLM translation via Limen, batched,
  tooling outside the repository. No human sample: authoring is
  LLM-only under the 024/026 regime. A per-language glossary is
  authored before names are translated and enforced by check.
  A batch-throughput and concurrency probe runs first and gates
  the schedule. Deterministic checks cover every item: step
  count equal to English, numbers and units preserved, expected
  script, length band, normalized-name collisions, glossary
  terms present. A judged sample per language checks quality
  and invention. A ledger records method and disposition per
  exercise-language and ships in the spec folder.
- **R4 Loader and storage.** The knowledge loader walks the
  exercise folders, validates `en.json` as today (fail-closed at
  image build), validates overlays (translatable fields only,
  folder ID equals record ID, unknown keys are an error), and
  writes translations to an image-owned `exercise_translations`
  table. Bootstrap is the only writer, as with stills. The
  raw-JSON guard extends to every folder and overlay.
- **R5 Localization at the snapshot.** The backend maps profile
  language to ISO code and localizes `Activity.Name` and
  `Detail` name/instructions at generation, refine, shuffle and
  flow, with per-field English fallback. `Detail` stays
  single-language. Pool, DAG, judge and matching keep canonical
  English names. Historical snapshots are not backfilled.
- **R6 Vocabulary, aliases split per language.** The 11,763
  legacy aliases split into the overlays: 1,181 exercises carry
  exactly nine forms in fixed order it, es, fr, de, pt, ru, zh,
  ja, ko, verified by script position; the remaining forms
  classify by script and, for Latin extras, by LLM
  classification with a deterministic script check. Each overlay
  carries its language's forms in `aliases`; English-classified
  forms, if any, stay in `en.json`. The `aliases` column is
  derived at bootstrap as the union of overlay names, overlay
  aliases and the English name: a superset of today's
  vocabulary, matching consumers unchanged. Pinning and
  non-English name search parity is measured against the
  pre-change vocabulary. Scope is exercise aliases only.
- **R7 Embeddings include translations.** One embedding row per
  exercise-language (English plus nine overlays, about 14,920
  rows): localized name and instructions with the structural
  labels, same text shape as today. The unique index becomes
  (exercise_id, lang). Retrieval deduplicates to the best row
  per exercise; keyword `ts_rank` runs on the same per-language
  text, so a prompt in another language matches keyword and
  vector in that language. Retrieval with non-English queries
  is measured before and after on a labelled sample; English
  retrieval does not regress. Embedding regeneration happens at
  bootstrap, as today.
- **R8 Media colocates.** Stills move to
  `knowledge/features/exercises/<exercise-id>/still/female.webp` and
  `male.webp` (1,489 exercises, 2,978 files); bootstrap reads
  them from the exercise folders and derives the same blob_id,
  so backend and app are unchanged. Animation recipes move to
  `knowledge/features/exercises/<exercise-id>/motion/<module>.py` for the
  36 recipe exercises; shared machinery (engine, generics, rig)
  stays in `animations/`, discovery reads the folders, and the
  generated animation documents are unchanged. The shared model
  stays shared (ADR 0004). ADR 0009's stills path is superseded
  by a new ADR recording the colocation; its blob table, key
  and re-injection rules stand. ADR 0002's discovery mechanism
  is amended the same way.
- **R9 Repository hygiene.** Biome exclusion extends to
  `knowledge/features/exercises/**`. Provenance and attribution
  files are unchanged (stable IDs). Coverage and staleness
  report runs in CI as a warning, not a gate.
- **R10 Validation bar.** Targeted checks: per-field fallback on
  missing, partial and step-mismatched overlays; snapshot
  localization end-to-end in Italian and one non-Latin
  language; non-English name search at least 95% on the phase 0
  sample; pinning parity before/after alias split and
  derivation; guard green; 1,492 IDs unchanged; every exercise
  that had stills resolves both variants from `still/` and
  every recipe exercise builds its animation from `motion/`,
  counts unchanged (2,978 stills, 36 animations); overlay
  coverage at least 95% per language with deterministic checks
  green on every shipped item; retrieval with non-English
  queries measured before/after and improved or equal, English
  retrieval not regressed. Grid 400 English against the current
  anchor (86.29 uniform week-NA, 86.75 as-recorded; the
  post-026 re-anchor is pending and does not block): rejects 0,
  floors held, C1–C10/V1–V4 adherence held, silent wins 0,
  judge blocks and copy-truth without unexplained regression.
  Non-English generation subset within 5 points of English.
  Movement inside variance is non-regression, not a quality
  win. The grid re-anchors after the merge.
- **R11 Rollout.** Direct after the validation bar. Catalog,
  knowledge, backend and app deploy together. No signal-only
  phase, no dual catalog. Rollback by revert.

## Open questions

Each question carries a proposal. Ratified 2026-12-21: Q-001,
Q-002, Q-003, Q-006 and Q-008 amended as recorded in the status
block; the rest stand as proposed. The proposals below are the
pre-ratification text, kept as the decision record.

- **Q-001 Languages in cycle.** Italian complete, one pilot
  subset proving the multi-language paths, seven languages as
  follow-up. Proposal: yes, as R2. Translating all 9 overlays
  now is feasible in batch time; quality control is the
  differentiator, and phase 0 criteria cover Italian only.
- **Q-002 Media scope.** Split data only; stills, recipes and
  model stay, ADR 0009 untouched. Proposal: yes, as R8. Full
  colocation moves 2,978 WebP and amends a 7-day-old ADR inside
  the translation cycle, for organizational gain only.
- **Q-003 Human control.** Glossary approval, deterministic
  checks on every item, judged sample; human sample on Italian
  only if re-ratified, replacing the phase 0 20% criterion.
  Proposal: yes, as R3, per the 024/026 LLM-only regime. The
  15/12 decision predates that regime and is impossible to
  honour for zh/ja/ko/ru in-house.
- **Q-004 Overlay shape.** `en.json` is the full record; overlays
  carry only name, instructions and source hash. Proposal: yes,
  as R1. Structural labels stay ARB-side, translated once per
  vocabulary value, not per exercise.
- **Q-005 Localization point.** At snapshot time, profile
  language, `Detail` single-language, history frozen. Proposal:
  yes, as R5. Multi-language `Detail` grows every training
  payload and re-localizes history against snapshot semantics.
- **Q-006 Alias deletion.** Derive the column from overlay
  names, measure pinning and search parity, delete source
  aliases only at parity; scope exercise aliases only.
  Proposal: yes, as R6. Deleting first is a measurable
  regression on multilingual pinning.
- **Q-007 Short forms.** Accept measured shorthand recall loss
  in this cycle; a derived short-form or generic-forms glossary
  is a follow-up only if parity measurement names it.
  Proposal: yes.
- **Q-008 Embeddings.** English-only, unchanged; Italian effect
  measured on the subset. Proposal: yes, as R7. Per-language
  embeddings break the unique row and re-open retrieval
  validation inside the i18n cycle.
- **Q-009 Non-Latin tokenizer.** ru/zh/ja/ko vocabulary stays
  half-dead in deterministic matching, as today; tokenizer work
  is out of cycle. Proposal: yes. It matters when those
  overlays ship, not for Italian.
- **Q-010 Fallback and staleness.** Per-field fallback, step
  mismatch discards the instructions overlay, source hash in
  the overlay, coverage/staleness warning in CI, new exercises
  ship English-only without blocking. Proposal: yes, as
  R1/R5/R9.
- **Q-011 Validation bar.** Targeted checks plus English grid
  against the current anchor plus Italian subset within 5
  points, re-anchor after. Proposal: yes, as R10.
- **Q-012 Rollout.** Direct after the bar, catalog + knowledge +
  backend + app together, rollback by revert. Proposal: yes,
  as R11.

## Non-requirements

- No still or animation regeneration; relocation only, bytes
  unchanged. The shared model does not move.
- No vocabulary alias cleanup outside exercises, including the
  dead alias embeddings. Noted for a separate cleanup.
- No retrieval redesign beyond per-language rows and best-row
  deduplication.
- No DAG, copy or judge prompt language change. Canonical
  English names stay in every pool and prompt.
- No historical snapshot backfill, no manual live migration.
- No translation of facts, context or methodology descriptions.
  They are model-internal or ARB-labelled.
- No non-Latin tokenizer work (Q-009): deterministic matching
  for ru/zh/ja/ko stays as today; per-language embeddings and
  fuzzy lookup carry those languages in this cycle.

## Converge

Deviations from this spec, found during implementation, are
recorded here with rationale before the pull request opens.

- Validation bar met with two recorded caveats. Grid 400
  English: week-NA mean 85.60 against the 86.29 anchor
  (as-recorded 86.84 against 86.75), rejects 0, floors held,
  adherence held, silent wins 0, judge first-round blocks
  35/400 against 49, copy-truth first 29 against 26. The
  movement is inside run-to-run variance (cycle 026 measured
  86.27 on the same anchor); English pools and prompts are
  unchanged by this cycle. Italian subset 86.61 against 84.20
  English on the same cells, inside the 5-point bar.
- Integration scenarios 22/23. The failing scenario (no Jev
  primary muscle at or above 1.5, max 1.45-1.49) reproduces
  identically on the base master: pre-existing, not this cycle.
- Retrieval measured with the production embedding model on
  299 exercises: Italian recall@1 0.826 to 0.910 and MRR 0.878
  to 0.939 with per-language rows; Japanese equal or better;
  English identical. Keyword token presence in same-language
  text: Italian 278/299 against 159/299 in English text.
- Pinning parity: 5,882 legacy alias forms pin the same
  exercise before and after (100%); derived vocabulary is a
  superset of the legacy 11,763 forms (25,870 forms with
  translated names). Exact-name search at least 98.7% per
  sampled language; misses are translated-name collisions
  between near-duplicate exercises (5-19 groups per language,
  recorded in the translation summary).
- Translation: 100% coverage on all nine languages, no human
  sample. Judged sample fidelity 4.70-4.93 of 5 per language;
  two name inventions (one exercise, Portuguese and Chinese)
  were retranslated. German terminology is the weakest sampled
  (3.67 of 5, anglicisms); recorded, not retranslated.
- Still masters and the stills readme moved to the exercises
  folder root as `still-master-female.png`,
  `still-master-male.png` and `README.md`; they belong to no
  single exercise.
- The animations build stage copies the whole exercises
  directory, stills included; build-stage only, discarded.
- Super-linter excludes catalog JSON under `exercises/**` by
  filter; the loader validates every file fail-closed at image
  build, which is the stronger check.
