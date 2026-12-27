package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/cadreapp/cadre_cli/internal/api"
)

// tokenApp is the app a deploy token is for. named is whether the person gave its name, which is else the repo's.
type tokenApp struct {
	repo, name string
	named      bool
}

func (a tokenApp) String() string {
	return a.repo + "'s app " + a.name
}

// nameHint is hint when the person named no app, and empty when they did.
func (a tokenApp) nameHint(hint string) string {
	if a.named {
		return ""
	}
	return hint
}

// tokenCommand is the command that gives the app's token.
func tokenCommand(repo, app string) string {
	return "cadre repo token " + repo + " --name " + app
}

// runRepoToken runs `repo token <repo> [--name <app>]`. Without --name, the app has the repo's name, as repo set
// names a webhook app.
func runRepoToken(env Env, asJSON bool, org string, args []string) int {
	name, rest, ok := takeFlag(args, "--name")
	if !ok {
		return usageError(env, "repo token")
	}
	return runCommand(env, asJSON, org, "repo token", rest, 1, func(ctx context.Context, s *session, a []string) int {
		app := tokenApp{repo: a[0], name: name, named: name != ""}
		if !app.named {
			app.name = app.repo
		}
		return giveToken(ctx, s, app)
	})
}

// giveToken makes the app's token and prints it with the call to add to the app's deploy. A token the app already has
// is replaced only once a person at a terminal says so.
func giveToken(ctx context.Context, s *session, app tokenApp) int {
	if !sendsSafely(s.baseURL) {
		fmt.Fprintln(s.env.Stderr, msgHTTPS)
		return 1
	}
	made, err := s.client.MakeDeployToken(ctx, app.repo, app.name, false)
	var exists *api.TokenExistsError
	if errors.As(err, &exists) {
		if !s.confirmsReplacing(app, exists) {
			return 1
		}
		if made, err = s.client.MakeDeployToken(ctx, app.repo, app.name, true); err != nil {
			return s.replaceFailure(err, app)
		}
	}
	if err != nil {
		return s.tokenFailure(err, app)
	}

	text := tokenText(app, made)
	if s.asJSON {
		text = string(made.Raw)
	}
	if _, err := fmt.Fprint(s.env.Stdout, text); err != nil {
		fmt.Fprintf(s.env.Stderr, "The token was made, but couldn't be shown: %v. Run %s again.\n", err, tokenCommand(app.repo, app.name))
		return 1
	}
	return 0
}

// confirmsReplacing says when the app's token was made and last used, and asks whether to replace it. It writes on
// stderr, as stdout may be sent to a file. Without a terminal nobody is asked: an agent or a script never replaces one.
func (s *session) confirmsReplacing(app tokenApp, exists *api.TokenExistsError) bool {
	reported := "Its deploy never reported."
	if exists.LastReportedAt != nil {
		reported = "Its deploy last reported " + utcMinute(*exists.LastReportedAt) + "."
	}
	fmt.Fprintf(s.env.Stderr, "%s already has a token, made %s. %s\n", app, utcMinute(exists.MadeAt), reported)
	if !s.env.stdinIsTerminal() {
		fmt.Fprintf(s.env.Stderr, "Kept it. To replace it, run %s in your own terminal.\n", tokenCommand(app.repo, app.name))
		return false
	}
	fmt.Fprint(s.env.Stderr, "Replace it? The old one stops working at once. [y/N] ")
	if !s.answeredYes(s.env.Stderr) {
		fmt.Fprintln(s.env.Stderr, "Kept the token.")
		return false
	}
	return true
}

func utcMinute(t time.Time) string {
	return t.UTC().Format("Jan 2, 15:04") + " UTC"
}

// tokenText is the token and the call to add to the app's deploy. The call is pasted into a shell, so an address that
// can't be quoted safely is left out of it, for the person to put in.
func tokenText(app tokenApp, made api.DeployToken) string {
	address, byHand := made.URL, ""
	if !quotable(made.URL) {
		address, byHand = "<address>", "Put in the address yourself: "+printable(made.URL)+"\n"
	}
	return fmt.Sprintf(`The token of %s, shown only this once:

  %s

1. Save it where %s's deploy runs, as the secret CADRE_DEPLOY_TOKEN.
2. Make this call once a production deploy has succeeded, from the commit it deployed:

curl --fail-with-body --retry 3 --max-time 30 \
  '%s' \
  -H "Authorization: Bearer $CADRE_DEPLOY_TOKEN" \
  -d commit="$(git rev-parse HEAD)"

It needs curl 7.76 or later. Run %s's deploys one at a time: the last report wins, so two that overlap can read as a rollback.
%s`, app, printable(made.Token), app.name, address, app.repo, byHand)
}

// replaceFailure is tokenFailure for a replacing call. Unless the server refused it, the old token may be replaced
// and the new one's text lost, so it says how to get another.
func (s *session) replaceFailure(err error, app tokenApp) int {
	code := s.tokenFailure(err, app)
	if !refused(err) {
		fmt.Fprintf(s.env.Stderr, "The old token may have stopped working. Run %s again.\n", tokenCommand(app.repo, app.name))
	}
	return code
}

// refused reports whether err is the server's refusal, which changed nothing, and not a call that broke.
func refused(err error) bool {
	var invalid *api.ValidationError
	var limited *api.RateLimitedError
	var status *api.StatusError
	switch {
	case errors.As(err, &status):
		return status.Status < http.StatusInternalServerError
	case errors.As(err, &invalid), errors.As(err, &limited):
		return true
	default:
		return errors.Is(err, api.ErrUnauthorized) || errors.Is(err, api.ErrRepositoryNotFound) ||
			errors.Is(err, api.ErrTargetNotFound) || errors.Is(err, api.ErrNoDeployTokens)
	}
}

// tokenFailure prints a failed deploy token call to stderr and returns exit code 1.
func (s *session) tokenFailure(err error, app tokenApp) int {
	var invalid *api.ValidationError
	switch {
	case errors.Is(err, api.ErrTargetNotFound):
		fmt.Fprintf(s.env.Stderr, "%s has no app %s. Run cadre repo show %s%s.\n",
			app.repo, app.name, app.repo, app.nameHint(", then pass --name <app>"))
	case errors.Is(err, api.ErrNoDeployTokens):
		fmt.Fprintf(s.env.Stderr, "%s can't make deploy tokens yet.\n", s.baseURL)
	case errors.As(err, &invalid):
		s.failAPI(err)
		fmt.Fprint(s.env.Stderr, app.nameHint("Pass --name <app> to name another app.\n"))
	default:
		return s.repoFailure(err, app.repo, "")
	}
	return 1
}
