# Cycle 074: feasible block shape under pattern rules

**Feature Branch**: `feat/074-feasible-block-shape`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2027-01-01 («Ratifico
073–077, mergia bottom-up e deploya»). Option A ratified.

**Input**: lifecycle campaign 2026-12-31, rerun 071, obese
grouping chunk (`chunk4-grouping-obese.md` in the campaign
evidence). In the linear stack this cycle sits after 073,
stacked on `feat/073-typed-pool-empty` (commit `a569f47b1`,
itself on master `eec323a53` with 069-072 merged), so the
stack merges bottom-up in one line. Ratified
cycle 065 caps do not change: 12 turns, 240 s loop, 90 s per
turn, 2 text continuations.

## Investigation outcome (hypothesis-first)

Mechanism proved from the rerun 071 traces: the declared
methodology shape is 6-10 activities per block, repeats 2-3,
45 minutes, with contraindicated patterns in force and pins on
one compound station and one cardio station. The servable pool
holds 10 stations, so the cycle 071 pool cap leaves the shape
at 6-10. The composition is 5 compound loadable stations of
one true movement pattern, 3 compound loadable of a second
pattern, 1 isolation loadable, and 1 cardio duration station.

Under a contraindicated pattern, a work block may hold at most
one compound weighted station per true movement pattern
(deterministic drop in finalization, gate violation behind
it). Weight 0 on a loadable station is missing weight, a
duration dose on a reps-only station is a mode mismatch, so
neither escape is legal. The largest gate-valid block is
therefore 4 stations: one compound of each pattern, the
isolation, and the cardio. Four is below the declared minimum
6, so the conjunction of shape, pattern rule, missing weight,
and mode is unsatisfiable: 9 internal attempts, 48 validate
calls, 219 violations, zero valid drafts, death at the
ratified 12-turn cap. The cap is not the cause. A paired
grouping draft was otherwise valid under a different
methodology, which proves the model can compose the session;
the preselected shape is what no draft can satisfy.

Three secondary parity defects ride the same traces:

- Modifier vocabulary is absent from schema and prompt. The
  tool schema declares modifiers as free strings; the prompt
  renders the modifiers section only when the valid set is
  non-empty, and here it is empty, so the model never sees
  that the valid set is empty. 32 unknown-modifier violations
  guess semantic synonyms in rotation, and the validate
  feedback names neither the valid set nor the empty emit.
- Pin parity: the deterministic drop does not mark a pinned
  compound station's pattern as loaded, so a second station
  of that pattern survives finalization; the gate does mark
  it and violates on the survivor. The finalized artifact
  carries a violation the prompt note says is removed
  deterministically.
- Dose mode is reported twice for one fact: validate flags a
  reps-only station programmed with duration, and the gate
  flags the same station again as mode mismatch.

## Decision options

- **A. Feasible effective shape (implemented here, draft)**:
  the effective shape caps at the largest block the pattern
  rules admit from the servable pool, extending cycle 071
  from pool count to feasible block. The preselected
  methodology stands; here the shape becomes 4-4 and the
  repeats maximum widens by the same station-visit formula
  as 071, `ceil(3 * 6 / 4) = 5`, so duration stays reachable.
  Coherent with the 071 decision for small pools.
- **B. Relax the duplicated-pattern rule for rounds shapes**:
  in a long rotating block the same pattern returns after a
  long pattern-level recovery, and the rule was written for
  paired blocks. This touches the joint-load rationale; it
  is a safety semantics decision, not taken here.
- **C. Declare an infeasible preselection**: when the declared
  shape and the pattern rules exclude each other, the product
  names the conflict and re-chooses the methodology or serves
  an equivalent grouping with the conflict in the copy. This
  changes how hard a user preselection binds; not taken here.
- **D. Free grouping under the declared methodology**:
  validate accepts paired blocks under a rounds shape. This
  rewrites the knowledge semantics silently; rejected as a
  silent acceptance. The paired draft stays invalid in this
  cycle, pinned by the regression.

## Design

- **Feasible block size, generic over catalog data.** When a
  contraindicated pattern is in force, the feasible block
  size of the servable shape pool (distinct stations, opener
  pin outside, as in 071) is the largest block the gate
  admits: every station that is not a compound, loadable,
  reps-only station is free (isolation, unweighted, and
  duration or either-mode stations can never be the second
  compound weighted station of a pattern), plus the largest
  set of compound loadable reps-only stations whose true
  movement patterns are pairwise disjoint and clear of the
  pinned stations, which count as the first of their
  patterns and never duplicate each other, exactly as the
  gate reads them. Mechanic, loadable, mode, and movement patterns are
  catalog data; no exercise, methodology, or language is
  named in code. Without a contraindicated pattern the
  feasible size is the pool size and 071 behavior is
  unchanged.
