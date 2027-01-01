# The skills of a milestone are recorded on the laptop, in cadre_cli: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans or superpowers:subagent-driven-development to implement this plan task by task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Tracked in Cadre as `skills-and-issues/1`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: skills-and-issues/1`.

**Goal:** `cadre skills seen` prints which skills a milestone's agents loaded, in which version, whether in time, and what its reviews said.

**Architecture:** `cadre skills track` ties a branch to a milestone in git config. A Claude Code hook runs `cadre skills record`, which writes one local file per load, and a review runs `cadre skills review`, which writes its verdicts the same way. `seen` reads those files. Nothing is sent to Cadre, and Cadre doesn't change.

**Tech stack:** Go 1.27, the standard library.

**Spec:** [skills-and-issues-1.md](../specs/skills-and-issues-1.md). This plan starts from the one David approved on 29 December, in the cadre repo on `claude/youthful-pascal-rb5e15`. It keeps this repo's part alone, and changes what "Checked on 31 December" found wrong.

**Size:** 13 code files, one pull request. It ships as v0.36.0, since v0.35.0 is out. cadre_marketplace's hooks come after, in their own pull request, with 0.36.0 as the lowest CLI version.

## Global constraints

- `record` can never get in the way: exit 0 and nothing on stdout or stderr, whatever happens.
- `record` and `seen` make no network call and load no login. `track`, and `review` when it is given a milestone, read the project's status.
- With no milestone on the branch of the hook's `cwd`, nothing is written. The milestone is never guessed.
- **A blank is honest, a guess isn't:** a version, commit or fingerprint cadre can't be sure of stays blank, and the use still counts.
- A personal skill is never written down, and neither is a prompt, an argument or any code.
- Files are 0600 in a 0700 folder, and deleted after 90 days.
- Text from a hook, a file or a server is printed through `printable`.
- Before each commit: `gofmt -l .` empty, `go vet ./...`, `go test ./...` green. Help stays within 80 columns.

## Checked on 31 December

With Claude Code 2.1.358, on this Mac and with a made-up plugin in a scratch configuration.

| Found | So |
|---|---|
| With a plugin installed for the user and for the project, the **first row in `installed_plugins.json` that applies** is loaded. The approved plan took the project's first: here it would have recorded cadre 0.45.0 while 0.53.2 ran | rows are read in file order |
| A worktree with no row of its own loads the main checkout's row | that row is the fallback |
| A plugin updates itself while a session runs, and the session keeps the old one. Claude Code marks what a process loaded: `<plugin>/<version>/.in_use/<pid>` | a folder marked by the session's process, `CLAUDE_PID`, wins over any row |
| A skill's prefix is the `name` in the plugin's `plugin.json`, not the name it is installed under: `golang-backend-skills:go-implement` is `go-backend-skills@…` | the prefix is compared with the manifest's name, or the installed name when there is no manifest |
| A manifest's `skills` can list folders, as `./skills/engineering/tdd` | those are looked in too |
| A plugin of `anthropic-plugin-directory` is in no catalog on disk; its row has `directoryRepositoryKey`, `github.com/<owner>/<repo>#<folder>` | read for the repository |
| Over 90 catalog entries have the source `git-subdir`, with `url` and `path` | read too |
| From a marketplace that is a folder on this computer, a plugin runs from that folder, not from the installed copy | version, commit and fingerprint stay blank |
| A personal skill wins over a committed one of the same name (`command_source` is `userSettings`) | as planned |
| An agent's hook input names its kind, `agent_type`: `engineering-review:review-companion`. An agent whose file lists a skill has it from the start, with no call | the review's agents mark what they load, and a skill an agent starts with isn't recorded |
| Some rows' `gitCommitSha` is a commit's first 12 characters, then zeros and digits that are no commit's | the 12 characters are kept |
| `UserPromptExpansion` gives `session_id`, `cwd`, `expansion_type` `slash_command`, `command_name` and `command_source` | as planned |
| Transcripts take 15 GB here, 7.7 GB under names starting as cadre's does. Each call is there twice, once as `api-request-blob` | `--check` reads only this repo's folders and files changed since the branch was made, and `assistant` lines |

## Decisions

