package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/cadreapp/cadre_cli/internal/api"
)

// runStatus is `cadre status [<project>]`: the queue and the active projects, or one project's milestones.
func runStatus(env Env, asJSON bool, org string, args []string) int {
	if len(args) == 0 {
		return runCommand(env, asJSON, org, "status", args, 0, showStatus)
	}
	return runCommand(env, asJSON, org, "status", args, 1, func(ctx context.Context, s *session, a []string) int {
		return showProjectStatus(ctx, s, a[0])
	})
}

func showStatus(ctx context.Context, s *session, _ []string) int {
	shown, err := s.client.Status(ctx)
	if err != nil {
		return s.failAPI(err)
	}
	if s.asJSON {
		fmt.Fprint(s.env.Stdout, string(shown.Raw))
	} else {
		fmt.Fprint(s.env.Stdout, statusText(shown))
	}
	return 0
}

func showProjectStatus(ctx context.Context, s *session, slug string) int {
	shown, err := s.client.ProjectStatus(ctx, slug)
	if errors.Is(err, api.ErrProjectNotFound) {
		return s.projectNotFound(slug)
	}
	if err != nil {
		return s.failAPI(err)
	}
	if s.asJSON {
		fmt.Fprint(s.env.Stdout, string(shown.Raw))
	} else {
		fmt.Fprint(s.env.Stdout, projectStatusText(shown))
	}
	return 0
}

// statusText is the queue, then the active projects.
func statusText(status api.Status) string {
	var b strings.Builder
	b.WriteString(queueText(status.CanDeploy))
	if len(status.NothingToShip) > 0 {
		fmt.Fprintf(&b, "Nothing to ship: %s\n", printableList(status.NothingToShip))
	}
	if len(status.NotTracked) > 0 {
		fmt.Fprintf(&b, "Not tracked: %s\n", printableList(status.NotTracked))
	}
	fmt.Fprintf(&b, "\nProjects (%d active)\n", len(status.Projects))
	b.WriteString(projectsText(status.Projects))
	return b.String()
}

// A column is padded to its longest value plus a gap of spaces: firstColumnGap for the first column, otherColumnGap
// for the others. queueText and table both read these.
const (
	firstColumnGap = 3
	otherColumnGap = 2
)

// queueText is a line per card, its name padded to the longest plus firstColumnGap, and under `ships` a second line
// when the card unblocks something or has been deployed before.
func queueText(cards []api.QueueCard) string {
	if len(cards) == 0 {
		return "Can deploy now: nothing\n"
	}
	width := 0
	for _, c := range cards {
		width = max(width, utf8.RuneCountInString(printable(c.Name)))
	}
	width += firstColumnGap

	var b strings.Builder
	b.WriteString("Can deploy now\n")
	for _, c := range cards {
		fmt.Fprintf(&b, "  %s%s\n", pad(printable(c.Name), width), cardShips(c))
		if second := cardAfterwards(c); second != "" {
			fmt.Fprintf(&b, "  %s%s\n", strings.Repeat(" ", width), second)
		}
	}
	return b.String()
}

func cardShips(card api.QueueCard) string {
	ships := make([]string, len(card.Ships))
	for i, ship := range card.Ships {
		ships[i] = shipText(ship)
	}
	return "ships " + strings.Join(ships, ", ")
}

func shipText(ship api.Ship) string {
	words := []string{fmt.Sprintf("#%d", ship.Number)}
	if ship.Project == nil || ship.Milestone == nil {
		words = append(words, "not linked")
	} else {
		words = append(words, printable(*ship.Project), printable(*ship.Milestone))
	}
	if ship.BlockedBy != nil {
		words = append(words, "blocked by", pullRefText(*ship.BlockedBy))
	}
	if ship.Held {
		words = append(words, "held")
	}
	return strings.Join(words, " ")
}

func pullRefText(ref api.PullRef) string {
	if ref.Number == nil {
		return printable(ref.Name)
	}
	return fmt.Sprintf("%s #%d", printable(ref.Name), *ref.Number)
}

// cardAfterwards is what a deploy of the card unblocks and when it last deployed, or "" when it has neither. The
// date is in UTC, the day the Overview shows, whatever this computer's zone.
func cardAfterwards(card api.QueueCard) string {
	var parts []string
	if len(card.Unblocks) > 0 {
		refs := make([]string, len(card.Unblocks))
		for i, ref := range card.Unblocks {
			refs[i] = pullRefText(ref)
		}
		parts = append(parts, "unblocks "+strings.Join(refs, ", "))
	}
	if card.LastDeployedAt != nil {
		parts = append(parts, "last deployed "+card.LastDeployedAt.UTC().Format("Jan 2"))
	}
	return strings.Join(parts, " · ")
}

