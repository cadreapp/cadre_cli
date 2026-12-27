# Cadre is ready for customers 2: The command names the code host that failed

> Tracked in Cadre as `ready-for-customers/2`. Implement it with the `cadre:cadre` skill ("start milestone ready-for-customers/2"), which plans it and links its pull request to the milestone.

**After:** nothing. **Live before opening:** yes: linking a pull request is among the first things a new customer does. Two pull requests, one a repo, in the order of the steps.

**One pull request.** Its files, interfaces and tests to write first are the block C1 of [the review plan](https://github.com/cadreapp/cadre/blob/aa400b1dd3ed6bda56661d5bd2eb00001073b495/docs/superpowers/plans/2026-12-25-architecture-review-fixes.md), written on 25 December: check it against the code on the day.

## Why

`cadre pr link` fails on a GitLab or Forgejo server, and the command blames GitHub.

## Delivers

`<server>` is the Cadre address the person is signed in to. The code host comes from the address they typed.

| Answer | Today | After |
|---|---|---|
| 404 | GitHub has no pull request at `<url>`. | `Cadre found no pull request at <url>.`, the address without its user name and password |
| 503 | GitHub isn't connected on `<server>` yet. … | `<server> isn't connected to gitlab.com yet. An org owner sets it up on its Setup page.` |
| 502 | Cadre couldn't reach GitHub. Try again in a minute. | `Cadre couldn't read this pull request from gitlab.acme.com:8443. Try again in a minute. If it keeps failing, check the connection on Cadre's Setup page.` |
| 429 | Cadre has synced as many pull requests as it can for now. Try again in 40s. | `Cadre can't read more pull requests for now. Try again in 40s.` |

- A user name or password in the address is never repeated, in any of the four. Today the 404 repeats the address as typed: one helper takes them out.
- A 502 or 503 from something between the person and Cadre, without Cadre's own code in it, reads as the usual unexpected status.
- The help of `pr link` says `<pr-url> is the pull request's address on GitHub, GitLab or Forgejo.`, no longer "from GitHub", and gains a GitLab example.

## Pull requests, in order

1. **cadre_cli:** `linkNotFound` becomes `linkRefusal`, which reads the code in the answer for a 404, 502 and 503, not the status alone. `ErrGitHubNotConnected` and `ErrGitHubUnreachable` become `ErrCodeHostNotConnected` and `ErrCodeHostUnreachable`. The four texts and the help. Then a release.
2. **cadre_marketplace, once that release is out:** the Cadre skill quotes the first two old texts in `milestone.md`, lines 53 and 54, and so does line 707 of `plugin_test.rb`. Until it follows, Claude looks for words the command no longer says.

## Tests that matter

- `TestPrLinkErrors`, for a GitHub, a GitLab and a Forgejo address with a port: each whole text. With `https://ada:secret@git.acme.com/…`, no `secret` is printed.
- `TestLinkPullRequestStatuses`: a 502 or 503 without Cadre's code is an unexpected status.

## Beside other work

`fast-on-1-gb/9` answers a 429 when a host limits Cadre. The new 429 text is already true for that case.

## Deployable alone, and rollback

Yes. The server's codes and answers don't change, so an installed command keeps working, with its old words.

## Consumers

**cadre_marketplace,** the second step. No other app.

## Code files

cadre_cli: `internal/api/client.go` (lines 37 to 42, 494 to 517 and 532), `internal/cli/pr.go` (lines 63 to 72), `internal/cli/help_commands.go` (lines 212 to 216). cadre_marketplace: `milestone.md`, `plugin_test.rb`.