| Question | Decision |
|---|---|
| How does a review name its milestone? | `cadre skills review <slug>/<n>`; with none given, the current branch's |
| What time is kept? | the exact time, on the laptop only. `seen` shows it in the computer's zone, as `Dec 29 14:02` |
| How is "after a review started" known? | an earlier `engineering-review:review-companion` load with the same conversation id, which subagents share, or a load by one of that plugin's agents |
| Which branch is the default one? | `origin/HEAD`, else `origin/main`, else `origin/master` |
| How is a repository written? | as an address, whatever the source: `https://github.com/a/b` |
| Which repo is recorded? | the last part of origin's path, in lower case, as Cadre names repos |
| What does `review` do with a skill that is personal or built in? | leaves it out, and says so |

## Review focus

1. The person's git has uncommitted or untracked code: a skill loaded then is late, though the branch has no commit. Task 1.
2. Two agents load skills in the same instant: two files, both whole. Task 2.
3. A file is damaged or from a newer `cadre`: `seen` skips it, says how many it skipped, and prints the rest. Task 2.
4. A plugin was updated after the session started: the version that ran, not the one installed now. Task 3.
5. A skill's folder is a link, as `.claude/skills/x` is to `.agents/skills/x`: same fingerprint as the real folder. Task 3.

## Files

| File | Holds |
|---|---|
| `internal/git/git.go` | the branch's milestone, the default branch, whether code changed, a folder's last commit |
| `internal/outbox/outbox.go` (new) | the recorded files: write, read, prune |
| `internal/hook/claude.go` (new) | reading Claude Code's hook JSON |
| `internal/hook/skill.go` (new) | a skill's folder, fingerprint and origin, for plugins and committed skills |
| `internal/hook/plugin.go` (new) | which installed plugin a prefix means, and its source |
| `internal/cli/skills.go` (new) | the dispatch, `track` |
| `internal/cli/skills_record.go` (new) | `record` |
| `internal/cli/skills_review.go` (new) | `review` |
| `internal/cli/skills_report.go` (new) | `seen` |
| `internal/cli/skills_check.go` (new) | `seen --check`, for the trial only, so increment 2 deletes one file |
| `internal/cli/run.go`, `internal/cli/help_commands.go` | the command and its help |
| `internal/cli/checkout_link.go` | `cadre link`, on the helper for a checkout that it now shares |
| `README.md`, tests | |

Every task loads `superpowers:test-driven-development`, `golang-backend-skills:go-implement`, `golang-backend-skills:go-idiomatic`, `golang-backend-skills:go-testing`, `engineering-review:engineering-principles` and `engineering-review:break-check`, and those it names. In each, the tests come first and are seen to fail. It ends with the checks, the break check on its lines, and its commit.

---

### Task 1: a branch knows its milestone

**Skills:** also `golang-backend-skills:go-integration-testing`, `golang-backend-skills:go-integrations`, `design:ux-copy`.

**Files:** create `internal/cli/skills.go`, `internal/cli/skills_test.go`; modify `internal/git/git.go`, `internal/cli/run.go`, `internal/cli/help_commands.go`, `README.md`; test `internal/git/git_test.go`, `internal/cli/help_test.go`.

**Produces:**

```go
// internal/git
func OpenAt(ctx context.Context, dir string) (Checkout, error)
func (c Checkout) DefaultBranch(ctx context.Context) (string, error)            // "main", or "" when none is found
func (c Checkout) Milestone(ctx context.Context, branch string) (string, error) // "" when unset
func (c Checkout) SetMilestone(ctx context.Context, branch, milestone string) error
func (c Checkout) BranchCreated(ctx context.Context, branch string) (time.Time, error) // by its reflog, zero when it has none
func (c Checkout) CodeChanged(ctx context.Context, branch string) (bool, error) // an error when git can't tell
// internal/cli
type milestoneRef struct{ Organization, Slug string; Number int }
func parseMilestoneRef(text string) (milestoneRef, bool) // "<organization>/<slug>/<n>"
```

