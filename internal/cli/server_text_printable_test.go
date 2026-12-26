package cli_test

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

// hostileField puts, for each X in a body, a server's text that holds an escape character and a bidi override. It shows
// as "ab" without them, as printable gives it, or as "a  b" with a space for each, as oneLine does.
var hostileField = strings.NewReplacer("X", `a\u001b\u202eb`)

func TestCommandsPrintServerTextWithoutControlCharacters(t *testing.T) {
	spec := writeSpec(t, "# Spec")
	project := writeSpec(t, `{"slug":"x","version":1}`)
	for _, c := range []struct {
		name, body, out, err string
		status               int
		args                 []string
	}{
		{"spec push", `{"slug":"X","milestone":2,"url":"X"}`, "Pushed the spec of ab/2: ab\n", "", 200,
			[]string{"spec", "push", "x/2", spec}},
		{"project create", `{"slug":"X","milestones":2,"url":"X"}`, "Registered ab with 2 milestones: ab\n", "", 201,
			[]string{"project", "create", project}},
		{"project update", `{"slug":"X","version":2,"url":"X"}`, "Updated ab to version 2: ab\n", "", 200,
			[]string{"project", "update", project}},
		{"project archive", `{"slug":"X","archived":true,"url":"X"}`, "Archived ab. Run cadre project unarchive ab to bring it back.\n", "", 200,
			[]string{"project", "archive", "x"}},
		{"project unarchive", `{"slug":"X","archived":false,"url":"X"}`, "Unarchived ab: ab\n", "", 200,
			[]string{"project", "unarchive", "x"}},

		{"pr link", `{"repo":"X","number":418,"milestone":"X","project_url":"X"}`, "Linked ab #418 to ab: ab\n", "", 200,
			[]string{"pr", "link", prURL, "x/2"}},
		{"pr link to an app", `{"repo":"X","number":418,"milestone":"X","app":"X","project_url":"X"}`, "Linked ab #418 to ab ab: ab\n", "", 200,
			[]string{"pr", "link", prURL, "x/2", "--app", "web"}},
		{"pr link to none", `{"repo":"X","number":418,"milestone":null,"project_url":null}`, "Unlinked ab #418.\n", "", 200,
			[]string{"pr", "link", prURL, "--none"}},

		{"repo set, tracked", `{"repo":"X","platform":"releases","settings":{},"tracked":true}`, "Connected a  b to the Releases app.\n", "", 200,
			[]string{"repo", "set", "x", "--platform", "releases"}},
		{"repo set, not tracked", `{"repo":"X","platform":"X","settings":{},"tracked":false}`,
			"cadre can't read A  b deploys yet, so a  b shows as not tracked.\n", "", 200,
			[]string{"repo", "set", "x", "--platform", "render"}},
		{"repo set, mobile", `{"repo":"X","platform":"mobile","settings":{},"tracked":true,"stores":[]}`,
			"Connected a  b to its stores.\nCadre asks each store which build is public every 15 minutes.\n", "", 200,
			[]string{"repo", "set", "x", "--play-package", "club"}},
		{"repo unset", `{"repo":"X","platform":"X"}`, "Removed a  b's A  b app.\n", "", 200,
			[]string{"repo", "unset", "x", "--platform", "render"}},
		{"repo unset by name", `{"repo":"X","platform":"X"}`, "Removed a  b's A  b app web.\n", "", 200,
			[]string{"repo", "unset", "x", "--name", "web"}},
		{"repo show with no target", `{"name":"X","github_full_name":"X","targets":[]}`, "a  b (a  b) has no deploy target yet.\n", "", 200,
			[]string{"repo", "show", "x"}},
		{"repo show", `{"name":"X","github_full_name":"X","targets":[{"platform":"X","settings":{},"tracked":true,"last_deploy":{"commit":"X4567","deployed_at":"2026-11-03T14:05:00Z"}}]}`,
			"a  b (a  b)\n  A  b  last deploy Nov 3 (a  b456)\n", "", 200,
			[]string{"repo", "show", "x"}},

		{"account added", `{"platform":"fly","name":"X","apps":4}`, "Connected the Fly org ab: its token reads 4 apps.\n", "", 200,
			[]string{"fly", "org", "add", "x"}},
		{"account removed", `{"platform":"fly","name":"X"}`, "Removed the Fly org ab.\n", "", 200,
			[]string{"fly", "org", "remove", "x"}},
		{"account forbidden", `{"error":"forbidden","message":"X"}`, "", "ab\n", 403,
			[]string{"fly", "org", "add", "x"}},
		{"account in use", `{"error":"account_in_use","repos":["X","X"]}`, "", "x still reads a  b, a  b. Unset or move those targets first.\n", 409,
			[]string{"fly", "org", "remove", "x"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got statusRequest
			h := newHarness(t, statusServer(t, c.status, hostileField.Replace(c.body), &got), colette(), nil)
			h.pipe("token")

			wantCode := 0
			if c.err != "" {
				wantCode = 1
			}
			if code := cli.Run(c.args, h.deps); code != wantCode {
				t.Errorf("code = %d, want %d", code, wantCode)
			}
			if h.out.String() != c.out {
				t.Errorf("stdout = %q\nwant     %q", h.out, c.out)
			}
			if h.errb.String() != c.err {
				t.Errorf("stderr = %q\nwant     %q", h.errb, c.err)
			}
		})
	}
}