// projectsText is a row per project: name, `1 of 4`, `2 · <title>`, the state's label and the next step, with `-`
// for what a project has none of. A project whose design waits for approvals ends with ` · design not validated`
// after its next step, or `design not validated` in place of the `-`.
func projectsText(projects []api.ProjectRow) string {
	rows := make([][]string, len(projects))
	for i, p := range projects {
		rows[i] = []string{printable(p.Name), fmt.Sprintf("%d of %d", p.Deployed, p.Total), "-", "-", "-"}
		if p.Current != nil {
			rows[i][2] = fmt.Sprintf("%d · %s", p.Current.Number, printable(p.Current.Title))
			rows[i][3] = printable(p.Current.StateLabel)
		}
		if p.NextStep != nil {
			rows[i][4] = printable(p.NextStep.Text)
		}
		if designPending(p.Design) {
			rows[i][4] = withDesignWarning(p.NextStep)
		}
	}
	return table(rows)
}

// table prints rows under a two-space indent. The first column is padded to its longest value plus firstColumnGap,
// every other column but the last to its longest plus otherColumnGap, and the last is not padded.
func table(rows [][]string) string {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}

	var b strings.Builder
	for _, row := range rows {
		b.WriteString("  ")
		for i, cell := range row {
			switch i {
			case len(row) - 1:
				b.WriteString(cell)
			case 0:
				b.WriteString(pad(cell, widths[i]+firstColumnGap))
			default:
				b.WriteString(pad(cell, widths[i]+otherColumnGap))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// printableList is names the server sent, each printable, on one line.
func printableList(names []string) string {
	shown := make([]string, len(names))
	for i, name := range names {
		shown[i] = printable(name)
	}
	return strings.Join(shown, ", ")
}

// pad appends spaces to text until it is width characters long. It counts characters, not bytes, since titles hold
// multi-byte ones such as the middle dot.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))
}

// projectStatusText is the project's header, its owner, a line when its design isn't validated, and its next step, then
// each milestone with its steps, and with its owner when that isn't the project's.
func projectStatusText(project api.ProjectStatus) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %d of %d deployed", printable(project.Name), project.Deployed, project.Total)
	switch project.Group {
	case "finished":
		b.WriteString(" · Finished")
	case "archived":
		b.WriteString(" · Archived")
	}
	b.WriteString("\n")
	if project.Owner != nil {
		fmt.Fprintf(&b, "Owner: %s\n", ownerText(project.Owner))
	}
	if designPending(project.Design) {
		fmt.Fprintf(&b, "Design not validated · %d of %d approvals\n", project.Design.Approvals, project.Design.Required)
	}
	if project.NextStep != nil {
		fmt.Fprintf(&b, "Next: %s\n", nextStepText(*project.NextStep))
	}
	if len(project.Milestones) > 0 {
		b.WriteString("\n")
	}
	for _, m := range project.Milestones {
		fmt.Fprintf(&b, "%d · %s  %s\n", m.Number, printable(m.Title), printable(m.StateLabel))
		if !samePerson(m.Owner, project.Owner) {
			fmt.Fprintf(&b, "    Owner: %s\n", ownerText(m.Owner))
		}
		for _, step := range m.Steps {
			b.WriteString(stepText(step))
		}
		if m.NextStep != nil {
			fmt.Fprintf(&b, "    Next: %s\n", nextStepText(*m.NextStep))
		}
	}
	return b.String()
}

// samePerson is whether a and b are one person, or both nobody.
func samePerson(a, b *api.Owner) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Email == b.Email
}

// ownerText is an owner and since when, or nobody.
func ownerText(owner *api.Owner) string {
	if owner == nil {
		return "nobody"
	}
	return printable(owner.Email) + " since " + sinceDay(owner)
}

// sinceDay is the day someone became an owner, in UTC.
func sinceDay(owner *api.Owner) string {
	return owner.Since.UTC().Format("Jan 2")
}

// designPending is whether the server reports the project's design as waiting for approvals.
func designPending(design *api.Design) bool {
	return design != nil && design.State == "pending"
}

// withDesignWarning is the projects table's last cell for a project whose design isn't validated: its next step, if
// it has one, then the warning.
func withDesignWarning(next *api.NextStep) string {
	if next == nil {
		return "design not validated"
	}
	return printable(next.Text) + " · design not validated"
}

func nextStepText(next api.NextStep) string {
	if next.Meta == "" {
		return printable(next.Text)
	}
	return printable(next.Text) + " · " + printable(next.Meta)
}

// stepText is a line per pull request on the step, or one saying it has none.
func stepText(step api.StepStatus) string {
	name := printable(step.Repo)
	if step.App != nil {
		name += " / " + printable(*step.App)
	}
	if len(step.PullRequests) == 0 {
		return fmt.Sprintf("    %s  no PR yet\n", name)
	}
	var b strings.Builder
	for _, pr := range step.PullRequests {
		fmt.Fprintf(&b, "    %s  #%d  %s\n", name, pr.Number, printable(pr.StatusLabel))
	}
	return b.String()
}
