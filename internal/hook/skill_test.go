package hook_test

import (
	"context"
	"os"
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

	r.write(filepath.Join(real, "notes.md"), "not committed")
	if got, ok := r.find(r.checkout, "ash-framework"); !ok || got.Commit != "" || got.Fingerprint == want.Fingerprint {
		t.Errorf("with a change of its own: %+v, %t, want no commit and another fingerprint", got, ok)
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
		"a link inside": func(_ *rig, folder string) {
			if err := os.Symlink("SKILL.md", filepath.Join(folder, "link.md")); err != nil {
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
