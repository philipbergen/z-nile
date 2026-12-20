package modelstep

import (
	"strings"
	"testing"
)

func TestToolCallsMultiRuntime(t *testing.T) {
	t.Parallel()
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Read ../x"},{"type":"tool_use","id":"u1","name":"Read","input":{"file_path":"docs/a.md","count":1}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"secret"}]}}`,
		`{"type":"tool_call","subtype":"started","call_id":"c1","name":"read","input":{"path":"docs/b.md"}}`,
		`{"type":"tool_call","subtype":"completed","call_id":"c1","result":"ignored"}`,
		`{"type":"tool_call","subtype":"started","call_id":"c2","name":"shell","arguments":{"command":"cat docs/c.md"}}`,
		`{"type":"tool_call","subtype":"started","call_id":"c3","tool_call":{"function":{"name":"glob","arguments":"{\"target_directory\":\"docs\"}"}}}`,
		`{"type":"tool_call","subtype":"started","call_id":"c4","tool_call":{"readToolCall":{"args":{"path":"docs/d.md"}}}}`,
		`{"event":"step_update","step_update":{"step_index":3,"step_type":"tool","state":"ACTIVE","tool_name":"view_file","tool_info":{"parameters":{"AbsolutePath":"docs/e.md"}}}}`,
		`{"event":"step_update","step_update":{"step_index":3,"step_type":"tool","state":"DONE","tool_name":"view_file","tool_info":{"output":"ignored"}}}`,
		`{"event":"step_update","step_update":{"step_index":4,"step_type":"subagent","state":"ACTIVE","tool_name":"run","tool_info":{"parameters":{"Prompt":"docs/f.md"}}}}`,
		`{"type":"tool_call","toolCallId":"g1","title":"glob","kind":"list","status":"pending","toolName":"glob","rawInput":{"target_directory":"docs/g.md"},"content":[],"locations":[]}`,
		`{"type":"tool_call","toolCallId":"g2","title":"read_file","kind":"read","status":"pending","rawInput":{"path":"docs/h.md"},"content":[],"locations":[]}`,
	}, "\n")
	calls := ToolCalls(stream)
	if len(calls) != 9 {
		t.Fatalf("got %d calls (%+v), want 9", len(calls), calls)
	}
	checks := []struct {
		idx       int
		name, key string
		want      string
	}{
		{0, "Read", "file_path", "docs/a.md"},
		{1, "read", "path", "docs/b.md"},
		{2, "shell", "command", "cat docs/c.md"},
		{3, "glob", "target_directory", "docs"},
		{4, "readToolCall", "path", "docs/d.md"},
		{5, "view_file", "AbsolutePath", "docs/e.md"},
		{6, "run", "Prompt", "docs/f.md"},
		{7, "glob", "target_directory", "docs/g.md"},
		{8, "read_file", "path", "docs/h.md"},
	}
	for _, ch := range checks {
		got := calls[ch.idx]
		if got.Name != ch.name || got.Input[ch.key] != ch.want {
			t.Fatalf("call %d: got %+v, want name=%q %s=%q", ch.idx, got, ch.name, ch.key, ch.want)
		}
	}
	if _, hasNum := calls[0].Input["count"]; hasNum {
		t.Fatalf("non-string field included: %+v", calls[0].Input)
	}
}

func TestToolCallsCursorMultiKeyDeterministic(t *testing.T) {
	t.Parallel()
	line := `{"type":"tool_call","subtype":"started","call_id":"c9","tool_call":{"writeToolCall":{"args":{"path":"docs/z.md"}},"readToolCall":{"args":{"path":"docs/a.md"}}}}`
	var want ToolCall
	for i := 0; i < 20; i++ {
		calls := ToolCalls(line)
		if len(calls) != 1 {
			t.Fatalf("iter %d: got %d calls, want 1", i, len(calls))
		}
		if i == 0 {
			want = calls[0]
			if want.Name != "readToolCall" || want.Input["path"] != "docs/z.md" {
				t.Fatalf("unexpected sorted result: %+v", want)
			}
			continue
		}
		if calls[0].Name != want.Name || calls[0].Input["path"] != want.Input["path"] {
			t.Fatalf("iter %d: non-deterministic %+v vs %+v", i, calls[0], want)
		}
	}
}
