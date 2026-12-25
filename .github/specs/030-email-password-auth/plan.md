# Cycle 030 plan: email and password authentication

Status: ratified 2026-12-25 (Q-001 to Q-010 as proposed),
implementation and local verification complete. Q-011, an
environment feature gate, was ratified by the owner the same
day after the pull request opened and superseded the same
day by Q-012: the enabled state derives from the mandatory
mail configuration inside the mail package, with no gate
variable.

## Approach

Keep the existing identity model. Add one mail package, one
email-authentication service surface, and app screens on the
existing entry and settings. No new account system, no new
session model.

Ratified choices: Resend through its HTTPS API from a dedicated
subdomain (Q-001); anti-abuse caps as specified (Q-002); the
AA-05 challenge is deferred and stays specified only (Q-003);
a legacy unverified local password retires on a verified Google
claim (Q-004); verification and reset links carry the token in
the fragment and need a confirmation tap (Q-005); token
lifetimes 24 hours, 60 minutes, seven days (Q-006); Argon2id
for new hashes with transparent bcrypt upgrade (Q-007);
passwords of 12 to 128 characters with no composition rule
(Q-008); dedicated subdomain, no-reply sender, monitored reply
address (Q-009); one pull request, one signed commit, branch CI
green on the exact head before opening (Q-010); the whole
email surface behind the derived mail-enabled state, closed
until the mandatory mail configuration is complete, so the
deploy lands before the mail parameters exist (Q-012,
superseding the Q-011 gate variable).

## Backend design

- `backend/mail`: the dedicated mail package. It owns the
  mandatory environment configuration, the exported enabled
  function that derives the state from that configuration,
  one generic provider interface, fixed templates in ten
  languages, and provider selection. The one implementation
  today lives in `resend.go`: the official Resend Go SDK
  carries the API calls and the Svix signature check; a
  hand-rolled adapter would own request and error shapes
  plus security-sensitive signature code for no gain, so
  library delegation wins. Outside the package, the backend
  uses only the enabled function and the generic interface;
  no provider name or type crosses the boundary, so a later
  provider switch stays inside this package.
- `backend/service`: email normalization and format check,
  password policy and hashing (Argon2id, bcrypt verify with
  upgrade, dummy comparison, bounded hash concurrency),
  pending registration, verification, reset, identity listing,
  authenticated password set and change, explicit Google
  linking, and the Google reconciliation rules. Handlers stay
  thin: parse, map errors, answer generically.
- Google token validation stays in the handler layer shape of
  today, extended with `email_verified` and `verified_email`.
  Resolution moves behind service functions that tests drive
  directly, so race and legacy cases need no network stub.
- Sessions gain an authentication time. The access token
  carries it; the refresh row stores it and rotation preserves
  it, so a refresh never makes an old sign-in fresh. FR-12
  reads it for the 15-minute rule. Rows from before this cycle
  carry no authentication time and count as not fresh.
- Client IP comes from Fiber with an explicit trusted-proxy
  configuration (`TRUSTED_PROXIES`). Without the variable, no
  forwarding header is believed. A spoofed header from an
  untrusted peer changes nothing.

## Data design

Additive AutoMigrate only: `users.email_verified_at`,
`pending_registrations`, `email_tokens`, `email_send_ledgers`,
`email_suppressions`, `auth_attempts` for the login cap, an
authentication-time column on the refresh-token table, a
verified-at column on identities, and unique indices on
identities (provider plus subject where the subject is not
empty; user plus provider). The partial index form is proven by a
test that creates the indices through GORM on the test database
engine (the uuid defaults target PostgreSQL, so full AutoMigrate
cannot run there); the same tag form serves PostgreSQL.

Send reservation is one transaction: check suppression, caps,
and live token; write the token row and the ledger row; commit;
then call the provider with an idempotency key derived from the
token row. A provider error deletes the ledger row and
invalidates the token, so the validation bar holds: no ledger
send, generic response. Per-address and global serialization
uses a transaction advisory lock on PostgreSQL; the unique
indices decide registration and identity races everywhere.

Address hashes in the ledger, token, suppression, and attempt
tables are keyed HMAC values. The key is deploy configuration
(`MAIL_HASH_KEY`), separate from every other secret.

Interpretation recorded against the spec text: a public
registration for an address that already holds any user row,
verified or legacy unverified, sends no mail and writes no
pending row. FR-06 covers the account that appears after the
pending row; this rule covers the account that was already
there, under the same principle: a planted registration never
arms a password on an existing account, and a verification
never flips a legacy account to verified while its possibly
planted password still exists. The legacy owner claims the
account through Google per FR-19.