func TestLinkPrintsTheServersTextWithoutControlCharacters(t *testing.T) {
	_, clone := linkClone(t)
	t.Chdir(clone)
	var got statusRequest
	srv := statusServer(t, 200, hostileField.Replace(`{"repository":"X","path":"/X"}`), &got)
	h := newHarness(t, srv, colette(), nil)

	if code := cli.Run([]string{"link"}, h.deps); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, h.errb)
	}
	want := "Linked ab to /ab. Its Deploy button in cadre opens there.\n" +
		"No Skills table in /ab/AGENTS.md. Setup shows how to write one: " + srv.URL + "/setup?part=skills\n"
	if h.out.String() != want {
		t.Errorf("stdout = %q\nwant     %q", h.out, want)
	}
}

func TestDeployNamesTheCheckoutItWantsWithoutControlCharacters(t *testing.T) {
	r := newDeployRig(t)
	r.fullName = hostileField.Replace("X/x")

	if code := cli.Run([]string{"deploy", "colette-api"}, r.h.deps); code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if want := "This folder isn't a checkout of a  b/x. Run cadre deploy in one.\n"; r.h.errb.String() != want {
		t.Errorf("stderr = %q\nwant     %q", r.h.errb, want)
	}
}

// hostileName is hostileField's text, decoded.
const hostileName = "a\x1b\u202eb"

func TestDeployRefusalsPrintServerTextWithoutControlCharacters(t *testing.T) {
	const loops = ": too many levels of symbolic links\n"
	for _, c := range []struct {
		name  string
		args  []string
		setUp func(r *vercelRig)
		want  func(r *vercelRig) string
	}{
		{"an app the repo no longer has", []string{"--app", "web"},
			func(r *vercelRig) { r.resolves = map[string]string{"web": hostileName} },
			func(*vercelRig) string { return "colette-api has no app a  b. Its apps: admin, web.\n" }},
		{"a repo gone since it was read", []string{"--app", "web"},
			func(r *vercelRig) {
				r.name = hostileName
				r.next = func(w http.ResponseWriter) { writeJSON(w, 404, `{"error":"repository_not_found"}`) }
			},
			func(r *vercelRig) string { return "No repo a  b on " + r.srv.URL + ".\n" }},
		{"a folder that can't be read", []string{"--app", "web"},
			func(r *vercelRig) {
				r.app("web").dir = hostileName + "\nDeployed"
				r.link(hostileName+"\nDeployed", hostileName+"\nDeployed")
			},
			func(r *vercelRig) string { return "stat " + r.clone + "/a  b Deployed" + loops }},
		{"a .vercelignore that can't be read", []string{"--app", "web"},
			func(r *vercelRig) {
				r.app("web").dir = hostileName + "\nDeployed"
				if err := os.Mkdir(r.folder(hostileName+"\nDeployed"), 0o755); err != nil {
					r.t.Fatal(err)
				}
				r.link(hostileName+"\nDeployed/.vercelignore", ".vercelignore")
			},
			func(r *vercelRig) string { return "stat " + r.clone + "/a  b Deployed/.vercelignore" + loops }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newVercelRig(t)
			c.setUp(r)

			r.assertVercelRefused(r.deploy(c.args...), c.want(r))
		})
	}
}

// The file is project pull's, so its slug is the server's text.
func TestProjectUpdatePrintsTheFilesSlugWithoutControlCharacters(t *testing.T) {
	file := writeSpec(t, hostileField.Replace(`{"slug":"X","version":1}`))
	for _, c := range []struct {
		status     int
		body, want string
	}{
		{404, `{"error":"not_found"}`, "No project ab on SERVER.\n"},
		{409, `{"error":"project_archived"}`, "ab is archived. Run cadre project unarchive ab first.\n"},
		{409, `{"error":"project_changed","version":5}`, "ab changed since you pulled it (version 1, now 5). Pull it again.\n"},
	} {
		var got statusRequest
		srv := statusServer(t, c.status, c.body, &got)
		h := newHarness(t, srv, colette(), nil)

		if code := cli.Run([]string{"project", "update", file}, h.deps); code != 1 {
			t.Errorf("%s: code = %d, want 1", c.body, code)
		}
		if want := strings.Replace(c.want, "SERVER", srv.URL, 1); h.errb.String() != want {
			t.Errorf("%s: stderr = %q\nwant %q", c.body, h.errb, want)
		}
	}
}

// hostileVercel fails at $FAKE_VERCEL_FAILS, saying so over two lines that hold an escape sequence and a bidi
// override, and does every other call.
const hostileVercel = `#!/bin/sh
if [ "$1" = "$FAKE_VERCEL_FAILS" ]; then
  printf 'Error: \033[2Jbro\342\200\256ke\r\n\tat build\n\033' >&2
  exit 1
fi
if [ "$1" = deploy ]; then
  echo '{"status": "ok", "deployment": {"url": "https://web-1a2b.vercel.app", "target": "production"}}'
fi
`

func TestDeployPrintsWhatVercelSaidWithoutControlCharacters(t *testing.T) {
	for _, c := range []struct{ fails, want string }{
		{"deploy", "web's build failed:\nError: [2Jbroke\n\tat build\n" + refusedAnswer},
		{"promote", "web built but didn't go live: Error: [2Jbroke\n\tat build\nweb wasn't promoted.\n"},
	} {
		t.Run(c.fails, func(t *testing.T) {
			r := newVercelRig(t)
			r.installFly("vercel", hostileVercel)
			t.Setenv("FAKE_VERCEL_FAILS", c.fails)

			if code := r.deploy("--app", "web"); code != 1 {
				t.Errorf("code = %d, want 1", code)
			}
			if r.h.errb.String() != c.want {
				t.Errorf("stderr = %q\nwant     %q", r.h.errb, c.want)
			}
		})
	}
}
