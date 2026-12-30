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

// checkCheckout finds the checkout and holds its origin to the repo the person named: its path, then its server. An
// origin on another server is the person's to accept, and nobody else's. Only a Cadre that sends no address for the repo
// leaves the path alone to decide.
func (s *session) checkCheckout(ctx context.Context, d *deployment, flags deployFlags) error {
	checkout, err := git.Open(ctx)
	if err != nil {
		return d.notACheckout(err)
	}
	address, err := checkout.OriginAddress(ctx)
	if err != nil {
		return d.notACheckout(err)
	}
	d.checkout = checkout

	if d.repository.URL == "" {
		if !endsInFullName(address, d.repository) {
			return d.notACheckout(git.ErrNotACheckout)
		}
		return nil
	}
	home, _ := git.ParseRemote(d.repository.URL)
	origin, ok := git.ParseRemote(address)
	if home.Host == "" || !ok || !hasPathOf(origin, address, home, d.repository) {
		return d.notACheckout(git.ErrNotACheckout)
	}
	return s.confirmServer(ctx, d, origin, home, flags)
}

// endsInFullName reports whether one of the names address can give a repo is the repo's full name.
func endsInFullName(address string, repo api.Repository) bool {
	return slices.ContainsFunc(git.RepositoryNames(address), func(name string) bool {
		return strings.EqualFold(name, repo.GitHubFullName)
	})
}

// hasPathOf reports whether origin, read from address, is at the repo's path: its full name, or the path of its own
// address, home, which holds the folder a server sits under. ssh leaves that folder out, and https has it. A local
// folder's path is the person's own, so only its end counts. A repo whose full name is a bare name has no path yet.
func hasPathOf(origin git.Remote, address string, home git.Remote, repo api.Repository) bool {
	if origin.Host == "" {
		return endsInFullName(address, repo)
	}
	if !strings.Contains(repo.GitHubFullName, "/") {
		return false
	}
	return strings.EqualFold(origin.Path, repo.GitHubFullName) || strings.EqualFold(origin.Path, home.Path)
}

// confirmServer lets origin through when it is on home's server, and otherwise names both and asks. The server can be
// right under another name, so it is a question. Only a person at a terminal answers it: --yes, an agent or a script
// never deploys from another server.
func (s *session) confirmServer(ctx context.Context, d *deployment, origin, home git.Remote, flags deployFlags) error {
	where := "a folder on this computer"
	if origin.Host != "" {
		if origin.Host == home.Host {
			return nil
		}
		server := d.checkout.Server(ctx, origin)
		if server == home.Host {
			return nil
		}
		where = "on " + oneLine(server)
	}
	out := s.env.Stderr
	fmt.Fprintf(out, "This checkout's origin is %s, and Cadre has %s on %s.\n", where, oneLine(d.repository.GitHubFullName), home.Host)
	if flags.yes || !s.env.stdinIsTerminal() {
		return fmt.Errorf("%s To deploy from this checkout anyway, run %s.", msgNotDeployed, byHand(d.repository, flags))
	}
	fmt.Fprint(out, "Deploy it anyway? [y/N] ")
	if !s.answeredYes(out) {
		return errors.New(msgNotDeployed)
	}
	return nil
}

// byHand is the deploy that was run, as a command for the person to run where they can be asked.
func byHand(repo api.Repository, flags deployFlags) string {
	command := "cadre deploy " + oneLine(repo.Name)
	if flags.app != "" {
		command += " --app " + oneLine(flags.app)
	}
	if flags.all {
		command += " --all"
	}
	if flags.org != "" {
		command += " --org " + oneLine(flags.org)
	}
	command += " in your own terminal"
	if flags.yes {
		command += ", without --yes"
	}
	return command
}

// notACheckout is the refusal for git.ErrNotACheckout. Any other error, such as a missing git, stays as it is.
func (d *deployment) notACheckout(err error) error {
	if errors.Is(err, git.ErrNotACheckout) {
		return fmt.Errorf("This folder isn't a checkout of %s. Run cadre deploy in one.", oneLine(d.repository.GitHubFullName))
	}
	return err
}
