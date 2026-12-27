# Report deploys 1: Any app can report its deploys

> Tracked in Cadre as `report-deploys/1`. Implement it with the `cadre:cadre` skill ("start milestone report-deploys/1"), which plans it and links its pull request to the milestone.

The feature's spec, with every milestone, is `docs/superpowers/specs/2026-12-24-report-deploys-design.md` in cadre. *(my call)* marks what Claude proposed and David didn't ask for.

## This milestone

- **Delivers:** `cadre repo set <repo> --platform webhook` connects an app hosted anywhere, `cadre repo token` gives its token and the call to add, and each call marks the app's PRs Deployed, with deploy order, rollbacks, activity and live checks. A token can be replaced.
- **Deployable alone:** a new platform name, a new table, a new nullable column and two new endpoints, so nothing changes for other apps. While the previous version still runs during the rollout, it reads a `webhook` target as untracked. A rollback does the same and keeps the targets, tokens and deploys, but the calls made while it lasts answer 404 and are lost, until the next deploy or until the call is made again. A marking job still waiting then fails there as an unknown worker, which is harmless. While it lasts, a PR also expected on another app can turn Deployed without the webhook app, and stays so (accepted by David, 2026-12-27). Setup and the deploy help don't mention it yet: until increment 2, the CLI's help and output say how to connect an app. The release queue lists its PRs with no Deploy button and no explanation until increment 2.
- **Consumers:** cadre deploys first: today's CLI only lacks the command that makes a token, so nobody can start a setup it can't finish. cadre_cli follows with `cadre repo token` and the `repo set` help and output. cadre_marketplace is last: its `connect.md` says any host but Fly and Vercel is untracked, and gains the `webhook` platform, with the person, never the agent, running `cadre repo token`.
- **Code files:** ~22. cadre (~18): a migration, `lib/cadre/deploys/platforms/webhook.ex`, `lib/cadre/deploys/deploy_token.ex`, `lib/cadre/deploys/report_deploy.ex`, a marking worker, a plug that checks the token, two API controllers, `lib/cadre_web/router.ex`, `config/config.exs`, `config/test.exs`, `lib/cadre/deploys.ex`, `lib/cadre/deploys/platform.ex`, `lib/cadre/deploys/deploy_target.ex`, `lib/cadre/deploys/deploy_target/preparations/readable.ex`, `lib/cadre/deploys/workers/check_deploy_targets.ex`, `lib/cadre/deploys/check_live.ex`, `lib/cadre/deploys/apps.ex`. cadre_cli (~4, a guess: its code wasn't read). cadre_marketplace: docs only. Above 20 because a report is of no use without the token, the endpoint, the marking and the command that hands out the token.

## Why

Cadre marks a pull request Deployed by asking Fly, Vercel, a store or the code host which commit is live. A team that hosts anywhere else, or on its own hardware, can record the host (`cadre repo set <repo> --platform <name>`), but it reads "Deploys not tracked": its merged PRs stay Merged forever. David wants those teams to be able to have their work marked deployed, by having the deploy tell Cadre. No specific team is waiting for this yet.

## What exists today

- Platforms are adapters of `Cadre.Deploys.Platform`, registered by name under `:deploy_platforms` (`fly`, `vercel`, `mobile`, `releases`). Any other name is untracked (`Deploys.tracked?/1`).
- `Workers.CheckDeployTargets` asks each platform every 2 minutes and records a `Deploy` when what runs changed. `MarkDeployed` then asks the code host which merged PRs that commit contains. It sets them Deployed, and moves PRs back to Merged on a rollback. Everything after "this commit is live" is platform-neutral.
- A target can exist without being tracked: `tracked_since` is set by the first deploy with a commit, as mobile apps do. Until then its merged PRs count as deployed for deploy order, so nothing waits for them.
- Each organization's deploy checks and rereads run on its own queue, one job at a time (`Cadre.OrganizationQueues`), and each job may hold 50 MB.
- Setup is eight modules in slots, four across and two down, in two groups. A module's button opens its steps in a tray (`2026-12-24-setup-as-modules-design.md`).
- API keys belong to a person and open the whole API of their organization.
- Personal and code host traffic already arrive on the organization's own address, `https://<slug>.usecadre.app`.

## Goals

- A deploy on any host can tell Cadre which commit an app now runs, with one HTTP call.
- Everything Cadre does for a tracked app follows: Deployed, deploy order, rollbacks, activity, notifications, live checks.
- A token that leaks can do one thing only: report deploys of one app.

## Non-goals

- Accepting the webhook formats of other tools (Coolify, Render and so on). The call has Cadre's format.
- Environments. Cadre tracks production only, so only a production deploy makes the call.
- `cadre deploy` for these apps, and a Deploy button: Cadre doesn't know how they deploy.
- Failed or in-progress deploys, and who deployed: the call says only what is live now.
- Warning that a report is missing: Cadre can't tell a missed report from a day without a deploy *(my call)*.

**Failure even if it works:** a half-finished setup that blocks a project, or a wrong app marked Deployed without anyone noticing.

## Connecting an app

```text
cadre repo set shop --platform webhook --name api
cadre repo token shop --name api
```

- The platform is called `webhook`. `--name` is optional, and a repo's name is used without it, as for a releases app. A repo can have several webhook apps.
- It takes no settings and no account. It accepts `--status-url` and has no default one, so Cadre can also check that the app is up *(my call)*.
- **The token is made by its own command** *(my call)*. `repo set` is often run by an agent, and setting an app again, to change its status URL for example, must never break its deploys. So `repo set` prints no secret and ends by naming the token command, which the person runs in their own terminal.
- `cadre repo token` prints the token once, with the full call to add to the deploy. An app has one token. Running the command again says when the app last reported and asks for confirmation, then replaces the token, and the old one stops working at once *(my call)*.
- Any member can do both, as any member can connect a repo today *(my call)*. The token stops working when the person who made it, or last replaced it, leaves the organization or is removed (David, 2026-12-27), and when the app is removed. The app stays tracked, and another member makes a new token.

## The call

```text
curl --fail-with-body --retry 3 --max-time 30 \
  https://acme.usecadre.app/api/repositories/shop/apps/api/deploys \
  -H "Authorization: Bearer $CADRE_DEPLOY_TOKEN" \
  -d commit="$(git rev-parse HEAD)"
```

- **The commit is required.** The address names the repo and the app, and the token must belong to that app. This catches a token pasted into another app's deploy, which the commit alone can't catch when two apps share a repo.
- The body is form-encoded or JSON, with one field, `commit`: the full SHA, 40 hexadecimal characters, or 64 in a SHA-256 repo. It is lower-cased before it is compared or saved. Both are decoded after the token is checked, 10 KB at most, as `docs/organizations/request-sizes.md` asks *(my call)*.
- A former name of the app still works in the address (`AppNames.answers_to?/2`), so renaming an app breaks no deploy.
- `--fail-with-body` makes the deploy step fail and still prints Cadre's reason, which plain `--fail` hides. It needs curl 7.76 or later. So the step also goes red when Cadre is down for longer than the retries, although the app was deployed. That is wanted: a lost report should be seen, and running the call again repairs it. A team that prefers a green step can ignore the call's result *(my call)*.
- **A repo's deploys must run one at a time.** Two overlapping deploys can report in the wrong order, which reads as a rollback until the next deploy. The CLI's output and Setup's tray say so.

| Answer | When |
| --- | --- |
| `200 {"repo","app","commit","recorded":true}` | the report is saved |
| `200 {…,"recorded":false}` | the app's last deploy already has this commit, so a retry is harmless |
| `404 {"error":"not_found"}` | no organization has this address, as for the rest of the API |
| `401 {"error":"unauthorized"}` | the token is missing, unknown, replaced, or another organization's, as for API keys |
| `403 {"error":"wrong_app","message":"This token isn't for shop/api."}` | the token is valid, and the address names another app or one that doesn't exist: the answer never says which app it is for |
| `422 {"errors":[{"path":"commit","message"}]}` | the commit is missing, isn't a full SHA, or the code host doesn't know it |
| `429 {"error":"rate_limited"}` | more than 60 calls a minute from one address, or 10 a minute for one app *(my call)*; or an app's first report while no place or time is left to check its commit |
| `503 {"error":"code_host_unreachable"}` | the app has never reported, and the code host can't confirm the commit |

The checks run in this order: address limit, token, repo and app, app limit, the SHA's format, then the code host. The limit per app is needed because CI runners share addresses.

- **An unknown commit** is checked with the repo's code host before anything is saved. `Host.commit_included?/3` with the commit on both sides answers `{:error, :not_found}` for one it doesn't know, on GitHub, GitLab and Forgejo.
- **That check runs inside the request**, on a server that may be the organization's own, so it is bounded as a hand-linked pull request is *(my call)*:
  - `CadreWeb.ConcurrencyLimiter` holds the organization's `:link_syncs` place, the machine's one place for these checks, and one of the machine's two `:link_syncs` places. So an organization holds one place whatever it does, hand links always keep one, and sharing adds no memory to what the machine already allows.
  - It stops after 10 seconds, with a job's memory (`OrganizationQueues.limit_memory/0`). `Host.credentials/1` reads the host too, so it runs inside.
  - Each organization has 60 seconds of checking per 5 minutes, and so has the person who made it over all those they made, so nobody's slow servers can keep a place for good.
  - The settings are its own, under `config :cadre, :deploy_reports`, high in `config/test.exs` as those of `:link_syncs` are.
  - A commit equal to the app's last deploy isn't checked again.
- **When the code host can't be asked** (unreachable, refusing, not set up, too slow or too large an answer, no place or no time left in those limits, or a connection that doesn't cover the repo), what happens depends on the app *(my call)*:
  - An app that has reported before: the report is saved. Losing a real deploy is worse than keeping a commit that turns out unknown, and marking tries again on the next run.
  - An app's first report: it is refused and nothing is saved, with 429 and `retry-after` when only a place or time was missing, else with 503. `--retry` tries both again. Saving it would start tracking, and block later steps, in a repo whose PRs Cadre can't mark.
