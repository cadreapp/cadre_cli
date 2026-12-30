package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// originAt sets the clone's origin to address, on a server that the fake ssh stands for: whatever the address, it
// serves the rig's own bare repository. Asked with -G what a host is, it logs the question, then gives sshSays' answer
// or fails without one.
func (r *deployRig) originAt(address string) {
	r.t.Helper()
	r.installFly("ssh", "#!/bin/sh\nif [ \"$1\" = -G ]; then\n  echo \"$*\" >> '"+r.sshAsked()+"'\n"+
		"  [ -n \"$FAKE_SSH_HOST\" ] || exit 255\n  echo \"host $4\"\n  echo \"hostname $FAKE_SSH_HOST\"\n  exit 0\nfi\n"+
		"exec git upload-pack '"+r.origin+"'\n")
	r.t.Setenv("GIT_SSH_COMMAND", "'"+filepath.Join(r.flyDir, "ssh")+"'")
	r.git(r.clone, "remote", "set-url", "origin", address)
}

func TestDeployFromACheckoutInASubgroup(t *testing.T) {
	for _, tc := range []struct{ name, origin, fullName string }{
		{"a subgroup", "git@gitlab.com:acme/web/shop-api.git", "acme/web/shop-api"},
		{"a subgroup on another server", "git@git.acme.com:acme/web/shop-api.git", "acme/web/shop-api"},
		{"a subgroup in another case", "git@gitlab.com:Acme/Web/Shop-API.git", "acme/web/shop-api"},
		{"a server under a path", "ssh://git@code.acme.com/git/acme/shop-api.git", "acme/shop-api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeployRig(t)
			r.originAt(tc.origin)
			r.fullName = tc.fullName

			if code := r.deploy(); code != 0 {
				t.Fatalf("code = %d, stderr %q", code, r.h.errb)
			}
			r.flyRan()
		})
	}
}

func TestDeployRefusesACheckoutOfAnotherRepo(t *testing.T) {
	for _, tc := range []struct{ name, origin, fullName string }{
		{"another subgroup", "git@gitlab.com:acme/app/shop-api.git", "acme/web/shop-api"},
		{"fewer parts than the repo", "git@gitlab.com:web/shop-api.git", "acme/web/shop-api"},
		{"an owner that ends the same", "git@gitlab.com:my-acme/shop-api.git", "acme/shop-api"},
		{"a subgroup that ends the same", "git@git.acme.com:x/my-acme/shop-api.git", "acme/shop-api"},
		{"another group on gitlab.com", "git@gitlab.com:evil/acme/shop-api.git", "acme/shop-api"},
		{"another group on github.com", "git@github.com:evil/acme/web/shop-api.git", "acme/web/shop-api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeployRig(t)
			r.originAt(tc.origin)
			r.fullName = tc.fullName

			r.assertRefused(r.deploy(), "This folder isn't a checkout of "+tc.fullName+". Run cadre deploy in one.\n")
		})
	}
}

// inCloneOf moves the test into a checkout whose origin is address.
func inCloneOf(t *testing.T, address string) (clone string) {
	t.Helper()
	_, clone = linkClone(t)
	mustGit(t, clone, "remote", "set-url", "origin", address)
	t.Chdir(clone)
	return clone
}

