# Cycle 030: email and password authentication

**Feature Branch**: `feat/030-email-password-auth`

**Created**: 2026-12-25

**Status**: RATIFIED 2026-12-25. The owner accepted Q-001 to
Q-010 as proposed and ordered implementation. AA-05 stays
specified and deferred per Q-003. Q-011, an environment
feature gate, was ratified by the owner on 2026-12-25 after
the pull request opened, so the merge and the deploy can land
before the mail parameters of the instance exist. Q-012,
ratified the same day, supersedes Q-011: no gate variable
exists, and the mail package derives the enabled state from
the mandatory mail configuration itself.

**Input**: owner request of 24/12/2026, restated 25/12/2026: add
email authentication to Vigor, with reconciliation between Google
users and email users in both directions, without turning Vigor
into an email spammer. The owner chose email plus password over a
one-time code or a magic link on 25/12/2026.

## Context

Master is `392e4021`. The backend is Go, Fiber, and GORM on
PostgreSQL. The app is Flutter for Android, iOS, and web, in ten
languages. Google Sign-In is the only sign-in method in the app.

The hypothesis under test has two parts. First, an email plus
password path can join the existing identity model without a
second account system. Second, the mail volume of that path can
stay small and bounded, so an attacker cannot use Vigor as a
mail cannon against a third party. The investigation below
checks both parts against the code.

## Investigation

Findings on master `392e4021`:

- **The local path exists, without safeguards.** `POST /register`
  and `POST /login` accept an email and a password. The password
  hash is bcrypt at the default cost. The identity row carries
  provider `local`. No format check guards the email. No policy
  guards the password; an empty password registers. No
  verification, no reset, and no rate limit exist on any
  authentication endpoint. The only Fiber limiter guards
  `/health/sync`.
- **The endpoints are public, so legacy local accounts are
  possible.** The app never calls `/register` or `/login`; the
  register and login DTOs exist in the app and stay unused. Any
  network caller can still create a local account with any email
  address, verified by nobody. The production count of `local`
  identities is not readable from the repository. This cycle
  must treat a pre-existing unverified local account as real,
  not as a corner case.
- **Google reconciliation exists and is unsafe.** `POST
/auth/google` validates an ID token, with a userinfo fallback
  for access tokens. Resolution order: identity by provider and
  subject, then user by email with a new linked identity, then a
  new user. The handler never reads `email_verified` or
  `verified_email`. Combined with unverified local registration,
  this is account pre-hijacking: an attacker registers the
  address of a victim with a password the attacker knows; the
  victim signs in with Google and lands in the attacker account,
  which the attacker also opens with the password.
- **The reverse direction is blocked.** Register rejects an
  email that already exists. A Google user cannot add a
  password. No authenticated endpoint sets or changes a password
  or lists the linked identities. `GET /user` returns the user
  and the profile, never the identities.
- **Email identity is case-sensitive today.** No code path trims
  or lowercases an email. The unique index on `users.email` is
  case-sensitive in PostgreSQL. The same mailbox can exist twice
  under two cases, and a Google address in one case misses a
  local account in another case.
- **Enumeration leaks exist.** Register answers `email already
exists` in clear text. Login returns at once for an unknown
  email and runs a bcrypt comparison for a known one, so timing
  separates the two cases. Login also fails fast when the user
  has no `local` identity, which reveals a Google-only account.
- **Identity uniqueness is not enforced.** No unique index
  covers provider plus provider user ID, and none covers user
  plus provider. Two parallel Google sign-ins for one new user
  can insert two identities, or two users where the email index
  does not collide first. Reconciliation races need database
  constraints, not application checks alone.
- **Sessions are already suitable.** An access JWT lives two
  hours. A refresh token is opaque, lives seven days, rotates
  on use, and carries a revoked flag. A password reset can
  revoke every refresh token of the user with one update. The
  refresh token value sits in the database in clear text; that
  weakness is out of scope here and stays recorded.
- **Deep links exist for one path only.** The app uses
  `app_links`. Android App Links verify one host with the path
  prefix `/t/` for shared trainings. The web build reads the
  cold-start route name. No iOS universal-link entitlement or
  association file exists. A mail link therefore opens the
  Android app only after a new path prefix joins the manifest,
  opens the web app elsewhere, and needs a paste fallback.
- **Client IP is not trustworthy yet.** Fiber runs without a
  trusted-proxy configuration. Behind the production reverse
  proxy, `c.IP()` returns the proxy address, so a per-IP limit
  collapses into one shared bucket. A raw `X-Forwarded-For`
  header is attacker-controlled. Per-IP limits need an explicit
  trusted-proxy decision before they mean anything.
