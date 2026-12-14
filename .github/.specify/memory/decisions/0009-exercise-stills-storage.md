# Exercise stills: WebP files in the repository, blobs in exercise_stills, exercise ID as reference

## Status

Accepted. Ratified by Davide on 2026-12-14, after the sampled
review and the rework of its 10 failures (cycle 017, commit
`d7f6216`). Proposed in the plan phase of cycle 017, 2026-12-13.
Davide decided the direction in the spec amendment of
2026-12-13; this decision was a draft until he ratified it.

Amended 2026-12-14: the reference table and column are
dropped. The exercise ID loads both variants from the blob
IDs (Davide's decision in chat, verified in code: the
reference column held the same exercise ID as the row key,
so it carried no information).

## Context and Problem Statement

Cycle 017 replaces the reference GIFs with generated stills
for all 1,489 exercises, in a male/female pair per exercise
(2,978 stills, WebP q80 at 256 px, about 26 MB). The stills
must live with the exercises: the knowledge database holds
them, the bootstrap injects them, and the backend serves
them.

The storage today is `exercise_stills` with a `still` column
of type text holding an SVG document, injected by
`bootstrapStills` from a `stills/` directory that the
knowledge Dockerfile builds with `generate_stills.py`. The
table is image-owned: the backend reads it and never
migrates it. The constitution requires a schema change to be
additive, or to carry a recorded decision and a migration
path before implementation.

## Considered Options

1. WebP bytes in the `still` column. The column changes from
   text to a binary type. No new table, no files in the repository.
   The bootstrap reads the catalog files and writes the bytes.
2. WebP files tracked in the repository, blobs in `exercise_stills`
   keyed by blob ID. The catalog files live in
   `knowledge/features/stills/`. The bootstrap reads
   them and stores each blob in `exercise_stills` keyed by a
   blob ID; the exercise ID loads both variants, no reference
   column.
3. WebP files in the repository only, `still` column holds the file
   path. No blob table. The backend reads the files from disk.

## Decision Outcome

Chosen option: option 2, Davide's direction in the spec
amendment of 2026-12-13.

The WebP files live tracked in the repository under
`knowledge/features/stills/`, named
`<id>-female.webp` and `<id>-male.webp`. The knowledge
database holds the blobs in `exercise_stills`, keyed by blob
ID (`<id>-female` / `<id>-male`), with the WebP bytes and the
content hash. The exercise ID is the reference: the backend
loads both variants from it, with no separate reference table
or column. The bootstrap rewrites to read WebP files,
validate them, and store the blobs. The Dockerfile copies the
WebP files in `knowledge/features/stills/` to `stills`
instead of running `generate_stills.py`.

Justification: the files in the repository are the reviewable
source of truth, as the SVG `stills-out` directory was a
build artifact the Dockerfile produced; the blob table keeps
the bytes queryable by the backend without stuffing a binary
into the exercise row; one table follows the shape of
`exercise_animations` and `exercise_models` (payload inline,
keyed by ID); and the migration stays additive, with the old
rows replaced by re-injection, not altered in place.

## Consequences

- Positive: the catalog files are visible in review and in
  the repository history. The backend resolves both variants
  from the exercise ID and reads the bytes from one table.
- Positive: the 36 existing SVG rows are replaced by
  re-injection on the next knowledge build, not altered in
  place. The migration is the bootstrap re-running.
- Negative: two places hold the same bytes (repository files and
  blob table). The bootstrap is the single writer that keeps
  them in sync; nothing else writes the blob table.
- Negative: the `exercise_stills` table changes shape, from
  one SVG row per exercise to one blob row per variant. Any
  reader that expects SVG text breaks. The readers are the
  bootstrap and the backend endpoint, both rewritten in this
  cycle; no other reader exists.
- Neutral: the knowledge image grows by about 26 MB of
  stills. The repository grows by the same files.
