# Cadre is ready for customers 36: A clone from another server never deploys as yours

> Tracked in Cadre as `ready-for-customers/36`. Implement it with the `cadre:cadre` skill ("start milestone ready-for-customers/36"), which plans it and links its pull request to the milestone.

**After:** `ready-for-customers/23`, merged: it reads origin's host. **Live before opening:** yes: `cadre deploy` can send a stranger's code to production.

Two pull requests, one a repo, in the order of the steps.

## Why

`cadre deploy` holds a checkout to the repo by the path of its origin, and never compares the server. In a clone of `git@evil.example:acme/shop-api.git`, `cadre deploy shop-api` deploys that code to the app of `acme/shop-api`. The checks after it compare the checkout with the same origin, so they pass. It takes running the command in the wrong folder, which is what the check is there to catch. The review of [cadre_cli#49](https://github.com/cadreapp/cadre_cli/pull/49) found it, F-01, and reproduced it on 29 December. Milestone 23 closed the case of another group on `github.com` and `gitlab.com`.

The command can't tell alone: Cadre doesn't send where a repo is.

## Delivers

Cadre has `shop-api` at `https://gitlab.acme.com/acme/web/shop-api`.

| Origin of the checkout | Today | After |
|---|---|---|
| `git@gitlab.acme.com:acme/web/shop-api.git`, or the same over `https` or `ssh://`, with any port | deploys | deploys |
| `git@evil.example:acme/web/shop-api.git` | deploys | asks, and a no refuses |
| `git@gitlab.acme.com:x/acme/web/shop-api.git` | deploys | refused: `This folder isn't a checkout of acme/web/shop-api. Run cadre deploy in one.` |
| `git@gitlab-work:acme/web/shop-api.git`, an ssh alias of `gitlab.acme.com` | deploys | deploys |
| `git@gitlab-work:x/acme/web/shop-api.git`, the same alias | deploys | refused, as above |

The question, on stderr:

```text
This checkout's origin is on evil.example, and Cadre has acme/web/shop-api on gitlab.acme.com.
Deploy it anyway? [y/N]
```

- It is asked, not refused, because a server can answer ssh under another name than its web address, such as `ssh.gitlab.acme.com`.
- `--yes` doesn't answer it, and without a terminal nobody is asked: both refuse, as `cadre repo token` does before it replaces a token. An agent or a script never deploys from another server.

## How

- **cadre:** `GET /api/repositories/:name` gains `url`, the repo's address on its code host, built by `Host.repository_url/3` from `SourceControl.host_addresses/1`. The organization's own server and the path it sits under are in it. It is `null` when no configured code host has the repo's slug.
- **cadre_cli:** when the answer has a `url`, `checkCheckout` compares origin with it:
  - **The path** is the repo's full name, or the path of `url`, whatever the case. ssh leaves out the path a server sits under, and `https` holds it. No shorter ending counts any more.
  - **The server** is the host's name, whatever the case, without user or port. `ssh.github.com` is `github.com`, and `altssh.gitlab.com` is `gitlab.com`.
  - **An ssh origin on another name** is looked up with the ssh that git uses (`GIT_SSH_COMMAND`, else `core.sshCommand`, else `GIT_SSH`, else `ssh`), asked `-G` with the user, the host and the port that git gives it. Its `hostname` line gives the server an alias stands for. When it is missing, fails or takes over 5 seconds, the name stands as it is.
  - **An origin with no host,** a local folder whose path ends in the repo's full name, is asked about too: `This checkout's origin is a folder on this computer, and Cadre has …`.
  - **An address git may read another way than it looks,** such as `https://evil.example#@gitlab.acme.com/acme/web/shop-api.git`, which goes to `evil.example`, is refused with no question. So is an origin that git fetches through a program, `remote.origin.vcs`. The refusal: `cadre can't tell which server this checkout's origin is on. Clone acme/web/shop-api again with git clone '<url>', and run cadre deploy there.` It never says to change origin's address, which would leave the other server's code in the folder.
- The path is checked first: a wrong path is refused with no question.
- An answer without `url`, from an older server, or with a `null` one, keeps milestone 23's rule.
- Vercel and Fly share `checkCheckout`, so both follow. The question comes before the fetch.
- Hosts are shown without control characters, and never with a user name or a password.

## Pull requests, in order

1. **cadre:** `url` in the answer, and in `docs/deploys/repository-api.md`.
2. **cadre_cli, once that is deployed:** the comparison and the question, the help of `cadre deploy`, the README's row, then a release.

## Tests that matter

- **cadre:** `url` for a repo on GitHub, on `gitlab.com` in a subgroup, on a GitLab server under a path, and on a Forgejo server; `null` for a repo no configured host has.
- **cadre_cli, `cadre deploy`,** each row of Delivers, and:
  - a server under a path, `https://code.acme.com/git/acme/shop-api`, from its `https` and its ssh origins;
  - `ssh.github.com` and `altssh.gitlab.com` on port 443;
  - a yes deploys, a no doesn't; `--yes` and no terminal both refuse, and `fly` and `vercel` never run;
  - a missing `ssh`, and an `ssh` that fails; the ssh that git is told to use, and the port;
  - addresses that git reads another way, held to git itself, and an origin fetched through a program;
  - an answer without `url`, and one with a `null` `url`, behave as after milestone 23.

## Limits

- `cadre link` and the choice of an organization still go by the path. A wrong folder linked opens in Claude Desktop, and `cadre deploy` there then asks or refuses.
- Someone who can edit the person's ssh configuration can make an alias stand for any server. They could already run commands as that person.

## Deployable alone, and rollback

Yes. The new field is added beside the others: an installed command ignores it, and `cadre repo show --json`, which prints the whole answer, prints it too. The new command works with a server that doesn't send it. Going back on either side brings back today's rule and loses no data.

## Consumers

**cadre_cli,** the second step. The Cadre skill in cadre_marketplace quotes the refusal, which stays; it runs `cadre deploy` with no terminal, so the new question reaches it as a refusal that names both servers. The skill also reads the answer by field name, through `cadre repo show --json`: the new field changes nothing for it, and a field renamed or removed would break it. No other app reads this answer.

## Code files

cadre: `lib/cadre_web/controllers/api/repository_controller.ex` (`show/2`), one file. cadre_cli: `internal/api/client.go` (`Repository`), `internal/git/remote.go` (new: `ParseRemote`, `Checkout.Server`), `internal/git/git.go` (`OriginAddress`, `HasOriginHelper`), `internal/cli/deploy_origin.go` (new: `checkCheckout`), `internal/cli/deploy.go`, `internal/cli/vercel_deploy.go` (`vercelChecks`), `internal/cli/help_commands.go`, seven files.
