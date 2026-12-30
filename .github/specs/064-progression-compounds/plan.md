# Cycle 064 plan

Anchor first. `collectExerciseSignals` records a performed
anchor for a repetition dose at weight zero, beside the
weighted dose it already records. One extraction feeds the
history node and the plan path, so both read the same anchor.

Targets second. `extractLoadTargets` gains one branch before
the loadable gate: an unrated, non-loadable, repetition-mode
exercise with a performed anchor and a fresh challenge signal
prices an exact repetition target from the declared easy
increment and rep-range ceiling, weight zero, class empty.
Challenge 2 holds, challenge 0 progresses and caps, the
ceiling kind marks the cap. Every other exercise follows the
existing paths unchanged. The load prompt renders a
weight-zero target as exact repetitions, and its rules state
that form.

Notes third. One helper renders the ceiling variant line from
the history anchors, the catalog view, the declared rep
range, and the challenge map. The generation wiring appends
it to the selection and load notes beside the feedback note.
The selection prompt replaces the blanket variety preference
with the continuity rule, and the exercise-variation fact is
amended and pinned at selection. Prompt templates regenerate
with the template compiler; generated files stay committed.

Retrieval fourth. The service computes the recent exclusion
list for retrieval as the recent list minus the resolved
favorite IDs, through one pure helper. The recent list the
generation request carries is unchanged.

Evidence last. The lifecycle session record gains adaptation,
soreness, still-sore, and per-muscle challenge fields. The
engine fills still-sore and challenge from the live request
and execution, and the latent snapshot at end of day. The
oracle and the backend contract do not change.

Fixture tests cover the anchor, progression, hold, ceiling,
and exclusions; the prompt rendering; the ceiling line; the
pinned fact; the favorite exemption; and evidence
persistence. No paid run, no lifecycle run in CI, no local
embedding bootstrap. Knowledge re-embeds on master only after
merge. Verify the backend, knowledge, and lifecycle suites
with coverage, then branch CI on the exact head before the
pull request opens. One signed commit, spec and implementation
together. Ratification and merge stay with the owner.
