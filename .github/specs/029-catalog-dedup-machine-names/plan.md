# Cycle 029 plan: catalog deduplication and machine names

Status: ratified 2026-12-22, implemented, converged.

## Approach

Data first, code second. Adjudicated merge list and dedicated
equipment entries are knowledge data in ten languages, authored
LLM-only with a ledger outside the repository. Code changes are
generic: equipment schema and validation, parent expansion in
servable-ID computation, merge-map readers, loadable trait
consumers, app labels from data. No machine name, exercise ID,
or language appears in code.

## Steps

1. Production embedding census: self-join inside structural
   blocks; adjudicate queue to certain, probable, variant.
2. Equipment entries: dedicated machines with ten names,
   aliases, parent, dedicated and loadable traits; exercises
   reassigned; renames to machine name plus qualifier.
3. Merges: survivor enrichment, alias parity, instruction
   fusion with overlay re-authoring, still and motion moves,
   merge map, folder deletions.
4. Code: schema and fail-closed bootstrap validation, parent
   expansion across predicates, historical-ID resolution,
   loadable trait replacing hardcoded sets, app grouped
   equipment labels from data.
5. Validation: parity, recall per language, anti-duplicate
   cells, footprint cases, history consumers, clean bootstrap
   counts, grid 405 against 85.84, armed regression and
   integration tests added to the standing suite.

## Risks

- Removed-name recall drops because exercise aliases are not
  embedding text: measured before any embedding change.
- Partial adjudication makes dedicated-only gyms lose
  unretagged exercises: app notice, parent declaration stays
  the safe default.
- Bootstrap residue on a reused knowledge database: recreate
  path verified by counts.
- Instruction step-count changes invalidate overlays until
  re-authored: parity check fails closed.
