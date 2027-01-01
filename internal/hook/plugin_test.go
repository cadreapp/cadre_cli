package hook_test

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/hook"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// TestMain keeps the person's own git configuration out of every test.
func TestMain(m *testing.M) {
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull,
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		os.Setenv(key, value)
	}
	os.Exit(m.Run())
}

// claudePID is the process of the made-up session.
const claudePID = "4242"

// rig is a made-up Claude Code folder and a checkout of acme/api with a linked worktree.
type rig struct {
	t        *testing.T
	claude   string
	checkout string
	worktree string
	process  string
	agentIn  string // where the agent is, the project itself when empty
	rows     map[string][]map[string]any
	known    map[string]any
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{
		t: t, claude: filepath.Join(root, "claude"), checkout: filepath.Join(root, "api"), worktree: filepath.Join(root, "linked"), process: claudePID,
		rows: map[string][]map[string]any{}, known: map[string]any{},
	}
	r.write(filepath.Join(r.checkout, "README.md"), "readme")
	r.git("init", "-b", "main")
	r.git("remote", "add", "origin", "https://ada:token@github.com/acme/api.git")
	r.commit()
	r.git("worktree", "add", "-b", "feature", r.worktree)
	return r
}

func (r *rig) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.checkout
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *rig) commit() string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-m", "change")
	return r.git("rev-parse", "HEAD")
}

func (r *rig) write(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) writeJSON(path string, value any) {
	r.t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(path, string(text))
}

// copyOf is where Claude Code keeps the version of a plugin.
func (r *rig) copyOf(key, version string) string {
	name, marketplace, _ := strings.Cut(key, "@")
	return filepath.Join(r.claude, "plugins", "cache", marketplace, name, version)
}

// install adds a version of a plugin, <name>@<marketplace>, with a skill named hello, for the project, or for the
// person when project is empty. Its commit is "sha-" and the version.
func (r *rig) install(key, version, project string) map[string]any {
	r.t.Helper()
	name, _, _ := strings.Cut(key, "@")
	folder := r.copyOf(key, version)
	r.writeJSON(filepath.Join(folder, ".claude-plugin", "plugin.json"), map[string]any{"name": name})
	r.write(filepath.Join(folder, "skills", "hello", "SKILL.md"), "hello "+version)
	row := map[string]any{"scope": "user", "installPath": folder, "version": version, "gitCommitSha": "sha-" + version}
	if project != "" {
		row["scope"], row["projectPath"] = "project", project
	}
	r.rows[key] = append(r.rows[key], row)
	return row
}

// installAll installs a plugin of each name for another project, so that a skill with that prefix has a name to record.
func (r *rig) installAll(names ...string) {
	r.t.Helper()
	for _, name := range names {
		r.install(name+"@acme", "1.0.0", filepath.Join(r.claude, "elsewhere"))
	}
}

// marketplace adds a marketplace that came from source, whose catalog gives one plugin the source pluginSource.
func (r *rig) marketplace(name string, source map[string]any, plugin string, pluginSource any) {
	r.t.Helper()
	location := filepath.Join(r.claude, "plugins", "marketplaces", name)
	r.known[name] = map[string]any{"source": source, "installLocation": location}
	r.writeJSON(filepath.Join(location, ".claude-plugin", "marketplace.json"),
		map[string]any{"plugins": []any{map[string]any{"name": "other", "source": "./other"}, map[string]any{"name": plugin, "source": pluginSource}}})
}

// inUse marks the version of the plugin as loaded by the process.
func (r *rig) inUse(key, version, pid string) {
	r.t.Helper()
	r.write(filepath.Join(r.copyOf(key, version), ".in_use", pid), "{}")
}

// find finds the skill from a session in the folder project.
func (r *rig) find(project, name string) (outbox.Skill, bool) {
	r.t.Helper()
	r.writeJSON(filepath.Join(r.claude, "plugins", "installed_plugins.json"), map[string]any{"version": 2, "plugins": r.rows})
	r.writeJSON(filepath.Join(r.claude, "plugins", "known_marketplaces.json"), r.known)
	checkout, err := git.OpenAt(context.Background(), cmp.Or(r.agentIn, project))
	if err != nil {
		r.t.Fatal(err)
	}
	return hook.Finder{ClaudeDir: r.claude, ProjectDir: project, Process: r.process, Checkout: checkout}.Find(context.Background(), name)
}

