package cli_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	webShopURL    = `"https://gitlab.acme.com/acme/web/shop-api"`
	otherServer   = "This checkout's origin is on evil.example, and Cadre has acme/web/shop-api on gitlab.acme.com.\n"
	serverAsked   = "Deploy it anyway? [y/N] "
	serverRefused = "Not deployed. To deploy from this checkout anyway, run cadre deploy colette-api in your own terminal.\n"
	notWebShop    = "This folder isn't a checkout of acme/web/shop-api. Run cadre deploy in one.\n"
	unreadable    = "cadre can't tell which server this checkout's origin is on. Clone acme/web/shop-api again with " +
		"git clone 'https://gitlab.acme.com/acme/web/shop-api', and run cadre deploy there.\n"
)

// newWebShopRig is a deployRig for acme/web/shop-api on gitlab.acme.com, whose clone has its origin at address.
func newWebShopRig(t *testing.T, address string) *deployRig {
	t.Helper()
	r := newDeployRig(t)
	r.originAt(address)
	r.fullName, r.url = "acme/web/shop-api", webShopURL
	return r
}

// forCase readies the rig for one more case of a test whose cases deploy nothing, so they can share its clone: t is the
// case's own, and the clone's origin moves to address.
func (r *deployRig) forCase(t *testing.T, address string) {
	t.Helper()
	r.t = t
	r.h.out.Reset()
	r.h.errb.Reset()
	r.h.deps.Stdin, r.h.deps.Terminal = strings.NewReader(""), nil
	for _, left := range []string{r.log, r.sshAsked()} {
		if err := os.Remove(left); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	r.git(r.clone, "remote", "set-url", "origin", address)
}

func (r *deployRig) sshAsked() string { return filepath.Join(r.root, "ssh-asked") }

// sshSays is the server that ssh's configuration gives for whatever host it is asked about.
func (r *deployRig) sshSays(server string) { r.t.Setenv("FAKE_SSH_HOST", server) }

func (r *deployRig) assertSSHNotAsked() {
	r.t.Helper()
	if raw, err := os.ReadFile(r.sshAsked()); !errors.Is(err, fs.ErrNotExist) {
		r.t.Errorf("ssh was asked %q (%v)", raw, err)
	}
}

// types puts a person at a terminal, who types text.
func (r *deployRig) types(text string) {
	r.h.deps.Stdin = strings.NewReader(text)
	r.h.deps.Terminal = func() bool { return true }
}

// assertDeployed checks that fly deployed and that nothing was asked before it.
func (r *deployRig) assertDeployed(code int) {
	r.t.Helper()
	if code != 0 {
		r.t.Fatalf("code = %d, stderr %q", code, r.h.errb)
	}
	r.flyRan()
	if strings.Contains(r.h.errb.String()+r.h.out.String(), "origin is") {
		r.t.Errorf("asked about the server: %q %q", r.h.errb, r.h.out)
	}
}

func TestDeployFromTheReposServer(t *testing.T) {
	const (
		shop    = "acme/shop-api"
		webShop = "acme/web/shop-api"
	)
	for _, tc := range []struct{ name, origin, fullName, url string }{
		{"over ssh", "git@gitlab.acme.com:acme/web/shop-api.git", webShop, webShopURL},
		{"on another port", "ssh://git@gitlab.acme.com:2222/acme/web/shop-api.git", webShop, webShopURL},
		{"in another case", "git@GitLab.Acme.com:Acme/Web/Shop-API.git", webShop, webShopURL},
		{"a server under a path, over ssh in another case", "git@code.acme.com:Acme/Shop-API.git", shop, `"https://code.acme.com/git/acme/shop-api"`},
		{"a server under a path, with it", "ssh://git@code.acme.com/Git/acme/shop-api.git", shop, `"https://code.acme.com/git/acme/shop-api"`},
		{"GitHub on port 443", "ssh://git@ssh.github.com:443/acme/shop-api.git", shop, `"https://github.com/acme/shop-api"`},
		{"GitLab on port 443", "ssh://git@altssh.gitlab.com:443/acme/web/shop-api.git", webShop, `"https://gitlab.com/acme/web/shop-api"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newWebShopRig(t, tc.origin)
			r.fullName, r.url = tc.fullName, tc.url

			r.assertDeployed(r.deploy())
			r.assertSSHNotAsked()
		})
	}
}

func TestDeployThroughAnSSHAliasOfTheReposServer(t *testing.T) {
	r := newWebShopRig(t, "git@GitLab-Work:acme/web/shop-api.git")
	r.sshSays("gitlab.acme.com")

	r.assertDeployed(r.deploy())
	if raw, _ := os.ReadFile(r.sshAsked()); string(raw) != "-G -- git@GitLab-Work\n" {
		t.Errorf("ssh was asked %q", raw)
	}
}

// The clone is on a branch, so the next check refuses it before anything is fetched.
func TestDeployFromTheReposServerOverHTTPS(t *testing.T) {
	for _, tc := range []struct{ name, origin, fullName, url string }{
		{"with a token and a port", "https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git", "acme/web/shop-api", webShopURL},
		{"a server under a path", "https://code.acme.com/git/acme/shop-api", "acme/shop-api", `"https://code.acme.com/git/acme/shop-api"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newWebShopRig(t, tc.origin)
			r.fullName, r.url = tc.fullName, tc.url
			r.anotherBranch()

			r.assertRefused(r.deploy(), refusedBranch)
			r.assertSSHNotAsked()
		})
	}
}