- [x] **Git tests,** on real temporary repositories: `SetMilestone` then `Milestone` gives `colette/wish-reminders/3`, also from a linked worktree, on a branch named `a.b/c`, and after `git branch -m`; after `git branch -D` it is `""`. `DefaultBranch` for each of its three cases, and `""` with none.
- [x] `CodeChanged` is false on a new branch and with changes only under `docs/`; true for each of a commit, an unstaged edit, a staged edit and an untracked file outside `docs/`. An ignored file doesn't count, nor does a commit only on the default branch. It is an error with no default branch, on top of another unmerged branch, and with only changes older than the branch.
- [x] Implement. The key is `branch.<branch>.cadreMilestone`, in the repo's shared config. `CodeChanged` asks for the files of each commit made on the branch, by its reflog, `-- . ':(exclude)docs'` from the top level, then `git status` with the same paths, then compares the merge base with `origin/<default>` to HEAD for commits that aren't its own. None takes the index.
- [x] **Command tests,** `cadre skills track wish-reminders/3` with the harness's server. Nothing is written on any failure:

  | Case | Exit | Text |
  |---|---|---|
  | the repo is one of its steps | 0 | `Tracking wish-reminders/3 on wish-reminders-3.` |
  | run again with another milestone | 0 | the new one replaces it |
  | on the default branch | 1 | `main is the default branch. Run cadre skills track on the milestone's branch.` |
  | detached | 1 | `No branch is checked out. Run cadre skills track on the milestone's branch.` |
  | not a checkout, or no origin | 1 | `This folder isn't a checkout with an origin. Run cadre skills track in one.` |
  | no such project, no such milestone | 1 | the existing `projectNotFound` and `milestoneNotFound` lines |
  | another repo | 1 | `billing isn't one of wish-reminders/3's repos: api, web.` |
  | `wish-reminders`, or nothing | 2 | the usage of `skills track` |

  With `--json`: `{"organization":"colette","project":"wish-reminders","milestone":3,"branch":"wish-reminders-3"}`. A repo matches a step when a name from `RepositoryNames` equals the step's `repo` or ends with `/` and it, whatever the case.
- [x] Implement `runSkills`, dispatched by `case "skills"` as `runPr` is. Help group `{"skills", "Record the skills a milestone's agents use"}`, a page and a README row for `track`.
- [x] Commit `feat: a branch can be tied to its milestone`.

### Task 2: the folder of recorded files

**Skills:** also `golang-backend-skills:go-design`, `golang-backend-skills:go-security`, `golang-backend-skills:go-concurrency`.

**Files:** create `internal/outbox/outbox.go`, `internal/outbox/outbox_test.go`.

**Produces:**

```go
type Entry struct {
	Format       int       `json:"format"` // 1
	Kind         string    `json:"kind"`   // "seen" or "reviewed"
	At           time.Time `json:"at"`
	Organization string    `json:"organization"`
	Project      string    `json:"project"`
	Milestone    int       `json:"milestone"`
	Repo         string    `json:"repo"`
	Branch       string    `json:"branch"`
	Agent        string    `json:"agent"` // "claude"
	Skill        Skill     `json:"skill"`
	Subagent     bool      `json:"subagent"`
	Typed        bool      `json:"typed"`
	CodeBefore   *bool     `json:"code_before"` // nil: git couldn't tell
	AfterReview  bool      `json:"after_review"`
	Conversation string    `json:"conversation"`
	Call         string    `json:"call"`              // the tool call's id, "" when typed
	Verdict      string    `json:"verdict,omitempty"` // "followed", "broken" or "nothing"
	Files        int       `json:"files,omitempty"`
	Rules        []Rule    `json:"rules,omitempty"`
}
type Skill struct {
	Name        string `json:"name"`        // as the agent names it: "plugin:skill", or "skill" when committed
	Marketplace string `json:"marketplace"` // "" for a committed skill
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
	Repository  string `json:"repository"`
	Folder      string `json:"folder"`
	Commit      string `json:"commit"`
}
type Rule struct {
	Rule  string `json:"rule"`  // "#21", or its heading
	About string `json:"about"` // a few words
}
func Dir(getenv func(string) string) (string, error) // "skills" beside config.json
func Write(dir string, e Entry) error
func Read(ctx context.Context, dir string) (entries []Entry, skipped int, err error) // oldest first
func Prune(dir string, before time.Time) error
```

