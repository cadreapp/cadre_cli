package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/cadreapp/cadre_cli/internal/api"
)

// runProject dispatches `project create <file>`, `pull <slug> [-o <file>]`, `update <file>`,
// `archive <slug>`, `unarchive <slug>` and `claim <slug> --milestone <n> [--anyway]`.
func runProject(env Env, asJSON bool, org string, args []string) int {
	if len(args) == 0 {
		return showHelp(env, []string{"project"})
	}
	rest := args[1:]
	switch args[0] {
	case "create":
		return runCommand(env, asJSON, org, "project create", rest, 1, createProject)
	case "pull":
		output, rest, ok := takeFlag(rest, "-o")
		if !ok {
			return usageError(env, "project pull")
		}
		return runCommand(env, asJSON, org, "project pull", rest, 1, func(ctx context.Context, s *session, a []string) int {
			return pullProject(ctx, s, a[0], output)
		})
	case "update":
		return runCommand(env, asJSON, org, "project update", rest, 1, updateProject)
	case "archive":
		return runCommand(env, asJSON, org, "project archive", rest, 1, func(ctx context.Context, s *session, a []string) int {
			return archiveProject(ctx, s, a[0], true)
		})
	case "unarchive":
		return runCommand(env, asJSON, org, "project unarchive", rest, 1, func(ctx context.Context, s *session, a []string) int {
			return archiveProject(ctx, s, a[0], false)
		})
	case "claim":
		return runClaim(env, asJSON, org, rest)
	default:
		return unknownCommand(env, "project", args[0])
	}
}

func pullProject(ctx context.Context, s *session, slug, output string) int {
	pulled, err := s.client.PullProject(ctx, slug)
	if errors.Is(err, api.ErrProjectNotFound) {
		return s.projectNotFound(slug)
	}
	if err != nil {
		return s.failAPI(err)
	}

	file, err := projectFileText(pulled.File)
	if err != nil {
		return fail(s.env, err)
	}
	if output != "" {
		if err := os.WriteFile(output, file, 0o644); err != nil {
			return fail(s.env, fmt.Errorf("cannot write %s: %w", output, err))
		}
		fmt.Fprintf(s.progress(), "Pulled %s (version %d) to %s.\n", slug, pulled.File.Version, output)
	}

	switch {
	case s.asJSON:
		fmt.Fprint(s.env.Stdout, string(pulled.Raw))
	case output == "":
		s.printStored(string(file))
	}
	return 0
}

