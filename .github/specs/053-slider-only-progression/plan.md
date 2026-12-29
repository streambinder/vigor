# Cycle 053 plan

Load targets first. `extractLoadTargets` and `loadTargetsFor`
take the fresh per-muscle challenge map the feedback
derivation already resolves, and the generation wiring passes
it. One generic helper reads an exercise's primary muscles
against the map: challenge 2 anywhere holds, else challenge 0
anywhere progresses. `anchoredTarget` applies the easy double
progression to an unrated anchor under challenge 0 and holds
under challenge 2; rated anchors never read the map.
`similarPriorWeight` takes the fraction to apply, so the
caller passes the declared prior fraction or 1 under a fresh
challenge 0. The plan path passes no challenge and keeps its
targets.

Tier second. `loadTierOf` caps a challenge-0 session at
moderate. Rest, cautious, capacity, and readiness already
derive from the tier, so no consumer changes. The existing
test case that encodes the old behavior changes with the
design, and 12/36/48-hour cases join it.

Prompt third. `feedbackPromptNote` appends the
barely-challenged line for fresh challenge-0 muscles outside
the rested and joint-pain sets, in canonical order.

Deload last. The exercise signal records the most recent
session's proposed and executed dose beside the rating
fields, and the history node guards the stalled deload for
an unrated exercise executed at or above the proposal.

Fixture tests cover progression, hold, and rated precedence;
tier and headroom at 12, 36, and 48 hours; the prompt line
and its exclusions; the deload both ways; the prior with and
without challenge 0. No knowledge change, no paid run, no
lifecycle run in CI. Verify the backend suite with coverage,
then branch CI on the exact head before the pull request
opens. One signed commit, spec and implementation together.
Ratification and merge stay with the owner.