func TestWhichInstalledVersion(t *testing.T) {
	t.Parallel()
	const key = "greet@acme"
	type installed struct{ version, commit string }
	unknown := installed{}
	for _, c := range []struct {
		name  string
		setUp func(r *rig)
		want  installed
	}{
		{"the person's row first", func(r *rig) {
			r.install(key, "1.0.0", "")
			r.install(key, "2.0.0", r.worktree)
		}, installed{"1.0.0", "sha-1.0.0"}},
		{"the project's row first", func(r *rig) {
			r.install(key, "2.0.0", r.worktree)
			r.install(key, "1.0.0", "")
		}, installed{"2.0.0", "sha-2.0.0"}},
		{"another project's row is no one's", func(r *rig) {
			r.install(key, "2.0.0", filepath.Join(r.claude, "elsewhere"))
		}, unknown},
		{"the main checkout's row, for a worktree with none", func(r *rig) {
			r.install(key, "2.0.0", filepath.Join(r.claude, "elsewhere"))
			r.install(key, "3.0.0", r.checkout)
		}, installed{"3.0.0", "sha-3.0.0"}},
		{"the worktree's own row before the main checkout's", func(r *rig) {
			r.install(key, "3.0.0", r.checkout)
			r.install(key, "2.0.0", r.worktree)
		}, installed{"2.0.0", "sha-2.0.0"}},
		{"updated since the session started", func(r *rig) {
			r.install(key, "1.0.0", r.checkout)
			r.install(key, "2.0.0", "")
			r.inUse(key, "1.0.0", claudePID)
		}, installed{"1.0.0", "sha-1.0.0"}},
		{"updated, and no row has the old version", func(r *rig) {
			r.install(key, "1.0.0", "")
			r.rows[key] = nil
			r.install(key, "2.0.0", "")
			r.inUse(key, "1.0.0", claudePID)
		}, installed{version: "1.0.0"}},
		{"one folder in use, for two projects", func(r *rig) {
			r.install(key, "1.0.0", filepath.Join(r.claude, "elsewhere"))["gitCommitSha"] = "another project's"
			r.install(key, "1.0.0", r.worktree)
			r.inUse(key, "1.0.0", claudePID)
		}, installed{"1.0.0", "sha-1.0.0"}},
		{"one folder in use, for other projects that disagree", func(r *rig) {
			r.install(key, "1.0.0", filepath.Join(r.claude, "elsewhere"))["gitCommitSha"] = "another project's"
			r.install(key, "1.0.0", filepath.Join(r.claude, "elsewhere", "too"))
			r.inUse(key, "1.0.0", claudePID)
		}, installed{version: "1.0.0"}},
		{"one folder in use, for other projects that agree", func(r *rig) {
			r.install(key, "1.0.0", filepath.Join(r.claude, "elsewhere"))
			r.install(key, "1.0.0", filepath.Join(r.claude, "elsewhere", "too"))
			r.inUse(key, "1.0.0", claudePID)
		}, installed{"1.0.0", "sha-1.0.0"}},
		{"a commit of which Claude Code keeps the start", func(r *rig) {
			r.install(key, "1.0.0", "")["gitCommitSha"] = "c9308d8f85c0000000008e3a56b6d03a2ffec3d1"
		}, installed{"1.0.0", "c9308d8f85c0"}},
		{"a commit with zeros elsewhere", func(r *rig) {
			r.install(key, "1.0.0", "")["gitCommitSha"] = "c9308d8f85c00000001e9c9620743e5000000000"
		}, installed{"1.0.0", "c9308d8f85c00000001e9c9620743e5000000000"}},
		{"in use by another session", func(r *rig) {
			r.install(key, "2.0.0", "")
			r.install(key, "1.0.0", r.checkout)
			r.inUse(key, "1.0.0", "4243")
		}, installed{"2.0.0", "sha-2.0.0"}},
		{"two versions in use by the session", func(r *rig) {
			r.install(key, "1.0.0", r.checkout)
			r.install(key, "2.0.0", "")
			r.inUse(key, "1.0.0", claudePID)
			r.inUse(key, "2.0.0", claudePID)
		}, unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			c.setUp(r)
			got, ok := r.find(r.worktree, "greet:hello")
			if !ok || got.Name != "greet:hello" || (installed{got.Version, got.Commit}) != c.want {
				t.Errorf("%+v, %t, want %+v", got, ok, c.want)
			}
			if (got.Fingerprint != "") != (c.want != unknown) {
				t.Errorf("fingerprint = %q for the version %q", got.Fingerprint, c.want.version)
			}
		})
	}
}

