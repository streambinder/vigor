# Cycle 009 plan: OpenAI token — one API key for the generic OpenAI tiers

## Shape

Docs and code in one commit, as this PR requires. The
spec stays Draft until Davide ratifies it. No behavior
change beyond the key the tier clients send.

## Backend

- New helper `openAIAPIKey` in `backend/llm/openai.go`,
  next to `openAIClient`. It reads `OPENAI_TOKEN` and
  returns its value when set and not empty. It returns
  `"NO_KEY"` otherwise.
- Both `init` call sites in `openai.go` pass
  `openAIAPIKey()` to `openAIClient` instead of the
  literal `"NO_KEY"`.
- No log line prints the token. The `query` log lines
  name provider and model only, as today.
- The OpenRouter call site in `openrouter.go` is
  unchanged. It keeps passing `OPENROUTER_API_KEY`.
- The compose file gains one commented line next to
  the tier variables, documenting `OPENAI_TOKEN` as
  optional.

## Tests

- New file `backend/llm/openai_test.go`, in the same
  package as the code it covers.
- `TestOpenAIAPIKey` sets the variable with `t.Setenv`
  and checks the helper: set returns the token, empty
  returns `"NO_KEY"`, unset returns `"NO_KEY"`.
- `TestOpenAIClientSendsAPIKey` builds a client with
  `openAIClient` against a local test server and sends
  one chat completion. The server records the
  `Authorization` header. The test checks the header
  carries `Bearer <token>` for a set token and
  `Bearer NO_KEY` for the fallback. This checks the
  wire, not only the helper: the key the client sends
  is the key the server receives.
- The test server answers a minimal chat completion
  JSON. The test token is a fixed fake string.

## Verification

- `gofumpt -l` clean on the touched files.
- `go test ./llm/...` green.
- A search for `OPENAI_TOKEN` finds only the read
  site, the compose comment, the spec, and the tests.
  A search for the test token value in logs finds no
  match.
- CI rollup fully checked: go-test and flutter-test
  `pass`, never `skipping` on a touched path. Merge
  state checked. The two known pre-existing reds
  (`TestHealthSyncErrorAndLimitCoverage`, super-linter
  TRIVY on untouched dependencies) are out of scope
  for this cycle.
- Davide ratifies the spec. Ratification is the open
  task of this cycle.

## Tree

```text
specs/
└── 009-openai-token/
    ├── spec.md   # Draft, awaiting ratification
    ├── plan.md   # this plan
    └── tasks.md  # tasks of this cycle
backend/
└── llm/
    ├── openai.go      # openAIAPIKey helper, init uses it
    └── openai_test.go # helper cases, wire header check
docker-compose.yml     # commented OPENAI_TOKEN line
```