- [x] **Tests:** the folder is 0700 and the file 0600; an entry reads back equal; 50 `Write` calls at once give 50 whole entries; a cut-off file and one with `"format": 2` are skipped and counted; a missing folder reads as no entry; `Prune` removes an entry one second older than the limit, keeps one at the limit, and leaves files it didn't write.
- [x] Implement, writing to a temporary file then renaming, as `config.Save` does. Names are `<UTC time in nanoseconds>-<random>.json`; `Prune` reads the time from the name.
- [x] Commit `feat: keep what an agent loaded in a local folder`.

### Task 3: which skill, which version

**Skills:** also `golang-backend-skills:go-security`, `golang-backend-skills:go-design`.

**Files:** create `internal/hook/claude.go`, `internal/hook/plugin.go`, `internal/hook/skill.go` and their tests, with fixtures in `internal/hook/testdata/`; modify `internal/git/git.go`.

**Produces:**

```go
type Load struct {
	Dir, Name, Conversation, Call string
	Subagent, Typed               bool
}
func Claude(input io.Reader) (Load, bool) // false: not a skill load, or not readable
type Finder struct {
	ClaudeDir  string // CLAUDE_CONFIG_DIR, else ~/.claude
	ProjectDir string // CLAUDE_PROJECT_DIR, else the checkout's top level
	Checkout   git.Checkout
	Process    string // CLAUDE_PID, the session's process
}
func (f Finder) Find(ctx context.Context, name string) (outbox.Skill, bool) // false: a personal or built-in skill
// internal/git
func (c Checkout) LastCommit(ctx context.Context, folder string) (string, error) // "" when it has uncommitted changes
```

- [x] **Capture first.** Save a real `PostToolUse` input as a fixture, from the agent and from a subagent: in a scratch project, a hook that writes its stdin to a file, and one `claude -p` on Haiku. Paths and ids are replaced.
- [x] **Reader tests:** `PostToolUse` with `tool_name` `Skill` gives `tool_input.skill`, `cwd`, `session_id` and `tool_use_id`; `agent_id` makes it a subagent's. `UserPromptExpansion` gives `command_name` and `Typed`, only when `command_source` is `plugin` or `projectSettings`. False for another tool, `expansion_type` `mcp_prompt`, a `tool_response` with `success` false, bad JSON, and input over 1 MB.
- [x] **Which plugin,** with a made-up Claude folder, one test per row:

  | Case | Gives |
  |---|---|
  | the user's row, then the project's, then the reverse order | the first in the file |
  | only another project's row | the name alone |
  | no row for this worktree, one for the main checkout | the main checkout's |
  | `.in_use/<pid>` of a parent process in a folder older than the row's | that folder's version; its commit from the row with that folder that applies, else from the others when they agree, else blank |
  | such a mark in two folders | version, commit and fingerprint blank |
  | the manifest's name differs from the installed one | found by the manifest's |
  | no manifest | found by the installed name |
  | the same name from two marketplaces, one marked in use | that one; with none marked, the name alone |
  | not installed for any project | false |

- [x] **Its source,** `Commit` being the row's `gitCommitSha`:

  | Source | Repository | Folder |
  |---|---|---|
  | `"./plugins/cadre"` in the catalog | the marketplace's own, from `known_marketplaces.json` | `plugins/cadre/skills/<skill>` |
  | `"./"` | the marketplace's own | `skills/<skill>` |
  | `{"source": "github", "repo": "a/b"}` | `https://github.com/a/b` | `skills/<skill>` |
  | `{"source": "url", "url": "https://…"}` | the address, without a user name or password | `skills/<skill>` |
  | `{"source": "git-subdir", "url": …, "path": "skills"}` | the same | `skills/skills/<skill>` |
  | none, and `directoryRepositoryKey` `github.com/a/b#packages/x` | `https://github.com/a/b` | `packages/x/skills/<skill>` |
  | a marketplace that is a local folder | blank, with version, commit and fingerprint | blank |
  | anything else | blank | blank |

  `<skill>` is under the folder the manifest's `skills` names, when it names one. A plugin's command, which has no skill folder, keeps the version and commit, with a blank fingerprint and folder.
