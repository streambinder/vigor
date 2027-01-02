# Lifecycle feature coverage matrix

Census of 2027-01-02: 124 user-facing app features, 79 with
lifecycle fit, 45 without fit. Rows group sub-features where
the census grouped them. The registry in `coverage.go` is the
machine record and the gate source; this document mirrors it
and a unit test fails when a registry row is missing here.
Enforced rows fail the sweep gate at zero exercises; pending
rows declare their closing cycle (089 generation variants,
090 vocabulary guarantee). Cycle 088 landed the actor state
actions: gym CRUD and default switch, modifier variants,
gym and sticky prompt edits, favorite and profile edits,
aversions seeded through the limitations proxy, ad hoc
custom location and the per-session skip toggle, exercised
by seeded guarantee slots in runs of at least 30 days.

| ID                        | Feature                                           | Fit | Status         | Cycle   | Enforced | Assertion / declaration                                                                                                |
| ------------------------- | ------------------------------------------------- | --- | -------------- | ------- | -------- | ---------------------------------------------------------------------------------------------------------------------- |
| standard-generation       | Standard harness generation                       | yes | covered        | —       | yes      | session trained, oracle duration/type/equipment                                                                        |
| explicit-program          | Explicit program via prompt                       | yes | partial        | 087     | no       | explicit_program_count, explicit_movement_missing anomaly                                                              |
| soft-pin                  | Soft pin via prompt (opener/named)                | yes | partial        | 087     | no       | pin_adherence metrics, silent_pin_loss anomaly                                                                         |
| mobility                  | Mobility methodology                              | yes | partial        | 087+090 | no       | methodology served check; guarantee slot in 090                                                                        |
| flow-session              | Flow session generate/complete/delete/list        | yes | absent         | 089     | no       | pending: actor flow action                                                                                             |
| plan-generate             | Plan generate, day choice, gym context            | yes | partial        | 089     | no       | plan_fidelity metric; day choice in 089                                                                                |
| plan-postpone             | Plan postpone at low readiness                    | yes | partial        | 089     | no       | pending: postpone as outcome, not failure                                                                              |
| plan-deviations           | Plan deviations view                              | yes | partial        | 087     | no       | plan_deviation_count, plan_slot_unexplained anomaly                                                                    |
| refine                    | Refine with critique                              | yes | absent         | 089     | no       | pending: actor refine action                                                                                           |
| alternative-edit          | Alternative random / catalog swap edit            | yes | absent         | 089     | no       | pending: actor alternative action                                                                                      |
| edit-override             | Edit override dose/rest/skipped actuals           | yes | partial        | 089     | no       | actuals deviation today; rest/exercise override in 089                                                                 |
| copy-training             | Copy/clone own training                           | yes | absent         | 089     | no       | pending: actor copy action                                                                                             |
| partner-generation        | Partner in generation                             | yes | partial        | 089     | no       | partner_present metric, partner_missing anomaly; wider use in 089                                                      |
| partner-add               | Partner add after generation                      | yes | absent         | 089     | no       | pending: social-seed actor action                                                                                      |
| custom-equipment-location | Custom equipment location (ad hoc)                | yes | covered        | 088     | yes      | custom-location state action, session at the ad hoc gym                                                                |
| bodyweight-location       | Bodyweight/no-equipment location                  | yes | partial        | 090     | no       | pending: guarantee slot                                                                                                |
| session-goals             | Session goals override                            | yes | absent         | 089     | no       | pending: goals in generate request                                                                                     |
| session-selection         | Session muscles/type/flags/methodology            | yes | partial        | 087     | yes      | methodology, requested muscle and flag checks                                                                          |
| methodologies             | Every methodology (emom/amrap/hiit/for_time)      | yes | absent         | 090     | no       | pending: vocabulary guarantee slots                                                                                    |
| type-flags-vocabulary     | Type special; flags ballistic/olympic/unstable    | yes | absent         | 090     | no       | pending: vocabulary guarantee slots                                                                                    |
| unservable-flags          | Flags bfr/variable_resistance                     | yes | partial        | 090     | no       | declared unservable in catalog by construction; typed drop/re-plan is the coverage                                     |
| duration-target           | Duration and recommended duration (weekly target) | yes | partial        | 089     | no       | duration band today; weekly target read in 089                                                                         |
| still-sore                | Still-sore chips                                  | yes | covered        | —       | yes      | still_sore declaration persisted per session                                                                           |
| skip-warmup-cooldown      | Skip warmup/cooldown toggle                       | yes | covered        | 088     | yes      | per-session skip_warmup toggle, phase check                                                                            |
| generation-cancel-sse     | Generation cancel/status SSE                      | no  | no-fit         | —       | no       | operational UI, no longitudinal effect; handler tests                                                                  |
| delete-training           | Delete training                                   | yes | absent         | 089     | no       | pending: actor delete action                                                                                           |
| custom-gym                | Custom gym create (equipment subset)              | yes | covered        | 088     | yes      | gym-create state action, equipment subset assertion                                                                    |
| gym-edit                  | Gym edit/delete/default switch mid-run            | yes | covered        | 088     | yes      | gym-equipment, gym-delete and gym-default state actions                                                                |
| gym-prompt                | Gym prompt create/edit                            | yes | covered        | 088     | yes      | gym-prompt state action, gym-source pin adherence post-edit                                                            |
| modifier-variants         | Modifier variants (weights per modifier)          | yes | covered        | 088     | yes      | modifier variants at gym create, served modifier metrics                                                               |
| favorite-modifier         | Favorite modifier                                 | no  | not-in-product | —       | no       | does not exist: preferences hold exercises and equipment only; modifier coverage is gym variants plus served modifiers |
| sticky-prompt             | Sticky/default prompt                             | yes | covered        | 088     | yes      | sticky-prompt state action, request-source pin adherence post-edit                                                     |
| session-prompt            | Session prompt                                    | yes | partial        | 087     | yes      | request-source pin adherence, silent_pin_loss anomaly                                                                  |
| favorite-exercises        | Favorite exercises                                | yes | covered        | 088     | yes      | favorite retention metrics, mid-run add/remove state actions                                                           |
| favorite-equipment        | Favorite equipment                                | yes | covered        | 088     | yes      | favorite_equipment metrics, mid-run add/remove state actions                                                           |
| profile-fields            | Profile goals/injuries/limitations/conditions     | yes | covered        | 088     | yes      | profile state actions with backend goal cap, event effects                                                             |
| aversions                 | Aversions                                         | yes | covered        | 088     | yes      | aversions seeded to backend via limitations proxy, aversions_seeded metric                                             |
| language                  | Language                                          | yes | partial        | 090     | no       | pending: actor prompt in profile language                                                                              |
| presentation              | Avatar, theme, UI language local                  | no  | no-fit         | —       | no       | presentation only; app tests                                                                                           |
| auth-account              | Auth/account/password/Google/unregister           | no  | no-fit         | —       | no       | identity and security; handler tests                                                                                   |
| share-claim               | Share/claim training and plan links, copy to user | no  | no-fit         | —       | no       | second real user; service tests. Partner seed covers pair generation                                                   |
| device-surfaces           | Timers/audio/notifications/health permissions     | no  | no-fit         | —       | no       | device surfaces; app tests                                                                                             |
| plan-builder              | Create plan (days/areas/blocks/slots/OR/dose)     | yes | partial        | 089     | no       | fixture plan today; actor-built plan in 089                                                                            |
| plan-edit                 | Edit/archive/restore plan mid-run                 | yes | absent         | 089     | no       | pending: actor plan actions                                                                                            |
| plan-slot-modifiers       | Plan slot modifiers                               | yes | partial        | 089     | no       | fixture may carry modifiers; builder exercise in 089                                                                   |
| slider-feedback           | Slider per exercise                               | yes | covered        | —       | yes      | feedback variants both/slider-only/challenge-only                                                                      |
| muscle-challenge          | Muscle challenge                                  | yes | covered        | —       | yes      | challenge rates, muscle_challenge persisted                                                                            |
| joint-pain                | Joint pain                                        | yes | covered        | —       | yes      | joint_pain_count metric                                                                                                |
| message                   | Message free text                                 | yes | partial        | 090     | no       | comment rides with feedback today; always rides in 090                                                                 |
| actuals                   | Actuals reps/duration/weight/skipped              | yes | covered        | —       | yes      | skipped_rate and deviation actuals                                                                                     |
| feedback-update           | Feedback update/clear after submit                | yes | absent         | 090     | no       | pending: actor feedback edit                                                                                           |
| pending-feedback          | Pending feedback recovery                         | yes | absent         | 089     | no       | pending: progress read                                                                                                 |
| health-sync               | Health sync modes (rich/sparse/sleep/phone/off)   | yes | covered        | —       | yes      | seed and daily sync per profile mode                                                                                   |
| health-external           | External workout sessions in health               | yes | absent         | 090     | no       | pending: external action synced as health session                                                                      |
| health-steps-delay        | Steps, sync delay                                 | yes | absent         | 090     | no       | pending: steps and delay in health generation                                                                          |
| health-disconnect         | Health disconnect mid-run                         | yes | partial        | 090     | no       | seed flag today; mid-run disconnect in 090                                                                             |
| readiness                 | Readiness today and drivers                       | yes | partial        | 087     | yes      | actor sees readiness, obedience disposes, readiness metric                                                             |
| progress-history          | Progress / weekly target / history                | yes | absent         | 089     | no       | pending: progress read                                                                                                 |

Favorite modifier, a pin surface and an explicit avoid
control do not exist in the product: declared above, never
invented. Workout evaluation and issue reporting stay
removed (cycles 078 and 086) and carry no row.
