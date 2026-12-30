# Cycle 059: contraindication-safe substitute pins

**Feature Branch**: `feat/059-contraindication-selection`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30, including the
recorded-degradation default as built: no safe substitute means
no pin, with the hard-floor record naming the contraindication.
The owner ordered merge and the identical pilot relaunch as
acceptance. Open decisions remain.

**Input**: a lifecycle pilot run (experienced profile, one month,
seed 42, challenge-only feedback) served seven sessions over days
0-11 and failed on day 13. Every generation attempt ended at the
deterministic gate: a seated crunch variant matched a
contraindicated pattern (deep spinal flexion, neck loading and
spinal extension in force). Three harness attempts, three
internal gate attempts each, all exhausted. The owner ordered
the investigation and the fix before any relaunch.

## Investigation outcome (hypothesis-first)

The first hypothesis was wrong. Selection does not re-propose
the contraindicated exercise across retries, and the candidate
pool is not the leak. The persisted pilot log shows the chain
exactly:

- The request asked for legs, glutes and core emphasis, a
  treadmill opener and light core work as a finisher. No crunch
  was named. Strength was the methodology. The work pool held
  17 exercises; the core retrieval added five.
- The constraint node extracted the three patterns above from
  the profile conditions. Extraction was reliable on every
  attempt: the gate named the same three patterns nine times.
- First selection included the seated crunch and called it
  requested, at a prudent load. That wording is the soft-pin
  override note speaking: a pin the model must place, flagged
  as touching a contraindicated pattern the user overrode.
- The gate rejected the program. The restart ranking named
  selection. Gate feedback reached selection: on every retry
  the selection model excluded both crunch variants by name,
  for the contraindicated spinal pattern. Selection learned.
- The composed load still carried the crunch on every retry.
  Deterministic pin enforcement restored it after selection,
  and the load filter yielded to the pin. The gate rejected it
  again, because the gate pin set did not contain it.
- The third harness attempt repeated the shape with the
  leg-raise crunch variant. The defect is deterministic in
  structure, not in the exercise: whichever variant resolution
  pins, the loop closes the same way.

The pin is a substitute pin. The finisher mention correlated
to a catalog exercise the servable pool did not carry. The
hard floor substituted same-muscle, same-pattern pool work and
pinned the substitute. Two defects meet in that substitution:

1. Substitution ignores contraindications. `substitutionFor`
   picks the first same-muscle pool exercise, pattern match
   preferred, with no contraindicated-pattern check. Every
   other deterministic pick in the generation filters the
   patterns: reservation, compensation, coverage, gap and
   Jev-primary picks (cycles 021, 050). The substitute pin is
   the one deterministic pick that does not. The user never
   named the substitute, so the soft-pin precedence over the
   contraindication filter does not apply to it. That
   precedence protects an exercise the prompt asked for. A
   code-chosen stand-in inherits no override.
2. The substitute pin loses its identity in the recorded
   elements. Resolution rewrites the pin kind to `exercise`.
   The final binding loop matches pins back to elements by
   mention, source and kind. A finisher or opener element
   therefore never binds: the recorded element keeps the
   unservable correlated exercise, or none. The gate reads
   pins from the recorded elements, so the gate sees an
   unpinned contraindicated exercise. The DAG and the gate
   disagree about the same pin, and no retry can repair a
   disagreement that sits upstream of the restart node. A
   demoted second opener loses its identity the same way,
   by the same kind rewrite.

Tag data is not the defect. Both crunch variants carry the
`deep-spinal-flexion` tag. All 37 crunch variants in the
catalog are tagged. The declared families hold 425 tagged
exercises, each slug at its `min_tagged` ratchet floor in
`knowledge/features/constraints.json` (cycle 048). No
knowledge change is needed, and no re-embed follows.

