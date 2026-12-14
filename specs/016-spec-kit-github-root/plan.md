# Implementation Plan: Spec Kit Project Root Inside .github

**Feature Branch**: `feat/016-spec-kit-github-root`

**Created**: 2026-12-14

**Status**: Draft

**Input**: Feature specification from `specs/016-spec-kit-github-root/spec.md`

## Summary

Move the Spec Kit project root inside `.github/`: `.specify/`
becomes `.github/.specify/` and `specs/` becomes
`.github/specs/`, with `git mv` and no content change to any
managed file. The constitution is amended to 1.1.0 and records
the project root, the bootstrap rule, the root distinction,
and the refresh prohibition. The push workflow comment names
the moved paths. The unciae §25 amendment is already merged
(unciae master 59283c0, PR #235), so FR-12 is satisfied
before the implementation starts. Vigor is the second
adopter, after the praeludium pilot (spec 014, master
225bc59); this cycle follows the pilot shape and re-runs the
checks on its own tree.

## Resolved verifications

The plan phase re-ran the specify counts and the collision
check on the real branch, at master d60b3ba. Nothing below
is asserted; each item names the evidence.

### V-1 — Numbers confirmed, no renumber (spec Q-1)

The unmerged branch `feat/exercise-stills-catalog` has
already realigned. Its worktree `~/workspace/vigor-016`, at
commit b336b70, holds `.github/specs/017-exercise-stills-catalog`
and `.github/.specify/memory/decisions/0009-exercise-stills-storage.md`.
No root `specs/016-exercise-stills-catalog` and no root
`.specify/memory/decisions/0008-exercise-stills-storage.md`
remain there. This spec stays 016 and ADR 0008 stays 0008.
The merge-order rule of Q-1 does not trigger.

### V-2 — Move size confirmed

`git ls-files` on the branch lists 88 tracked files under
`.specify/` and `specs/`: 38 under `.specify/` and 50 under
`specs/`. The spec counted 86 (37 + 49) on master 73a57c2;
the two extra files are the spec commit itself (spec 016
and ADR 0008). The repository root holds 12 tracked visible
entries today; the move leaves 10.

### V-3 — Duplicate spec number 012 out of scope (spec Q-5)

`specs/` holds `012-background-generation` and
`012-decision-reasons-in-summary`. The duplicate predates
the move and stays out of scope. No renumbering of old
specs rides along.

### V-4 — No tracked `feature.json` (spec A-4)

`git ls-files` lists zero `feature.json` paths. The file is
per-checkout state, excluded by `.specify/.gitignore`. The
move neither fixes nor worsens a stale pointer, because
there is none.

### V-5 — Constitution version (spec Q-3)

The constitution is version 1.0.0, `Ratified: pending`,
`Last Amended: —` (line 168). The amendment in this cycle
moves it to 1.1.0. The ratified status stays pending: the
document is still a draft.

### V-6 — Push workflow exclusion (spec T20)

`.github/workflows/push.yml`, lines 57-61, excludes the
managed subtrees with the regular expression
`\.specify/(commands|templates|scripts|workflows|integrations)/.*`
and `\.specify/[^/]+\.json`. The expression matches the
moved paths as substrings. The comment names the old
`.specify/` paths and is updated. The CLI stays at 1.2.2,
pinned by ADR 0001 (spec Q-2): `specify 1.2.2` is installed
at `~/.local/bin/specify`. The v1.5.0 release is a separate
decision.

## Phase 1: Constitution amendment and workflow comment

- Amend the constitution (`.specify/memory/constitution.md`)
  to version 1.1.0, before the move, so the amended text
  rides along with the rename in the same commit:
  - The Specification Cycle constraint moves the artifact
    path from `specs/NNN-<short-name>/` at the repository
    root to `.github/specs/NNN-<short-name>/`, and the
    decision register path from
    `.specify/memory/decisions/` to
    `.github/.specify/memory/decisions/`.
  - The Text and formatting agreement moves the managed
    files from `.specify/`, except `.specify/memory/`, to
    `.github/.specify/`, except
    `.github/.specify/memory/`.
  - A new subsection, `### Spec Kit project root`, under
    Working Agreements, after Text and formatting, in the
    shape of the praeludium amendment:
    - The Spec Kit project root is `.github/`. The
      decision register is
      `.github/.specify/memory/decisions/`.
    - Bootstrap: CLI commands run from inside `.github`
      or with `SPECIFY_INIT_DIR=.github`; scripts run as
      `.github/.specify/scripts/bash/...` from the
      repository root; `SPECIFY_FEATURE_DIRECTORY`
      takes a project-root-relative value such as
      `specs/016-x`, or an absolute path, never a
      repository-root-relative value.
    - Root distinction: the scripts return `.github` as
      `REPO_ROOT`; the code, the tests, and the Git
      operations use the repository root. No `go test`,
      `flutter test`, `go generate`, `flutter pub get`,
      or Git command runs with `.github` as its working
      directory on the strength of `REPO_ROOT` alone.
    - Refresh prohibition: `specify init --here` runs
      only from inside `.github`, never from the
      repository root.
  - The version line moves from 1.0.0 to 1.1.0, with the
    amendment date 2026-12-14. `Ratified` stays pending.
- Update the comment in `.github/workflows/push.yml` to
  name the moved paths (`.github/.specify/...` and
  `.github/specs/...`). The exclusion regular expression
  stays unchanged: it already matches the moved paths as
  substrings.
- No other authored file changes. The command files, the
  scripts, the templates, `integration.json`,
  `init-options.json`, and the moved `.gitignore` keep
  their content: their paths are relative to the project
  root.

## Phase 2: The move

- One commit, `git mv` only plus the two content changes
  of Phase 1, so the constitution and the workflow comment
  each appear in exactly one commit of the pull request:
  - `git mv .specify .github/.specify`
  - `git mv specs .github/specs`
- The move includes this specification, 016, which
  relocates with the rest of the tree. The repository root
  loses exactly two tracked entries, `.specify` and
  `specs`.
- No application code, test, or seed data changes. The CLI
  stays at 1.2.2, pinned by ADR 0001. No new ignore rule is
  added at the repository root.

## Phase 3: Verification

- Re-run the script and CLI checks on the real branch, in
  the moved layout, as the investigation did on the
  temporary copy (spec Clarifications, T1–T23):
  - `check-prerequisites.sh --json --paths-only` from the
    repository root and from inside `.github` resolves
    `REPO_ROOT` to `.github`.
  - `create-new-feature.sh --json --dry-run` reports the
    next number after the highest number in
    `.github/specs/`; a real probe creation lands in
    `.github/specs/` and is deleted before the merge.
  - `setup-plan.sh`, `setup-tasks.sh`,
    `resolve-template.sh`, and `check-prerequisites.sh
--json --require-spec --require-tasks --include-tasks`
    pass on the probe feature.
  - `specify integration list` succeeds from inside
    `.github` without any environment variable, and from
    the repository root with `SPECIFY_INIT_DIR=.github`.
  - A refresh run from inside `.github` on a disposable
    copy preserves the ratified constitution text and
    creates no root `.specify/`.
- Confirm `git ls-files` lists no tracked path under
  `.specify/` or `specs/` at the repository root, and
  `git log --follow` on a moved spec shows the move as a
  rename.
- Run the continuity test (FR-13): a fresh session resumes
  from the repository files alone and completes a scoped
  change with verifications.
- Run the local gate before the push: prettier on the
  changed Markdown files, and the Go and Flutter checks
  mirror CI on the untouched code. Then watch the pull
  request CI green (lint, go, flutter).
- Re-verify the stills-branch collision before the merge:
  the branch must still hold 017 and 0009 under `.github/`.
  If it has not realigned, stop and report instead of
  merging.

## Commit plan

- One commit for the plan, one for the tasks, one for the
  implementation. The implementation commit holds the
  `git mv` of both trees plus the constitution amendment
  and the workflow comment, because the constitution must
  appear in exactly one commit: amending it before the move
  in a separate commit would touch the same file twice.
- The spec pull request holds one commit, merged as
  vigor#357. The implementation pull request merges on the
  owner authorization of 2026-12-14 10:57: execute without
  asking, unless something unexpected appears. The
  converge step runs after the merge, not here.
