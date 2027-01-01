package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// wishReminders is the status of a project whose milestone 3 has a step for api, one for api's app and one for web, and
// whose milestone 4 has one for a repo that Cadre names in capitals.
const wishReminders = `{"slug":"wish-reminders","name":"Wish reminders","group":"active","deployed":0,"total":2,"milestones":[
	{"number":3,"title":"Reminders","steps":[{"repo":"api","app":null,"pull_requests":[]},{"repo":"api","app":"worker","pull_requests":[]},{"repo":"web","app":null,"pull_requests":[]}]},
	{"number":4,"title":"Digest","steps":[{"repo":"API","app":null,"pull_requests":[]}]}]}`

// skillsRig is a checkout of colette-club/api on the branch wish-reminders-3, a harness signed in to colette, and a
// made-up Claude Code folder with the plugin greet, whose skill is hello.
type skillsRig struct {
	*harness
	t      *testing.T
	clone  string
	claude string
	url    string        // Cadre's address
	calls  *atomic.Int32 // the requests that reached it
}

func newSkillsRig(t *testing.T) *skillsRig {
	t.Helper()
	calls := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/projects/wish-reminders/status" {
			writeJSON(w, 404, `{"error":"not_found"}`)
			return
		}
		writeJSON(w, 200, wishReminders)
	}))
	t.Cleanup(srv.Close)

	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull,
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(key, value)
	}
	clone, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mustGit(t, clone, "init", "-b", "main")
	mustGit(t, clone, "commit", "--allow-empty", "-m", "first")
	mustGit(t, clone, "remote", "add", "origin", "git@github.com:colette-club/api.git")
	mustGit(t, clone, "update-ref", "refs/remotes/origin/main", "HEAD") // as after a fetch
	mustGit(t, clone, "switch", "-c", "wish-reminders-3")
	t.Chdir(clone)
	claude := t.TempDir()
	r := &skillsRig{harness: newHarness(t, srv, colette(), map[string]string{"CLAUDE_CONFIG_DIR": claude}), t: t, clone: clone, claude: claude, url: srv.URL, calls: calls}
	r.plugin("greet", "1.0.0")
	return r
}

// plugin installs a version of a plugin of the marketplace acme for the person, in place of the one there was. Its
// skill is hello, and its commit "sha-" and the version.
func (r *skillsRig) plugin(name, version string) {
	r.t.Helper()
	folder := filepath.Join(r.claude, "plugins", "cache", "acme", name, version)
	r.write(filepath.Join(folder, "skills", "hello", "SKILL.md"), "hello "+version)
	r.write(filepath.Join(r.claude, "plugins", "installed_plugins.json"),
		fmt.Sprintf(`{"plugins":{"%s@acme":[{"installPath":%q,"version":%q,"gitCommitSha":"sha-%s"}],`+
			`"other@acme":[{"projectPath":"/elsewhere"}],"engineering-review@cadre":[{"projectPath":"/elsewhere"}]}}`, name, folder, version, version))
}

