package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// How much a review can say.
const (
	maxReviewedSkills = 100
	maxRuleLength     = 200 // characters, for a rule's name and for its words
)

// verdicts are the words a review uses, and what an entry keeps for each.
var verdicts = map[string]string{
	"followed":               outbox.Followed,
	"broken":                 outbox.Broken,
	"nothing to apply it to": outbox.Nothing,
}

// skillReview is what a review says of one skill, in the file that skills review reads.
type skillReview struct {
	Skill   string        `json:"skill"`
	Verdict string        `json:"verdict"`
	Files   int           `json:"files"` // how many files the skill was checked against
	Rules   []outbox.Rule `json:"rules"` // the rules broken
}

// runSkillsReview is `cadre skills review [<project>/<n>] --file <path>`. A milestone that is named is checked with
// Cadre; without one, it is the current branch's, and Cadre isn't asked.
func runSkillsReview(env Env, asJSON bool, org string, args []string) int {
	file, rest, ok := takeFlag(args, "--file")
	if !ok || file == "" || len(rest) > 1 {
		return usageError(env, "skills review")
	}
	command := reviewCommand{env, asJSON, file}
	if len(rest) == 0 {
		return command.ofTheBranch(context.Background(), org)
	}
	slug, number, ok := parseSpecRef(rest[0])
	if !ok {
		return usageError(env, "skills review")
	}
	return runCommand(env, asJSON, org, "skills review", nil, 0, func(ctx context.Context, s *session, _ []string) int {
		return command.ofAMilestone(ctx, s, milestoneRef{s.login.Organization, slug, number})
	})
}

// reviewCommand is one call of skills review: where it prints, how, and the file that holds the review.
type reviewCommand struct {
	env    Env
	asJSON bool
	file   string
}

func (c reviewCommand) ofTheBranch(ctx context.Context, org string) int {
	checkout, names, err := checkoutWithOrigin(ctx)
	if err != nil {
		return failCheckout(c.env, "skills review", err)
	}
	branch, milestone, err := branchMilestone(ctx, checkout, org)
	if err != nil {
		return failPick(c.env, err)
	}
	return c.record(ctx, checkout, milestone.entry(outbox.Reviewed, time.Now(), repoName(names), branch))
}

// ofAMilestone records the review of someone's pull request on its milestone, whatever branch is checked out.
func (c reviewCommand) ofAMilestone(ctx context.Context, s *session, milestone milestoneRef) int {
	checkout, names, err := checkoutWithOrigin(ctx)
	if err != nil {
		return failCheckout(c.env, "skills review", err)
	}
	if !s.hasMilestoneFor(ctx, milestone, names) {
		return 1
	}
	return c.record(ctx, checkout, milestone.entry(outbox.Reviewed, time.Now(), repoName(names), ""))
}

// record writes the review down and says what it kept. It checks the whole file before it writes any of it.
func (c reviewCommand) record(ctx context.Context, checkout git.Checkout, entry outbox.Entry) int {
	reviews, err := readReview(c.file)
	if err != nil {
		return fail(c.env, err)
	}
	recorded, leftOut, err := c.write(ctx, checkout, entry, reviews)
	if err != nil {
		return fail(c.env, err)
	}
	return c.print(entry, recorded, leftOut)
}

// write writes one entry per skill reviewed, each like entry with that skill's verdict, and gives their names. A skill
// that others on the team can't have is left out.
func (c reviewCommand) write(ctx context.Context, checkout git.Checkout, entry outbox.Entry, reviews []skillReview) (recorded, leftOut []string, err error) {
	dir, err := outbox.Dir(c.env.Getenv)
	if err != nil {
		return nil, nil, err
	}
	finder := skillFinder(c.env, checkout)
	recorded, leftOut = []string{}, []string{} // as JSON, none is [], not null
	for _, review := range reviews {
		skill, ok := finder.Find(ctx, review.Skill)
		if !ok {
			leftOut = append(leftOut, review.Skill)
			continue
		}
		entry.Skill, entry.Verdict, entry.Files, entry.Rules = skill, verdicts[review.Verdict], review.Files, review.Rules
		if err := outbox.Write(dir, entry); err != nil {
			return nil, nil, err
		}
		recorded = append(recorded, review.Skill)
	}
	_ = outbox.Prune(dir, entry.At.AddDate(0, 0, -keptDays)) // the review is recorded all the same
	return recorded, leftOut, nil
}

func (c reviewCommand) print(entry outbox.Entry, recorded, leftOut []string) int {
	if c.asJSON {
		return printJSON(&session{env: c.env}, struct {
			Organization string   `json:"organization"`
			Project      string   `json:"project"`
			Milestone    int      `json:"milestone"`
			Recorded     []string `json:"recorded"`
			LeftOut      []string `json:"left_out"`
		}{entry.Organization, entry.Project, entry.Milestone, recorded, leftOut})
	}
	skills := "skills"
	if len(recorded) == 1 {
		skills = "skill"
	}
	fmt.Fprintf(c.env.Stdout, "Recorded the review of %d %s on %s/%d.\n", len(recorded), skills, entry.Project, entry.Milestone)
	if len(leftOut) > 0 {
		fmt.Fprintf(c.env.Stdout, "Left out %s: only an installed plugin's skill, or one committed in this repo, is recorded.\n", printableList(leftOut))
	}
	return 0
}

// readReview reads the review in file. Its error names the skill at fault.
func readReview(file string) ([]skillReview, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", file, err)
	}
	var review struct {
		Skills []skillReview `json:"skills"`
	}
	if err := json.Unmarshal(text, &review); err != nil {
		return nil, fmt.Errorf("%s isn't a review: %w", file, err)
	}
	switch count := len(review.Skills); {
	case count == 0:
		return nil, errors.New("The review names no skill.")
	case count > maxReviewedSkills:
		return nil, fmt.Errorf("The review names %d skills. It can name %d at most.", count, maxReviewedSkills)
	}
	named := map[string]bool{}
	for i, skill := range review.Skills {
		if skill.Skill == "" {
			return nil, fmt.Errorf("Skill %d of the review has no name.", i+1)
		}
		if named[skill.Skill] {
			return nil, fmt.Errorf("%s is in the review twice.", skill.Skill)
		}
		named[skill.Skill] = true
		if err := skill.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", skill.Skill, err)
		}
	}
	return review.Skills, nil
}

// check is why the verdict can't be recorded, or nil.
func (r skillReview) check() error {
	verdict, known := verdicts[r.Verdict]
	switch {
	case !known:
		return fmt.Errorf("the verdict %q isn't followed, broken or nothing to apply it to.", r.Verdict)
	case r.Files < 0:
		return errors.New("files can't be less than 0.")
	case verdict == outbox.Broken && len(r.Rules) == 0:
		return errors.New("a broken skill needs the rules broken.")
	case verdict != outbox.Broken && len(r.Rules) > 0:
		return errors.New("only a broken skill has rules.")
	}
	for _, rule := range r.Rules {
		if strings.TrimSpace(rule.Rule) == "" || strings.TrimSpace(rule.About) == "" {
			return errors.New("a rule needs its number or heading, and a few words.")
		}
		if max(utf8.RuneCountInString(rule.Rule), utf8.RuneCountInString(rule.About)) > maxRuleLength {
			return fmt.Errorf("a rule's name and words take %d characters each at most.", maxRuleLength)
		}
	}
	return nil
}
