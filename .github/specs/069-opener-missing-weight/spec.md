# Cycle 069: an opener without asked minutes keeps its dose

**Feature Branch**: `feat/069-opener-missing-weight`

**Created**: 2026-12-31

**Status**: ratified by Davide on 2026-12-31 («Ratifico
069/070/072/071, mergia bottom-up e deploya»). Defaults as
implemented below.

**Input**: lifecycle campaign 2026-12-31 on master `ad077a495`,
issue I6 (with the I2 missing-weight class). Stacked on cycle
068 (`feat/068-derived-flag-pool`), merge bottom-up.

## Investigation outcome (hypothesis-first)

1. **The observed failure.** Advanced-strength-plateau day 3:
   the draft programmed the asked main lift at 6 reps and
   32 kg, validate called the draft valid, and the finalized
   artifact carried the same exercise at duration 300, reps 0,
   weight 0. Service validation then refused it as
   `missing_weight` (malformed) after commit. Twelve internal
   attempts repeated the shape on days 3 and 12.
2. **Opener minutes are invented where none were asked.** A
   main lift asked to open the session derives as an explicit
   element of kind `opener` with `Minutes = 0`: no duration
   was asked. Resolution rewrites the pin minutes to 5
   (`backend/llm/elements.go`), while the recorded element
   keeps 0, so the pin, the gate, and the service prepare read
   three different values for the same ask.
3. **Placement recreates the opener as a duration bout.**
   `placeOpener` extracts the opener from the load and
   recreates it as a single duration activity (300 s when no
   minutes were asked), destroying the programmed reps, weight,
   rest, modifiers, and block repeats.
4. **Restore repeats the conversion after scaling.**
   `restoreOpenerArtifact` (`backend/llm/finalize.go`) defaults
   to 300 s and rewrites the single-activity opener block to
   duration with reps 0, whatever the exercise mode. The
   service prepare runs the same finalization, so the
   conversion is idempotent in the wrong state.
5. **The gate does not see what service validation refuses.**
   `DeterministicGate` checks neither `missing_weight` nor
   mode mismatch on the finalized artifact. Harness validate
   therefore reports valid a draft whose finalized form the
   service rejects as malformed, and the model gets no
   actionable violation to fix. The same class covers I2,
   where a loadable exercise reached final validation at
   weight 0 without an opener involved.
6. **The service rule is the parity target.** A work exercise
   that is loadable must carry weight, except a duration-kind
   methodology station extraction never priced (cycles
   054/055): there weight 0 is by design and a positive weight
   is the invented-load violation the gate already checks.
   Mode validation is hard: a reps-only exercise programmed
   with duration, or a duration-only exercise programmed with
   reps, is `mode_mismatch`.

## Design

Opener minutes mean one thing everywhere: the continuous
duration the user asked for. Zero or absent minutes mean no
duration was asked; the opener is a position, not a bout.

- **No invented minutes.** Resolution keeps opener minutes as
  extracted. The prompt note states the asked minutes only
  when they exist; otherwise it asks for the opener first,
  alone, at its programmed dose in its own mode.
- **Placement preserves the dose.** With no asked minutes, or
  on a reps-mode exercise at any asked minutes, placement
  extracts the programmed activity unchanged (dose, weight,
  rest, modifiers) into its own first block at the original
  repeats. Asked minutes on a duration or either-mode
  exercise keep the current continuous-bout placement.
- **An absent opener uses survival.** When the load dropped a
  no-minutes or reps-mode opener, the existing survival append
  restores it under the guard (mode and load target from the
  exercise and pricing; a loadable opener without a target is
  refused and recorded, as a named pin is), then placement
  moves it first. No duration activity is invented.
- **Restore never rewrites a preserved dose.** Finalization
  carries the opener exercise modes beside the minutes.
  Restore re-pins the bout only for asked minutes on a
  non-reps exercise; otherwise it leaves dose, repeats, and
  rest untouched. The scaler protection and the rebalance pin
  exclusion already cover every opener, so a preserved opener
  does not move under scaling, and preparing a finalized
  artifact is idempotent.
- **Gate parity.** The deterministic gate violates on the
  finalized artifact for `missing_weight` (work, loadable,
  weight 0, with only the duration-kind untargeted exemption;
  no pin or explicit-program exemption, matching service
  validation) and for `mode_mismatch` (reps mode with reps 0,
  duration mode with duration 0, exercise known). Messages
  name the exercise and the fix. Pin presence for a
  no-minutes or reps-mode opener requires the opener alone in
  the first work block, not a duration.
- **No domain hardcoding.** Every rule reads element minutes
  and exercise mode data. Knowledge is unchanged; no
  re-embed.

## Alternatives considered

- **Gate parity only.** Validate would then report the
  converted artifact, but the model cannot fix a conversion
  deterministic code performs after every draft; the loop
  would burn attempts exactly as observed. Rejected as the
  sole fix; kept as the safety net for the I2 class.
- **Skip restore for reps-only exercises only.** Leaves
  placement destroying the dose and leaves no-minutes
  duration openers converted to an invented 300 s. Rejected:
  the defect is the invented bout, not one call site.
- **Default opener minutes at extraction.** Same invention,
  earlier. A main lift asked first is not a five-minute bout.
  Rejected.

## Acceptance criteria

1. Single-generation integration regression, red before and
   green after: an opener main lift with minutes 0, a draft
   at reps and weight on a reps-only loadable exercise, full
   finalization plus gate. The finalized first work block is
   the opener alone at the programmed reps, weight, rest, and
   repeats; validate and the gate pass.
2. Gate cases: `missing_weight` fires for a loadable work
   exercise at weight 0 (pin included), does not fire for a
   duration-kind untargeted station, fires again when that
   station is targeted; `mode_mismatch` fires both ways.
3. Asked minutes on a duration exercise are unchanged: the
   opener opens alone as one bout at the asked minutes
   through placement, scaling, and restore. Asked minutes on
   a reps exercise preserve the reps dose.
4. An absent no-minutes opener is restored by survival at a
   priced dose and placed first; without a load target for a
   loadable opener the refusal is recorded and no weightless
   activity is appended.
5. Service prepare on a finalized artifact changes nothing.
6. Touched-surface coverage at least 90%; canonical Go
   formatters; lint clean; CI green on the exact head.
7. Lifecycle rerun of the affected profiles is the parent
   step after this cycle, not part of it.