func (r *skillsRig) write(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// track says that the branch is for the milestone, <organization>/<slug>/<n>, without asking Cadre.
func (r *skillsRig) track(milestone string) {
	r.t.Helper()
	mustGit(r.t, r.clone, "config", "branch.wish-reminders-3.cadreMilestone", milestone)
}

// outbox is the folder of the recorded files.
func (r *skillsRig) outbox() string { return filepath.Join(filepath.Dir(r.cfgPath), "skills") }

// entries are the entries recorded, the oldest first.
func (r *skillsRig) entries() []outbox.Entry {
	r.t.Helper()
	entries, skipped, err := outbox.Read(context.Background(), r.outbox())
	if err != nil || skipped != 0 {
		r.t.Fatalf("Read: %d skipped, %v", skipped, err)
	}
	return entries
}

// load is the hook's input for a skill the agent loaded in dir. more is put over it.
func load(dir, skill string, more map[string]any) string {
	input := map[string]any{
		"hook_event_name": "PostToolUse", "tool_name": "Skill", "tool_input": map[string]any{"skill": skill},
		"cwd": dir, "session_id": "session-1", "tool_use_id": "toolu_1",
	}
	for key, value := range more {
		input[key] = value
	}
	text, _ := json.Marshal(input) // a map of strings always encodes
	return string(text)
}

// record runs the hook's command on input, and fails unless it exits 0 and prints nothing.
func (r *skillsRig) record(input string) {
	r.t.Helper()
	r.deps.Stdin = strings.NewReader(input)
	r.assertOutput(r.t, r.run("skills", "record", "--agent", "claude"), 0, "", "")
}

// run runs cadre with args, on outputs emptied first.
func (r *skillsRig) run(args ...string) int {
	r.out.Reset()
	r.errb.Reset()
	return cli.Run(args, r.deps)
}

// tracked is the milestone git keeps for the branch, or "".
func (r *skillsRig) tracked(branch string) string {
	out, _ := tryGit(r.clone, "config", "--local", "--get", "branch."+branch+".cadreMilestone")
	return strings.TrimSpace(out)
}

func TestSkillsTrack(t *testing.T) {
	r := newSkillsRig(t)

	r.assertOutput(t, r.run("skills", "track", "wish-reminders/3"), 0, "Tracking wish-reminders/3 on wish-reminders-3.\n", "")
	if got := r.tracked("wish-reminders-3"); got != "colette/wish-reminders/3" {
		t.Errorf("tracked = %q", got)
	}

	// Milestone 4 names the repo in capitals, and replaces milestone 3.
	const answer = `{"organization":"colette","project":"wish-reminders","milestone":4,"branch":"wish-reminders-3"}` + "\n"
	r.assertOutput(t, r.run("skills", "track", "wish-reminders/4", "--json"), 0, answer, "")
	if got := r.tracked("wish-reminders-3"); got != "colette/wish-reminders/4" {
		t.Errorf("tracked again = %q", got)
	}
}

func TestSkillsTrackRefuses(t *testing.T) {
	const otherRepo = "billing isn't one of wish-reminders/3's repos: api, web.\n"
	const noCheckout = "This folder isn't a checkout with an origin. Run cadre skills track in one.\n"
	for _, c := range []struct {
		name  string
		setUp func(r *skillsRig)
		ref   string
		want  string // the server's address reads SERVER
	}{
		{"the default branch", func(r *skillsRig) { mustGit(r.t, r.clone, "switch", "main") }, "wish-reminders/3",
			"main is the default branch. Run cadre skills track on the milestone's branch.\n"},
		{"no branch", func(r *skillsRig) { mustGit(r.t, r.clone, "switch", "--detach") }, "wish-reminders/3",
			"No branch is checked out. Run cadre skills track on the milestone's branch.\n"},
		{"no origin", func(r *skillsRig) { mustGit(r.t, r.clone, "remote", "remove", "origin") }, "wish-reminders/3", noCheckout},
		{"no checkout", func(r *skillsRig) { r.t.Chdir(r.t.TempDir()) }, "wish-reminders/3", noCheckout},
		{"no such project", func(*skillsRig) {}, "gift-wrapping/1", "No project gift-wrapping on SERVER.\n"},
		{"no such milestone", func(*skillsRig) {}, "wish-reminders/9", "No milestone wish-reminders/9 on SERVER.\n"},
		{"another repo", func(r *skillsRig) {
			mustGit(r.t, r.clone, "remote", "set-url", "origin", "git@github.com:colette-club/billing.git")
		}, "wish-reminders/3", otherRepo},
		{"a repo whose name only ends the same", func(r *skillsRig) {
			mustGit(r.t, r.clone, "remote", "set-url", "origin", "git@github.com:colette-club/billing-api.git")
		}, "wish-reminders/3", strings.Replace(otherRepo, "billing", "billing-api", 1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newSkillsRig(t)
			c.setUp(r)

			code := r.run("skills", "track", c.ref)

			r.assertOutput(t, code, 1, "", strings.ReplaceAll(c.want, "SERVER", r.url))
			if out, _ := tryGit(r.clone, "config", "--local", "--get-regexp", "cadremilestone"); out != "" {
				t.Errorf("a milestone was written: %q", out)
			}
		})
	}
}

func TestSkillsTrackWhenGitCannotWrite(t *testing.T) {
	r := newSkillsRig(t)
	// git takes this file to lock its config, and refuses while it is there.
	if err := os.WriteFile(r.clone+"/.git/config.lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if code := r.run("skills", "track", "wish-reminders/3"); code != 1 || r.out.Len() != 0 || r.errb.Len() == 0 {
		t.Errorf("code = %d, stdout %q, stderr %q, want git's refusal", code, r.out, r.errb)
	}
}

func TestSkillsTrackForTheOrganizationNamed(t *testing.T) {
	r := newSkillsRig(t)
	f := newFakeCadre(t, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, wishReminders) })
	r.harness = pickHarness(t, f, withLogins("colette", "northwind"), nil)

	if code := r.run("skills", "track", "wish-reminders/3", "--org", "northwind"); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, r.errb)
	}
	if got := r.tracked("wish-reminders-3"); got != "northwind/wish-reminders/3" {
		t.Errorf("tracked = %q, want northwind's", got)
	}
	if got := f.to("colette.cadre.test"); len(got) != 0 {
		t.Errorf("colette got %v, want nothing", got)
	}
}

// failingGit puts a git first on PATH that fails the call whose arguments hold call, and runs the real one otherwise.
func failingGit(t *testing.T, call string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeStub(t, dir, "git", `case "$*" in *"`+call+`"*) echo "git can't tell" >&2; exit 128;; esac
exec `+realGit+` "$@"`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Without the current branch or the default one, cadre can't be sure it isn't main that it would track.
func TestSkillsTrackWhenGitCannotTellTheBranch(t *testing.T) {
	for _, call := range []string{"branch --show-current", "for-each-ref"} {
		t.Run(call, func(t *testing.T) {
			r := newSkillsRig(t)
			failingGit(t, call)
			r.assertOutput(t, r.run("skills", "track", "wish-reminders/3"), 1, "", "git can't tell\n")
			if got := r.tracked("wish-reminders-3"); got != "" {
				t.Errorf("tracked = %q, want nothing written", got)
			}
		})
	}
}

func TestSkillsTrackWithTheKeyRefused(t *testing.T) {
	r := newSkillsRig(t)
	srv := httptest.NewServer(http.HandlerFunc(refusing))
	t.Cleanup(srv.Close)
	r.harness = newHarness(t, srv, colette(), nil)

	r.assertOutput(t, r.run("skills", "track", "wish-reminders/3"), 1, "", msgKeyRefused)
}
