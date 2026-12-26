# Plan: cycle 036 strength straight sets

1. Knowledge: add block_shape, activities_per_block, repeats,
   seconds_per_repeat, and slot_pace to every methodology
   work record; rewrite strength and supersets descriptions
   unambiguous; strength density to 4-7 exercises per hour.
2. Model: MethodologyWork carries the canonical fields;
   CountRange for activities and repeats.
3. Extraction: pricedSlotBudget takes the declared pace;
   loadRepeatGuide takes the methodology record, estimates
   from declared seconds per repeat, clamps to the declared
   repeat range, no guidance when no range is declared.
   Remove the per-ID pace table and guide exemptions.
4. Regressions: knowledge fixture shape assertions, slot
   budget at declared pace, repeat guide ranges for straight
   sets, pairs, and rounds, prompt carries the shape text.
5. Verify: backend and knowledge tests with coverage gate,
   local generation proof through Limen, branch CI green on
   the exact head before the PR.
