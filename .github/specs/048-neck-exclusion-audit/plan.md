# Cycle 048 plan

Knowledge data first, one declaration, one guard, no matcher
changes. Audit the twelve contraindicated families against
the shipped catalog: matcher counts, tag counts and the
records behind each family. Tag the silent families in the
canonical English records with a one-off script kept outside
the repository. Declare every family in
`knowledge/features/constraints.json`: ID, phrase, scope in
words and a minimum tagged count. Extend the knowledge
vocabulary guard to read the declaration, compare it with
the canonical constraint vocabulary and fail loud on an
undeclared tag or a family below its floor. Add the neck
regression to the backend suite with fixture exercises.
Verify locally with the knowledge suite and the backend llm
tests, then branch CI including knowledge-docker on the
exact head before the pull request opens. One signed commit,
spec and implementation together. Ratification and merge
stay with the owner.
