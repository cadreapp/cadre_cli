# A GitLab repo in a subgroup deploys and links: implementation plan

> **Tracked in Cadre as `ready-for-customers/23`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: ready-for-customers/23`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task by task.

**Goal:** in a checkout of `acme/web/shop-api`, `cadre deploy`, `cadre link` and the choice of an organization find the repo.

**Spec:** `docs/superpowers/specs/ready-for-customers-23.md`, whole: one repo, one pull request.

**Architecture:** `internal/git` returns origin's whole path. One new function in `internal/cli`, `repositoryNames`, lists the names a repo can have in that path, longest first. The three commands read that list: `deploy` looks for Cadre's name in it, `link` and the organization ask Cadre for each name in turn.

**Skills:** `superpowers:test-driven-development`, `golang-backend-skills:go-implement`, `golang-backend-skills:go-idiomatic`, `golang-backend-skills:go-testing`, `engineering-review:engineering-principles`, `engineering-review:break-check`; Tasks 2 and 3 also `golang-backend-skills:go-integration-testing`; Task 6 `cadre:pr-description`.

## Constraints

- Before each commit: `gofmt -l .` empty, `go vet ./...`, every test green. `internal/cli` holds 590 tests that run one after another: build its test binary once with `go test -c`, then run its tests in three processes, each test in exactly one of them, beside `go test` for the other packages. Check that the three counts add up to `-test.list`'s. 62 seconds on 29 December, against about 4 minutes.
- No server change. A two-part path sends the same single request as today.
- The refusals keep their words; only the repo they name changes.

## Checked against the code on 29 December

- The server compares full names whole, whatever the case, for both requests (`Cadre.Projects.Repository`), so a path of any depth is fine.
- `git remote get-url` applies `url.<base>.insteadOf`, so a test can't use that to fetch from a GitLab address. The deploy tests put a fake `ssh` first on `PATH` instead: git runs it, and it serves the rig's bare repository.
- `deploy_test.go` and `commands_test.go` are slow to run whole, and a break check runs whole files. The new tests go in `origin_test.go`.
- The download needs no account: `cadre_{Darwin_arm64,Darwin_x86_64,Linux_x86_64,Linux_aarch64}.tar.gz` each answered 200 with no sign-in.

## Review focus

- A subgroup's checkout whose origin is in another case than Cadre's name deploys. Task 2.
- `file://localhost/…` names a host but is a local folder: two parts. Task 1.
- `cadre link`: a server that fails on the second name is reported as that failure, not as a repo Cadre doesn't know. Task 3.
- `cadre link` from a deep local origin sends one request, not one per folder. Task 3.
- The organization line names the repo found, `acme/shop-api`, not the path `git/acme/shop-api`. Task 4.

## Files

| File | Change |
|---|---|
| `internal/git/git.go` | `ParseRepository` keeps the whole path after a host |
| `internal/cli/origin.go` (new) | `repositoryNames` |
| `internal/cli/deploy.go` | `checkCheckout` |
| `internal/cli/checkout_link.go` | `runCheckoutLink`, `linkFirstKnown`, `mainCheckout`'s comment |
| `internal/cli/pick.go` | `followingTheRepo`, comments |
| `internal/api/client.go` | two comments that say "owner/name" |
| `README.md` | the install command |
| tests | `git_test.go`, `origin_test.go` (new) |

Six code files.

## Task 1: the whole path

`ParseRepository(remote string) (string, bool)` and `Checkout.Repository` keep their signatures. With a host, the result is every part of the path. With none, or with the `file` scheme, it is the last two. Fewer than two parts, or an `@` in the part before the last, is still `false`.

- [ ] Tests first, new rows of `TestParseRepository`; every row there stays as it is:

  | remote | want |
  |---|---|
  | `git@gitlab.com:acme/web/shop-api.git` | `acme/web/shop-api` |
  | `gitlab.com:acme/web/shop-api.git` | `acme/web/shop-api` |
  | `git@gitlab.com:/acme/web/shop-api.git` | `acme/web/shop-api` |
  | `ssh://git@gitlab.com/acme/web/shop-api.git` | `acme/web/shop-api` |
  | `ssh://git@gitlab.acme.com:2222/acme/web/shop-api.git` | `acme/web/shop-api` |
  | `https://gitlab.com/acme/web/shop-api` | `acme/web/shop-api` |
  | `https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git/` | `acme/web/shop-api` |
  | `git@gitlab.com:acme/web/store/front/shop-api.git` | `acme/web/store/front/shop-api` |
  | `https://code.acme.com/git/acme/shop-api` | `git/acme/shop-api` |
  | `/tmp/x/acme/web/shop-api.git` | `web/shop-api` |
  | `file:///tmp/x/acme/web/shop-api.git` | `web/shop-api` |
  | `file://localhost/tmp/x/acme/web/shop-api.git` | `web/shop-api` |

