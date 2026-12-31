# Plan 072: oracle work-type exemption

1. `lifecycle/oracle/oracle.go`: `Version` 2 to 3 with the
   comparability note; `Input.TypeExemptExerciseIDs`; checkTypes
   exempts profile favorites plus the reported set, counts
   `work_type_mismatch_count` and `work_type_exempt_count`, and
   judges requested-type and mixed-type over non-exempt work
   only. Package comment states the exemption semantics.
2. `lifecycle/engine/engine.go`: `Served.TypeExemptExerciseIDs`
   carried into the oracle input unchanged.
3. `lifecycle/vigor/vigor.go`: the real adapter reads the
   exemption set from the trajectory selection step in
   `served`, before the replay copy drops the trajectory:
   conflict records with opponent `type filter` and winner
   `prompt`, survival records with kind `appended`, exercise
   IDs deduplicated and sorted. An absent or unparsable step
   contributes none, matching the backend step readers.
4. Tests: oracle regression (favorite and exempt opener across
   type count no mismatch, non-exempt cross-type counts one,
   mixed-type judgement ignores exempt work, version 3);
   adapter extraction fixture (conflict win and survival
   append in, conflict loss and refused survival out, absent
   trajectory empty); engine plumbing through the fake adapter
   shape unchanged.
5. Formatters, lint, coverage at least 90% on touched surfaces
   (lifecycle module gate), one signed commit, PR stacked on
   `feat/070-lifecycle-actor-constraints` unless it has merged,
   CI green on the exact head. No merge, no deploy, no
   lifecycle rerun in this cycle.