- **Configuration is environment only.** The backend reads
  secrets and endpoints from environment variables, for example
  `JWT_SECRET` and `GOOGLE_CLIENT_ID`. The compose file passes
  variables through; `.env.example` lists names without real
  values. `FRONTEND_URL` already builds absolute links for
  shared trainings. Mail configuration follows the same shape.
  A missing Google client ID fails the Google endpoint with a
  server error; mail configuration must fail as loudly.
- **Schema change is AutoMigrate only.** Startup runs
  `AutoMigrate` over the model list. The canonical schema is
  the only code-side migration. New tables and new nullable
  columns fit that rule. A new unique index over existing rows
  can fail at startup when duplicates exist, so the deploy
  needs a read-only count check first.
- **The user interface has a natural home.** The Google screen
  is the unauthenticated entry. The profile screen holds logout
  and reaches settings. Password and linked-account management
  belong in settings, next to the other account actions. The
  app has ten `.arb` locales and official Material components;
  form fields, buttons, and dialogs come from that set.

### Mail provider check, 25/12/2026

Volumes here are tiny: one verification mail per registration
and one reset mail per reset. Four providers were checked on
their public pricing and documentation pages.

| Provider   | Free tier                                  | Paid step                                             | API and SMTP     | Suppression and events                                                     |
| ---------- | ------------------------------------------ | ----------------------------------------------------- | ---------------- | -------------------------------------------------------------------------- |
| Resend     | 3,000/month, 100/day, 3 domains            | $20/month, 50,000                                     | Both, every plan | Automatic suppression; signed webhooks                                     |
| Brevo      | 300/day, after account approval            | $9/month, 5,000                                       | Both, every plan | Automatic suppression; webhooks without a payload signature                |
| Postmark   | 100/month, never expires                   | $15/month, 10,000                                     | Both, every plan | Automatic suppression; webhooks without HMAC, Basic Auth plus IP allowlist |
| Amazon SES | No free sending allowance for new accounts | $0.16 per 1,000 on the default plan, $0.10 à la carte | Both             | Account suppression list; events through SNS                               |

Notes per provider:

- **Resend.** The free tier covers the expected volume with
  room to spare. The 100/day cap is itself a hard anti-abuse
  ceiling. Signed webhooks verify bounce and complaint events.
  Domain setup needs DKIM, SPF, and DMARC records on the
  sending subdomain.
- **Brevo.** The free tier is larger and the company is
  European. The account is a marketing platform first;
  transactional mail shares the credit pool. Sending starts
  after a manual account approval. Webhooks carry no signature,
  so the endpoint needs a bearer token or an IP allowlist.
- **Postmark.** Transactional only, with a strong delivery
  reputation and separate message streams. The free tier of 100
  mails per month is a test allowance, not a production one.
  Production use means a paid plan from day one.
- **Amazon SES.** The cheapest per mail and the most work: an
  AWS account, IAM credentials, a sandbox exit review before
  production sending, and SNS plumbing for bounce and complaint
  events. The owned surface grows the most.

Recommendation: Resend on the free tier, through its HTTPS API,
from a dedicated sending subdomain. The choice stays Q-001.
The backend isolates the provider behind one small internal
interface, so a later switch changes one adapter and the DNS
records, not the authentication logic.

## Verdict

**Build narrow.** Email plus password, mail only for
registration verification and password reset, reconciliation in
both directions under a verified-email rule, and quantified
anti-abuse caps. The identity model already carries the shape;
the work is safeguards, flows, and interface, not a new account
system.

Alternatives, and why each loses:

- **One-time code or magic link at every login.** Every login
  sends mail. Volume and abuse surface grow by an order of
  magnitude. The owner rejected this option on 25/12/2026.
- **Email plus password without verification.** Registration
  stays a pre-hijacking tool and a squatting tool. Rejected.
- **Verification mail from the personal mail server.** A
  reputation burn then hits personal mail. A dedicated
  subdomain through a transactional provider isolates the
  damage. Rejected.
- **A third-party identity platform.** It replaces the identity
  model, the token model, and the Google flow to solve a narrow
  problem. The owned surface and the migration risk grow.
  Rejected for this cycle.
- **Abandon email authentication.** Google-only sign-in excludes
  users without a Google account and leaves the public
  unverified `/register` endpoint as a standing hazard. Even
  abandonment needs the endpoint closed or guarded. Rejected.

