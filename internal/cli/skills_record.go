package cli

import (
	"cmp"
	"context"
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
	checkout, err := git.OpenAt(ctx, load.Dir)
	if err != nil {
		return
	}
	names, err := checkout.RepositoryNames(ctx)
	if err != nil {
		return
	}
	branch, milestone, ok := trackedMilestone(ctx, checkout)
	if !ok {
		return
	}
	skill, ok := skillFinder(env, checkout).Find(ctx, load.Name)
	if !ok {
		return
	}
	dir, err := outbox.Dir(env.Getenv)
	if err != nil {
		return
	}

	now := time.Now()
	entry := milestone.entry(outbox.Seen, now, repoName(names), branch, skill)
	entry.Subagent, entry.Typed = load.Subagent, load.Typed
	entry.Conversation, entry.Call = load.Conversation, load.Call
	// What came before tells the timing too, so without it the timing isn't known.
	if before, _, err := outbox.Read(ctx, dir); err == nil {
		entry.AfterReview = reviewStarted(before, load.Conversation)
		entry.CodeBefore = codeBefore(ctx, checkout, before, entry)
	}
	// There is nobody to tell when either fails.
	_ = outbox.Write(dir, entry)
	_ = outbox.Prune(dir, now.AddDate(0, 0, -keptDays))
}

// entry is an entry of that kind on the milestone, for a skill of Claude Code.
func (m milestoneRef) entry(kind string, at time.Time, repo, branch string, skill outbox.Skill) outbox.Entry {
	return outbox.Entry{
		Kind: kind, At: at, Organization: m.Organization, Project: m.Slug, Milestone: m.Number,
		Repo: repo, Branch: branch, Agent: agentClaude, Skill: skill,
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

// reviewStarted is whether a review has started in the conversation, going by the skills recorded in it. Nothing says
// where a review ends.
func reviewStarted(before []outbox.Entry, conversation string) bool {
	return slices.ContainsFunc(before, func(e outbox.Entry) bool {
		return e.Conversation == conversation && e.Skill.Name == reviewSkill
	})
}

// codeBefore is whether the branch had code changes when load happened, or nil when git can't tell. Once it had some, it
// always has: a merge can hide them from git.
func codeBefore(ctx context.Context, checkout git.Checkout, before []outbox.Entry, load outbox.Entry) *bool {
	changed := slices.ContainsFunc(before, func(e outbox.Entry) bool {
		return milestoneOf(e) == milestoneOf(load) && e.Repo == load.Repo && e.Branch == load.Branch && e.CodeBefore != nil && *e.CodeBefore
	})
	if !changed {
		var err error
		if changed, err = checkout.CodeChanged(ctx); err != nil {
			return nil
		}
	}
	return &changed
}
