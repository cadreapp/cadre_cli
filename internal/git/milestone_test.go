package git_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// A repository can hold a folder laid out as a bare one, whose config is its author's: git runs the programs it names.
func TestOpenAtRefusesARepositoryInAFolderOfAnother(t *testing.T) {
	dir := repo(t)
	inner := filepath.Join(dir, "fixtures", "demo")
	run(t, dir, "init", "--bare", "-b", "main", inner)
	ran := filepath.Join(t.TempDir(), "ran")
	run(t, inner, "config", "core.bare", "false")
	run(t, inner, "config", "core.fsmonitor", "touch "+ran+"; false")
	run(t, inner, "config", "filter.x.clean", "touch "+ran+"; cat")

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(inner, link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ folder, worktree string }{
		{inner, "."}, {filepath.Join(inner, "objects"), "."}, {link, "."}, {inner, "../.."},
	} {
		run(t, inner, "config", "core.worktree", c.worktree)
		folder := c.folder
		c, err := git.OpenAt(context.Background(), folder)
		if !errors.Is(err, git.ErrNotACheckout) {
			t.Errorf("OpenAt(%s) = %+v, %v, want ErrNotACheckout", folder, c, err)
			_, _ = c.Clean(context.Background())
			if _, err := os.Stat(ran); err == nil {
				t.Error("and git ran the folder's own program")
			}
		}
	}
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

// Once merged with a merge commit, a branch with code and one that never had any look the same.
func TestCodeChangedOnceTheBranchIsMerged(t *testing.T) {
	origin, work := clone(t)
	run(t, work, "switch", "-c", "feature")
	commitIn(t, work, "lib/code.go")
	run(t, work, "switch", "main")
	run(t, work, "merge", "--no-ff", "-m", "merge", "feature")
	run(t, work, "push", origin, "main")
	run(t, work, "fetch", "origin")
	run(t, work, "switch", "feature")
	if got, err := openAt(t, work).CodeChanged(context.Background()); err == nil {
		t.Errorf("CodeChanged = %t with no error, want one", got)
	}
	write(t, filepath.Join(work, "new.go"), "code")
	if got, err := openAt(t, work).CodeChanged(context.Background()); err != nil || !got {
		t.Errorf("with new code: %t, %v, want true", got, err)
	}
	if err := os.Remove(filepath.Join(work, "new.go")); err != nil {
		t.Fatal(err)
	}

	run(t, work, "switch", "-c", "fresh", "origin/main")
	if got, err := openAt(t, work).CodeChanged(context.Background()); err != nil || got {
		t.Errorf("on a new branch: %t, %v, want false", got, err)
	}
}

// The hook asks while the agent works: git must neither wait for the index nor take it.
func TestWhatTheHookAsksLeavesTheIndexAlone(t *testing.T) {
	_, work := clone(t)
	run(t, work, "switch", "-c", "feature")
	commitIn(t, work, "docs/skill/SKILL.md")
	old := time.Now().Add(-time.Hour)
	for _, name := range []string{"first.txt", "docs/skill/SKILL.md"} {
		if err := os.Chtimes(filepath.Join(work, name), old, old); err != nil { // another date, the same text
			t.Fatal(err)
		}
	}
	index := filepath.Join(work, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	c := openAt(t, work)

	if got, err := c.CodeChanged(context.Background()); err != nil || got {
		t.Errorf("CodeChanged = %t, %v, want false", got, err)
	}
	if got, err := c.LastCommit(context.Background(), "docs/skill"); err != nil || got != run(t, work, "rev-parse", "HEAD") {
		t.Errorf("LastCommit = %q, %v, want HEAD", got, err)
	}

	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("git wrote the index")
	}
}

// A partial clone fetches what it lacks when git asks for it, which the hook must never do.
func TestCodeChangedFetchesNothing(t *testing.T) {
	origin, seed := clone(t)
	text := strings.Repeat("one line of many\n", 40)
	write(t, filepath.Join(seed, "code.txt"), text)
	run(t, seed, "add", "code.txt")
	run(t, seed, "commit", "-m", "code")
	run(t, seed, "push", "origin", "main")
	run(t, origin, "config", "uploadpack.allowFilter", "true")
	work := filepath.Join(t.TempDir(), "partial")
	run(t, origin, "clone", "--filter=blob:none", "--no-checkout", "file://"+origin, work)
	// code.txt's text was never fetched, and git needs it to tell whether moved.txt is the same file renamed.
	run(t, work, "update-ref", "refs/heads/feature", "HEAD")
	run(t, work, "symbolic-ref", "HEAD", "refs/heads/feature")
	write(t, filepath.Join(work, "moved.txt"), text+"and one more\n")
	run(t, work, "add", "moved.txt")
	run(t, work, "commit", "-q", "-m", "moved") // its summary would look for renames, and fetch the text
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)

	if got, err := openAt(t, work).CodeChanged(context.Background()); err != nil || !got {
		t.Errorf("CodeChanged = %t, %v, want true", got, err)
	}
	calls, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(calls), "fetch") {
		t.Errorf("git fetched:\n%s", calls)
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

// With log.showSignature on, git log writes who signed each commit among its answers.
func TestSignaturesStayOutOfTheAnswers(t *testing.T) {
	dir := repo(t)
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "signer@example.com", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	signers := filepath.Join(filepath.Dir(key), "signers")
	write(t, signers, "signer@example.com "+string(public))
	for name, value := range map[string]string{
		"gpg.format": "ssh", "user.signingkey": key + ".pub", "commit.gpgsign": "true", "log.showSignature": "true",
		"gpg.ssh.allowedSignersFile": signers,
	} {
		run(t, dir, "config", name, value)
	}
	t.Setenv("GIT_COMMITTER_DATE", "2026-12-29T13:00:00Z")
	commitIn(t, dir, "skills/a/SKILL.md")
	run(t, dir, "switch", "-c", "feature")
	c := openAt(t, dir)

	if got, err := c.LastCommit(context.Background(), "skills/a"); err != nil || got != run(t, dir, "rev-parse", "HEAD") {
		t.Errorf("LastCommit = %q, %v, want the commit alone", got, err)
	}
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	if got, err := c.BranchCreated(context.Background(), "feature"); err != nil || !got.Equal(time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)) {
		t.Errorf("BranchCreated = %v, %v", got, err)
	}
	calls, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(calls), "ssh-keygen") {
		t.Errorf("git checked signatures, which takes time for each line of the reflog:\n%s", calls)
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