## Scope

In scope:

- Registration with email and password, verified by mail
  before the account can sign in.
- Login with email and password for a verified account.
- Password reset by mail, with refresh-token revocation.
- A Google user sets a password from an authenticated session,
  with no mail.
- A verified email user links Google, automatically under the
  verified-email rule or explicitly from a session.
- Treatment of pre-existing unverified local accounts.
- Anti-abuse caps on every mail-sending and credential endpoint.
- App screens for login, registration, verification, reset, and
  account settings, in ten languages.
- Provider integration, sending-subdomain DNS requirements, and
  bounce and complaint handling.
- A derived mail-enabled state over the whole email surface,
  closed until the mandatory mail configuration is complete,
  per Q-012.

Out of scope:

- One-time codes, magic links, passkeys, and other providers.
- Email change for an existing account.
- Unlinking an identity, except the legacy-password retirement
  in FR-19.
- Marketing mail, notifications, and digests.
- Refresh-token storage hardening, recorded above.
- Account merging when two verified accounts already hold data.
  That case fails closed and waits for a manual decision.

## Functional requirements

### Email identity

- **FR-01 Normalization.** The backend trims whitespace and
  lowercases every email at entry: registration, login, reset,
  and the Google claims. No other rewriting applies. Dots and
  plus-tags stay significant. Fixtures use `example.com`
  addresses only.
- **FR-02 Format check.** The backend rejects a malformed email
  with a generic response. The check is syntactic only. No MX
  lookup gates registration, because a lookup result is not
  proof of ownership and adds a failure mode.
- **FR-03 Verified flag.** A user row carries
  `email_verified_at`, null until verification. A Google-created
  user with a verified Google email starts verified. A local
  user starts unverified and cannot sign in before verification.

### Registration and verification

- **FR-04 Pending registration.** Registration writes a pending
  registration, not a user. The pending row holds the normalized
  email, the password hash, and an expiry of seven days. No
  account, no profile, and no session exist before verification.
  An expired pending row is deleted and frees the address.
- **FR-05 Verification token.** The verification mail carries a
  link with a token of at least 32 random bytes. The database
  stores only the SHA-256 hash of the token. The token expires
  in 24 hours and works once. Consumption is one atomic update
  that requires an unconsumed, unexpired row.
- **FR-06 Verification completion.** A valid token creates the
  user, the profile, and the `local` identity in one
  transaction, sets `email_verified_at`, and deletes the pending
  row. The response issues no session; the user signs in with
  the password. A token whose email meanwhile gained a verified
  account never sets a password on that account. It answers
  with a generic notice and directs the user to sign in and set
  a password in settings. This rule stops a planted pending
  registration from arming a password on a Google account.
- **FR-07 Duplicate registration.** A second registration for
  one pending email replaces the password hash only after the
  send cooldown in AA-01, and invalidates the earlier token.
  Two parallel registrations for one email produce one pending
  row; the unique index on the pending email decides, and the
  loser receives the same generic response.
- **FR-08 Generic responses.** Registration, resend, and reset
  requests always answer with the same status and body, whether
  the address is new, pending, registered, Google-only, or
  suppressed. The app copy says that mail follows if the
  address can receive it. No response confirms an account.

### Login and password

- **FR-09 Login gate.** Password login succeeds only for a
  verified user with a `local` identity and a matching password.
  Every other case returns the same invalid-credentials error.
  The unknown-email, Google-only, and unverified cases run a
  dummy hash comparison, so timing stays uniform.
- **FR-10 Password policy.** A new password holds 12 to 128
  characters. Paste and password managers work; the field offers
  show and hide. No composition rule and no forced rotation
  apply. A password equal to the email local part is rejected.
- **FR-11 Password hashing.** New hashes use Argon2id with
  parameters at or above the OWASP minimum, 19 MiB memory, two
  iterations, one lane. A successful login with a legacy bcrypt
  hash rewrites the hash to Argon2id in the same request. Hash
  computation runs under a concurrency cap, so a login flood
  cannot exhaust memory. Q-007 records the bcrypt alternative.
- **FR-12 Authenticated password set and change.** A signed-in
  user sets a first password, or changes the current one, from
  settings. A change requires the current password when one
  exists. Setting a first password requires a fresh sign-in
  within the last 15 minutes or a repeated Google sign-in. No
  mail is sent. A change revokes every other refresh token and
  keeps the current session.
