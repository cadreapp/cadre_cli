# `cadre repo token` and the webhook platform: implementation plan

> **Tracked in Cadre as `report-deploys/1`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: report-deploys/1`.

**Goal:** `cadre repo set <repo> --platform webhook` connects an app hosted anywhere, and `cadre repo token <repo>` gives its token and the call to add to its deploy.

**Spec:** `docs/superpowers/specs/report-deploys-1.md`, its "Connecting an app", "The call" and "The token" parts. The endpoint is merged in cadreapp/cadre#467, not deployed yet: it goes out before this CLI is released.

**Architecture:** one method in `internal/api` for `POST /api/repositories/:name/apps/:app/deploy-token`; the command in a file of its own, `internal/cli/repo_token.go`; `repo set`, `repo show` and `cadre deploy` learn the webhook platform where they already tell platforms apart.

**Skills:** `golang-backend-skills:go-idiomatic`, `go-testing`, `go-security`; `superpowers:test-driven-development`; `engineering-review:engineering-principles`; `engineering-review:break-check`. For the last task, `cadre:pr-description`.

## Constraints

- Go 1.27.3. Checks before each commit: `gofmt -l .` empty, `go vet ./...`, `go test ./...`.
- Outside text goes through `printable` or `oneLine` before it reaches a terminal.
- The token appears in one place: stdout of the `repo token` that made it. No error, no stderr line and no `repo set` output holds one.
- Dates read `Jan 2, 15:04` in UTC, and say UTC.
- Exit codes: 0 done; 1 the call failed or the person kept the token; 2 a wrong call, which never reaches the server.
- `repo token` has no flag that skips the question: replacing a token stops a team's deploys from reporting, so a person says yes at a terminal. When stdin isn't one, as under Claude Code or with `echo y |`, nothing is asked and the token is kept.

## Review focus

- The person sends stdout to a file or a pipe: the question must still show, so it goes to stderr, with or without `--json`.
- The app has a token and never reported: `last_reported_at` is null.
- A 201 with no token or no URL: an error, never an empty token printed as a success.
- A server older than the endpoint: its 404 names no error, and must not read as a missing repo or app.
- The app's name is left out and isn't the repo's: the refusal says to pass `--name`.

## Files

| File | Change |
|---|---|
| `internal/api/client.go` | `DeployToken`, `TokenExistsError`, `MakeDeployToken` |
| `internal/cli/repo_token.go` | new: the command, its question and its text |
| `internal/cli/repo.go` | `repo token` dispatch; `repo set --platform webhook` with `--name`, `--status-url`, `--no-status-url`; `repo show` of a webhook app |
| `internal/cli/deploy.go` | `cadre deploy` refuses a webhook app; `answeredYes` takes where to end the question's line |
| `internal/cli/help_commands.go` | `repo token`'s page; `repo set`'s, `repo show`'s and `deploy`'s; the `repo` group's summary |
| `README.md` | `repo token`'s row; `repo set`'s, `repo show`'s, `cadre deploy`'s |
| tests | `client_test.go`, `repo_token_test.go`, `repo_webhook_test.go`, `deploy_test.go`, `help_test.go` |

Five code files.

## Task 1: the API call

```go
// DeployToken is the token an app reports its deploys with, given once, and the address it reports them to.
type DeployToken struct {
	Token string `json:"token"`
	URL   string `json:"url"`
	Raw   []byte `json:"-"`
}

// TokenExistsError is the server's 409 for making a token for an app that has one, which keeps working.
type TokenExistsError struct {
	MadeAt         time.Time
	LastReportedAt *time.Time // nil when the app never reported
}

