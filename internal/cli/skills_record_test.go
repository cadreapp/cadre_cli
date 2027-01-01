package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/cli"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

func TestSkillsRecordWritesTheLoad(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	sub := filepath.Join(r.clone, "lib")
	r.write(filepath.Join(sub, "code.go"), "code")
	t.Chdir(t.TempDir()) // the branch is the one where the agent is, not where the command runs
	before := time.Now()

	r.record(load(sub, "greet:hello", map[string]any{"agent_id": "a1"}))

	got := r.entries()
	if len(got) != 1 {
		t.Fatalf("%d entries, want 1", len(got))
	}
	if at := got[0].At; at.Before(before) || at.After(time.Now()) {
		t.Errorf("at = %v, want now", at)
	}
	if len(got[0].Skill.Fingerprint) != 64 {
		t.Errorf("fingerprint = %q", got[0].Skill.Fingerprint)
	}
	late := true
	want := outbox.Entry{
		Format: 1, Kind: outbox.Seen, At: got[0].At, Organization: "colette", Project: "wish-reminders", Milestone: 3,
		Repo: "api", Branch: "wish-reminders-3", Agent: "claude", Subagent: true, CodeBefore: &late,
		Conversation: "session-1", Call: "toolu_1",
		Skill: outbox.Skill{Name: "greet:hello", Marketplace: "acme", Version: "1.0.0", Commit: "sha-1.0.0", Fingerprint: got[0].Skill.Fingerprint},
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("entry = %+v\nwant    %+v", got[0], want)
	}
	if n := r.calls.Load(); n != 0 {
		t.Errorf("Cadre was called %d times", n)
	}
}

func TestSkillsRecordBeforeTheCode(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	typed := map[string]any{"hook_event_name": "UserPromptExpansion", "expansion_type": "slash_command", "command_name": "greet:hello", "command_source": "plugin"}

	r.record(load(r.clone, "", typed))
	mustGit(t, r.clone, "update-ref", "-d", "refs/remotes/origin/main")
	r.record(load(r.clone, "greet:hello", nil))

	got := r.entries()
	if len(got) != 2 {
		t.Fatalf("%d entries, want 2", len(got))
	}
	if before := got[0].CodeBefore; before == nil || *before || !got[0].Typed || got[0].Subagent {
		t.Errorf("typed before the code: %+v", got[0])
	}
	if got[1].CodeBefore != nil || got[1].Typed {
		t.Errorf("with no default branch: %+v, want no answer", got[1])
	}
}

func TestSkillsRecordUsesTheVersionTheSessionLoaded(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.write(filepath.Join(r.claude, "plugins", "cache", "acme", "greet", "1.0.0", ".in_use", "4242"), "{}")
	r.plugin("greet", "2.0.0")
	getenv := r.deps.Getenv
	r.deps.Getenv = func(key string) string {
		if key == "CLAUDE_PID" {
			return "4242"
		}
		return getenv(key)
	}

	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 1 || got[0].Skill.Version != "1.0.0" {
		t.Errorf("entries = %+v, want version 1.0.0", got)
	}
}

func TestSkillsRecordUsesTheSessionsProject(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	project := t.TempDir()
	path := filepath.Join(r.claude, "plugins", "installed_plugins.json")
	installed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r.write(path, strings.Replace(string(installed), `{"installPath"`, fmt.Sprintf(`{"projectPath":%q,"installPath"`, project), 1))
	getenv := r.deps.Getenv
	r.deps.Getenv = func(key string) string {
		if key == "CLAUDE_PROJECT_DIR" {
			return project
		}
		return getenv(key)
	}

	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 1 || got[0].Skill.Version != "1.0.0" {
		t.Errorf("entries = %+v, want the version the project has", got)
	}
}

