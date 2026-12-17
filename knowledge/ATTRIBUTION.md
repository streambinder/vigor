# Catalog sources — attribution

The exercise catalog in `features/exercises.json` derives its
movement-pattern, mechanic, force and primary/secondary-muscle
fields from two external datasets (cycle 020). The per-exercise
provenance (which method assigned each field, and from which source)
lives in `features/exercises-provenance.json`.

## MoveKit exercise-database

- Source: <https://github.com/movekit-dev/exercise-database>
- Pinned commit: `b660cc8b417aad4c6406befc321575ca680223e6`
- License: CC BY 4.0 — <https://creativecommons.org/licenses/by/4.0/>
- Attribution: MoveKit, <https://movekit.com>

What was derived: the `movementPattern` labels (MoveKit's 14 labels
verbatim), the `mechanic` where present, and the
primary/secondary-muscle split.

What was changed: muscle names were mapped onto Vigor's 7 groups
(Quadriceps/Hamstrings/Calves/Adductors/Abductors/Tibialis → legs,
Glutes → glutes, Chest/Pectorals → chest, Back/Lats/Trapezius/Lower
Back/Middle Back/Traps → back, Biceps/Triceps/Forearms → arms,
Shoulders/Deltoids → shoulders, Abdominals/Core → core; Neck has no
Vigor group and was dropped). `forceType` values `hinge` and `other`
were not mapped automatically; they went to human review. Only 9 of
the 14 pattern labels count as movement patterns in Vigor's coverage
metric (Isolation, Cardio, Core, Mobility and Stretch stay stored
but do not count). No MoveKit media (video, posters) is used: media
are excluded from the CC license.

## Free Exercise DB

- Source: <https://github.com/yuhonas/free-exercise-db>
- Pinned commit: `1970b4a8326c2e2f65d289aca7f9b7420fddf48e`
- License: Unlicense (public domain) — no attribution required;
  cited here anyway.

What was derived: the `force` (push/pull/static), the `mechanic`
(compound/isolation) and the primary/secondary-muscle split.

What was changed: muscle names were mapped onto Vigor's 7 groups
with the same table as above, and source values that the review
found wrong were corrected (for example the source lists Air Bike
with force `pull`; Vigor's `air-bike` is a floor abdominal exercise,
not the machine, and carries Core / isolation / static). No images
from this source are used: their copyright is unclear.
