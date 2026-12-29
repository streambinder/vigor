# Cycle 044 plan

One cycle, one pull request, one signed commit. Proficiency
stays where it belongs, in retrieval difficulty filtering.
What enters targeting is the recorded per-group state:
weekly fractional sets and the driving recent load. The
calibration phase is removed whole: no gate, no forced
coverage tier, no card, no locks, no percentage. No schema
change, no migration; the only knowledge data change is the
first-session load prior naming in the methodology
descriptions, which the knowledge image re-embeds.

## Backend

- `deriveMuscleFeedback` also derives the capacity state on
  the same boundary as load restraint (never partner
  generation, never explicit program): weekly fractional
  series from the shared counting core and the per-group
  load state, one `now` for both. The reservation reuses
  the derived weekly series instead of recomputing it.
- The targeting node receives the capacity state and renders
  one line per trainable muscle, zeros included: weekly
  fractional sets, driving tier and hours when a load is
  recorded, cautious and explicitly-requested annotations.
  Rested groups keep their no-vote rule; the line still
  renders so the state is complete.
- The targeting instruction names recent load and weekly
  volume, states that the windows overlap and never add,
  that cautious groups are already lightened downstream,
  and that an explicit request outranks capacity.
- The targeting why-question gains a capacity factor when
  any group carries weekly work or a recorded load, so the
  why trail attributes the vote honestly.
- Flow generation passes no capacity state; its targeting
  is unchanged.
- The calibration phase leaves the backend: the threshold
  and calibration derivation, the Auto-only generation gate
  and its error code, gym and sticky prompt suppression,
  the shuffle and plan generation refusals, the
  deterministic gap reservation tier and uncapped gap
  injection, and the calibration copy in the creative
  prompt. Targeted coverage stays.
- Retrieval keeps one silent rule: a muscle with no
  proficiency baseline carries no difficulty ceiling, so a
  never-primary group is not confined to trivial exercises.
  A recorded baseline keeps its progressive-margin ceiling.
- The first-session load target kind is `prior` in code,
  prompts, and methodology knowledge. Load prior and
  feedback progression are otherwise unchanged.
- `GET /progress` serves neither proficiency nor calibration
  per muscle; client models regenerate from the backend
  structs. Internal proficiency computation is untouched.

## App

- The home per-muscle section, the calibration card and
  modal, and the dead calibration widget are removed; the
  service locator carries no calibration state.
- The generation modal locks nothing: plan and mobility
  tabs, advanced settings, prompt toggles, and the
  warmup/cooldown toggle are available and honored from the
  first session, and the send path sends the actual values.
- The training detail carries no calibration note; refine
  and shuffle run directly.
- Calibration strings leave all ten locales and generated
  localizations regenerate.

## Verification

- Regression tests: progress payload carries neither
  proficiency nor calibration; capacity derivation on skewed
  states (recent hard load, high weekly volume, untouched
  group), partner and explicit-program suppression, state
  rendering with zeros and annotations, why-factor presence,
  targeting node state carrying the lines, reservation
  weekly series reuse; no-baseline difficulty bypass;
  prompt, methodology, plan, and shuffle ungated for a user
  with no demonstrating sessions; load prior and progression
  unchanged under the `prior` kind; app plan, mobility,
  sticky prompt, and warmup toggle available from the first
  session.
- Backend suite with coverage gates; app tests and analyze;
  format with the canonical formatters.
