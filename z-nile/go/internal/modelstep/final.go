package modelstep

import (
	"slices"
	"strings"
)

// ProjectHookFiles lists repository-relative hook and settings files runtimes read from their starting directory.
var ProjectHookFiles = []string{
	".claude/settings.json",
	".claude/settings.local.json",
	".agents/hooks.json",
	".cursor/hooks.json",
}

// ToolInputRuntimes lists the runtimes whose tool-call inputs ToolInputs reads.
var ToolInputRuntimes = []string{"claude-cli", "cursor-cli", "agy", "grok-cli"}

// FinalAnswer extracts the single final answer text from a CLI output stream without joining turns.
func FinalAnswer(raw string) string {
	var (
		sawJSON      bool
		failedResult bool
		lastResult   string
		lastTurn     string
		grokText     strings.Builder
		plain        []string
	)
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		j := decode(trimmed)
		if j == nil {
			if trimmed != "" {
				plain = append(plain, trimmed)
			}
			continue
		}
		sawJSON = true
		if isClaudeStopFailureLine(j) {
			lastResult = ""
			lastTurn = ""
			failedResult = true
			continue
		}
		if res := terminalResult(j); strings.TrimSpace(res) != "" {
			lastResult = res
			continue
		}
		switch j["type"] {
		case "text":
			if s, ok := j["data"].(string); ok {
				grokText.WriteString(s)
				if strings.TrimSpace(grokText.String()) != "" {
					lastTurn = grokText.String()
				}
			}
			continue
		case "tool_call", "tool_call_update":
			grokText.Reset()
			continue
		}
		if turn := assistantTurn(j); strings.TrimSpace(turn) != "" {
			grokText.Reset()
			lastTurn = turn
		}
	}
	if failedResult {
		return ""
	}
	if lastResult != "" {
		return lastResult
	}
	if lastTurn != "" {
		return lastTurn
	}
	if !sawJSON {
		return strings.Join(plain, "\n")
	}
	return ""
}

func isClaudeStopFailureLine(j object) bool {
	switch {
	case j["type"] == "assistant":
		sr := str(obj(j["message"])["stop_reason"])
		return sr == OutcomeRefusal || sr == OutcomeSchemaEnforcementFailed
	case j["type"] == "result":
		sr := str(j["stop_reason"])
		subtype, hasSubtype := j["subtype"].(string)
		isErr := isTrue(j["is_error"]) || (hasSubtype && subtype != "success")
		return sr == OutcomeRefusal || sr == OutcomeSchemaEnforcementFailed || (isErr && IsSchemaEnforcementFailure(sr, str(j["result"])))
	case isFailure(j):
		return IsSchemaEnforcementFailure(str(j["stop_reason"]), firstWord("", j["error"], j["message"]))
	}
	return false
}

