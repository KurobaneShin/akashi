package capture

import (
	"encoding/json"
	"strings"
)

type grokTool struct {
	name    string
	renames map[string]string
}

func grokBuiltins() map[string]grokTool {
	return map[string]grokTool{
		"read_file":                {"Read", map[string]string{"target_file": "file_path"}},
		"write":                    {name: "Write"},
		"search_replace":           {name: "Edit"},
		"list_dir":                 {"Glob", map[string]string{"target_directory": "path"}},
		"grep":                     {name: "Grep"},
		"run_terminal_command":     {name: "Bash"},
		"todo_write":               {name: "TodoWrite"},
		"exit_plan_mode":           {name: "ExitPlanMode"},
		"ask_user_question":        {name: "AskUserQuestion"},
		"kill_command_or_subagent": {name: "KillShell"},
		"search_tool":              {name: "ToolSearch"},
		"web_fetch":                {name: "WebFetch"},
	}
}

type grokMarker struct {
	WorkspaceRoot *string `json:"workspaceRoot"`
	HookEventName *string `json:"hookEventName"`
}

func IsGrok(payload []byte) bool {
	var m grokMarker
	return json.Unmarshal(payload, &m) == nil && m.WorkspaceRoot != nil && m.HookEventName != nil
}

type grokMCPInput struct {
	ToolInput json.RawMessage `json:"tool_input"`
}

func GrokTool(name string, input json.RawMessage) (tool string, toolInput json.RawMessage) {
	if builtin, ok := grokBuiltins()[name]; ok {
		return builtin.name, renameKeys(input, builtin.renames)
	}
	server, rest, found := strings.Cut(name, "__")
	if !found || server == "" || rest == "" || strings.HasPrefix(name, "mcp__") {
		return name, input
	}
	var wrapped grokMCPInput
	if json.Unmarshal(input, &wrapped) != nil || wrapped.ToolInput == nil {
		return "mcp__" + name, input
	}
	return "mcp__" + name, wrapped.ToolInput
}

func renameKeys(input json.RawMessage, renames map[string]string) json.RawMessage {
	if len(renames) == 0 {
		return input
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(input, &fields) != nil {
		return input
	}
	for from, to := range renames {
		if v, ok := fields[from]; ok {
			delete(fields, from)
			fields[to] = v
		}
	}
	renamed, err := json.Marshal(fields)
	if err != nil {
		return input
	}
	return renamed
}
