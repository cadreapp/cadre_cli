# `cadre deploy` compares origin's server: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task by task, in one session. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Tracked in Cadre as `ready-for-customers/36`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: ready-for-customers/36`.

**Goal:** `cadre deploy` in a clone from another server than the repo's asks a person at a terminal, and refuses everyone else.

**Spec:** [ready-for-customers-36.md](../specs/ready-for-customers-36.md), its pull request 2. Pull request 1, `url` in `GET /api/repositories/:name`, is cadreapp/cadre#514, live since 30 December.

**Architecture:** `internal/git` reads an address into a server and a path, and asks `ssh -G` what an alias stands for. `checkCheckout` becomes one call in `deploy`, before the Fly and Vercel paths part, since only a session can ask. It checks the path, then the server. An answer without `url` keeps today's rule.

**Tech stack:** Go 1.27, the standard library.

**Size:** 6 code files, one pull request.

## Global constraints

- Before each commit: `gofmt -l .` empty, `go vet ./...`, every test green. `internal/cli`'s tests run one after another: build its test binary once with `go test -c`, run its tests in three processes, each test in exactly one, beside `go test` for the other packages, and check that the three counts add up to `-test.list`'s.
- The refusal keeps its words: `This folder isn't a checkout of <full name>. Run cadre deploy in one.`
- The question, on stderr, `--json` included, is the spec's, word for word:

  ```text
  This checkout's origin is on evil.example, and Cadre has acme/web/shop-api on gitlab.acme.com.
  Deploy it anyway? [y/N]
  ```

  For a local folder, its first line starts `This checkout's origin is a folder on this computer, and Cadre has …`.
- With `--yes`, or without a terminal, the first line is followed by `Not deployed. To deploy it anyway, run it again in your own terminal, without --yes.` A no prints `Not deployed.` Each exits 1.
- Everything shown goes through `oneLine`. Origin's path is never shown: it can hold a password typed in the wrong place.
- `cadre link` and the choice of an organization don't change: `RepositoryNames` keeps its rule and its tests.

## Checked on 30 December

- `ssh -G` answers a `hostname` line for any name, the name itself when no alias matches. It matches aliases by exact case: `GitLab-Work` finds `Host GitLab-Work`, `gitlab-work` doesn't. So it gets the host as typed.
- `ssh -G -- -oProxyCommand=…` runs nothing and fails: `hostname contains invalid characters`. The `--` is what keeps such a host from being read as an option.
- An alias of `ssh.github.com` answers `ssh.github.com`, so the two port 443 names are mapped after the lookup too.
- `git remote get-url` applies `url.<base>.insteadOf`, so the address compared is the one git fetches from.
- Production answers `url` for the organization's repos.

## Review focus

- A yes to this question, then the open items' own question: both read their answer from the same stdin, and the second still asks. Task 1.
- An origin with a password before its host, or in its path: neither is shown. Task 1.
- An alias typed with capitals. Task 1.
- A host starting with a dash reaches `ssh` as a host. Task 1.
- `url` is null, or ends in the bare name: null keeps today's rule, a bare name refuses, as today. Task 1.

## Files

| File | Change |
|---|---|
| `internal/api/client.go` | `Repository.URL`, `json:"url"`: empty when the server sends none, or null |
| `internal/git/remote.go` (new) | `Remote`, `ParseRemote`, `Remote.Server` |
| `internal/git/git.go` | `Checkout.OriginAddress`, which `Checkout.RepositoryNames` reads; `splitRemote` and `hostOf` serve both |
| `internal/cli/deploy_origin.go` (new) | `checkCheckout`, `notACheckout`, the question |
| `internal/cli/deploy.go`, `internal/cli/vercel_deploy.go` | `deploy` calls `checkCheckout` once; both lists of checks lose it |
| `internal/cli/help_commands.go`, `README.md` | the words |
| tests | `remote_test.go` (new), `deploy_origin_test.go` (new), `deploy_test.go`'s rig |

---

### Task 1: the comparison and the question

**Skills:** `superpowers:test-driven-development`, `golang-backend-skills:go-implement`, `golang-backend-skills:go-idiomatic`, `golang-backend-skills:go-testing`, `golang-backend-skills:go-integration-testing`, `golang-backend-skills:go-integrations`, `golang-backend-skills:go-security`, `design:ux-copy`, `engineering-review:engineering-principles`, `engineering-review:break-check`.

**Produces:**

