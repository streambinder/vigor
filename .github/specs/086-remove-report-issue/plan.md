# Plan 086

Removal only, layer by layer, no replacement surface:

1. `app`: delete the menu item and dialog in the training
   details screen; delete the flag, its state, and its
   validity term in the feedback modal; delete
   `activityReports` from the result and the service; delete
   six keys from the ten ARB files; regenerate localizations
   and models with the project codegen.
2. `backend`: delete the report route, handler, DTOs, service
   function, and model; delete `activityReports` from the
   completion DTO, handler, and service; delete the
   AutoMigrate and account-deletion entries; update callers
   and tests; add the legacy completion regression.
3. `cockpit`: delete the reports table, scripts, delete route,
   queries, and data field; regenerate templ output.
4. `lifecycle`: delete the `reports` test table and the
   obsolete completion argument; keep the run-evidence
   `report` package unchanged.
5. Formatters per the golden standard, coverage at least 90%
   on touched surfaces, one signed commit, push, branch CI
   green on the exact head, then the pull request.
6. The live table drop is proposed to the owner for manual
   execution after deploy. Code never runs it.
