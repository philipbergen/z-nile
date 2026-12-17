package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestHookHelpAndUnknown(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{Stdout: &out, Stderr: &errOut}, []string{"--help"})
	if code != 0 || !strings.Contains(out.String(), "usage: zn hook <pre-bash|post-edit|post-steps|session-end>") {
		t.Fatalf("hook --help = (%d, %q, %q)", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = Run(context.Background(), guardutil.Env{Stdout: &out, Stderr: &errOut}, []string{"bogus"})
	if code != 2 || !strings.Contains(errOut.String(), "usage: zn hook") {
		t.Fatalf("hook bogus = (%d, %q, %q)", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = Run(context.Background(), guardutil.Env{Stdout: &out, Stderr: &errOut}, nil)
	if code != 2 || !strings.Contains(errOut.String(), "usage: zn hook") {
		t.Fatalf("hook empty = (%d, %q, %q)", code, out.String(), errOut.String())
	}
}

func TestParsePostEditAndFormatPreInvocation(t *testing.T) {
	t.Parallel()
	if _, ok := ParsePostEdit([]byte("")); ok {
		t.Error("empty input parsed as ok")
	}
	if _, ok := ParsePostEdit([]byte("{bad")); ok {
		t.Error("malformed input parsed as ok")
	}

	// Claude payload
	in, ok := ParsePostEdit([]byte(`{"tool_input":{"file_path":"/tmp/a.luau"}}`))
	if !ok || in.IsAgy || in.File != "/tmp/a.luau" {
		t.Fatalf("claude parse = (%+v, %v)", in, ok)
	}

	// Agy payload with relative path + cwd and key precedence
	in, ok = ParsePostEdit([]byte(`{"hookEventName":"PostToolUse","conversationId":"conv-1.2_3","cwd":"/repo","toolCall":{"name":"edit_file","args":{"Path":"foo.luau","targetFile":"bar.luau"}}}`))
	if !ok || !in.IsAgy || in.Event != "PostToolUse" || in.ConvID != "conv-1.2_3" || in.File != "/repo/bar.luau" {
		t.Fatalf("agy parse = (%+v, %v)", in, ok)
	}

	// Unsafe conversationId rejected
	in, ok = ParsePostEdit([]byte(`{"hookEventName":"PostToolUse","conversationId":"../escape","toolCall":{"args":{"Path":"/repo/x.luau"}}}`))
	if !ok || in.ConvID != "" {
		t.Fatalf("unsafe convID should be empty: %+v", in)
	}

	// FormatPreInvocation
	if got := FormatPreInvocation(""); got != "{}\n" {
		t.Fatalf("empty pre-invocation = %q", got)
	}
	got := FormatPreInvocation("err <x> & y")
	if !strings.Contains(got, "<x> & y") {
		t.Fatalf("SetEscapeHTML(false) not applied: %q", got)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("FormatPreInvocation invalid JSON: %v", err)
	}
}

func TestRunPostEditQueueDrainAndSymlinkFailClosed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	stateRoot := filepath.Join(root, "state")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "objects"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	luauFile := filepath.Join(repo, "bad.luau")
	if err := os.WriteFile(luauFile, []byte("--!strict\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeLint := func(_ context.Context, top, file string, _ []string) string {
		return "error[unused]: " + filepath.Base(file) + " in " + filepath.Base(top)
	}

	// Agy PostToolUse queues lint error and prints {} with exit 0
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		Environ: []string{"XDG_STATE_HOME=" + stateRoot, "HOME=" + root},
		Stdin:   strings.NewReader(`{"hookEventName":"PostToolUse","conversationId":"conv-a","toolCall":{"args":{"Path":"` + luauFile + `"}}}`),
		Stdout:  &out,
		Stderr:  &errOut,
	}
	if code := runPostEditWith(context.Background(), env, fakeLint); code != 0 || strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("agy queue = (%d, %q, %q)", code, out.String(), errOut.String())
	}

	// Agy PreInvocation drains once
	out.Reset()
	errOut.Reset()
	env.Stdin = strings.NewReader(`{"hookEventName":"PreInvocation","conversationId":"conv-a"}`)
	if code := runPostEditWith(context.Background(), env, fakeLint); code != 0 || !strings.Contains(out.String(), "error[unused]") {
		t.Fatalf("agy drain = (%d, %q, %q)", code, out.String(), errOut.String())
	}

	// Second PreInvocation returns {}
	out.Reset()
	env.Stdin = strings.NewReader(`{"hookEventName":"PreInvocation","conversationId":"conv-a"}`)
	if code := runPostEditWith(context.Background(), env, fakeLint); code != 0 || strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("agy second drain = (%d, %q)", code, out.String())
	}

	// Symlinked pending file fails closed with exit 2 and writes nothing to target
	target := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(target, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	pendingFile := filepath.Join(stateRoot, "z-nile", "lint-pending", "conv-sym.txt")
	if err := os.Symlink(target, pendingFile); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	env.Stdin = strings.NewReader(`{"hookEventName":"PostToolUse","conversationId":"conv-sym","toolCall":{"args":{"Path":"` + luauFile + `"}}}`)
	if code := runPostEditWith(context.Background(), env, fakeLint); code != 2 || !strings.Contains(errOut.String(), "error[unused]") {
		t.Fatalf("symlink fail-closed = (%d, %q, %q)", code, out.String(), errOut.String())
	}
	gotTarget, _ := os.ReadFile(target)
	if string(gotTarget) != "untouched" {
		t.Fatalf("symlink target was modified: %q", string(gotTarget))
	}
}

func TestParsePostStepsAndBuildArgs(t *testing.T) {
	t.Parallel()
	raw := `{"conversationId":"conv-1","cwd":"/wt","toolCall":{"args":{"steps":[{"title":"Claim xf9999","status":"done"},{"title":"Implement c0611\tnow","status":"in_progress"},{"title":"Verify","status":"pending"}]}}}`
	in, ok := ParsePostSteps([]byte(raw))
	if !ok {
		t.Fatal("ParsePostSteps returned false")
	}
	if in.ConvID != "conv-1" || in.Status != "working" || in.Unit != "c0611" || in.DoneCount != 1 || in.Total != 3 || in.LastDone != "Claim xf9999" || in.Now != "Implement c0611 now" || in.Next != "Verify" {
		t.Fatalf("ParsePostSteps = %+v", in)
	}
	args := BuildZnliveArgs(in)
	want := []string{"progress", "--session", "conv-1", "--status", "working", "--done-count", "1", "--total", "3", "--unit", "c0611", "--done", "Claim xf9999", "--now", "Implement c0611 now", "--next", "Verify"}
	if !slices.Equal(args, want) {
		t.Fatalf("BuildZnliveArgs = %v, want %v", args, want)
	}

	// Hostile conversationId rejected
	if _, ok := ParsePostSteps([]byte(`{"conversationId":"../bad","toolCall":{"args":{"steps":[{"title":"A","status":"done"}]}}}`)); ok {
		t.Error("hostile conversationId should return ok=false")
	}

	// Blocked status and UTF-8 480-byte clipping
	longTitle := strings.Repeat("é", 300) // 600 bytes UTF-8
	rawBlocked := `{"conversationId":"conv-2","tool_input":{"steps":[{"title":"` + longTitle + `","status":"failed"}]}}`
	inB, ok := ParsePostSteps([]byte(rawBlocked))
	if !ok || inB.Status != "blocked" || len(inB.Now) > 480 || len(inB.Now) == 0 {
		t.Fatalf("blocked/clipped = (%+v, %v, len=%d)", inB, ok, len(inB.Now))
	}
}

func TestParseSessionEndAndBuildReapArgs(t *testing.T) {
	t.Parallel()
	// Malformed JSON fails safe to Claude reap
	in := ParseSessionEnd([]byte("not json"))
	if in.IsAgy || in.Skip || in.ConvID != "" {
		t.Fatalf("malformed = %+v", in)
	}

	// Resume skip
	in = ParseSessionEnd([]byte(`{"reason":"resume"}`))
	if !in.Skip {
		t.Fatalf("reason=resume not skipped: %+v", in)
	}

	// Agy fullyIdle=false skips
	in = ParseSessionEnd([]byte(`{"hookEventName":"Stop","conversationId":"conv-1","fullyIdle":false}`))
	if !in.IsAgy || !in.Skip {
		t.Fatalf("agy fullyIdle=false not skipped: %+v", in)
	}

	// Agy with valid convID
	in = ParseSessionEnd([]byte(`{"hookEventName":"Stop","conversationId":"conv-1","fullyIdle":true}`))
	if !in.IsAgy || in.Skip || in.ConvID != "conv-1" {
		t.Fatalf("agy stop = %+v", in)
	}
	got := BuildReapArgs(in, "/tmp/reaped.log")
	want := []string{"--session-end", "--conversation", "conv-1", "--min-age", "60", "--log", "/tmp/reaped.log"}
	if !slices.Equal(got, want) {
		t.Fatalf("agy with conv args = %v, want %v", got, want)
	}

	// Agy without convID falls back to orphan-only reap
	inNoConv := ParseSessionEnd([]byte(`{"hookEventName":"Stop","conversationId":"../bad","fullyIdle":true}`))
	got = BuildReapArgs(inNoConv, "/tmp/reaped.log")
	want = []string{"--min-age", "60", "--log", "/tmp/reaped.log"}
	if !slices.Equal(got, want) {
		t.Fatalf("agy without conv args = %v, want %v", got, want)
	}

	// Claude reap args
	got = BuildReapArgs(SessionEndInput{}, "/tmp/reaped.log")
	want = []string{"--session-end", "--min-age", "60", "--log", "/tmp/reaped.log"}
	if !slices.Equal(got, want) {
		t.Fatalf("claude args = %v, want %v", got, want)
	}
}

func TestRunSessionEndWithInjectedReap(t *testing.T) {
	t.Parallel()
	stateRoot := filepath.Join(t.TempDir(), "state")
	var gotArgs []string
	fakeReap := func(_ context.Context, args []string, _ string, _ []string) int {
		gotArgs = append([]string(nil), args...)
		return 3 // non-zero reap exit must still yield exit 0 from hook
	}

	var out, errOut bytes.Buffer
	env := guardutil.Env{
		Environ: []string{"XDG_STATE_HOME=" + stateRoot},
		Stdin:   strings.NewReader(`{"hookEventName":"Stop","conversationId":"conv-9","fullyIdle":true}`),
		Stdout:  &out,
		Stderr:  &errOut,
	}
	code := runSessionEndWith(context.Background(), env, fakeReap)
	if code != 0 || strings.TrimSpace(out.String()) != `{"decision":"allow"}` {
		t.Fatalf("runSessionEndWith = (%d, %q, %q)", code, out.String(), errOut.String())
	}
	if !slices.Contains(gotArgs, "--conversation") || !slices.Contains(gotArgs, "conv-9") {
		t.Fatalf("reap args missing --conversation conv-9: %v", gotArgs)
	}
}