- **FR-13 Identity listing.** An authenticated endpoint lists
  the linked identities of the caller: provider, verified
  state, and creation date. It never returns a password hash or
  a provider subject. Settings shows this list, so the user
  sees which sign-in methods open the account.

### Password reset

- **FR-14 Reset request.** A reset request for a verified user
  with a `local` identity sends one reset mail under the caps
  in the anti-abuse section. Every other address sends nothing.
  The response is generic per FR-08.
- **FR-15 Reset completion.** The reset token follows FR-05
  with a 60-minute expiry. A valid token sets the new password
  under FR-10 and FR-11, consumes the token atomically, and
  revokes every refresh token of the user. Access tokens expire
  on their own within two hours. No session is issued; the user
  signs in with the new password.
- **FR-16 Reset for a Google-only account.** No reset mail is
  sent, because no password exists. The generic response hides
  this. The user signs in with Google and sets a password per
  FR-12.

### Google reconciliation

- **FR-17 Verified Google email.** The Google handler reads
  `email_verified` from the ID token and `verified_email` from
  the userinfo fallback. A missing or false value means
  unverified. An unverified Google email never links to an
  existing account and never creates a verified account. The
  sign-in fails with a generic error and a log line that names
  the cause class, never the address.
- **FR-18 Email first, Google second.** A Google sign-in whose
  verified email matches a verified local user links the Google
  identity to that user and signs in. The password keeps
  working. A Google sign-in whose verified email matches no
  user creates a verified user with a Google identity, as
  today. A pending registration for the same email stays
  pending and inert per FR-06, and expires on schedule.
- **FR-19 Legacy unverified local account.** A Google sign-in
  whose verified email matches a pre-existing unverified local
  user links the Google identity, marks the email verified, and
  retires the `local` identity in the same transaction. The
  account and its data survive. The retired password may belong
  to an attacker, so it never survives the link. The user sets
  a new password per FR-12. Q-004 records the alternatives.
- **FR-20 Google first, password second.** A Google user adds a
  password per FR-12. Registering the same email through the
  public form sends no mail and creates no pending row, because
  a verified account exists. The response stays generic.
- **FR-21 Explicit linking.** A signed-in user links Google
  from settings. The backend accepts the Google token only when
  its verified email equals the account email, or when the
  subject is unlinked and the user confirms the different
  address in the interface. A subject linked to another account
  fails closed. No merge of two data-bearing accounts happens
  in this cycle.
- **FR-22 Changed Google email.** Identity resolution by subject
  wins over email, as today. When the Google email changes, the
  account email does not change in this cycle. The new address
  never auto-links to a second account, because the subject
  match returns first. Email change stays out of scope.
- **FR-23 Races.** Unique indices enforce one identity per
  provider and subject, and one identity per user and provider.
  A losing parallel sign-in re-reads the winning row and
  continues as a normal sign-in. No duplicate user or identity
  survives a race.

### Account deletion

- **FR-24 Deletion covers the new rows.** Account deletion
  removes identities, refresh tokens, pending registrations,
  and mail tokens of the user, in the existing deletion
  transaction. The send ledger keeps only hashed addresses, per
  AA-08, so caps survive a delete-and-register loop.

### Derived mail-enabled state

- **FR-25 Derived state, no gate variable.** The mail package
  exports one enabled function. It derives the state from the
  mandatory variables alone: `MAIL_PROVIDER` naming a
  supported provider, `MAIL_API_KEY`, `MAIL_FROM` and
  `MAIL_REPLY_TO` as valid addresses, `MAIL_WEBHOOK_SECRET`,
  `MAIL_HASH_KEY` at the minimum length, and `FRONTEND_URL`
  as a valid URL. Mail is enabled only when every mandatory
  variable is present and valid. No separate gate variable
  exists, and the backend outside the mail package uses only
  the enabled function and the generic provider interface.
  Provider selection and provider-specific shapes stay inside
  the mail package, which carries one implementation today.
- **FR-26 Closed surface.** While mail is not enabled,
  registration, verification, resend, reset request and
  confirmation, password login, identity listing, password
  set and change, and explicit Google linking answer 404 as
  if the routes did not exist, and no mail leaves. The app
  hides the email entry actions and the settings account
  section, so the interface is Google-only exactly as before
  this cycle. Pre-existing local accounts never had an
  interface, so no legitimate app user depends on password
  login while mail is not enabled. The webhook stays outside
  the gate: bounce and complaint suppressions keep landing,
  signature-guarded, whenever the configuration can verify
  them; without configuration it cannot verify signatures
  and fails loud, as before. Google sign-in, session refresh,
  and logout are never gated, and mail configuration never
  refuses startup.