- `Host.credentials/1` also answers `{:error, :not_found}`, for a repo its connection doesn't cover. That means "can't be asked", not "unknown commit", so the two are told apart.
- A deploy token opens nothing else, and a personal API key is refused here with 401.

## What a report does

1. In one transaction, holding the app's row so two reports can't interleave: compare the commit with the app's last deploy, record a `Deploy` when it differs, set `tracked_since` if this is the first, stamp the app's `last_reported_at`, and enqueue marking for the repo when a deploy was recorded.
2. The deploy's `identifier` and `commit_sha` are the commit, and `deployed_at` is when Cadre received the call. It has no label and no author, so its activity line names nobody.
3. Marking runs for all the repo's tracked apps, as the 2-minute check does, in a job on the organization's own deploys queue (`OrganizationQueues.put_queue/3`, as `Reread` does). The request never waits for it. If it fails, or is ended for its time or its memory, the next check finishes it.
   - That queue runs one job at a time, so a report that arrives while a check runs is marked once that check ends.
   - A repo has at most one waiting job: unique among waiting states, never `executing`, so a report that arrives during a run gets its own.
   - The job stops after 25 minutes, as a check does, has one attempt, since the next check is its retry, and leaves out the daily recheck (`recheck?: false`).
   - A report can now record a deploy while a check marks the same repo, where only the queue's own jobs recorded deploys before. The plan traces that case in `MarkDeployed.Marking` and tests it: the earlier run must not mark the newer deploy, or read its PRs as rolled back.

