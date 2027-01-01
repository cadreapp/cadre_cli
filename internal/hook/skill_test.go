package hook_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/hook"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

func TestASkillInAFolderTheManifestLists(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(r *rig, row map[string]any, folder string){
		"the skill itself": func(r *rig, _ map[string]any, folder string) {
			r.writeJSON(filepath.Join(folder, ".claude-plugin", "plugin.json"),
				map[string]any{"name": "greet", "skills": []string{"./missing/tdd", "../../outside/tdd", "./skills/engineering/tdd"}})
		},
		"a folder of skills": func(r *rig, _ map[string]any, folder string) {
			r.writeJSON(filepath.Join(folder, ".claude-plugin", "plugin.json"), map[string]any{"name": "greet", "skills": "./skills/engineering/"})
		},
		"the catalog's entry": func(_ *rig, row map[string]any, _ string) {
			row["entryDeclarations"] = map[string]any{"skills": []string{"./skills/engineering/tdd"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			row := r.install("greet@acme", "1.0.0", "")
			folder := row["installPath"].(string)
			r.write(filepath.Join(folder, "skills", "engineering", "tdd", "SKILL.md"), "tdd")
			r.write(filepath.Join(folder, "..", "..", "outside", "tdd", "SKILL.md"), "outside")
			r.marketplace("acme", map[string]any{"source": "github", "repo": "acme/skills"}, "greet", "./greet")
			set(r, row, folder)
			if got, _ := r.find(r.checkout, "greet:tdd"); got.Folder != "greet/skills/engineering/tdd" || got.Fingerprint == "" {
				t.Errorf("%+v, want the folder listed", got)
			}
			if got, _ := r.find(r.checkout, "greet:hello"); got.Folder != "greet/skills/hello" {
				t.Errorf("a skill in the usual place: %+v", got)
			}
		})
	}
}

func TestAPluginsCommandKeepsItsVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.marketplace("acme", map[string]any{"source": "github", "repo": "acme/skills"}, "greet", "./greet")
	want := outbox.Skill{Name: "greet:wave", Marketplace: "acme", Version: "1.0.0", Commit: "sha-1.0.0", Repository: "https://github.com/acme/skills"}
	if got, ok := r.find(r.checkout, "greet:wave"); !ok || got != want {
		t.Errorf("%+v, %t\nwant %+v", got, ok, want)
	}
}

func TestNamesThatLeaveTheirFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.write(filepath.Join(r.copyOf("greet@acme", "1.0.0"), "outside", "SKILL.md"), "outside")
	r.write(filepath.Join(r.copyOf("greet@acme", "1.0.0"), "SKILL.md"), "the plugin's folder")
	r.write(filepath.Join(r.copyOf("greet@acme", "1.0.0"), "skills", "SKILL.md"), "the skills' folder")
	r.write(filepath.Join(r.checkout, "outside", "SKILL.md"), "outside")
	r.write(filepath.Join(r.checkout, ".claude", "SKILL.md"), "Claude Code's folder")
	r.write(filepath.Join(r.checkout, ".claude", "skills", "SKILL.md"), "the skills' folder")
	r.commit()
	for _, name := range []string{"greet:../outside", "greet:..", "greet:.", "greet:hello/../hello", "greet:"} {
		if got, ok := r.find(r.checkout, name); !ok || got.Fingerprint != "" || got.Folder != "" {
			t.Errorf("%q: %+v, %t, want no folder", name, got, ok)
		}
	}
	for _, name := range []string{"../../outside", "..", ".", "", "x/../../..:outside"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("%q: %+v, want none", name, got)
		}
	}
}

