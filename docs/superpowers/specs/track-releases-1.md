# Track releases 1: Releases on GitHub are tracked

> Tracked in Cadre as `track-releases/1`. Implement it with the `cadre:cadre` skill ("start milestone track-releases/1"), which plans it and links its pull request to the milestone.

Feature spec: `docs/superpowers/specs/2026-12-14-track-releases-design.md` in cadre.

## This milestone

- **Delivers:** `cadre repo set <repo> --platform releases` on a GitHub repo makes Cadre track its newest release: its PRs read Deployed once a release holds them, later steps wait for them, and the app gets no Deploy button. cadre_cli is connected this way once it deploys, and `cadre deploy cadre_cli` says its releases come from its own CI.
- **Deployable alone:** a new platform name; no target uses `releases` yet, so nothing changes for other repos. A `releases` target on GitLab or Forgejo is refused at set time, since only GitHub exports `releases/2`. Each deploy already records its tag in `build_label`, unshown until increment 2. No column dropped or renamed. A rollback leaves `releases` targets untracked, as any platform Cadre can't read, and loses no data.
- **Consumers:** cadre deploys first. cadre_cli's `cadre deploy` message follows, working with either cadre. cadre_marketplace's `connect.md` follows cadre, since it tells agents to use `--platform releases`.
- **Code files:** ~17. cadre (~16): `lib/cadre/deploys/platforms/releases.ex` (new), `lib/cadre/deploys/check_releases.ex` (new), `config/config.exs`, `lib/cadre/deploys/platform.ex`, `lib/cadre/deploys/workers/check_deploy_targets.ex`, `lib/cadre/deploys/deploy_target.ex`, `lib/cadre/deploys/set_target.ex`, `lib/cadre/deploys/add_account.ex`, `lib/cadre/source_control/host.ex`, `lib/cadre/source_control/hosts/github.ex`, `lib/cadre/source_control/hosts/github/client.ex`, `lib/cadre/deploys/launch.ex`, `lib/cadre_web/controllers/api/repository_controller.ex`, `lib/cadre/deploys/release_queue.ex`, `lib/cadre/deploys.ex`. cadre_cli (1): `internal/cli/deploy.go`. cadre_marketplace: docs only. Above 10 because tracking a platform with no account touches every place that assumes one; any smaller cut can't deploy and track anything.

## Why

David wants to know when a milestone's cadre_cli step has been released, and in which version. cadre_cli ships as releases on GitHub (goreleaser tags `v*` and publishes the binaries); it has no server, so it has no app in Cadre, and a release Cadre can't read would only be recorded as "Deploys not tracked". Its merged PRs stay Merged forever, and a milestone with a cadre_cli step never reads Deployed.

## The platform