## App design

- The unauthenticated entry keeps Google and gains email login
  and registration actions. New screens: email login,
  registration with the generic check-your-mail state and
  resend, reset request, and the link confirmation screen for
  verification and reset with a paste-a-link fallback.
- Deep links: `/auth/verify` and `/auth/reset` with the token
  in the fragment. Android gains the `/auth/` App Link prefix
  beside `/t/`. Web reads the cold-start route and fragment.
  A warm link pushes the confirmation screen; opening a link
  consumes nothing until the confirmation tap.
- Settings gains an account section: linked identities, set or
  change password, link Google. The section states plainly
  when no password exists. Explicit linking confirms a
  different Google address in the interface before the backend
  accepts it.
- Copy lands in all ten `.arb` locales in the same change.
  Mail templates carry the same ten languages in the backend.
  Components come from the official Material set; password
  fields carry platform autofill hints and show/hide.

## Configuration and gates

One middleware on the email routes plus password login and
explicit Google linking reads the mail package enabled
function: mail not enabled answers 404, and `GET
/auth/config` reports the derived state for the app, which
fails closed on any unreadable answer. The webhook, Google
sign-in, refresh, and logout stay outside. The app hides the
email entry actions and the settings account section while
mail is not enabled. Startup logs the state: absent
configuration as information (a lone `FRONTEND_URL` counts
as absent, never partial), a partial or invalid mandatory
set as an error naming the variable classes, complete
configuration as enabled. Startup never refuses mail
configuration. The security fixes and the additive schema
are not gated: the unique indices apply at deploy startup
whatever the mail state says, so the duplicate counts stay a
pre-merge gate.

Environment names only in the repository: `MAIL_PROVIDER`,
`MAIL_API_KEY`, `MAIL_FROM`, `MAIL_REPLY_TO`,
`MAIL_WEBHOOK_SECRET`, `MAIL_HASH_KEY`, `FRONTEND_URL` (the
mandatory set that derives the enabled state),
`MAIL_KILL_SWITCH` (separate: stops sends, never closes the
surface), `TRUSTED_PROXIES` (network configuration, outside
the enabled state). No gate variable exists. Completing the
mandatory set opens the surface; nothing else flips.

Pre-merge gates for the owner, outside this change: the
read-only production counts (identities by provider, duplicate
identity groups, mixed-case duplicate emails), because
AutoMigrate applies the indices at deploy startup whatever
the mail state says, and the on-device check of the merged
build with mail disabled, where the interface must read
exactly as today. Duplicates stop the merge for a manual
decision. Gates for activation, after the deploy: provider
account and sending-subdomain DNS (SPF, DKIM, DMARC, tracking
off), the complete mandatory deploy mail values, webhook
endpoint registration, then a restart and a full-flow check
on the instance.

## Verification

Armed tests per the spec validation bar: pre-hijacking,
reconciliation both directions, enumeration including one hash
comparison per login path, anti-bombardment caps and kill
switch, token expiry and single use, reset revocation, races,
configuration failure, webhook suppression, the derived
state in every shape (absent, frontend-only, partial, each
mandatory class invalid, complete, kill switch on and
invalid) on routes and in the app, a fake generic provider
outside the mail package, and app widget
tests for every new screen. Backend coverage stays at or above
90 percent per package, including the new mail package. Local
checks mirror CI; branch CI on the exact head is the truth
before the pull request opens.

## Converge notes

- AA-02 wording clarified in the spec at converge: the cooldown
  blocks a second send, and the first send after it invalidates
  the earlier token, so one live link per purpose holds. The
  implementation already matched; no behavior changed.
- Server-only models carry no JSON fields, so the code
  generator now skips them instead of emitting empty Dart
  classes. Generated identity DTOs no longer expose the
  provider subject to the app.
- A localization completeness test gates key parity across the
  ten locales. It exposed 32 pre-existing missing keys in eight
  locales, filled in this cycle beside the new copy.
- Known residual, unchanged from before this cycle: the Google
  access-token userinfo fallback does not verify audience. This
  cycle only adds the verified-email requirement on both paths.
  Tightening the fallback is a separate decision.
- AA-05 (challenge) stays specified and unimplemented per
  Q-003. Caps, ledger, and kill switch are the live controls.
