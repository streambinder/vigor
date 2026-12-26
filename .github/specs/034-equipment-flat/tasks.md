# Cycle 034 tasks: flat equipment

Status: owner model decided 2026-12-26, implementation
complete.

- [x] T001 Investigation: parent expansion traced to cycle
      029 Q-002, leverage and sled pure categories, cable
      granting two stations, canonical ID anchoring present
- [x] T002 Owner decision recorded: no equipment parent,
      flat only, exercise mentions zero or more equipment
- [x] T003 Knowledge data flat, pure categories removed,
      loader rejects unknown equipment fields
- [x] T004 Backend exact-ID servability, exclusion,
      injection, favorites, judge, merge; parent removed
      from model, API, and app
- [x] T005 Server-side equipment ID validation on gym and
      favorite save, explicit unknown ID error
- [x] T006 Regression tests: cable exact, station exact,
      exclusion exact, unknown and removed IDs rejected,
      flat selector parsing, parent field rejected
- [x] T007 Converge: formatters, diff audit against master
- [ ] T008 One signed commit, branch CI green on the exact
      head, pull request opened, owner runs migration then
      merges in the recorded sequence
