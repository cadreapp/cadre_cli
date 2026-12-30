# `cadre deploy` compares origin's server: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task by task, in one session. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Tracked in Cadre as `ready-for-customers/36`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: ready-for-customers/36`.

**Goal:** `cadre deploy` in a clone from another server than the repo's asks a person at a terminal, and refuses everyone else.

**Spec:** [ready-for-customers-36.md](../specs/ready-for-customers-36.md), its pull request 2. Pull request 1, `url` in `GET /api/repositories/:name`, is cadreapp/cadre#514, live since 30 December.

**Architecture:** `internal/git` reads an address into a server and a path, as strictly as it takes to name the server git connects to, and asks `ssh -G` what an alias stands for. `checkCheckout` becomes one call in `deploy`, before the Fly and Vercel paths part, since only a session can ask. It checks the path, then the server. An answer without `url` keeps today's rule.

**Tech stack:** Go 1.27, the standard library.

**Size:** 7 code files, one pull request.

## Global constraints

- Before each commit: `gofmt -l .` empty, `go vet ./...`, every test green. `internal/cli`'s tests run one after another: build its test binary once with `go test -c`, run its tests in three processes, each test in exactly one, beside `go test` for the other packages, and check that the three counts add up to `-test.list`'s.
- The refusal keeps its words: `This folder isn't a checkout of <full name>. Run cadre deploy in one.`
- The question, on stderr, `--json` included, is the spec's, word for word:

  ```text
  This checkout's origin is on evil.example, and Cadre has acme/web/shop-api on gitlab.acme.com.
  Deploy it anyway? [y/N]
  ```

  For a local folder, its first line starts `This checkout's origin is a folder on this computer, and Cadre has …`.
- With `--yes`, or without a terminal, the first line is followed by `Not deployed. To deploy from this checkout anyway, run cadre deploy <repo> in your own terminal.`, the command with the `--app <name>` or `--all` it was given, and ending `, without --yes.` when it was passed. A no prints `Not deployed.` Each exits 1.
- Everything shown goes through `oneLine`. Origin's path is never shown: it can hold a password typed in the wrong place.
- `cadre link` and the choice of an organization don't change: `RepositoryNames` keeps its rule and its tests.

## Checked on 30 December

- **git and cadre can read one address as two servers.** Each of these reads as `gitlab.acme.com`, path `acme/web/shop-api`, with today's `splitRemote`, and git connects to another server (seen with a fake `ssh`, and a closed local port for http):

  | address | git connects to |
  |---|---|
  | `https://evil.example#@gitlab.acme.com/acme/web/shop-api.git`, and with `?` | `evil.example` |
  | `ssh://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git` | `evil.example` |
  | `[evil.example]x@gitlab.acme.com:acme/web/shop-api.git` | `evil.example` |
  | `x@[evil.example]y@gitlab.acme.com:acme/web/shop-api.git` | `evil.example` |
  | `ssh://[evil.example]x@gitlab.acme.com/acme/web/shop-api.git` | `evil.example` |

  So `ParseRemote` doesn't use `splitRemote` or `hostOf`, and an address it can't read for sure is refused, with no question.
- `https://ada%40acme.com:token@…` is an ordinary address: a `%` in the user of an http address is fine, and connects where it says.
- `ssh -G` answers a `hostname` line for any name, the name itself when no alias matches. It matches aliases by exact case: `GitLab-Work` finds `Host GitLab-Work`, `gitlab-work` doesn't. So it gets the host as typed. Its `host` line, just before, holds the name typed.
- `ssh -G -- -oProxyCommand=…` runs nothing and fails: `hostname contains invalid characters`. The `--` is what keeps such a host from being read as an option.
- An alias of `ssh.github.com` answers `ssh.github.com`, so the two port 443 names are mapped after the lookup too.
- `git remote get-url origin` is the address `git fetch origin` uses, with `insteadOf`, a `pushurl` or several addresses. With `remote.origin.vcs` set, git fetches through a program instead: refused.
- Production answers `url` for the organization's repos.

- While building: `git@[gitlab].acme.com:acme/x` connects to `gitlab`, and a first version read `gitlab.acme.com`. `ParseRemote` was then held to git on random addresses, with a fake `ssh`: whenever it reads one that git takes to ssh, git names the same host. The review's first round widened the pieces, which found four more kinds, all refused or read right now: `@[` in the path, a colon in an ssh user, a port past 65535, and `]:` after a slash. The last run, 13,189 addresses, found none.

## Review focus

- A yes to this question, then the open items' own question: both read their answer from the same stdin, and the second still asks. Task 1.
- An origin with a password before its host, or in its path: neither is shown. Task 1.
- An address git reads another way than cadre: never deployed, never shown as the right server. Task 1.
- An alias typed with capitals, or with a `_`. Task 1.
- A host starting with a dash reaches `ssh` as a host. Task 1.
- `url` is null, or ends in the bare name: null keeps today's rule, a bare name refuses, as today. Task 1.

