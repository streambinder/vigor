# Cycle 012: decision reasons in the training summary

Status: Ratified by Davide on 2026-12-12, as specified ("così com'è").
The proposals in the assumptions become decisions: A-002 (reasons woven
into the 3-5 sentence description), A-003 (no probabilities or
confidence in the description), A-004 (same-state limit accepted in
v1), A-005 (derive battery chunk spill accepted), A-007
(`methodology_reason` leaves the strategy prompt), A-009 (one fixed
template per (decision, factor) pair in the creative qtpl), A-010
(templates rendered in the description language through the
copywriter), A-012 (ProgramLoad gets no dedicated why-line: its
motive is compositional, already in the trail), A-013
(RefineTraining out of v1). A-001 confirms the why-question set of
the table; A-006 keeps the exercise LLM rationale; A-008 keeps one
overall `targeting:why`; A-011 confirms no new storage field.

## Context

Davide asked on 2026-12-12: several DAG decisions are taken
through Jev, and the reason behind them should bubble up to the
final training summary, so the user knows why a methodology, a
training Type, or exercises were chosen.

Davide corrected the direction on 2026-12-12: no, the reason
must not be derived in code and must not be left to the
copywriter. The Jev question itself must proactively ask why.
So the design is: the Jev question asks for the decision and,
in the same question set, for the factor that drove it. The
reason Jev returns is a choice between real factors of the
state, not free text. This supersedes the first draft of this
spec, which derived the reason in code; that design is
withdrawn.

Davide clarified on 2026-12-12: the important point is that
these why-answers ALL reach the final creative node, so it
mentions the reasons that tipped the choices. And that holds
for EVERY DAG step that influenced the construction choices
of the training. Completeness of the hand-off to the creative
node is therefore the central requirement of this cycle
(FR-004, FR-012): no influencing step stays without a reason
in the summary, and no non-influencing step contributes one.

### The Jev decisions in the DAG

`GenTrainingDAG` runs in this order (`backend/llm/dag.go:33`):
DeriveParams, AnalyzeRecovery, ReviewHistory, CheckConstraints,
PickType, PickStrategy, TargetMuscles, SelectExercises,
ProgramLoad, WriteCopy, Structure. The Jev decisions are:

- DeriveParams (`DeriveFreeTextParams`, `backend/llm/dag.go:484`):
  a battery of typed questions judged by the decision model —
  methodology as a choice, Type as a choice, program as a
  choice, one noul claim each for goal, muscle, equipment and
  flag, plus `skip_warmup_cooldown` and `explicit_program`.
- AnalyzeRecovery (`runHealthNode`, `backend/llm/dag.go:1878`):
  `recovery` as a KindScore plus `extend_warmup` as a noul.
  Code maps the score to volume and intensity multipliers.
- ReviewHistory (`runHistoryNode`, `backend/llm/dag.go:1554`):
  one KindChoice question per candidate exercise,
  `progression:<exerciseID>`, with the signal that triggered it.
- CheckConstraints (`runConstraintsNode`,
  `backend/llm/dag.go:1767`): one noul question per pattern and
  per accommodation, `pattern:<id>` and `accommodation:<id>`.
- PickType (`runPickTypeNode`, `backend/llm/dag.go:2184`,
  cycle 011): one KindChoice question, `type`, over the Types
  servable from the pool.
- TargetMuscles (`runMuscleTargetingNode`,
  `backend/llm/dag.go:1976`): one KindScore question per
  trainable muscle, `muscle:<muscle>`; code maps the scores to
  primary, secondary and rest sets.

Two decisions the question names are not Jev decisions:

- Methodology at PickStrategy (`runStrategyNode`,
  `backend/llm/dag.go:1922`) is an LLM query at temperature
  0.3. But the methodology choice that matters is the Jev
  choice at derive time: `applyDerivedParams` feeds a derived
  methodology into `req.Methodology` when the user did not
  preselect one (`backend/llm/dag.go:1236`), and the strategy
  node enforces it regardless of LLM output. So the
  methodology reason lives at the derive battery, not at the
  strategy node. The LLM `methodology_reason` the strategy
  prompt asks for (`backend/llm/prompt/gen_training_strategy.qtpl:11`)
  is superseded as the reason source; see A-007.
