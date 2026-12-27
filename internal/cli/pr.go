package cli

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/cadreapp/cadre_cli/internal/api"
)

// runPr dispatches `pr link <pr-url> (<project>/<n> [--app <name>]|--none)`.
func runPr(env Env, asJSON bool, org string, args []string) int {
	switch {
	case len(args) == 0:
		return showHelp(env, []string{"pr"})
	case args[0] != "link":
		return unknownCommand(env, "pr", args[0])
	}
	return runLink(env, asJSON, org, args[1:])
}

func runLink(env Env, asJSON bool, org string, args []string) int {
	args, none := splitBoolFlag(args, "--none")
	app, args, ok := takeFlag(args, "--app")
	if !ok || (app != "" && none) || len(args) == 0 {
		return usageError(env, "pr link")
	}
	prURL := args[0]
	milestone, rest, ok := linkTarget(args[1:], none)
	if !ok {
		return usageError(env, "pr link")
	}
	link := func(ctx context.Context, s *session, _ []string) int {
		return linkPullRequest(ctx, s, prURL, milestone, app)
	}
	return runCommand(env, asJSON, org, "pr link", rest, 0, link)
}

// linkTarget takes the milestone a link names from the arguments after the URL: none with --none, or else the
// <project>/<n> that comes first. ok is false when neither is given or the reference is not <project>/<n>;
// given both, the reference is left in rest, which then has one argument too many.
func linkTarget(rest []string, none bool) (*string, []string, bool) {
	if none {
		return nil, rest, true
	}
	if len(rest) == 0 {
		return nil, nil, false
	}
	if _, _, ok := parseSpecRef(rest[0]); !ok {
		return nil, nil, false
	}
	return &rest[0], rest[1:], true
}

func linkPullRequest(ctx context.Context, s *session, prURL string, milestone *string, app string) int {
	linked, err := s.client.LinkPullRequest(ctx, prURL, milestone, app)
	shown, host := typedAddress(prURL)
	var limited *api.RateLimitedError
	switch {
	case errors.Is(err, api.ErrMilestoneNotFound) && milestone != nil:
		fmt.Fprintf(s.env.Stderr, "No milestone %s on %s.\n", *milestone, s.baseURL)
		return 1
	case errors.Is(err, api.ErrPullRequestNotFound):
		fmt.Fprintf(s.env.Stderr, "Cadre found no pull request at %s.\n", shown)
		return 1
	case errors.Is(err, api.ErrCodeHostNotConnected):
		fmt.Fprintf(s.env.Stderr, "%s isn't connected to %s yet. An org owner sets it up on its Setup page.\n", s.baseURL, host)
		return 1
	case errors.Is(err, api.ErrCodeHostUnreachable):
		fmt.Fprintf(s.env.Stderr, "Cadre couldn't read this pull request from %s. Try again in a minute. If it keeps failing, check the connection on Cadre's Setup page.\n", host)
		return 1
	case errors.As(err, &limited):
		// The server limits linking by organization and person, not by address.
		fmt.Fprintf(s.env.Stderr, "Cadre can't read more pull requests for now. %s\n", tryAgain(limited.RetryAfter))
		return 1
	case err != nil:
		return s.failAPI(err)
	}

	switch {
	case s.asJSON:
		fmt.Fprint(s.env.Stdout, string(linked.Raw))
	case linked.Milestone == nil:
		fmt.Fprintf(s.env.Stdout, "Unlinked %s #%d.\n", printable(linked.Repo), linked.Number)
	case linked.App != nil:
		fmt.Fprintf(s.env.Stdout, "Linked %s #%d to %s %s: %s\n", printable(linked.Repo), linked.Number, printable(*linked.Milestone), printable(*linked.App), printable(text(linked.ProjectURL)))
	default:
		fmt.Fprintf(s.env.Stdout, "Linked %s #%d to %s: %s\n", printable(linked.Repo), linked.Number, printable(*linked.Milestone), printable(text(linked.ProjectURL)))
	}
	return 0
}

// addressParts cuts an address into its scheme with the slashes, its host with any port, and the rest. It matches any
// text without a new line, whatever is missing before the host.
var addressParts = regexp.MustCompile(`^(\s*(?:[a-zA-Z][a-zA-Z0-9+.-]*:)?/+)?(?:[^/?#]*@)?([^/?#]*)(.*)$`)

// typedAddress is a pull request's address as typed, without its user name and password, and the host it names, port
// included, both printable. It cuts the text because url.Parse refuses addresses the server reads, such as one ending
// in ?q=100%#50%.
func typedAddress(address string) (shown, host string) {
	parts := addressParts.FindStringSubmatch(printable(address))
	return parts[1] + parts[2] + parts[3], parts[2]
}

// text is the string p points to, or "" when p is nil.
func text(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
