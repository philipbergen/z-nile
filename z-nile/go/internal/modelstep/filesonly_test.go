package modelstep

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestRuleO12_ToolCallsClaudeCLI(t *testing.T) {
	t.Parallel()
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Read ../x"},{"type":"tool_use","id":"u1","name":"Read","input":{"file_path":"SKILL.md"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"/r/main/a.txt"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u2","name":"Edit","input":{"file_path":"/w/SKILL.md","old_string":"a","new_string":"../AGENTS.md","replace_all":false}}]}}`,
		`not json`,
	}, "\n")
	calls := ToolCalls(stream)
	if len(calls) != 2 {
		t.Fatalf("got %d calls (%+v), want 2", len(calls), calls)
	}
	if calls[0].Name != "Read" || calls[0].Input["file_path"] != "SKILL.md" {
		t.Fatalf("call 0 = %+v", calls[0])
	}
	if calls[1].Name != "Edit" || calls[1].Input["file_path"] != "/w/SKILL.md" || calls[1].Input["new_string"] != "../AGENTS.md" {
		t.Fatalf("call 1 = %+v", calls[1])
	}
	if _, hasBool := calls[1].Input["replace_all"]; hasBool {
		t.Fatalf("non-string field included in ToolCall.Input: %+v", calls[1].Input)
	}
}

func TestRuleO20_FilesOnlyAdapterAndDrive(t *testing.T) {
	t.Parallel()
	claude, err := Get("claude-cli")
	if err != nil {
		t.Fatalf("Get(claude-cli): %v", err)
	}
	if !claude.FilesOnly {
		t.Fatal("claude-cli adapter must set FilesOnly=true")
	}
	gotFO := claude.Argv(Request{Prompt: "p", Model: "m", Effort: "high", Session: "s", FilesOnly: true})
	wantFO := []string{
		"claude", "-p", "p", "--output-format", "stream-json", "--verbose", "--model", "m",
		"--restricted", "--tools", "Read,Edit,Write", "--strict-mcp-config", "--no-session-persistence",
		"--permission-mode", "acceptEdits", "--permission-prompts", "none", "--session-id", "s",
		"--settings", ClaudeSettings, "--effort", "high",
	}
	if !slices.Equal(gotFO, wantFO) {
		t.Fatalf("files-only argv:\n%v\nwant:\n%v", gotFO, wantFO)
	}
	gotPlain := claude.Argv(Request{Prompt: "p", Model: "m", Effort: "high", Session: "s"})
	wantPlain := []string{
		"claude", "-p", "p", "--output-format", "stream-json", "--verbose", "--model", "m",
		"--permission-mode", "bypassPermissions", "--permission-prompts", "none", "--session-id", "s",
		"--settings", ClaudeSettings, "--effort", "high",
	}
	if !slices.Equal(gotPlain, wantPlain) {
		t.Fatalf("plain argv:\n%v\nwant:\n%v", gotPlain, wantPlain)
	}
	for _, rt := range []string{"cursor-cli", "agy-cli", "grok-cli", "kimi-cli"} {
		a, err := Get(rt)
		if err != nil {
			t.Fatalf("Get(%s): %v", rt, err)
		}
		if a.FilesOnly {
			t.Fatalf("%s unexpectedly sets FilesOnly=true", rt)
		}
	}
	dr := Drive(context.Background(), DriveRequest{
		Spec:      ModelSpec{CLI: "grok", Runtime: "grok-cli", Model: "x"},
		FilesOnly: true,
		Path:      "/nonexistent-zn-path",
	})
	if dr.Outcome != "failed" || !strings.Contains(dr.Detail, "the grok CLI cannot confine its tools to its folder") {
		t.Fatalf("Drive FilesOnly on grok: outcome=%q detail=%q", dr.Outcome, dr.Detail)
	}
}