- [x] **Committed tests:** `ash-framework` in `.claude/skills/`, tracked by git, returns true with the repo's address, the real folder and the last commit that touched it. The commit is blank when the folder has uncommitted changes. `apps/web:deploy` is looked for in `apps/web/.claude/skills/deploy`. An untracked skill, one that a same-named personal skill hides, and a bare name found nowhere (`dataviz`) return false.
- [x] **Fingerprint tests:** SHA-256 over the folder's regular files in path order, each as path, NUL, length, NUL, content. It changes with a file's text or name, not with its date. The linked folder and the real one match; a link inside the folder counts by where it goes, and a linked `SKILL.md` leaves it blank; over 20 MB it is blank. A `<skill>` or a manifest path that leaves its folder is never opened.
- [x] Implement.
- [x] Commit `feat: find the version and commit of a skill Claude Code loaded`.

### Task 4: `record` and `review`

**Skills:** also `golang-backend-skills:go-integration-testing`, `golang-backend-skills:go-security`, `design:ux-copy`.

**Files:** modify `internal/cli/skills.go`, `internal/cli/help_commands.go`, `README.md`; test `internal/cli/skills_test.go`, `internal/cli/help_test.go`.

- [x] **`cadre skills record --agent claude` tests,** hook JSON on stdin, each with exit 0 and both outputs empty: a load on a tracked branch writes one entry with every field, its branch being the one at the hook's `cwd`. No entry for an untracked branch, a config value that isn't `<organization>/<slug>/<n>`, a personal skill, bad JSON, another `--agent`, no `--agent`, or a folder that can't be written. `CodeBefore` is nil when there is no default branch. A load after `engineering-review:review-companion` in the same conversation has `AfterReview`; that load itself, and one in another conversation, don't. An entry over 90 days old is gone after the next one.
- [x] Implement. Git and the fingerprint share a 3 second limit; past it their fields stay blank and the entry is still written. `record` has a help page that says the hook runs it.
- [x] **`cadre skills review [<slug>/<n>] --file <path>` tests,** the file being:

  ```json
  {"skills": [{"skill": "elixir-phoenix-conventions:elixir-phoenix-conventions", "verdict": "broken", "files": 6,
    "rules": [{"rule": "#21", "about": "Return the result of a call that can fail"}]}]}
  ```

  - The verdicts are `followed`, `broken` and `nothing to apply it to`, the last kept as `nothing`.
  - One `reviewed` entry per skill, `Recorded the review of 3 skills on wish-reminders/3.`, exit 0; with some left out, a second line: `Left out dataviz: only an installed plugin's skill, or one committed in this repo, is recorded.`
  - Given a milestone, it checks it as `track` does; with none it uses the branch's, with no network call.
  - Exit 1 and no entry at all for: no milestone (`This branch isn't tracked. Run cadre skills track <slug>/<n> first, or name the milestone.`), a verdict not in the three, `broken` with no rule, a rule with another verdict, a negative `files`, the same skill twice, no skill, over 100 skills, a rule or its words over 200 characters. The message names the skill at fault.
- [x] Implement, sharing Task 1's milestone and repo check. Help page and README row for `review`.
- [x] Commit `feat: record the skills loaded, and what a review says of them`.

### Task 5: `seen`

**Skills:** also `design:ux-copy`, `golang-backend-skills:go-performance`.

**Files:** create `internal/cli/skills_report.go`, `internal/cli/skills_check.go` and their tests; modify `internal/cli/skills.go`, `internal/cli/help_commands.go`, `internal/git/git.go`, `README.md`.

**Uses** `BranchCreated`, for the trial. `record` reads the same reflog, so that stays after it.

- [x] **Test,** the whole output for one milestone, `cadre skills seen [<slug>/<n>]`, in this checkout's repo:

  ```
  wish-reminders/3 in api

  elixir-phoenix-conventions:elixir-phoenix-conventions
    0.8.0 at b10ca93, first loaded Dec 29 14:02 by the agent, in time
    The review says rule #21 was broken: Return the result of a call that can fail
  ash-framework
    committed at 0a1b2c3, first loaded Dec 29 14:05 by you, in time
    Not reviewed yet
  elixir-phoenix-guide:oban-essentials
    2.6.1 at d602f03, first loaded Dec 29 15:10 by a subagent, late
    The review says it was followed, in 2 files
  engineering-review:break-check
    0.37.1 at 0e1044a, first loaded Dec 29 16:40 by the agent, after a review started
    The review says it had nothing to apply to
  ```

  Skills are in order of first load. Two fingerprints of one skill are two lines under its name. The newest verdict wins. A reviewed skill never loaded reads `Not seen loading`. Unknown timing reads `timing not known`, a blank version `version not known`.