func terminalResult(j object) string {
	switch {
	case j["type"] == "result":
		subtype, hasSubtype := j["subtype"].(string)
		sr := str(j["stop_reason"])
		if !isTrue(j["is_error"]) && (!hasSubtype || subtype == "success") && sr != OutcomeRefusal && sr != OutcomeSchemaEnforcementFailed {
			if s, ok := j["result"].(string); ok {
				return s
			}
		}
	case j["event"] == "result":
		r := obj(j["result"])
		if r["status"] == "SUCCESS" {
			if s, ok := r["response"].(string); ok {
				return s
			}
		}
	case j["type"] == "end":
		if s, ok := j["content"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
		if s, ok := j["response"].(string); ok {
			return s
		}
	}
	return ""
}

func contentText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	blocks, ok := v.([]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, raw := range blocks {
		block := obj(raw)
		if block["type"] == "text" {
			if t := str(block["text"]); strings.TrimSpace(t) != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func assistantTurn(j object) string {
	switch {
	case j["type"] == "assistant":
		if msg := obj(j["message"]); msg != nil {
			if t := contentText(msg["content"]); strings.TrimSpace(t) != "" {
				return t
			}
		}
		if t := contentText(j["content"]); strings.TrimSpace(t) != "" {
			return t
		}
		return str(j["text"])
	case j["type"] == "message":
		if t := contentText(j["content"]); strings.TrimSpace(t) != "" {
			return t
		}
		if msg := obj(j["message"]); msg != nil {
			if t := contentText(msg["content"]); strings.TrimSpace(t) != "" {
				return t
			}
		}
		return str(j["text"])
	case j["event"] == "step_update":
		u := obj(j["step_update"])
		if u["step_type"] == "agent_response" && u["state"] == "DONE" {
			for _, key := range []string{"text", "content", "response"} {
				if t := contentText(u[key]); strings.TrimSpace(t) != "" {
					return t
				}
			}
		}
	}
	return ""
}

// ToolCall is one tool call of a model's stream: the tool's name and each top-level string value of its input by key.
type ToolCall struct {
	Name  string
	Input map[string]string
}

// ToolCalls reads the tool calls of claude-cli, cursor-cli, grok-cli, and agy streams in order; never a tool result and never text.
func ToolCalls(raw string) []ToolCall {
	var out []ToolCall
	stringMap := func(m object) map[string]string {
		in := make(map[string]string)
		for k, v := range m {
			if s, ok := v.(string); ok {
				in[k] = s
			}
		}
		return in
	}
	for _, line := range strings.Split(raw, "\n") {
		j := decode(strings.TrimSpace(line))
		if j == nil {
			continue
		}
		switch {
		case j["type"] == "assistant":
			msg := obj(j["message"])
			for _, rawBlock := range list(msg["content"]) {
				block := obj(rawBlock)
				if block["type"] != "tool_use" {
					continue
				}
				out = append(out, ToolCall{
					Name:  str(block["name"]),
					Input: stringMap(obj(block["input"])),
				})
			}
		case j["type"] == "tool_call" && j["subtype"] == "started":
			name := str(j["name"])
			inObj := obj(j["input"])
			if inObj == nil {
				inObj = obj(j["arguments"])
			}
			in := stringMap(inObj)
			if tc := obj(j["tool_call"]); tc != nil {
				keys := make([]string, 0, len(tc))
				for k := range tc {
					keys = append(keys, k)
				}
				slices.Sort(keys)
				for _, k := range keys {
					v := tc[k]
					sub := obj(v)
					if sub == nil {
						continue
					}
					if k == "function" {
						if name == "" {
							name = str(sub["name"])
						}
						if rawArgs, ok := sub["arguments"].(string); ok && strings.TrimSpace(rawArgs) != "" {
							if decoded := decode(rawArgs); decoded != nil {
								for dk, dv := range stringMap(decoded) {
									in[dk] = dv
								}
								continue
							}
						}
					} else if name == "" {
						name = k
					}
					for _, field := range []string{"args", "input", "arguments"} {
						for dk, dv := range stringMap(obj(sub[field])) {
							in[dk] = dv
						}
					}
				}
			}
			out = append(out, ToolCall{Name: name, Input: in})
		case j["type"] == "tool_call" && j["rawInput"] != nil:
			name := str(j["toolName"])
			if name == "" {
				name = str(j["title"])
			}
			out = append(out, ToolCall{
				Name:  name,
				Input: stringMap(obj(j["rawInput"])),
			})
		case j["event"] == "step_update":
			u := obj(j["step_update"])
			if (u["step_type"] == "tool" || u["step_type"] == "subagent") && u["state"] == "ACTIVE" {
				out = append(out, ToolCall{
					Name:  str(u["tool_name"]),
					Input: stringMap(obj(obj(u["tool_info"])["parameters"])),
				})
			}
		}
	}
	return out
}

// ToolInputs returns one entry per tool call (its decoded input string values joined by newlines) in stream order.
func ToolInputs(raw string) []string {
	var out []string
	appendCall := func(vals []string) {
		if len(vals) > 0 {
			out = append(out, strings.Join(vals, "\n"))
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		j := decode(strings.TrimSpace(line))
		if j == nil {
			continue
		}
		switch {
		case j["type"] == "assistant":
			msg := obj(j["message"])
			for _, rawBlock := range list(msg["content"]) {
				block := obj(rawBlock)
				if block["type"] == "tool_use" {
					var vals []string
					collectStrings(block["input"], &vals)
					appendCall(vals)
				}
			}
		case j["type"] == "tool_call" && j["subtype"] == "started":
			var vals []string
			if tc := obj(j["tool_call"]); tc != nil {
				collectCursorToolCall(tc, &vals)
			}
			in := j["input"]
			if in == nil || in == false {
				in = j["arguments"]
			}
			collectStrings(in, &vals)
			appendCall(vals)
		case j["type"] == "tool_call" && j["rawInput"] != nil:
			var vals []string
			collectStrings(j["rawInput"], &vals)
			appendCall(vals)
		case j["event"] == "step_update":
			u := obj(j["step_update"])
			if (u["step_type"] == "tool" || u["step_type"] == "subagent") && u["state"] == "ACTIVE" {
				var vals []string
				collectStrings(obj(u["tool_info"])["parameters"], &vals)
				appendCall(vals)
			}
		}
	}
	return out
}

func collectCursorToolCall(tc object, out *[]string) {
	keys := make([]string, 0, len(tc))
	for k := range tc {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		sub := obj(tc[k])
		if sub == nil {
			continue
		}
		if k == "function" {
			if rawArgs, ok := sub["arguments"].(string); ok && strings.TrimSpace(rawArgs) != "" {
				if decoded := decode(rawArgs); decoded != nil {
					collectStrings(decoded, out)
					continue
				}
			}
		}
		for _, field := range []string{"args", "input", "arguments"} {
			if v, ok := sub[field]; ok && v != nil && v != false {
				collectStrings(v, out)
			}
		}
	}
}

func collectStrings(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		if x != "" {
			*out = append(*out, x)
		}
	case []any:
		for _, elem := range x {
			collectStrings(elem, out)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			collectStrings(x[k], out)
		}
	}
}