func (c *Client) MakeDeployToken(ctx context.Context, repo, app string, replace bool) (DeployToken, error)
```

- [ ] Tests first, in `client_test.go`, each seen failing:
  - it posts `{"replace":false}` to `/api/repositories/shop%2Fx/apps/a%2Fb/deploy-token`, and `true` with replace; a 201 decodes both fields and keeps `Raw`;
  - statuses: 401 `ErrUnauthorized`; 404 `repository_not_found` and `target_not_found` their errors; a 404 with neither, and 500, a `*StatusError`; 409 `token_exists` a `*TokenExistsError` with both dates, and with a null `last_reported_at`; another 409 a `*StatusError`; 422 a `*ValidationError`;
  - a 201 with no `token`, or no `url`, is an error that doesn't hold the token; so is a 201 that isn't JSON;
  - the call is in `TestEveryCallMapsTooManyRequests`.
- [ ] `MakeDeployToken`, with `repositoryStatusError` for every status but 201 and 409.
- [ ] Break check, checks, commit: `feat: the client makes a deploy token`.

## Task 2: `cadre repo token <repo> [--name <app>]`

`runRepoToken(env, asJSON, org, args)` takes `--name` (`takeFlag`) and one argument. Left out, the name is the repo's, as `repo set` names a webhook app. The first call never replaces; on a `*TokenExistsError` it asks, and a yes calls again with `replace`.

The question, on stderr:

```text
shop's app api already has a token, made Dec 26, 09:30 UTC. Its deploy last reported Dec 27, 14:02 UTC.
Replace it? The old one stops working at once. [y/N]
```

With a null `last_reported_at`, the second sentence is `Its deploy never reported.` Anything but `y` or `yes` prints `Kept the token.` on stderr and exits 1. When stdin isn't a terminal, the question's line is `Kept it. To replace it, run cadre repo token shop --name api in your own terminal.`, exit 1.

The answer, on stdout:

```text
The token of shop's app api, shown only this once:

  cadredeploy_…

1. Save it where api's deploy runs, as the secret CADRE_DEPLOY_TOKEN.
2. Make this call once a production deploy has succeeded, from the commit it deployed:

curl --fail-with-body --retry 3 --max-time 30 \
  'https://acme.usecadre.app/api/repositories/shop/apps/api/deploys' \
  -H "Authorization: Bearer $CADRE_DEPLOY_TOKEN" \
  -d commit="$(git rev-parse HEAD)"

It needs curl 7.76 or later. Run shop's deploys one at a time: the last report wins, so two that overlap can read as a rollback.
```

The address comes from the server and lands in a shell command, so it is single-quoted. One that `quotable` refuses, which could end the quotes in sh or fish, is left out as `<address>` and given on a line of its own after the call.

Refusals on stderr, exit 1: `No repo shop on <server>.`; `shop has no app api. Run cadre repo show shop.`, and with no `--name`, `shop has no app shop. Run cadre repo show shop, then pass --name <app>.`; a 422 as `app: <message>`, followed, with no `--name`, by `Pass --name <app> to name another app.`, since the repo's name can find its Fly app.

Two failures get a line of their own after the usual one:

- the replacing call got no answer, or a 5xx: `The old token may have stopped working. Run cadre repo token shop --name api again.`;
- a 404 that names no error, from a server older than the endpoint or rolled back: `<server> can't make deploy tokens yet.`, in place of the usual one.