func TestACommittedSkill(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	real := filepath.Join(r.checkout, ".agents", "skills", "ash-framework")
	r.write(filepath.Join(real, "SKILL.md"), "ash")
	r.write(filepath.Join(r.checkout, "apps", "web", ".claude", "skills", "deploy", "SKILL.md"), "deploy")
	link := filepath.Join(r.checkout, ".claude", "skills", "ash-framework")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.agents/skills/ash-framework", link); err != nil {
		t.Fatal(err)
	}
	commit := r.commit()
	r.write(filepath.Join(r.checkout, "later.txt"), "later")
	r.commit()

	got, ok := r.find(r.checkout, "ash-framework")
	want := outbox.Skill{Name: "ash-framework", Repository: "https://github.com/acme/api", Folder: ".agents/skills/ash-framework", Commit: commit, Fingerprint: got.Fingerprint}
	if !ok || got != want || got.Fingerprint == "" {
		t.Errorf("%+v, %t\nwant %+v, with a fingerprint", got, ok, want)
	}
	if got, ok := r.find(r.checkout, "apps/web:deploy"); !ok || got.Name != "apps/web:deploy" || got.Folder != "apps/web/.claude/skills/deploy" || got.Commit != commit {
		t.Errorf("in a folder of its own: %+v, %t", got, ok)
	}

	r.write(filepath.Join(r.checkout, ".git", "info", "exclude"), "*.log\nnode_modules\n")
	r.write(filepath.Join(real, "run.log"), "what its script wrote")
	r.write(filepath.Join(real, "node_modules", "big.js"), strings.Repeat("x", 20<<20+1))
	locked := filepath.Join(real, "node_modules", "locked")
	if err := os.Mkdir(locked, 0); err != nil { // it isn't even looked in
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if got, ok := r.find(r.checkout, "ash-framework"); !ok || got != want {
		t.Errorf("with files git ignores: %+v, %t\nwant %+v", got, ok, want)
	}

	r.write(filepath.Join(real, "notes.md"), "not committed")
	if got, ok := r.find(r.checkout, "ash-framework"); !ok || got.Commit != "" || got.Fingerprint == want.Fingerprint {
		t.Errorf("with a change of its own: %+v, %t, want no commit and another fingerprint", got, ok)
	}
}

// What git ignores can be in the folder, so its text isn't known to be the committed one.
func TestACommittedSkillWhenGitCannotTellWhatItIgnores(t *testing.T) {
	r := newRig(t)
	r.write(filepath.Join(r.checkout, ".claude", "skills", "house", "SKILL.md"), "house")
	r.commit()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stub := "#!/bin/sh\ncase \"$*\" in *--ignored*) exit 128;; esac\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	want := outbox.Skill{Name: "house", Repository: "https://github.com/acme/api", Folder: ".claude/skills/house"}
	if got, ok := r.find(r.checkout, "house"); !ok || got != want {
		t.Errorf("%+v, %t\nwant %+v", got, ok, want)
	}
}

func TestASkillTheTeamDoesNotHave(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, name := range []string{"shared", "hidden"} {
		r.write(filepath.Join(r.checkout, ".claude", "skills", name, "SKILL.md"), name)
	}
	outside := filepath.Join(filepath.Dir(r.checkout), "outside")
	r.write(filepath.Join(outside, "SKILL.md"), "outside")
	if err := os.Symlink(outside, filepath.Join(r.checkout, ".claude", "skills", "linked-out")); err != nil {
		t.Fatal(err)
	}
	r.commit()
	r.write(filepath.Join(r.checkout, ".claude", "skills", "untracked", "SKILL.md"), "untracked")
	r.write(filepath.Join(r.claude, "skills", "hidden", "SKILL.md"), "the person's own")

	if _, ok := r.find(r.checkout, "shared"); !ok {
		t.Error("shared: want it found")
	}
	for _, name := range []string{"untracked", "hidden", "linked-out", "dataviz"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("%s: %+v, want none", name, got)
		}
	}
}

// fingerprintOf is the fingerprint of the skill hello once change has run on its folder.
func fingerprintOf(t *testing.T, change func(r *rig, folder string)) string {
	t.Helper()
	r := newRig(t)
	folder := filepath.Join(r.install("greet@acme", "1.0.0", "")["installPath"].(string), "skills", "hello")
	r.write(filepath.Join(folder, "references", "a.md"), "a")
	change(r, folder)
	got, _ := r.find(r.checkout, "greet:hello")
	return got.Fingerprint
}

