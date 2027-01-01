// Package hook reads what an agent says when it loads a skill, and finds which version of the skill that was.
package hook

import (
	"encoding/json"
	"io"
)

// Load is an agent loading a skill.
type Load struct {
	Dir          string // the folder the agent was in
	Name         string // plugin:skill, or skill for one that no plugin brings
	Conversation string
	Call         string // the tool call's id, empty when a person typed the skill's name
	Subagent     bool
	Agent        string // the kind of agent, such as general-purpose, empty when the session has no agent of its own
	Typed        bool
}

// maxInput is how much of a hook's input is read. A longer one is cut off, and no load.
const maxInput = 1 << 20

// claudeInput is what Claude Code writes to a hook's stdin, for PostToolUse and UserPromptExpansion.
type claudeInput struct {
	Event        string `json:"hook_event_name"`
	Conversation string `json:"session_id"` // a subagent has its parent's
	Dir          string `json:"cwd"`
	AgentID      string `json:"agent_id"` // a subagent's, empty for the agent itself
	Agent        string `json:"agent_type"`

	Tool      string `json:"tool_name"`
	Call      string `json:"tool_use_id"`
	ToolInput struct {
		Skill string `json:"skill"`
	} `json:"tool_input"`
	ToolResponse struct {
		Success *bool `json:"success"`
	} `json:"tool_response"`

	Expansion     string `json:"expansion_type"`
	Command       string `json:"command_name"`
	CommandSource string `json:"command_source"`
}

// Claude reads the input of a Claude Code hook. It is false when the input isn't a skill that loaded, is one that a
// person has for themselves alone, doesn't say in which folder, or can't be read.
func Claude(input io.Reader) (Load, bool) {
	text, err := io.ReadAll(io.LimitReader(input, maxInput))
	if err != nil {
		return Load{}, false
	}
	var in claudeInput
	if err := json.Unmarshal(text, &in); err != nil {
		return Load{}, false
	}
	load := Load{Dir: in.Dir, Conversation: in.Conversation, Subagent: in.AgentID != "", Agent: in.Agent}
	switch in.Event {
	case "PostToolUse":
		if in.Tool != "Skill" || in.ToolResponse.Success != nil && !*in.ToolResponse.Success {
			return Load{}, false
		}
		load.Name, load.Call = in.ToolInput.Skill, in.Call
	case "UserPromptExpansion":
		if in.Expansion != "slash_command" || in.CommandSource != "plugin" && in.CommandSource != "projectSettings" {
			return Load{}, false
		}
		load.Name, load.Typed = in.Command, true
	}
	if load.Name == "" || load.Dir == "" {
		return Load{}, false
	}
	return load, true
}