// Without a version, no folder is known: the working directory, which can hold any repo, isn't the plugin's.
func TestAnUnknownVersionHasNoFolder(t *testing.T) {
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.install("greet@acme", "2.0.0", "")
	r.inUse("greet@acme", "1.0.0", claudePID)
	r.inUse("greet@acme", "2.0.0", claudePID)
	t.Chdir(r.copyOf("greet@acme", "1.0.0"))
	if got, ok := r.find(r.checkout, "greet:hello"); !ok || got != (outbox.Skill{Name: "greet:hello", Marketplace: "acme"}) {
		t.Errorf("%+v, %t, want the name and the marketplace alone", got, ok)
	}
}

func TestTheProjectIsFoundThroughALink(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", r.checkout)
	r.install("greet@acme", "2.0.0", r.worktree)
	link := filepath.Join(filepath.Dir(r.checkout), "link")
	if err := os.Symlink(r.worktree, link); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.find(link, "greet:hello"); got.Version != "2.0.0" {
		t.Errorf("version = %q, want 2.0.0", got.Version)
	}
}

func TestWithoutTheSessionsProcess(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.process = ""
	r.install("greet@acme", "2.0.0", "")
	r.install("greet@acme", "1.0.0", r.checkout)
	r.inUse("greet@acme", "1.0.0", claudePID)
	if got, _ := r.find(r.checkout, "greet:hello"); got.Version != "2.0.0" {
		t.Errorf("version = %q, want the first row's, 2.0.0", got.Version)
	}
}

// Such a skill can be one that a person uploaded for themselves.
func TestASkillOfNoInstalledPlugin(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("wave@acme", "1.0.0", "")
	r.rows["greet"] = []map[string]any{{"version": "9.9.9"}}
	r.rows["bow@acme"] = []map[string]any{}
	for _, name := range []string{"greet:hello", "bow:hello", "uploads:notes", ":hello"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("%s: %+v, want none", name, got)
		}
	}
}

// A row that names no folder isn't a plugin in the working directory, which can hold any repo.
func TestARowWithNoFolder(t *testing.T) {
	r := newRig(t)
	r.rows["greet@acme"] = []map[string]any{{"version": "1.0.0"}}
	here := t.TempDir()
	r.writeJSON(filepath.Join(here, ".claude-plugin", "plugin.json"), map[string]any{"name": "here"})
	t.Chdir(here)
	if got, ok := r.find(r.checkout, "here:hello"); ok {
		t.Errorf("%+v, want none", got)
	}
}

// The name is the team's, whichever project has the plugin, though its version here isn't known.
func TestASkillOfAPluginInstalledElsewhere(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	elsewhere := filepath.Join(r.claude, "elsewhere")
	r.install("greet@acme", "1.0.0", elsewhere)
	if got, ok := r.find(r.checkout, ":hello"); ok {
		t.Errorf("no name before the colon: %+v, want none", got)
	}
	row := r.install("go-skills@acme", "1.0.0", elsewhere)
	r.writeJSON(filepath.Join(row["installPath"].(string), ".claude-plugin", "plugin.json"), map[string]any{"name": "golang-skills"})
	for _, name := range []string{"greet:hello", "golang-skills:hello"} {
		if got, ok := r.find(r.checkout, name); !ok || got != (outbox.Skill{Name: name}) {
			t.Errorf("%s: %+v, %t, want the name alone", name, got, ok)
		}
	}
}

func TestAPluginIsFoundByTheNameItsSkillsHave(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	row := r.install("go-skills@acme", "1.0.0", "")
	r.writeJSON(filepath.Join(row["installPath"].(string), ".claude-plugin", "plugin.json"), map[string]any{"name": "golang-skills"})

	if got, _ := r.find(r.checkout, "golang-skills:hello"); got.Version != "1.0.0" || got.Marketplace != "acme" {
		t.Errorf("by the manifest's name: %+v", got)
	}
	if got, ok := r.find(r.checkout, "go-skills:hello"); got.Version != "" || !ok {
		t.Errorf("by the installed name: %+v, %t, want the name alone", got, ok)
	}

	if err := os.Remove(filepath.Join(row["installPath"].(string), ".claude-plugin", "plugin.json")); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.find(r.checkout, "go-skills:hello"); got.Version != "1.0.0" {
		t.Errorf("with no manifest: %+v", got)
	}
}

