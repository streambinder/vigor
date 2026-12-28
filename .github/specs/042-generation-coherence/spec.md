# Cycle 042: generation coherence repairs

**Feature Branch**: `feat/042-generation-coherence`

**Created**: 2026-12-28

**Status**: ratified by the owner on 2026-12-28. The open
decisions below are not settled by this cycle.

**Input**: one completed 25-minute superset session, pull-up bar
only, hypertrophy and posture goals, was validated against its
feedback. The first blocks served advanced calisthenics rated OK;
the later blocks served a lateral neck stretch inside a work
pair, a side-lying bodyweight arm exercise, and two light floor
exercises, all rated too easy. The copy claimed a neck-load
exclusion while serving the neck stretch. The user substituted
the stretch pair by editing exercise names in the feedback modal;
the names changed while image, instructions, and the rating
anchor stayed on the generated exercises.

## Investigation outcome (hypothesis-first)

Each defect was traced on the code and the knowledge data before
any change. The mechanisms, with the alternatives challenged:

1. **Difficulty incoherence.** No difficulty-coherence concept
   exists anywhere in the system, and the one difficulty datum
   is too compressed to reveal this mix: 517 of 1,411 exercises
   sit at exactly d45, the served exercises span d25-d45, and a
   side bridge rates equal to an L-pull-up. Retrieval enforces a
   proficiency ceiling and the methodology minimum, never a
   floor relative to demonstrated level. The selection prompt
   demotes difficulty to a tie-breaker between near-equal
   options. The load node receives no difficulty at all and has
   no intensity lever for unloaded bodyweight work, so trivial
   exercises are dosed inside the methodology rep range where
   they cannot reach the declared stimulus. Equipment scarcity
   is ruled out at catalog level: 306 non-mobility exercises at
   or above the supersets floor are servable with a pull-up bar
   alone, harder alternatives existed for every filler slot.
   Coverage pressure is ruled in as contributor: eight priced
   slots and a six-of-seven soft coverage threshold at 25
   minutes force near-full-body breadth, and the presented pool
   is similarity-ranked with no difficulty term.
2. **Stretch served as work.** Eligibility is already declared:
   `is_mobility` marks mobility-only exercises, only the
   mobility methodology admits them as work, and classic work
   retrieval filters them out. Selection cleanup is phase
   strict. The leak is the load node: its cleanup builds one
   union of work, warmup, and cooldown pools, so a
   cooldown-selected stretch re-emitted inside a work pair
   survives every deterministic check, and the load prompt
   carries no rule against moving an exercise across phases.
   The judge coherence criterion names this defect but at minor
   severity, and minor-only findings serve without loop-back.
   A second direct class exists in the data: eleven
   Stretch-pattern exercises carry `is_mobility: false` and are
   selectable as work today, while no knowledge test ties the
   pattern to the flag. The neck-load exclusion survived
   because its matcher matches zero catalog exercises: no
   exercise carries the tag, and the served stretch carries
   neither token; whether a gentle lateral stretch is direct
   neck loading at all is an open decision, not assumed here.
3. **Feedback rename as substitution.** The rename is a
   ratified display label from cycle 001, with statistics and
   progression explicitly keeping the original identity. Live
   use shows the affordance reads as exercise substitution:
   the name field is unlabelled free text, the edited name wins
   only in the detail list and the text summary, and image,
   instructions, muscle chips, and the rating row stay on the
   generated exercise. No backend consumer reads the edited
   name; every signal, history line, proficiency update, and
   load anchor resolves identity from the generated exercise
   ID and dose from the actuals, so the substitute's dose and
   rating train the generated exercise's progression. The
   field is also volatile free text, in tension with the
   canonical-ID principle ratified in cycle 035. A proper
   catalog swap at feedback time is a feature: performed
   identity distinct from the immutable proposal, consumer
   split between rating anchor and load anchor, picker UI, and
   ten-locale strings. It is not implemented here; it waits on
   the owner's ratification as an open decision.

## Absolute principle

Knowledge stays in knowledge/features. The coherence rule is
declared as knowledge: a pinned fact at selection, mirrored to
load, stating the stimulus test in words rather than difficulty
arithmetic. It takes the pinned slot of the acute-stretching
fact, which unpins to relevance ranking so selection keeps a
semantic slot inside its cap; the stimulus rule governs every
selection, the stretching timing only some. Words, because the
difficulty values themselves would have blessed the observed
session. Code only renders the difficulty
field the catalog already declares onto the load lines, the
same extraction the selection lines already perform. Phase
integrity in load cleanup is pool extraction, the same
precedent as selection cleanup and cardio admission: no
exercise, muscle, language, or methodology is named in new
code. The eleven Stretch-pattern records flip their declared
eligibility flag in knowledge data; dynamic Mobility-pattern
records keep theirs. No deterministic difficulty-spread guard
is added: it would pass the observed session and belongs to
the prompt, not the backend.

## Requirements

- Load cleanup closes the mobility phase leak: a mobility
  exercise the selection did not place in work is removed from
  a work routine and recorded, however the load node re-emits
  it; the same exercise in its own phase, and mobility work
  the selection did place, stand. The load prompt states the
  phase-binding rule, and the selection prompt binds each pool
  to its phase.
- Every Stretch-pattern exercise in knowledge declares
  `is_mobility`, armed by a knowledge test over the catalog,
  so stretch eligibility has one declared truth.
- Selection receives the tier-coherence rule as a pinned
  knowledge fact: every work exercise must be able to reach
  near-failure at a dose inside the methodology rep range for
  this user; advanced compound work is not paired with
  unloaded isolation that cannot be loaded or progressed to
  that stimulus when a harder same-muscle alternative is in
  the pool. The selection prompt no longer demotes difficulty
  to a near-equal tie-breaker.
- The load node sees each exercise's declared difficulty on
  its programming lines, so dose can respond to tier for
  unloaded work.
- The feedback modal no longer offers the exercise name as
  editable free text. The name renders read-only; a rename
  stored by an earlier version survives a feedback re-save
  unchanged, so historical records are not silently erased.
  This revokes the cycle 001 display-label affordance on the
  evidence of live substitution use; the stored field and
  backend contract stay for compatibility.

## Open decisions for the owner

- Proper catalog exercise swap at feedback time, and whether
  swap also belongs in the workout view beside the existing
  random shuffle. Until ratified, substitution before
  completion goes through shuffle; the rating keeps anchoring
  to the proposed exercise (cycle 035).
- Difficulty data recalibration: the d45 pile and cross-muscle
  inversions cap what any difficulty-based reasoning can do.
  An audit pass over the catalog is data work, not this cycle.
- Whether the neck-load exclusion should cover neck stretch
  and behind-neck work, with the vocabulary claim reworded and
  exercises tagged in knowledge; five further exclusion slugs
  match zero catalog exercises and want the same audit.
- Dynamic Mobility-pattern exercises that remain work
  eligible, and loaded mobility exercises currently excluded
  from all non-mobility work: explicit per-class decisions.
- Judge coherence severity and a mobility gate mirroring the
  cardio gate, if phase integrity plus data truth prove
  insufficient in live use.

## Out of scope

Catalog swap implementation, difficulty recalibration,
exclusion-vocabulary audit, capacity-driven targeting,
deterministic difficulty guards, backend rejection of the
stored rename field for older clients.