```go
// Remote is the server and the path that a remote's address names.
type Remote struct {
	Host string // in lower case, without user, port or brackets, by its web name; empty for a local folder
	Path string // without .git or the slashes around it; may hold a mistyped password, so never shown
	// and, unexported, the host as typed in an ssh address
}

func ParseRemote(address string) Remote

// Server is Host, or for an ssh address the web name of the server ssh's configuration gives for the host as typed.
func (r Remote) Server(ctx context.Context) string

func (c Checkout) OriginAddress(ctx context.Context) (string, error)

func (s *session) checkCheckout(ctx context.Context, d *deployment, yes bool) error
```

- Web names: `ssh.github.com` is `github.com`, `altssh.gitlab.com` is `gitlab.com`. Mapped in `ParseRemote` and again on ssh's answer.
- An ssh address is the scp form, or a `ssh://`, `git+ssh://` or `ssh+git://` URL.
- `Server` runs `ssh -G -- <host as typed>` and reads the `hostname` line. No `ssh`, a failure or no such line: `Host`.
- `checkCheckout`, in order:
  1. With no `URL`, today's rule, unchanged: one of `RepositoryNames` is the full name.
  2. With a `URL` and an origin on a server, `Remote.Path` is the full name or the path of `URL`, whatever the case, else the refusal. A local folder keeps today's two last parts.
  3. `Remote.Host` is the `URL`'s host: done, and `ssh` isn't run. Else `Server` is: done. Else the question.

- [ ] **Step 1: Failing tests** in `internal/git/remote_test.go`.
  - `TestParseRemote`, host and path:

    | address | host | path |
    |---|---|---|
    | `git@gitlab.acme.com:acme/web/shop-api.git` | `gitlab.acme.com` | `acme/web/shop-api` |
    | `ssh://git@GitLab.Acme.com:2222/acme/web/shop-api.git` | `gitlab.acme.com` | `acme/web/shop-api` |
    | `https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git/` | `gitlab.acme.com` | `acme/web/shop-api` |
    | `git@[gitlab.acme.com:2222]:acme/web/shop-api.git` | `gitlab.acme.com` | `acme/web/shop-api` |
    | `https://[2001:db8::1]:8443/acme/shop-api` | `2001:db8::1` | `acme/shop-api` |
    | `ssh://git@ssh.github.com:443/acme/shop-api.git` | `github.com` | `acme/shop-api` |
    | `ssh://git@altssh.gitlab.com:443/acme/shop-api.git` | `gitlab.com` | `acme/shop-api` |
    | `https://code.acme.com/git/acme/shop-api` | `code.acme.com` | `git/acme/shop-api` |
    | `/tmp/acme/shop-api.git`, `file:///tmp/acme/shop-api.git` | empty | |

  - `TestServer`, a fake `ssh` first on `PATH` that writes its arguments to a file:

    | address | `ssh` | server | arguments |
    |---|---|---|---|
    | `git@GitLab-Work:acme/shop-api.git` | answers `hostname gitlab.acme.com` among other lines | `gitlab.acme.com` | `-G -- GitLab-Work` |
    | the same as `ssh://`, `git+ssh://` and `ssh+git://` URLs | the same | `gitlab.acme.com` | the same |
    | `git@gh443:acme/shop-api.git` | answers `hostname ssh.github.com` | `github.com` | |
    | `git@-oProxyCommand=x:acme/shop-api.git` | exits 255 | `-oproxycommand=x` | `-G -- -oProxyCommand=x` |
    | `git@gitlab-work:acme/shop-api.git` | exits 255; answers no `hostname` line; isn't on `PATH` | `gitlab-work` | |
    | `https://gitlab-work/acme/shop-api` | must not run | `gitlab-work` | none |