- Exercise selection (`runExercisesNode`,
  `backend/llm/dag.go:2294`) is an LLM query. Each selected
  exercise already carries a brief `Rationale` and each
  excluded exercise a `Reason`
  (`backend/llm/pipeline/types.go:167-174`), and both already
  reach the creative template. Exercises are not a Jev
  decision, so no why-question applies to them in this cycle;
  see A-006.

### Every DAG step, and whether it shapes the session

`dagStepOrder` (`backend/llm/dag.go:33`) lists eleven steps.
Each one is classified below by whether it influences the
construction choices of the training, and, if it does, where
the reason that reaches the creative node comes from. The
classification is the completeness contract: FR-012 requires
every influencing step that ran to contribute its reason to
the creative node, and every non-influencing step to
contribute none.

| Step             | Shapes construction?                                                                                                                          | Reason that reaches the creative node                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| DeriveParams     | Yes — methodology, Type, program, goal/muscle/equipment/flag claims                                                                           | Jev why-questions: `methodology:why`, `type:why`; program choice traced by its own segment text; accepted noul claims are themselves the trace                                                                                                                                                                                                                                                                                                                                                      |
| AnalyzeRecovery  | Yes — volume and intensity multipliers, warmup extension                                                                                      | Jev why-question: `recovery:why`; `extend_warmup` is a consequence of the same judgment                                                                                                                                                                                                                                                                                                                                                                                                             |
| ReviewHistory    | Yes — progressions per exercise                                                                                                               | The progression signal (`too_easy`, `too_hard`, `impossible`, `quality_bad`) is already the why                                                                                                                                                                                                                                                                                                                                                                                                     |
| CheckConstraints | Yes — exclusions and accommodations                                                                                                           | One Jev why-question per pattern actually applied, `pattern:<id>:why`                                                                                                                                                                                                                                                                                                                                                                                                                               |
| PickType         | Yes — the session Type                                                                                                                        | Jev why-question: `type:why`                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| PickStrategy     | Yes — methodology enforced, volume and intensity targets                                                                                      | No new question. The methodology reason is the derive `methodology:why` answer (or a code fact when the user preselected the methodology); the targets follow the health modifiers and the methodology rules, so their motive is already carried by the recovery and methodology reasons                                                                                                                                                                                                            |
| TargetMuscles    | Yes — primary, secondary and rest muscle sets                                                                                                 | Jev why-question: one overall `targeting:why`                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| SelectExercises  | Yes — which exercises, and which are excluded                                                                                                 | Existing LLM `Rationale` per selected exercise and `Reason` per excluded exercise                                                                                                                                                                                                                                                                                                                                                                                                                   |
| ProgramLoad      | Yes — sets, reps, load and scheme per exercise                                                                                                | No new question and no dedicated why-line: the load node is an LLM query (`runLoadNode`, `backend/llm/dag.go:2710`, temperature 0.2) whose output (`LoadProgramming`) carries no rationale field and no summary one-liner (there is no `loadSummary`). Its motive is compositional: the scheme follows the methodology rules, the strategy targets and the progressions, and the load adjustment follows the recovery multipliers — all of which already have their reasons in the trail. See A-012 |
| WriteCopy        | No — it is the consumer of the trail, not a construction choice                                                                               | Contributes nothing; it receives the trail                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Structure        | No — progress-only stage; the load node already emits structured output, so no dedicated step row is persisted (`backend/llm/dag.go:424-426`) | Contributes nothing                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |

One step outside `GenTrainingDAG`:

