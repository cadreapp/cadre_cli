# Skills and issues 1: The skills of a milestone are recorded on the laptop

> Tracked in Cadre as `skills-and-issues/1`. Implement it with the `cadre:cadre` skill ("start milestone skills-and-issues/1"), which plans it and links its pull request to the milestone.

From the whole design, `docs/superpowers/specs/2026-12-29-skills-and-issues-design.md` in the cadre repo. "Increment 1" there is this milestone.

## This milestone

- **Delivers:** `cadre skills seen` prints, for the branch's milestone, the skills loaded, when, in which version and from which commit, whether in time, and what its reviews said. Nothing is sent.
- **The trial:** 5 real milestones built on a laptop, then David decides whether to go on. The bar proposed: `track` and `skills review` each run on at least 4 of the 5, and no skill under a wrong milestone, checked by David against what `seen` prints. A subagent moved to another worktree is counted, not a failure. The trial's files are kept 90 days, apart from the outbox increment 2 adds.
- **Deployable alone:** yes. Cadre doesn't change: `track` uses the status endpoint that exists.
- **Consumers:** cadre_marketplace needs the new CLI, so the CLI ships first. With an older CLI the hooks do nothing.
- **Code files:**
  - cadre_cli, 9: `internal/cli/skills.go` (new), `internal/cli/skills_report.go` (new), `internal/cli/run.go`, `internal/cli/help_commands.go`, `internal/cli/help.go`, `internal/outbox/outbox.go` (new), `internal/hook/claude.go` (new), `internal/hook/skill.go` (new, the version and fingerprint), `internal/git/git.go`
  - cadre_marketplace, 7: `plugins/cadre/hooks/hooks.json` (new), `plugins/cadre/skills/cadre/milestone.md`, `plugins/cadre/skills/cadre/SKILL.md` (the lowest CLI version), `plugins/engineering-review/skills/review-companion/SKILL.md`, both `plugin.json`, and `.claude-plugin/marketplace.json`
- **Plan:** `docs/superpowers/plans/2026-12-29-skills-and-issues-1.md` in the cadre repo. In this increment only, a review names its milestone from the pull request's `Cadre:` line, and the laptop's files also hold the exact time and the conversation's id. Neither is ever sent.

## Saying which milestone a branch is for

`cadre skills track <slug>/<n>` checks with Cadre's status endpoint, which lists the steps pull requests added too, that the milestone exists and that this checkout's repo is one of its repos, then writes `<organization>/<slug>/<n>` as `branch.<branch>.cadreMilestone` in the repo's git config. Every worktree sees it, it follows a renamed branch, and it goes when the branch is deleted (tested).

- The `cadre` skill runs it in "Start a milestone", once the branch exists, and again in "Track a milestone's implementation", so a fresh cloud container has it too.
- It refuses on the default branch and on a detached checkout.
- Run again with another milestone, it replaces the first.

## When a skill loads

Two hooks in the `cadre` plugin: `PostToolUse` on `Skill`, for the agent and its subagents, and `UserPromptExpansion`, for a skill a person types. Both run `cadre skills record --agent claude`, which reads the hook's JSON.

1. With no milestone on the branch of the hook's `cwd`, it writes nothing.
2. It keeps only skills others on the team can have: a plugin's (`plugin:skill`), or one committed in the repo. A personal skill is never written down.
3. It writes one file, 0600, in an outbox under the CLI's config folder: organization, milestone, repo, agent, skill, version, fingerprint, where the version comes from, the day, whether a subagent loaded it, and whether the branch already had code changes.

It makes no network call. Starting `cadre` takes about 2 ms.

**Version and fingerprint.** Hooks give only a skill's name. `cadre` finds the folder, from Claude Code's `installed_plugins.json` for a plugin or from the repo for a committed skill, and keeps the plugin's marketplace and version, and a hash of the skill's files. When it can't find the folder both are blank, and the use still counts. The hash is what tells two versions apart: a plugin's version can change while the skill doesn't. A plugin's skill is one skill per marketplace, and a committed skill is one skill per repo, so two that share a name never merge.

**Where the version comes from.** `cadre` also keeps the git repository, folder and commit the plugin was installed from. `installed_plugins.json` has the commit, and the marketplace's catalog has the repository. Without the commit an old version can be named but never installed again, so this is recorded from the first day, long before Library uses it.

**In time.** When a skill loads, `cadre` asks git whether the branch already differs from the default branch in anything but `docs/`. A skill first seen after that came late: it can't have shaped the code before it.

**Never in the way.** The hook's command always exits 0, prints nothing and has a 5 second limit. This matters: an older `cadre` answers an unknown command with exit 2, which Claude Code can take as "block this".

## Was the skill followed?

Loading a skill proves little. What shows it was used is the finished code, read against the skill's rules by someone who didn't write it. `review-companion` already does this: it loads each skill the change calls for, and its report lists the files each was checked against and the findings.

It now ends with `cadre skills review`, one entry per skill its report lists:

| Verdict | When |
|---|---|
| `followed` | the skill's rules apply to the change, and no finding that counts breaks one |
| `broken` | a finding that counts breaks one of its rules; the finding becomes an issue |
| `nothing to apply it to` | the change has nothing the skill covers |

- A finding counts when it is confirmed, isn't a question, and the change caused it. A problem that was there before the change doesn't count.
- A `broken` entry names each rule broken: its number when the skill numbers its rules, otherwise its heading, and the rule in a few words. That is what lets the page count a rule across versions. A skill that renumbers its rules breaks the count for them, and the page can't tell.
- Each entry also gives how many files the skill was checked against, so the page can say how it was used: "applied to 6 files, 1 rule broken".
- It is a judgment, and reads "The review says". A `followed` without the skill having been seen is kept as it is: the code can be right without the skill.
- The review names its target: a pull request's address, or, before there is one, the branch `track` was run on. A review of someone else's pull request so counts on their milestone.
- The fingerprint is the reviewer's copy of the skill.

A session often reviews and then fixes, and no hook marks where the review ends. So once `review-companion` has loaded in a conversation, what is seen there, its subagents included, is kept with the mark "after a review started" and shown apart. It never counts as in time.

## What isn't proven yet

Increment 1 answers these before anything is built on them. During the trial only, `cadre skills seen --check` also reads the session's transcript on the laptop and lists skills the hooks missed; it isn't kept after.

- How often agents really run `track` and `review`. This is what the whole design rests on.
- Hooks in interactive sessions: resume, fork, `/clear` and compaction. So far only `claude -p` was tested.
- Whether a detached send finishes before a cloud container freezes. Increment 1 sends nothing, so it tests this with a file written late.
- A subagent that moves to another milestone's worktree is recorded under its parent's branch. No complete fix is known; those rows are marked as a subagent's.

## Other agents

The hook's reader is chosen by `--agent`, and nothing else in the CLI or on the server knows Claude's format. From Codex's source, read on 2026-12-29: its hooks carry the same fields, it has no "skill loaded" event, and it notices skill use from the shell command that reads `SKILL.md`. A skill the person names is put into the conversation directly, which may not reach a hook. `agy` wasn't checked: its documentation couldn't be opened.
