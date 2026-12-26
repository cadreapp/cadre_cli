# `cadre project claim`: implementation plan

> **Tracked in Cadre as `project-owner/3`.** REQUIRED SKILL: use `cadre:cadre` while implementing this plan. Its pull request's description has the line `Cadre: project-owner/3`.

**Goal:** `cadre project claim <slug> --milestone <n> [--anyway]` makes a milestone the caller's, and `cadre status <slug>` names owners.

**Spec:** `docs/superpowers/specs/project-owner-3.md`, its "cadre_cli" part. The endpoint is live: `POST /api/projects/:slug/claim` (cadreapp/cadre#459).

**Architecture:** one method in `internal/api` for the call, one command in `internal/cli/project.go` that turns the answer into a sentence, and two owner lines in `internal/cli/status.go`. The help pages come from `help_commands.go`, as every command's do.

**Skills:** `golang-backend-skills:go-idiomatic`, `go-testing`, `go-http`; `superpowers:test-driven-development`; `engineering-review:engineering-principles`; `engineering-review:break-check`. For the last task, `cadre:pr-description`.

## Constraints

- Go 1.27.3 through `mise exec -- go`. Checks before each commit: `gofmt -l .` empty, `go vet ./...`, `go test ./...`.
- Text from the server goes through `printable` before it reaches a terminal.
- Dates read `Jan 2` in UTC, as elsewhere in this CLI.
- Exit codes: 0 done, whoever owns the milestone; 1 the call failed; 2 a wrong call, which never reaches the server.
- An older server has no such route: its 404 has neither error code below, and reads as an unexpected status, not as a missing project.

## Files

| File | Change |
|---|---|
| `internal/api/client.go` | `Owner`, `Claimed`, `ClaimMilestone`; `Owner` on `ProjectStatus` and `MilestoneStatus` |
| `internal/cli/project.go` | `project claim`: its flags, call and sentences |
| `internal/cli/status.go` | the owner lines |
| `internal/cli/help_commands.go` | the command's page; `status`'s; the `project` group's summary |
| `README.md` | the command's row; `status`'s |
| `internal/cli/spec.go` | the milestone number's check and the missing milestone's line, shared |
| tests | `client_test.go`, `project_claim_test.go`, `status_owner_test.go`, `status_printable_test.go`, `help_test.go` |

## Task 1: the API call

**Interface:**

```go
// Owner is who owns a project or a milestone, and since when.
type Owner struct {
	Email string    `json:"email"`
	Since time.Time `json:"since"`
}

// Claimed is how a milestone and its project stand after a claim.
type Claimed struct {
	Slug           string `json:"slug"`
	Milestone      int    `json:"milestone"`
	Claimed        string `json:"claimed"` // project, milestone or nothing
	Yours          bool   `json:"yours"`
	UnderWay       bool   `json:"under_way"`
	MilestoneOwner *Owner `json:"milestone_owner"`
	Raw            []byte `json:"-"`
}

func (c *Client) ClaimMilestone(ctx context.Context, slug string, milestone int, anyway bool) (Claimed, error)
```

- [ ] Tests first, in `client_test.go`, each seen failing:
  - it posts `{"milestone":2,"anyway":false}` to `/api/projects/wish-reminders/claim`, and `true` with `anyway`; the slug is escaped;
  - it decodes every field, and keeps `Raw`; the command's "done and nobody's" case covers a null owner;
  - statuses: 401 `ErrUnauthorized`; 404 `not_found` `ErrProjectNotFound`; 404 `milestone_not_found` `ErrMilestoneNotFound`; a 404 with neither code, and 500, a `*StatusError`; 422 a `*ValidationError`.
- [ ] `ClaimMilestone`, with `claimNotFound` telling the two 404s apart, and `projectStatusError` for every other status.
- [ ] Break check, checks, commit: `feat: the client claims a milestone`.

## Task 2: the command

`runClaim` takes `--anyway` (`splitBoolFlag`) and `--milestone` (`takeFlag`), then runs `project claim` with one argument, the slug. `parseMilestoneNumber(text) (int, bool)`, which `parseSpecRef` shares, accepts a whole number from 1 written plainly: not `02`, `+2` or `2x`. The command's help page comes with it.

`claimText(claimed api.Claimed, anyway bool) string` is the spec's table:

| Answer | Text |
|---|---|
| `project` | `You own <slug> now.`, then, when not `yours`, the owner's line |
| `milestone` | `Milestone <n> of <slug> is yours now.` |
| otherwise, `yours` | `You already own milestone <n> of <slug>.` |
| otherwise, no owner | `Milestone <n> of <slug> is done, and nobody owns it.` |
| otherwise, under way | `<email> owns milestone <n> of <slug> since <date>; it's under way, so it stays theirs.` |
| otherwise, claimed with `--anyway` | `<email> owns milestone <n> of <slug> since <date>; it's done, so it stays theirs.` |
| otherwise | `<email> owns milestone <n> of <slug> since <date>.` |

- [ ] Tests first, in `project_claim_test.go`: one case per row, each with the whole output; the project claimed while someone else keeps the milestone; `--anyway` sent; `--json` prints the body as received; a since late in the evening UTC keeps its UTC day; an email holding an escape sequence prints without it; `No project …` and `No milestone …` with exit 1; a 422 and a refused key; an older server's 404; usage errors (no slug, no `--milestone`, a value missing, `0`, `-1`, `02`, `+2`, `2x`, given twice, an extra argument), none reaching the server; not signed in.
- [ ] `runClaim`, `claimMilestone`, `claimText`, `milestoneOwnerText`.
- [ ] Break check, checks, commit: `feat: cadre project claim`.

## Task 3: owners in `cadre status <slug>`

Under the header, before `Design not validated` and `Next:`, `Owner: <email> since <date>`, and nothing for a project nobody owns. Under a milestone's title, `    Owner: <email> since <date>` when its own owner is another person than the project's, or `    Owner: nobody` when it is fixed to nobody and the project has an owner.

- [ ] Tests first, in `status_owner_test.go`: the project's owner; a milestone that follows it, one fixed to the same person, one to another, one to nobody; a project nobody owns, with a milestone of its own owner, and one fixed to nobody; an older server, which sends no owner, prints as today. `client_test.go`: both owners decode.
- [ ] `samePerson`, `ownerText` and `sinceDay`; the `status` help page.
- [ ] Break check, checks, commit: `feat: cadre status names a project's owner and its milestones'`.

## Task 4: help and README

Built with the commands they document: the claim's page in Task 2, `status`'s page and both README rows in Task 3.

- [ ] Tests first, in `help_test.go`: `project claim` in `everyCommand`, `everyGroup` and the usage cases, `--help` never running it; the help and the README both say what `--anyway` takes and that a milestone under way stays its owner's; both say `status` names owners.
- [ ] The page, the `status` page, the `project` group's summary, both README rows.
- [ ] Checks, commit: `docs: the help and the README cover claims and owners`.

## Task 5: final review

- [ ] A full review with the review companion: each changed file against each skill, its test runner and security layer, and an independent reviewer. Fix every finding, minors included.
- [ ] Break check "Before the PR".

**Rulings and reviewed commits:**

- The plan was reviewed by a Fable reviewer before Task 2. Taken: the line for a done milestone claimed with `--anyway` (added to the spec); each help page lands with its command; no field that nothing reads (`ProjectOwner`, `OwnOwner`); one number check shared with `spec`; UTC tests with an offset timestamp.
- Not taken: refusing a 200 whose body is `{}`. Only the login checks a 200's fields, since it stores them.
- The final review read `origin/main..21370b8`. Taken: `cadre status` printed names and titles raw, so a title could forge an `Owner:` line (older than this branch, fixed here); the claim's slug is made printable too; the help says a done milestone changes nothing; one line for a missing milestone.
- Its last round read up to `1924f94`. Taken: `printable` keeps the joiners of emoji, Persian and Indic text, and a login lookup's failure prints no control character (older than this branch, found by the security layer).
- The CLI infers "done" from the answer (nobody's, or kept despite `--anyway`), which holds for today's server. A `done` field in the answer would say it outright.
- The since of a milestone that follows its project is the project's owner's, as the server gives it.

## Task 6: the pull request

- [ ] Load `cadre:pr-description`; title `Project owner (3/3): cadre project claim, and owners in cadre status`; push; open it into `main`, with `Cadre: project-owner/3` and the break-check table. The merge and the release are the person's.
