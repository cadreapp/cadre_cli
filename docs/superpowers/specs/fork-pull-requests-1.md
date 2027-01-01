# Pull requests from forks 1: A pull request from a fork says so, and only a member links it

> Tracked in Cadre as `fork-pull-requests/1`. Implement it with the `cadre:cadre` skill ("start milestone fork-pull-requests/1"), which plans it and links its pull request to the milestone.

- **Delivers:** Cadre ignores the `Cadre:` line of a pull request opened from a fork, and labels it **From a fork** on its repo's page and its project's page; the release queue gets the label with milestone 2. A member links it with `cadre pr link`, and that link now lasts.
- **Deployable alone:** two columns are added and no row is rewritten. The release before runs beside it: it never names them. A rollback brings the old behaviour back at a pull request's next sync.
- **Consumers:** `cadre_cli`, whose help of `cadre pr link` says that the line always wins; and the cadre plugin (`cadre_marketplace`), which says so too and can open a pull request from a fork: there it now runs `cadre pr link` once it is open. Deploy order: `cadre`, `cadre_cli`, `cadre_marketplace`. Each works with the others' previous version.
- **Code files:** 13 in `cadre`: `lib/cadre/source_control/pull_request_facts.ex`, `lib/cadre/source_control/hosts/github.ex`, `lib/cadre/source_control/hosts/gitlab/merge_requests.ex`, `lib/cadre/source_control/hosts/forgejo/pull_requests.ex`, `lib/cadre/source_control/pull_request_sync.ex`, `lib/cadre/source_control/workers/sync_pull_request.ex` (its doc), `lib/cadre/source_control/pull_request.ex`, two migrations, `lib/cadre_web/components/project_components.ex`, `lib/cadre_web/components/pull_request_table.ex`, `lib/cadre_web/components/milestone_card.ex`, `lib/cadre_web/controllers/api/pull_request_controller.ex` (its doc). One in `cadre_cli`, `internal/cli/help_commands.go` (its text). None in `cadre_marketplace`, only the text of three skills.

Design: https://claude.ai/artifact/Ry84jBZhquPc2NsFwVAzdQ, boards `M1-repo-pull-requests-*` and `M1-project-steps-*` (1440, 1024, 390). Approved by David on 2027-01-01.

## Why

The sync follows the `Cadre:` line of any description, whoever wrote it. Reproduced on 1 January 2027 with a merged pull request from an outsider's fork:

- naming `wish-reminders/2` makes the pull request of that milestone's later step read Blocked;
- editing the line to `/1` after the merge moves it there, and that milestone goes from Deployed back to Can deploy;
- `cadre pr link` to another project lasts only until the next sync.

Production had 2,372 pull requests that day, all on GitHub, none from a fork: no link changes when this ships.

## Decided by David

1. A fork's line is ignored, and a member links the pull request by hand (1 January 2027). Following a member's line from a fork, known by their connected login, was the other choice. It can be added later.
2. The three milestones of this project, and their drawings, with the label made to stand out (1 January 2027).

## The rules

| A pull request | Its `Cadre:` line | A hand link |
|---|---|---|
| from a branch of the repo | links it, and wins at the next sync, as today | until a sync finds a line, as today |
| from a fork, whoever opened it, a member included | ignored | **lasts**, whatever the description says |
| from a fork deleted since | ignored | lasts |
| pushed to a Forgejo repo without a branch or a fork (AGit) | ignored: read access is enough to push one | lasts |
| from a branch of the repo deleted since | links it, as today | as today |

- A fork's pull request linked by its line before this ships keeps that link until a member changes it with `cadre pr link`.
- Ignored means read as a description with no line: the pull request keeps the milestone and the app it has, none when it is new.
- A line that names an unknown app, or a milestone that doesn't exist, is ignored the same way on a fork: it unlinks nothing, and keeps no unknown app's name.
- The pull requests that carry a stack are saved through the same path, so the rule holds for them too.
- Everything else about a fork's pull request stays as it is: its state, reviews, checks, activity, and its "Before deploying" list.

## What a person sees