| Step                                                                        | Shapes construction?                                                          | Reason                                                                                                                                                                                                         |
| --------------------------------------------------------------------------- | ----------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| RefineTraining (`backend/llm/refine.go:253`, `pipeline.StepRefineTraining`) | Yes, but after generation: it edits an existing training from a user critique | Out of this cycle. The critique text itself is the reason for the edit, and the refine flow carries the original description through unchanged. Surfacing refine reasons in the summary is deferred; see A-013 |

### What the question schema allows

Verified in `backend/dm/dm.go` and
`backend/dm/typesafe.go`. One `Decide` call takes one state
plus a map of questions, keyed by ID, and returns one typed
answer per question (`typesafe.SystemOneRequest{State,
Questions}`). The three kinds are noul (probability of yes),
choice (one option out of a caller-defined set, with a
probability distribution over all options) and score
(position on an ordered rubric of levels). A question carries
only `ID`, `Kind`, `Instructions`, `Options` and `Levels`:
there is no free-text answer kind, and Jev generates no text
by contract.

So the mechanism for "why" is a second KindChoice question
in the same question set, against the same state, in the same
`Decide` call. Its options are the candidate deciding
factors, each with a short description of when it applies
(the `Criteria` of a choice question). Its answer is a
chosen factor plus a distribution over the factors plus a
confidence: a verifiable judgment, not an invented sentence.
No second `decide()` call is needed for the why.

Two limits of the mechanism matter:

- The why-question judges the same state as the main
  question, because one call carries one state. It can only
  choose between factors visible in that state. Giving the
  why a different, enriched state would need a separate
  `decide()` call, with its own latency and cost, and the
  why would then be judged on a different state than the
  choice. See A-004.
- `decide()` chunks question sets larger than 32 into
  sequential calls (`backend/llm/dm.go:38`), and each chunk
  re-sends the state. A why-question is free when the battery
  stays under the cap, and costs one extra chunked call with
  a repeated state when it spills over it. The derive battery
  (methodology, Type, program, one noul per goal, muscle,
  equipment and flag, plus two) can exceed 32 with a large
  vocabulary, so the spill case is real there. See A-005.

