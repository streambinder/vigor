# Cycle 067 plan

Two mechanisms align with the soft pins, nothing else moves.

`enforceExplicitPinLoad` in `backend/llm/dag.go` runs after
the load node, the contraindication filter, and the rest
filter, only for an explicit program. Each pin absent from
the work program goes through `appendSurvivalBlock` with the
cycle 050 guard: avoid-list and loadable weight validity
apply, rest is cleared because the literal program already
wins rest in the selection. Repeats read the prompt
constraint cap, then the methodology repeat range minimum,
then two; a repetitions cap clamps the restored activity.
Records mirror `enforceSoftPinLoad` and ride the selection
step conflicts and survivals.

`JudgeInput.ExplicitPinIDs` carries the pin IDs from the
service layer, which owns the pinned exercises. The
deterministic gate in `backend/llm/judge.go` checks presence
in the work program in the soft-pin form, exempting only a
pin whose conflict record names the avoid-list refusal.
Duration enforcement, prompt constraint exemption, selection
enforcement, and knowledge data do not change, so no
re-embed.

Fixture tests beside the code cover the restored dose, the
schema caps, the opener pin, both refusals, and the gate
presence cases. Verify formatting, the backend suite with
coverage, then branch CI on the exact head before the pull
request opens. One signed commit, spec and implementation
together. Ratification and merge stay with the owner. No
paid run, no lifecycle run in CI, no local embedding
bootstrap.