func TestSkillsRecordFindsClaudeInTheHomeFolder(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	home := t.TempDir()
	if err := os.Symlink(r.claude, filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	getenv := r.deps.Getenv
	r.deps.Getenv = func(key string) string {
		return map[string]string{"HOME": home, "XDG_CONFIG_HOME": getenv("XDG_CONFIG_HOME")}[key]
	}

	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 1 || got[0].Skill.Version != "1.0.0" {
		t.Errorf("entries = %+v, want version 1.0.0", got)
	}
}

func TestSkillsRecordAfterAReviewStarted(t *testing.T) {
	const review = "engineering-review:review-companion"
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	other := map[string]any{"session_id": "session-2"}

	r.record(load(r.clone, "greet:hello", nil))
	r.record(load(r.clone, review, nil))
	r.record(load(r.clone, "greet:hello", map[string]any{"agent_id": "a1"}))
	r.record(load(r.clone, "greet:hello", other))

	var got []string
	for _, e := range r.entries() {
		got = append(got, fmt.Sprintf("%s %s %t", e.Conversation, e.Skill.Name, e.AfterReview))
	}
	want := []string{"session-1 greet:hello false", "session-1 " + review + " false", "session-1 greet:hello true", "session-2 greet:hello false"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// The review-companion plugin's agents have their skill from the start, so no load of it says that a review started.
func TestSkillsRecordInTheReviewAgent(t *testing.T) {
	for agent, want := range map[string]bool{
		"engineering-review:review-companion": true,
		"engineering-review:security-layer":   true,
		"engineering-review:checks-runner":    true,
		"review-companion":                    true, // as a session started with --agent can name it
		"feature-dev:code-reviewer":           false,
	} {
		t.Run(agent, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")

			r.record(load(r.clone, "greet:hello", map[string]any{"agent_id": "a1", "agent_type": agent}))
			r.record(load(r.clone, "greet:hello", nil))
			r.record(load(r.clone, "greet:hello", map[string]any{"session_id": "session-2"}))

			var got []bool
			for _, e := range r.entries() {
				got = append(got, e.AfterReview)
			}
			if want := []bool{want, want, false}; !reflect.DeepEqual(got, want) {
				t.Errorf("after a review started = %v, want %v: the agent's load, the next one and another conversation's", got, want)
			}
		})
	}
}

// Once the branch is merged, git shows its code no more.
func TestSkillsRecordRemembersThatCodeCameFirst(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.write(filepath.Join(r.clone, "code.go"), "code")
	mustGit(t, r.clone, "add", "code.go")
	mustGit(t, r.clone, "commit", "-m", "code")
	r.record(load(r.clone, "greet:hello", nil))
	mustGit(t, r.clone, "update-ref", "refs/remotes/origin/main", "HEAD") // as a merge without a merge commit does
	r.record(load(r.clone, "greet:hello", nil))
	r.record(load(r.clone, "greet:hello", nil)) // which has only what the two before remembered
	mustGit(t, r.clone, "switch", "-c", "other")
	mustGit(t, r.clone, "config", "branch.other.cadreMilestone", "colette/wish-reminders/3")
	r.record(load(r.clone, "greet:hello", nil))
	r.track("colette/wish-reminders/4")
	mustGit(t, r.clone, "switch", "wish-reminders-3")
	r.record(load(r.clone, "greet:hello", nil))

	var got []bool
	for _, e := range r.entries() {
		got = append(got, e.CodeBefore != nil && *e.CodeBefore)
	}
	if want := []bool{true, true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("late = %v, want %v: the branch's own code, for that milestone", got, want)
	}
}

// A file that is there and then gone may never have been the branch's code.
func TestSkillsRecordForgetsAFileThatIsGone(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	stray := filepath.Join(r.clone, "notes.txt")
	r.write(stray, "notes")
	r.record(load(r.clone, "greet:hello", nil))
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}
	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 2 || !*got[0].CodeBefore || *got[1].CodeBefore {
		t.Errorf("entries = %+v, want late, then in time", got)
	}
}

// A branch made again has the name of the one before it, and none of its code.
func TestSkillsRecordForgetsADeletedBranchsCode(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	late := true
	if err := outbox.Write(r.outbox(), outbox.Entry{
		Kind: outbox.Seen, At: time.Now().Add(-time.Hour), Organization: "colette", Project: "wish-reminders", Milestone: 3,
		Repo: "api", Branch: "wish-reminders-3", CodeBefore: &late, CodeCommitted: true,
	}); err != nil {
		t.Fatal(err)
	}

	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 2 || got[1].CodeBefore == nil || *got[1].CodeBefore {
		t.Errorf("entries = %+v, want the second in time: the branch is newer than the first", got)
	}
}

func TestSkillsRecordWhenGitCannotTellTheTiming(t *testing.T) {
	for _, call := range []string{"reflog show", "for-each-ref"} {
		t.Run(call, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			failingGit(t, call)
			r.record(load(r.clone, "greet:hello", nil))
			if got := r.entries(); len(got) != 1 || got[0].CodeBefore != nil {
				t.Errorf("entries = %+v, want one with no answer on the code", got)
			}
		})
	}
}

