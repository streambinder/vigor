# Cycle 029: catalog deduplication and machine names

**Feature Branch**: `feat/029-catalog-dedup-machine-names`

**Created**: 2026-12-22

**Status**: RATIFIED by the repository owner on 2026-12-22,
Q-001 to Q-012 as proposed. Implementation complete; converge
numbers below.

**Input**: owner rule of 21/12/2026, restated 22/12/2026: an
exercise that is a dedicated machine usable for only that
exercise always carries the machine name; deduplicate the
catalog and make machine naming consistent wherever possible.
Cycle approved by the owner on 22/12/2026. Standing rules: no
domain hardcoding, data in its knowledge area in all ten
languages, RAG correlates, the LLM/DM interprets; regression
and integration tests are armed and added as fixes and
features land, because Vigor is LLM-based (owner, 22/12/2026).

## Context

Cycles 017-027 and the opener correlation fix are merged and
deployed on master `66af8966`. The catalog holds 1,492
per-exercise folders with nine language overlays, colocated
still and motion (027). Equipment vocabulary holds 36 flat
entries with no dedicated machines; true dedicated entries are
cardio only. Selection deduplicates by exercise ID only.

A real session served the same machine twice under two names,
one machine name and one descriptive name, counting as two
distinct primaries in muscle coverage. Source fusion ingested
both naming families without semantic deduplication.

## Investigation

Headline findings, master `66af8966`:

- **Leverage-machine subset, 98 records.** Certain merges: 15
  removals in 14 groups. Probable merges: 18 further removals.
  Assisted cluster resolves 10 records to 6. Legitimate
  variants are grip, angle, posture, laterality, technique, or
  emphasis changes; they stay, named machine plus qualifier.
- **Whole catalog.** Lexical proxy declared, production
  embeddings not readable locally: 38 groups and 86 records at
  similarity at least 0.70, 105 groups and 287 records at
  least 0.55. The known machine-synonym pair scores 0.154, so
  the proxy is a lower bound. The real review queue is a
  self-join on production embeddings inside this cycle.
- **No second pocket.** Outside leverage machine, refined
  core-name matching finds four true duplicates and naming
  artifacts. Cross-equipment same movement is a legitimate
  variant, not a duplicate.
- **Dedicated machines are missing data.** The rule cannot be
  derived from current data. Estimated 40-48 new equipment
  entries and about 55-59 records renamed to machine name
  across ten languages. Alias collisions from certain merges:
  zero.
- **Loadable is hardcoded twice.** Without a loadable trait in
  data, every dedicated machine loses its weight in validation
  and prompts. Bootstrap silently drops unknown equipment
  references today.

## Design

### Dedicated equipment as knowledge data

Dedicated machines live in the existing equipment knowledge
area. Each entry carries structured names in ten languages,
flat aliases as today, an optional one-level generic parent,
and explicit `dedicated` and `loadable` traits. Dedicated is
declared in data and cross-checked at bootstrap: a common
pattern or a common primary muscle across its exercises,
variants included. Emphasis variants on one station break the
literal one-pattern-and-one-primary reading; splitting the
entry per emphasis would force a gym to declare the same frame
twice, so the cross-check is the common-pattern-or-primary
form, which a generic multi-pattern entry still fails. Generic equipment
serves many patterns; its exercises keep movement names. No
runtime derivation, no hardcoded machine list in code.

Bootstrap validation is fail-closed: parent exists, is
generic, and has no parent; every exercise equipment
reference is in vocabulary; dedicated entries carry ten
names; alias coverage holds. The duplicated hardcoded
loadable sets retire in favor of the trait.

### Gym footprint

Parent-to-children expansion at query time is the only
footprint semantics. Declared gym and request IDs stay as
declared. Servable IDs add children of declared generic
equipment and feed every predicate: pool, element pins,
shuffle, judge gate, exclusions, favorites, derived
equipment. Existing gyms are unchanged and the pool is
identical minus duplicates. Declaring only dedicated
machines is the precision opt-in. Excluding a generic parent
bans its children; excluding a dedicated machine bans only
its exercises.

### Merge and history

The machine-name ID survives; no new IDs. A
removed-to-survivor map is knowledge data, validated at
build: survivor exists, removed absent, no chains, every
removed name and alias per language present on the survivor.
Removed names become per-language aliases in all ten
languages. Detailed instructions win; an English step-count
change re-authors overlays to the same count. Structural
fields are adjudicated per pair. Still and motion move, or a
waiver is recorded. The removed folder is deleted whole.

History is untouched. Snapshots remain historical truth. The
map resolves historical IDs in every reader: recent
exercises, progress, proficiency, feedback keys, favorites,
still and animation by historical ID, shuffle exclusions. No
user database migration; new schema is knowledge-side only.

### Naming

Canonical name equals machine name. Per-language overlays
come from the machine entry names and aliases. Variants on
the same machine carry machine name plus qualifier. Removed
descriptive names survive as aliases, never as display names.

