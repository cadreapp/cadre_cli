# CADRE_API_KEY in the CLI Implementation Plan

> **Tracked in Cadre as `api-keys-from-the-web-app/1`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: api-keys-from-the-web-app/1`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A command run with `CADRE_API_KEY` set talks to `https://{slug}.usecadre.app` with that key (or with none, for `proxy-injected`), reading and writing no stored login.

**Architecture:** `runCommand` (`internal/cli/session.go`) checks the environment first: with a key it builds the session from `--org`/`CADRE_ORG` and the built-in default server's base domain, never calling `loadConfig` or `resolve`. The session records where its key came from, so `failAPI` and `whoami` can say so. `login`, `logout`, `orgs` don't go through `runCommand` and never read the key; `login` only adds a note.

**Tech Stack:** Go 1.x standard library; tests in `internal/cli` (package `cli_test`) with `httptest` and the existing `newHarness`/`hostClient` helpers in `commands_test.go`.

**Spec:** `docs/superpowers/specs/api-keys-from-the-web-app-1.md`, section "The CLI" only (cadre_cli's part).

## Global Constraints

- `CADRE_API_KEY` is trimmed (`strings.TrimSpace`); empty after trimming means unset, and the CLI behaves exactly as today.
- Organization: `--org`, else `CADRE_ORG`, checked with `shapedSlug` (reuse `namedOrganization`, so a bad one prints today's `--org must be…` / `CADRE_ORG must be…` line, exit 2).
- Neither: `CADRE_API_KEY needs CADRE_ORG or --org to say which organization.` (exit 2, a usage error like `badOrg`).
- Address: `https://{slug}.{base}`, `{base}` = `baseOf(defaultServer)` = `usecadre.app`. No env var, config or flag changes it.
- `CADRE_API_KEY=proxy-injected` (after trimming, exact) → the client's `APIKey` is `""`.
- 401 under the key: `CADRE_API_KEY is not a valid key for {slug}. Make a new one on https://{host}/keys.`; under `proxy-injected` the same line ends ` Check the network secret for {host}.` (`{host}` = `{slug}.usecadre.app`). Nothing of the 401 body is printed.
- `whoami` text: `Signed in to {name} ({host}) as {email} (CADRE_API_KEY).` when the key came from the environment; JSON unchanged.
- `login` with the variable set: signs in as today, then prints `CADRE_API_KEY is set, so other commands use it, not this login.` (to `s.progress()`, so stderr under `--json`).
- The key is never printed. No redirects followed (the API client's existing `CheckRedirect`).
- Commit messages in English, `feat:`/`docs:`/`test:` prefixes, ending with the session's attribution line.
- Checks before every commit: `test -z "$(gofmt -l .)" && go vet ./... && go test ./...`.

## Review Focus

1. A broken or unreadable `~/.config/cadre/config.json` (or a legacy single login) must not stop a command under `CADRE_API_KEY`: the config is never opened. Test: invalid JSON in the config file, `whoami` succeeds and the file is byte-identical after (Task 1).
2. A stored login for the same slug with another key/URL must not be used or touched: the request goes to `https://colette.usecadre.app` with the env key (Task 1).
3. `CADRE_URL`, `CADRE_CONFIG_DIR` or a stored `server` pointing at a dev server must not move the address (Task 1, same test: stored `Server` is the test server, request still names `colette.usecadre.app`).
4. A server's 302 under the key is not followed, so the key reaches no other host (Task 1).
5. A 401 whose body names an organization or echoes the key shows neither (Task 2).

## File structure

- Modify `internal/cli/session.go`: `envKey` lookup, `keySource` on `session`, the env branch in `runCommand`, the 401 line in `failAPI`.
- Modify `internal/cli/pick.go`: the "needs CADRE_ORG" refusal next to `badOrg`.
- Modify `internal/cli/whoami.go`: the `(CADRE_API_KEY)` marker.
- Modify `internal/cli/login.go`: the note after a successful login.
- Modify `internal/cli/help_commands.go` / `internal/cli/help.go`: an `Environment:` part of the overview with `CADRE_ORG` and `CADRE_API_KEY`; `whoami`'s about.
- Modify `README.md` Configuration: one sentence on `CADRE_API_KEY` (README stays ≤ 72 lines).
- Create `internal/cli/api_key_test.go`: every test below.

Code files: 6 (no split needed).

---

### Task 1: The `CADRE_API_KEY` session

**Skills:** `superpowers:test-driven-development`, `engineering-review:engineering-principles`, `engineering-review:break-check`

**Files:**
- Modify: `internal/cli/session.go` (`session`, `runCommand`, new `envKeySession`)
- Modify: `internal/cli/pick.go` (new `msgAPIKeyNeedsOrg`, refusal of kind `pickUsage`)
- Test: `internal/cli/api_key_test.go`

**Interfaces:**
- Produces: `type keySource int` with `keyStored keySource = iota`, `keyEnv`, `keyProxied`; field `session.key keySource`; `func envAPIKey(env Env) (key string, set bool)` (trimmed); `func envKeySession(env Env, asJSON bool, org string) (*session, error)` returning a `*pickError` for the org refusals; `var apiKeyBase = baseOf(defaultServer)` (= `usecadre.app`).
- `runCommand`: after the argument count check, `if _, ok := envAPIKey(env); ok { s, err := envKeySession(...); if err != nil { return failPick(env, err) }; return cmd(ctx, s, args) }`. The session's `login` is `config.Login{Organization: slug, URL: address, APIKey: keyOrEmpty}`, `cfgPath` `""`. No `announce`.

- [ ] **Step 1: Write the failing tests** in `api_key_test.go`, each using `newHarness(t, srv, cfg, env)` with `h.deps.HTTP = hostClient(srv)` and a fake `/api/me` that records each request's `r.Host` and `Authorization` header (reuse `newFakeCadre`/`pickHarness` from `pick_test.go`):
  - `TestAPIKeyTalksToTheOrganizationsAddress`: env `CADRE_API_KEY=" cadre_env \n"`, `CADRE_ORG=colette`, `CADRE_URL=<srv.URL>`, config `colette()` (stored key `cadre_abc`, URL = srv). `whoami` → exit 0; the only requested URL is `https://colette.usecadre.app/api/me`; header `Bearer cadre_env`; config file bytes unchanged.
  - `TestAPIKeyOrgFlagWinsOverCadreOrg`: `CADRE_ORG=other`, `--org colette` → host `colette.usecadre.app`.
  - `TestAPIKeyNeedsAnOrganization`: config `colette()` (no fallback to the only login), no `--org`, no `CADRE_ORG` → exit 2, stderr exactly `CADRE_API_KEY needs CADRE_ORG or --org to say which organization.\n`, no request.
  - `TestAPIKeyRefusesABadOrganization`: `CADRE_ORG=Bad--Org` → exit 2, stderr `CADRE_ORG must be an organization's address name, such as colette.\n`.
  - `TestAPIKeyNeverOpensTheConfig`: config file holds `{not json`; a legacy single login on another host variant too (subtest), assert exactly one request, `Bearer cadre_env` → `whoami` exit 0, file bytes unchanged, no request but `/api/me` on `colette.usecadre.app`.
  - `TestBlankAPIKeyIsUnset`: `CADRE_API_KEY="  "` with `colette()` → request goes to srv's own host with `Bearer cadre_abc` (today's behaviour).
  - `TestProxyInjectedSendsNoAuthorization`: `CADRE_API_KEY=proxy-injected` → request has no `Authorization` header.
  - `TestAPIKeyFollowsNoRedirect`: `/api/me` answers 302 to `https://elsewhere.test/api/me` → exactly one request, to `colette.usecadre.app`.
  - Helper `assertKeyNotPrinted(t, h)`: stdout+stderr never contain `cadre_env`; every test in this file calls it (Tasks 1–3).
  - `TestAPIKeyRefusesABadOrgFlag`: `--org Bad` → `--org must be…` line, exit 2.
- [ ] **Step 2: Run** `go test ./internal/cli -run 'APIKey|ProxyInjected' -count=1` — expected FAIL (requests go to the stored login / config errors).
- [ ] **Step 3: Implement** `keySource`, `envAPIKey`, `envKeySession` and the `runCommand` branch in `session.go`; the refusal line in `pick.go` as a `*pickError{kind: pickUsage}`.
- [ ] **Step 4: Run** the same command — PASS; then `test -z "$(gofmt -l .)" && go vet ./... && go test ./...` — all green.
- [ ] **Step 5: Break check** as `engineering-review:break-check`'s "After a task's tests are green" says, base = the task's first parent commit; breaks file `.breaks/task-1.json`; every branch added caught.
- [ ] **Step 6: Commit** `feat: commands use CADRE_API_KEY with --org or CADRE_ORG, reading no stored login`.

### Task 2: A refused key, and `whoami` says where its key came from

**Skills:** `superpowers:test-driven-development`, `engineering-review:engineering-principles`, `engineering-review:break-check`

**Files:**
- Modify: `internal/cli/session.go` (`failAPI`'s `ErrUnauthorized` case → `s.refusedKey()`)
- Modify: `internal/cli/whoami.go` (`printSignedIn`)
- Test: `internal/cli/api_key_test.go`

**Interfaces:**
- Consumes: `session.key`, `keyEnv`, `keyProxied` (Task 1).
- Produces: `func (s *session) refusedKey() string` — `keyRefused(slug)` for `keyStored`, the Global Constraints lines otherwise, `{host}` = `hostOf(s.baseURL)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestRefusedAPIKey`: `/api/me` answers 401 with body `{"error":"unauthorized","organization":"acme","key":"cadre_env"}` → exit 1, stderr exactly `CADRE_API_KEY is not a valid key for colette. Make a new one on https://colette.usecadre.app/keys.\n`; neither `acme` nor `cadre_env` in output.
  - `TestRefusedProxyInjectedKey`: same under `proxy-injected` → `CADRE_API_KEY is not a valid key for colette. Make a new one on https://colette.usecadre.app/keys. Check the network secret for colette.usecadre.app.\n`.
  - `TestRefusedAPIKeyOnAnotherCommand`: `status` answering 401 prints the same line (proves it is `failAPI`, not `whoami`).
  - `TestWhoamiNamesTheAPIKey`: text `Signed in to Colette (colette.usecadre.app) as ada@colette.club (CADRE_API_KEY).\n`; with `--json`, stdout equals today's JSON (`{"email":…,"url":"https://colette.usecadre.app","organization":{…}}`) with no marker; under `proxy-injected` the text carries the marker too.
  - Existing tests using `msgKeyRefused` stay green (stored logins unchanged).
- [ ] **Step 2: Run** `go test ./internal/cli -run 'Refused|WhoamiNames' -count=1` — FAIL.
- [ ] **Step 3: Implement** `refusedKey` and the marker (`printSignedIn` adds ` (CADRE_API_KEY)` before the final period when `s.key != keyStored`).
- [ ] **Step 4: Run** — PASS; full checks green.
- [ ] **Step 5: Break check** (`.breaks/task-2.json`).
- [ ] **Step 6: Commit** `feat: a refused CADRE_API_KEY says how to make a new one; whoami names it`.

### Task 3: `login`'s note, `cadre help` and the README

**Skills:** `superpowers:test-driven-development`, `engineering-review:engineering-principles`, `engineering-review:break-check`

**Files:**
- Modify: `internal/cli/login.go` (`login`, after `saveLogin` succeeds, before/after `printSignedIn`: after, so the signed-in line stays first)
- Modify: `internal/cli/help.go` (`overviewPage`: an `Environment:` block after `Flags:`), `internal/cli/help_commands.go` (`var environmentVars []helpRow`; `whoami` about)
- Modify: `README.md` (Configuration paragraph)
- Test: `internal/cli/api_key_test.go`, `internal/cli/help_test.go` (`TestReadmeDocumentsLoginsPerOrganization` adds `CADRE_API_KEY`)

**Interfaces:**
- Consumes: `envAPIKey` (Task 1).
- `environmentVars`:
  - `{"CADRE_ORG", "The organization to use, when --org doesn't name one"}`
  - `{"CADRE_API_KEY", "A key from the Keys page, used with --org or CADRE_ORG"}`
  - `{"CADRE_CONFIG_DIR", "Where the config folder is, as GH_CONFIG_DIR for gh"}`

- [ ] **Step 1: Write the failing tests:**
  - `TestLoginWithAPIKeySetSaysSo`: the `signIn` fake (as existing login tests use it), env `CADRE_API_KEY=cadre_env` → login exits 0, the login is saved with the server's key (not `cadre_env`), no request carries `Bearer cadre_env`, stdout ends with `CADRE_API_KEY is set, so other commands use it, not this login.\n`; with `--json` the line is on stderr and stdout is the JSON alone.
  - `TestOrgsAndLogoutIgnoreAPIKey`: with `colette()` and `CADRE_API_KEY=cadre_env`, `orgs` lists colette; `logout --org colette` removes it; no request carries `Bearer cadre_env`. Plus: `orgs` on a legacy config (`legacyHarness`) migrates with the stored key (`Bearer cadre_old`), and a two-login checkout (pick_test pattern) asks `followers` with each stored key, never `cadre_env`.
  - `TestLoginWithBlankAPIKeySaysNothing`: `CADRE_API_KEY="  "` → no note.
  - `TestHelpDocumentsAPIKey`: `cadre help` stdout contains `Environment:`, `CADRE_ORG`, `CADRE_API_KEY`; `cadre help whoami` says `CADRE_API_KEY`.
  - README test adds `CADRE_API_KEY`.
- [ ] **Step 2: Run** `go test ./internal/cli -run 'LoginWithAPIKey|OrgsAndLogout|HelpDocumentsAPIKey|ReadmeDocuments' -count=1` — FAIL (orgs/logout test may already pass: it pins behaviour).
- [ ] **Step 3: Implement.** `whoami` about (hard-wrapped at 80 columns, as every about): with CADRE_API_KEY set, commands use that key at https://<org>.usecadre.app, named by --org or CADRE_ORG, read no stored login, and the text ends with (CADRE_API_KEY); `proxy-injected` sends no key, for a Claude cloud environment's network secret. README: one sentence after the `CADRE_CONFIG_DIR` sentence: `` `CADRE_API_KEY` (a key from the Keys page, for CI or a Claude cloud session) makes a command use that key at `https://<--org or CADRE_ORG>.usecadre.app` and no stored login; `proxy-injected` sends no key, for a cloud environment's network secret. ``
- [ ] **Step 4: Run** — PASS; full checks green; README ≤ 72 lines.
- [ ] **Step 5: Break check** (`.breaks/task-3.json`).
- [ ] **Step 6: Commit** `feat: login says when CADRE_API_KEY overrides it; help documents CADRE_API_KEY`.

### Task 4: Final review

**Skills:** `engineering-review:review-companion` (or a fresh `feature-dev:code-reviewer`-style subagent briefed with the spec and `engineering-review:engineering-principles`), `engineering-review:break-check`

- [ ] **Round 1:** a fresh reviewer reads `git diff main..HEAD` against the spec's "The CLI" section and the Global Constraints. Fix every finding, Minor included; record here the commit reviewed and each ruling.
- [ ] **Later rounds:** review only `git diff <last-reviewed-sha>..HEAD`, with earlier rulings listed as standing decisions, until a round is clean.
- [ ] **Break check before the PR:** `<runner> --stale --replay`, then `<runner> --uncovered <base>` (base = `git merge-base main HEAD`), break each listed branch. If this commits a test or a fix, review that delta and run the break check again; done when a break check after a clean round commits nothing.

### Task 5: Pull request

**Skills:** `cadre:pr-description`, `cadre:cadre`, `engineering-review:break-check`

- [ ] `<runner> --table <base>` for the Break checks part.
- [ ] Push `api-keys-from-the-web-app-1`; `gh pr create --base main` with a description per `cadre:pr-description`: the line `Cadre: api-keys-from-the-web-app/1`, and `## Before deploying` holding `- [ ] David's two cloud-session checks from the spec passed`, and the description says plainly that this item gates the merge too (the spec puts the checks before the merge). Never merge, never tag a release.
- [ ] Read CI (`gh pr checks`), report.

## Review log

**Round 1** (reviewed up to 9667089, whole branch): no Critical or Important. Minor, fixed: `--org` help row no longer says "login"; `environmentVars` comment; `session.key` renamed `keyFrom`; the test file reuses `readConfig`, `slices.Equal` and `helpFor`; the proxy test sends `" proxy-injected\n"` so trimming and the match are tested together. Ruled, no change: re-adding `code == 0` before `login`'s note, since `printSignedIn` fails only if marshalling a struct of strings fails, which can't happen, so the guard would be a branch no test can break (EP-G4).

**Round 2** (reviewed 9667089..2ab186d): clean of Critical and Important. Minor, fixed: `TestHelpDocumentsAPIKey` pins the `--org` row's new wording and asserts help makes no request. Break check before the PR: 4 proofs gone with the `keyFrom` rename, broken again and caught; `--stale` ends `0 stale`; the lines `--uncovered` still lists are declarations and copy, no branch.

**Round 3** (reviewed 2ab186d..8eb2205): clean. Its one Minor (help for `whoami` not covered by the request count) is ruled moot: the `*hits` check runs after both help pages. The break check after it: `0 stale`, nothing to commit.

**After the PR opened** (David asked, from a self-check against the EPs): `refusedKey` renamed `unauthorizedLine`, as it sat a letter-swap from `keyRefused` (EP-A1/A2); `envKeySession` reads the key itself and takes three parameters (EP-B4). The 3 proofs the edit moved were broken again and caught; `0 stale`.
