package cli

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// runSkillsSeen is `cadre skills seen [<project>/<n>] [--check]`. It reads what is recorded on this computer: it asks
// Cadre nothing and needs no login.
func runSkillsSeen(env Env, asJSON bool, org string, args []string) int {
	args, check := splitBoolFlag(args, "--check")
	// The hooks are checked on a branch, and what they missed is no entry.
	if len(args) > 1 || check && (asJSON || len(args) > 0) {
		return usageError(env, "skills seen")
	}
	var named milestoneRef // without its organization; zero when none is named
	if len(args) == 1 {
		var ok bool
		if named.Slug, named.Number, ok = parseSpecRef(args[0]); !ok {
			return usageError(env, "skills seen")
		}
	}

	ctx := context.Background()
	here, err := readRecorded(ctx, env)
	if err != nil {
		return failCheckout(env, "skills seen", err)
	}
	branch, milestone, err := here.milestone(ctx, env, org, named)
	if err != nil {
		return failPick(env, err)
	}
	if asJSON {
		return printEntries(env, here.on(milestone), here.skipped)
	}
	text := seenText(milestone, here.repo, here.on(milestone))
	if check {
		missed, err := missedLoads(ctx, skillFinder(env, here.checkout), claudeDir(env), branch, here.all)
		if err != nil {
			return fail(env, err)
		}
		text += "\n" + missedText(missed)
	}
	if here.skipped > 0 {
		text += "\n" + unreadFiles(here.skipped) + "\n"
	}
	fmt.Fprint(env.Stdout, text)
	return 0
}

// recorded is what is recorded on this computer, read from a checkout.
type recorded struct {
	checkout git.Checkout
	repo     string
	all      []outbox.Entry // of every repo, the oldest first
	skipped  int            // how many files couldn't be read
}

// readRecorded reads what is recorded. Its error is one that failCheckout prints.
func readRecorded(ctx context.Context, env Env) (recorded, error) {
	checkout, names, err := checkoutWithOrigin(ctx)
	if err != nil {
		return recorded{}, err
	}
	dir, err := outbox.Dir(env.Getenv)
	if err != nil {
		return recorded{}, err
	}
	all, skipped, err := outbox.Read(ctx, dir)
	return recorded{checkout, repoName(names), all, skipped}, err
}

// on is what is recorded on the milestone in this repo.
func (r recorded) on(milestone milestoneRef) []outbox.Entry {
	var entries []outbox.Entry
	for _, e := range r.all {
		if e.Repo == r.repo && milestoneOf(e) == milestone {
			entries = append(entries, e)
		}
	}
	return entries
}

// milestone is the one named, with its organization, or the current branch's when none is, with the branch. Its error
// is one that failPick prints.
func (r recorded) milestone(ctx context.Context, env Env, org string, named milestoneRef) (string, milestoneRef, error) {
	if named.Slug == "" {
		return branchMilestone(ctx, r.checkout, org)
	}
	organization, err := r.organizationOf(env, org, named)
	return "", milestoneRef{organization, named.Slug, named.Number}, err
}

// printEntries prints entries as JSON, and on stderr how many files were skipped.
func printEntries(env Env, entries []outbox.Entry, skipped int) int {
	if skipped > 0 {
		fmt.Fprintln(env.Stderr, unreadFiles(skipped))
	}
	return printJSON(&session{env: env}, append([]outbox.Entry{}, entries...)) // none is [], not null
}

func milestoneOf(e outbox.Entry) milestoneRef {
	return milestoneRef{e.Organization, e.Project, e.Milestone}
}

// organizationOf is the organization whose milestone is asked for: the one --org or CADRE_ORG names, else the only one
// that has such a milestone recorded in this repo, or "" when none does.
func (r recorded) organizationOf(env Env, org string, milestone milestoneRef) (string, error) {
	named, _, err := namedOrganization(env, org)
	if err != nil || named != "" {
		return named, err
	}
	var organizations []string
	for _, e := range r.all {
		if e.Repo == r.repo && milestoneOf(e).short() == milestone.short() && !slices.Contains(organizations, e.Organization) {
			organizations = append(organizations, e.Organization)
		}
	}
	switch len(organizations) {
	case 0:
		return "", nil
	case 1:
		return organizations[0], nil
	}
	slices.Sort(organizations)
	return "", &pickError{line: fmt.Sprintf("%s is recorded for %s. Add --org <slug> to say which organization.", milestone.short(), printableList(organizations))}
}

func unreadFiles(count int) string {
	if count == 1 {
		return "1 file couldn't be read."
	}
	return fmt.Sprintf("%d files couldn't be read.", count)
}

// seenSkill is what was recorded of one skill: the first load of each of its versions, the oldest first, and the newest
// verdict, nil when no review gave one.
type seenSkill struct {
	name, marketplace string
	firstLoads        []outbox.Entry
	verdict           *outbox.Entry
}

