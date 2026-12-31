# Plan 068: derived tuning parameters never empty the pool

1. `backend/llm/rag`: servable work count over the pool
   scopes (admitted work, equipment, type, flags), reusing
   `admittedWorkScope` and `servableWith`.
2. `backend/service/training.go`: track declared versus
   derived for type and flags at derivation fill; at the
   existing type-availability point, drop unservable derived
   flags/type with a log record, return a typed
   flag-unavailable error for declared flags.
3. Handler mapping for the new typed error beside the type
   error, if the handler switches on it.
4. Tests: rag count, service integration fixture (derived
   flag absent from catalog, declared flag unservable,
   derived type unservable), handler mapping.
5. Lifecycle rerun of affected profiles on the branch base.
