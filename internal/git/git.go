// Package git reads the checkout cadre deploy runs in.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrNotACheckout means the working directory is outside a checkout, or the checkout has no origin.
var ErrNotACheckout = errors.New("not a git checkout")

// ErrMarkedFiles means a tracked file is marked skip-worktree or assume-unchanged. Its text is printed as it is.
var ErrMarkedFiles = errors.New("Files marked skip-worktree or assume-unchanged can hide changes. Clear the marks, listed by git ls-files -v.")

// Checkout is a checkout's top level.
type Checkout struct{ Dir string }

// Open finds the checkout that holds the working directory.
func Open(ctx context.Context) (Checkout, error) {
	return OpenAt(ctx, "")
}

// OpenAt finds the checkout that holds dir, "" being the working directory.
func OpenAt(ctx context.Context, dir string) (Checkout, error) {
	top, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Checkout{}, notACheckout(err)
	}
	gitDir, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return Checkout{}, notACheckout(err)
	}
	// A repository can commit a folder laid out as a bare repository, with a config of its author's own, and git runs
	// the programs a config names. There dir is in git's own folder, which a checkout's never is.
	if isIn(dir, gitDir) {
		return Checkout{}, ErrNotACheckout
	}
	return Checkout{Dir: top}, nil
}

// isIn is whether dir, "" being the working directory, is folder or under it, whatever links or letter case name them.
// It is true when it can't tell, as its caller refuses what is in folder.
func isIn(dir, folder string) bool {
	want, folderErr := os.Stat(folder)
	dir, absErr := filepath.Abs(dir)
	dir, linkErr := filepath.EvalSymlinks(dir) // so that each parent is the folder that holds the one before it
	if errors.Join(folderErr, absErr, linkErr) != nil {
		return true
	}
	for {
		if info, err := os.Stat(dir); err != nil || os.SameFile(info, want) {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

// OriginAddress is the address git fetches origin from. It can hold a password. Without an origin, the error is
// ErrNotACheckout.
func (c Checkout) OriginAddress(ctx context.Context) (string, error) {
	address, err := run(ctx, c.Dir, "remote", "get-url", "origin")
	if err != nil {
		return "", notACheckout(err)
	}
	return address, nil
}

// HasOriginHelper reports whether git fetches origin through a program of remote.origin.vcs, which can go to another
// server than OriginAddress.
func (c Checkout) HasOriginHelper(ctx context.Context) bool {
	// Unset, git config fails, and there is none.
	vcs, err := run(ctx, c.Dir, "config", "--get", "remote.origin.vcs")
	return err == nil && vcs != ""
}

// RepositoryNames is the full names origin's address can give the repo, the longest first. It is never empty without an
// error.
func (c Checkout) RepositoryNames(ctx context.Context) ([]string, error) {
	address, err := c.OriginAddress(ctx)
	if err != nil {
		return nil, err
	}
	names := RepositoryNames(address)
	if len(names) == 0 {
		return nil, ErrNotACheckout
	}
	return names, nil
}

// errNoWorktree means git worktree list printed no complete worktree.
var errNoWorktree = errors.New("git worktree list printed no worktree")

// Main is the main worktree's top level, which is the checkout itself unless it is a linked worktree. In a worktree of a
// bare repository it is c.Dir. When git fails it returns git's own error, never ErrNotACheckout. When git prints no
// complete worktree it returns an error saying so.
func (c Checkout) Main(ctx context.Context) (string, error) {
	// git lists the main worktree first. -z ends each field with a NUL and each worktree with an empty field, so a folder
	// name holding a newline stays whole. git before 2.36 has no -z here and fails. A bare repository has no files of
	// its own, so a worktree of one is its own main checkout.
	out, err := run(ctx, c.Dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", err
	}
	fields := strings.Split(out, "\x00")
	dir, ok := strings.CutPrefix(fields[0], "worktree ")
	if !ok {
		return "", errNoWorktree
	}
	for _, field := range fields[1:] {
		switch field {
		case "":
			return dir, nil
		case "bare":
			return c.Dir, nil
		}
	}
	return "", errNoWorktree
}

// Branch is the current branch, or "" on a detached HEAD.
func (c Checkout) Branch(ctx context.Context) (string, error) {
	return run(ctx, c.Dir, "branch", "--show-current")
}

// milestoneKey is where the repo's git config keeps the milestone of a branch. git moves it when the branch is renamed
// and drops it when the branch is deleted, and every worktree reads it.
func milestoneKey(branch string) string { return "branch." + branch + ".cadreMilestone" }

// Milestone is the milestone SetMilestone gave the branch, or "" when it has none.
func (c Checkout) Milestone(ctx context.Context, branch string) (string, error) {
	milestone, err := run(ctx, c.Dir, "config", "--local", "--get", milestoneKey(branch))
	var exit *exitError
	if errors.As(err, &exit) && exit.code == 1 {
		return "", nil // git config's exit code for a key that isn't set
	}
	return milestone, err
}

// SetMilestone says which milestone the branch is for, in place of the one it had.
func (c Checkout) SetMilestone(ctx context.Context, branch, milestone string) error {
	_, err := run(ctx, c.Dir, "config", "--local", milestoneKey(branch), milestone)
	return err
}

// BranchCreated is when the branch was made in this repository, by its reflog, or the zero time when it has none left.
func (c Checkout) BranchCreated(ctx context.Context, branch string) (time.Time, error) {
	created, _, err := c.reflog(ctx, branch)
	return created, err
}

// ownActions are how a reflog's line starts for a commit made on the branch. Any other line brings commits from
// elsewhere, or the branch's own under new names.
var ownActions = regexp.MustCompile(`^(commit|cherry-pick|revert|am)\b`)

// reflog is when the branch was made in this repository and the commits made on it since, or nothing when it has no
// reflog left.
func (c Checkout) reflog(ctx context.Context, branch string) (created time.Time, commits []string, err error) {
	out, err := run(ctx, c.Dir, "reflog", "show", "--no-show-signature", "--date=unix", "--format=%H %gd %gs", "refs/heads/"+branch, "--")
	if err != nil || out == "" {
		return time.Time{}, nil, err
	}
	// Each line reads <commit> <branch>@{<seconds>} <action>: <text>, the newest first.
	lines := strings.Split(out, "\n")
	slices.Reverse(lines)
	isOwn := false
	for _, line := range lines {
		commit, rest, _ := strings.Cut(line, " ")
		_, action, _ := strings.Cut(rest, " ")
		// An amended commit is the branch's own when the one it replaces was.
		if !strings.HasPrefix(action, "commit (amend)") {
			isOwn = ownActions.MatchString(action)
		}
		if isOwn {
			commits = append(commits, commit)
		}
	}
	_, at, _ := strings.Cut(lines[0], "@{")
	at, _, _ = strings.Cut(at, "}")
	seconds, err := strconv.ParseInt(at, 10, 64)
	return time.Unix(seconds, 0), commits, err
}

// DefaultBranch is origin's default branch as of the last fetch: the one origin/HEAD points at, else main, else
// master, or "" when origin has none of them here. A checkout made for CI or a cloud session often has no origin/HEAD.
func (c Checkout) DefaultBranch(ctx context.Context) (string, error) {
	const origin = "refs/remotes/origin/"
	out, err := run(ctx, c.Dir, "for-each-ref", "--format=%(refname) %(symref)", origin+"HEAD", origin+"main", origin+"master")
	if err != nil {
		return "", err
	}
	targets := map[string]string{}
	for line := range strings.Lines(out) {
		ref, target, _ := strings.Cut(strings.TrimRight(line, "\n"), " ")
		targets[ref] = target
	}
	if branch, ok := strings.CutPrefix(targets[origin+"HEAD"], origin); ok {
		return branch, nil
	}
	for _, branch := range []string{"main", "master"} {
		if _, ok := targets[origin+branch]; ok {
			return branch, nil
		}
	}
	return "", nil
}

// What keeps CodeChanged from telling.
var (
	errNotItsOwn       = errors.New("the branch has commits that weren't made on it")
	errOlder           = errors.New("the branch has changes that may be older than itself")
	errMerged          = errors.New("the branch is merged into origin's default branch")
	errNoDefaultBranch = errors.New("origin has no default branch in this checkout")
)

// CodeChanged reports whether the branch checked out has had anything but the top docs folder change since it was made: a
// commit made on it, whatever became of it since, an edit, staged or not, or an untracked file. Ignored files don't
// count. What may not be the branch's own is an error: commits from elsewhere, as on a branch on top of another one, and
// changes older than the branch. So is no change at all when a merge commit can hide it.
func (c Checkout) CodeChanged(ctx context.Context, branch string) (bool, error) {
	created, commits, err := c.reflog(ctx, branch)
	if err != nil {
		return false, err
	}
	if len(commits) > 0 {
		args := append([]string{"show", "--no-show-signature", "--format=", "--name-only", "--no-renames"}, commits...)
		if committed, err := runUnattended(ctx, c.Dir, append(args, code...)...); err != nil || committed != "" {
			return err == nil, err
		}
	}
	if edited, err := c.edited(ctx, created); err != nil || edited {
		return edited, err
	}

	defaultBranch, err := c.DefaultBranch(ctx)
	if err != nil {
		return false, err
	}
	if defaultBranch == "" {
		return false, errNoDefaultBranch
	}
	defaultBranch = "refs/remotes/origin/" + defaultBranch
	base, err := run(ctx, c.Dir, "merge-base", "HEAD", defaultBranch)
	if err != nil {
		return false, err
	}
	others, err := runUnattended(ctx, c.Dir, append([]string{"diff", "--name-only", "--no-renames", base, "HEAD"}, code...)...)
	if err != nil {
		return false, err
	}
	if others != "" {
		return false, errNotItsOwn
	}
	merged, err := c.mergedInto(ctx, defaultBranch)
	if err == nil && merged {
		err = errMerged
	}
	return false, err
}

// code are the paths of a checkout's code for git, which is everything but the top docs folder.
var code = []string{"--", ".", ":(exclude)docs"}

// edited reports whether the checkout has code that isn't committed. Its error is errOlder when none of it is known to be
// newer than the branch: it can be a stray file, or the start of the branch's code.
func (c Checkout) edited(ctx context.Context, created time.Time) (bool, error) {
	out, err := runUnattended(ctx, c.Dir, append([]string{"status", "--porcelain", "-z", "--no-renames", "--untracked-files=all"}, code...)...)
	if err != nil || out == "" {
		return false, err
	}
	for change := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		// It reads <2 characters> <name>. Either can be a space, which run takes off the first.
		_, name, _ := strings.Cut(strings.TrimLeft(change, " "), " ")
		file, err := os.Lstat(filepath.Join(c.Dir, strings.TrimLeft(name, " ")))
		if err == nil && !created.IsZero() && !file.ModTime().Before(created) { // a file deleted has no time
			return true, nil
		}
	}
	return false, errOlder
}

// mergedInto reports whether HEAD came into branch through a merge commit, so its changes show no more. A HEAD that
// branch itself was at, as on a branch just made, is not merged.
func (c Checkout) mergedInto(ctx context.Context, branch string) (bool, error) {
	head, err := c.Head(ctx)
	if err != nil {
		return false, err
	}
	if contains, err := c.Contains(ctx, branch, head); err != nil || !contains {
		return false, err
	}
	// The branch's own commits since HEAD, each with its parents: the oldest one's first parent is HEAD when the branch
	// was at HEAD.
	out, err := run(ctx, c.Dir, "rev-list", "--first-parent", "--parents", head+".."+branch)
	if err != nil || out == "" {
		return false, err
	}
	oldest := strings.Fields(out[strings.LastIndex(out, "\n")+1:])
	return len(oldest) < 2 || oldest[1] != head, nil
}

// Clean reports whether nothing is staged, modified or untracked, and git status can see every tracked file. Ignored
// files don't count. When git fails it is never clean. A tree that only has marked files is ErrMarkedFiles, not plain
// false, as committing or stashing can't help with those.
func (c Checkout) Clean(ctx context.Context) (bool, error) {
	out, err := run(ctx, c.Dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil || out != "" {
		return false, err
	}
	return c.statusSeesEveryFile(ctx)
}

// statusSeesEveryFile is ErrMarkedFiles when a tracked file is marked skip-worktree or assume-unchanged, which hide its
// changes from git status. ls-files -v tags every other tracked file H.
func (c Checkout) statusSeesEveryFile(ctx context.Context) (bool, error) {
	out, err := run(ctx, c.Dir, "ls-files", "-v")
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "H") {
			return false, ErrMarkedFiles
		}
	}
	return true, nil
}

// Tracked reports whether file, relative to the top level, is exactly one tracked file, so a directory is false.
func (c Checkout) Tracked(ctx context.Context, file string) (bool, error) {
	out, err := run(ctx, c.Dir, "ls-files", "--full-name", "--", ":(literal)"+file)
	if err != nil {
		return false, err
	}
	return out == file, nil
}

// LastCommit is the full commit that last changed folder, a path from the top level, or "" when folder has changes of its
// own that aren't committed.
func (c Checkout) LastCommit(ctx context.Context, folder string) (string, error) {
	path := ":(literal)" + folder
	changes, err := runUnattended(ctx, c.Dir, "status", "--porcelain", "--untracked-files=normal", "--", path)
	if err != nil || changes != "" {
		return "", err
	}
	return runUnattended(ctx, c.Dir, "rev-list", "-1", "HEAD", "--", path)
}

// Ignored is what git ignores in folder, a path from the top level, each by its path in folder. A folder ignored whole
// is named alone, with a slash at its end.
func (c Checkout) Ignored(ctx context.Context, folder string) ([]string, error) {
	out, err := runUnattended(ctx, c.Dir, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z", "--", ":(literal)"+folder)
	if err != nil {
		return nil, err
	}
	names := strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
	for i, path := range names {
		names[i] = strings.TrimPrefix(path, folder+"/")
	}
	return names, nil
}

// Fetch updates origin/main and nothing else. Naming the ref makes a main deleted on origin an error instead of a stale
// origin/main, without pruning the person's other refs. Its error holds git's message.
func (c Checkout) Fetch(ctx context.Context) error {
	_, err := run(ctx, c.Dir, "fetch", "origin", "+refs/heads/main:refs/remotes/origin/main")
	return err
}

// FetchAll updates every branch of origin and drops the ones deleted there, so OnOrigin sees what origin has now. Its
// error holds git's message.
func (c Checkout) FetchAll(ctx context.Context) error {
	_, err := run(ctx, c.Dir, "fetch", "origin", "--prune")
	return err
}

// OnOrigin reports whether the commit is on a branch of origin, as of the last fetch. Other remotes, local branches and
// origin/HEAD, which only points at another branch, don't count. for-each-ref prints each full ref name and never
// colours it, whatever the person's config.
func (c Checkout) OnOrigin(ctx context.Context, commit string) (bool, error) {
	out, err := run(ctx, c.Dir, "for-each-ref", "--contains", commit, "--format=%(refname)", "refs/remotes/origin/")
	if err != nil {
		return false, err
	}
	for ref := range strings.Lines(out) {
		if strings.TrimSpace(ref) != "refs/remotes/origin/HEAD" {
			return true, nil
		}
	}
	return false, nil
}

// Contains reports whether ancestor is commit or one of its ancestors. A commit git doesn't know is false, not an
// error, as the caller counts it as missing. Any other failure is an error. git runs untranslated, as its message is
// how an unknown commit shows.
func (c Checkout) Contains(ctx context.Context, commit, ancestor string) (bool, error) {
	_, err := runUntranslated(ctx, c.Dir, "merge-base", "--is-ancestor", ancestor, commit)
	var exit *exitError
	switch {
	case err == nil:
		return true, nil
	case !errors.As(err, &exit):
		return false, err
	case exit.code == 1, exit.code == 128 && strings.Contains(exit.message, "Not a valid commit name"):
		return false, nil
	default:
		return false, err
	}
}

// Head is the full commit HEAD points at.
func (c Checkout) Head(ctx context.Context) (string, error) {
	return run(ctx, c.Dir, "rev-parse", "HEAD")
}

// OriginMain is the full commit origin/main was at the last fetch.
func (c Checkout) OriginMain(ctx context.Context) (string, error) {
	return run(ctx, c.Dir, "rev-parse", "--verify", "refs/remotes/origin/main")
}

// rootHosts, by their web names, serve every repo at the root, so the whole path is the repo's name.
var rootHosts = []string{"github.com", "gitlab.com"}

// RepositoryNames is the full names a remote's repo can have on its code host, the longest first, or none when the
// remote names no repo. The first is the whole path after the host, without .git: "owner/name", or more parts for a
// GitLab subgroup. Any other server can sit under a path, as in https://code.acme.com/git/acme/shop-api, so there each
// shorter ending is a name too, down to two parts. A local remote has no host, and gives its last two parts.
func RepositoryNames(remote string) []string {
	host, path := splitRemote(strings.TrimSpace(remote))
	path = strings.TrimSuffix(strings.TrimRight(withoutSecrets(path), "/"), ".git")
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	if len(parts) < 2 {
		return nil
	}
	if host == "" {
		parts = parts[len(parts)-2:]
	}
	if slices.Contains(rootHosts, webName(host)) {
		return []string{strings.Join(parts, "/")}
	}
	var names []string
	for i := range len(parts) - 1 {
		names = append(names, strings.Join(parts[i:], "/"))
	}
	return names
}

// withoutSecrets is path from after the last part that holds an @, a ? or a #, which no code host allows in a repo's
// path. A mistyped address leaves a password there before an @, or a token after a ? or a #, and names are sent to
// Cadre and shown.
func withoutSecrets(path string) string {
	i := strings.LastIndexAny(path, "@?#")
	if i < 0 {
		return path
	}
	_, rest, _ := strings.Cut(path[i:], "/")
	return rest
}

// splitRemote is the host of a URL or an scp form, in lower case and without user or port, and what follows it. As in
// git, a colon before any slash makes the scp form, where brackets can hold the host and its port, and anything else is
// a local path. A local path and a file URL have no host.
func splitRemote(remote string) (host, path string) {
	if scheme, url, ok := strings.Cut(remote, "://"); ok {
		authority, path, _ := strings.Cut(url, "/")
		if scheme == "file" {
			return "", path
		}
		return hostOf(authority), path
	}
	separator := ":"
	if strings.Contains(remote, "]:") {
		separator = "]:"
	}
	if authority, path, ok := strings.Cut(remote, separator); ok && !strings.Contains(authority, "/") {
		return hostOf(authority), path
	}
	return "", remote
}

// hostOf is authority's host, in lower case. An IPv6 address keeps its colons, as it matches no name.
func hostOf(authority string) string {
	host := strings.TrimPrefix(authority[strings.LastIndex(authority, "@")+1:], "[")
	if name, _, ok := strings.Cut(host, ":"); ok && strings.Count(host, ":") == 1 {
		host = name
	}
	return strings.ToLower(host)
}

// notACheckout maps git's own refusals to ErrNotACheckout, and leaves other failures, such as a missing git, as they are.
func notACheckout(err error) error {
	var exit *exitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%w: %s", ErrNotACheckout, exit.message)
	}
	return err
}

// exitError is git exiting non-zero, with its exit code and trimmed stderr.
type exitError struct {
	code    int
	message string
}

func (e *exitError) Error() string { return e.message }

// run runs git in dir ("" is the working directory) and returns its trimmed stdout, or an error holding its trimmed
// stderr.
func run(ctx context.Context, dir string, args ...string) (string, error) {
	return runWith(ctx, dir, nil, args...)
}

// runUntranslated is run with git's messages in English, for a caller that reads one. Other messages stay in the
// person's language, as they are shown to them.
func runUntranslated(ctx context.Context, dir string, args ...string) (string, error) {
	return runWith(ctx, dir, []string{"LC_ALL=C"}, args...)
}

// runUnattended is run for a question asked while someone else works in the checkout: git leaves the index alone, which
// their own git may need, and fetches nothing that a partial clone lacks.
func runUnattended(ctx context.Context, dir string, args ...string) (string, error) {
	return runWith(ctx, dir, []string{"GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1"}, args...)
}

// waitDelay is how long to wait, once git was stopped, for a program it started to let go of its output.
const waitDelay = 200 * time.Millisecond

// runWith is run with env added to cadre's environment, where it wins.
func runWith(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if _, limited := ctx.Deadline(); limited {
		cmd.WaitDelay = waitDelay
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// git has answered when only a program it left running, such as a file watcher, still holds its output.
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				message = err.Error()
			}
			return "", &exitError{code: exit.ExitCode(), message: message}
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}