- **FR-27 Discovery.** An unauthenticated `GET /auth/config`
  reports the derived state as `email_auth_enabled`. The app
  reads it on entry and on the settings screen and fails
  closed: an old backend without the endpoint, a network
  error, or a malformed answer all hide the email interface.
  `/status` keeps its plain liveness shape for probes. The
  endpoint reports the derived state only, never values or
  completeness detail.
- **FR-28 Absent, partial, and complete configuration.** With
  no mail-specific variable set, the closed surface is the
  expected pre-configuration state: startup logs it as
  information, with no error. A lone `FRONTEND_URL` does not
  count as partial, because that variable exists for other
  features. When at least one mail-specific variable is set
  but the mandatory set is incomplete or invalid, the
  surface stays closed and startup logs an error naming the
  missing or invalid variable classes, never values. With
  the mandatory set complete and valid, the surface opens.
  The kill switch is separate: it stops sends with the
  generic answer, never closes the surface, and never takes
  part in the enabled state. An invalid kill-switch value
  logs loud at startup and fails mail-sending requests loud,
  while password login and Google sign-in keep working.
- **FR-29 What the gate does not cover.** The security fixes
  that stand alone stay always active, enabled or not: the
  verified-email rule on Google linking, the legacy claim
  rule in FR-19, enumeration-safe answers, email
  normalization, and the unique indices in FR-23. The schema
  is not gated either: the additive tables and indices apply
  through AutoMigrate at the deploy startup whatever the
  mail state says, so the duplicate counts stay a pre-merge
  gate. Postponing the indices would be a separate owner
  decision; this cycle does not take it. `TRUSTED_PROXIES` is
  network configuration, not mail configuration, and stays
  outside the enabled state.

## Anti-abuse requirements

The threat is concrete: a public form that sends mail to an
arbitrary address is a mail cannon. An attacker points it at a
victim address, or at many addresses to burn the sending
reputation. No design removes the first mail. These requirements
bound the rate, the total, and the blast radius.

- **AA-01 Per-address cap.** One address receives at most one
  authentication mail per 15 minutes and at most three per
  rolling 24 hours, across verification and reset combined. A
  request inside the cooldown sends nothing and returns the
  generic response. The cap counts actual sends in a persistent
  ledger, so a restart does not reset it.
- **AA-02 One live token per purpose.** Inside the AA-01
  cooldown, a new request sends nothing. After the cooldown, a
  new token invalidates the earlier unconsumed one for the same
  address and purpose. One live link per purpose is the maximum
  an attacker can keep in a victim inbox.
- **AA-03 Per-IP cap.** One client IP triggers at most five
  mail-sending requests per hour and 20 per day. The client IP
  comes from a configured trusted-proxy chain only. A spoofed
  forwarding header from an untrusted peer changes nothing.
  Login attempts cap at 10 per 15 minutes per IP and address
  pair, with a generic error past the cap. No account lockout
  exists, so an attacker cannot lock a victim out.
- **AA-04 Global cap and kill switch.** The backend sends at
  most 100 authentication mails per rolling 24 hours across all
  addresses. Past the cap, mail requests return the generic
  response and send nothing, and an error log line fires once
  per hour. An environment kill switch stops all authentication
  mail at once, without a deploy. Google sign-in and password
  login keep working under both stops.
- **AA-05 Challenge past a suspicion threshold.** No challenge
  guards the first request. A challenge is required when one IP
  passes three mail requests in an hour, or when the global
  count passes half the daily cap. The challenge is Turnstile on
  web and Play Integrity on Android; iOS uses the per-IP and
  per-address caps only in this cycle. A failed challenge sends
  nothing and returns the generic response. Q-003 decides
  whether this requirement ships in this cycle or the caps
  alone carry the first release.
- **AA-06 Fixed mail content.** Two templates exist:
  verification and reset. Each carries a fixed subject, a fixed
  body in the account language, one link, the expiry, and a
  line that tells an unexpected recipient to ignore the mail.
  No user-controlled text enters the subject, the body, or the
  headers. The sender name and address are configuration, never
  request data. No tracking pixel and no click tracking apply.
- **AA-07 Link safety.** The token rides in the URL fragment,
  so it reaches no server log and no referrer. Opening the link
  consumes nothing. The app shows a confirmation screen, and an
  explicit tap posts the token. Mail scanners that prefetch
  links therefore burn no token. The link host is the
  configured frontend origin, never a request header.
