package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cadreapp/cadre_cli/internal/api"
	"github.com/cadreapp/cadre_cli/internal/git"
)

// milestoneRef names a milestone of one organization's project.
type milestoneRef struct {
	Organization, Slug string
	Number             int
}

// String is <organization>/<slug>/<n>, as a branch's git config keeps it.
func (m milestoneRef) String() string { return m.Organization + "/" + m.short() }

// short is <slug>/<n>, as people write it.
func (m milestoneRef) short() string { return fmt.Sprintf("%s/%d", m.Slug, m.Number) }

// runSkills dispatches `skills track <project>/<n>`, `skills seen [<project>/<n>] [--check]`, `skills review
// [<project>/<n>] --file <path>` and `skills record --agent claude`.
func runSkills(env Env, asJSON bool, org string, args []string) int {
	switch {
	case len(args) == 0:
		return showHelp(env, []string{"skills"})
	case args[0] == "track":
		return runSkillsTrack(env, asJSON, org, args[1:])
	case args[0] == "seen":
		return runSkillsSeen(env, asJSON, org, args[1:])
	case args[0] == "review":
		return runSkillsReview(env, asJSON, org, args[1:])
	case args[0] == "record":
		return runSkillsRecord(env, args[1:])
	}
	return unknownCommand(env, "skills", args[0])
}

func runSkillsTrack(env Env, asJSON bool, org string, args []string) int {
	if len(args) == 0 {
		return usageError(env, "skills track")
	}
	slug, number, ok := parseSpecRef(args[0])
	if !ok {
		return usageError(env, "skills track")
	}
	return runCommand(env, asJSON, org, "skills track", args[1:], 0, func(ctx context.Context, s *session, _ []string) int {
		return trackMilestone(ctx, s, milestoneRef{s.login.Organization, slug, number})
	})
}

// trackMilestone says in git's config that the current branch is for the milestone, once Cadre has said that the
// milestone exists and that this repo is one of its repos.
func trackMilestone(ctx context.Context, s *session, milestone milestoneRef) int {
	checkout, names, err := checkoutWithOrigin(ctx)
	if err != nil {
		return failCheckout(s.env, "skills track", err)
	}
	branch, err := milestoneBranch(ctx, checkout)
	if err != nil {
		return fail(s.env, err)
	}
	if !s.hasMilestoneFor(ctx, milestone, names) {
		return 1
	}
	if err := checkout.SetMilestone(ctx, branch, milestone.String()); err != nil {
		return fail(s.env, err)
	}

	if s.asJSON {
		return printJSON(s, struct {
			Organization string `json:"organization"`
			Project      string `json:"project"`
			Milestone    int    `json:"milestone"`
			Branch       string `json:"branch"`
		}{milestone.Organization, milestone.Slug, milestone.Number, branch})
	}
	fmt.Fprintf(s.env.Stdout, "Tracking %s on %s.\n", milestone.short(), printable(branch))
	return 0
}

// checkoutWithOrigin is the working directory's checkout and the names its origin can give the repo. Without either,
// the error is git.ErrNotACheckout.
func checkoutWithOrigin(ctx context.Context) (git.Checkout, []string, error) {
	checkout, err := git.Open(ctx)
	if err != nil {
		return git.Checkout{}, nil, err
	}
	names, err := checkout.RepositoryNames(ctx)
	return checkout, names, err
}

// failCheckout says why checkoutWithOrigin found none for the command, and returns exit code 1.
func failCheckout(env Env, command string, err error) int {
	if errors.Is(err, git.ErrNotACheckout) {
		fmt.Fprintf(env.Stderr, "This folder isn't a checkout with an origin. Run cadre %s in one.\n", command)
		return 1
	}
	return fail(env, err)
}

// milestoneBranch is the current branch, which has to be one that can be a milestone's: not the default branch, nor a
// detached HEAD. Its error is printed as it is.
func milestoneBranch(ctx context.Context, checkout git.Checkout) (string, error) {
	branch, err := checkout.Branch(ctx)
	if err != nil {
		return "", err
	}
	if branch == "" {
		return "", errors.New("No branch is checked out. Run cadre skills track on the milestone's branch.")
	}
	defaultBranch, err := checkout.DefaultBranch(ctx)
	if err != nil {
		return "", err
	}
	if branch == defaultBranch {
		return "", fmt.Errorf("%s is the default branch. Run cadre skills track on the milestone's branch.", branch)
	}
	return branch, nil
}

// hasMilestoneFor asks Cadre whether the milestone exists and has a step for the repo that names can be. When it
// doesn't, or Cadre can't say, it prints why.
func (s *session) hasMilestoneFor(ctx context.Context, milestone milestoneRef, names []string) bool {
	project, err := s.client.ProjectStatus(ctx, milestone.Slug)
	switch {
	case errors.Is(err, api.ErrProjectNotFound):
		s.projectNotFound(milestone.Slug)
		return false
	case err != nil:
		s.failAPI(err)
		return false
	}
	i := slices.IndexFunc(project.Milestones, func(m api.MilestoneStatus) bool { return m.Number == milestone.Number })
	if i < 0 {
		s.milestoneNotFound(milestone.Slug, milestone.Number)
		return false
	}
	var repos []string
	for _, step := range project.Milestones[i].Steps {
		if isNamed(step.Repo, names) {
			return true
		}
		if !slices.Contains(repos, step.Repo) {
			repos = append(repos, step.Repo)
		}
	}
	fmt.Fprintf(s.env.Stderr, "%s isn't one of %s's repos: %s.\n", printable(repoName(names)), milestone.short(), printableList(repos))
	return false
}

// isNamed is whether repo, a repo's name in Cadre, is one of names or the end of one, whatever the case.
func isNamed(repo string, names []string) bool {
	repo = strings.ToLower(repo)
	return slices.ContainsFunc(names, func(name string) bool {
		name = strings.ToLower(name)
		return name == repo || strings.HasSuffix(name, "/"+repo)
	})
}

// repoName is the short name of the repo that names can be, as Cadre writes it: the last part, in lower case.
func repoName(names []string) string {
	return strings.ToLower(names[0][strings.LastIndex(names[0], "/")+1:])
}
