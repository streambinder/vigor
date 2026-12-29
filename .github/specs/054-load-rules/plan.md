# Cycle 054 plan

Declare the load kind in
`knowledge/features/methodologies.json`: `kind: rep_range`
on the six existing load rules, and a duration load rule
with a prior fraction on the three duration-based records.
Append the load rules prose to the three descriptions: the
dose is duration, intensity follows the description, a
weighted station takes its load only from the load targets,
and an untargeted station emits weight 0. The model load
type gains the kind and prior fraction fields so the
bootstrap carries them; a knowledge test pins every
declaration against `duration_based`.

Extraction branches on the declared kind. The rep-range
path is unchanged, including the plan prescription, which
declares its kind explicitly. The duration path prices
loadable work exercises including duration-mode ones, with
reps 0: rating-only anchor movement through the declared
class steps, priors scaled by the methodology fraction,
and no target invented without a similar anchor or a
bodyweight.

The load prompt derives the kind from the methodology
record. A duration target renders as exact weight with a
duration dose; the system rules state the exact-target rule
and weight 0 for an untargeted weighted exercise, replacing
the positive-weight requirement. Regenerate the template
code with the pinned generator.

The load node records the priced targets on its step,
overwriting any model echo. The service reads the kind from
the chosen methodology record and the targets from the
step, exempts untargeted weighted stations from the
missing-weight validation in a duration methodology, and
passes both to the deterministic gate. The gate violates an
untargeted positive weight on a weighted work station,
with pin and explicit-program exemptions.

Regressions cover duration anchors per rating, scaled
priors from similar and bodyweight bases, duration-mode
inclusion, no-prior absence, prompt rendering, gate
violation and exemptions, and the knowledge declaration.
Verify with backend and knowledge suites locally, then
branch CI on the exact head before the pull request opens.
Knowledge re-embed runs on master only. One signed commit,
spec and implementation together.
