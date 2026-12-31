package git_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/git"
)

// openAt opens the checkout at dir without moving the test there.
func openAt(t *testing.T, dir string) git.Checkout {
	t.Helper()
	c, err := git.OpenAt(context.Background(), dir)
	if err != nil {
		t.Fatalf("OpenAt(%s): %v", dir, err)
	}
	return c
}

func milestoneOf(t *testing.T, c git.Checkout, branch string) string {
	t.Helper()
	got, err := c.Milestone(context.Background(), branch)
	if err != nil {
		t.Fatalf("Milestone(%q): %v", branch, err)
	}
	return got
}

func TestOpenAtFindsTheTopLevelOfAnotherFolder(t *testing.T) {
	dir := repo(t)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	sameDir(t, openAt(t, sub).Dir, dir)
}

func TestMilestoneFollowsItsBranch(t *testing.T) {
	const want = "colette/wish-reminders/3"
	dir := repo(t)
	c := openAt(t, dir)
	run(t, dir, "switch", "-c", "a.b/c")
	if got := milestoneOf(t, c, "a.b/c"); got != "" {
		t.Errorf("before it is set: %q, want none", got)
	}

	if err := c.SetMilestone(context.Background(), "a.b/c", "colette/gift-wrapping/1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetMilestone(context.Background(), "a.b/c", want); err != nil {
		t.Fatal(err)
	}
	if got := milestoneOf(t, c, "a.b/c"); got != want {
		t.Errorf("set twice: %q, want %q", got, want)
	}
	if got := milestoneOf(t, c, "main"); got != "" {
		t.Errorf("another branch: %q, want none", got)
	}

	linked := filepath.Join(t.TempDir(), "linked")
	run(t, dir, "worktree", "add", "-b", "other", linked)
	if got := milestoneOf(t, openAt(t, linked), "a.b/c"); got != want {
		t.Errorf("from a linked worktree: %q, want %q", got, want)
	}

	run(t, dir, "branch", "-m", "a.b/c", "renamed")
	if got := milestoneOf(t, c, "renamed"); got != want {
		t.Errorf("renamed: %q, want %q", got, want)
	}

	run(t, dir, "switch", "main")
	run(t, dir, "branch", "-D", "renamed")
	if got := milestoneOf(t, c, "renamed"); got != "" {
		t.Errorf("deleted: %q, want none", got)
	}
}

func TestMilestoneWhenGitFails(t *testing.T) {
	if got, err := (git.Checkout{Dir: outside(t)}).Milestone(context.Background(), "main"); err == nil {
		t.Errorf("Milestone = %q with no error, want git's", got)
	}
}