- [ ] **Step 2: Failing tests** in `internal/cli/deploy_origin_test.go`. The rig gains `url`, sent when set, and a fake `ssh` that answers `-G` with a given host name, or fails, and serves the bare repository otherwise. The repo is `acme/web/shop-api` at `https://gitlab.acme.com/acme/web/shop-api` unless the row says so.
  - `TestDeployFromTheReposServer`: code 0, fly ran, no question:

    | origin | |
    |---|---|
    | `git@gitlab.acme.com:acme/web/shop-api.git`, `ssh://git@gitlab.acme.com:2222/acme/web/shop-api.git`, `git@GitLab.Acme.com:Acme/Web/Shop-API.git` | |
    | `git@gitlab-work:acme/web/shop-api.git` | `ssh -G` answers `gitlab.acme.com` |
    | `git@code.acme.com:acme/shop-api.git`, `ssh://git@code.acme.com/git/acme/shop-api.git` | `acme/shop-api` at `https://code.acme.com/git/acme/shop-api` |
    | `ssh://git@ssh.github.com:443/acme/shop-api.git` | `acme/shop-api` at `https://github.com/acme/shop-api` |
    | `ssh://git@altssh.gitlab.com:443/acme/web/shop-api.git` | at `https://gitlab.com/acme/web/shop-api` |

  - `TestDeployFromTheReposServerOverHTTPS`: the clone is on a branch, so `Not on main. Run git switch main.` proves the check passed, with no call to the network: `https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git`, and `https://code.acme.com/git/acme/shop-api`.
  - `TestDeployRefusesAnotherPathOnAnyServer`: the refusal, no question, `ssh` not asked with `-G`, at a terminal that would say yes: `git@gitlab.acme.com:x/acme/web/shop-api.git`; `git@gitlab-work:x/acme/web/shop-api.git`; `https://evil.example/x/acme/web/shop-api`; `https://gitlab.acme.com/to/ken@acme/web/shop-api`, whose output holds no `ken`; `url` ending in the bare name `shop-api`.
  - `TestDeployFromAnotherServerAsks`, origin `git@evil.example:acme/web/shop-api.git`: `y` deploys; `n`, an empty line and a stdin that ends print the question, then `Not deployed.`, and nothing runs. Then a yes with an open item: both questions, and the item's no stops it.
  - `TestDeployFromAnotherServerIsRefusedWithNobodyToAsk`: no terminal, and `--yes` at one, with stdin holding `y`: the first line, then the `Not deployed. To deploy …` line, code 1, nothing ran, and with `--json` stdout is empty.
  - `TestTheQuestionNamesTheServer`: an alias that `ssh` says is `evil.example` shows `evil.example`; a missing alias shows the name typed; `https://ada:token@evil.example:8443/…` shows `evil.example`, and the output holds no `ada`, `token` or `8443`; a local folder shows the folder's line; a host holding an escape is shown without it.
  - `TestTheQuestionComesBeforeTheFetch`: origin gone, no terminal: the refusal, not `Could not fetch origin`.
  - `TestAnAnswerWithoutAnAddress`: `url` missing, then null: `git@evil.example:acme/web/shop-api.git` deploys, and `TestDeployFromACheckoutInASubgroup` stays as it is.
  - In `vercel_deploy_test.go`: a yes builds and promotes; without a terminal, nothing runs.
- [ ] **Step 3:** Run both packages' new tests. Expected: undefined names, then, with empty bodies, the rows above fail.
- [ ] **Step 4:** Implement. `deploy` calls `s.checkCheckout` after `pickTargets`, before either path.
- [ ] **Step 5:** Run the two files, `-run TestDeploy`, `-run TestVercel` and `./internal/git`. Expected: PASS.
- [ ] **Step 6:** By hand, with the built binary against no server: `go vet`, and `ssh -G` on this Mac's own configuration through `TestServer`'s first row with the real `ssh` and `-F` left out, to see the real output's shape. Nothing is deployed.
- [ ] **Step 7:** Break check on the task's lines. Commit `feat: cadre deploy asks before it deploys a clone from another server`.

### Task 2: the words

**Skills:** `design:ux-copy`.

- [ ] `cadre help deploy`, a paragraph after the first: "The checkout's origin has to be the repo. When it is on another server than the one Cadre has the repo on, cadre names both and asks, at a terminal only: --yes doesn't answer it, and an agent or a script is refused. An ssh alias counts as the server it stands for." The `--yes` flag: "Go on without asking about what is listed before the deploy", unchanged.
- [ ] The same in the README's row, in one sentence, after "from a checkout of the repo".
- [ ] The help's tests. Commit `docs: cadre deploy holds a checkout to the repo's server`.

cadre_cli has no page under `docs/` but specs and plans, so there is no docs task.

### Task 3: final review

**Skills:** `engineering-review:review-companion`, `security-audit:security-audit`, Task 1's.

- [ ] Fetch and rebase on `origin/main`; every check.
- [ ] The review companion on the whole branch, its passes by a reviewer who wrote none of it, its security reader beside it. Every finding fixed, minor ones included, then only `git diff <last-reviewed-sha>..HEAD`, until a round is clean. Each round writes here the commit it reviewed up to and its rulings.
- [ ] Break check, "Before the PR".

**Rulings:**

- A checkout whose origin is a local folder keeps today's rule for its path, the last two parts, so a repo in a subgroup is still refused there. The spec asks about a folder; it doesn't say its path is read another way.
- `GIT_SSH_COMMAND` and `core.sshCommand` can point ssh at another configuration, which `ssh -G` doesn't read. Such an alias is asked about: the safe side.
- `ssh -G` gets no user name, as the spec has it, so an alias under `Match user git` is asked about.

### Task 4: the pull request

**Skills:** `cadre:pr-description`.

- [ ] Push; open it into `main` with `Cadre: ready-for-customers/36` and `--table <base>`. Nothing under Before deploying: the server's step is live.
- [ ] The merge is the person's word, then the release: the next minor version's tag on the merge commit.
