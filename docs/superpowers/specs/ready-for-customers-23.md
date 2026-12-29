# Cadre is ready for customers 23: A GitLab repo in a subgroup deploys and links

> Tracked in Cadre as `ready-for-customers/23`. Implement it with the `cadre:cadre` skill ("start milestone ready-for-customers/23"), which plans it and links its pull request to the milestone.

**After:** nothing. **Live before opening:** yes: a GitLab customer can keep a repo in a subgroup, and there `cadre deploy` never works.

**One pull request,** in cadre_cli, then a release.

## Why

The command reads a checkout's repo from its origin and keeps the last two parts of the path. A GitLab repo can sit deeper: `acme/web/shop-api` is read as `web/shop-api`, which Cadre doesn't know. `ParseRepository`, run on such an address on 27 December, gives that; the refusals below are read from the code.

## Delivers

For a checkout whose origin is `git@gitlab.com:acme/web/shop-api.git`:

| Command | Today | After |
|---|---|---|
| `cadre deploy shop-api` | `This folder isn't a checkout of acme/web/shop-api. Run cadre deploy in one.` | deploys |
| `cadre link` | `cadre doesn't know web/shop-api. …` | links the folder |
| any command, with several logins and no `--org` | the organization that follows the repo isn't found | it is |
| `cadre link` on a repo Cadre doesn't know | names `web/shop-api` | names `acme/web/shop-api` |

GitHub and Forgejo paths have two parts, so nothing changes there.

## How

- `RepositoryNames` keeps every part of the path after the host.
- A path can also start with parts that aren't the repo's, as on a server under a path: `https://code.acme.com/git/acme/shop-api`. Today's last two parts work there, and must still.
- `github.com` and `gitlab.com` serve every repo at the root, so there only the whole path is the repo's name. The shorter names below are for every other server.
- A part of the path that holds an `@`, a `?` or a `#` is dropped, with all that comes before it. No code host allows them in a repo's path, and a mistyped address leaves a password or a token there.
- **`cadre deploy`** has the repo's full name from Cadre. The checkout is that repo's when the path is that name, or, on another server than `github.com` and `gitlab.com`, ends with it right after a `/`, whatever the case.
- **`cadre link`** asks Cadre for the whole path, then without its first part, and so on down to two parts. The first one Cadre knows wins. A two-part path asks once, as today. A failure other than "not known" stops there. When Cadre knows none, the refusal names each one asked.
- **The choice of an organization** asks for the same names, every login at once for each, as today, and for all of them before it decides. One organization following is picked. Several stop the command, by the same name or not: an organization can name a repo on its own server as it likes, so a longer name must not win.
- An origin with no host, such as `/tmp/x/acme/shop-api.git` or `file:///tmp/x/acme/shop-api.git`, keeps its last two parts: it has no subgroups, and each of its folders would cost a request.

## Tests that matter

- `TestRepositoryNames` and `TestRepositoryNamesStartWithTheWholePath`: a subgroup and a deeper one, over ssh, `https` and the short form, with a port and with a user. The two-part and local cases already there stay green.
- `cadre deploy`: a subgroup's checkout deploys; a checkout of `acme/app/shop-api` is refused for `acme/web/shop-api`; `my-acme/shop-api` is refused for `acme/shop-api`; a server under a path still deploys.
- `cadre deploy` on `github.com` and `gitlab.com`: `evil/acme/shop-api` is refused for `acme/shop-api`.
- `cadre link`: the requests sent, in order, for a subgroup, a server under a path and a two-part path; a repo Cadre doesn't know names each name asked; a refused key stops at the first request.
- The organization: one login follows the subgroup's repo; two do; two follow different names of one checkout; a server that fails in the second round stops the command.

## Limits

- On a server other than `github.com` and `gitlab.com`, extra parts before a repo's path can't be told from a server under a path, so a checkout of `acme/web/shop-api` is taken for `web/shop-api` when that is the one Cadre knows or the one `cadre deploy` names, as today.
- The command doesn't compare the server itself: a clone of `acme/shop-api` from another server is taken for `acme/shop-api`, as today. It needs each repo's address from Cadre. An ssh alias, such as `git@gitlab-work:`, is read as another server too.

## Deployable alone, and rollback

Yes. The server already takes a path of any depth. An older command keeps today's refusals.

## Consumers

None must change. The Cadre skill quotes `This folder isn't a checkout of <owner/repo>. …`, which stays.

## Code files

`internal/git/git.go` (`RepositoryNames`), `internal/cli/deploy.go` (`checkCheckout` at line 301), `internal/cli/checkout_link.go` (`runCheckoutLink`, `mainCheckout`), `internal/cli/pick.go` (`followingTheRepo`, `severalFollow`), `internal/cli/upgrade.go` (`installCommand`), and their tests. `README.md` (line 11): its install command becomes the public `curl` download, which needs no GitHub account, as in `ready-for-customers/22`, and so does the one `cadre upgrade` prints.
