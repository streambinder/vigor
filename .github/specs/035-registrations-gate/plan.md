# Cycle 035 plan: registrations gate

The service package owns the gate. One parser reads
`REGISTRATIONS_ENABLED` from the environment on each call, in
the same derived-state style as the mail configuration: no
cached state, no restart logic in code. The parser returns the
enabled state and whether the value is invalid. Absent and the
true spellings enable. The false spellings disable. Anything
else disables and reports invalid. `ErrRegistrationsDisabled`
is the one refusal error.

`Register` checks the gate first, before normalization,
validation, hashing, lookup, and mail. `GoogleSignIn` checks
the gate inside its transaction, after the existing-identity
and existing-account resolutions and before the creation of
the user and identity rows. No other service function checks
the gate, so sign-in, reset, pending verification, and
authenticated linking stay untouched.

The handler maps the refusal to
`403 {"error":"registrations are disabled"}` on both routes. A
registrations middleware runs before the mail gate on
`POST /register`, so closed registrations answer 403 even
when the mail surface is closed; the service check stays as
the authoritative guard behind it. `GET /auth/config` reports
the gate state beside the mail state. Startup logs the closed
state and the invalid value, next to the mail state logs.

The app reads both config fields in one fetch. A missing or
malformed `registrations_enabled` reads as open, so an older
backend keeps the current entry; the mail field keeps its
fail-closed reading. The provider carries both states. The
auth entry hides create-account when registrations are
closed. Registration maps a 403 to a dedicated flow result,
and Google sign-in maps a 403 to a dedicated error kind; the
screen renders one localized message for both. The string
lands in every locale file, and the localization and DTO
codegen outputs regenerate from their sources.

No schema change, no migration, no new dependency. The deploy
variable wiring lives outside this repository; the default
keeps production registrations open until the owner closes
them.
