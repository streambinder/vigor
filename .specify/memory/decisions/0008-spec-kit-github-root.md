# Move the Spec Kit Project Root Inside .github

## Status

Decided by the repository owner (Davide, 2026-12-14).

## Context and Problem Statement

The repository root carries method artifacts in two places,
`.specify/` and `specs/`, next to the CI directory `.github/`.
The fleet standard (unciae §25, amended by 59283c0, merged
2026-12-14) names one home for them: the Spec Kit project root
is `.github/`, the artifacts live in `.github/specs/NNN-<short-
name>/`, and the decision register lives in
`.github/.specify/memory/decisions/`. The root layout is
superseded and is not an alternative. The sibling project
praeludium already piloted the move (spec 014, ratified
2026-12-14). Vigor still uses the root layout, so every new
session must resolve two roots: the repository root for code
and the Spec Kit project root for method artifacts.

Spec Kit is directory-scoped. The project is the directory that
contains `.specify/`. The scripts resolve that directory as the
project root, and the CLI resolves it from the working directory
or from `SPECIFY_INIT_DIR`. The investigation on this repository
(spec 016, tests T1-T26) proves the move on the real tree:
`create-new-feature.sh` computes the next number 016 from
`.github/specs/`, `setup-plan.sh` and `setup-tasks.sh` resolve
their templates under `.github/.specify/`, and
`check-prerequisites.sh` resolves the moved feature paths with
no environment variable. The move carries 86 tracked files: 37
under `.specify/` and 49 under `specs/`.

## Considered Options

1. Keep the root layout. The method artifacts stay split
   between `.specify/` and `specs/` at the repository root.
2. Move `.specify/` and `specs/` together inside `.github/`,
   with `git mv` in one commit and no content change to any
   managed file. The constitution records the new paths, the
   bootstrap rule, the root distinction, and the refresh
   prohibition.
3. Move only `.specify/` and leave `specs/` at the repository
   root.
4. Keep a `.specify` symlink at the root that points into
   `.github/`.
5. Move `.specify/` and patch the managed scripts so that
   `specs/` stays at the repository root.

## Decision Outcome

Chosen option: option 2.

Vigor moves `.specify/` to `.github/.specify/` and `specs/` to
`.github/specs/` with `git mv`, in one commit, with no content
change to any managed file. The constitution is amended through
`/speckit.constitution` and moves from version 1.0.0 to 1.1.0.
The amendment records the project root as `.github/`, the
feature artifacts as `.github/specs/NNN-<short-name>/`, the
decision register as `.github/.specify/memory/decisions/`, the
bootstrap rule (CLI commands run from inside `.github` or with
`SPECIFY_INIT_DIR=.github`; scripts run as
`.github/.specify/scripts/bash/...` from the repository root),
the root distinction (the scripts return `.github` as
`REPO_ROOT`; Go, Flutter, and Git operations use the repository
root), and the refresh prohibition (a scaffolding refresh runs
only from inside `.github`). The lint exclusion regular expression in
`.github/workflows/push.yml` already matches the moved paths;
only its comment is updated. The CLI stays at 1.2.2, pinned by
ADR 0001; the v1.5.0 release is a separate decision.

Justification: option 1 misses the stated goal and diverges
from the amended fleet standard. Option 3 splits the feature
numbering, because `create-new-feature.sh` hardcodes
`SPECS_DIR` to `$REPO_ROOT/specs` and would number the next
feature 001 under `.github/specs/` while the existing
directories stay at the root. Option 4 fights
`init-options.json`, which records `allow_symlinks: false`.
Option 5 is a fork at every CLI refresh, which ADR 0001
already rejected for no functional gain. Option 2 changes no
managed content, so a CLI refresh applies cleanly.

## Consequences

- Positive: every method artifact lives under `.github/`, and
  the repository root loses two entries, from 12 to 10.
- Positive: the layout follows the amended fleet standard, so
  a new session applies one operative form on every adopted
  project.
- Positive: the history of every moved file stays a rename
  (`git log --follow`), because the move uses `git mv`.
- Negative: a refresh run from the repository root by habit
  silently recreates a blank root `.specify/` (test T16a).
  The constitution prohibits it, and the session discipline
  carries the difference.
- Negative: the CLI reports `Not a Spec Kit project` from the
  repository root without `SPECIFY_INIT_DIR` (test T13). A
  session must run from inside `.github` or export the
  variable.
- Neutral: the ten command files keep their 92 `.specify`
  references. The references stay valid as
  project-root-relative paths. No command file is edited.
- Neutral: this decision supersedes the layout statements of
  ADR 0001 (register under `.specify/memory/decisions/`,
  artifacts in `specs/NNN-<short-name>/`). ADR 0001 stays in
  the register as a historical record and is not edited.
