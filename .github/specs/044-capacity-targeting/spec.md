# Cycle 044: per-muscle capacity in targeting, no calibration phase

**Feature Branch**: `feat/044-capacity-targeting`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The owner
chose this cycle on 2026-12-29 and decided the same day that
the user calibration phase is removed entirely inside it.
The open decisions below are not settled by this cycle.

**Input**: a live validation read the home per-muscle
percentages as capacity and found targeting inverted against
them: an auto session trained only the highest-percentage
group, and a corrective prompt swung to the two lowest. The
owner chose per-muscle capacity in targeting as the next
cycle, decided the home per-muscle section adds nothing for
the end user and is removed with the API surface that served
it, and then decided the calibration phase goes too: a new
user gets the full product from the first session. This spec
records what the percentage actually is, why targeting on it
would be wrong, what enters targeting instead, and why the
calibration phase is not load-bearing.

## Investigation outcome (hypothesis-first)

1. **The displayed percentage is proficiency, not
   capacity.** The home section rendered a per-muscle
   proficiency percentage from the progress API. Each value
   is the highest effective exercise difficulty ever
   demonstrated for that primary muscle, decayed with a
   30-day half-life and a 30 percent retention floor,
   divided by the hardest catalog difficulty for the muscle.
   High means the user has demonstrated hard work for the
   group; low means no hard primary work is on record, or
   it decayed. It says nothing about freshness, recent
   load, or weekly volume. The denominators are elite
   outliers (the hardest catalog exercise per group), so
   percentages are not comparable across groups either. The
   validation reading — high as already trained, low as
   fresh — was inverted. Targeting emphasis or rest on this
   datum would rest the most capable groups and emphasize
   the least demonstrated ones for the wrong reason.
2. **Proficiency already is a generation input, in its
   proper place.** Retrieval caps exercise difficulty at
   proficiency plus a progressive margin per muscle.
   Capability belongs to exercise difficulty selection, not
   to muscle allocation. This cycle does not move it.
3. **The real per-group state exists and targeting never
   sees it.** The recent-load derivation (cycle 031) knows
   each group's driving tier, hours since the driving
   session, and fractional sets; the weekly fractional
   series knows each group's last-seven-days volume. The
   targeting decision state carries neither: it lists
   trainable muscles with exercise counts, goals,
   constraints, global recovery modifiers, and history
   prose. Rest reaches targeting only as a no-vote rule,
   cautious groups only as downstream load scaling, weekly
   volume only as a reservation cap gate that Jev primaries
   outrank. The pinned knowledge already declares the
   weekly dose-response curve to this node; the state never
   gives the decision model the user's numbers to apply it.
4. **The observed mono-muscle sessions are not proof that
   capacity was missing.** Reservation survival and block
   shape defects fixed in cycle 041 explain the first; a
   prompt-derived muscle subset disabling the soft coverage
   threshold explains the second, and remains an open
   decision. What remains genuinely unjudged is allocation
   balance: emphasis can land on a group already near its
   weekly volume cap or hard-loaded two days ago, and a
   group with no weekly work competes on equal footing with
   one carrying a full week.
5. **The calibration phase gates the product on a count,
   and the mechanism that actually starts a user low does
   not need it.** While any group had fewer than two
   demonstrating sessions, generation was Auto-only: prompt,
   methodology, goals, muscles, exercise type, flags, and
   the warmup/cooldown choice were rejected, the gym and
   sticky prompts were suppressed, exercise shuffle and plan
   generation were refused, and deterministic reservation
   plus uncapped injection forced coverage of the
   undemonstrated groups. The load engine never received
   any of that state: a first-session load is a conservative
   prior, and feedback progression anchors every following
   session. Start low and progress by feedback already
   holds without a phase, a gate, or a percentage. The one
   silent internal effect worth keeping is difficulty
   reach for a group with no proficiency baseline: confining
   it to the progressive margin above zero would strand a
   veteran's never-primary group on trivial exercises, so
   retrieval applies no difficulty ceiling where no baseline
   exists. No gate, no UI, no percentage follows from it.

## Semantics proposed for ratification

Capacity in targeting means **remaining stimulus headroom**
for the group, judged from two recorded facts and nothing
else: fractional sets in the last seven days, and the most
recent driving load (tier and hours ago). The decision
model weighs them under the pinned weekly dose-response
fact: emphasis prefers groups with low weekly volume and
no recent hard load; maintenance or rest fits groups with
high weekly volume or a recent hard load; the windows
overlap and never add. No new threshold enters code: the
numbers render as state, the curve is knowledge, the
judgment is the decision model's.

Precedence is unchanged and capacity sits below all of it:
explicit user muscles, prompt elements, and pins outrank
it, and an explicitly requested group is annotated as
requested so the vote never re-rests it. Still-sore and
load rest keep their no-vote rule. Cautious groups are
already lightened downstream, so capacity alone does not
rest them. Challenge emphasis, the weekly cap gate, and
the soft coverage threshold keep their reservation order.
Readiness is not fed in: the homepage score and the
generation health modifiers already own global recovery,
and the same load must not be counted twice. Partner
generation and explicit programs derive no capacity state,
on the same boundary as load restraint. Capacity never
forces a mono-muscle session, never overrides an explicit
request, and changes nothing deterministic: it informs one
vote.

The home per-muscle section is removed, not renamed: the
owner decided it adds nothing for the end user. The
progress API serves neither the proficiency percentage nor
any calibration map. Proficiency computation stays
internal, where retrieval difficulty filtering and shuffle
alternatives consume it. No other consumer of the removed
surface exists: the app was its only client, and cockpit,
sharing, and generated clients carry no trace of it.

There is no calibration phase. Every generation input —
prompt, methodology, goals, muscles, exercise type, flags,
warmup/cooldown choice, gym prompt, sticky prompt — is
honored from the first session; exercise shuffle and plan
generation are available from the first session; the home
shows no calibration card, the generation modal locks
nothing, and the training detail carries no calibration
note. Coverage of undemonstrated groups is ordinary
targeted coverage, never a forced reservation tier. The
first-session load prior is named `prior` everywhere,
including the methodology knowledge. The proficiencies
table and its recording stay: retrieval difficulty
filtering and shuffle alternatives consume them, and no
migration runs. This supersedes the calibration clauses of
cycles 014 (sticky prompt suppression), 022 (gym prompt
suppression), 024 (calibration context), 028 (plan
generation refusal), and 041 (generation locks); completed
specs are not edited. The cycle 041 open decision on the
warmup/cooldown toggle during calibration closes by
construction: the toggle is always visible in training
mode and always honored.

Compatibility: an old app against the new backend fails
open — the absent calibration map reads as calibrated and
the gates are gone. A new app against an old backend still
meets the old gates, so the app update ships after the
backend deploy.

## Open decisions

- Ratification of this spec and merge of the pull request.
- Whether the decision model ignoring the capacity state
  in live use justifies a deterministic post-vote
  reconciliation, which this cycle deliberately does not
  add.
- Prompt-derived muscle subset disabling the soft coverage
  threshold (cycle 041), unchanged here.
- Difficulty data recalibration (cycle 042), which also
  bounds proficiency reliability.