- **AA-08 Ledger privacy.** The send ledger stores a keyed hash
  of the normalized address, the purpose, the client IP, and
  the timestamp. It never stores the address or the token. Rows
  older than 30 days are deleted. Logs name outcome classes and
  counts, never addresses, tokens, or passwords.
- **AA-09 Suppression.** A hard bounce or a spam complaint from
  the provider webhook suppresses the address. A suppressed
  address receives no further authentication mail. The webhook
  endpoint verifies the provider signature, or a bearer token
  plus IP allowlist where the provider signs nothing. A
  suppressed verification leaves the pending row to expire.
- **AA-10 Sending identity.** Mail leaves from a dedicated
  subdomain of the product domain through the provider, with
  SPF, DKIM, and DMARC records for that subdomain. The personal
  mail domain and its server send nothing. A reputation burn
  then costs the subdomain, not personal mail.

## Data model

All changes are additive and canonical. Startup `AutoMigrate`
creates the new schema. No code rewrites existing values, and no
manual migration runs against the live database in this cycle.

- `users.email_verified_at`: nullable timestamp. Existing rows
  start null. A Google-created user receives the value at
  creation from then on. Existing Google users stay null until
  a Google sign-in with a verified email sets the value; the
  login gate in FR-09 reads the flag only for password login,
  so no existing Google user is locked out.
- `pending_registrations`: normalized email with a unique index,
  password hash, creation time, expiry. One row per address.
- `email_tokens`: purpose (`verify` or `reset`), token hash
  with a unique index, pending registration or user reference,
  expiry, consumption time. One live row per address and
  purpose, enforced in the send transaction.
- `email_send_ledger`: keyed address hash, purpose, client IP,
  timestamp, with indices for the per-address, per-IP, and
  global windows. Rows expire after 30 days.
- `email_suppressions`: keyed address hash, reason class,
  timestamp. The provider list stays the source of truth; this
  table is the local gate before a send.
- `identities`: unique index on provider plus provider user ID
  where the provider user ID is not empty, and unique index on
  user plus provider. The plan phase proves the partial index
  form under GORM, or stores the user ID as the provider user ID
  for the `local` provider. A read-only duplicate count runs
  before deploy; duplicates stop the deploy for a manual
  decision, because `AutoMigrate` would fail at startup.

Existing mixed-case emails stay as stored. Lookups compare the
normalized input against the lowercased stored value. Two stored
rows that differ only by case fail closed with a generic error
and an operator log line. No code merges them.

## Configuration

Environment variables, names only, values in the deploy secret
store. The mandatory set below derives the enabled state per
FR-25; no gate variable exists.

- `MAIL_PROVIDER`: provider selector. A supported value is
  mandatory; empty or unsupported disables mail.
- `MAIL_API_KEY`: provider credential.
- `MAIL_FROM`: sender address on the dedicated subdomain.
- `MAIL_REPLY_TO`: monitored reply address per Q-009.
- `MAIL_WEBHOOK_SECRET`: webhook verification secret.
- `MAIL_HASH_KEY`: key for the address hashes in AA-08.
- `FRONTEND_URL`: existing variable; builds the mail links.
- `MAIL_KILL_SWITCH`: stops all authentication mail when set.
  Separate from the enabled state per FR-28.
- `TRUSTED_PROXIES`: proxy addresses whose forwarding headers
  the backend believes, for AA-03. Network configuration,
  outside the enabled state.

Fail-loud rule: a partial or invalid mandatory set keeps the
surface closed and logs the missing or invalid variable
classes at startup, never values. No mail-specific variable
set is the expected pre-configuration state and logs as
information; a lone `FRONTEND_URL` never reads as partial.
The backend never falls back to a local mail server and never
pretends a mail was sent. Google sign-in never breaks on mail
configuration, so a mail outage does not lock out existing
users. The kill switch is the one deliberate exception to
loud failure: it returns the generic response, because an
operator pulls it during an abuse event.

## App and localization

- The unauthenticated entry offers Google, and, only when the
  config endpoint reports mail enabled, email login and
  registration. With mail disabled or unreadable, the entry is
  Google-only and the settings account section is absent,
  with no gap left in the layout. Email login asks for address and password, and
  offers reset. Registration asks for address and password
  twice, then shows the generic check-your-mail state with a
  resend action under the same caps.
- The verification and reset links open a confirmation screen.
  Android gains the `/auth/` App Link prefix beside `/t/`. Web
  reads the route and the fragment at cold start. iOS and any
  other surface open the web app. Every surface also accepts a
  pasted link, so a mail read on another device still works.