- **One cap value everywhere.** The effective shape caps on
  the smaller of pool size and feasible block size through
  the existing 071 helper, so activities range, repeats
  widening, prompt rules, selection note, validate gate,
  slot budget, finalization record, and the service gate
  extraction all read the same effective range. The slot
  budget caps at the cap value when the cap falls below the
  declared minimum, as 071 caps it at a small pool; a cap at
  or above the declared minimum leaves the priced budget to
  the pool cap alone, so multi-block methodologies keep
  their slots. Prompt rules and validate metrics also report
  the feasible block size beside the servable pool, so the
  model sees why the shape moved. The selection note states
  the feasible size and the pattern rule when feasibility,
  not pool count, is the binding cap.
- **Pin parity.** The deterministic drop marks a pinned
  compound weighted station's patterns as loaded, exactly as
  the gate does: the pin itself is never dropped and never
  counts as the duplicate, and a later non-pin station of
  the same pattern is removed deterministically instead of
  surviving into a gate violation. The prompt note states
  the same reading: a pinned heavy station counts as the
  first of its pattern.
- **Closed modifier vocabulary.** The validate tool schema
  enumerates the valid modifier IDs from the request, which
  retrieval builds from knowledge and equipment data; an
  empty vocabulary closes the array at zero items with a
  description that says to emit an empty array (an empty
  JSON Schema enum is not a valid schema, so the empty case
  uses the item cap, with the same closed meaning). The
  prompt always renders the modifiers section: the valid IDs
  when any exist, and the declared absence with the empty
  emit when none do. The system prompt names modifiers
  beside exercise IDs and kilograms as never invented.
  Validate feedback for an unknown modifier names the valid
  set, or the empty emit when the set is empty.
- **Dose-mode dedupe.** Validate keeps its precise local
  mode violation and suppresses the gate mode-mismatch
  violation for a station it already flagged for the same
  fact. A mode mismatch finalization itself creates still
  surfaces through the gate, because no local flag covers it.
- **Gate stays generic.** `DeterministicGate` keeps checking
  the caller-extracted range and the pattern rule as today;
  only the extraction and the drop parity change.

## Regression rule

Single-generation replicable, so one integration regression,
red before and green after, plus unit coverage. The fixture
is the proved composition in miniature: declared shape 6-10,
repeats 2-3, 45 minutes, contraindicated patterns in force,
pool of 10 (5 compound loadable of pattern one, 3 of pattern
two, 1 isolation loadable, 1 cardio duration), pins on a
pattern-one station and the cardio, empty modifier
vocabulary.

- Red before: a 6-activity block violates block shape on the
  finalized block and the duplicated pattern; four paired
  blocks violate block shape on every block; no draft
  validates. An invented modifier draws feedback with no
  valid set; a reps-only station with a duration dose draws
  the same fact twice.
- Green after: effective shape 4-4, repeats 2-5, feasible
  block 4 and servable pool 10 declared in prompt and
  metrics; one 4-activity block (cardio pin, pattern-one
  pin, one pattern-two station, isolation) at widened
  repeats validates with zero violations and commits.
- The paired 2-activity grouping under the declared shape
  stays invalid after the fix: the methodology semantics is
  not rewritten in silence. It becomes valid only under a
  ratified B, C, or D, and then this test declares that
  semantics instead.
- Unit cases: feasible size for the fixture composition,
  unconstrained pool unchanged, multi-pattern stations,
  pinned duplicates, free station classes; schema enum and
  empty-vocabulary cap; prompt section always rendered;
  feedback naming the valid set; pin drop parity; dose-mode
  single report.

## Out of scope

- No change to ratified harness caps. No lifecycle rerun in
  this cycle; the parent reruns the campaign profiles after
  merge bottom-up.
- No knowledge change: declared ranges and the pattern rule
  stay as ratified data. Options B, C, and D stay open for
  the owner; A awaits ratification as recorded above.
- The DAG load node still extracts the shape from the
  selected work count (explicit programs only, as in 071);
  the DAG selection note reads the feasible size over its
  filtered pool.
