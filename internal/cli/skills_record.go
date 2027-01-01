package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/hook"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

const (
	// agentClaude is the --agent of Claude Code, the only one whose hooks cadre reads.
	agentClaude = "claude"
	// reviewSkill is the skill a review starts with.
	reviewSkill = "engineering-review:review-companion"
	// keptDays is how long an entry stays on this computer.
	keptDays = 90
)

// reviewAgents are the agents of the review's plugin. Each has its skill from the start, so nothing says that it loaded.
var reviewAgents = []string{"review-companion", "security-layer", "checks-runner"}

// recordTimeout is how long record may take to ask git and to read the skill. What it doesn't know by then stays blank.
// The hook that runs it stops it after 5 seconds.
var recordTimeout = 3 * time.Second

// runSkillsRecord is `cadre skills record --agent claude`, which Claude Code runs as a hook each time a skill loads. It
// can never get in the way of the agent, so it prints nothing and exits 0 whatever happens.
func runSkillsRecord(env Env, args []string) int {
	agent, rest, _ := takeFlag(args, "--agent") // a flag given wrong names no agent
	if agent != agentClaude || len(rest) > 0 {
		return 0
	}
	// git gives these to a hook it runs, and a session started there passes them on: they would name its repository,
	// whatever folder the agent is in.
	for _, name := range []string{"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		os.Unsetenv(name)
	}
	if load, ok := hook.Claude(env.stdin()); ok {
		recordLoad(env, load)
	}
	return 0
}

// recordLoad writes down that load happened, when the branch it happened on is for a milestone and others on the team
// can have the skill.
func recordLoad(env Env, load hook.Load) {
	ctx, cancel := context.WithTimeout(context.Background(), recordTimeout)
	defer cancel()
	dir, err := outbox.Dir(env.Getenv)
	if err != nil {
		return
	}
	checkout, err := git.OpenAt(ctx, load.Dir)
	if err != nil {
		return
	}
	entry, ok := loadEntry(ctx, env, checkout, load)
	if !ok {
		return
	}
	entry.AfterReview = isReviewAgent(load.Agent)
	// What came before tells the timing too, so without all of it the timing isn't known.
	if before, skipped, err := outbox.Related(ctx, dir, entry); err == nil && skipped == 0 {
		entry.AfterReview = entry.AfterReview || reviewStarted(before, load.Conversation)
		entry.CodeBefore, entry.CodeCommitted = codeBefore(ctx, checkout, before, entry)
	}
	// There is nobody to tell when either fails.
	_ = outbox.Write(dir, entry)
	_ = outbox.Prune(dir, entry.At.AddDate(0, 0, -keptDays))
}

// loadEntry is load as an entry, but for its timing. It is false when the branch is for no milestone, or the skill is
// one that others on the team can't have.
func loadEntry(ctx context.Context, env Env, checkout git.Checkout, load hook.Load) (outbox.Entry, bool) {
	names, err := checkout.RepositoryNames(ctx)
	if err != nil {
		return outbox.Entry{}, false
	}
	branch, milestone, ok := trackedMilestone(ctx, checkout)
	if !ok {
		return outbox.Entry{}, false
	}
	skill, ok := skillFinder(env, checkout).Find(ctx, load.Name)
	if !ok {
		return outbox.Entry{}, false
	}
	entry := milestone.entry(outbox.Seen, time.Now(), repoName(names), branch)
	entry.Skill = skill
	entry.Subagent, entry.Typed = load.Subagent, load.Typed
	entry.Conversation, entry.Call = load.Conversation, load.Call
	return entry, true
}

// entry is an entry of that kind on the milestone, for a skill of Claude Code that isn't named yet.
func (m milestoneRef) entry(kind string, at time.Time, repo, branch string) outbox.Entry {
	return outbox.Entry{
		Kind: kind, At: at, Organization: m.Organization, Project: m.Slug, Milestone: m.Number,
		Repo: repo, Branch: branch, Agent: agentClaude,
	}
}