// The hook runs at every load, so what it does can't grow with what is recorded elsewhere.
func TestSkillsRecordOpensOnlyItsOwnEntries(t *testing.T) {
	late := true
	for _, c := range []struct {
		name  string
		entry outbox.Entry
		known bool // whether the load's timing is
	}{
		{"another conversation on another branch", outbox.Entry{Conversation: "session-2", Branch: "other"}, true},
		{"the same conversation", outbox.Entry{Conversation: "session-1", Branch: "other"}, false},
		{"the same branch", outbox.Entry{Conversation: "session-2", Branch: "wish-reminders-3"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			e := c.entry
			e.Kind, e.At, e.CodeBefore = outbox.Seen, time.Now(), &late
			e.Organization, e.Project, e.Milestone, e.Repo = "colette", "wish-reminders", 3, "api"
			if err := outbox.Write(r.outbox(), e); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(r.outbox())
			if err != nil || len(files) != 1 {
				t.Fatalf("%d files, %v", len(files), err)
			}
			damaged := filepath.Join(r.outbox(), files[0].Name())
			r.write(damaged, "damaged")

			r.record(load(r.clone, "greet:hello", nil))

			if err := os.Remove(damaged); err != nil {
				t.Fatal(err)
			}
			if got := r.entries(); len(got) != 1 || (got[0].CodeBefore != nil) != c.known {
				t.Errorf("entries = %+v, want one whose timing is known: %t", got, c.known)
			}
		})
	}
}