func TestOneNameFromTwoMarketplaces(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.install("greet@globex", "2.0.0", "")

	if got, ok := r.find(r.checkout, "greet:hello"); !ok || got != (outbox.Skill{Name: "greet:hello"}) {
		t.Errorf("nothing tells them apart: %+v, %t, want the name alone", got, ok)
	}
	r.inUse("greet@globex", "2.0.0", claudePID)
	if got, _ := r.find(r.checkout, "greet:hello"); got.Marketplace != "globex" || got.Version != "2.0.0" {
		t.Errorf("globex's is in use: %+v", got)
	}
}

// The desktop app can run its own copy of a plugin that is installed too. Claude Code marks every installed one it loads.
func TestAnInstalledPluginTheSessionDidNotLoad(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.install("other@acme", "2.0.0", "")
	r.inUse("other@acme", "2.0.0", claudePID)

	if got, ok := r.find(r.checkout, "greet:hello"); !ok || got != (outbox.Skill{Name: "greet:hello"}) {
		t.Errorf("%+v, %t, want the name alone", got, ok)
	}
	if got, _ := r.find(r.checkout, "other:hello"); got.Version != "2.0.0" {
		t.Errorf("the one it loaded: %+v", got)
	}
}

func TestWhereAPluginComesFrom(t *testing.T) {
	t.Parallel()
	acme := map[string]any{"source": "github", "repo": "acme/skills"}
	for _, c := range []struct {
		name        string
		marketplace map[string]any
		source      any
		repository  string
		folder      string
	}{
		{"a folder of the marketplace", acme, "./plugins/greet", "https://github.com/acme/skills", "plugins/greet/skills/hello"},
		{"the marketplace itself", acme, "./", "https://github.com/acme/skills", "skills/hello"},
		{"a marketplace at an address", map[string]any{"source": "git", "url": "git@gitlab.acme.com:acme/web/skills.git"}, "./greet",
			"https://gitlab.acme.com/acme/web/skills", "greet/skills/hello"},
		{"a repo on GitHub", acme, map[string]any{"source": "github", "repo": "globex/greet"}, "https://github.com/globex/greet", "skills/hello"},
		{"an address", acme, map[string]any{"source": "url", "url": "https://ada:token@Git.acme.com:8443/acme/greet.git"},
			"https://git.acme.com:8443/acme/greet", "skills/hello"},
		{"a folder of a repo", acme, map[string]any{"source": "git-subdir", "url": "https://github.com/globex/tools.git", "path": "agents/greet"},
			"https://github.com/globex/tools", "agents/greet/skills/hello"},
		{"a folder outside the repo", acme, map[string]any{"source": "git-subdir", "url": "https://github.com/globex/tools.git", "path": "../x"}, "", ""},
		{"another kind", acme, map[string]any{"source": "npm", "package": "greet"}, "", ""},
		{"a name for a folder", acme, "greet", "", ""},
		{"an address that isn't one", acme, map[string]any{"source": "url", "url": "/tmp/greet"}, "", ""},
		{"an ssh alias", acme, map[string]any{"source": "url", "url": "git@github.com-work:acme/greet.git"}, "", ""},
		{"an ssh alias written like a server, which nothing tells from one", acme,
			map[string]any{"source": "url", "url": "git@github.work:acme/greet.git"}, "https://github.work/acme/greet", "skills/hello"},
		{"an ssh alias of one word", acme, map[string]any{"source": "url", "url": "git@work:acme/greet.git"}, "", ""},
		{"a web server of one word", acme, map[string]any{"source": "url", "url": "https://gitlab/acme/greet.git"}, "https://gitlab/acme/greet", "skills/hello"},
		{"a token after the path", acme, map[string]any{"source": "url", "url": "https://git.acme.com/acme/greet?token=ken"}, "", ""},
		{"a server without https", acme, map[string]any{"source": "url", "url": "http://git.acme.com/acme/greet"}, "http://git.acme.com/acme/greet", "skills/hello"},
		{"an ssh address with a port", acme, map[string]any{"source": "url", "url": "ssh://git@gitlab.acme.com:2222/acme/greet.git"},
			"https://gitlab.acme.com/acme/greet", "skills/hello"},
		{"a password in the path", acme, map[string]any{"source": "url", "url": "https://git.acme.com/to/ken@acme/greet"}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.install("greet@acme", "1.0.0", "")
			r.marketplace("acme", c.marketplace, "greet", c.source)
			got, _ := r.find(r.checkout, "greet:hello")
			if got.Repository != c.repository || got.Folder != c.folder {
				t.Errorf("from %q in %q, want %q in %q", got.Folder, got.Repository, c.folder, c.repository)
			}
			if got.Version != "1.0.0" || got.Commit != "sha-1.0.0" || got.Fingerprint == "" {
				t.Errorf("%+v, want the version, the commit and the fingerprint", got)
			}
		})
	}
}

