# Cycle 056: block shape reaches selection

**Feature Branch**: `feat/056-supersets-block-shape`

**Created**: 2026-12-30

**Status**: ratified by the owner on 2026-12-30. Open
decisions remain.

**Input**: a guided generation under a methodology whose
knowledge record declares a fixed block size (two activities
per block, three to four repeats) failed every attempt at the
deterministic gate: a work block held one activity, outside
the declared range. Three harness attempts, nine internal
attempts, the same violation each time, and no session served.

## Investigation outcome (hypothesis-first)

The gate is not the regression. The block-shape gate and the
declared ranges arrived in cycle 041, before the baseline run
that generated the same methodology successfully; the baseline
log already carries the same gate violation once, recovered on
retry. None of the cycles merged between the baseline and the
failure (051 lifecycle fidelity, 052 prompt constraints, 053
slider progression, 054 duration load rules) touches the gate,
the slot budget, opener placement, or the duplicate-pattern
drop. The trigger is the request shape, not a code change: a
targeted request for two agonist muscle groups under the pair
methodology, with a contraindicated pattern in force and a
pinned opener.

The day-zero path, reconstructed from the persisted log:

1. Selection never saw the methodology record. The selection
   prompt carried the methodology identifier, the primary
   muscles, and the element note, but not the knowledge
   description that states how block partners relate, nor the
   declared shape. It selected nine work exercises plus the
   opener: the prompt count included the opener slot while the
   element note said the opener sits outside the work budget,
   so the work count itself could not fill whole pairs. The
   composition was almost entirely compound weighted stations
   of one movement pattern, because the targeted pool and the
   primary-muscle rule reward exactly that.
2. The load node grouped them as press-with-press pairs, which
   the knowledge description forbids, or, on correction
   retries, paired the opener with a work exercise and split
   its minutes across repeats, because the declared-shape line
   said every work block holds two activities and never named
   the pinned-opener exemption the gate grants.
3. Deterministic post-load transforms then broke blocks the
   load node had emitted whole: opener placement extracted the
   opener and orphaned its partner; the duplicate-heavy-pattern
   drop, active under the contraindicated pattern, removed the
   second station of each same-pattern pair and orphaned the
   first. Survival appends, exclusion and contraindication
   filters, and cleanup can orphan a partner the same way.
4. The gate correctly rejected the singleton. Its violation
   named no exercise, and the restart ranking blamed the load
   node in every round. A load-only restart reuses the exact
   exercise set whose count and composition cannot form whole
   clean pairs, so the transforms broke a block again in all
   nine attempts. With the selected set, no pairing exists that
   satisfies the shape and the duplicate-pattern rule at once:
   four weighted stations of one pattern had only two clean
   partners between them.

The declared shape is correct semantics. A pair methodology
serving singleton blocks is not serving the methodology, the
pinned opener and finisher already carry the one legitimate
singleton exemption, and the other declared shapes (straight
sets, rounds, sustained) show the range is a real per-methodology
invariant, not an over-strict reading of one record. Generation
and correction are wrong, at three layers: selection lacks the
record and miscounts the opener, the load shape line hides the
pin exemption and the duplicate rule, and the correction loop
restarts downstream of the defect.

## Proposed semantics

1. Selection reads the methodology record. When the record
   declares a block shape and the program is not explicit, the
   selection prompt carries the knowledge description, the
   declared activity and repeat ranges, and the rule that the
   selected work exercises fill whole blocks with partners the
   description admits. The description stays the only place
   pairing semantics live; code extracts the declared ranges.
2. The selection count is work exercises only. A pinned opener
   is additional to the count, never one of the counted work
   exercises. A fixed block size above one rounds the priced
   slot budget down to whole blocks before reservation, so an
   odd budget cannot hand selection a count the shape cannot
   hold. A budget below one whole block stands: the prompt cap
   or duration that priced it wins, and the gate keeps the
   final word.
3. The load shape line names the pin exemption: a pinned
   opener or finisher sits alone in its own block outside the
   shape, is never paired to fill a block, and its minutes are
   never split across repeats. The element note says the same
   for the opener.
4. The duplicate-heavy-pattern rule is stated where selection
   and load can honor it. While a contraindicated pattern is in
   force, both prompts carry the rule and its consequence: the
   second same-pattern compound weighted station in a block is
   removed deterministically and its partner is left alone
   outside the shape, so selection must provide enough clean
   partners and load must pair accordingly.
5. The gate violation names the broken block's exercises, so
   correction feedback identifies the orphan instead of
   restating the range.
6. A block-shape rejection restarts from selection at the
   earliest. The restart ranking still decides every other
   defect, and a shape ranking that already names selection or
   an earlier node stands; a ranking that blames the load or
   copy node is floored to selection, because the selected
   count and composition decide whether whole blocks can form
   and a load-only retry reuses the set that just failed.

## Rejected alternatives

- Weaken the gate or exempt singleton blocks: serves a session
  that is not the declared methodology and hides the selection
  defect. The shape is a true invariant with a pin exemption
  already.
- Relax the knowledge declaration to one-to-two activities:
  rewrites the methodology to fit the defect; the description
  and the served history both say pairs.
- Deterministic re-pairing of orphaned activities after the
  transforms: pairing is the model's judgment, and in the
  failing composition every re-pairing recreates a
  duplicate-pattern stack or drops booked work. It would mask
  a selection that cannot form blocks.
- Load-prompt wording alone: the first attempt already paired
  correctly around the opener and still failed, because the
  selected composition had no clean pairing.
- Restart floor alone: selection would re-run without the
  record, the count fix, or the duplicate rule, and could
  repeat the composition.

## Scope

Selection and load prompt extraction, the slot budget rounding,
the element note, the gate violation text, and the restart
floor. No knowledge change, so no re-embed implication beyond
the standing master-only rule. No migration. An explicit
program keeps its literal structure and every exemption it has.

## Residual

A survival append, exclusion removal, or contraindication drop
can still orphan a partner after load; the gate now routes that
to a selection restart with the orphan named, instead of a
load-only loop. Whether a shape-aware survival append should
refuse or join a block is its own decision. An exclusive-subset
request can still starve clean partners inside the subset; the
subset wins by cycle 052 precedence and the shape gate keeps
the final word.

## Open decisions

- Spec ratification and merge.
- Whether a shape-aware survival append (join a block below the
  minimum, or refuse recorded) should land as its own cycle.
- Whether an exclusive subset that cannot form whole blocks
  should record a shape conflict at derivation time.
