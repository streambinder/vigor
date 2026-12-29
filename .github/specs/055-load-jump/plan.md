# Cycle 055 plan

Drop the explicit-program exemption from `loadTargetsFor`
in `backend/llm/load_targets.go`: the function no longer
takes the flag, and only a missing methodology returns nil.
The DAG call site follows. Extraction, classes, anchors,
and priors are unchanged, so an explicit program prices
exactly like guided generation, duration kind included.

The load prompt states the precedence. In
`gen_training_load.qtpl`, the explicit-program bullets name
a prescribed load (kilograms, percent, or RPE wording) as
verbatim and route an unprescribed load to `[LOAD TARGETS]`.
The load-targets section branches on kind and mode: guided
wording is unchanged; an explicit rep_range program gets
exact weight at the program's reps; an explicit duration
program gets the exact-target and weight 0 rules with the
prescribed-load exception. `NodeLoadUser` takes the
explicit flag and renders a rep_range target as weight with
program reps, so no target reps contradict the scheme.
Regenerate the template code with the pinned generator
(`go generate`, qtc v1.8.0).

The service missing-weight validation drops its
explicit-program carve-out for duration-kind methodologies:
an untargeted weighted station emits weight 0 by design in
both modes, a targeted station still must carry its
weight, and a prescribed load on an untargeted station
stands as emitted.

The cycle 054 invented-load gate keeps its explicit
exemption: no record states the loads a program prescribed,
so the gate cannot honor the prescribed-load exception
without false violations. The spec records the residual.

Regressions flip the explicit case in
`TestLoadTargetsForGeneration` to targets present, add a
named-program prior with no similar anchor, pin the prompt
precedence and program-reps rendering for explicit
rep_range, pin the explicit duration exact-target and
weight 0 wording, and keep guided rendering unchanged.
Verify with the backend llm suites locally, then branch CI
on the exact head before the pull request opens. Knowledge
re-embed runs on master only. One signed commit, spec and
implementation together.
