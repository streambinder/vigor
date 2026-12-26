# Cycle 035 tasks: registrations gate

Status: owner request of 2026-12-26, implementation
complete.

- [x] T001 Investigation: creation points traced to email
      registration and the Google sign-in creation branch;
      pending verification identified as prospective closure
- [x] T002 Owner decisions recorded: environment gate on
      creation only, uniform HTTP 403 on the registration
      endpoints, existing users untouched
- [x] T003 Service gate parser, register check, Google
      creation check, startup logs
- [x] T004 Handler 403 mapping, registrations middleware
      before the mail gate, config field
- [x] T005 App config parsing, entry without create-account,
      localized 403 message in all locales, codegen
- [x] T006 Backend and app tests: parsing, route combinations,
      Google new against existing, sign-in and pending
      verification while closed, entry and message
- [x] T007 Converge: formatters, codegen diff audit, diff
      audit against master
- [ ] T008 One signed commit, branch CI green on the exact
      head, pull request opened, owner merges
