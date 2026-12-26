# Cycle 033: rest step quantization

**Feature Branch**: `feat/rest-step-10s`

**Created**: 2026-12-26

**Status**: RATIFIED. The owner decided the step and the
exceptions on 2026-12-26.

**Input**: owner report that generated rests precise to the
second make no sense. The investigation traced the exact
seconds to four sources. The readiness and cautious scalers
return the saved work seconds as rest: a stepped rest plus
four seconds per cut rep lands at values such as 154, 124,
94, and 49. The compound rest floor adds its exact deficit.
The fine duration scaler moves activity rests in 5-second
steps. The load node emits unconstrained rests.

## Decision

The rest step is the smallest step a methodology requires:
10 seconds. HIIT is included, so a 10-second interval rest
stays exact. The step is canonical knowledge data: each
methodology declares it in its knowledge record, in the work
data and in the description the load prompt injects. The
code holds only the generic extraction logic that lands
rests on the declared step; no step value, exercise,
language, or methodology is named in code. Two exceptions
stand. An explicit user program keeps its rests verbatim,
exact seconds included. Flow pose transitions keep their
finer range: the flow methodology declares no step.

A prompt rule alone cannot close the defect. Three of the
four exact-second sources are backend arithmetic after the
load node: the scaler return, the floor deficit, and the
fine duration steps. The declared step therefore also
drives that arithmetic, extracted from the same record.

## Requirements

- R1. Every generated routine, block, and activity rest is a
  multiple of the step its methodology declares in the
  knowledge record. Zero is allowed. The declared step is
  10 seconds for every training methodology.
- R2. A generic quantizer rounds rests to the nearest
  declared step, halves up. It runs on the programmed load
  before the copy and the judge read the program.
- R3. The compound rest floor rounds the raised rest up to
  the declared step. The same-exercise interval still meets
  the floor the methodology declares.
- R4. The readiness and cautious scalers return saved work
  seconds as rest on the declared step.
- R5. The fine duration scaler moves rests by the declared
  step. The duration scaler quantizes rests before it
  scales.
- R6. A refine quantizes its rests to the declared step. A
  refine is not an explicit user program.
- R7. The methodology description in the knowledge record
  states the step rule and reaches the load prompt through
  the injected description. The explicit-program prompt
  states that rests reproduce the requested program
  verbatim. The refine prompt names the declared step
  without a value.
- R8. The deterministic gate rejects a generated rest off
  the declared step. An explicit program is exempt.
- R9. No exercise, language, methodology, or step value is
  named in the quantization code. The knowledge record is
  the canonical source; a methodology that declares no step
  is not quantized.

## Verification

Regression tests cover the quantizer values, the scaler
return, the floor rounding up in straight and rotating
blocks, the gate and its explicit exemption, the refine
conversion, the prompt rule, and the flow transition
exemption. Branch CI is green on the exact head before the
pull request opens. The owner merges.
