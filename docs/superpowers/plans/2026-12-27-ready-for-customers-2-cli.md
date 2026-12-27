# `cadre pr link` names the code host that failed: implementation plan

> **Tracked in Cadre as `ready-for-customers/2`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: ready-for-customers/2`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task by task.

**Goal:** when `cadre pr link` fails, it names the server in the address the person typed, not GitHub, and never repeats a password.

**Spec:** `docs/superpowers/specs/ready-for-customers-2.md`. This plan is its first step, cadre_cli. The second, cadre_marketplace, is planned once this one is released.

**Architecture:** `internal/api` tells the refusals apart by the code in the answer; `internal/cli/pr.go` words them, with the host and the address it takes from what the person typed.

**Skills:** `superpowers:test-driven-development`, `golang-backend-skills:go-idiomatic`, `golang-backend-skills:go-testing`, `golang-backend-skills:go-security`, `engineering-review:engineering-principles`, `engineering-review:break-check`; Tasks 2 and 3 also `design:ux-copy`; Task 5 `cadre:pr-description`.

## Constraints

- Go 1.27.3. Before each commit: `gofmt -l .` empty, `go vet ./...`, `go test ./...` (about 4 minutes; `-run TestPrLink` while working).
- The server's codes don't change: `github_not_connected` and `github_unreachable` are sent whatever the host.
- Text typed or received goes through `printable` before it reaches a terminal.
- `<server>` in a text is `s.baseURL`, as in every other refusal.

## Checked against the code on 27 December

The review plan's block C1 holds, but for one thing. It takes the host with `hostOf`, which gives back the **whole address** when Go can't parse it. The server reads more than Go does: it accepts anything after the number, so `https://github.com/acme/shop/pull/4?q=100%#50%` links there and fails to parse here, and the text would read "from https://github.com/acme/shop/pull/4?q=100%#50%". So one new helper cuts the text instead, and gives both the host and the address to show.

Today's server answers 422 to an address with a user name or a password, never a 404, 502 or 503. The spec still asks that none is repeated, so the helper guards the command whatever a server answers.

## Review focus

- An address Go can't parse, or one that ends with a new line, which the server reads: the host is still named. Task 2.
- An `@` after the host, as in `/pull/4#note@ada`: it is not a password, and the host stays right. Task 2.
- An `@` inside the password: everything up to the last one before the path goes. Task 2.
- An address with no `https://`, with a password. Task 2.
- A proxy's HTML 502 or 503, or its own JSON: an unexpected status, never "isn't connected". Tasks 1 and 2.

## Files

| File | Change |
|---|---|
| `internal/api/client.go` | `linkRefusal`, the two renamed errors, the comments that name GitHub |
| `internal/cli/pr.go` | the four texts, `typedAddress` |
| `internal/cli/help_commands.go` | `pr link`'s page |
| tests | `client_test.go`, `commands_test.go`, `help_test.go`, `pr_internal_test.go` (new) |

Three code files.

## Task 1: the refusal is read from the answer's code

**Interfaces, produced:**

```go
ErrCodeHostNotConnected = errors.New("code host is not connected")
ErrCodeHostUnreachable  = errors.New("code host is unreachable")

func linkRefusal(status int, body []byte) error // used for 404, 502 and 503
```

`linkRefusal` maps `milestone_not_found`, `pull_request_not_found`, `github_not_connected` and `github_unreachable` to their errors, and anything else to `&StatusError{Status: status}`. Its comment says why the two codes say GitHub: installed commands read them.

- [ ] Tests first: `TestLinkPullRequestStatuses` uses the renamed errors and gains four rows, each a `*StatusError` with its own status: 502 and 503 with `<html>Bad Gateway</html>`, 502 and 503 with `{"error":"upstream_down"}`. Run `go test ./internal/api -run TestLinkPullRequestStatuses`: it doesn't build. With the errors renamed alone, the four rows fail.
- [ ] Test first: `TestPrLinkErrors` gains a 502 and a 503 of `<html></html>`, which print `Could not complete the request to <server>: the server answered with an unexpected status 502` (and 503). Red: they read as GitHub's failure today.
- [ ] `linkRefusal` in place of `linkNotFound`; rename the errors, in `pr.go` too. The comments of `ErrPullRequestNotFound`, the two errors and `LinkPullRequest` say "the code host". `RateLimitedError`'s stays: it names Cadre's limits, and a host's limit answers a 429 only once `fast-on-1-gb/9` is built.
- [ ] Green; break check on the lines; checks; commit: `fix: pr link reads why the server refused from its answer, not its status`.

## Task 2: the four texts

**Interfaces, produced, in `pr.go`:**

```go
// typedAddress is a pull request's address as typed, without its user name and password, and the host it names,
// port included, both printable. It removes what comes before the host's @, and nothing after the host.
func typedAddress(address string) (shown, host string)
```

It runs `printable` on the address once, then cuts the text with one regular expression, `^((?:[^/@]*:)?/+)?(?:[^/?#]*@)?([^/?#]*)(.*)$`, and doesn't parse the address: `url.Parse` refuses addresses the server reads. With new lines gone, the expression matches every text, so there is no other case. A `/`, `?` or `#` left as is in a password ends the host, as in any URL: the server refuses such an address with a 422, which repeats nothing.

The texts, exactly:

| Error | Text |
|---|---|
| `ErrPullRequestNotFound` | `Cadre found no pull request at <shown>.` |
| `ErrCodeHostNotConnected` | `<server> isn't connected to <host> yet. An org owner sets it up on its Setup page.` |
| `ErrCodeHostUnreachable` | `Cadre couldn't read this pull request from <host>. Try again in a minute. If it keeps failing, check the connection on Cadre's Setup page.` |
| `*RateLimitedError` | `Cadre can't read more pull requests for now. Try again in 40s.`, or `Try again later.` with no `Retry-After` |

- [ ] Tests first:
  - `TestTypedAddress`, new `pr_internal_test.go`, `address → shown, host`:

    | address | shown | host |
    |---|---|---|
    | `https://git.acme.com:8443/a/b/pulls/7` | the same | `git.acme.com:8443` |
    | `https://ada:secret@git.acme.com/a/b/pulls/7` | `https://git.acme.com/a/b/pulls/7` | `git.acme.com` |
    | `https://ada@git.acme.com/a/b/pulls/7` | `https://git.acme.com/a/b/pulls/7` | `git.acme.com` |
    | `https://ada:sec@ret@git.acme.com/a/b/pulls/7` | `https://git.acme.com/a/b/pulls/7` | `git.acme.com` |
    | `https://ada:sec%ret@git.acme.com/a/b/pulls/7?q=100%` | `https://git.acme.com/a/b/pulls/7?q=100%` | `git.acme.com` |
    | `ada:secret@git.acme.com/a/b/pulls/7` | `git.acme.com/a/b/pulls/7` | `git.acme.com` |
    | `https://github.com/a/b/pull/4#note@ada` | the same | `github.com` |
    | `https://git.acme.com/a/b/pulls/7` and a new line | without the new line | `git.acme.com` |
    | `https://ada:secret@\x1b[31mgit.acme.com/a` | `https://[31mgit.acme.com/a` | `[31mgit.acme.com` |

  - `TestPrLinkErrors`: the 404, 503 and 502 with Cadre's codes, each whole text, for `https://github.com/colette-club/colette-api/pull/418`, `https://gitlab.com/acme/shop/-/merge_requests/7` and `https://git.acme.com:8443/acme/shop/pulls/7`. The rows for a missing milestone, 422 and 401 stay.
  - `TestPrLinkNeverRepeatsAPassword`: `https://ada:secret@git.acme.com/acme/shop/pulls/7`, each of the 404, 503 and 502; stderr is the whole text, without `ada` or `secret`. The 429 names no address, and `TestPrLinkSyncLimit` holds its whole text.
  - `TestPrLinkSyncLimit`: the two new texts.
- [ ] Run `go test ./internal/cli -run 'TestPrLink|TestTypedAddress'`: the new rows fail.
- [ ] `typedAddress` and the four texts.
- [ ] Green; break check; checks; commit: `fix: pr link names the code host that failed, and never repeats a password`.

## Task 3: the help of `pr link`

The page's text becomes:

```text
<pr-url> is the pull request's address on GitHub, GitLab or Forgejo.
<project>/<n> is a project's slug and a milestone number, such as
wish-reminders/2. The Cadre: <project>/<n> <app> line in a pull request's
description does the same as --app. That line wins at the pull request's next
sync, so an app set by hand changes with it.
```

One more example, after the GitHub ones that link: `cadre pr link https://gitlab.com/acme/shop/-/merge_requests/37 live-scores/2`.

- [ ] Test first: `TestPrLinkHelpNamesEveryHost`: `cadre help pr link` holds the `<pr-url>` sentence, the GitLab example and, its lines joined, `That line wins at the pull request's next sync, so an app set by hand changes with it.` Red.
- [ ] The page. `TestHelpFitsAnEightyColumnTerminal` stays green. The README's `pr link` row names no host and stays.
- [ ] Checks; commit: `docs: pr link's help names every code host`.

## Task 4: final review

- [ ] The review companion on the whole branch, with every skill above, its test runner and its security layer. Fix every finding, minors included; later rounds read only what changed.
- [ ] Break check "Before the PR": `--stale --replay`, `--uncovered <base>`, a break for each branch listed.

**Rulings and reviewed commits:**

- cadre_cli has no page under `docs/` but specs and plans, so there is no docs task.
- A Fable reviewer read the plan before Task 1: 8 findings, all taken.
- `TestPrLinkErrors`' three hosts and `TestPrLinkNeverRepeatsAPassword` are one table, `TestPrLinkErrorsNameTheCodeHost`: each row compares the whole of stderr, so a user name or password that shows fails it.
- The final review read `bc8fa05..b168876`: a fresh Fable reviewer (4 minor), a security reader (no finding, partial: it read the files, not the diff) and the repository's checks (pass). Three were fixed: a password behind a leading space, `//` or `https:/`; a comment that said twice the same thing; this list. One stands: `typedAddress` relies on `printable` dropping new lines, and its new-line row fails if that changes.
- A second round read `b168876..489e9d2`, and the whole diff for security: one low finding, a password behind any other character before the scheme, fixed with a shorter expression. A third read `489e9d2..18d11c6`: right for every such character but `/` and `@`, which the server refuses with a 422. Its two notes stand: a query is shown as typed, as the spec's table has it, and the server receives the address as typed, which production doesn't log.

## Task 5: the pull request

- [ ] Fetch, rebase on `origin/main` if it moved, checks again.
- [ ] Load `cadre:pr-description`; push; open it into `main` with `Cadre: ready-for-customers/2` and the break-check table. Nothing under Before deploying.
- [ ] The merge and the release (`v0.34.1`) are the person's word. Then the cadre_marketplace step starts.