// What was recorded before says whether the code came first or a review started, so without it the timing isn't known.
func TestSkillsRecordWhenItCannotReadWhatCameBefore(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	if err := os.MkdirAll(r.outbox(), 0o300); err != nil {
		t.Fatal(err)
	}
	r.record(load(r.clone, "greet:hello", nil))
	if err := os.Chmod(r.outbox(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := r.entries(); len(got) != 1 || got[0].CodeBefore != nil {
		t.Errorf("entries = %+v, want one with no answer on the code", got)
	}
}

func TestSkillsRecordForgetsAfterNinetyDays(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	for _, days := range []int{91, 89} {
		if err := outbox.Write(r.outbox(), outbox.Entry{Kind: outbox.Seen, At: time.Now().AddDate(0, 0, -days), Milestone: days}); err != nil {
			t.Fatal(err)
		}
	}

	r.record(load(r.clone, "greet:hello", nil))

	if got := r.entries(); len(got) != 2 || got[0].Milestone != 89 {
		t.Errorf("entries = %+v, want the one 89 days old and the new one", got)
	}
}

func TestSkillsRecordWritesNothing(t *testing.T) {
	for _, c := range []struct {
		name  string
		setUp func(r *skillsRig)
		input func(r *skillsRig) string // the load of greet:hello when nil
		args  []string                  // --agent claude when nil
	}{
		{name: "an untracked branch", setUp: func(r *skillsRig) { mustGit(r.t, r.clone, "switch", "-c", "other") }},
		{name: "no branch", setUp: func(r *skillsRig) { mustGit(r.t, r.clone, "switch", "--detach") }},
		{name: "no origin", setUp: func(r *skillsRig) { mustGit(r.t, r.clone, "remote", "remove", "origin") }},
		{name: "a milestone with no organization", setUp: func(r *skillsRig) { r.track("wish-reminders/3") }},
		{name: "an organization with no shape", setUp: func(r *skillsRig) { r.track("Colette!/wish-reminders/3") }},
		{name: "a milestone with no number", setUp: func(r *skillsRig) { r.track("colette/wish-reminders") }},
		{name: "outside a checkout", input: func(r *skillsRig) string { return load(r.t.TempDir(), "greet:hello", nil) }},
		{name: "a folder that is gone", input: func(r *skillsRig) string { return load(filepath.Join(r.clone, "gone"), "greet:hello", nil) }},
		{name: "no folder", input: func(r *skillsRig) string { return load("", "greet:hello", nil) }},
		{name: "a personal command", setUp: func(r *skillsRig) {
			r.write(filepath.Join(r.claude, "commands", "greet", "hello.md"), "mine")
		}},
		{name: "a personal skill", input: func(r *skillsRig) string { return load(r.clone, "my-notes", nil) }},
		{name: "a skill of no installed plugin", input: func(r *skillsRig) string { return load(r.clone, "uploads:notes", nil) }},
		{name: "another repository, while git runs a hook of this one", input: func(r *skillsRig) string {
			other := r.t.TempDir()
			mustGit(r.t, other, "init", "-b", "main")
			mustGit(r.t, other, "remote", "add", "origin", "https://github.com/colette-club/other.git")
			for name, value := range map[string]string{
				"GIT_DIR": filepath.Join(r.clone, ".git"), "GIT_COMMON_DIR": filepath.Join(r.clone, ".git"),
				"GIT_WORK_TREE": r.clone, "GIT_INDEX_FILE": filepath.Join(r.clone, ".git", "index"),
			} {
				r.t.Setenv(name, value)
			}
			return load(other, "greet:hello", nil)
		}},
		{name: "bad JSON", input: func(*skillsRig) string { return "{" }},
		{name: "another agent", args: []string{"--agent", "codex"}},
		{name: "no agent", args: []string{}},
		{name: "an agent with no name", args: []string{"--agent"}},
		{name: "something more", args: []string{"--agent", "claude", "more"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			if c.setUp != nil {
				c.setUp(r)
			}
			input := load(r.clone, "greet:hello", nil)
			if c.input != nil {
				input = c.input(r)
			}
			args := []string{"--agent", "claude"}
			if c.args != nil {
				args = c.args
			}
			r.deps.Stdin = strings.NewReader(input)

			r.assertOutput(t, r.run(append([]string{"skills", "record"}, args...)...), 0, "", "")

			if got := r.entries(); len(got) != 0 {
				t.Errorf("entries = %+v, want none", got)
			}
		})
	}
}

func TestSkillsRecordWhereItCannotWrite(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.write(r.outbox(), "a file where the folder goes")
	r.record(load(r.clone, "greet:hello", nil))

	getenv := r.deps.Getenv
	r.deps.Getenv = func(key string) string {
		if key == "CLAUDE_CONFIG_DIR" {
			return getenv(key)
		}
		return ""
	}
	r.record(load(r.clone, "greet:hello", nil)) // no home folder
}

// A git that takes too long, or a program it started, leaves what it would have said out, and the load is kept.
func TestSkillsRecordWhenGitIsSlow(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	cli.SetRecordTimeout(t, 2*time.Second)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeStub(t, dir, "git", `case "$*" in *merge-base*) sleep 20;; esac
exec `+realGit+` "$@"`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	started := time.Now()

	r.record(load(r.clone, "greet:hello", nil))

	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	if got := r.entries(); len(got) != 1 || got[0].CodeBefore != nil || got[0].Skill.Name != "greet:hello" {
		t.Errorf("entries = %+v, want one with no answer on the code", got)
	}
}
