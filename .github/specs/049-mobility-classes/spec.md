# Cycle 049: mobility classes and phase gate

**Feature Branch**: `feat/049-mobility-classes`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29. The open
decisions below are not settled by this cycle.

**Input**: cycle 042 left three decisions open: dynamic
Mobility-pattern exercises that remain work eligible, loaded
mobility exercises excluded from all non-mobility work, and
judge coherence severity with a mobility gate mirroring the
cardio gate if phase integrity plus data truth prove
insufficient.

## Investigation outcome (hypothesis-first)

The catalog carries 1,411 exercises, 118 with `is_mobility`.
The flag is authored per record with no provenance; it is the
only eligibility truth. Stretch pattern is coherent after
cycle 042: 88 of 88 declare the flag. Mobility pattern is
not: 15 of 21 declare it, and the six exceptions are not one
class. Ankle circles, elevator, pelvic tilt and the roller
shoulder drill are unloaded mobility drills indistinguishable
from flagged peers; at difficulty 30-35 three of them pass
the strength and supersets floors, so the cycle 042 filler
defect remains reachable through selection. Carioca is a
Mobility and Cardio agility drill, already governed by the
cardio admission declaration. Kettlebell halo is loaded
dynamic mobility and defensible work.

Loaded mobility is real but small. Exactly five flagged
exercises need equipment carrying the declared loadable
trait: two cable rotations and three kettlebell windmills.
Band rotations, band pass-throughs, hangs, rope and roller
stretches carry resistance or support but no assignable
load. The five are legitimate accessory work: rotator-cuff
rotation under cable load and loaded windmill stability.
Flipping their flag would admit them everywhere and remove
them from the mobility methodology pool, because the binary
flag allows one membership only. Admitting all 118 flagged
exercises to any non-mobility methodology would reopen the
cycle 042 defect by construction.

Phase integrity has two remaining leaks outside generation
selection. Shuffle filters primary muscle, difficulty and
equipment but not mobility or routine type, so shuffling a
work activity can introduce a stretch and shuffling a
warmup or cooldown activity can introduce training work.
Swap rejects every mobility exercise entering work, including
in a mobility session and including the loaded class.
Explicit element injection drops a mobility pin even when
the user asked for it, while an explicit program keeps it.
The judge coherence criterion names mobility in work at
minor severity, and minor findings serve without loop-back;
raising the whole criterion to major would pay a full
correction attempt for every coherence reading, including
order and density judgments code cannot express. The exact
part, a flagged unloaded mobility exercise in non-mobility
work, is expressible on declared data and belongs in the
deterministic gate beside unrequested cardio work. The
judge keeps the inexact remainder at minor severity.

## Absolute principle

Knowledge stays in knowledge/features. The four unloaded
drill records declare `is_mobility` in their canonical
records. Which methodologies admit loaded mobility as work
is declared in each methodology record, mirroring
`allows_cardio_work`. The loaded class itself derives from
declared data only: the mobility flag plus the loadable
equipment trait the bootstrap already derives. No exercise,
muscle, language or methodology is named in new code. The
deterministic gate extracts the methodology declaration and
the exercise flags, the same precedent as the cardio gate
and the block-shape gate; it is not a difficulty or stimulus
guard, which stays in the knowledge-injected prompt.

## Requirements

- Ankle circles, elevator, pelvic tilt and the roller
  seated shoulder drill declare `is_mobility`. A knowledge
  test guards the class: a Mobility-pattern exercise with
  no loadable equipment and no Cardio pattern declares the
  flag, so an unloaded drill cannot silently re-enter work
  selection. Carioca keeps the Cardio declaration and
  kettlebell halo keeps loaded work eligibility.
- Methodology work declarations gain
  `allows_loaded_mobility_work`. Strength and supersets
  declare it; every other non-mobility methodology does
  not, and the mobility methodology keeps admitting the
  whole flagged pool. A knowledge test guards the
  declaration set.
- Work-pool retrieval, type availability and methodology
  coverage admit a flagged exercise exactly when the
  methodology is mobility-only, or when it declares loaded
  mobility work and the exercise is loadable. The DAG
  narrows the work pool to the same admission before
  selection, so coverage, compensation and reservation
  injection cannot re-add an exercise the declaration
  excludes; pins stay. Warmup and cooldown pools are
  unchanged.
- An explicit element pin for a loaded mobility exercise
  joins the work pool; an unloaded mobility pin keeps the
  recorded substitution behavior. Explicit programs are
  unchanged and literal.
- The deterministic gate violates an unpinned flagged
  mobility exercise in work when the methodology is not
  mobility-only and the exercise is not admitted loaded
  mobility work. Pins and explicit programs keep their
  exemption. The judge coherence question exempts admitted
  loaded mobility and the mobility methodology, and its
  severity stays minor.
- Shuffle alternatives respect the routine phase: work
  alternatives are non-mobility or loaded mobility, or the
  flagged pool when the current work exercise is itself
  flagged mobility; warmup and cooldown alternatives are
  flagged mobility. Swap admits a loaded mobility pick into
  work and any flagged pick into work whose current
  exercise is flagged mobility; unloaded mobility into
  ordinary work still fails loud.

## Open decisions for the owner

- Ratification of this spec and merge.
- Whether circuit, emom, amrap, for_time, hiit or endurance
  should also declare loaded mobility work. This cycle
  declares strength and supersets only, where accessory
  rotation and windmill work fits the rep ranges.
- Band-resistance mobility (band rotations, pass-through,
  dislocate) carries no loadable trait and stays
  mobility-only. Admitting it needs a declared resistance
  class, not a flag flip.
- The Jefferson exercise instructions hold a light weight while the
  record declares no equipment and bodyweight type. Fixing
  the record would make it loaded mobility; the spinal
  flexion scope of that change wants its own decision.
- Warmup and cooldown eligibility still reads hardcoded
  difficulty and equipment constants and reaches 42 of 118
  flagged exercises. Declaring phase eligibility in
  knowledge is a separate cycle.

## Out of scope

Judge severity change, prompt facts, warmup and cooldown
pool redesign, band resistance class, Jefferson record
repair, refine catalog narrowing beyond the deterministic
gate, migration.