func TestDeployRefusesAnotherPathWhateverTheServer(t *testing.T) {
	r := newWebShopRig(t, "")
	for _, tc := range []struct{ name, origin string }{
		{"on the repo's server", "git@gitlab.acme.com:x/acme/web/shop-api.git"},
		{"through an ssh alias", "git@gitlab-work:x/acme/web/shop-api.git"},
		{"on another server", "https://evil.example/x/acme/web/shop-api"},
		{"another subgroup", "git@gitlab.acme.com:acme/app/shop-api.git"},
		{"the end of the path", "git@gitlab.acme.com:web/shop-api.git"},
		{"a password in the path", "https://gitlab.acme.com/to/ken@acme/web/shop-api"},
		{"a local folder", "/tmp/web/shop-web.git"},
		{"a local folder with an owner that ends the same", "/tmp/my-acme/web/shop-api.git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.forCase(t, tc.origin)
			r.sshSays("gitlab.acme.com")
			r.types("y\n")

			r.assertRefused(r.deploy(), notWebShop)
			r.assertSSHNotAsked()
		})
	}
}

// The refusal sends the person to a new clone, whose code can only come from the repo's server: a new address for this
// origin would leave another server's code in the folder. It shows nothing of the origin, which can hold a password.
func TestDeployRefusesAnOriginGitMayReadAnotherWay(t *testing.T) {
	r := newWebShopRig(t, "")
	for _, tc := range []struct{ name, origin string }{
		{"a host that ends at a #", "https://evil.example#@gitlab.acme.com/acme/web/shop-api.git"},
		{"a host that ends at a ?", "https://evil.example?@gitlab.acme.com/acme/web/shop-api.git"},
		{"a host in an encoded path", "ssh://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git"},
		{"a host in brackets", "[evil.example]x@gitlab.acme.com:acme/web/shop-api.git"},
		{"a host in brackets after a user", "x@[evil.example]y@gitlab.acme.com:acme/web/shop-api.git"},
		{"a host in brackets in a URL", "ssh://[evil.example]x@gitlab.acme.com/acme/web/shop-api.git"},
		{"an empty port", "https://gitlab.acme.com:/acme/web/shop-api.git"},
		{"an ssh password", "ssh://git:token@gitlab.acme.com/acme/web/shop-api.git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.forCase(t, tc.origin)
			r.types("y\n")

			r.assertRefused(r.deploy(), unreadable)
			r.assertSSHNotAsked()
		})
	}
	t.Run("an address that can't be pasted", func(t *testing.T) {
		r.forCase(t, "https://gitlab.acme.com:/acme/web/shop-api.git")
		r.url = `"https://gitlab.acme.com/acme/web/shop-api'$(x)"`

		r.assertRefused(r.deploy(), strings.Replace(unreadable, "'https://gitlab.acme.com/acme/web/shop-api'", "<its address>", 1))
	})
}

