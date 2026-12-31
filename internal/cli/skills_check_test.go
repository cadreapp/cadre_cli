// Trial only: remove with increment 2.

package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// line is a line of a transcript of session-1 on the branch, in dir, with content as its message.
func line(kind, dir, clock string, content any, more map[string]any) string {
	value := map[string]any{
		"type": kind, "sessionId": "session-1", "cwd": dir, "gitBranch": "wish-reminders-3", "timestamp": "2026-12-29T" + clock + ":00Z",
		"message": map[string]any{"content": content},
	}
	for key, v := range more {
		value[key] = v
	}
	text, _ := json.Marshal(value) // maps and texts always encode
	return string(text) + "\n"
}

func called(id, skill string) any {
	return []any{map[string]any{"type": "text", "text": "I'll load it"}, map[string]any{"type": "tool_use", "id": id, "name": "Skill", "input": map[string]any{"skill": skill}}}
}

func answered(id string, failed bool) any {
	result := map[string]any{"type": "tool_result", "tool_use_id": id, "content": "Launching skill"}
	if failed {
		result["is_error"] = true
	}
	return []any{result}
}

// transcript writes a transcript of the project in dir, at path under its folder, as Claude Code names it.
func (r *skillsRig) transcript(dir, path string, lines ...string) string {
	r.t.Helper()
	project := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return c
		}
		return '-'
	}, dir)
	file := filepath.Join(r.claude, "projects", project, path)
	r.write(file, strings.Join(lines, ""))
	return file
}

const nothingRecorded = "No skill recorded on wish-reminders/3 in api yet.\n\n"

func TestSkillsSeenCheck(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	at(t, "00:00") // an hour after UTC
	r.record(load(r.clone, "greet:hello", map[string]any{"tool_use_id": "toolu_recorded"}))
	r.record(load(r.clone, "", map[string]any{"hook_event_name": "UserPromptExpansion", "expansion_type": "slash_command", "command_name": "greet:hello", "command_source": "plugin"}))
	r.seen("14:12", outbox.Skill{Name: "greet:wave"}, func(e *outbox.Entry) { e.Conversation, e.Call = "session-1", "toolu_wave" })
	// The branch was tracked for another milestone then.
	r.seen("14:09", outbox.Skill{Name: "greet:hello"}, func(e *outbox.Entry) { e.Milestone, e.Call = 4, "toolu_milestone_4" })
	typed := func(skill string) string {
		return "<command-message>" + skill + "</command-message>\n<command-name>/" + skill + "</command-name>"
	}
	other := map[string]any{"sessionId": "session-2"}
	otherTool := []any{map[string]any{"type": "tool_use", "id": "toolu_tool", "name": "Other", "input": map[string]any{"skill": "greet:tool"}}}
	r.transcript(r.clone, "session-1.jsonl",
		line("user", r.clone, "13:00", typed("greet:hello"), nil),
		line("user", r.clone, "13:01", typed("clear"), nil),
		line("assistant", r.clone, "13:02", called("toolu_recorded", "greet:hello"), nil),
		line("user", r.clone, "13:02", answered("toolu_recorded", false), nil),
		line("assistant", r.clone, "13:03", called("toolu_missed", "greet:missed"), nil),
		line("api-request-blob", r.clone, "13:03", called("toolu_missed", "greet:missed"), map[string]any{"gitBranch": nil, "cwd": nil}),
		line("user", r.clone, "13:03", answered("toolu_missed", false), nil),
		line("assistant", r.clone, "13:04", called("toolu_failed", "greet:failed"), nil),
		line("user", r.clone, "13:04", answered("toolu_failed", true), nil),
		line("assistant", r.clone, "13:05", called("toolu_personal", "my-notes"), nil),
		line("user", r.clone, "13:05", answered("toolu_personal", false), nil),
		line("assistant", r.clone, "13:06", called("toolu_branch", "greet:branch"), map[string]any{"gitBranch": "wish-reminders-31"}),
		line("user", r.clone, "13:06", answered("toolu_branch", false), nil),
		line("assistant", r.clone+"-2", "13:07", called("toolu_folder", "greet:folder"), nil),
		line("user", r.clone, "13:07", answered("toolu_folder", false), nil),
		line("assistant", r.clone, "13:09", called("toolu_milestone_4", "greet:hello"), nil),
		line("user", r.clone, "13:09", answered("toolu_milestone_4", false), nil),
		line("assistant", r.clone, "13:10", called("toolu_again", "greet:hello"), nil),
		line("user", r.clone, "13:10", answered("toolu_again", false), nil),
		line("assistant", r.clone, "13:16", called("toolu_twice", "greet:hello"), nil),
		line("user", r.clone, "13:16", answered("toolu_twice", false), nil),
		line("assistant", r.clone, "13:11", otherTool, nil),
		line("user", r.clone, "13:11", answered("toolu_tool", false), nil),
		line("assistant", r.clone, "13:12", called("toolu_wave", "greet:wave"), nil),
		line("user", r.clone, "13:12", answered("toolu_wave", false), nil),
		line("user", r.clone, "13:13", typed("greet:wave"), nil),
		line("user", r.clone, "13:14", typed("greet:bow"), nil),
		"{\"gitBranch\":\"wish-reminders-3\", cut off\n",
		line("assistant", r.clone, "13:08", called("toolu_running", "greet:running"), nil),
	)
	r.transcript(r.clone, "session-2.jsonl",
		line("user", r.clone, "12:30", typed("greet:hello"), other),
		// A fork copies what came before it.
		line("assistant", r.clone, "13:03", called("toolu_missed", "greet:missed"), other),
		line("user", r.clone, "13:03", answered("toolu_missed", false), other),
		line("user", r.clone, "12:30", typed("greet:hello"), other),
		line("user", r.clone, "13:15", typed("greet:bow"), other),
	)
	r.transcript(filepath.Join(r.clone, "lib"), filepath.Join("session-3", "subagents", "agent-1.jsonl"),
		line("assistant", filepath.Join(r.clone, "lib"), "12:00", called("toolu_subagent", "greet:sub"), nil),
		strings.TrimSuffix(line("user", r.clone, "12:00", answered("toolu_subagent", false), nil), "\n"))
	r.transcript(r.clone, "notes.txt",
		line("assistant", r.clone, "11:00", called("toolu_text", "greet:text"), nil), line("user", r.clone, "11:00", answered("toolu_text", false), nil))
	r.transcript("/somewhere/else", "session-4.jsonl",
		line("assistant", r.clone, "11:00", called("toolu_elsewhere", "greet:elsewhere"), nil), line("user", r.clone, "11:00", answered("toolu_elsewhere", false), nil))
	old := r.transcript(r.clone, "session-5.jsonl",
		line("assistant", r.clone, "11:00", called("toolu_old", "greet:old"), nil), line("user", r.clone, "11:00", answered("toolu_old", false), nil))
	if err := os.Chtimes(old, time.Time{}, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	if code := r.run("skills", "seen", "--check"); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, r.errb)
	}
	_, got, _ := strings.Cut(r.out.String(), "\n\nThe hooks missed")
	got = "\nThe hooks missed" + got
	const want = "\nThe hooks missed:\n  Dec 29 13:00  greet:sub\n  Dec 29 13:30  greet:hello\n  Dec 29 14:03  greet:missed\n" +
		"  Dec 29 14:10  greet:hello\n  Dec 29 14:13  greet:wave\n  Dec 29 14:14  greet:bow\n  Dec 29 14:15  greet:bow\n  Dec 29 14:16  greet:hello\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestSkillsSeenCheckFromAWorktree(t *testing.T) {
	r := newSkillsRig(t)
	linked := filepath.Join(filepath.Dir(r.clone), "linked.old")
	mustGit(t, r.clone, "worktree", "add", "-b", "other", linked)
	mustGit(t, r.clone, "config", "branch.other.cadreMilestone", "colette/wish-reminders/3")
	at(t, "00:00")
	branch := map[string]any{"gitBranch": "other"}
	r.transcript(linked, "session-1.jsonl",
		line("assistant", linked, "12:00", called("toolu_1", "greet:linked"), branch), line("user", linked, "12:00", answered("toolu_1", false), branch))
	r.transcript(r.clone, "session-2.jsonl",
		line("assistant", r.clone, "12:01", called("toolu_2", "greet:main"), branch), line("user", r.clone, "12:01", answered("toolu_2", false), branch))
	t.Chdir(linked)

	r.assertOutput(t, r.run("skills", "seen", "--check"), 0,
		nothingRecorded+"The hooks missed:\n  Dec 29 13:00  greet:linked\n  Dec 29 13:01  greet:main\n", "")
}