- Settings gains an account section: linked identities per
  FR-13, set or change password per FR-12, and link Google per
  FR-21. The section states plainly when no password exists.
- All new copy lands in all ten `.arb` locales in the same
  change. Mail templates carry the same ten languages; the
  pending registration stores the app language, and a reset mail
  uses the profile language. An unknown language falls back to
  English.
- Components come from the official Material set. Password
  fields use the platform autofill hints for email, new
  password, and current password, so password managers work.

## Validation bar

Armed regression tests join the standing suite and stay armed.
Backend coverage stays at or above 90 percent.

- **Pre-hijacking.** Register a pending account for an address,
  then sign in with Google for that address: the Google account
  opens, the planted password never works, and the verification
  token sets no password. Repeat with a legacy unverified local
  account: Google sign-in links, retires the local password,
  and keeps the data.
- **Reconciliation both directions.** Verified local user plus
  Google sign-in links one identity and both methods sign in.
  Google user sets a password in settings and signs in with it.
  Public registration for a Google address sends no mail.
  Explicit linking with a subject owned by another account
  fails closed. A changed Google email resolves by subject.
- **Enumeration.** Registration, resend, and reset responses
  are byte-identical for new, pending, registered, Google-only,
  and suppressed addresses. Login errors match for unknown,
  Google-only, unverified, and wrong-password cases, and each
  path runs one hash comparison.
- **Anti-bombardment.** The fourth mail to one address in 24
  hours does not send. A request inside the cooldown does not
  send. A live token blocks a resend. The per-IP and global
  caps stop sends at the stated numbers. The kill switch stops
  all mail and nothing else. A spoofed forwarding header does
  not move the per-IP bucket. Caps survive a backend restart.
- **Tokens.** An expired token fails. A consumed token fails on
  reuse. A new token invalidates the earlier one. The database
  holds no clear-text token. Opening a link without the
  confirmation tap consumes nothing.
- **Reset.** A reset revokes every refresh token, the old
  password fails, the new password works, and a Google-only
  address receives no mail.
- **Races.** Parallel registrations for one address leave one
  pending row. Parallel Google sign-ins for one new user leave
  one user and one identity. Parallel verification taps create
  one user.
- **Configuration.** Absent mail configuration closes the
  surface and sends nothing; partial or invalid configuration
  does the same and logs the variable classes at startup. A
  lone `FRONTEND_URL` logs as the expected state, never as
  partial. A provider error sends nothing, records no ledger
  send, and returns the generic response.
- **Derived state.** With no mail configuration, with only
  `FRONTEND_URL`, and with each mandatory class missing or
  invalid in turn, every gated route answers 404, the config
  endpoint reports false, and Google sign-in, refresh, and
  status keep their answers; the webhook fails loud without
  configuration and verifies with it. With the mandatory set
  complete, the surface opens and the config endpoint
  reports true. The kill switch, on or invalid, never closes
  the surface: on answers generically and sends nothing,
  invalid fails mail-sending requests loud while password
  login and Google sign-in keep working. Outside the mail
  package, tests drive a fake generic provider. In the app, a
  false, missing, or malformed config answer hides the email
  entry actions and the account section; a true answer shows
  them.
- **App.** Widget tests cover login, registration, the generic
  mail state, reset, link confirmation, paste fallback, and the
  settings account section, in the existing test layout. All
  ten locales carry every new string; a missing key fails CI.
- **End-to-end.** One full pass on the deployed shape with a
  clearly fake fixture address class: register, verify, login,
  link Google, set password, reset, delete account. The
  verification subject is never named in commits or pull
  request text.

## Risks

- **Legacy local accounts.** The count and the ownership of
  pre-existing `local` identities are unknown from the
  repository. FR-19 assumes the mailbox owner wins. A
  read-only count by identity provider, before implementation,
  sizes the exposure without reading addresses.
- **Duplicate identities or mixed-case emails.** A new unique
  index can fail `AutoMigrate` at startup. The pre-deploy count
  check is a hard gate, and cleanup is a manual owner decision,
  never a code-side rewrite.
- **Provider account approval.** Brevo and SES gate production
  sending behind a review. Resend and Postmark send after
  domain verification. The schedule risk sits in Q-001.
- **Mail deliverability.** A new subdomain starts with no
  reputation. Verification mail in a spam folder reads as a
  broken product. Correct SPF, DKIM, and DMARC records, the
  fixed template, and the low volume are the mitigations.