| Where | Words |
|---|---|
| the label, one component | **From a fork**, with a fork icon: an outline in the text colour's border, square corners, no fill and no status colour, 20 px tall. It isn't a link |
| repo page | the label beside the title, under it when there is no room; then `not linked to a milestone`, or its milestone |
| repo page, when its ignored line names a milestone that exists and isn't archived, nor its project | `Its description asks for Wish reminders · 2. If it belongs there, link it:` and the command, `cadre pr link <url> wish-reminders/2`, with the Copy button references have |
| project page, once linked | the label after the author, before the status |

- The request goes once the pull request is linked or closed without merging, and when its line goes or names nothing any more.
- The command leaves out an app the line names: the member adds `--app`.
- Nothing of the line but the milestone's own name and reference is shown, so an outsider's words never reach the page through it.
- Activity, the Overview and `cadre status` don't change.

## How Cadre knows

`PullRequestFacts` gains `own_branch?`, whether the pull request comes from a branch of the repo itself. Each adapter sets it from the host's answer, and it is false unless one does, so a host that forgets it links nothing. A missing `head_branch` can't tell: Forgejo also drops it once a branch is deleted, which is how most of its merged pull requests read, and Cadre drops a name over 1,024 bytes.

| Host | `own_branch?` is true only when |
|---|---|
| GitHub | `head.repo.full_name` is `base.repo.full_name` |
| GitLab | `source_project_id` and `target_project_id` are both there, and equal |
| Forgejo | `head.repo` is there, `head.repo_id` is `base.repo_id`, and it isn't an AGit one: `flow` isn't 1 and `head.label` isn't empty. `head.ref` doesn't count |

- An AGit pull request has the repo as its head repo, as a deleted branch does. Forgejo says `flow: 1` since v11, and v7 to v15 send an empty label (read in its source for v7, v10, v11 and today's, and on code.forgejo.org's runner #1817, #1839 and #1831, 1 January 2027).
- Each sync stores the opposite as `from_fork` on the pull request, `false` by default, and the milestone an ignored line asks for as `asked_milestone_id`. It is referenced as `milestone` is: with the organization, nilifying that column alone, and indexed; added NOT VALID, then validated and indexed concurrently in the second migration. Rows saved before read `false` until their next sync.
- The link is decided from the host's answer, never from the stored column.

## Known limits

- A member who works from a fork without the cadre plugin links each pull request by hand.
- Someone who can't write to a repo can still open a pull request from a branch already in it: anyone who can read it on Forgejo, a member of the GitHub organization on GitHub. Its line is followed.
- A bot's pull request from a branch of the repo that quotes outside text is followed too, should that text hold a `Cadre:` line.
- A merged or closed pull request isn't read again by itself: one from a fork saved before this ships has no label until something syncs it.
- A repo that moves to another code host loses its forks' hand links, since each host's pull requests are their own.

## Docs

- `docs/github/`: `pull-request-links.md`, `hand-link.md`, `pull-request-syncs.md`, `stack-carriers.md`, `repository-page.md`, `pull-requests.md`, `gitlab.md`, `forgejo.md`; `docs/projects/pr-rows.md`; and the map, `docs/README.md`.
- The module docs that state the old rule: the files above.
- `cadre_cli`: the sentence "That line wins at the pull request's next sync" in the help of `cadre pr link`.
- `cadre_marketplace`: in the cadre skill, `milestone.md` (linking by hand, and adding the line to an open pull request) and `code-host.md` (opening from a fork); in `pr-description`, the Cadre line's rule; in engineering-review's `review-passes`, the Cadre line check, which also gives the command that links a fork's pull request.

## Tests

Each fails without the change, but those that guard a rule kept "as today":

- sync: a fork's merged pull request naming another project's milestone stays unlinked, and that milestone's state and its later step don't change;
- sync: linked by hand, it keeps that link and its app at the next sync, with a line naming another milestone, one naming none, one naming an unknown app, and one edited after the merge;
- sync: a fork's pull request that carries a stacked one is saved without a link;
- each adapter: a fork, a deleted fork, a branch of the repo, and an answer without those fields; on Forgejo, a deleted branch too, and an AGit pull request as v11 and later send it and as v10 does;
- pages: the label on the repo page, linked or not, and on the project page, and none on a pull request of the repo; the request and its command, gone once linked, closed, or its milestone archived; a milestone asked for and then deleted leaves the pull request and its organization;
- browser: 1440, 1024 and 390, a long title and a long milestone name included;
- as today: a pull request of the repo whose branch was deleted, or whose branch name is over 1,024 bytes, is linked by its line.
