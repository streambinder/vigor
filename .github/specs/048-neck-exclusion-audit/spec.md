# Cycle 048: neck exclusion audit

**Feature Branch**: `feat/048-neck-exclusion-audit`

**Created**: 2026-12-29

**Status**: ratified by the owner on 2026-12-29, as built.
Open decisions below remain open.

**Input**: the contraindication filter is only as strong as the
catalog data behind it. This cycle audits every contraindicated
family against the shipped catalog. It repairs the families
that match nothing. The neck family is the named case. The
audit found the same defect in five more families.

## Investigation outcome (hypothesis-first)

The constraint vocabulary is a closed set of twelve
contraindicated slugs. Each slug carries a phrase and a claim.
The claim is asked against the profile injuries, limitations
and conditions. A positive answer puts the phrase in the
contraindicated patterns of the generation. The deterministic
matcher then tests each exercise against each phrase. It
matches by token subset against the exercise ID, the exercise
name and the pattern tags of the record. The filter applies
at selection and at load, in every phase. The judge gate
reads the same phrases. Three paths stay unfiltered by
design: an explicit program, where the copy carries the
caution instead; a soft pin, which survives the filter; and
an explicit swap pick. This cycle changes none of those
precedences.

The catalog audit covers 1,411 exercises. Before this cycle,
169 exercises carried a pattern tag, across five slugs only.
Six slugs matched no exercise at all, by name or by tag:
high-impact jumping, deep knee flexion, wrist weight
bearing, running impact, neck loading and single-leg
balance. For those six, a positive claim changed nothing in
the deterministic filter. Only the judge could catch the
family, unreliably. Kneeling pressure matched one exercise
by accident: the token rule reads the prefix of "pressure"
in a kneeling press name. No exercise carried its tag. The
remaining five families matched by tag, by name, or both.

The neck family shows the defect in its sharpest form. The
loaded behind-neck work is four exercises: two rear
pulldowns and two behind-neck presses. None carried the
neck-loading tag. None matched the phrase by name, because
"loading" appears in no exercise name. A neck-loading
contraindication therefore excluded nothing. The neck
stretch and mobility records are a different family. They do
not load the neck. Shrugs and good mornings are neck-neutral.
The mobility phase rules already keep stretch work out of
the work phase.

## Dispositions

Matcher counts are exercises the deterministic matcher drops
under the phrase. Tag counts are exercises that carry the
slug in the patterns field of the record.

| Slug                 | Matcher before | Tags before | Tags after | Matcher after | Disposition                                                                                           |
| -------------------- | -------------: | ----------: | ---------: | ------------: | ----------------------------------------------------------------------------------------------------- |
| overhead-pressing    |             32 |           8 |          8 |            32 | Keep. Names cover the family. Tags cover the variants whose names do not state the press.             |
| overhead-hanging     |             51 |          45 |         45 |            51 | Keep. Tags cover the family. The matcher also covers hang names.                                      |
| high-impact-jumping  |              0 |           0 |         37 |            37 | Tag the plyometric flag family.                                                                       |
| deep-spinal-flexion  |             82 |          82 |         82 |            82 | Keep. Tags cover the family.                                                                          |
| spinal-extension     |              8 |           8 |          8 |             8 | Keep. Tags cover the family.                                                                          |
| loaded-rotation      |             38 |          38 |         38 |            38 | Keep. Tags cover the family.                                                                          |
| deep-knee-flexion    |              0 |           0 |        124 |           124 | Tag the squat and lunge movement patterns. Bench, chair, semi-squat and potty variants stay out.      |
| kneeling-pressure    |              1 |           0 |         21 |            21 | Tag the kneeling and on-knees variants, stretch variants included.                                    |
| wrist-weight-bearing |              0 |           0 |         79 |            79 | Tag the push-up, plank and handstand variants.                                                        |
| running-impact       |              0 |           0 |         12 |            12 | Tag the run and sprint variants.                                                                      |
| neck-loading         |              0 |           0 |          4 |             4 | Tag loaded behind-neck work only. Stretch, shrug and good-morning records stay out.                   |
| single-leg-balance   |              0 |           0 |         17 |            17 | Tag the unsupported single-leg and one-leg variants. Supported, seated and machine variants stay out. |

After this cycle, 425 exercises carry a pattern tag. Every
slug matches at least four exercises. No family is silent.

## Neck scope proposal

Neck loading covers loaded behind-neck work only: the
behind-neck presses and the rear pulldowns, four exercises.
Neck stretch and mobility work stays out, because it does
not load the neck. Shrugs and good mornings stay out,
because they are neck-neutral. The explicit program, soft
pin and explicit swap precedences stay unchanged. The owner
ratifies this scope, or widens it, before merge.

## Design

- Tag the seven silent or accidental families in the
  canonical English records, in the patterns field. New tags
  merge with the tags a record already carries. The one-off
  tagging script is not committed, per standing rule. The
  result and this decision record are what the repository
  keeps.
- Declare the families in `knowledge/features/constraints.json`.
  One entry per slug carries the ID, the phrase, the family
  scope in words and a minimum tagged count. The scope text
  states the inclusions and the exclusions, the neck stretch
  exclusion included. The minimum is the tagged count at
  declaration time. It is a ratchet floor: a catalog change
  that shrinks a family updates the declaration in the same
  change, or the guard fails.
- Guard the declaration in the knowledge suite. The declared
  slugs and phrases must equal the canonical vocabulary the
  constraint node reports. Every tag on every record must be
  declared. Every declared family must stay at or above its
  floor. A zero-match family fails loud.
- Prove the neck behavior in the backend suite with fixture
  exercises. A tagged behind-neck fixture drops under the
  neck-loading phrase. An untagged neck stretch fixture and
  a clean fixture survive the same phrase.

## Absolute principle

Knowledge stays in knowledge/features. The family scopes are
declared data in constraints.json. The tags are authored
catalog data. New code reads the declaration and the
canonical vocabulary only. It names no exercise, muscle,
language or methodology. The matcher and the filter do not
change. The data was the defect.

## Migration

None. Pattern tags are catalog data. The bootstrap ships
them with the catalog. No stored record changes shape.

## Open decisions for the owner

- Spec ratification and merge.
- Neck scope: ratify loaded behind-neck work only, or widen
  the family to neck stretch and mobility work.
- Deep-knee breadth: the whole squat and lunge family, or
  deep variants only. The family form is the safe side for a
  contraindication. It also excludes shallow work a profile
  could still perform.
- Wrist breadth: every push-up, plank and handstand variant,
  or a narrower set. Some plank variants bear weight on the
  forearm, not on the extended wrist. They carry the tag in
  this cycle, because the record does not declare the support
  surface.
- The ratchet floor: keep the declared minimum at the tagged
  count, or lower it to a zero-match guard only.

## Out of scope

Matcher token rules, filter precedence for explicit
programs, soft pins and swap picks, judge wording, the
accommodation vocabulary, and new contraindicated slugs.