func TestDefaultBranch(t *testing.T) {
	for _, c := range []struct {
		name string
		refs map[string]string // a remote ref and what it points at
		want string
	}{
		{"origin/HEAD wins", map[string]string{"main": "", "trunk": "", "HEAD": "refs/remotes/origin/trunk"}, "trunk"},
		{"a default branch with a slash", map[string]string{"release/next": "", "HEAD": "refs/remotes/origin/release/next"}, "release/next"},
		{"origin/main without origin/HEAD", map[string]string{"main": "", "master": ""}, "main"},
		{"origin/master alone", map[string]string{"master": ""}, "master"},
		{"none of them", map[string]string{"trunk": ""}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := repo(t)
			for ref, target := range c.refs {
				if target == "" {
					run(t, dir, "update-ref", "refs/remotes/origin/"+ref, "HEAD")
				} else {
					run(t, dir, "symbolic-ref", "refs/remotes/origin/"+ref, target)
				}
			}
			got, err := openAt(t, dir).DefaultBranch(context.Background())
			if err != nil || got != c.want {
				t.Errorf("DefaultBranch = %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

func TestDefaultBranchWhenGitFails(t *testing.T) {
	if got, err := (git.Checkout{Dir: outside(t)}).DefaultBranch(context.Background()); err == nil {
		t.Errorf("DefaultBranch = %q with no error, want git's", got)
	}
}

func TestCodeChanged(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(t *testing.T, origin, work string)
		want   bool
	}{
		{"a new branch", func(*testing.T, string, string) {}, false},
		{"a commit under docs", func(t *testing.T, _, work string) { commitIn(t, work, "docs/plan.md") }, false},
		{"an untracked file under docs", func(t *testing.T, _, work string) { writeIn(t, work, "docs/plan.md") }, false},
		{"an ignored file", func(t *testing.T, _, work string) {
			write(t, filepath.Join(work, ".git", "info", "exclude"), "ignored.txt\n")
			writeIn(t, work, "ignored.txt")
		}, false},
		{"a commit only on the default branch", func(t *testing.T, origin, work string) {
			other := filepath.Join(t.TempDir(), "other")
			run(t, work, "clone", origin, other)
			commit(t, other, "later.txt")
			run(t, other, "push", "origin", "main")
			run(t, work, "fetch", "origin")
		}, false},
		{"a commit", func(t *testing.T, _, work string) { commitIn(t, work, "lib/code.go") }, true},
		{"an unstaged edit", func(t *testing.T, _, work string) { write(t, filepath.Join(work, "first.txt"), "edited") }, true},
		{"a staged edit", func(t *testing.T, _, work string) {
			write(t, filepath.Join(work, "first.txt"), "edited")
			run(t, work, "add", "first.txt")
		}, true},
		{"an untracked file", func(t *testing.T, _, work string) { writeIn(t, work, "new.go") }, true},
		{"a docs folder that isn't the top one", func(t *testing.T, _, work string) { commitIn(t, work, "lib/docs/code.go") }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			origin, work := clone(t)
			run(t, work, "switch", "-c", "feature")
			c.change(t, origin, work)
			sub := filepath.Join(work, "elsewhere")
			if err := os.MkdirAll(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			got, err := openAt(t, sub).CodeChanged(context.Background())
			if err != nil || got != c.want {
				t.Errorf("CodeChanged = %t, %v, want %t", got, err, c.want)
			}
		})
	}
}

func TestCodeChangedWithoutADefaultBranch(t *testing.T) {
	if got, err := openAt(t, repo(t)).CodeChanged(context.Background()); err == nil {
		t.Errorf("CodeChanged = %t with no error, want one", got)
	}
}

func TestLastCommit(t *testing.T) {
	dir := repo(t)
	commitIn(t, dir, "skills/a*/SKILL.md")
	want := run(t, dir, "rev-parse", "HEAD")
	commitIn(t, dir, "skills/a1/SKILL.md")
	c := openAt(t, dir)

	if got, err := c.LastCommit(context.Background(), "skills/a*"); err != nil || got != want {
		t.Errorf("LastCommit = %q, %v, want %q", got, err, want)
	}
	writeIn(t, dir, "skills/a*/notes.md")
	if got, err := c.LastCommit(context.Background(), "skills/a*"); err != nil || got != "" {
		t.Errorf("with an untracked file: %q, %v, want none", got, err)
	}
	if got, err := (git.Checkout{Dir: outside(t)}).LastCommit(context.Background(), "skills"); err == nil {
		t.Errorf("outside a checkout: %q with no error, want git's", got)
	}
}

func TestBranchCreated(t *testing.T) {
	dir := repo(t)
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-29T13:00:00Z")
	run(t, dir, "switch", "-c", "a.b/c")
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-30T13:00:00Z")
	commit(t, dir, "later.txt")
	run(t, dir, "branch", "-m", "renamed")
	c := openAt(t, dir)

	want := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	if got, err := c.BranchCreated(context.Background(), "renamed"); err != nil || !got.Equal(want) {
		t.Errorf("BranchCreated = %v, %v, want %v", got, err, want)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git", "logs")); err != nil {
		t.Fatal(err)
	}
	if got, err := c.BranchCreated(context.Background(), "renamed"); err != nil || !got.IsZero() {
		t.Errorf("with no reflog: %v, %v, want none", got, err)
	}
	if got, err := c.BranchCreated(context.Background(), "missing"); err == nil {
		t.Errorf("a branch that isn't there: %v with no error, want git's", got)
	}
}

// writeIn writes a file under dir, with the folders it needs.
func writeIn(t *testing.T, dir, name string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, path, name)
}

func commitIn(t *testing.T, dir, name string) {
	t.Helper()
	writeIn(t, dir, name)
	run(t, dir, "add", name)
	run(t, dir, "commit", "-m", name)
}
