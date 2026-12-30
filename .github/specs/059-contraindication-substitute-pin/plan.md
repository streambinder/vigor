# Cycle 059 plan

Pass the extracted contraindicated patterns into element
resolution, the one deterministic pick surface that never
received them. The constraint node already runs before
resolution in the DAG, so no node order changes. An explicit
program passes no patterns and stays literal.

Filter substitution candidates with the canonical matcher
(`matchesContraindicatedPattern`) in both passes of
`substitutionFor`: the same-pattern preference and the
same-muscle fallback. Report whether a contraindicated
candidate was the last one standing, so the hard-floor
conflict record can name the contraindication when no safe
substitute exists. No safe substitute, no pin.

Bind pin identity by element index. `softPin` records the
index of its source element at creation, substitute and
direct pins alike. The final element-binding loop writes the
pinned exercise identity onto that element directly, instead
of matching mention, source and kind across a kind rewrite.
Absorbed openers keep clearing their identity; they hold no
pin.

Regressions use fixture exercises only, in the day-13 shape:
a finisher element correlated to an unservable catalog
exercise, a pool whose first same-muscle candidate carries
the contraindicated tag and whose second is safe, and the
patterns in force. Assert the safe substitute pins, the
recorded element carries its identity, and the deterministic
gate exempts it. Cover the no-safe-substitute degradation
and its conflict reason, the exercise-kind shape that
previously served the contraindicated substitute silently,
and the demoted-opener identity. Existing resolution tests
keep passing with no patterns in force.

Verify with the backend suites locally, then branch CI on
the exact head before the pull request opens. No knowledge
change, no re-embed. One signed commit, spec and
implementation together. Acceptance after merge is the
identical pilot relaunch; no pilot runs in this cycle.