- [ ] `go test ./internal/git -run TestParseRepository`: the nine rows with a host fail, each with the last two parts.
- [ ] Implement: `remotePath` also says whether the remote has a host. Comments of `Repository` and `ParseRepository` follow.
- [ ] Green. Don't commit yet: a subgroup's `link` would now send only the whole path, and a server under a path would break until Task 4. Tasks 1 to 4 are **one commit**, so every commit can ship.

## Task 2: `cadre deploy`

**Produces, in `internal/cli/origin.go`:**

```go
// repositoryNames is the names a repo can have in path, the longest first: the whole path, then without its first
// part, down to two parts. A path's first parts can be a server's, as in https://code.acme.com/git/acme/shop-api.
func repositoryNames(path string) []string
```

`checkCheckout` accepts the checkout when one of these names is `d.repository.GitHubFullName`, by `strings.EqualFold`.

- [ ] Tests first, in `origin_test.go`. `(r *deployRig) originAt(address string)` sets origin to `address` and installs an `ssh` in `r.flyDir` that runs `git upload-pack` on `r.origin`.
  - `TestDeployFromACheckoutInASubgroup`: code 0 and fly ran, for each origin and Cadre name:

    | origin | full name |
    |---|---|
    | `git@gitlab.com:acme/web/shop-api.git` | `acme/web/shop-api` |
    | `git@gitlab.com:Acme/Web/Shop-API.git` | `acme/web/shop-api` |
    | `ssh://git@code.acme.com/git/acme/shop-api.git` | `acme/shop-api` |

  - `TestDeployRefusesACheckoutOfAnotherRepo`: `assertRefused` with `This folder isn't a checkout of <full name>. Run cadre deploy in one.`:

    | origin | full name |
    |---|---|
    | `git@gitlab.com:acme/app/shop-api.git` | `acme/web/shop-api` |
    | `git@gitlab.com:web/shop-api.git` | `acme/web/shop-api` |
    | `git@gitlab.com:my-acme/shop-api.git` | `acme/shop-api` |
    | `git@gitlab.com:x/my-acme/shop-api.git` | `acme/shop-api` |

- [ ] `go test ./internal/cli -run 'TestDeployFromACheckoutInASubgroup|TestDeployRefusesACheckoutOfAnotherRepo'`: with Task 1 in, the third row of the first test fails. To see the first two fail too, run them once with `git.go` as on `main`.
- [ ] Implement; green, with `-run TestDeploy` too.

## Task 3: `cadre link`

**Produces, in `checkout_link.go`:**

```go
// linkFirstKnown links path to the first of names that Cadre knows. When it knows none, the error is
// api.ErrRepositoryNotFound. Any other failure stops at the name it came for.
func linkFirstKnown(ctx context.Context, client *api.Client, names []string, path string) (api.LinkedCheckout, error)
```

- [ ] Tests first, in `origin_test.go`, with a server that records each `github_full_name` in order and answers 200 for the names it knows, else 404 `repository_not_found`:
  - `TestLinkAsksForEachNameUntilOneIsKnown`:

    | origin | known | requests | outcome |
    |---|---|---|---|
    | `git@gitlab.com:acme/web/shop-api.git` | `acme/web/shop-api` | `acme/web/shop-api` | linked |
    | `https://code.acme.com/git/acme/shop-api` | `acme/shop-api` | `git/acme/shop-api`, `acme/shop-api` | linked |
    | `https://github.com/acme/shop-api` | `acme/shop-api` | `acme/shop-api` | linked |
    | `git@gitlab.com:acme/web/shop-api.git` | none | `acme/web/shop-api`, `web/shop-api` | `cadre doesn't know acme/web/shop-api. A project names a repo before cadre knows it.` |
    | `/tmp/x/y/acme/shop-api.git` | none | `acme/shop-api` | `cadre doesn't know acme/shop-api. …` |

  - `TestLinkStopsAtAnyOtherFailure`, origin `git@gitlab.com:acme/web/shop-api.git`: a 401 on the first name sends one request and prints the key line; a 500 on the second sends two and prints `Could not complete the request to <server>: the server answered with an unexpected status 500`.
- [ ] Red: the server under a path, the unknown subgroup and the 500 fail.
- [ ] Implement; the refusal names `repository`, the whole path. Green, with `-run TestLink` too.

## Task 4: the choice of an organization

`followingTheRepo` calls `followers` once for each of `repositoryNames(path)`. An error, one follower or several end it there; none goes on to the next name; none left is `noPick`. `picked.repo` and `bothFollow` get the name of that round. `followers` stays as it is.