An alternative mechanism was considered and rejected: one
KindScore question per factor ("how much did this factor
weigh?"). It answers the same question with N questions
instead of one, and a set of scores is harder to render as a
single reason than one chosen factor. The single choice also
matches the contract note in `backend/dm/dm.go`: "ask one
explicit question per judgment".

### What a Jev answer carries

A Jev answer carries no reason. `dm.Answer`
(`backend/dm/dm.go:80`) holds only `Kind`, `Noul`, `Choice`,
`Score`, `Probabilities` and `Confidence`. With the design in
this spec, the "reason" for a decision is the answer to the
proactive why-question: a factor chosen by Jev from the
options the node declared.

The raw material is already stored. `decide()` records the
full trail in the trajectory (`backend/llm/dm.go:47`): the
state text, every question with its instructions, options and
levels, and every answer with its full probability
distribution (`backend/model/dm_step.go`). A why-answer lands
in the same payload as the main answer, with no new field
needed: `model.DMAnswer` already holds a choice and a
distribution. The trajectory is persisted with the training
(`backend/service/training.go:895`).

### The final summary today

The final summary is `Training.Description`. It comes from
`CreativeCopy` (`pipeline.CreativeCopy` holds only `Name`
and `Description`), written by the WriteCopy node
(`runCreativeNode`, `backend/llm/dag.go:2781`, LLM at
temperature 0.8) and shown in the app
(`app/lib/screens/activity_screen.dart:882`).

The creative node already has a channel for step reasons, and
it is unwired. Every pipeline result embeds
`Summarizable.Summary`, documented as the "one-liner for the
creative copy node" (`backend/llm/pipeline/types.go:65`), and
code renders one for derive, history, constraints, recovery
and targeting (`deriveSummary`, `historySummary`,
`constraintSummary`, `recoverySummary`,
`targetingSummary`). But `NodeCreativeUser`
(`backend/llm/prompt/gen_training_creative.qtpl`) renders no
`.Summary` field: it renders structured facts (methodology
ID, focus muscles, exercises with rationale, progressions
with action and signal, contraindications, recovery
adjustment as numbers). The system prompt still tells the
copywriter to "read the `summary` field from each pipeline
step" and to cover all seven steps, so the instruction
references inputs the template never sends.

The health and targeting `Rationale` fields, computed in code
(`runHealthNode` formats the recovery level and score;
`targetingRationale` renders the targeting outcome), are
never rendered either. Only the exercise rationales and the
progression signals reach the template today.

The summaries that do exist state the what, not the why.
`recoverySummary` maps a score band to "reduced volume due
to fatigue". `historySummary` counts progression adjustments.
`targetingSummary` lists the muscle sets. None of them says
which input drove the outcome. The why-answers from this
cycle are what fills that gap.

### The why-questions per node

Each why-question is a KindChoice in the same `decide()`
call as the main question, with options built only from
factors present in the state. The table is the proposal;
A-001 asks Davide to confirm the set.

- Derive methodology, `methodology:why`: factors visible in
  the derive state (free text plus linked articles):
  explicit request (the text names a methodology), goal
  expressed in the request, article prescription (the linked
  article prescribes it). The state carries no coverage
  counts and no goal list, so those cannot be options here.
- Derive Type, `type:why`: explicit request, goal expressed
  in the request, equipment named in the request, article
  prescription. Same state limit as above.
- Derive program: no why-question. The program choice is
  segment matching, not a judgment, and the chosen segment's
  own text (`ProgramText`) is already the trace.
- Derive noul claims (goal, muscle, equipment, flag): no
  per-claim why-question. The battery is already the largest
  question set in the DAG, and one question per accepted
  claim would multiply it. The accepted claims are
  themselves the trace: downstream why-questions cite them
  as factors.
- Health recovery, `recovery:why`: factors are the recovery
  metrics actually reported in the snapshot (sleep, HRV,
  resting heart rate, recent load). Options are built from
  the fields present, so a metric that was not reported can
  never be chosen. `extend_warmup` gets no why-question: it
  is a consequence of the recovery judgment.
- History progression: no extra question. The signal
  (`too_easy`, `too_hard`, `impossible`, `quality_bad`) is
  already the why: it is in the question instructions, it is
  recorded in `ProgressionSignal.Signal`, and the creative
  template already renders it.
- Constraints: one why-question per pattern actually applied
  (`pattern:<id>:why`), with options from the conditions in
  the profile state. No pattern applied means no question.
  Usually zero to two questions.
- PickType, `type:why`: the cleanest node. The state
  (`PickTypeState`) already lists goals with descriptions,
  requested duration, available equipment, servable counts
  per Type, favorite exercises and equipment, methodology,
  recovery, history and constraints. Options are the factors
  present: goal, equipment, duration, favorites, recovery,
  methodology. A factor absent from the state is not an
  option.
- Muscle targeting, `targeting:why`: one overall question,
  not one per muscle. A per-muscle why would multiply the
  questions by the number of muscles scored. The single
  question asks which factor drove the primary set most:
  user-selected muscles, goals, recovery, history,
  constraints. Per-muscle reasons are out of v1; see A-008.

### From a why-answer to a sentence

The why-answer is a factor, not a sentence. Turning it into
a sentence must not reintroduce what Davide excluded: the
code must not infer a reason, and the copywriter must not
invent one. So the rendering is mechanical. Each
(decision, factor) pair has one fixed template, filled only
with text already present in the state: the goal
description, the equipment names, the requested duration,
the reported metric. The creative node receives the
why-answer as a literal line ("Type: free_weights —
because: goal 'hypertrophy'") and the system prompt
requires reusing it as given. The copywriter weaves the
line into the narrative; it does not choose the factor and
does not reinterpret it. The factor templates live in the
same qtpl as the creative prompt, so they are reviewable
next to the text they produce.

## Hypothesis challenge

The problem is real, and the evidence is in the code: the
description rules already promise a motivated narrative —
"every sentence should map to a pipeline step" and "never
invent reasons for a decision" — while the inputs given to
the copywriter carry almost no motives. The gap is between
the promise and the inputs, not in the copywriter.

The counter-hypothesis must be stated plainly: a why-choice
is Jev's judgment about what weighed most, not a sentence
Jev wrote, and the provider does not enforce consistency
between the main choice and the why-choice in the same pass.
The two answers can disagree: Jev can pick a Type for its
coverage and name the goal as the driving factor. The design
answers that with three guards, and the ratification must
accept them as sufficient. First, every why option names a
factor present in the state, so any answer is at least a real
factor. Second, both answers and their distributions are
recorded together in the trajectory, so a disagreement is
visible instead of hidden. Third, the summary renders the
factor literally, through a fixed template, so no new claim
is added on top of the two answers.

Three ways to produce the reason were considered:

- Proactive why-questions in the Jev question set, as in
  this spec. The reason is Jev's own judgment, in the same
  call and on the same state as the decision, verifiable
  because it is a choice between declared factors. This is
  the proposal.
- Code-derived reasons, from the option description plus
  the deciding state facts, rendered deterministically at
  the node. Rejected by Davide on 2026-12-12: the reason
  must come from Jev, not from code reconstructing it.
- The copywriter LLM phrases the reasons from the trail.
  Rejected by Davide on 2026-12-12: the copywriter must not
  be the source of the reason. Kept only as the narrative
  voice over Jev's why-answer, through fixed templates.

## Requirements

- FR-001: every Jev decision node in the table above asks
  its proactive why-question in the same `decide()` call
  and on the same state as the main question. The
  why-question is a KindChoice whose options are the
  deciding factors, each with a short description of when
  it applies. Its answer (choice, distribution,
  confidence) is recorded in the trajectory DMStep payload
  next to the main answer. No new answer field is needed.
- FR-002: why options are built only from factors present
  in the decision state. A factor absent from the state is
  never an option. A test asserts, for each node, that
  every why option names a factor present in the state
  that the node built.
- FR-003: the why-questions of the table are asked with
  these IDs: `methodology:why` and `type:why` in the derive
  battery, `recovery:why` in the health node, one
  `pattern:<id>:why` per pattern actually applied in the
  constraints node, `type:why` in the pick-type node, one
  `targeting:why` in the muscle targeting node. No
  why-question for the program choice, for individual noul
  claims, for `extend_warmup`, or for history progression,
  whose signal already is the why.
- FR-004: the why-answer reaches the summary, completely.
  This is the central requirement of the cycle. The creative
  node receives, per decision that ran, the main choice plus
  the Jev-chosen why factor, rendered through the fixed
  factor templates of the "From a why-answer to a sentence"
  section above. The templates live in the creative qtpl and
  are filled only with text already present in the state.
  The system prompt requires reusing the why lines as
  given: the copywriter weaves them, it does not choose or
  reinterpret the factor. The hand-off covers every step
  of the classification table that shapes construction and
  ran: no influencing step is left without its reason in
  the creative inputs, and WriteCopy and Structure
  contribute no reason lines. See FR-012 for the test
  that proves it.
- FR-005: the step `Summary` one-liners reach the creative
  node together with the why lines. `NodeCreativeUser`
  gains a "Why these choices" section rendering, per
  decision that ran, its summary and its why-answer.
  Decisions that did not run render nothing.
- FR-006: the methodology reason comes from the derive
  `methodology:why` answer. The LLM `methodology_reason`
  from the strategy node is no longer used as the reason
  source for the summary; see A-007 for whether the
  strategy prompt keeps asking for it.
- FR-007: exercises keep their existing LLM rationale as
  the reason source. Exercise selection is not a Jev
  decision, so no why-question is asked for it in this
  cycle; see A-006.
- FR-008: skipped and code-made decisions get no
  why-question, because nothing was judged. Where a code
  fact matters to the user (methodology preselected by the
  user, a single servable Type chosen without a Jev call,
  no recovery snapshot so no adjustment), the summary
  states the code fact as a fact, not as a Jev reason.
- FR-009: no extra `decide()` call for the why. The
  why-questions ride the same call as the main questions.
  The only extra cost is one question per node in input
  tokens (Jev bills input only) and, when a battery
  exceeds the 32-question chunk cap, one extra chunked
  call with the state re-sent. The implementation measures
  the chunk case on the derive battery and reports it; see
  A-005.
- FR-010: tests prove fidelity. For each node with a
  why-question, a test with a fixed state and fixed
  recorded answers asserts that the why-answer names a
  factor present in the state and that every why option
  names a factor present in the state. A golden test on
  the creative prompt with a fixed trail asserts that the
  why lines are present in the inputs. A test asserts
  that a skipped node asks no why-question.
- FR-011: no decision logic changes. Methodology, Type,
  exercise and load selection stay exactly as they are.
  The Jev contract is unchanged: no new question kind, no
  text answers.
- FR-012: completeness of the hand-off is tested, not
  assumed. A golden test on the creative prompt with a
  fixed full trail — every influencing step of the
  classification table ran — asserts that every one of
  those steps contributes its reason line to the creative
  inputs, and that WriteCopy and Structure contribute
  none. A second test with a partial trail (a step
  skipped, e.g. pick-type skipped for a single servable
  Type, or no recovery snapshot) asserts that the skipped
  step contributes no why-line and that the code fact is
  rendered as a fact instead, per FR-008.

## Acceptance scenarios

- A session generated with auto Type shows, in its
  description, why that Type was chosen, and the factor
  matches the `type:why` answer recorded in the
  trajectory step.
- A session whose methodology came from the derive battery
  shows the methodology reason, and the factor matches the
  `methodology:why` answer recorded in the trajectory step.
- A session whose recovery score reduced the load shows
  which reported metric drove the reduction, and the factor
  matches the `recovery:why` answer recorded in the
  trajectory step.
- A session with a progression shows the signal that drove
  it, and the signal matches the recorded
  `ProgressionSignal.Signal`.
- A session whose exercises were selected with rationales
  shows why at least one work exercise was picked, and the
  reason matches the recorded exercise rationale.
- A session generated with no recovery snapshot shows no
  recovery reason: no sentence claims a recovery motive
  that did not happen, and no `recovery:why` question was
  asked.
- A recorded trajectory, read back, renders the same
  why-answers as the description showed: the why-answer is
  stored in the trajectory payload, not recomputed at read
  time.
- A session in which every influencing step ran shows a
  reason for each of them in its description: methodology,
  Type, recovery, progression, constraint, targeting and
  exercises. No influencing step is missing its reason.
- A session in which pick-type was skipped for a single
  servable Type states that code fact as a fact, and asks
  no `type:why` question.
- The description of a session carries no reason line from
  WriteCopy or Structure: those steps shape no choice, so
  they contribute nothing to the summary.

## Assumptions and open points

- A-001: which decisions get a why-question. Proposal: the
  table in Context (methodology, Type at derive and at
  pick-type, recovery, one per applied pattern, one overall
  for targeting; none for program, noul claims,
  `extend_warmup`, or history). Confirm the set, and
  whether the constraints why-questions are in v1 or
  deferred. The full classification table now also covers
  the non-Jev influencing steps: strategy (reason from
  derive `methodology:why`), exercises (existing LLM
  rationale), load (motive carried by the methodology,
  strategy and recovery reasons, see A-012).
- A-002: the form of the reasons. Proposal: woven into the
  existing 3-5 sentence description, through the why lines
  in the creative prompt. Alternative: a dedicated "Why
  this session" section in the app, rendered from the
  stored why-answers without LLM prose, in addition to or
  instead of the weave. The alternative needs arb keys for
  every factor template and an app change; the proposal
  needs neither.
- A-003: decisiveness shown to the user. Proposal: no
  probabilities or confidence scores in the description.
  The distribution stays in the trajectory for debugging.
  Alternative: a hedge ("leaned toward") when the top
  factor is a near-tie.
- A-004: the same-state limit. The why-question can only
  judge factors visible in the shared state, and extending
  the state would also shift the main choice judged on it.
  Proposal: accept the limit in v1; the derive why-options
  stay coarse (explicit request, goal, article). Alternative:
  a second `decide()` call with an enriched state for the
  why only, at the cost of one extra call and a why judged
  on a different state than the choice.
- A-005: the derive battery chunk spill. The battery can
  exceed the 32-question cap, and the why-questions may
  spill into a second chunked call with the state re-sent.
  Proposal: accept the spill when it happens; it is
  bounded by the vocabulary size. Alternative: cap the
  derive why-questions to the main choices (methodology
  and Type) and drop the program question's companion,
  which does not exist anyway.
- A-006: exercises stay on their LLM rationale. Exercise
  selection is not a Jev decision, so no why-question
  applies to it. Moving exercise selection to Jev, with
  its own why-questions, is a separate cycle if Davide
  wants it.
- A-007: the strategy `methodology_reason`. Proposal:
  remove it from the strategy prompt, since the derive
  `methodology:why` is now the reason source and the
  strategy node enforces a methodology it did not choose.
  Alternative: keep asking for it and ignore it in the
  summary.
- A-008: per-muscle targeting reasons. Proposal: one
  overall `targeting:why` in v1; per-muscle reasons are
  deferred. A per-muscle why would multiply the questions
  by the number of muscles scored.
- A-009: the factor templates. Proposal: one fixed template
  per (decision, factor) pair, filled only with text already
  in the state, living in the creative qtpl next to the text
  they produce. The copywriter weaves the lines as given.
  Alternative: the copywriter phrases the factor freely
  from the why-choice; rejected, because it reintroduces
  the copywriter as the reason source.
- A-010: language. The why-answers are factor IDs; the
  fixed templates render them in the description language
  through the copywriter. A structured app-side section
  would need one arb key per factor template instead.
- A-011: storage. No new field is needed: the why-answer
  is an answer like any other in the trajectory DMStep
  payload, stored at decision time and read back as stored.
- A-012: the load scheme has no dedicated reason. ProgramLoad
  is an LLM query whose output carries no rationale field
  and no summary one-liner, so there is no load why-line in
  v1. Proposal: the motive is compositional and already
  covered — the scheme follows the methodology rules, the
  strategy targets and the progressions, and the load
  adjustment follows the recovery multipliers, whose
  reasons are already in the trail. Alternative: add an
  LLM rationale field to `LoadProgramming` (a prompt and
  schema change, no Jev question), so the load choice
  gets its own line.
- A-013: RefineTraining is out of v1. The refine flow
  edits a generated training from a user critique and
  carries the original description through unchanged, so
  a refined training keeps the why-lines of its
  generation. The critique itself is the reason for the
  edit, recorded in the refine step. Proposal: leave it
  there in v1. Alternative: a later cycle surfaces the
  refine reason in the description when a training was
  refined.

## Out of scope

- Changing any decision: methodology, Type, exercise and
  load selection stay exactly as they are. This cycle only
  asks Jev why, and surfaces the answer.
- Changing the Jev contract: no new question kind, no text
  answers, no second `decide()` call for the why, except
  the fallback in A-004.
- Deriving reasons in code or leaving them to the
  copywriter: both were considered and both were rejected
  by Davide on 2026-12-12. The reason source is the Jev
  why-answer only.
- Flow sessions: `GenFlow` takes no Jev decisions, so there
  is no decision trail to surface.
- RefineTraining: the post-generation refine flow is out of
  this cycle (see A-013); a refined training keeps the
  description and why-lines of its generation.
- The Structure step: it takes no decision and persists no
  step row, so it contributes nothing to the summary.
- Readiness reasons: the readiness score is a separate flow
  with its own app-side rendering (cycle 010); its reasons
  are not part of this cycle.
- Rewriting the description rules beyond FR-004 and FR-005:
  length, tone and the seven-step coverage stay as they are
  unless A-002 decides otherwise.