// git fetches such an origin through a program, whatever its address says.
func TestDeployRefusesAnOriginFetchedThroughAHelper(t *testing.T) {
	r := newWebShopRig(t, "git@gitlab.acme.com:acme/web/shop-api.git")
	r.git(r.clone, "config", "remote.origin.vcs", "other")
	r.types("y\n")

	r.assertRefused(r.deploy(), unreadable)

	t.Run("another repo's checkout", func(t *testing.T) {
		r.forCase(t, "git@gitlab.acme.com:someone/else.git")

		r.assertRefused(r.deploy(), notWebShop)
	})
}

// A repo with no path yet has an address that ends in its bare name, which is no checkout's path.
func TestDeployRefusesACheckoutOfARepoWithNoPathYet(t *testing.T) {
	r := newWebShopRig(t, "")
	r.fullName, r.url = "shop-api", `"https://github.com/shop-api"`
	for _, origin := range []string{"git@github.com:acme/shop-api.git", "git@github.com:shop-api.git"} {
		t.Run(origin, func(t *testing.T) {
			r.forCase(t, origin)

			r.assertRefused(r.deploy(), "This folder isn't a checkout of shop-api. Run cadre deploy in one.\n")
		})
	}
}

func TestDeployFromAnotherServerAsks(t *testing.T) {
	const origin = "git@evil.example:acme/web/shop-api.git"
	for _, yes := range []string{"y\n", "Yes\n"} {
		t.Run("a yes, "+strings.TrimSpace(yes), func(t *testing.T) {
			r := newWebShopRig(t, origin)
			r.types(yes)

			if code := r.deploy(); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, r.h.errb)
			}
			r.flyRan()
			if !strings.HasPrefix(r.h.errb.String(), otherServer+serverAsked) {
				t.Errorf("stderr = %q", r.h.errb)
			}
		})
	}
	r := newWebShopRig(t, origin)
	for _, tc := range []struct{ name, typed, ending string }{
		{"a no", "n\n", ""}, {"an empty line", "\n", ""}, {"an answer cut short", "y", "\n"}, {"nothing", "", "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.forCase(t, origin)
			r.types(tc.typed)

			r.assertRefused(r.deploy(), otherServer+serverAsked+tc.ending+refusedAnswer)
		})
	}
}

// The person's own terminal may not have the CADRE_ORG that this run had.
func TestTheCommandToRunByHandNamesTheOrganization(t *testing.T) {
	r := newWebShopRig(t, "git@evil.example:acme/web/shop-api.git")
	getenv := r.h.deps.Getenv
	r.h.deps.Getenv = func(key string) string {
		if key == "CADRE_ORG" {
			return "colette"
		}
		return getenv(key)
	}

	r.assertRefused(r.deploy(), otherServer+"Not deployed. To deploy from this checkout anyway, run cadre deploy colette-api --org colette in your own terminal.\n")
}

// With no app to deploy there is nothing to accept, so the refusal that says so comes without a question.
func TestDeployFromAnotherServerWithNoAppAsksNothing(t *testing.T) {
	r := newWebShopRig(t, "git@evil.example:acme/web/shop-api.git")
	r.targets = ""
	r.types("y\n")

	r.assertRefused(r.deploy(), refusedNoTarget)
}

