# Cycle 056 plan

Extract the declared block shape for the selection node the
same way the load node already extracts it: a note rendered
from the methodology record (description plus activity and
repeat ranges) appended to the selection user prompt for
guided generation, empty for explicit programs and undeclared
shapes. Pairing semantics stay in the knowledge description;
code carries no methodology-specific rule.

Split the selection count from the total selection cap. The
priced slot budget, rounded down to whole blocks when the
record declares a fixed size above one, is the work-exercise
count the prompt states; the opener slot rides on top of it
for the reservation and coverage caps that count total
entries. Rounding runs after the prompt exercises cap and
before reservation planning, guided generation only.

State the two deterministic rules the prompts must honor: the
pinned-opener exemption in the load template shape line
(regenerated with the pinned template generator) and in the
element note, and the duplicate-heavy-pattern drop in the
element note whenever a contraindicated pattern is in force,
so selection and load both read it.

Name the broken block in the gate violation, and floor a
block-shape restart at the selection node inside the restart
ranking, leaving the ranking in charge of every other defect
and of shape rankings that already name an earlier node. The
ranking question states that shape binds selection and load
together.

Regressions cover the slot rounding table, the selection note
and its empty cases, the element note rules, the load shape
exemption line, the gate naming the orphan block, and the
restart floor against a load-blaming ranking. Verify with the
backend suites locally, then branch CI on the exact head
before the pull request opens. No knowledge change. One
signed commit, spec and implementation together.