- [ ] Tests first, in `repo_token_test.go`, each with the whole stdout and stderr: a token made, with `--name` and without; the call pasted into `sh`, with a stub `curl` and a stub `git` first on `PATH`, gives `curl` the URL, the header and the commit as three intact arguments, for a plain URL and one holding `$(…)`; one holding a `'` or a `\` stays out of the call; each refusal; the question with both second sentences; at a terminal, `y`, `yes`, `Y` replace, with two requests, `replace` false then true; `n`, an empty line and `y` with no newline keep it, with one request; a piped `y` and no stdin keep it without asking; `--json` prints the body as received, with the question on stderr; a replace that fails after the yes, by a 500, no answer and a 422, only the first two saying the old token may be dead; a 422 with and without `--name`; a 401; an older server's 404; an escape sequence in the token or the URL never reaches the terminal; usage errors (no repo, an extra argument, `--name` without a value or given twice), none reaching the server. In `help_test.go`: `repo token` in `everyCommand`, `everyGroup` and the usage cases; its page says the token is shown once, that replacing stops the old one, and that deploys run one at a time.
- [ ] `runRepoToken` and its help page.
- [ ] `answeredYes(out io.Writer)`: `deploy` passes `s.progress()`, `repo token` stderr.
- [ ] Break check, checks, commit: `feat: cadre repo token`.

## Task 3: `repo set --platform webhook`, `repo show`, `cadre deploy`

`takeRepoSetFlags` accepts `--name`, `--status-url` and `--no-status-url` with `--platform webhook`, whatever its case, and still refuses them with any other `--platform`.

`repo set`, not tracked yet:

```text
Connected shop's app api: its own deploy tells Cadre which commit it runs.
Status URL: https://api.example.com/up
Its PRs read Deployed from its first report. For its token and the call to add to its deploy, run cadre repo token shop --name api in your own terminal.
```

Already tracked, the last line is `This changes no token. For a new one, run cadre repo token shop --name api in your own terminal.`

`repo show`, before the first report: `Webhook  api, no deploy reported yet`. After it, today's line is right: `Webhook  api, last deploy Dec 27 (3c9e1f2)`.

`cadre deploy` on a repo with only webhook apps, or with `--app` naming one: `shop's own deploy releases it, then tells Cadre.`, one more entry of `releasedOutside`.

- [ ] Tests first, in `repo_webhook_test.go` and `deploy_test.go`: the request `repo set` sends, with and without a name and each status flag; `--platform Webhook`; both outputs, with and without a status URL; `--json`; `--platform releases --name x` and `--platform render --status-url …` still usage errors; `repo show` before and after the first report, with two webhook apps and with a status URL; `deploy` on a webhook repo, with `--app`, tracked and not, and beside a Fly app, which still deploys. In `help_test.go`: `repo set`'s page says `--platform webhook` takes `--name` and a status URL; `repo show`'s, what an app that never reported shows; `deploy`'s, that a webhook app deploys nothing.
- [ ] Break check, checks, commit: `feat: repo set connects an app that reports its own deploys`.

## Task 4: README

- [ ] Tests first, in `help_test.go`, beside those that hold the README to the help: the four rows say what Tasks 2 and 3 made the pages say.
- [ ] README rows of `repo token`, `repo set`, `repo show` and `cadre deploy`.
- [ ] Checks, commit: `docs: the README covers the webhook platform and deploy tokens`.

## Task 5: final review

- [ ] The review companion on the whole branch, with every skill above, its test runner and its security layer. Fix every finding, minors included; later rounds read only what changed.
- [ ] Break check "Before the PR".

**Rulings and reviewed commits:**

- The token is asked for over https only, as the account commands do: the security reader's finding, which replaced an earlier ruling that no check was needed.
- README rows landed with their commands, in Tasks 2 and 3, and the README's line limit went from 72 to 73: one row per command.
- `if !ok` in `runRepoToken` has no test that can fail: `takeFlag` also drops the arguments, so their count gives the same usage error. Every other command has it.
- After a rename, the text names the app as typed; the address holds its current name, and both work.
- The final review read up to `8e64d32` (a security reader, the repository's checks and a fresh reviewer: 10 findings, all minor or low, 9 fixed), then `8e64d32..ada80f9` (3 minor, all fixed).
- The plan was reviewed by a Fable reviewer before Task 1. Every finding was taken: a yes counts at a terminal only, help tests land with their pages, the two failure lines, the `git` stub, the `--name` hint on a 422, and `This changes no token`.
- `cadre_cli` has no Skills table and no docs pages, so there is no docs task.

## Task 6: the pull request

- [ ] Load `cadre:pr-description`; title `Report deploys (1/2): cadre repo token, and apps that report their own deploys`; push; open it into `main`, with `Cadre: report-deploys/1`, the break-check table, and under Before deploying: cadre with #467 is live. The merge and the release are the person's.