// A yes to the server is no yes to what the pull requests need first.
func TestDeployFromAnotherServerStillAsksAboutOpenItems(t *testing.T) {
	r := newWebShopRig(t, "git@evil.example:acme/web/shop-api.git")
	r.items = openItems
	r.types("y\nn\n")

	code := r.deploy()

	r.h.assertOutput(t, code, 1, openItemsText+deployQuestion, otherServer+serverAsked+refusedAnswer)
	r.assertNoDeploy()
}

func TestDeployFromAnotherServerIsRefusedWithNobodyToAsk(t *testing.T) {
	const run = "Not deployed. To deploy from this checkout anyway, run cadre deploy colette-api"
	r := newWebShopRig(t, "")
	for _, tc := range []struct {
		name     string
		terminal bool
		flags    []string
		want     string
	}{
		{"no terminal", false, nil, serverRefused},
		{"--yes, no terminal", false, []string{"--yes"}, run + " in your own terminal, without --yes.\n"},
		{"--yes at a terminal", true, []string{"--yes"}, run + " in your own terminal, without --yes.\n"},
		{"--json", false, []string{"--json"}, serverRefused},
		{"--app", false, []string{"--app", "colette-api-prod"}, run + " --app colette-api-prod in your own terminal.\n"},
		{"--all", false, []string{"--all"}, run + " --all in your own terminal.\n"},
		{"--org", false, []string{"--org", "colette"}, run + " --org colette in your own terminal.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.forCase(t, "git@evil.example:acme/web/shop-api.git")
			r.types("y\n")
			r.h.deps.Terminal = func() bool { return tc.terminal }

			r.assertRefused(r.deploy(tc.flags...), otherServer+tc.want)
		})
	}
}

func TestTheQuestionNamesTheServer(t *testing.T) {
	const has = ", and Cadre has acme/web/shop-api on gitlab.acme.com.\n"
	r := newWebShopRig(t, "")
	for _, tc := range []struct{ name, origin, sshSays, where string }{
		{"what an alias stands for", "git@gitlab-work:acme/web/shop-api.git", "evil.example", "on evil.example"},
		{"an alias ssh doesn't know", "git@gitlab-work:acme/web/shop-api.git", "", "on gitlab-work"},
		{"without the user, the token or the port", "https://ada:token@evil.example:8443/acme/web/shop-api.git", "", "on evil.example"},
		{"what ssh says, on one line", "git@gitlab-work:acme/web/shop-api.git", "evil\x1b[2K.example", "on evil [2k.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.forCase(t, tc.origin)
			r.sshSays(tc.sshSays)

			r.assertRefused(r.deploy(), "This checkout's origin is "+tc.where+has+serverRefused)
		})
	}
}

func TestDeployFromALocalFolderAsks(t *testing.T) {
	const asked = "This checkout's origin is a folder on this computer, and Cadre has colette-club/colette-api on github.com.\n"
	t.Run("a yes", func(t *testing.T) {
		r := newDeployRig(t)
		r.url = `"https://github.com/colette-club/colette-api"`
		r.types("y\n")

		if code := r.deploy(); code != 0 {
			t.Fatalf("code = %d, stderr %q", code, r.h.errb)
		}
		r.flyRan()
		if !strings.HasPrefix(r.h.errb.String(), asked+serverAsked) {
			t.Errorf("stderr = %q", r.h.errb)
		}
	})
	t.Run("nobody to ask", func(t *testing.T) {
		r := newDeployRig(t)
		r.url = `"https://github.com/colette-club/colette-api"`

		r.assertRefused(r.deploy(), asked+serverRefused)
	})
	t.Run("a repo in a subgroup, in another case", func(t *testing.T) {
		r := newWebShopRig(t, "/srv/git/Acme/Web/Shop-API.git")

		r.assertRefused(r.deploy(), "This checkout's origin is a folder on this computer, and Cadre has acme/web/shop-api on gitlab.acme.com.\n"+serverRefused)
	})
}

