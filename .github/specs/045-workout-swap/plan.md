# Cycle 045 plan: workout-view catalog swap

1. Backend service: extract the activity context load and
   participant/completed authorization shuffle already
   performs, add the swap beside it with catalog validation,
   mobility phase rule, dose adaptation, and plan deviation
   replacement.
2. Handler and DTO: `POST /activity/swap/:id` mirroring the
   shuffle route and error shapes; regenerate Dart DTOs.
3. App: swap service call, row action beside shuffle,
   picker reuse, override draft clearing, strings in ten
   locales, regenerated localizations.
4. Tests: service regressions for semantics, dose, partner,
   plan deviation, mobility, unknown exercise, no-op;
   handler route errors; app swap strings and service
   payload. Coverage gates stay green.
5. Branch CI green on the exact head before the pull
   request opens; one signed commit, spec and implementation
   together.