## Files

| File | Change |
|---|---|
| `internal/api/client.go` | `Repository.URL`, `json:"url"`: empty when the server sends none, or null |
| `internal/git/remote.go` (new) | `Remote`, `ParseRemote`, `Checkout.Server` |
| `internal/git/git.go` | `Checkout.OriginAddress`, which `Checkout.RepositoryNames` reads; `RepositoryNames` stays as it is |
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
	// and, unexported, the user and host as git gives them to ssh
}

// ParseRemote reads address as git does. It is false for an address that git may take to another server than it seems.
func ParseRemote(address string) (Remote, bool)

// Server is Host, or for an ssh address the web name of the server ssh's configuration gives for the host as typed.
func (c Checkout) Server(ctx context.Context, remote Remote) string

func (c Checkout) OriginAddress(ctx context.Context) (string, error)

func (s *session) checkCheckout(ctx context.Context, d *deployment, flags deployFlags) error
```

- Web names: `ssh.github.com` is `github.com`, `altssh.gitlab.com` is `gitlab.com`. Mapped in `ParseRemote` and again on ssh's answer.
- What `ParseRemote` reads, and nothing else:
  - a URL whose scheme, in lower case, is `https`, `http`, `git`, `ssh`, `git+ssh` or `ssh+git`; the scp form, a colon before any slash; `file://` and any other text with no colon before a slash, which are local folders. `<helper>::…` and other schemes are unreadable;
  - no `?`, `#`, `\`, space or control character before the path of an address with a server;
  - no `[`, `]` or second `@` in the user, no `:` in an ssh user, no `[` in the path, plain or as `%5b`; no `%` before the path of an ssh or `git` address;
  - a host of ASCII letters, digits, `.`, `-` and `_`, or in brackets, alone or with a port as in `git@[host:2222]:path`, or an IPv6 address in brackets, without a zone; a port up to 65535.
- `Server`, a method of `Checkout`, runs the ssh that git uses with `-G -- <user@host>`, as git names them, and reads the line that starts with `hostname `. No `ssh`, a failure, no such line, or no answer in 5 seconds (`WaitDelay` 1 second, as `findVercel`): `Host`.
- `checkCheckout`, in order:
  1. With no `URL`, today's rule, unchanged: one of `RepositoryNames` is the full name. A `URL` that is there and can't be read, or names no server, refuses.
  2. An origin `ParseRemote` can't read: the refusal, with no question.
  3. With an origin on a server, `Remote.Path` is the full name or the path of `URL`, whatever the case, else the refusal. A local folder's path ends in the full name.
  4. `Remote.Host` is the `URL`'s host: done, and `ssh` isn't run. Else `Server` is: done. Else the question.

- [x] **Step 1: Failing tests** in `internal/git/remote_test.go`.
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
    | `git@gitlab_work:acme/shop-api.git` | `gitlab_work` | `acme/shop-api` |
    | `https://ada%40acme.com:token@gitlab.acme.com/acme/shop-api.git` | `gitlab.acme.com` | `acme/shop-api` |
    | `/tmp/acme/shop-api.git`, `file:///tmp/acme/shop-api.git` | empty | |

  - `TestParseRemoteRefusesWhatGitReadsAnotherWay`: every address of the table above, their `git+ssh://` forms, `ssh://git@gitlab.acme.com%2eevil.example/acme/x.git`, `ext::sh -c x`, `HTTPS://gitlab.acme.com/acme/x`, `svn://gitlab.acme.com/acme/x`, a host with a Cyrillic `а`, one with an escape, `https://gitlab.acme.com:80a/acme/x`.
  - `TestParseRemoteAgreesWithGit`: for every ssh address of both tests, the real `git ls-remote` with a fake `ssh` that logs its arguments and fails: git names the host `ParseRemote` gives, or `ParseRemote` is false. No network.

  - `TestServer`, a fake `ssh` first on `PATH` that writes its arguments to a file, and answers as the real one does, with `host <name typed>`, `hostkeyalias x` and `hostbasedauthentication no` around the `hostname` line:

    | address | `ssh` | server | arguments |
    |---|---|---|---|
    | `git@GitLab-Work:acme/shop-api.git` | answers `hostname gitlab.acme.com` | `gitlab.acme.com` | `-G -- git@GitLab-Work` |
    | the same as `ssh://`, `git+ssh://` and `ssh+git://` URLs | the same | `gitlab.acme.com` | the same |
    | `git@gh443:acme/shop-api.git` | answers `hostname ssh.github.com` | `github.com` | |
    | `-work:acme/shop-api.git` | exits 255 | `-work` | `-G -- -work` |
    | `git@gitlab-work:acme/shop-api.git` | exits 255; answers no `hostname` line; never answers; isn't on `PATH` | `gitlab-work` | |
    | `https://gitlab-work/acme/shop-api` | must not run | `gitlab-work` | none |

- [x] **Step 2: Failing tests** in `internal/cli/deploy_origin_test.go`. The rig gains `url`, sent when set, and a fake `ssh` that answers `-G` with a given host name, or fails, and serves the bare repository otherwise. The repo is `acme/web/shop-api` at `https://gitlab.acme.com/acme/web/shop-api` unless the row says so.
  The first two tests and `TestAnAnswerWithoutAnAddress` pass on today's code: they guard what must keep working, and the break check proves them.
  - `TestDeployFromTheReposServer`: code 0, fly ran, no question, and in the first row `ssh` is never asked with `-G`:

    | origin | |
    |---|---|
    | `git@gitlab.acme.com:acme/web/shop-api.git`, `ssh://git@gitlab.acme.com:2222/acme/web/shop-api.git`, `git@GitLab.Acme.com:Acme/Web/Shop-API.git` | |
    | `git@gitlab-work:acme/web/shop-api.git` | `ssh -G` answers `gitlab.acme.com` |
    | `git@code.acme.com:acme/shop-api.git`, `ssh://git@code.acme.com/git/acme/shop-api.git` | `acme/shop-api` at `https://code.acme.com/git/acme/shop-api` |
    | `ssh://git@ssh.github.com:443/acme/shop-api.git` | `acme/shop-api` at `https://github.com/acme/shop-api` |
    | `ssh://git@altssh.gitlab.com:443/acme/web/shop-api.git` | at `https://gitlab.com/acme/web/shop-api` |

  - `TestDeployFromTheReposServerOverHTTPS`: the clone is on a branch, so `Not on main. Run git switch main.` proves the check passed, with no call to the network: `https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git`, and `https://code.acme.com/git/acme/shop-api`.
  - `TestDeployRefusesAnotherPathOnAnyServer`: the refusal, no question, `ssh` not asked with `-G`, at a terminal that would say yes: `git@gitlab.acme.com:x/acme/web/shop-api.git`; `git@gitlab-work:x/acme/web/shop-api.git`; `https://evil.example/x/acme/web/shop-api`; `https://gitlab.acme.com/to/ken@acme/web/shop-api`, whose output holds no `ken`; `url` ending in the bare name `shop-api`; a local folder whose last two parts are another repo's; and each address of the table under "Checked on 30 December".
  - `TestDeployFromAnotherServerAsks`, origin `git@evil.example:acme/web/shop-api.git`: `y` deploys; `n`, an empty line and a stdin that ends print the question, then `Not deployed.`, and nothing runs. Then a yes with an open item: both questions, and the item's no stops it. A local folder with a `url`: a yes deploys. No row says yes to an `https` address, as the fetch would leave the machine.
  - `TestDeployFromAnotherServerIsRefusedWithNobodyToAsk`: no terminal, and `--yes` at one, with stdin holding `y`: the first line, then the `Not deployed. To deploy …` line, with `--app` and `--all` kept in its command and `without --yes` only for that row, code 1, nothing ran, and with `--json` stdout is empty.
  - `TestTheQuestionNamesTheServer`: an alias that `ssh` says is `evil.example` shows `evil.example`; a missing alias shows the name typed; `https://ada:token@evil.example:8443/…` shows `evil.example`, and the output holds no `ada`, `token` or `8443`; a local folder shows the folder's line.
  - `TestTheQuestionComesBeforeTheFetch`: origin gone, no terminal: the refusal, not `Could not fetch origin`.
  - `TestAnAnswerWithoutAnAddress`: `url` missing, then null: `git@evil.example:acme/web/shop-api.git` deploys, and `TestDeployFromACheckoutInASubgroup` stays as it is.
  - In `vercel_deploy_test.go`: a yes builds and promotes; without a terminal, and with `--yes` at one, nothing runs.
- [x] **Step 3:** Run both packages' new tests. Expected: undefined names, then, with empty bodies, the rows above fail.
- [x] **Step 4:** Implement. `deploy` calls `s.checkCheckout` after `pickTargets`, before either path.
- [x] **Step 5:** Run the two files, `-run TestDeploy`, `-run TestVercel` and `./internal/git`. Expected: PASS.
- [x] **Step 6:** By hand, with the built binary against no server: `go vet`, and `ssh -G` on this Mac's own configuration through `TestServer`'s first row with the real `ssh` and `-F` left out, to see the real output's shape. Nothing is deployed.
- [x] **Step 7:** Break check on the task's lines. Commit `feat: cadre deploy asks before it deploys a clone from another server`.

### Task 2: the words

**Skills:** `design:ux-copy`.

- [x] `cadre help deploy`, a paragraph after the first: "The checkout has to come from the repo: its git remote, origin, is compared with the address Cadre has. When origin is on another server, cadre names both and asks, at a terminal only: --yes doesn't answer it, and an agent or a script is refused. An ssh alias counts as the server it stands for. If your code host answers ssh under another name than its web address, clone with the web name and give ssh the other one, as HostName, for it." The `--yes` flag: "Go on without asking about what is listed before the deploy", unchanged.
- [x] The same in the README's row, in one sentence, after "from a checkout of the repo".
- [x] The help's tests. Commit `docs: cadre deploy holds a checkout to the repo's server`.

cadre_cli has no page under `docs/` but specs and plans, so there is no docs task.

### Task 3: final review

**Skills:** `engineering-review:review-companion`, `security-audit:security-audit`, Task 1's.

- [x] Fetch and rebase on `origin/main`; every check.
- [x] The review companion on the whole branch, its passes by a reviewer who wrote none of it, its security reader beside it. Every finding fixed, minor ones included, then only `git diff <last-reviewed-sha>..HEAD`, until a round is clean. Each round writes here the commit it reviewed up to and its rulings.
- [x] Break check, "Before the PR".

**Rounds:**

- Round 1, c60a213: a security reader kept nothing. The passes, by an agent that had not seen the code: no address deploys from another server without a question, and 13 findings, 1 medium and 12 minor, all fixed in 5f2863e and the commit after it. A test reached the real `gitlab.acme.com` on a Mac; `ssh -G` asked another ssh than git's; an unreadable `url` turned the check off; a repo with no path yet could deploy; the command to run by hand lost `--org`.
- Round 2, 55235af, the fixes alone, beside a security read of the whole final code, which kept nothing: every fix right, and 4 findings, 1 medium and 3 minor, all fixed. The ssh tests read the developer's own git configuration; an encoded `@[` in a path was misread, though its path refused it; no test held the folder ssh runs in; plan text.
- Round 3, 592efc1, the fixes alone: clean. The break check on the final code: 100 breaks, 100 caught.
- Round 4, 183b063: the review companion in full, on the person's word, its passes by a second agent new to the work, the description included. The security read kept nothing. No address or ordinary alias gets through, and 10 minor findings. Fixed: `remote.origin.vcs`, the port git gives ssh, a local clone of a subgroup's repo, refused though the spec asks, an origin cadre can't read, which now has its own words, `CADRE_ORG` in the command to run by hand, a question with no app to deploy, and tests that needed a temporary folder with no space. The spec's lines on how this is built are corrected in Cadre, on the person's word. Later, in a change of its own: `cadre link` and the choice of an organization on the same reader.
- Round 5, 31c6767, the fixes alone: 1 medium and 2 minor, all in the words of the two new refusals, and all fixed. They said how to repair origin, and following that in a stranger's clone deployed its code. The security read kept nothing.
- Round 6, 5563a03, the fixes alone: 1 minor, the order of the help's two ssh steps, fixed. Nothing left leads to deploying another server's code. The break check on the final code: 112 breaks, 112 caught.
- A limit, there before: on Vercel, a branch of an old origin that the fetch settings don't cover stays in the checkout after `git remote set-url`, and counts as on origin.

**Rulings:**

- A local folder's path ends in the full name, however many parts it has, and is then asked about, as the spec says.
- The spec's `ssh -G <host>` asks the ssh that git uses: `GIT_SSH_COMMAND`, else `core.sshCommand`, else `GIT_SSH`, else `ssh`. Another configuration can give an alias another server, and git itself asks a command it doesn't recognise with `-G` before it connects.
- `ssh -G` gets the user too, where the spec writes `ssh -G <host>`: git gives ssh both, and an alias can depend on the user.
- An address cadre can't read for sure is refused, not asked about: the question would name a server that git may not connect to. The refusal sends the person to a new clone, never to `git remote set-url`: a new address leaves the other server's code in the folder, and the checks after it then ask for a push.
- A code host whose ssh name isn't its web name asks each time, and refuses agents, as the spec chose. The help says how to clone so that it doesn't.
- A Claude cloud session clones through an address on its own machine, and a CI runner can clone from an internal name. Both are refused there now. A deploy needs `fly` or `vercel` signed in, which neither has by default.
- An `http://` or `git://` origin on the right host counts as the server, though the network could answer in its place.
- The Cadre skill, in cadre_marketplace, says nothing yet of this refusal: it may try `--yes`, which refuses again. Nothing deploys. Its words are a change of their own.

### Task 4: the pull request

**Skills:** `cadre:pr-description`.

- [ ] Push; open it into `main` with `Cadre: ready-for-customers/36` and `--table <base>`. Nothing under Before deploying: the server's step is live.
- [ ] The merge is the person's word, then the release: the next minor version's tag on the merge commit.
