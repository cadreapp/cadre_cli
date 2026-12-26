# Project owner 3: Starting a milestone claims it

> Tracked in Cadre as `project-owner/3`. Implement it with the `cadre:cadre` skill ("start milestone project-owner/3"), which plans it and links its pull request to the milestone.

The feature spec, `docs/superpowers/specs/2026-12-16-project-owner-design.md`, holds the whole design. Milestones 1 and 2 gave projects and milestones owners; this milestone makes starting a milestone with the cadre skill claim it, and warn when someone else owns it.

No screen: no designs.

## Delivers

`POST /api/projects/:slug/claim` and the "start it anyway" line in the Start anyway prompt (cadre); `cadre project claim` and owners in `cadre status` text (cadre_cli); the skill's "Check the owner" in "Start a milestone" (cadre_marketplace).

## Deployable alone

cadre first, since the CLI calls its new endpoint; then the CLI release; then the plugin, which needs that CLI version.

## Consumers

cadre_cli calls the endpoint; the cadre plugin calls the CLI.

## Code files

cadre: router, project API controller, claim action, `launch.ex`, docs. cadre_cli: `project.go`, `client.go`, `status.go`, help, README, tests. cadre_marketplace: `milestone.md`, `SKILL.md`, `plugin.json`, `marketplace.json`, `plugin_test.rb`.

## cadre: the claim

`POST /api/projects/:slug/claim`, body `{"milestone": n, "anyway": bool}`, for the key's person. In order:

1. Unknown or archived project, unknown or archived milestone: 404, as `cadre pr link` answers.
2. The milestone is done: nothing changes.
3. The milestone's owner is a member other than you, and either `anyway` is not true or the milestone is under way: the milestone keeps its owner (a milestone under way is shared, as when two people build its parts in two repos; going on never takes it from its owner). If nobody owns the project, it becomes yours.
4. Otherwise: the milestone is fixed to you, and if nobody owns the project, the project becomes yours.

History: "claimed" entries, one when the project is claimed through the milestone ("theo@colette.club took the project by starting milestone 2"), "took milestone 4 by starting it" when only the milestone changes person; none when nothing changes.

Answer: `{"slug", "milestone", "claimed": "project" | "milestone" | "nothing", "yours": bool, "under_way": bool, "project_owner": {"email", "since"} | null, "milestone_owner": {"email", "since"} | null}`. It never refuses on ownership; it checks and acts in one locked transaction, so two people claiming at once can't both be told they took it without being asked.

**Start anyway prompt.** The prompt the web's Start anyway opens (`lib/cadre_web/launch.ex`) gains one line, "I know <owner> owns it; start it anyway.", so the skill doesn't ask a second time.

## cadre_cli

- `cadre project claim <slug> --milestone <n> [--anyway]` prints, by the answer, with the project's slug as `project archive` does, since the answer holds no name:

  | Answer | Printed |
  |---|---|
  | `project`, `yours` | You own `<slug>` now. |
  | `project`, not `yours` | You own `<slug>` now. Then the owner's line below, on a line of its own. |
  | `milestone` | Milestone `<n>` of `<slug>` is yours now. |
  | `nothing`, `yours` | You already own milestone `<n>` of `<slug>`. |
  | not `yours`, `under_way` | `<email>` owns milestone `<n>` of `<slug>` since `<date>`; it's under way, so it stays theirs. |
  | not `yours`, not `under_way` | `<email>` owns milestone `<n>` of `<slug>` since `<date>`. |
  | the same, claimed with `--anyway`: it is done | `<email>` owns milestone `<n>` of `<slug>` since `<date>`; it's done, so it stays theirs. |
  | not `yours`, no `milestone_owner`: it is done | Milestone `<n>` of `<slug>` is done, and nobody owns it. |

  `<date>` is written as `cadre status` writes a deploy's, `Dec 24` in UTC. It exits 0 whoever owns the milestone. `--json` prints the server's answer. `No project <slug> on <server>.` and `No milestone <slug>/<n> on <server>.` as `pr link` prints them. Help, README and help tests follow.
- `cadre status <slug>`'s text output names the project's owner, and a milestone's own owner when that is another person than the project's, or nobody. A project nobody owns gets no line of its own; a milestone of it that someone owns still does.
- Released as the next minor version.

## cadre_marketplace: the skill

`plugins/cadre/skills/cadre/milestone.md`, "Start a milestone" step 1 gains "Check the owner", after the design check and before the spec pull. It is part of "Start a milestone", so a feature spec's increment started from "Track a milestone's implementation" runs it too; it is not part of "Check the design", which "Track" also runs on its own.

- A milestone that is done skips the check: a claim changes nothing there. So does one whose check is done in this session.
- Run `cadre project claim <slug> --milestone <n> --json`, and tell the person what `claimed` took: "You own <name> now." or "Milestone <n> of <name> is yours now."
- `yours`, or no `milestone_owner`: carry on.
- Not `yours`, `under_way`: tell the person "<email> owns milestone <n> and it's under way. You can work on it with them; it stays theirs. Say go on to carry on." and stop until they say so (or carry on at once when the person was warned). No second claim.
- Not `yours`, not `under_way`: when the person was warned, claim again with `--anyway`. Otherwise tell them "<email> owns <the project | milestone <n>> since <date>. Starting milestone <n> means you'll both be working on it. Say go on to start anyway: milestone <n> becomes yours." and stop until they say so; then claim with `--anyway`. When it still isn't theirs, as when it was started meanwhile, say "Milestone <n> stays <email>'s." and carry on.
- The person was warned when the launch prompt starts this milestone and its third line is exactly "I know <email> owns it; start it anyway.", `<email>` being the `milestone_owner`'s. A title or a spec can quote it anywhere else, which counts for nothing.
- The minimum CLI version in SKILL.md rises to the release that has `project claim`; plugin version bump with its test.
