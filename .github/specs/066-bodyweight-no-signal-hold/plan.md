# Cycle 066 plan

One function changes. `bodyweightTarget` in
`backend/llm/load_targets.go` keeps its guards (performed
anchor, executed repetitions, unrated, declared easy
increment) and its challenge 0 branch (easy increment toward
the declared ceiling, ceiling kind at the cap). Every other
signal value, challenge 2 and no signal alike, returns the
executed repetitions with kind `anchor`, mirroring
`anchoredTarget` on the loaded channel. The ceiling note,
feedback channel, recent window, and selection rules do not
change. No knowledge data changes, so no re-embed.

Fixture tests beside the code extend the cycle 064 bodyweight
progression test: the three reset anchors (15, 10, 8
repetitions) and the ceiling anchor hold under no signal;
challenge 0 progression and ceiling cap, challenge 2 hold,
and the rated and duration-mode exclusions keep their
assertions.

Verify formatting, the backend suite with coverage, then
branch CI on the exact head before the pull request opens.
One signed commit, spec and implementation together.
Ratification and merge stay with the owner. No paid run, no
lifecycle run in CI, no local embedding bootstrap.
