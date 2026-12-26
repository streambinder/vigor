# Cycle 034 plan: flat equipment

Knowledge data first: equipment records drop the parent
field, leverage machine and sled machine leave the
vocabulary. The loader decodes equipment records with
unknown fields rejected, so the flat shape is fail-closed.
Dedicated and loadable stay traits in the data; neither
implies a parent.

The backend model drops the parent field, the expansion
helper, and the parent map. The exercise record drops the
derived equipment-parents list. Servability predicates in
retrieval and activity alternative match mentioned IDs
exactly. Element injection, favorite equipment, the judge
equipment list, and the selected-equipment merge read the
declared IDs as declared. Exclusion bans by exact mentioned
ID. The equipment API exposes the flat vocabulary with
names and traits, no parent.

Validation reads the same canonical vocabulary the API
exposes, equipment plus modifiers, and rejects unknown IDs
on gym create and update and on favorite equipment in a
profile update. The app selector renders one flat list
sorted by ID; app models drop the parent field.

Production data migrates by hand in the recorded sequence:
backup, migration under cycle 029 code, then merge and
deploy. No code-side data migration runs.
