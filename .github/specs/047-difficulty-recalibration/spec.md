# Cycle 047: difficulty recalibration

**Feature Branch**: `feat/047-difficulty-recalibration`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The owner
ordered the open queue worked one by one on 2026-12-29; this
is the second item. Cycle 046 is the lifecycle simulation and
is untouched. Open decisions remain open.

**Input**: cycle 042 left difficulty recalibration open. The
stimulus test it pinned at selection reasons over difficulty
values that are compressed and inverted: 517 of 1,411
exercises sat at exactly d45, a side bridge equalled an
L-pull-up, and a one-arm cable flexion outranked a chin-up.

## Investigation outcome (hypothesis-first)

Difficulty lives once per exercise, in the canonical English
record under `knowledge/features/exercises/<id>/en.json`.
No provenance covers it, no assignment process survives in
the tree, and the bootstrap validated every catalog field
except this one: a missing value shipped silently as
unrated. The distribution was a spike, not a scale: 22
distinct values, 59% inside d35-d45, mean 44.9, median 45.
The d45 bucket held ankle circles, calf raises, lateral
raises, push-ups, bench press, deadlift and the L-pull-up
at one value. It was a default, not a tier.

Three artifacts manufactured the inversions. A flat
unilateral bump of about +25 applied to loadable work, where
the load already adjusts, priced a one-arm cable flexion at
d70 and a supported one-arm lateral raise at d70. Equipment
families inherited one value, so smith, barbell and band
bench press all read d45. Assisted work spread over 30
points for one class. Loadability explained nothing:
loadable and non-loadable means were identical, although
adjustable load is exactly what bounds intrinsic demand.

A deterministic rescore from declared attributes alone was
challenged and rejected. Identical attribute cells span
d25-d100, because leverage, support, range of motion and
skill are not declared fields; a fitted function would learn
the artifacts back. A full curated or model-assisted rescore
of 1,411 records was also rejected for this cycle: it
replaces a compressed scale with an unverifiable one and
discards the elite bodyweight ordering that is already
nearly monotone. The smallest trustworthy form reprices the
default bucket by declared class, removes the artifacts,
bounds each class, and fixes the known inversions with
curated anchors. Values outside the default bucket and
outside the artifacts keep their curated order.

Consumers were mapped before touching data. Retrieval caps
difficulty at demonstrated proficiency plus margin, with no
ceiling for a muscle without baseline (cycle 044). Shuffle
did not share that bypass: an absent baseline read as zero
and capped alternatives at the bare margin, an inconsistency
the recalibration would amplify, so this cycle closes it.
Methodologies declare difficulty floors of 15-25 and the
mobility ceiling of 70. Warmup and cooldown draw mobility
below d30. Selection and load prompts render the value as
a dNN marker. Proficiency records store the demonstrated
effective difficulty per muscle. Shuffle and swap do not
price difficulty: shuffle draws same-muscle alternatives,
swap is an explicit pick. No consumer needed a code change;
the data was the defect.

## Semantics

Difficulty is demand at a reference dose for a trained
reference user: technical, stability and skill demand plus
the relative intensity needed to approach failure inside a
typical rep range. It compares across muscles as demand,
never as load. Loadable work adjusts its load, so its
intrinsic demand is bounded by class. Bodyweight leverage
does not adjust and spans the whole scale. The declaration
lives in `knowledge/features/difficulty.json` with the class
caps, the curated anchors and the ordering pairs.

## Design

- Default bucket repriced by declared class. Mobility and
  stretch records move to d30. Isolation moves to d30 on
  machines, cables and bands, d35 on free weights and
  bodyweight, five lower again for core, rotation and
  static work. Core and rotation compound moves to d35
  bodyweight, d40 loadable. Band compound moves to d35,
  machine compound to d40, smith work to d35, bodyweight
  hinge to d40, plyometric compound to d50. Standard
  free-weight and bodyweight compound stays d45, the band
  it already occupied honestly. Ring work gains five.
- Artifacts removed. The flat unilateral bump on loadable
  work is withdrawn by twenty points, keeping a small
  unilateral premium over the bilateral twin. Supported
  variants discount five, incline variants ten. Assisted
  work is bounded to d15-d30.
- Class caps, declared in difficulty.json and enforced by
  test: mobility d35; bands d50; machine and cable
  isolation d50, compound d55; free-weight isolation d50,
  compound d70; unilateral loadable isolation d40; special
  d35; bodyweight isolation d70. Bodyweight compound is
  uncapped. Anchors are the declared exceptions.
- Curated anchors fix the known inversions: L-pull-up d55
  above pull-up d50 and side bridge d30; ankle circles
  d15; assisted pull-up d25 and band-assisted d20;
  incline push-up d25; tuck planche d70 below its advanced
  variant d75; frog planche d85, lean planche d90, floor
  V-sit d85 and kipping muscle-up d85 leave the top band;
  one-arm chin-up d80; nordic machine d65 as the
  declared machine exception; chin-up d50 and full maltese
  d100 put the two off-step values on the scale.
- Result: 538 records change. The largest single value
  falls from d45 at 36.6% of the catalog to d35 at 19.1%.
  Mean moves 44.9 to 40.7, median 45 to 40. Every primary
  muscle keeps at least 59 non-mobility exercises at or
  above the strictest methodology floor of d25, and 55
  mobility exercises stay warmup-eligible below d30.
- Shuffle ceiling. Alternatives price the ceiling the way
  retrieval does: no baseline, no cap; with a baseline, the
  wider shuffle margin over the demonstrated peak stands.
- Bootstrap validation. Difficulty joins the fail-closed
  catalog fields: outside d5-d100 or off the step of five,
  the bootstrap fails loud instead of shipping unrated.
- Guards as tests, not backend logic. The knowledge suite
  reads difficulty.json and proves scale, value-share
  ceiling, class caps and floors, anchor values, ordering
  pairs and per-muscle work pools on the shipped catalog.

## Absolute principle

Knowledge stays in knowledge/features. The scale, caps,
anchors and ordering pairs are declared data in
difficulty.json; the values are authored catalog data. New
code extracts declared fields only and names no exercise,
muscle, language or methodology. The one-off repricing
script is not committed, per standing rule; the result and
this decision record are what the repository keeps.

## Migration

None. Stored proficiency values are denominated in the old
scale and carry no exercise identity, so no per-record
conversion exists to run. Compatibility is proved on the
delta distribution, not assumed: no exercise moves up by
more than the veteran margin of fifteen points, so no
demonstrated exercise leaves its owner's ceiling, and 1,299
of 1,411 records move within fifteen points. The residual
direction is downward: 112 records drop by more than
fifteen, so a peak demonstrated on an artifact exercise
stays denominated high. Decay does not repair that for an
active user, because any recording refreshes the decay
clock while the maximum keeps the old peak. The ceiling
therefore reads permissive, never blocking, for muscles
whose peak came from the artifacts, and proficiency is no
longer displayed (cycle 044). Recomputing stored values by
replaying retained trainings against the new catalog stays
available as a manual, owner-executed rollout with backup
and verification proposed first, only if live ceilings read
loose.

## Open decisions for the owner

- Spec ratification and merge.
- A curated leverage field per bodyweight exercise, which
  would let a later cycle order inside identical attribute
  cells instead of anchoring families.
- Manual rescale of stored proficiency values, only if
  live retrieval ceilings read loose after deploy.
- Neck-load audit, mobility classes and judge severity
  stay in their queue items.

## Out of scope

Retrieval ceiling and margin changes, stimulus-test wording,
load derivation, shuffle and swap behavior, lifecycle
simulation.