// trackedMilestone is the current branch and the milestone skills track said it is for. It is false when there is none.
func trackedMilestone(ctx context.Context, checkout git.Checkout) (string, milestoneRef, bool) {
	branch, err := checkout.Branch(ctx)
	if err != nil {
		return "", milestoneRef{}, false
	}
	text, err := checkout.Milestone(ctx, branch) // with no branch checked out, there is none
	if err != nil {
		return "", milestoneRef{}, false
	}
	milestone, ok := parseMilestoneRef(text)
	return branch, milestone, ok
}

// errNotTracked is said of a branch that skills track wasn't run on. Its text is printed as it is.
var errNotTracked = errors.New("This branch isn't tracked. Run cadre skills track <project>/<n> first, or name the milestone.")

// branchMilestone is trackedMilestone for a person's command, with why there is none as failPick prints it. org is what
// --org names, or "": the branch has one organization's milestone, and it is never another's.
func branchMilestone(ctx context.Context, checkout git.Checkout, org string) (string, milestoneRef, error) {
	branch, milestone, ok := trackedMilestone(ctx, checkout)
	switch {
	case !ok:
		return "", milestoneRef{}, errNotTracked
	case org != "" && org != milestone.Organization:
		line := fmt.Sprintf("This branch is tracked for %s. Leave out --org, or name the milestone.", milestone.Organization)
		return "", milestoneRef{}, &pickError{line: line, kind: pickUsage}
	}
	return branch, milestone, nil
}

// parseMilestoneRef reads <organization>/<slug>/<n>, refusing anything else.
func parseMilestoneRef(text string) (milestoneRef, bool) {
	organization, short, _ := strings.Cut(text, "/")
	slug, number, ok := parseSpecRef(short)
	return milestoneRef{organization, slug, number}, ok && shapedSlug(organization)
}

// skillFinder finds the skills of the Claude Code session that runs cadre in checkout.
func skillFinder(env Env, checkout git.Checkout) hook.Finder {
	return hook.Finder{
		ClaudeDir:  claudeDir(env),
		ProjectDir: cmp.Or(env.Getenv("CLAUDE_PROJECT_DIR"), checkout.Dir),
		Process:    env.Getenv("CLAUDE_PID"),
		Checkout:   checkout,
	}
}

// claudeDir is Claude Code's own folder.
func claudeDir(env Env) string {
	return cmp.Or(env.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(env.Getenv("HOME"), ".claude"))
}

// isReviewAgent is whether agent, with or without its plugin's name before it, is one that a review runs in.
func isReviewAgent(agent string) bool {
	return slices.Contains(reviewAgents, agent[strings.LastIndex(agent, ":")+1:])
}

// reviewStarted is whether a review has started in the conversation, going by what is recorded of it. Nothing says where
// a review ends.
func reviewStarted(before []outbox.Entry, conversation string) bool {
	return slices.ContainsFunc(before, func(e outbox.Entry) bool {
		return e.Conversation == conversation && (e.AfterReview || e.Skill.Name == reviewSkill)
	})
}

// codeBefore is whether the branch had code changes when load happened, or nil when git can't tell, and whether some were
// committed. Once it had a commit with code, it always has: a merge can hide it from git. A branch made again under the
// same name starts afresh.
func codeBefore(ctx context.Context, checkout git.Checkout, before []outbox.Entry, load outbox.Entry) (changed *bool, committed bool) {
	start, err := checkout.BranchStart(ctx, load.Branch)
	if err != nil {
		return nil, false
	}
	committed = slices.ContainsFunc(before, func(e outbox.Entry) bool {
		return sameBranch(e, load) && !e.At.Before(start.At) && e.CodeCommitted
	})
	if committed {
		return &committed, true
	}
	code, err := checkout.CodeChanged(ctx, start)
	if err != nil {
		return nil, false
	}
	has := code != git.NoCode
	return &has, code == git.CommittedCode
}

// sameBranch is whether a and b are of branches with one name, in one repo and for one milestone.
func sameBranch(a, b outbox.Entry) bool {
	return milestoneOf(a) == milestoneOf(b) && a.Repo == b.Repo && a.Branch == b.Branch
}