// seenText is the skills recorded on the milestone in the repo, in the order they came.
func seenText(milestone milestoneRef, repo string, entries []outbox.Entry) string {
	if len(entries) == 0 {
		return fmt.Sprintf("No skill recorded on %s in %s yet.\n", milestone.short(), printable(repo))
	}
	skills := seenSkills(entries)
	var b strings.Builder
	fmt.Fprintf(&b, "%s in %s\n\n", milestone.short(), printable(repo))
	for _, skill := range skills {
		b.WriteString(printable(skill.name))
		// Two marketplaces can each have a plugin of that name.
		if skill.marketplace != "" && slices.ContainsFunc(skills, func(s *seenSkill) bool { return s.name == skill.name && s != skill }) {
			fmt.Fprintf(&b, " (%s)", printable(skill.marketplace))
		}
		b.WriteString("\n")
		for _, load := range skill.firstLoads {
			fmt.Fprintf(&b, "  %s, first loaded %s by %s, %s\n", versionText(load.Skill), clock(load.At), loadedBy(load), timing(load))
		}
		if len(skill.firstLoads) == 0 {
			b.WriteString("  Not seen loading\n")
		}
		b.WriteString(verdictText(skill.verdict))
	}
	return b.String()
}

// seenSkills groups entries, which are the oldest first, by skill. A plugin's skill is one skill per marketplace. One
// whose marketplace isn't known is the only marketplace's that has a skill of that name.
func seenSkills(entries []outbox.Entry) []*seenSkill {
	marketplaces := map[string][]string{} // by the skill's name
	for _, e := range entries {
		if known := marketplaces[e.Skill.Name]; e.Skill.Marketplace != "" && !slices.Contains(known, e.Skill.Marketplace) {
			marketplaces[e.Skill.Name] = append(known, e.Skill.Marketplace)
		}
	}
	var skills []*seenSkill
	for _, e := range entries {
		marketplace := e.Skill.Marketplace
		isCommitted := e.Skill.Folder != "" && marketplace == ""
		if known := marketplaces[e.Skill.Name]; len(known) == 1 && !isCommitted {
			marketplace = known[0]
		}
		i := slices.IndexFunc(skills, func(s *seenSkill) bool { return s.name == e.Skill.Name && s.marketplace == marketplace })
		if i < 0 {
			i = len(skills)
			skills = append(skills, &seenSkill{name: e.Skill.Name, marketplace: marketplace})
		}
		skill := skills[i]
		switch {
		case e.Kind == outbox.Reviewed:
			skill.verdict = &e
		case !slices.ContainsFunc(skill.firstLoads, func(first outbox.Entry) bool { return sameVersion(first.Skill, e.Skill) }):
			skill.firstLoads = append(skill.firstLoads, e)
		}
	}
	return skills
}

// sameVersion is whether a and b are one text of a skill. Without both fingerprints, the plugin's version tells.
func sameVersion(a, b outbox.Skill) bool {
	if a.Fingerprint != "" && b.Fingerprint != "" {
		return a.Fingerprint == b.Fingerprint
	}
	return a.Fingerprint == b.Fingerprint && a.Version == b.Version
}

// versionText is a plugin's version or the word committed, and the commit it came from.
func versionText(skill outbox.Skill) string {
	version := cmp.Or(printable(skill.Version), "version not known")
	if skill.Marketplace == "" && skill.Folder != "" {
		version = "committed"
		if skill.Commit == "" {
			return version + ", commit not known"
		}
	}
	if skill.Commit == "" {
		return version
	}
	commit := printable(skill.Commit)
	return version + " at " + commit[:min(7, len(commit))]
}

// clock is a moment in this computer's zone.
func clock(at time.Time) string { return at.Local().Format("Jan 2 15:04") }

func loadedBy(load outbox.Entry) string {
	switch {
	case load.Typed:
		return "you"
	case load.Subagent:
		return "a subagent"
	}
	return "the agent"
}

// timing is whether the skill loaded before the branch had code. After a review started, it never counts as in time.
func timing(load outbox.Entry) string {
	switch {
	case load.AfterReview:
		return "after a review started"
	case load.CodeBefore == nil:
		return "timing not known"
	case *load.CodeBefore:
		return "late"
	}
	return "in time"
}

// verdictText is what the review says of the skill, a line per rule broken.
func verdictText(review *outbox.Entry) string {
	if review == nil {
		return "  Not reviewed yet\n"
	}
	switch review.Verdict {
	case outbox.Broken:
		var b strings.Builder
		for _, rule := range review.Rules {
			fmt.Fprintf(&b, "  The review says rule %s was broken: %s\n", printable(rule.Rule), printable(rule.About))
		}
		return b.String()
	case outbox.Nothing:
		return "  The review says it had nothing to apply to\n"
	}
	switch review.Files {
	case 0:
		return "  The review says it was followed\n"
	case 1:
		return "  The review says it was followed, in 1 file\n"
	}
	return fmt.Sprintf("  The review says it was followed, in %d files\n", review.Files)
}
