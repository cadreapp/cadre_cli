# cadre deploy refuses a releases app Implementation Plan

> **Tracked in Cadre as `track-releases/1`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: track-releases/1`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `cadre deploy` on a repo whose apps are all on the `releases` platform, or with `--app` naming its releases app, refuses before it looks at git with `<repo>'s releases are published by its own CI.`, as it already refuses a mobile app.

**Architecture:** `throughStores` (`internal/cli/deploy.go:109-117`) becomes `releasedElsewhere`, which answers the refusal for every platform whose releases cadre deploy doesn't run: `mobile` (the stores) and `releases` (the repo's own CI). `deploy` calls it where it calls `throughStores` today, so the refusal still comes before `pickTargets` and every git check. `deployable` is unchanged: a Fly or Vercel app beside a releases app still deploys.

**Tech Stack:** Go standard library; tests in `internal/cli` (package `cli_test`) with the `newDeployRig` rig of `deploy_test.go`.

**Spec:** `docs/superpowers/specs/track-releases-1.md` (this repo's part: its "Consumers" section, cadre_cli bullet).

## Global Constraints

- The refusal for a releases app is exactly `<repo>'s releases are published by its own CI.`, with the repo's name on one line (`oneLine`), printed on stderr, exit 1.
- The mobile refusal stays exactly `<repo>'s releases go through the stores.`
- It works against either version of cadre: an older cadre sends no `releases` target, and nothing changes then.
- `cadre repo set --platform releases` and `cadre repo show` are not changed by this plan.
- Plan review (fable, 2026-12-15): accepted the mixed mobile+releases line as two sentences; left `repo set`'s `--platform <name>` row ("which shows as not tracked") unchanged, as the scope says, and named it as a follow-up.
- Skills table: cadre_cli has no `AGENTS.md`, so no Skills table; the skills each task names are those this session has that fit Go work.

## Review Focus

1. A repo with a Fly app and a releases app, with no flag: it deploys the Fly app, as with a mobile app beside it (test in Task 1).
2. `--all` on a repo whose only app is a releases app: refused with the CI line, not the Fly "no app" refusal (test in Task 1).
3. A repo with a mobile app and a releases app and nothing else: refused before git, naming both reasons, in platform order `mobile` then `releases`: `<repo>'s releases go through the stores. <repo>'s releases are published by its own CI.` on one line (test in Task 1).
4. `--app` naming a releases app by a former name the server resolves: refused with the CI line (test in Task 1).
5. A releases target sent with `"tracked":false` (a cadre that can't read releases): refused the same, since `releasedElsewhere` looks at the platform only (covered by the fixture in Task 1 using `"tracked":false` in one test).

---

### Task 1: The releases refusal

**Skills:** `golang-backend-skills:go-testing`, `golang-backend-skills:go-idiomatic`, `engineering-review:engineering-principles`, `engineering-review:break-check`

**Files:**
- Modify: `internal/cli/deploy.go:95-117` (`deploy`, `throughStores`)
- Modify: `internal/cli/help_commands.go:477-479` (deploy help's mobile paragraph)
- Modify: `README.md:56` (the `cadre deploy` row's mobile sentence)
- Test: `internal/cli/deploy_test.go` (after `TestDeployARepoWithAFlyAppAndAMobileApp`, ~line 2197)

**Interfaces:**
- Produces: `func releasedElsewhere(repo api.Repository, flags deployFlags) error` in `deploy.go`, nil when the deploy goes on. Replaces `throughStores`, which is removed.

- [ ] **Step 1: Write the failing tests** in `deploy_test.go`, beside the mobile ones, reusing `flyTarget`, `mobileTarget`, `refusedMobileStore`, `r.assertRefused`, `r.write(r.clone, "dirty.txt", "dirty")` (so a refusal that reached git would read differently) and `r.resolves`:

```go
const (
	releasesTarget = `{"platform":"releases","name":"colette-cli","settings":{},"tracked":true,"account":null}`
	refusedOwnCI   = "colette-api's releases are published by its own CI.\n"
)
```

  - `TestDeployReleasesAppIsPublishedByItsOwnCI`: targets `releasesTarget`, dirty tree, `r.deploy()` → `assertRefused(code, refusedOwnCI)`.
  - `TestDeployUntrackedReleasesAppIsPublishedByItsOwnCI`: targets `releasesTarget` with `"tracked":true` replaced by `"tracked":false`, dirty tree, `r.deploy()` → `refusedOwnCI`.
  - `TestDeployAllOnAReleasesRepo`: targets `releasesTarget`, dirty tree, `r.deploy("--all")` → `refusedOwnCI`.
  - `TestDeployAppNamingAReleasesApp`: targets `flyTarget + "," + releasesTarget`, dirty tree, `r.deploy("--app", "colette-cli")` → `refusedOwnCI`.
  - `TestDeployAppNamingAReleasesAppByAFormerName`: as above with `r.resolves = map[string]string{"cli": "colette-cli"}` and `--app cli` → `refusedOwnCI`.
  - `TestDeployARepoWithAFlyAppAndAReleasesApp`: targets `flyTarget + "," + releasesTarget`, clean tree, `r.deploy()` → code 0 and `r.flyDeploys()` equals `[]string{"deploy --app colette-api-prod --config fly.toml --image-label " + sha}` (copy `TestDeployARepoWithAFlyAppAndAMobileApp`).
  - `TestDeployAppNamingTheFlyAppBesideAReleasesApp`: targets `flyTarget + "," + releasesTarget`, clean tree, `r.deploy("--app", "colette-api-prod")` → code 0 and one fly deploy, as in the test above (pins the `--app` filter's nil branch).
  - `TestDeployARepoOfAMobileAppAndAReleasesApp`: targets `releasesTarget + "," + mobileTarget` (releases first, to prove the order is the platforms', not the targets'), dirty tree, `r.deploy()` → `assertRefused(code, "colette-api's releases go through the stores. colette-api's releases are published by its own CI.\n")`.

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/cli -count=1 -run 'Releases'`
Expected: FAIL — the releases-only tests get a Fly refusal or git refusal instead of `refusedOwnCI`; `TestDeployARepoWithAFlyAppAndAReleasesApp` passes already (it pins behaviour that must not change).

- [ ] **Step 3: Implement `releasedElsewhere(repo api.Repository, flags deployFlags) error`** in `deploy.go`, replacing `throughStores` and its call in `deploy` (`if err := releasedElsewhere(shown, flags); err != nil { return fail(s.env, err) }`).

  - The platforms whose releases cadre deploy doesn't run, in this order, each with its sentence (a package-level ordered slice, not a map, so the order is fixed):
    - `mobile` → `%s's releases go through the stores.`
    - `releases` → `%s's releases are published by its own CI.`
  - The targets it looks at: with `--app`, the targets whose `appName` is `flags.app`; without, every target. It refuses only when those targets are non-empty and every one is on a listed platform (with `--app` naming a Fly or Vercel app it returns nil and `pickTargets` takes that app). A name no target has also returns nil, as `throughStores` does today: a current cadre refuses an unknown `--app` name in `ShowRepository` already, and with an older one a repo with nothing deployable goes on to the Fly checks' "no app" refusal, as a mobile-only repo does today.
  - The refusal is one sentence per listed platform present among those targets, in the list's order, each formatted with `oneLine(repo.Name)`, joined by one space.
  - Doc comment in the file's style: what it reports, that a repo with other apps beside them deploys those.

- [ ] **Step 4: Update the help and the README**

  - `help_commands.go` deploy help, the paragraph starting `A mobile app deploys nothing`: add, after its first sentence, `A releases app (cadre repo set --platform releases) deploys nothing either: the repo's own CI publishes its releases.`, and make the second sentence cover both: `For a repo whose apps are all mobile or releases apps, or with --app naming one, cadre says so and exits 1 before it looks at git.` Keep the last sentence. Rewrap at the paragraph's existing width.
  - `README.md` `cadre deploy` row: replace the sentence starting `A mobile app deploys nothing, as its releases go through the stores:` with exactly: ``A mobile app deploys nothing, as its releases go through the stores, and neither does a releases app (`cadre repo set --platform releases`), as the repo's own CI publishes its releases: for a repo whose apps are all mobile or releases apps, or with `--app` naming one, it says so and exits 1 before it looks at git.``

- [ ] **Step 5: Run the package tests, format and vet**

Run: `test -z "$(gofmt -l .)" && go vet ./... && go test ./... -count=1`
Expected: exit 0; vet silent; `ok` for every package (the help/README agreement tests in `help_test.go` included).

- [ ] **Step 6: Break check** — run `engineering-review:break-check`'s "After a task's tests are green" on the lines this task changed in `deploy.go`, with the repo's `.break-check.json` (`go` profile). Each branch of `releasedElsewhere` (the `--app` filter, the every-target rule, each platform's sentence, the join) must have a break a test catches; add the test when one isn't caught.

- [ ] **Step 7: Commit**

```bash
git add internal/cli/deploy.go internal/cli/deploy_test.go internal/cli/help_commands.go README.md docs/superpowers/plans/2026-12-15-track-releases-1-cli.md
git commit -m "feat: cadre deploy says a releases app is published by its own CI"
```

### Task 2: Final review

**Skills:** `engineering-review:engineering-principles`, `engineering-review:break-check`, `golang-backend-skills:go-testing`

- [ ] **Step 1: Review round 1** — a fresh reviewer reads the whole branch (`git diff origin/main..HEAD`) against the spec's cadre_cli bullet and this plan's Global Constraints and Review Focus. Fix what it finds, each fix with its test, and record here the commit reviewed up to and the rulings.
- [ ] **Step 2: Later rounds** review only `git diff <last-reviewed-sha>..HEAD`, with every earlier ruling listed as a standing decision, until a round is clean.
- [ ] **Step 3: Break check before the PR** — once a round is clean, run break-check's "Before the PR" up to its table: `--stale --replay`, then `--uncovered <base>` where `<base>` is `git merge-base origin/main HEAD`, then a break for each branch on the lines it lists. When this commits a test or a fix, another review round covers that delta and the break check runs again; the review ends when a break check after a clean round commits nothing.

Review record:

- Round 1 (feature-dev:code-reviewer, up to 28c6ee7): clean; one nit, the `outsideRelease` comment says its refusal is a format: fixed in 2ec28b9 (comment only, no further round).
- Break check before the PR: `--stale --replay` replayed 11 proofs, all caught; `--stale` 0; `--uncovered 96fd107` lists only declarations, a `return nil` body and help text.

### Task 3: The pull request

**Skills:** `cadre:pr-description`, `engineering-review:break-check`

- [ ] **Step 1:** Run break-check's `--table <base>` (`<base>` as in Task 2) for the description's Break checks part.
- [ ] **Step 2:** Load `cadre:pr-description` and write the title and description by its rules, with the line `Cadre: track-releases/1` (no app: this PR covers every step of cadre_cli).
- [ ] **Step 3:** `git push -u origin track-releases-1`, then `gh pr create --base main --head track-releases-1` with that title and a body file. Never merge locally, never merge the PR.
