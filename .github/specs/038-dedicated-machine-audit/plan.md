# Plan: cycle 038 dedicated machine audit

1. Census: read the equipment data, take every exercise
   whose equipment ID carries the dedicated flag. The
   census is 110 exercises over 54 dedicated machines.
2. Audit: read the canonical record of each exercise and
   compare instructions, primary muscle, and still pair
   against the real machine. Record one verdict per
   exercise: correct, correct the data, or uncertain.
3. Instructions: rewrite each wrong record in English
   first, then the nine overlays, keeping the step count
   equal in every locale and refreshing the overlay source
   hash. Correct the one wrong primary muscle in the
   canonical record.
4. Stills: regenerate each wrong or missing pair under
   the stills readme rules and verify each pair visually
   and by the alpha criteria. Add the machine-form rules
   the audit proved to the readme, in generic terms.
5. Regression: one generic knowledge test derives the
   dedicated-machine scope from the equipment data and
   asserts both still variants and complete overlays.
6. Verify: knowledge tests with the coverage gate, branch
   CI green on the exact head before the pull request.
   The knowledge image rebuild and re-embed on merge is
   the expected cost of touching knowledge/features.