- **Challenge friction.** Turnstile and Play Integrity add a
  vendor and a failure mode to a sign-in path. AA-05 keeps the
  challenge off the first request. Q-003 can defer it.
- **Argon2id memory under flood.** Each comparison allocates
  the configured memory. The concurrency cap in FR-11 bounds
  the total. The login cap in AA-03 bounds the rate.

## Open questions

Each question carries a recommendation. Ratification accepts or
replaces each one.

- **Q-001 Mail provider.** Resend free tier, Brevo free tier,
  Postmark paid, or Amazon SES? Proposal: Resend. The free
  tier fits the volume, signed webhooks verify events, and no
  approval review gates the launch. Brevo is the European
  alternative with a larger free tier and unsigned webhooks.
- **Q-002 Anti-abuse thresholds.** Per address one mail per 15
  minutes and three per day; per IP five per hour and 20 per
  day; global 100 per day. Proposal: accept as written. The
  global cap matches the Resend free daily cap, so abuse
  exhausts a free quota, never a budget.
- **Q-003 Challenge.** Ship Turnstile and Play Integrity past
  the suspicion threshold in this cycle, or ship caps alone
  first? Proposal: caps alone first, challenge as a fast
  follow only on observed abuse. The caps bound the damage to
  three mails per address per day; the challenge adds vendor
  surface to the sign-in path. AA-05 stays specified either
  way, so the follow-up needs no new design.
- **Q-004 Legacy unverified local accounts.** Retire the local
  password when a verified Google sign-in claims the address
  (FR-19), grandfather the password, or delete the accounts?
  Proposal: retire the password, keep the account and data.
  The password may be an attacker password; the data may be a
  real user history. Grandfathering keeps the pre-hijacking
  hole open. Deletion destroys data on a guess.
- **Q-005 Verification form.** Link with a fragment token and a
  confirmation tap, a typed code in the app, or both?
  Proposal: link plus paste fallback. A typed short code adds a
  brute-force surface and a second token system. The link
  works on Android, web, and iOS through the web app.
- **Q-006 Token lifetimes.** Verification 24 hours, reset 60
  minutes, pending registration seven days. Proposal: accept.
  The reset window stays short because the reset link is a
  credential. The verification window tolerates a slow inbox.
- **Q-007 Password hashing.** Argon2id for new hashes with
  transparent bcrypt upgrade at login, or bcrypt throughout?
  Proposal: Argon2id. The `golang.org/x/crypto` dependency
  already ships it, so no new dependency enters. Bcrypt also
  caps passwords at 72 bytes, which FR-10 exceeds.
- **Q-008 Password policy.** Minimum 12 characters, maximum
  128, no composition rule. Proposal: accept. Length carries
  the strength; composition rules push users to predictable
  patterns and break password managers less often at 12.
- **Q-009 Sending subdomain and sender.** A dedicated subdomain
  of the product domain, with a no-reply sender and a monitored
  reply address, or another shape? Proposal: dedicated
  subdomain, no-reply sender, replies routed to a monitored
  mailbox. The exact names are deploy configuration and stay
  out of this document.
- **Q-010 Rollout.** One pull request, one signed commit, spec
  and implementation together, branch CI green on the exact
  head before opening, direct deploy on merge? Proposal: yes,
  standing discipline. The pre-deploy read-only checks are the
  identity counts, the duplicate counts, and the DNS records.
  Mail configuration can land after the merge: the surface
  stays closed until the mandatory set is complete (Q-012).
- **Q-011 Feature gate.** Superseded by Q-012 the same day.
  As ratified, it gated the whole email surface behind a
  dedicated environment variable, off by default, so merge
  and deploy could land before the mail parameters of the
  instance exist. The variable never went live.
- **Q-012 Derived mail-enabled state.** Deprecate the gate
  variable entirely and derive the state inside the mail
  package from the mandatory variables, behind a generic
  provider interface with one implementation today, so the
  backend outside the package activates every mail function
  from that one function? Ratified by the owner on
  2026-12-25 as implemented in FR-25 to FR-29. The provider
  account, the sending-subdomain DNS, the deploy mail values,
  and the webhook registration stay gates for activation,
  not for the merge, and activation needs no extra variable:
  completing the mandatory set opens the surface. The
  read-only duplicate counts stay pre-merge, because the
  indices apply at deploy startup whatever the mail state
  says (FR-29), and the on-device check runs with mail
  disabled first: the interface must read exactly as today.
