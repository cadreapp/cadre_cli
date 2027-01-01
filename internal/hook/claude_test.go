package hook_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/cadreapp/cadre_cli/internal/hook"
)

const conversation = "11111111-2222-4333-8444-555555555555"

// fixture is what Claude Code 2.1.358 gave a hook, with its paths and ids replaced.
func fixture(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestClaudeReadsALoad(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]hook.Load{
		"agent.json":    {Dir: "/home/ada/api", Name: "cadre:cadre", Conversation: conversation, Call: "toolu_agent"},
		"subagent.json": {Dir: "/home/ada/api", Name: "ash-framework", Conversation: conversation, Call: "toolu_subagent", Subagent: true, Agent: "general-purpose"},
		"typed.json":    {Dir: "/home/ada/api", Name: "cadre:cadre", Conversation: conversation, Typed: true},
	} {
		got, ok := hook.Claude(strings.NewReader(fixture(t, name)))
		if !ok || got != want {
			t.Errorf("%s: %+v, %t\nwant %+v", name, got, ok, want)
		}
	}
}

func TestClaudeReadsACommittedSkillTyped(t *testing.T) {
	t.Parallel()
	input := strings.Replace(fixture(t, "typed.json"), `"plugin"`, `"projectSettings"`, 1)
	if got, ok := hook.Claude(strings.NewReader(input)); !ok || !got.Typed {
		t.Errorf("%+v, %t, want a typed load", got, ok)
	}
}

func TestClaudeWhenTheInputCannotBeRead(t *testing.T) {
	t.Parallel()
	input := io.MultiReader(strings.NewReader(fixture(t, "agent.json")), iotest.ErrReader(errors.New("gone")))
	if got, ok := hook.Claude(input); ok {
		t.Errorf("%+v, want none", got)
	}
}

func TestClaudeRefusesWhatIsNoLoad(t *testing.T) {
	t.Parallel()
	agent, typed := fixture(t, "agent.json"), fixture(t, "typed.json")
	for name, input := range map[string]string{
		"another tool":              strings.Replace(agent, `"tool_name": "Skill"`, `"tool_name": "Bash"`, 1),
		"another event":             strings.Replace(agent, `"PostToolUse"`, `"PreToolUse"`, 1),
		"a load that failed":        strings.Replace(agent, `"success": true`, `"success": false`, 1),
		"no skill named":            strings.Replace(agent, `"skill": "cadre:cadre"`, `"skill": ""`, 1),
		"no folder":                 strings.Replace(agent, `"cwd": "/home/ada/api"`, `"cwd": ""`, 1),
		"a personal skill typed":    strings.Replace(typed, `"plugin"`, `"userSettings"`, 1),
		"a prompt of an MCP server": strings.Replace(typed, `"slash_command"`, `"mcp_prompt"`, 1),
		"no command named":          strings.Replace(typed, `"command_name": "cadre:cadre"`, `"command_name": ""`, 1),
		"cut-off JSON":              agent[:len(agent)/2],
		"nothing":                   "",
		"more than 1 MB":            strings.Replace(agent, `"start milestone`, `"`+strings.Repeat("x", 1<<20), 1),
	} {
		if input == agent || input == typed {
			t.Fatalf("%s: the input wasn't changed", name)
		}
		if got, ok := hook.Claude(strings.NewReader(input)); ok || got != (hook.Load{}) {
			t.Errorf("%s: %+v, %t, want none", name, got, ok)
		}
	}
}
