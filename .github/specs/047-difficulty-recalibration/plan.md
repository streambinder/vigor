# Cycle 047 plan

Knowledge data first, one validation guard, no consumer
changes. Declare the scale, class caps, anchors and ordering
pairs in `knowledge/features/difficulty.json`. Reprice the
catalog records in place, difficulty field only, with a
one-off script kept outside the repository. Add fail-closed
difficulty validation to the knowledge bootstrap beside the
other catalog fields. Guard the shipped catalog in the
knowledge suite against the declared rules. Verify locally
with the knowledge suite and coverage, then branch CI
including knowledge-docker on the exact head before the
pull request opens. One signed commit, spec and
implementation together; ratification and merge stay with
the owner.
