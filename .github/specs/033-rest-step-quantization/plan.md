# Cycle 033 plan: rest step quantization

Each methodology knowledge record declares the step in its
work data and states the rule in its description. The model
package holds the generic quantizers over a declared step:
nearest with halves up, and up for a floor. Zero stays zero.
A negative rest stays negative, so validation still rejects
it. A methodology that declares no step is not quantized.

The generation DAG extracts the step from the resolved
methodology record. It quantizes the programmed load rests
when the program is not explicit, then enforces the
compound rest floor. The floor rounds the raised rest up,
so the interval meets the declared floor on the step.
Quantizing before the floor keeps a rounded-down transition
from dropping a rotating interval below the floor.

The activity scaler quantizes the rest it returns saved
seconds into. The duration scaler quantizes first and its
fine knob steps rests by the declared step. The refine
conversion quantizes the revised training. The
deterministic gate rejects an off-step rest outside an
explicit program. The service extracts the step from the
methodology record for validation, the gate, and the
refine.

The methodology description carries the rule into the load
prompt. The explicit-program prompt states verbatim rests.
The refine prompt names the declared step without a value.
Flow pose transitions do not change: the flow methodology
declares no step, and its range and recovery scaler stay as
they are.