func TestFingerprint(t *testing.T) {
	t.Parallel()
	want := fingerprintOf(t, func(*rig, string) {})
	if len(want) != 64 {
		t.Fatalf("fingerprint = %q, want a SHA-256", want)
	}
	for name, change := range map[string]func(r *rig, folder string){
		"another date": func(_ *rig, folder string) {
			old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(filepath.Join(folder, "SKILL.md"), old, old); err != nil {
				t.Fatal(err)
			}
		},
		"files a script or the Finder left": func(r *rig, folder string) {
			r.write(filepath.Join(folder, "scripts", "__pycache__", "x.pyc"), "x")
			r.write(filepath.Join(folder, ".DS_Store"), "x")
		},
	} {
		if got := fingerprintOf(t, change); got != want {
			t.Errorf("%s: %q, want the same", name, got)
		}
	}
	for name, change := range map[string]func(r *rig, folder string){
		"another text": func(r *rig, folder string) { r.write(filepath.Join(folder, "references", "a.md"), "b") },
		"another name": func(_ *rig, folder string) {
			if err := os.Rename(filepath.Join(folder, "references", "a.md"), filepath.Join(folder, "references", "b.md")); err != nil {
				t.Fatal(err)
			}
		},
		"a link inside": func(_ *rig, folder string) {
			if err := os.Symlink("SKILL.md", filepath.Join(folder, "link.md")); err != nil {
				t.Fatal(err)
			}
		},
		"text moved from a file to its name": func(r *rig, folder string) {
			if err := os.Remove(filepath.Join(folder, "references", "a.md")); err != nil {
				t.Fatal(err)
			}
			r.write(filepath.Join(folder, "references", "a.mda"), "")
		},
	} {
		if got := fingerprintOf(t, change); got == want || got == "" {
			t.Errorf("%s: %q, want another", name, got)
		}
	}
}

func TestFingerprintOfALinkIsWhereItGoes(t *testing.T) {
	t.Parallel()
	to := func(target string) string {
		return fingerprintOf(t, func(_ *rig, folder string) {
			if err := os.Symlink(target, filepath.Join(folder, "link.md")); err != nil {
				t.Fatal(err)
			}
		})
	}
	if a, b := to("SKILL.md"), to("references/a.md"); a == b || a == "" || b == "" {
		t.Errorf("%q and %q, want two fingerprints", a, b)
	}
}

// The text is somewhere else, where neither the folder's files nor its commits say how it changed.
func TestASkillWhoseTextIsALink(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.write(filepath.Join(r.checkout, "shared", "rules.md"), "rules")
	r.write(filepath.Join(r.checkout, ".claude", "skills", "rules", "notes.md"), "notes")
	if err := os.Symlink("../../../shared/rules.md", filepath.Join(r.checkout, ".claude", "skills", "rules", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	r.commit()
	want := outbox.Skill{Name: "rules", Repository: "https://github.com/acme/api", Folder: ".claude/skills/rules"}
	if got, ok := r.find(r.checkout, "rules"); !ok || got != want {
		t.Errorf("%+v, %t\nwant %+v", got, ok, want)
	}
}

func TestAPersonalCommandInAFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.installAll("parallel", "a", "local", "web", "x") // whose names would be recorded
	r.write(filepath.Join(r.claude, "commands", "parallel", "cleanup.md"), "mine")
	r.write(filepath.Join(r.checkout, "x", "y", ".claude", "skills", "secret", "SKILL.md"), "not committed")
	r.write(filepath.Join(r.claude, "commands", "greet", "mine.md"), "mine")
	r.write(filepath.Join(r.claude, "commands", "a", "b", "c.md"), "mine")
	r.write(filepath.Join(r.worktree, ".claude", "commands", "local", "run.md"), "not committed")
	r.write(filepath.Join(r.checkout, "web", ".claude", "skills", "secret", "SKILL.md"), "not committed")
	for _, name := range []string{"parallel:cleanup", "greet:mine", "a:b:c"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("%s: %+v, want none", name, got)
		}
	}
	if got, ok := r.find(r.worktree, "local:run"); ok {
		t.Errorf("the project's command: %+v, want none", got)
	}
	for _, name := range []string{"web:secret", "x/y:secret"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("a skill that isn't committed, %s: %+v, want none", name, got)
		}
	}
	r.commit()
	if got, ok := r.find(r.checkout, "web:secret"); !ok || got.Folder != "web/.claude/skills/secret" {
		t.Errorf("once committed: %+v, %t", got, ok)
	}
}

