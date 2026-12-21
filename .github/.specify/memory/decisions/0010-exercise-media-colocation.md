# Exercise media colocates in the exercise folder

## Status

Accepted. Ratified by Davide on 2026-12-21 as the Q-002
amendment of cycle 027 (P2b i18n). Supersedes the catalog path
of ADR 0009 and amends the recipe discovery of ADR 0002. The
blob table, blob IDs, re-injection rules and build-time
generation of those decisions stand.

## Context and Problem Statement

Cycle 027 splits the catalog into one folder per exercise,
`knowledge/features/exercises/<exercise-id>/`, with `en.json` canonical
and language overlays. ADR 0009 placed the still WebP files in
a flat `knowledge/features/stills/` directory named
`<exercise-id>-female.webp` / `<exercise-id>-male.webp`. ADR 0002 placed the
animation recipes in `animations/recipes/`, discovered by
module name. With a folder per exercise, the exercise's media
belongs in the exercise's folder: one place holds everything
known about an exercise, and adding or removing an exercise
touches one directory.

## Decision Outcome

Stills live at `knowledge/features/exercises/<exercise-id>/still/` as
`female.webp` and `male.webp`. The bootstrap walks the
exercise folders and stores each blob in `exercise_stills`
under the same blob ID as before (`<exercise-id>-female`, `<exercise-id>-male`),
with the same bytes and content hash. The exercise ID remains
the reference; backend and app are unchanged.

Animation recipes live at
`knowledge/features/exercises/<exercise-id>/motion/<module>.py`. The
shared machinery (engine, generics, rig) stays in
`animations/`. Discovery reads the exercise folders instead of
module names; generation still runs at knowledge image build
time and the generated documents are not committed.

The shared model stays shared (ADR 0004): it belongs to no
single exercise.

## Consequences

- The flat `stills/` directory and the recipe modules under
  `animations/recipes/` are gone. `git mv` preserves history.
- The knowledge Dockerfile no longer copies a stills glob; the
  features copy already carries the exercise folders.
- A new exercise ships its stills and recipe inside its
  folder; missing media falls back as before.