What follows from this:

- **The last report received wins.** Reporting an older commit is a rollback: newer PRs move back to Merged and the activity line reads Rolled back.
- **Tracking starts at the first report.** `tracks_deploys?/0` is false for `webhook`, as for `mobile`. Before the first report, the app reads "Deploys not tracked" and blocks nothing. After it, merged PRs that aren't out yet block later steps, as for any tracked app.
- **The first report marks everything it contains,** as the first check of a new Fly app does.
- Reporting the last deploy's commit again records no deploy, but updates `last_reported_at`. That time is a new column on the target, so replacing the token keeps it. Only an accepted report (200) sets it: a deploy whose every call is refused must not look healthy.
- Two apps deployed together make two calls, each with its own token. When both arrive at once, the second is saved unchecked, since an organization checks one commit at a time.

## The token

- A new resource, `Cadre.Deploys.DeployToken`: its organization, its target (one token per target, deleted with it), the SHA-256 hash and when it was made. It also holds the membership of who made or last replaced it, and goes with that membership. The plain token is never stored or logged.
- The token is random, 32 bytes, with a prefix of its own, so a secret scanner and a person can tell it from an API key.
- `POST /api/repositories/:name/apps/:app/deploy-token`, with a personal API key, makes the app's token and answers `201 {"token","url"}`. When the app has one, it answers `409 {"error":"token_exists","made_at","last_reported_at"}` and changes nothing, unless the body says `"replace": true`. So two people making a token at once can't silently break each other's. It answers `422` for an app on another platform.

## Places that assume an account or a platform to ask

- `DeployTarget.Preparations.Readable` keeps targets with an account, a store or a code host platform: it must keep `webhook` ones, or marking a repo that has several apps would miss one.
- `CheckDeployTargets.check_and_mark/2` sends targets with no account and no code host reading to `MapBuilds`, and calls `CheckLive` only for those with an account.
- `CheckLive` asks `Deploys.credential/1`, which has no clause for a target with no account.
- `Apps.app/2` decides from `adapter.tracks_deploys?/0` alone, so a webhook app would read not tracked even after its first report. It must ask `Deploys.tracked?/1`.
- `adapter.apps/1` must answer `[]`: two webhook apps of a repo are not the same platform app.
- `has_server?/0` must be true, for the status URL and the Deployed activity lines. That makes these calls reach the adapter, although `Platform` marks them optional: `default_status_url/2` from `SetTarget`, with no credential (it answers `:none`), `path_in_repo/1` from `Apps.deploy_app/3` (`nil`), and `health/2` from `CheckLive.health/1` (`:no_signal`). `Platform`'s moduledoc and the `tracks_deploys?/0` doc change with them.
- A `webhook` target recorded before this ships is named `webhook` and was never asked for a token. Check production for one before deploying.
- A team moving from a platform name Cadre can't read, such as `render`, ends with two targets unless it unsets the old one. `connect.md` says to unset it.

## Left to the builder

- Module and file names other than `DeployToken`, and the token's prefix.
- Whether `Platform` gains a callback for "is told, never asked", or the places above test for it another way. No platform name in an `if`.
- Which columns the CLI prints, within its existing style.