// Claude Code keeps the skills of the project it started in, wherever the agent goes from there.
func TestACommittedSkillOfTheSessionsProject(t *testing.T) {
	t.Parallel()
	text := func(r *rig, checkout, skill, text string) {
		r.write(filepath.Join(checkout, ".claude", "skills", skill, "SKILL.md"), text)
	}
	r := newRig(t)
	text(r, r.checkout, "same", "same")
	text(r, r.checkout, "edited", "one")
	text(r, r.checkout, "main-only", "main")
	r.commit()
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	text(r, r.worktree, "same", "same")
	text(r, r.worktree, "edited", "two")
	text(r, r.worktree, "worktree-only", "worktree")
	run(r.worktree, "add", "-A")
	run(r.worktree, "commit", "-m", "skills")

	// The session started in the main checkout, and the agent is in the worktree.
	r.agentIn = r.worktree
	if got, ok := r.find(r.checkout, "same"); !ok || got.Fingerprint == "" || got.Commit == "" {
		t.Errorf("the same text in both: %+v, %t", got, ok)
	}
	want := outbox.Skill{Name: "edited", Repository: "https://github.com/acme/api", Folder: ".claude/skills/edited"}
	if got, ok := r.find(r.checkout, "edited"); !ok || got != want {
		t.Errorf("another text in each: %+v, %t\nwant %+v", got, ok, want)
	}
	for _, name := range []string{"main-only", "worktree-only"} {
		if got, ok := r.find(r.checkout, name); !ok || got.Fingerprint == "" {
			t.Errorf("%s: %+v, %t, want it found", name, got, ok)
		}
	}

	// It started in another repository, whose skills aren't this one's.
	other := filepath.Join(filepath.Dir(r.checkout), "other")
	text(r, other, "same", "same")
	run(other, "init", "-b", "main")
	run(other, "remote", "add", "origin", "https://github.com/acme/other.git")
	run(other, "add", "-A")
	run(other, "commit", "-m", "skills")
	r.agentIn = r.checkout
	if got, ok := r.find(other, "same"); ok {
		t.Errorf("another repository's: %+v, want none", got)
	}
}

// What a session can load comes from where it started, so that is where a private skill shows.
func TestAPrivateSkillOfTheSessionsProject(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.installAll("web", "local", "other")
	r.write(filepath.Join(r.checkout, "apps", "web", "code.go"), "code")
	r.commit()
	write := func(root, path string) { r.write(filepath.Join(root, path), "private") }
	write(r.checkout, "web/.claude/skills/secret/SKILL.md")
	write(r.checkout, ".claude/skills/deploy/SKILL.md")
	write(r.checkout, ".claude/commands/local/run.md")
	r.write(filepath.Join(r.worktree, ".claude", "skills", "deploy", "SKILL.md"), "the team's")
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-m", "deploy"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = r.worktree
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	r.agentIn = r.worktree
	for _, name := range []string{"web:secret", "deploy", "local:run"} {
		if got, ok := r.find(r.checkout, name); ok {
			t.Errorf("from a worktree, %s: %+v, want none", name, got)
		}
	}
	if got, ok := r.find(r.worktree, "deploy"); !ok || got.Fingerprint == "" {
		t.Errorf("in a session of the worktree: %+v, %t, want it found", got, ok)
	}

	r.agentIn = r.checkout
	inFolder := filepath.Join(r.checkout, "apps", "web")
	if got, ok := r.find(inFolder, "local:run"); ok {
		t.Errorf("from a folder of the repo: %+v, want none", got)
	}

	r.agentIn = r.worktree
	for _, name := range []string{"deploy", "local:run"} {
		if got, ok := r.find(inFolder, name); ok {
			t.Errorf("from a folder of the repo, in a worktree, %s: %+v, want none", name, got)
		}
	}

	outside := filepath.Join(filepath.Dir(r.checkout), "no-repo")
	write(outside, ".claude/skills/deploy/SKILL.md")
	write(outside, ".claude/commands/other/run.md")
	for _, name := range []string{"deploy", "other:run"} {
		if got, ok := r.find(outside, name); ok {
			t.Errorf("from a folder with no repo, %s: %+v, want none", name, got)
		}
	}
	if err := os.RemoveAll(filepath.Join(outside, ".claude")); err != nil {
		t.Fatal(err)
	}
	if got, ok := r.find(outside, "deploy"); !ok || got.Fingerprint == "" {
		t.Errorf("once that folder has none: %+v, %t, want the worktree's", got, ok)
	}
}