## Validation bar

- Form parity across ten languages at bootstrap, plus an
  end-to-end sample.
- Machine-name and removed-name mention recall per language
  over all dedicated machines: zero wrong pins, below-gate
  counts before and after, exclusions and opener included.
- Targeted same-session anti-duplicate cells: no session
  serves two records of one machine movement.
- Footprint four cases, parent only, dedicated only, without
  the generic parent, empty, with expected pool by ID.
- Historical removed ID resolved through the map in every
  consumer.
- Clean bootstrap with expected counts and zero
  out-of-vocabulary equipment references.
- Zero residual duplicates in the machine block on the
  production embedding census; legitimate variants listed
  with reasons.
- Grid 405 non-regression against anchor 85.84 uniform, no
  new rejects; a new anchor is proposed with numbers if the
  clean pool moves the score.
- Load weight verified on every loadable dedicated machine.
- Armed tests: the anti-duplicate cells, mention recall,
  alias parity, footprint cases, and historical-ID resolution
  join the standing regression and integration suite and stay
  armed after this cycle, per the owner rule of 22/12/2026.

## Converge

Catalog 1,492 to 1,411 exercises; 81 merges (15 certain machine
removals, 13 of the 18 probable removals merged on recorded
evidence and 5 kept as variants, 32 whole-catalog certain
removals from the declared lexical proxy queue, 21 residual
certain removals from the anti-duplicate form cells).
Equipment 36 to 85 entries, 54 dedicated (49 new, 5 cardio
confirmed), 77 exercises renamed to machine name plus
qualifier, 105 exercises reassigned to dedicated entries.
Production embeddings were not readable locally: the declared
lexical proxy queue was adjudicated pair by pair and merges
beyond machines landed only where certain; synonym duplicates
below the proxy threshold remain a declared cut. Mention
recall was measured before and after on the production
embedding model re-embedded locally; machine and equipment
names carry zero wrong pins and zero below-gate in every
language after, and the removed-name evidence moved the
per-language aliases into the exercise embedding text (Q-009).
Bootstrap validation is fail-closed and the reused-database
path prunes residue and verifies counts. The 405-generation
grid scored 87.17 uniform against the 85.84 anchor, with 59
judge first-finding rows (42 copy-truth), one reject and zero
silent wins; the grid pool changed with the deduplication, so
no win is claimed and no new anchor is proposed here. The armed tests are
the equipment catalog validation, anti-duplicate form cells,
dedicated loadable derivation, merge-map parity, footprint
expansion, historical-ID resolution, app equipment labels, and
the machine anti-duplicate integration trajectory.

## Open questions

Ratified as proposed on 2026-12-22.

- **Q-001 Scope.** Machine block first, whole catalog second
  phase, or whole catalog in one cycle? Proposal: machine
  block in this cycle, whole-catalog queue from production
  embeddings adjudicated in the same cycle, merges beyond
  machines only where certain.
- **Q-002 Footprint semantics.** Parent expansion as the only
  semantics, or also dedicated-satisfies-generic? Proposal:
  parent expansion only; dedicated-satisfies-generic is false
  availability and is rejected.
- **Q-003 Probable merges.** Ratify the 18 probable removals
  as a list, adjudicate each in implementation with recorded
  evidence, or defer them? Proposal: adjudicate each with
  instructions and still evidence recorded; merge only on
  certain evidence, keep the rest as variants.
- **Q-004 Equipment schema.** Names, parent, dedicated and
  loadable traits in the equipment area, retiring hardcoded
  loadable sets? Proposal: yes, one data surface.
- **Q-005 Combo machines.** One entry for combined apparatus
  or one per movement? Proposal: one entry per movement
  station, shared parent where the apparatus is one frame.
- **Q-006 Cable stations.** Lat pulldown and seated row as
  dedicated entries under cable parent? Proposal: yes where
  the station serves one movement.
- **Q-007 Canonical exceptions.** Four survivors take a name
  other than their current one. Proposal: accept the
  adjudicated list.
- **Q-008 Merge map.** Knowledge data with build validation,
  no history rewrite? Proposal: yes; a live rewrite stays
  possible later from the map, with backup and verification.
- **Q-009 Embedding text.** Measure removed-name recall
  before touching exercise embedding text or alias rows?
  Proposal: measure first; change only on evidence.
- **Q-010 App equipment list.** Localized names from data,
  parent and children grouped? Proposal: yes, labels retire
  the hardcoded switch.
- **Q-011 Bootstrap residue.** Knowledge database recreated
  or explicit deletion of removed rows, with count
  verification? Proposal: recreate path verified by counts;
  no silent residue.
- **Q-012 Rollout.** Direct deploy, one pull request, one
  signed commit, branch CI green on the exact head before
  opening? Proposal: yes, standing discipline.