- Name `releases`, label "Releases" *(my call: it isn't GitHub-only, so not `github-releases`)*. Registered in `:deploy_platforms`. Settings are empty. The target takes the repo's name by default (`Platform.default_name/3`), as a mobile app does: cadre_cli's app is `cadre_cli` *(my call)*. `apps/1` answers one fixed value (such as `["releases"]`) so a repo can't hold two `releases` targets.
- Connecting is `cadre repo set <repo> --platform releases`. cadre_cli has no app in Cadre yet, so it is connected once increment 1 deploys, with nothing to remove first.
- `tracks_deploys?` true; `has_server?` false (no status URL, no "no status URL" suffix); `health` `:no_signal`; `requires_name?` false. `SetTarget`'s server message must not call it "a mobile app" (`set_target.ex:495-496`).
- **No account.** The account callbacks (`validate_settings`, `check_account`, `account_platforms`) don't fit an account-less platform. `SetTarget` gets an account-less path for it instead of `find_account`'s `:not_connected` (`set_target.ex:549-581`), and `AddAccount` refuses an account on `releases` (`add_account.ex:66`). The builder chooses whether those callbacks become optional or the adapter answers them trivially.
- **Reads through the code host, in its own check** *(my call, as mobile has its own path)*. A new module (for example `Cadre.Deploys.CheckReleases`) reads the repo's code host credentials and records the deploy; `CheckDeployTargets` routes `releases` targets to it as a third kind, beside account targets and mobile. `Deploys.credential/1`, `CheckTarget` and the `Platform.current_deploy/2` type stay as they are. Both readable reads of `DeployTarget`, `:readable` and `:of_repository_readable` (`deploy_target.ex:202-224`, used by `mark_deployed.ex:204` and `check_live.ex:241`), include a `releases` target whose repo's code host connection is set up.
- **When the code host refuses or can't be reached**, the check logs it and keeps the last recorded release, as `MarkDeployed` does when the code host fails *(my call: no new refusal column or banner)*.
- **No Deploy button.** "Deploys with cadre" is today `tracks_deploys?` (`platform.ex:200-206`). It becomes "the adapter exports `deploy_command/3`", used by the Deploy button (`launch.ex:238-239`), the CLI's `next-deploy` list (`repository_controller.ex:342-343`) and the release queue (`release_queue.ex:785-790`).

## Reading releases

- A new optional `Host` callback, `releases(Credentials.t(), limit)`, answers the host's published releases that aren't drafts or pre-releases, newest first, each with its tag name, its commit SHA, when it was published and its author when the host says, or the host's usual errors. Each host resolves the tag's commit its own way (an annotated tag is peeled). *(Builder settles the limit; 20 is plenty.)*
  - GitHub: `GET /repos/{full_name}/releases` filtered on `draft`/`prerelease`, the tag's commit through its tag ref.
  - Forgejo: `GET /repos/{owner}/{repo}/releases?draft=false&pre-release=false`.
  - GitLab: `GET /projects/:id/releases?order_by=released_at&sort=desc`, dropping `upcoming_release` and any tag with a semver pre-release suffix (`v1.2.0-rc.1`) *(my call: GitLab has no pre-release flag)*.
  - Any tag name counts *(my call: no `v*` filter)*.
- A host whose adapter doesn't export `releases/2` can't take a `releases` target: `SetTarget` refuses it at set time with "cadre can't read releases on <host> yet" *(Fable's suggestion: optional callback checked with `function_exported?`, as `check_target.ex:82-85` does)*.
- **The live commit** is the newest release's commit. A new newest release is recorded as a new `Deploy` whose identifier is the tag, whose `commit_sha` is its commit and whose `build_label` is its tag. Its `deployed_by` is the release's author. No release yet means nothing to record. A release re-created on the same tag must be recorded as new when its commit changes.
- A deleted or demoted release makes an older one newest: its PRs move back to Merged through the existing rollback path. So does a hotfix release cut from an older branch, whose commit lacks newer PRs. Both are intended.

## Deploy order (David, 2026-12-14)

Once a repo has a tracked `releases` app, `Projects.Progress` treats its merged-but-unreleased PRs as not deployed, as for any tracked app, so later steps read Blocked until the release is out. No change to `Progress` is needed for that. **Rollout note:** connecting cadre_cli can turn in-flight milestones Blocked where a cadre_cli PR is merged but in no release yet. That is intended.

## Consumers

- **cadre_cli** (Go). `cadre repo set --platform releases` and `cadre repo show` need no change: the platform name passes through, and `displayName` gives "Releases". `cadre deploy cadre_cli` today falls through to the Fly checks (`internal/cli/deploy.go:96-112`); it should say the repo's releases are published by its own CI, as it already says for a mobile app's stores. That works against either version of cadre, so it deploys after cadre in any order.
- **cadre_marketplace** (plugin, docs only). `plugins/cadre/skills/cadre/connect.md` line 78 says every host other than Fly or Vercel is untracked. It gains `--platform releases` for a repo that ships as releases on its code host, and the refusal "cadre can't read releases on <host> yet" while only GitHub is read. Its tests (`plugins/cadre/test/plugin_test.rb`) pin that text. It deploys after cadre, since it tells agents to use a platform cadre must already know.

## Left to the builder

- The exact words of the release queue hint, the deploy help part and the refusals, within the Cadre tokens and `<.button>` rules, matching the canvas boards drawn for this project.
- Whether the account callbacks become optional or the adapter answers them trivially.
- The `releases/2` limit and how each host pages.
