# Cycle 084: favorite exercises carry a soft bias

**Feature Branch**: `feat/084-favorite-soft-bias`

**Created**: 2027-01-01

**Status**: ratified by the owner on 2027-01-01: "Ratifico lo
stack: ribasa, rinumera, mergia bottom-up e deploya". The
measured median retention of 0.124 stands accepted; the bias
is not raised further. The cycle stacked on cycle 083; the
demand cycle in the stack was renumbered to 085.

**Input**: owner decision of 2027-01-01: "soft bias it is per
la questione favorite". Favorites weigh more at parity. No
quota, no pin, no survival guarantee. Hard conflicts win:
coverage, contraindications, equipment, demand.

## Investigation outcome (hypothesis-first)

Favorite retention in the lifecycle sweep sits at 0.010-0.215
by profile, young-novice at 0.088; the plan profile at 0.494
is a fixture artifact. Favorites come from
`preferences.exercises`. Their only privilege was the recency
exemption at retrieval: they were not injected into the pool,
so a favorite had to survive similarity, per-muscle quota,
proficiency, equipment, Type, and flags before selection ever
saw it, and only then sat at the head of the pool. The DAG
selection prompt said prefer favorites; the harness search
only flagged them, with no preference instruction, and search
truncation could cut them behind equal alternatives. The
reservation pick took the first compound in pool order, and
the candidate filter excluded recent exercises, favorites
included. Contraindications, the avoid list, rest, and
equipment filtered favorites like everything else. That last
part is correct and stays.

## Scope decision for ratification

The soft bias has four surfaces, and no fifth:

1. Pool presence. A servable favorite joins the work pool
   even when retrieval dropped it. Servable is equipment
   subset, Type match when a Type stands, and every requested
   flag carried. Contraindications, avoid, rest, methodology
   admission, and the prompt subset keep filtering downstream.
   An explicit program is literal and takes no injection.
2. Search order and prompt. Harness search lists favorites
   first inside the muscle filter, pins ahead of them, so
   truncation never cuts a servable favorite behind equal
   alternatives. The harness system prompt states the
   preference and its rank: equivalent alternative for the
   same muscle, never a quota, hard rules win. The user
   prompt names the favorites.
3. Deterministic tie-break. Reservation, emphasis, pattern,
   compensation substitute, and coverage picks prefer a
   favorite inside the ranking tier the pick already uses
   (mechanic class, pattern tier, booked muscle). A favorite
   never displaces coverage of another muscle: every pick
   already serves its booked muscle or pattern.
4. Recency exemption. The candidate filter and the coverage
   picks exempt favorites from the recency exclusion, as
   retrieval already did. Avoid, contraindications, and rest
   still bar them.

Targets for ratification, outside plan and explicit classes:
median favorite retention 0.15-0.25, and at least 70 percent
of sessions serving at least one favorite when a favorite is
servable for a target muscle. Guardrails: maximum exercise
share, muscle imbalance, and demand do not degrade. No
session is guaranteed a favorite.

## Requirements

- R1. Servable favorites inject into the work pool before the
  pool tables build, and re-inject after a derived
  servable-pool drop under the dimensions still standing.
  Equipment, Type, and flags bar injection; an empty
  equipment list is unrestricted and an auto Type filters at
  pick-type. Explicit programs take no injection.
- R2. The favorite stamp is a transient per-generation
  annotation on pool copies, never authored, persisted, or
  serialized. No domain hardcoding: favorites are profile
  data, the bias is a generic rule over that data.
- R3. Harness search returns pins first, then favorites, then
  the rest, stable inside each tier. The harness prompt
  carries the preference line and names the favorites.
- R4. Deterministic picks tie-break to favorites inside their
  existing tiers; the candidate filter and coverage picks
  exempt favorites from recency only.
- R5. Lifecycle metrics add `favorite_distinct_share`
  (distinct favorite work exercises over distinct work
  exercises), `has_favorite` (1 when the session serves at
  least one favorite; its run mean is the
  sessions-with-favorite share), and `favorite_count`.
  Denominators are declared here and in the oracle. Oracle
  version stays 5: retention keeps its definition, the new
  metrics are additive.

## Regression cells

Single-generation cells: pool with a favorite and an equal
alternative for one muscle, the favorite is chosen by
reservation and coverage and listed first by search, recent
included; a contraindicated, avoided, rested, or
equipment-barred favorite is never forced; coverage of a
different muscle fills beside the favorite; harness prompt
carries the preference line and the favorites list; oracle
distinct-share and has-favorite denominators.