// projectFileText is the file pull writes: 2-space indented, keys in ProjectFile's order, no HTML escaping.
func projectFileText(file api.ProjectFile) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(file); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func updateProject(ctx context.Context, s *session, args []string) int {
	body, err := os.ReadFile(args[0])
	if err != nil {
		return fail(s.env, fmt.Errorf("cannot read %s: %w", args[0], err))
	}
	var file struct {
		Slug    string `json:"slug"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(body, &file); err != nil {
		return fail(s.env, fmt.Errorf("%s is not valid JSON", args[0]))
	}
	if file.Slug == "" {
		fmt.Fprintf(s.env.Stderr, "%s has no slug.\n", args[0])
		return 1
	}
	slug := printable(file.Slug) // the file is project pull's, so its text is the server's
	updated, err := s.client.UpdateProject(ctx, file.Slug, body)
	var changed *api.ProjectChangedError
	switch {
	case errors.Is(err, api.ErrProjectNotFound):
		return s.projectNotFound(slug)
	case errors.Is(err, api.ErrProjectArchived):
		fmt.Fprintf(s.env.Stderr, "%s is archived. Run cadre project unarchive %s first.\n", slug, slug)
		return 1
	case errors.As(err, &changed):
		fmt.Fprintf(s.env.Stderr, "%s changed since you pulled it (version %d, now %d). Pull it again.\n", slug, file.Version, changed.Version)
		return 1
	case err != nil:
		return s.failAPI(err)
	}

	if s.asJSON {
		fmt.Fprint(s.env.Stdout, string(updated.Raw))
		return 0
	}
	fmt.Fprintf(s.env.Stdout, "Updated %s to version %d: %s\n", printable(updated.Slug), updated.Version, printable(updated.URL))
	return 0
}

func archiveProject(ctx context.Context, s *session, slug string, archive bool) int {
	call := s.client.UnarchiveProject
	if archive {
		call = s.client.ArchiveProject
	}
	done, err := call(ctx, slug)
	if errors.Is(err, api.ErrProjectNotFound) {
		return s.projectNotFound(slug)
	}
	if err != nil {
		return s.failAPI(err)
	}

	switch {
	case s.asJSON:
		fmt.Fprint(s.env.Stdout, string(done.Raw))
	case archive:
		fmt.Fprintf(s.env.Stdout, "Archived %s. Run cadre project unarchive %s to bring it back.\n", printable(done.Slug), printable(done.Slug))
	default:
		fmt.Fprintf(s.env.Stdout, "Unarchived %s: %s\n", printable(done.Slug), printable(done.URL))
	}
	return 0
}

func runClaim(env Env, asJSON bool, org string, args []string) int {
	args, anyway := splitBoolFlag(args, "--anyway")
	number, args, ok := takeFlag(args, "--milestone")
	if !ok {
		return usageError(env, "project claim")
	}
	milestone, ok := parseMilestoneNumber(number)
	if !ok {
		return usageError(env, "project claim")
	}
	return runCommand(env, asJSON, org, "project claim", args, 1, func(ctx context.Context, s *session, a []string) int {
		return claimMilestone(ctx, s, a[0], milestone, anyway)
	})
}

func claimMilestone(ctx context.Context, s *session, slug string, milestone int, anyway bool) int {
	claimed, err := s.client.ClaimMilestone(ctx, slug, milestone, anyway)
	switch {
	case errors.Is(err, api.ErrProjectNotFound):
		return s.projectNotFound(slug)
	case errors.Is(err, api.ErrMilestoneNotFound):
		return s.milestoneNotFound(slug, milestone)
	case err != nil:
		return s.failAPI(err)
	}

	if s.asJSON {
		fmt.Fprint(s.env.Stdout, string(claimed.Raw))
		return 0
	}
	fmt.Fprint(s.env.Stdout, claimText(claimed, anyway))
	return 0
}

// claimText says what a claim, made with --anyway or not, took and whose the milestone is. Taking the project takes its
// milestone too, unless that one stays someone else's, which a second line then says.
func claimText(claimed api.Claimed, anyway bool) string {
	slug := printable(claimed.Slug)
	switch {
	case claimed.Claimed == "project" && claimed.Yours:
		return fmt.Sprintf("You own %s now.\n", slug)
	case claimed.Claimed == "project":
		return fmt.Sprintf("You own %s now.\n%s", slug, milestoneOwnerText(claimed, anyway))
	case claimed.Claimed == "milestone":
		return fmt.Sprintf("Milestone %d of %s is yours now.\n", claimed.Milestone, slug)
	case claimed.Yours:
		return fmt.Sprintf("You already own milestone %d of %s.\n", claimed.Milestone, slug)
	default:
		return milestoneOwnerText(claimed, anyway)
	}
}

// milestoneOwnerText says whose a milestone is that isn't the caller's. Only a done one can be nobody's, since a claim
// takes any other. A claim with anyway leaves one to its owner only when it is under way or done.
func milestoneOwnerText(claimed api.Claimed, anyway bool) string {
	owner := claimed.MilestoneOwner
	if owner == nil {
		return fmt.Sprintf("Milestone %d of %s is done, and nobody owns it.\n", claimed.Milestone, printable(claimed.Slug))
	}
	stays := ""
	switch {
	case claimed.UnderWay:
		stays = "; it's under way, so it stays theirs"
	case anyway:
		stays = "; it's done, so it stays theirs"
	}
	return fmt.Sprintf("%s owns milestone %d of %s since %s%s.\n",
		printable(owner.Email), claimed.Milestone, printable(claimed.Slug), sinceDay(owner), stays)
}

func (s *session) projectNotFound(slug string) int {
	fmt.Fprintf(s.env.Stderr, "No project %s on %s.\n", slug, s.baseURL)
	return 1
}

func createProject(ctx context.Context, s *session, args []string) int {
	body, err := os.ReadFile(args[0])
	if err != nil {
		return fail(s.env, fmt.Errorf("cannot read %s: %w", args[0], err))
	}
	if !json.Valid(body) {
		return fail(s.env, fmt.Errorf("%s is not valid JSON", args[0]))
	}
	created, err := s.client.CreateProject(ctx, body)
	if err != nil {
		return s.failAPI(err)
	}

	if s.asJSON {
		fmt.Fprint(s.env.Stdout, string(created.Raw))
		return 0
	}
	fmt.Fprintf(s.env.Stdout, "Registered %s with %d milestones: %s\n", printable(created.Slug), created.Milestones, printable(created.URL))
	return 0
}