func TestTheQuestionComesBeforeTheFetch(t *testing.T) {
	r := newWebShopRig(t, "git@evil.example:acme/web/shop-api.git")
	r.originGone()

	r.assertRefused(r.deploy(), otherServer+serverRefused)
}

// Without the repo's address there is nothing to compare: the path alone decides, as it did before Cadre sent one.
func TestDeployWhenCadreSendsNoAddress(t *testing.T) {
	for _, tc := range []struct{ name, url string }{
		{"an older server", ""}, {"null", "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newWebShopRig(t, "git@evil.example:x/acme/web/shop-api.git")
			r.url = tc.url

			r.assertDeployed(r.deploy())
			r.assertSSHNotAsked()
		})
	}
}

// An address that is there and can't be compared is no reason to skip the comparison.
func TestDeployWhenCadresAddressCantBeRead(t *testing.T) {
	r := newWebShopRig(t, "")
	for _, url := range []string{
		`"file:///acme/web/shop-api"`, `"gitlab.acme.com/acme/web/shop-api"`, `"https://gitl\u0430b.acme.com/acme/web/shop-api"`,
		`"https://[::1%\u001b[31m]/acme/web/shop-api"`,
	} {
		t.Run(url, func(t *testing.T) {
			r.forCase(t, "git@evil.example:acme/web/shop-api.git")
			r.url = url
			r.types("y\n")

			r.assertRefused(r.deploy(), notWebShop)
		})
	}
}

// Cadre's names reach the question from outside, so an escape or a new line in one can't forge what follows.
func TestTheQuestionShowsCadresNamesOnOneLine(t *testing.T) {
	r := newWebShopRig(t, "git@evil.example:acme/web/shop-api.git")
	r.fullName = `acme/web/shop-api\u001b[2J\nFake`
	r.name = "shop\x1b[2J\nFake"
	r.targets = `{"platform":"fly","name":"prod\u001b[2J\nFake","settings":{"app":"prod"},"tracked":true}`
	r.resolves = map[string]string{"prod": "prod\x1b[2J\nFake"}

	r.assertRefused(r.deploy("--app", "prod"),
		"This checkout's origin is on evil.example, and Cadre has acme/web/shop-api [2J Fake on gitlab.acme.com.\n"+
			"Not deployed. To deploy from this checkout anyway, run cadre deploy shop [2J Fake --app prod [2J Fake in your own terminal.\n")
}

func TestVercelDeployFromAnotherServer(t *testing.T) {
	newRig := func(t *testing.T) *vercelRig {
		r := newVercelRig(t)
		r.originAt("git@evil.example:acme/web/shop-api.git")
		r.fullName, r.url = "acme/web/shop-api", webShopURL
		return r
	}
	t.Run("a yes builds and promotes", func(t *testing.T) {
		r := newRig(t)
		r.types("y\n")

		if code := r.deploy("--all"); code != 0 {
			t.Fatalf("code = %d, stderr %q", code, r.h.errb)
		}
		if promoted := r.promotions(); len(promoted) != 2 {
			t.Errorf("promotions = %q", promoted)
		}
		if !strings.HasPrefix(r.h.errb.String(), otherServer+serverAsked) {
			t.Errorf("stderr = %q", r.h.errb)
		}
	})
	t.Run("a no", func(t *testing.T) {
		r := newRig(t)
		r.types("n\n")

		r.assertVercelRefused(r.deploy("--all"), otherServer+serverAsked+refusedAnswer)
	})
	const run = "Not deployed. To deploy from this checkout anyway, run cadre deploy colette-api --all in your own terminal"
	t.Run("no terminal", func(t *testing.T) {
		r := newRig(t)
		r.assertVercelRefused(r.deploy("--all"), otherServer+run+".\n")
	})
	t.Run("--yes at a terminal", func(t *testing.T) {
		r := newRig(t)
		r.types("y\n")
		r.assertVercelRefused(r.deploy("--all", "--yes"), otherServer+run+", without --yes.\n")
	})
}
