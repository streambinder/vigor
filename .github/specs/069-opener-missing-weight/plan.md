# Plan 069: opener dose preservation and gate parity

1. `backend/llm/elements.go`: resolution stops defaulting
   opener minutes to 5; the prompt note states asked minutes
   only when present and never asks a reps exercise for a
   duration. `placeOpener` gains the preserved-dose form
   (minutes at most 0, or reps mode): extract the programmed
   activity unchanged into its own first block at the
   original repeats. `enforceSoftPinLoad` restores an absent
   preserved opener through `appendSurvivalBlock` under the
   guard, records a refusal as it does for a named pin, then
   places it first. `restoreOpenerDuration` passes opener
   modes beside minutes.
2. `backend/llm/finalize.go`: `FinalizeArtifactOptions`
   carries `OpenerModes`; `restoreOpenerArtifact` re-pins the
   bout only for asked minutes on a non-reps exercise and
   leaves a preserved opener untouched, so scaling protection
   and rebalance exclusion keep it fixed and prepare stays
   idempotent. `finalizeDraft` fills minutes and modes from
   the resolution pins.
3. `backend/llm/judge.go`: `DeterministicGate` adds
   `missing_weight` (work, loadable, weight 0; duration-kind
   untargeted exemption only) and `mode_mismatch` (known
   exercise, reps or duration mode with the other dose) with
   actionable messages. Pin presence for a no-minutes or
   reps-mode opener requires the first work block alone, not
   a duration.
4. `backend/service/training_validation.go`: prepare passes
   opener modes from the validation context exercise modes,
   so the service finalization reads the same semantics as
   harness finalization. `openerAndPinIDs` keeps recorded
   minutes verbatim, zero included.
5. Tests: one integration regression on the finalize fixture
   (opener main lift, minutes 0, reps and weight, full
   finalization plus gate), red before the fix; gate
   missing-weight and mode cases; asked-minutes duration
   unchanged; asked-minutes reps preserved; absent opener
   survival and recorded refusal; prepare idempotence.
6. Formatters, lint, coverage on touched surfaces, full
   backend suite where practicable, one signed commit, PR
   stacked on `feat/068-derived-flag-pool`, CI green on the
   exact head. No merge, no deploy, no lifecycle rerun in
   this cycle.