Scope is general, not core-specific. Any opener or finisher
element whose correlated exercise is unservable, in a session
with a contraindicated pattern in force, can pin a
contraindicated substitute and loop the gate to exhaustion.
An `exercise` element in the same shape binds its identity,
so the gate exempts the substitute and the session silently
serves a contraindicated exercise the user never named. The
first shape fails loud; the second is the worse one.

## Design

- Element resolution receives the contraindicated patterns
  the constraint node extracted. An explicit program passes
  none: it stays literal, as today.
- Substitution skips every candidate that matches a
  contraindicated pattern, in the pattern-preferred pass and
  in the same-muscle fallback alike. The matcher is the same
  canonical tag matcher every other deterministic pick uses.
- When no safe substitute exists, no pin is created. The
  hard-floor conflict record stands with its true reason,
  and names the contraindication when it removed the last
  candidate. The element degrades on the record, never in
  silence, and never into a contraindicated stand-in.
- A pin records the index of the element it came from. The
  recorded element list binds by that index, so the element
  carries the pinned exercise identity whatever kind rewrite
  resolution applied. The DAG pin set and the gate pin set
  are the same set by construction.
- A directly named exercise keeps its precedence unchanged:
  a servable named pin still beats the contraindication
  filter, recorded as a conflict, flagged in the copy, and
  exempt at the gate. Only the code-chosen substitute loses
  an override it never earned.

## Absolute principle

Knowledge stays in `knowledge/features`. Code reads canonical
metadata only: pattern tags and the extracted pattern phrases.
No exercise, muscle, language or methodology is named in code.
The repair is a deterministic invariant over a deterministic
pick; it duplicates no model judgment. Selection, correlation
and extraction stay the models' work.

## Rejected alternatives

- Retrieval exclusion of contraindicated exercises from the
  pool. The pool legitimately carries them: a named pin
  outranks the filter, and compensation records read the
  pool. The crunch also entered through pin enforcement,
  not through selection, so pool exclusion alone leaves the
  pin path open and breaks the recorded precedence.
- Stronger selection prompt wording, or gate feedback with
  named exclusions. Feedback already reaches selection and
  selection already excludes both variants on retry. Pin
  enforcement resurrects the exercise downstream of
  selection. No prompt repairs a deterministic restore.
- A restart floor above selection. The ranking already
  restarts at selection; resolution sits upstream and
  re-resolves to the same substitute. Flooring the restart
  at derivation re-rolls extraction and correlation, which
  the third harness attempt shows landing on the sibling
  variant. The defect is in resolution, not in the ranking.
- Gate exemption for substitute pins by identity recording
  alone. That closes the loop by serving a contraindicated
  exercise for a generic light-core ask, against the profile
  conditions. Identity recording is necessary for DAG-gate
  agreement; it is not sufficient as the fix.
- Survival or coverage append guards (cycle 050). Those
  appends already filter contraindications and record
  refusals. The reserved-slot log line on day 13 is a
  different muscle with no safe candidate, recorded, and
  unrelated to the crunch restore.

## Open decisions for the owner

- Ratification: resolved 2026-12-30. The owner ratified this
  spec and the recorded-degradation choice as built: no safe
  substitute means no pin, with the hard-floor record naming
  the contraindication. The loud-failure alternative is
  rejected.
- The substitute pin keeps the `exercise` kind rewrite, so
  a finisher substitute is a named exercise in the session,
  not a guaranteed last block. Preserving the finisher or
  opener kind for substitutes is a placement-semantics
  change beyond this defect; it stays open.
- Acceptance is the identical pilot relaunch: same profile,
  length, seed and feedback mode, on the merged code. Day 13
  must serve or degrade on the record; the run must not
  abort on this gate loop. No pilot runs inside this cycle.

## Out of scope

- Correlation quality for generic mentions. A generic
  finisher mention binding to a specific catalog exercise is
  extraction and correlation judgment; this cycle makes its
  deterministic consequence safe.
- Judge severity, copy wording, restart ranking, pool
  construction and retrieval quotas.
- The under-challenge and work-type findings of the same run.