- [x] **Tests:** nothing recorded gives `No skill recorded on wish-reminders/3 in api yet.`, exit 0; an untracked branch with no milestone given gives `review`'s line, exit 1; two organizations with the same milestone ask for `--org`; skipped files end the output with `2 files couldn't be read.`; `--json` prints that milestone's entries. The server is never called.
- [x] **`--check` tests,** with fixtures made from real transcript lines, their text removed: a call and its result, one that failed, one in `<session>/subagents/*.jsonl`, an `api-request-blob` copy, and a skill a person typed.
  - Read: `<ClaudeDir>/projects/<name>/**/*.jsonl`, `<name>` starting with the main checkout's or this one's path, every character but letters and digits turned to `-`; files changed since the branch was made.
  - An `assistant` line counts when its `gitBranch` is the branch and its `cwd` is in the main checkout or this one. A call whose id is in no entry is listed under `The hooks missed:` with its time, unless its result is an error or its skill is personal or built in. A typed skill, which has no id, is compared by conversation and skill.
  - With none missed: `The hooks missed nothing.` It takes a branch, so it is refused with a milestone.
- [x] Implement, reading transcripts line by line and parsing only lines that hold the branch's name. The file starts with `// Trial only: remove with increment 2.`
- [x] Commit `feat: cadre skills seen prints a milestone's skills`.

cadre_cli has no page under `docs/` but specs and plans, so there is no docs task: the README and the help are in the tasks above.

### Task 6: final review

**Skills:** `engineering-review:review-companion`, `security-audit:security-audit`, `superpowers:verification-before-completion`, and those of every task.

- [x] By hand, with the built `cadre` in this worktree, whose branch is this milestone's: `record` on the captured inputs, `review`, `seen` and `seen --check`, with `CADRE_CONFIG_DIR` in a scratch folder. `seen` shows cadre 0.53.2, not 0.45.0. Time `record` 20 times, under 200 ms each, and `seen --check` once.
- [ ] `track` by hand, against the real Cadre: not done, as a program built here can't reach the network on this Mac.
- [x] Fetch, rebase on `origin/main`, every check.
- [x] A review of the whole branch, by a reviewer who wrote none of it, with the review companion's checklist and its security layer. The companion itself ran only after the pull request was opened: see the rounds. Every finding is fixed, then only `git diff <last-reviewed-sha>..HEAD` is reviewed, its brief listing the earlier rulings, until a round is clean. Each round writes here the commit it reviewed up to and its rulings.
- [x] Break check, "Before the PR": `--uncovered <base>`, a break per branch listed. Stale proofs were made again from the breaks files, in copies of the tree, in place of `--stale --replay`. A test or fix it commits gets another round.

**Rounds:**

