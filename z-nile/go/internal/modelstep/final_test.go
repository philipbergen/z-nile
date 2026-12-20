package modelstep

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func jsonLine(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestRule12_FinalAnswer(t *testing.T) {
	t.Parallel()
	turn := func(text string) string {
		return jsonLine(map[string]any{
			"type":    "assistant",
			"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}},
		})
	}
	resOK := jsonLine(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "RESULT-FINAL"})
	resErr := jsonLine(map[string]any{"type": "result", "subtype": "error", "is_error": true, "result": "ERR-TEXT"})
	agyOK := jsonLine(map[string]any{"event": "result", "result": map[string]any{"status": "SUCCESS", "response": "AGY-FINAL"}})
	agyTurn := jsonLine(map[string]any{"event": "step_update", "step_update": map[string]any{"step_type": "agent_response", "state": "DONE", "text": "AGY-TURN"}})
	grokEnd := jsonLine(map[string]any{"type": "end", "content": "GROK-FINAL"})
	grokEndResp := jsonLine(map[string]any{"type": "end", "response": "GROK-RESP"})
	kimiTurn := jsonLine(map[string]any{"type": "message", "content": "KIMI-TURN"})
	strTurn := jsonLine(map[string]any{"type": "assistant", "message": map[string]any{"content": "STR-TURN"}})

	cases := map[string]struct {
		raw  string
		want string
	}{
		"claude result beats turns":    {turn("first") + "\n" + turn("second") + "\n" + resOK + "\n", "RESULT-FINAL"},
		"claude last turn without res": {turn("first") + "\n" + turn("second") + "\n", "second"},
		"claude error result ignored":  {turn("kept") + "\n" + resErr + "\n", "kept"},
		"claude string content":        {strTurn + "\n", "STR-TURN"},
		"agy result":                   {agyTurn + "\n" + agyOK + "\n", "AGY-FINAL"},
		"agy done agent_response turn": {agyTurn + "\n", "AGY-TURN"},
		"grok end content":             {grokEnd + "\n", "GROK-FINAL"},
		"grok end response":            {grokEndResp + "\n", "GROK-RESP"},
		"grok streamed e7 shape": {
			jsonLine(map[string]any{"type": "tool_call", "toolCallId": "g1", "rawInput": map[string]any{"target_file": "probe.txt"}}) + "\n" +
				jsonLine(map[string]any{"type": "tool_call_update", "toolCallId": "g1", "status": "completed"}) + "\n" +
				jsonLine(map[string]any{"type": "text", "data": "hello-eval-probe"}) + "\n" +
				jsonLine(map[string]any{"type": "usage", "usage": map[string]any{"input_tokens": 10}}) + "\n" +
				jsonLine(map[string]any{"type": "end", "stopReason": "end_turn"}) + "\n",
			"hello-eval-probe",
		},
		"grok multiple text chunks": {
			jsonLine(map[string]any{"type": "text", "data": "hello"}) + "\n" +
				jsonLine(map[string]any{"type": "text", "data": "-eval-"}) + "\n" +
				jsonLine(map[string]any{"type": "text", "data": "probe"}) + "\n" +
				jsonLine(map[string]any{"type": "end", "stopReason": "end_turn"}) + "\n",
			"hello-eval-probe",
		},
		"grok multi-turn drops preamble": {
			jsonLine(map[string]any{"type": "text", "data": "I will read the file."}) + "\n" +
				jsonLine(map[string]any{"type": "tool_call", "toolCallId": "g1", "rawInput": map[string]any{"target_file": "probe.txt"}}) + "\n" +
				jsonLine(map[string]any{"type": "tool_call_update", "toolCallId": "g1", "status": "completed"}) + "\n" +
				jsonLine(map[string]any{"type": "text", "data": "FINAL"}) + "\n" +
				jsonLine(map[string]any{"type": "text", "data": "-ANSWER"}) + "\n" +
				jsonLine(map[string]any{"type": "end", "stopReason": "end_turn"}) + "\n",
			"FINAL-ANSWER",
		},
		"kimi message turn":             {kimiTurn + "\n", "KIMI-TURN"},
		"plain lines joined":            {"line one\n\nline two\n", "line one\nline two"},
		"json stream with no text":      {jsonLine(map[string]any{"type": "system", "message": "init"}) + "\n", ""},
		"last result wins when several": {resOK + "\n" + agyOK + "\n", "AGY-FINAL"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := FinalAnswer(tc.raw); got != tc.want {
				t.Fatalf("FinalAnswer = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRule18_ToolInputsAndMetadata(t *testing.T) {
	t.Parallel()
	type m = map[string]any

	claude := jsonLine(m{"type": "assistant", "message": m{"id": "m1", "content": []any{
		m{"type": "text", "text": "quoting /x/TEXT.md"},
		m{"type": "tool_use", "id": "u1", "name": "Read", "input": m{"file_path": "/x/CALLED.md", "nested": []any{"/x/NESTED.md"}}},
	}}}) + "\n" +
		jsonLine(m{"type": "user", "message": m{"content": []any{
			m{"type": "tool_result", "tool_use_id": "u1", "content": "see /x/RESULT.md"},
		}}})

	agent := jsonLine(m{"type": "tool_call", "subtype": "started", "call_id": "c1", "name": "read", "input": m{"path": "/x/CALLED-A.md"}}) + "\n" +
		jsonLine(m{"type": "tool_call", "subtype": "completed", "call_id": "c1", "result": "see /x/RESULT-A.md"}) + "\n" +
		jsonLine(m{"type": "tool_call", "subtype": "started", "call_id": "c2", "name": "shell", "arguments": m{"command": "cat /x/CALLED-B.md"}}) + "\n" +
		jsonLine(m{"type": "tool_call", "subtype": "started", "call_id": "c3", "tool_call": m{"function": m{"name": "glob", "arguments": `{"target_directory":"/x/CALLED-E.md"}`}}}) + "\n" +
		jsonLine(m{"type": "tool_call", "subtype": "started", "call_id": "c4", "tool_call": m{"readToolCall": m{"args": m{"path": "/x/CALLED-F.md"}}}}) + "\n" +
		jsonLine(m{"type": "tool_call", "subtype": "completed", "call_id": "c4", "tool_call": m{"readToolCall": m{"args": m{"path": "/x/RESULT-F.md"}, "result": "see /x/RESULT-G.md"}}})

	grok := jsonLine(m{"type": "tool_call", "toolCallId": "g1", "title": "read_file", "kind": "read", "status": "pending", "toolName": "read_file", "rawInput": m{"target_file": "/x/CALLED-GRK.md"}}) + "\n" +
		jsonLine(m{"type": "tool_call_update", "toolCallId": "g1", "status": "completed", "rawOutput": m{"content": "see /x/RESULT-GRK.md"}})

	agy := jsonLine(m{"event": "step_update", "step_update": m{"step_index": 3, "step_type": "tool", "state": "ACTIVE", "tool_name": "view_file",
		"tool_info": m{"parameters": m{"AbsolutePath": "/x/CALLED-C.md"}}}}) + "\n" +
		jsonLine(m{"event": "step_update", "step_update": m{"step_index": 3, "step_type": "tool", "state": "DONE", "tool_name": "view_file",
			"tool_info": m{"output": "see /x/RESULT-C.md"}}}) + "\n" +
		jsonLine(m{"event": "step_update", "step_update": m{"step_index": 4, "step_type": "subagent", "state": "ACTIVE", "tool_name": "run",
			"tool_info": m{"parameters": m{"Prompt": "/x/CALLED-D.md"}}}})

	tests := map[string]struct {
		raw  string
		want []string
	}{
		"claude":       {claude, []string{"/x/CALLED.md", "/x/NESTED.md"}},
		"cursor agent": {agent, []string{"/x/CALLED-A.md", "cat /x/CALLED-B.md", "/x/CALLED-E.md", "/x/CALLED-F.md"}},
		"grok":         {grok, []string{"/x/CALLED-GRK.md"}},
		"agy":          {agy, []string{"/x/CALLED-C.md", "/x/CALLED-D.md"}},
		"plain text":   {"plain text /x/RESULT.md\n", nil},
		"grok no raw":  {jsonLine(m{"type": "tool_call", "toolCallId": "g1", "name": "read"}), nil},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ToolInputs(tc.raw)
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("expected no inputs, got %v", got)
				}
				return
			}
			joined := strings.Join(got, "\n")
			for _, w := range tc.want {
				if !strings.Contains(joined, w) {
					t.Fatalf("ToolInputs missing %q in %v", w, got)
				}
			}
			if strings.Contains(joined, "RESULT") || strings.Contains(joined, "TEXT") {
				t.Fatalf("ToolInputs leaked result or assistant text: %v", got)
			}
		})
	}

	for _, rt := range []string{"claude-cli", "cursor-cli", "agy", "grok-cli"} {
		if !slices.Contains(ToolInputRuntimes, rt) {
			t.Fatalf("ToolInputRuntimes lacks %s: %v", rt, ToolInputRuntimes)
		}
	}
	for _, p := range []string{".claude/settings.json", ".claude/settings.local.json", ".agents/hooks.json", ".cursor/hooks.json"} {
		if !slices.Contains(ProjectHookFiles, p) {
			t.Fatalf("ProjectHookFiles lacks %s: %v", p, ProjectHookFiles)
		}
	}
}