func TestASessionInAFolderWithSkillsOfItsOwn(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.write(filepath.Join(r.checkout, "apps", "web", ".claude", "skills", "deploy", "SKILL.md"), "deploy")
	r.write(filepath.Join(r.checkout, "apps", "web", ".claude", "skills", "mine", "SKILL.md"), "mine")
	r.git("add", "apps/web/.claude/skills/deploy")
	r.git("commit", "-m", "deploy")
	r.agentIn = r.checkout
	inFolder := filepath.Join(r.checkout, "apps", "web")
	if got, ok := r.find(inFolder, "deploy"); !ok || got.Folder != "apps/web/.claude/skills/deploy" {
		t.Errorf("%+v, %t, want the folder's", got, ok)
	}
	if got, ok := r.find(inFolder, "mine"); ok {
		t.Errorf("not committed: %+v, want none", got)
	}

	// Claude Code looks in every folder from there up to the top.
	r.installAll("local", "docs")
	between := func(name string) {
		r.write(filepath.Join(r.checkout, "apps", ".claude", "skills", name, "SKILL.md"), name)
	}
	between("between")
	r.git("add", "apps/.claude/skills/between")
	r.git("commit", "-m", "between")
	between("private")
	r.write(filepath.Join(r.checkout, "apps", ".claude", "commands", "local", "run.md"), "mine")
	r.write(filepath.Join(r.checkout, "apps", "docs", ".claude", "skills", "secret", "SKILL.md"), "mine")
	r.write(filepath.Join(r.checkout, ".claude", "skills", "private", "SKILL.md"), "the team's, which the nearer one hides")
	r.git("add", ".claude/skills/private")
	r.git("commit", "-m", "top")
	r.agentIn = r.worktree
	if got, ok := r.find(inFolder, "between"); !ok || got.Folder != "apps/.claude/skills/between" {
		t.Errorf("one folder up: %+v, %t, want it found", got, ok)
	}
	for _, name := range []string{"private", "local:run", "docs:secret"} {
		if got, ok := r.find(inFolder, name); ok {
			t.Errorf("one folder up, %s: %+v, want none", name, got)
		}
	}
}

func TestFingerprintStopsAtTwentyMegabytes(t *testing.T) {
	t.Parallel()
	big := func(size int) func(r *rig, folder string) {
		return func(r *rig, folder string) {
			if err := os.RemoveAll(filepath.Join(folder, "references")); err != nil {
				t.Fatal(err)
			}
			r.write(filepath.Join(folder, "SKILL.md"), "")
			r.write(filepath.Join(folder, "big.bin"), strings.Repeat("x", size))
		}
	}
	if got := fingerprintOf(t, big(20<<20)); got == "" {
		t.Error("20 MB has no fingerprint")
	}
	if got := fingerprintOf(t, big(20<<20+1)); got != "" {
		t.Errorf("over 20 MB: %q, want none", got)
	}
}

func TestFingerprintOfWhatCannotBeRead(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	for _, name := range []string{"references", filepath.Join("references", "a.md")} {
		got := fingerprintOf(t, func(_ *rig, folder string) {
			path := filepath.Join(folder, name)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(path, 0o755) })
		})
		if got != "" {
			t.Errorf("%s: %q, want none", name, got)
		}
	}
}

func TestFindWithNoTimeLeft(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.install("greet@acme", "1.0.0", "")
	r.install("wave@acme", "1.0.0", r.checkout)
	r.find(r.checkout, "greet:hello")
	checkout, err := git.OpenAt(context.Background(), r.checkout)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, ok := hook.Finder{ClaudeDir: r.claude, ProjectDir: r.checkout, Checkout: checkout}.Find(ctx, "greet:hello")
	if !ok || got.Version != "1.0.0" || got.Fingerprint != "" {
		t.Errorf("%+v, %t, want the version and no fingerprint", got, ok)
	}
	// git can't say which checkout is the main one.
	got, ok = hook.Finder{ClaudeDir: r.claude, ProjectDir: r.worktree, Checkout: checkout}.Find(ctx, "wave:hello")
	if !ok || got != (outbox.Skill{Name: "wave:hello"}) {
		t.Errorf("%+v, %t, want the name alone", got, ok)
	}
}