- [ ] Tests first, in `origin_test.go`, logins `colette` and `northwind`, command `whoami`, with a server that knows which host follows which name and records each host's `full_name`s:
  - `TestTheOrganizationFollowingASubgroupsRepoIsPicked`: origin `git@gitlab.com:acme/web/shop-api.git`, `colette` follows `acme/web/shop-api` and `northwind` follows `web/shop-api`: `Using colette: it follows acme/web/shop-api.`, and each host was asked once. Then `https://code.acme.com/git/acme/shop-api` with `colette` following `acme/shop-api`: `Using colette: it follows acme/shop-api.`, and each host was asked `git/acme/shop-api`, then `acme/shop-api`.
  - `TestTwoOrganizationsFollowingASubgroupsRepo`: code 1, `colette and northwind both follow acme/web/shop-api. Add --org <slug> to say which organization.`
  - `TestNoOrganizationFollowsAnyName`: code 1, `You have logins for colette, northwind. Add --org <slug> to say which organization.`, each host asked both names.
  - `TestAServerFailingInTheSecondRoundStopsTheCommand`: no host follows `acme/web/shop-api`; for `web/shop-api`, `colette` follows and `northwind` answers 500: code 1, `Could not complete the request to http://northwind.cadre.test: the server answered with an unexpected status 500`, stdout empty.
- [ ] Red: the server under a path, the second name of `TestNoOrganizationFollowsAnyName` and the second round fail.
- [ ] Implement. The comments of `picked`, `followingTheRepo`, `checkoutRepository`, `mainCheckout`, `LinkCheckout` and `RepositoriesByFullName` stop saying a name has two parts.
- [ ] Green; break check on Tasks 1 to 4's lines (`--uncovered`, `.breaks/task-1.json`); checks; commit: `fix: a GitLab repo in a subgroup deploys, links and picks its organization`.

## Task 5: the README's install command, then the final review

- [ ] `README.md` line 11 becomes the cadre skill's: `curl -fsSL https://github.com/cadreapp/cadre_cli/releases/latest/download/cadre_$(uname -s)_$(uname -m).tar.gz | tar -xz -C ~/.local/bin cadre`. Run it into a temporary folder in place of `~/.local/bin`, then that folder's `cadre version`. Commit: `docs: the install command needs no GitHub account`.
- [ ] `engineering-review:review-companion` on the whole branch. Fix what it finds; each later round reads only `git diff <last-reviewed-sha>..HEAD` and takes the rulings below as settled.
- [ ] Break check "Before the PR": `--stale --replay`, `--uncovered <base>`, a break for each branch listed. When it commits something, another round reads it.

**Rulings and reviewed commits:**

- cadre_cli has no page under `docs/` but specs and plans, so there is no docs task.
- `upgrade.go`'s `installCommand` keeps `gh release download`: the spec names only the README. The person was asked at the plan's review and chose the build without it.
- The first round read `a35fadd..65ba47f`: a fresh Fable reviewer (nothing critical or important, 5 minor) and a security reader (2 low, 1 to validate), beside every test. Fixed: a password or token in an origin typed without its scheme, or holding a `/`, was sent and shown; the repo an origin names is printable in the three lines that show it; "both follow" is tested on a shorter name; the fake `ssh` holds whatever `GIT_SSH` says.
- The second round read `65ba47f..e3f1681`: 2 minor, both fixed. An `@` in the last part is refused too, and a test holds that the last `@` counts.
- The third round read `e3f1681..ba26860`: clean.
- Stands, as the spec has it: an unknown repo on a server under a path is named with the server's folders; each extra part costs a round; the first round where an organization follows a name decides, even when another organization follows a shorter one.

- The review companion's report on the pull request, 2026-12-29: 2 major, 5 minor. The person asked for all of them to be fixed, so these replace the tasks and rulings above where they differ:
  - `RepositoryNames`, in `internal/git`, replaces `ParseRepository`, `Repository` and `repositoryNames`: only that package knows origin's host. On `github.com` and `gitlab.com`, only the whole path is a name.
  - The organization is asked for every name before one is picked, and different organizations stop the command, whatever name each follows.
  - `cadre link` names every name it asked. A part holding an `@`, a `?` or a `#` is dropped with all before it, brackets around a host are read, and `cadre upgrade` prints the `curl` command.
  - A fresh reviewer and a security reader read these fixes: 5 minor, 2 confirmed. Fixed: a `#` in a server's folder lost the repo, a token after a `?` got through with no scheme, and no test held which `@` ends the user name. An ssh alias stays another server, as the spec's Limits now say.
  - Left for the server: comparing origin's server with the repo's, which needs each repo's address from Cadre.

## Task 6: the pull request

- [ ] Fetch, rebase on `origin/main` if it moved, checks again.
- [ ] Load `cadre:pr-description`; push; open it into `main` with `Cadre: ready-for-customers/23` and the break check's `--table <base>`. Nothing under Before deploying.
- [ ] The merge and the release are the person's word.
