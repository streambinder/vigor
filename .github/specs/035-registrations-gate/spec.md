# Cycle 035: registrations gate

**Feature Branch**: `feat/035-registrations-gate`

**Created**: 2026-12-26

**Status**: Owner request of 2026-12-26. The owner merges and
decides when the gate closes in production.

**Input**: an environment variable on the backend disables new
registrations, by email and by Google. Registered users keep
signing in and using the product as before. The backend answers
the registration endpoints with HTTP errors that match the
variable.

The investigation traced account creation to two points. Email
registration starts a pending registration and sends a
verification mail. Google sign-in creates the account when the
subject is unknown and no account holds the verified address.
Email verification creates the account from a pending
registration that started earlier.

## Decision

`REGISTRATIONS_ENABLED` gates creation only. Absent, `true`,
`1`, and `yes` keep registrations open, with the current
behavior unchanged. `false`, `0`, and `no` close registrations.
Trimming and case do not matter. An invalid value closes
registrations and logs a startup error that names the variable
and never a value. A typo never reopens registrations. The
backend starts in every state, and existing sign-in never
depends on the variable. Startup logs the closed state.

With registrations closed, `POST /register` answers
`403 {"error":"registrations are disabled"}` for every input:
new address, registered address, and invalid input alike. The
check runs before validation, hashing, and lookup. No mail
leaves and no pending row lands, so the answer separates no
address state. The registrations check runs before the mail
gate on this route: closed registrations answer 403 even when
the mail surface is closed. Open registrations with a closed
mail surface keep the current 404.

Google sign-in resolves as before for an existing identity and
for a verified address that matches an existing account: the
auto-link and the sign-in proceed. A fully new Google account
answers the same 403 body and creates no user or identity row.
The check sits inside the transaction at the creation point.
Unverified Google addresses and account conflicts keep their
current answers.

Nothing else closes. Email sign-in, refresh, logout, password
reset, verification of a pending registration started before
the closure, verification resend, authenticated password set,
authenticated Google linking, identity listing, and the mail
webhook work as before. The closure is prospective: a pending
registration expires on its own schedule.

`GET /auth/config` adds `registrations_enabled` beside
`email_auth_enabled` and exposes nothing else. The app hides
the create-account entry when registrations are closed and
keeps Google sign-in, email sign-in, and the paste-a-link
entry. A missing field from an older backend reads as open. A
403 from registration or from a new Google account shows one
dedicated localized message in every app locale.

## Requirements

- R1. The variable parses as decided above. An invalid value
  fails closed with a startup error log. A closed state logs
  at startup. Existing sign-in never depends on the variable.
- R2. Closed registrations make `POST /register` answer the
  uniform 403 for every input, before the mail gate, with no
  mail and no pending row.
- R3. Open registrations keep the current behavior on every
  route, including the mail gate 404.
- R4. Google sign-in for an existing identity or an existing
  account proceeds when registrations are closed. A fully new
  Google account answers the uniform 403 and creates no row.
- R5. Sign-in, session, reset, pending verification and
  resend, authenticated password and linking, identities, and
  the webhook stay open when registrations are closed.
- R6. `GET /auth/config` reports `registrations_enabled`. The
  app hides create-account when closed, tolerates a missing
  field as open, and localizes the 403 message in all locales.

## Verification

Backend tests cover the variable parsing, the uniform register
refusal with no mail and no pending row, the route answers for
closed and open registrations against an open and a closed
mail surface, Google creation refused with no rows, Google
existing identity and auto-link accepted, email sign-in
accepted, and pending verification accepted, all with
registrations closed where stated. App tests cover config
parsing with the field present, absent, and malformed, the
entry without create-account, and the localized 403 message.
Branch CI is green on the exact head before the pull request
opens. The owner merges.