- Round 1, 118ada8. A security reader: a cloned repository can hold a folder laid out as a bare one, and git ran the programs its config names when a skill loaded there. Now such a folder is refused, for every command. A reviewer new to the code: 1 critical, 7 important and 8 minor findings, reproduced. The critical one: the hook could leave git's index locked. Fixed but for three, ruled out below.
- Round 2, a165eb0, the fixes alone: 2 important and 2 minor. A fix of round 1 made a merged branch without code read late; its timing is now not known. Fixed but for one, ruled out below.
- Round 3, fa56ce3, the fixes alone: clean, but for one unlikely case, ruled out below.
- The review companion, d4ce685, on [the pull request](https://github.com/cadreapp/cadre_cli/pull/51#issuecomment-8261382789), its passes by the session that wrote the code: 5 important, 3 minor and a question. A milestone started again under the same branch name read late from its first skill. All fixed but the question, F-09, which is David's to answer.
- Round 4, c2c30de, the companion's fixes alone, by the reviewer of rounds 1 to 3: 1 important, in a call as old as round 1. With git's `log.showSignature` on, a committed skill's commit held the signer's address. Fixed, and proven by its test.
- The review companion again, 7471bd2, the commits since its first report: no bug, a missing test and a stale line here, both fixed. F-09 is still open, as its F-03.
- The review companion a third time, 0b8b2e1, on [the whole pull request](https://github.com/cadreapp/cadre_cli/pull/51#issuecomment-8280310872), its passes by an agent that wrote none of it: 6 important, 8 minor and 2 questions. Loads by the review's own agents weren't marked, a stacked branch read late from its first skill, and each load read every file kept. All fixed but F-01 and F-16, which David decided, below.
- Round 5, a07b7d8, the fixes of that report alone, by the reviewer of rounds 1 to 4: 2 important and 3 minor. An edit carried from before the branch read late, and so did a branch made from `main`, then moved onto another. The branch's own commits now come from its reflog, which took the place of a memory of code in each entry.
- Round 6, b76a87d, that rework alone, by the same reviewer: 1 important and 2 minor. Amending the last commit of the branch below counted its code as the branch's own. Fixed; the other two are ruled on below.
- Round 7, the amend's fix alone: clean.
- The break check on the final code: 424 breaks, 424 caught; before the pull request, 345 of 345. Each time it dropped checks that did nothing, and filled the gaps in the tests.

**Decided by David** on 1 January, on the third report:

- The pull request stays whole (F-01).
- On a branch made from another unmerged one, the timing isn't known (F-03).
- A skill whose prefix no installed plugin has isn't recorded (F-15). The desktop app's own, such as `anthropic-skills:docx`, are among them.
- A review started on an untracked branch leaves no trace, as nothing is written there (F-16). A skill loaded later in that conversation, on a tracked branch, can read "in time".

**Rulings,** each with what it costs if it is wrong:

- `CLAUDE_PID` gives the session's process, not `ps`. Without it, the installed plugin's row tells.
- Once a session has marked any plugin as in use, one without a mark is recorded by its name alone: the desktop app runs its own copies. A version can be missing, never false.
- `__pycache__` and `.DS_Store` are left out of the fingerprint, and so is what git ignores in a committed skill. A change in those alone isn't seen.
- A link inside a skill's folder counts by where it goes. A linked `SKILL.md` leaves the fingerprint and the commit blank.
- A change older than the branch, or a deleted file, leaves the timing not known, where the report would have left an untracked one out: it can be code begun before the branch was made. A stray one costs the timing until it is moved, committed or ignored.
- The branch's own commits are the lines of its reflog that start with `commit`, `cherry-pick`, `revert` or `am`. What a merge, a reset or a rebase brought in is someone else's until such a line has code, and so is someone else's commit amended. An amend right after a rename or a rebase doesn't count either. `git merge --squash` then `git commit` can't be told from a commit of its own, and reads "late". On a branch whose reflog is gone, or that was fetched with code on it, the timing isn't known.
- Code written, seen by a load and then deleted or stashed uncommitted reads "in time" later.
- A damaged file of the same conversation leaves the timing not known until it is over 90 days old.
- An ssh alias written like a server, such as `github.work`, is recorded as one. Nothing short of asking `ssh` tells them apart, and a person's ssh settings can run commands.
- An edit to a file marked skip-worktree or assume-unchanged doesn't make a skill late. A load after one reads "in time".
- In a shallow clone, a committed skill's commit is the oldest one there. It holds the same text, but isn't the one that changed it.
- Code of a branch fetched from elsewhere reads "in time" once it is merged by fast-forward, or by a merge commit that the branch then has more commits after.
- `outbox.Write` cut short by a full disk has no test.
- Skills are looked for in every folder from the one a session started in up to the top of the repo, the nearest first.
- A branch restarted in place, with `git switch -C`, keeps its reflog, so it stays late once it had a commit with code. One deleted and made again starts afresh.
- `skills seen` deletes nothing. An entry over 90 days old stays until the next one is recorded.
- `record` and `review` each have their own file, and `cadre link` shares a helper: 13 code files, not 10. The README's limit went from 73 to 74 lines, for one row.
- `track` wasn't run against the real Cadre from the built binary: Little Snitch holds unknown programs on this Mac. Its request is the one `cadre status` makes.

### Task 7: the pull request

**Skills:** `cadre:pr-description`, `cadre:cadre`.

- [ ] The description, with `--table <base>`'s Break checks part and the line `Cadre: skills-and-issues/1`. It says that the hooks come with cadre_marketplace's pull request, and that nothing records until then.
- [ ] Push and open it into `main` once David says so. Once he has merged it, tag `v0.36.0` on the merge commit.
