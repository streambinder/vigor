# Cycle 061 plan

Investigation first: replay the persisted served structures of
the seed-42 runs offline under the current formula and under
each candidate calibration, at zero spend. Confirm the replay
reproduces the recorded demand mean before trusting any
variant. Decompose the demand gap into difficulty, dose, load
and rest factors so calibration fixes scale defects and does
not mask product measurements.

Athlete second. Effective capacity becomes declared capacity
discounted by fatigue only; the skill multiplier, skill state,
growth and detraining leave. Reference dose moves to 0.65 of
the bodyweight maximum and eight loaded repetitions. The load
factor steepens to `0.4 + 0.6 * kg/anchor`. Challenge and
completion bands align with the adaptation band 0.7-1.1.
Soreness gain rescales so the still-sore threshold is reachable
by hard work only.

Profiles third: declared capacities rescale times 0.8 in data
for all sixteen profiles, skill data leaves, and the capacity
comment states the new meaning. No formula derives capacity
from labels; the values stay declared.

Oracle and engine last. The readiness anomaly leaves; metrics
stay. The engine passes pre-session fatigue and the fatigue
sensation threshold enters the reachable range. The oracle
version is 2, carried in manifest and report.

Fixture tests cover the anchor point (average difficulty at
reference dose for a reference capacity), the novice stub
range, challenge band edges, soreness reaching still-sore
after a hard session and not after a moderate one, and
readiness producing metrics without anomalies. Verify the
lifecycle suite with coverage, then branch CI on the exact
head before the pull request opens. One signed commit, spec
and implementation together. Ratification and merge stay with
the owner.