func TestAPluginOfTheDirectory(t *testing.T) {
	t.Parallel()
	for key, want := range map[string][2]string{
		"github.com/globex/greet#":               {"https://github.com/globex/greet", "skills/hello"},
		"github.com/globex/tools#packages/greet": {"https://github.com/globex/tools", "packages/greet/skills/hello"},
		"github.com/globex/tools#../greet":       {"", ""},
		"greet":                                  {"", ""},
	} {
		r := newRig(t)
		r.install("greet@anthropic-plugin-directory", "1.0.0", "")["directoryRepositoryKey"] = key
		got, _ := r.find(r.checkout, "greet:hello")
		if got.Repository != want[0] || got.Folder != want[1] {
			t.Errorf("%s: %q in %q, want %q", key, got.Folder, got.Repository, want)
		}
	}
}

func TestAMarketplaceOnThisComputer(t *testing.T) {
	t.Parallel()
	local := map[string]any{"source": "directory", "path": "/home/ada/skills"}
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.marketplace("acme", local, "greet", "./greet")
	if got, ok := r.find(r.checkout, "greet:hello"); !ok || got != (outbox.Skill{Name: "greet:hello", Marketplace: "acme"}) {
		t.Errorf("its own plugin runs from its folder: %+v, %t, want no version", got, ok)
	}

	r.marketplace("acme", local, "greet", "greet")
	if got, _ := r.find(r.checkout, "greet:hello"); got.Version != "" {
		t.Errorf("a source written another way: %+v, want no version", got)
	}
	r.marketplace("acme", local, "renamed", "./greet")
	if got, _ := r.find(r.checkout, "greet:hello"); got.Version != "" {
		t.Errorf("no longer in the catalog: %+v, want no version", got)
	}
	r.marketplace("acme", map[string]any{"source": "file", "path": "/home/ada/marketplace.json"}, "greet", "./greet")
	if got, _ := r.find(r.checkout, "greet:hello"); got.Version != "" {
		t.Errorf("a catalog that is a file: %+v, want no version", got)
	}

	r.marketplace("acme", local, "greet", map[string]any{"source": "github", "repo": "globex/greet"})
	if got, _ := r.find(r.checkout, "greet:hello"); got.Version != "1.0.0" || got.Repository != "https://github.com/globex/greet" {
		t.Errorf("a plugin from elsewhere is a copy: %+v", got)
	}
}

func TestDamagedPluginFiles(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.marketplace("acme", map[string]any{"source": "github", "repo": "acme/skills"}, "greet", "./greet")
	r.write(filepath.Join(r.claude, "plugins", "marketplaces", "acme", ".claude-plugin", "marketplace.json"), "{")
	if got, ok := r.find(r.checkout, "greet:hello"); !ok || got.Version != "1.0.0" || got.Repository != "" {
		t.Errorf("without a catalog: %+v, %t", got, ok)
	}

	r.write(filepath.Join(r.claude, "plugins", "installed_plugins.json"), "{")
	checkout, err := git.OpenAt(context.Background(), r.checkout)
	if err != nil {
		t.Fatal(err)
	}
	finder := hook.Finder{ClaudeDir: r.claude, ProjectDir: r.checkout, Checkout: checkout}
	if got, ok := finder.Find(context.Background(), "greet:hello"); ok {
		t.Errorf("without the installed plugins: %+v, want none", got)
	}
}
