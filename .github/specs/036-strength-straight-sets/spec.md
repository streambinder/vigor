# Cycle 036: strength straight sets

**Feature Branch**: `feat/036-strength-straight-sets`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner ratified straight sets in
strength, antagonist pairs only in supersets, rounds only in
circuit and HIIT, block shape declared in knowledge, and real
slot pricing on 2026-12-26.

**Input**: a performed strength session rotated four stations
per block with 90-120 second transitions. The interval before
the same exercise repeated was 450-555 seconds, beyond the
useful rest range, so the session paid the time cost of
straight sets without their focus and without circuit
efficiency. Literature: supersets and circuits match straight
sets at equal dose with short transitions, and their advantage
is time. Rotation with long transitions keeps neither benefit.
Two engine causes: the slot budget bought exercises at prices
far below the real cost of a straight-set exercise, and the
repeat guide capped every methodology at three rounds.

## Absolute principle

Knowledge is defined only in the knowledge/features database.
The rest of the ecosystem uses canonical data from that
database directly, or through APIs exposing it to the app. No
custom logic in code, no volatile free-text strings: canonical
IDs, and textual logic lives in knowledge. Code determines
extraction logic only; extracted data references the knowledge
database. A methodology generating a strange workout is fixed
by making the prompt injected through the methodology
knowledge features unambiguous, not by deterministic backend
controls.

This cycle reformulates the earlier deterministic block-shape
proposal under that principle. Block shape, activities per
block, repeat range, seconds per repeat, and slot pace are
canonical fields on every methodology record in
knowledge/features/methodologies.json, and each description
states its shape without ambiguity: strength is one exercise
per block with three to four straight sets and never rotates
stations; supersets are exactly one antagonist pair per
block; rounds exist only where the record declares the rounds
shape. Code extracts those fields generically: the slot budget
prices with the declared pace, and the repeat guide estimates
with the declared seconds per repeat and clamps to the
declared repeat range. No methodology ID, exercise name, or
shape literal is hardcoded in code; the previous per-ID pace
table and per-ID guide exemptions are removed.

## Requirements

- Strength sessions program straight sets: one work exercise
  per block, repeats three to four, rest is the interval
  before the same exercise repeats.
- Superset blocks hold exactly two exercises, an antagonist
  pair, never synergists or same-muscle pairs.
- Circuit and HIIT keep rounds; no other methodology rotates
  stations through a block.
- The slot budget buys exercises at the real declared price:
  a 30-minute strength session buys four work exercises, not
  eight, so sets fit the duration instead of exercises
  crowding them out.
- The repeat guide follows the declared range per
  methodology instead of a universal three-round cap.
- Explicit user programs remain the spec and are untouched.

## Out of scope

Load anchoring and percent steps (next cycle), dedicated
machine audit, app UI changes: block structure already renders
one exercise per block.