// linkAnswers is a server that answers each link with the status its repo has in statuses, and 404
// repository_not_found for a repo that isn't there. asked lists the repos of the links it got, in order.
func linkAnswers(t *testing.T, clone string, statuses map[string]int) (srv *httptest.Server, asked *[]string) {
	t.Helper()
	asked = &[]string{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			GitHubFullName string `json:"github_full_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Method != "PUT" || r.URL.Path != "/api/local-checkouts" {
			t.Errorf("unexpected request %s %s: %v", r.Method, r.URL, err)
		}
		*asked = append(*asked, body.GitHubFullName)
		switch status := statuses[body.GitHubFullName]; status {
		case 0:
			writeJSON(w, 404, `{"error":"repository_not_found"}`)
		case 200:
			writeJSON(w, 200, checkoutBody(clone))
		default:
			writeJSON(w, status, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, asked
}

func TestLinkAsksForEachNameUntilOneIsKnown(t *testing.T) {
	const subgroup, underAPath = "git@gitlab.com:acme/web/shop-api.git", "https://code.acme.com/git/acme/shop-api"
	const deep = "git@git.acme.com:srv/git/acme/shop-api.git"
	for _, tc := range []struct {
		name, origin, known string
		asked               []string
		refused             string // the names the refusal gives, empty when the link works
	}{
		{"a subgroup", subgroup, "acme/web/shop-api", []string{"acme/web/shop-api"}, ""},
		{"a server under a path", underAPath, "acme/shop-api", []string{"git/acme/shop-api", "acme/shop-api"}, ""},
		{"two parts", "https://github.com/acme/shop-api", "acme/shop-api", []string{"acme/shop-api"}, ""},
		{"an unknown subgroup", subgroup, "", []string{"acme/web/shop-api"}, "acme/web/shop-api"},
		{"unknown on a server under a path", underAPath, "", []string{"git/acme/shop-api", "acme/shop-api"}, "git/acme/shop-api or acme/shop-api"},
		{"unknown on a server under two folders", deep, "", []string{"srv/git/acme/shop-api", "git/acme/shop-api", "acme/shop-api"},
			"srv/git/acme/shop-api, git/acme/shop-api or acme/shop-api"},
		{"an unknown local origin", "/tmp/x/y/acme/shop-api.git", "", []string{"acme/shop-api"}, "acme/shop-api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := inCloneOf(t, tc.origin)
			srv, asked := linkAnswers(t, clone, map[string]int{tc.known: 200})
			h := newHarness(t, srv, colette(), nil)

			code := cli.Run([]string{"link"}, h.deps)

			if !slices.Equal(*asked, tc.asked) {
				t.Errorf("asked for %q, want %q", *asked, tc.asked)
			}
			if tc.refused != "" {
				want := "cadre doesn't know " + tc.refused + ". A project names a repo before cadre knows it.\n"
				if code != 1 || h.errb.String() != want || h.out.Len() != 0 {
					t.Errorf("code = %d, stderr %q, stdout %q, want stderr %q", code, h.errb, h.out, want)
				}
				return
			}
			if want := "Linked colette-api to " + clone + ". "; code != 0 || !strings.HasPrefix(h.out.String(), want) {
				t.Errorf("code = %d, stdout %q, stderr %q, want stdout to start with %q", code, h.out, h.errb, want)
			}
		})
	}
}

func TestLinkStopsAtAnyOtherFailure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses map[string]int
		asked    []string
		want     func(server string) string
	}{
		{"a refused key", map[string]int{"acme/web/shop-api": 401, "web/shop-api": 200}, []string{"acme/web/shop-api"},
			func(string) string { return msgKeyRefused }},
		{"a server that fails on the second name", map[string]int{"web/shop-api": 500}, []string{"acme/web/shop-api", "web/shop-api"},
			func(server string) string {
				return "Could not complete the request to " + server + ": the server answered with an unexpected status 500\n"
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := inCloneOf(t, "git@git.acme.com:acme/web/shop-api.git")
			srv, asked := linkAnswers(t, clone, tc.statuses)
			h := newHarness(t, srv, colette(), nil)

			code := cli.Run([]string{"link"}, h.deps)

			if want := tc.want(srv.URL); code != 1 || h.errb.String() != want || h.out.Len() != 0 {
				t.Errorf("code = %d, stderr %q, stdout %q, want stderr %q", code, h.errb, h.out, want)
			}
			if !slices.Equal(*asked, tc.asked) {
				t.Errorf("asked for %q, want %q", *asked, tc.asked)
			}
		})
	}
}

// follow is an organization's host and the full name of a repo.
type follow struct{ host, repo string }

const (
	coletteHost   = "colette.cadre.test"
	northwindHost = "northwind.cadre.test"
)

// organizations answers which repos each host's organization follows, 500 for the ones in failing, and GET /api/me.
// It records the repos each host was asked for, in order.
type organizations struct {
	following, failing []follow

	mu    sync.Mutex
	asked map[string][]string
}

func (o *organizations) answer(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/repositories" {
		answerMe(w, r)
		return
	}
	repo := r.URL.Query().Get("full_name")
	o.mu.Lock()
	if o.asked == nil {
		o.asked = map[string][]string{}
	}
	o.asked[r.Host] = append(o.asked[r.Host], repo)
	o.mu.Unlock()
	switch question := (follow{r.Host, repo}); {
	case slices.Contains(o.failing, question):
		writeJSON(w, 500, `{}`)
	case slices.Contains(o.following, question):
		name, _ := json.Marshal(repo)
		writeJSON(w, 200, `{"repositories":[{"full_name":`+string(name)+`}]}`)
	default:
		writeJSON(w, 200, `{"repositories":[]}`)
	}
}

// whoami runs cadre whoami with a login for colette and one for northwind, in a checkout whose origin is address.
func (o *organizations) whoami(t *testing.T, address string) (code int, stdout, stderr string) {
	t.Helper()
	inCloneOf(t, address)
	h := pickHarness(t, newFakeCadre(t, o.answer), withLogins("colette", "northwind"), nil)
	code = cli.Run([]string{"whoami"}, h.deps)
	return code, h.out.String(), h.errb.String()
}

// assertAsked checks that both hosts were asked for these repos, in this order.
func (o *organizations) assertAsked(t *testing.T, repos ...string) {
	t.Helper()
	for _, host := range []string{coletteHost, northwindHost} {
		if !slices.Equal(o.asked[host], repos) {
			t.Errorf("%s was asked for %q, want %q", host, o.asked[host], repos)
		}
	}
}

func TestTheOneOrganizationFollowingANameIsPicked(t *testing.T) {
	const underAPath = "https://code.acme.com/git/acme/shop-api"
	both := []string{"git/acme/shop-api", "acme/shop-api"}
	for _, tc := range []struct {
		name, origin string
		following    []follow
		repo         string
		asked        []string
	}{
		{"a subgroup on gitlab.com, whose shorter name another organization follows", "git@gitlab.com:acme/web/shop-api.git",
			[]follow{{coletteHost, "acme/web/shop-api"}, {northwindHost, "web/shop-api"}},
			"acme/web/shop-api", []string{"acme/web/shop-api"}},
		{"a server under a path", underAPath, []follow{{coletteHost, "acme/shop-api"}}, "acme/shop-api", both},
		{"a subgroup on another server", underAPath, []follow{{coletteHost, "git/acme/shop-api"}}, "git/acme/shop-api", both},
		{"one organization, both names", underAPath, []follow{{coletteHost, "git/acme/shop-api"}, {coletteHost, "acme/shop-api"}}, "git/acme/shop-api", both},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := &organizations{following: tc.following}

			code, _, stderr := o.whoami(t, tc.origin)

			if want := "Using colette: it follows " + tc.repo + ".\n"; code != 0 || stderr != want {
				t.Errorf("code = %d, stderr %q, want %q", code, stderr, want)
			}
			o.assertAsked(t, tc.asked...)
		})
	}
}

// An organization can name a repo on its own server as it likes, so a longer name never beats another organization's.
func TestSeveralOrganizationsFollowingACheckoutStop(t *testing.T) {
	const underAPath = "https://code.acme.com/git/acme/shop-api"
	const longer, shorter = "git/acme/shop-api", "acme/shop-api"
	for _, tc := range []struct {
		name, origin string
		following    []follow
		want         string
	}{
		{"the same subgroup", "git@gitlab.com:acme/web/shop-api.git", []follow{{coletteHost, "acme/web/shop-api"}, {northwindHost, "acme/web/shop-api"}},
			"colette and northwind both follow acme/web/shop-api."},
		{"the same shorter name", underAPath, []follow{{coletteHost, shorter}, {northwindHost, shorter}},
			"colette and northwind both follow acme/shop-api."},
		{"different names", underAPath, []follow{{coletteHost, shorter}, {northwindHost, longer}},
			"colette follows acme/shop-api and northwind follows git/acme/shop-api."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := &organizations{following: tc.following}

			code, stdout, stderr := o.whoami(t, tc.origin)

			if want := tc.want + " Add --org <slug> to say which organization.\n"; code != 1 || stderr != want || stdout != "" {
				t.Errorf("code = %d, stderr %q, stdout %q, want stderr %q", code, stderr, stdout, want)
			}
		})
	}
}

// Whoever wrote the checkout's .git/config chose its origin, so the repo it names can't drive the terminal.
func TestTheRepoAnOriginNamesIsPrintable(t *testing.T) {
	const repo = "acme/w\x1b[2Je\nb\u202e/shop-api"
	const origin, shown = "git@gitlab.com:" + repo + ".git", "acme/w[2Jeb/shop-api"

	t.Run("a repo cadre doesn't know", func(t *testing.T) {
		srv, _ := linkAnswers(t, inCloneOf(t, origin), nil)
		h := newHarness(t, srv, colette(), nil)
		code := cli.Run([]string{"link"}, h.deps)
		if want := "cadre doesn't know " + shown + ". A project names a repo before cadre knows it.\n"; code != 1 || h.errb.String() != want {
			t.Errorf("code = %d, stderr %q, want %q", code, h.errb, want)
		}
	})
	t.Run("the organization picked", func(t *testing.T) {
		o := &organizations{following: []follow{{coletteHost, repo}}}
		code, _, stderr := o.whoami(t, origin)
		if want := "Using colette: it follows " + shown + ".\n"; code != 0 || stderr != want {
			t.Errorf("code = %d, stderr %q, want %q", code, stderr, want)
		}
	})
	t.Run("two organizations, different names", func(t *testing.T) {
		o := &organizations{following: []follow{{coletteHost, repo}, {northwindHost, "x/" + repo}}}
		code, _, stderr := o.whoami(t, "git@git.acme.com:x/"+repo+".git")
		want := "colette follows " + shown + " and northwind follows x/" + shown + ". Add --org <slug> to say which organization.\n"
		if code != 1 || stderr != want {
			t.Errorf("code = %d, stderr %q, want %q", code, stderr, want)
		}
	})
	t.Run("two organizations", func(t *testing.T) {
		o := &organizations{following: []follow{{coletteHost, repo}, {northwindHost, repo}}}
		code, _, stderr := o.whoami(t, origin)
		if want := "colette and northwind both follow " + shown + ". Add --org <slug> to say which organization.\n"; code != 1 || stderr != want {
			t.Errorf("code = %d, stderr %q, want %q", code, stderr, want)
		}
	})
}

func TestNoOrganizationFollowsAnyName(t *testing.T) {
	o := &organizations{}

	code, stdout, stderr := o.whoami(t, "git@git.acme.com:acme/web/shop-api.git")

	want := "You have logins for colette, northwind. Add --org <slug> to say which organization.\n"
	if code != 1 || stderr != want || stdout != "" {
		t.Errorf("code = %d, stderr %q, stdout %q, want stderr %q", code, stderr, stdout, want)
	}
	o.assertAsked(t, "acme/web/shop-api", "web/shop-api")
}

func TestAServerFailingInTheSecondRoundStopsTheCommand(t *testing.T) {
	o := &organizations{
		following: []follow{{coletteHost, "web/shop-api"}},
		failing:   []follow{{northwindHost, "web/shop-api"}},
	}

	code, stdout, stderr := o.whoami(t, "git@git.acme.com:acme/web/shop-api.git")

	want := "Could not complete the request to http://northwind.cadre.test: the server answered with an unexpected status 500\n"
	if code != 1 || stderr != want || stdout != "" {
		t.Errorf("code = %d, stderr %q, stdout %q, want stderr %q", code, stderr, stdout, want)
	}
	o.assertAsked(t, "acme/web/shop-api", "web/shop-api")
}
