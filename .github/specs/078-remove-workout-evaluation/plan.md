# Plan 078

Removal only, layer by layer, no replacement surface:

1. `app`: delete the rating section, state, and gate in the
   feedback modal so Complete is one tap; delete payload,
   model, DTO, and `hasData` terms; delete the five keys from
   the ten ARB files; regenerate localizations and models
   with the project codegen; update app tests and add the
   one-tap payload test.
2. `backend`: delete model and DTO fields, handler and
   service parameters, and upsert columns; delete the
   recent-issue builder, its history field, its prompt lines
   in the four templates, and the dead `quality_bad` branch
   in the signal and load-target paths; regenerate
   quicktemplate output; update callers and tests; add the
   single-generation regression and the legacy payload test.
3. `cockpit`: delete the bad-quality query, handler series,
   view chart, and data field; regenerate templ output.
4. `lifecycle`: stop submitting the derived rating in the
   adapter; keep latent execution quality and the oracle
   metric unchanged; update adapter tests.
5. Formatters per the golden standard, coverage at least 90%
   on touched surfaces, one signed commit, push, branch CI
   green on the exact head, then the pull request.
6. Rerun experienced, advanced, and plan-user, 1 month, seed
   42, challenge-only, suffix `_078`; compare demand and
   completion against the sweep. Declare spend; stop at the
   cumulative cap.
7. The live column drop is proposed to the owner for manual
   execution after deploy. Code never runs it.
