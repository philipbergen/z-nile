package boundcmd

import (
	"bytes"
	"encoding/json"
)

// AgyBackgroundWaitMS is the longest wait before a command of Antigravity goes to the background that still counts as one.
const AgyBackgroundWaitMS = 500

// Harness is the worker CLI whose hook is asking.
type Harness string

// HarnessClaude is Claude Code, which reads a refusal on stderr with exit 2.
const HarnessClaude Harness = "claude"

// HarnessAgy is Antigravity, which reads a refusal as JSON on stdout.
const HarnessAgy Harness = "agy"

// HarnessCursor is Cursor, which reads beforeShellExecution allow/deny JSON on stdout with exit 0.
const HarnessCursor Harness = "cursor"

// HookCall is one tool call, read from the hook's JSON.
type HookCall struct {
	Harness             Harness
	Command             string
	HasCommand          bool
	Monitor, Background bool
	Cwd                 string
}

// Explain is the refusal as the hook prints it.
func Explain(v Verdict) string { return "refused by z-nile (" + v.Rule + "): " + v.Say }

// firstString is the first of the named fields that is a string.
func firstString(m map[string]any, names ...string) (string, bool) {
	for _, n := range names {
		if s, ok := m[n].(string); ok {
			return s, true
		}
	}
	return "", false
}

// ParseHookCall reads an Antigravity (`toolCall`, `hookEventName`), Claude Code (`tool_name`, `tool_input`),
// or Cursor (`hook_event_name: "beforeShellExecution"`) hook payload, defaulting to Claude Code.
func ParseHookCall(payload map[string]any) HookCall {
	call, isCall := payload["toolCall"].(map[string]any)
	if _, named := payload["hookEventName"].(string); isCall || named {
		args, _ := call["args"].(map[string]any)
		out := HookCall{Harness: HarnessAgy}
		out.Command, out.HasCommand = firstString(args, "CommandLine", "commandLine", "command")
		wait, hasWait := args["WaitMsBeforeAsync"].(float64)
		if !hasWait {
			wait, hasWait = args["waitMsBeforeAsync"].(float64)
		}
		out.Background = hasWait && wait <= AgyBackgroundWaitMS
		for _, n := range []string{"IsDaemon", "isDaemon", "RunPersistent", "runPersistent", "runInBackground"} {
			out.Background = out.Background || args[n] == true
		}
		for _, cwd := range []any{args["Cwd"], args["cwd"], payload["cwd"]} {
			if s, ok := cwd.(string); ok && s != "" {
				out.Cwd = s
				break
			}
		}
		return out
	}
	_, hasToolName := payload["tool_name"]
	_, hasToolInput := payload["tool_input"]
	if !hasToolName && !hasToolInput {
		if evt, _ := payload["hook_event_name"].(string); evt == "beforeShellExecution" {
			out := HookCall{Harness: HarnessCursor}
			out.Command, out.HasCommand = firstString(payload, "command")
			out.Cwd, _ = payload["cwd"].(string)
			return out
		}
	}
	input, _ := payload["tool_input"].(map[string]any)
	out := HookCall{Harness: HarnessClaude, Monitor: payload["tool_name"] == "Monitor", Background: input["run_in_background"] == true}
	out.Command, out.HasCommand = input["command"].(string)
	out.Cwd, _ = payload["cwd"].(string)
	return out
}

// FormatHookResponse is the exit code, stdout and stderr the harness expects: a silent 0 on a pass for Claude/Antigravity,
// permission JSON on exit 0 for Cursor, a JSON deny for Antigravity, and exit 2 with stderr for Claude Code (c0191).
func FormatHookResponse(harness Harness, v Verdict) (exitCode int, stdout, stderr string) {
	if harness == HarnessCursor {
		if v.OK {
			return 0, "{\"permission\":\"allow\"}\n", ""
		}
		reason := Explain(v)
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(struct {
			Permission   string `json:"permission"`
			UserMessage  string `json:"user_message"`
			AgentMessage string `json:"agent_message"`
		}{"deny", reason, reason}); err != nil {
			return 2, "", reason + "\n" // unreachable for three strings; a refusal is never lost
		}
		return 0, b.String(), ""
	}
	if v.OK {
		return 0, "", ""
	}
	reason := Explain(v)
	if harness != HarnessAgy {
		return 2, "", reason + "\n"
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}{"deny", reason}); err != nil {
		return 2, "", reason + "\n" // unreachable for two strings; a refusal is never lost
	}
	return 0, b.String(), ""
}