func TestSkillsSeenCheckMissedNothing(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	r.assertOutput(t, r.run("skills", "seen", "--check"), 0, nothingRecorded+"The hooks missed nothing.\n", "")

	r.transcript(r.clone, "session-1.jsonl", line("user", r.clone, "13:00", "hello", nil))
	r.write(filepath.Join(r.outbox(), "1-a.json"), "{")
	r.assertOutput(t, r.run("skills", "seen", "--check"), 0, nothingRecorded+"The hooks missed nothing.\n\n1 file couldn't be read.\n", "")
}

func TestSkillsSeenCheckWhenItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	file := r.transcript(r.clone, filepath.Join("session-1", "subagents", "agent-1.jsonl"), "{}\n")
	for _, path := range []string{file, filepath.Dir(file), filepath.Join(r.claude, "projects")} {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		if code := r.run("skills", "seen", "--check"); code != 1 || r.errb.Len() == 0 {
			t.Errorf("%s: code = %d, stderr %q, want a refusal", path, code, r.errb)
		}
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSkillsSeenCheckWhenGitFails(t *testing.T) {
	for _, call := range []string{"worktree list", "reflog show"} {
		t.Run(call, func(t *testing.T) {
			r := newSkillsRig(t)
			r.track("colette/wish-reminders/3")
			failingGit(t, call)
			if code := r.run("skills", "seen", "--check"); code != 1 || r.errb.String() != "git can't tell\n" {
				t.Errorf("code = %d, stderr %q, want git's error", code, r.errb)
			}
		})
	}
}

func TestSkillsSeenCheckOfABranchWithNoReflog(t *testing.T) {
	r := newSkillsRig(t)
	r.track("colette/wish-reminders/3")
	at(t, "00:00")
	if err := os.RemoveAll(filepath.Join(r.clone, ".git", "logs")); err != nil {
		t.Fatal(err)
	}
	file := r.transcript(r.clone, "session-1.jsonl",
		line("assistant", r.clone, "12:00", called("toolu_1", "greet:hello"), nil), line("user", r.clone, "12:00", answered("toolu_1", false), nil))
	if err := os.Chtimes(file, time.Time{}, time.Now().AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	r.assertOutput(t, r.run("skills", "seen", "--check"), 0, nothingRecorded+"The hooks missed:\n  Dec 29 13:00  greet:hello\n", "")
}
