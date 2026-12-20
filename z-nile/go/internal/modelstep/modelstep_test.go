package modelstep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

// fakeCLI writes an executable script as a CLI's binary and returns the folder it is in.
func fakeCLI(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, name)
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" != warm ] || exit 0\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	// macOS checks a new program at its first start, for seconds on a loaded machine: that start is not the one a limit is measured on.
	// Linux returns ETXTBSY when many tests exec a script in the moment after writing it; the kernel clears that once the writer is gone.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var warm error
	for attempt := 0; attempt < 8 && ctx.Err() == nil; attempt++ {
		warm = exec.CommandContext(ctx, bin, "warm").Run()
		if warm == nil || !errors.Is(warm, syscall.ETXTBSY) {
			break
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	if warm != nil {
		t.Fatal(warm)
	}
	return dir
}

func drive(t *testing.T, cli, runtime, script string, change func(*DriveRequest)) Driven {
	t.Helper()
	bin := fakeCLI(t, cli, script)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d := DriveRequest{
		Spec:     ModelSpec{CLI: cli, Runtime: runtime, Model: "m", Effort: "high", MaxTokens: 1000, MaxCalls: 3, MaxMinutes: 1},
		Settings: Settings{StallSeconds: 30, ToolSeconds: 30},
		Prompt:   "the prompt", Cwd: t.TempDir(), StateDir: t.TempDir(),
		Path: bin + ":/usr/bin:/bin", Env: []string{"HOME=" + t.TempDir(), "PATH=/nowhere", "ZN_CLI=other"},
	}
	if change != nil {
		change(&d)
	}
	return Drive(ctx, d)
}

const said = `echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":%d,"output_tokens":1},"content":[{"type":"text","text":"hi"}]}}'
`

func TestDriveAnswers(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "seen")
	script := fmt.Sprintf(`{ echo "$0 cli=$ZN_CLI max=$BASH_MAX_TIMEOUT_MS path=$PATH"; cat; } > %s
echo '{"type":"result","subtype":"success","result":"yes","usage":{"input_tokens":7,"cache_read_input_tokens":99,"output_tokens":3}}'
`, out)
	d := drive(t, "claude", "claude-cli", script, nil)
	if d.Outcome != "ok" || d.Model != "m-high" || d.Attempts[0].Tokens != 10 || !strings.Contains(d.Prose, `"yes"`) {
		t.Fatalf("drive = %+v", d)
	}
	if a := d.Attempts[0]; a.Wall == nil || a.CPU == nil || *a.Wall <= 0 {
		t.Fatalf("the try is not measured: %+v", a)
	}
	seen, _ := os.ReadFile(out)
	if !strings.Contains(string(seen), "cli=claude max=7200000 path=") || strings.Contains(string(seen), "/nowhere") {
		t.Fatalf("the CLI saw %q", seen)
	}
	d = drive(t, "claude", "claude-cli", "exit 0\n", func(d *DriveRequest) { d.Accept = func(string) bool { return false } })
	if d.Outcome != "failed" || d.Detail != "the answer was not in the required shape" {
		t.Fatalf("an unusable answer gave %+v", d)
	}
	d = drive(t, "other", "claude-cli", "exit 0\n", func(d *DriveRequest) { d.Path = "/nowhere" })
	if d.Outcome != "missing" || d.Detail != "claude is not installed (the other CLI)" {
		t.Fatalf("a missing CLI gave %+v", d)
	}
	started := filepath.Join(t.TempDir(), "started")
	d = drive(t, "claude", "claude-cli", "touch "+started+"\n", func(d *DriveRequest) {
		d.Guard = func(bin string) string { return "no: " + filepath.Base(bin) }
	})
	if _, err := os.Stat(started); d.Outcome != "failed" || d.Detail != "no: claude" || err == nil {
		t.Fatalf("a refused CLI gave %+v (started: %v)", d, err == nil)
	}
	d = drive(t, "claude", "claude-cli", "echo 'API error 429' >&2; exit 1\n", nil)
	if d.Outcome != "quota" || d.Detail != "claude is out of quota (API error 429)" {
		t.Fatalf("no quota gave %+v", d)
	}
}

func TestDriveStopsAtCap(t *testing.T) {
	t.Parallel()
	d := drive(t, "claude", "claude-cli", fmt.Sprintf(said, 1500)+"sleep 30\n", nil)
	if d.Outcome != "cap" || d.Detail != "passed max_tokens 1000 at 1501 tokens" || d.Attempts[0].Tokens != 1501 {
		t.Fatalf("past max_tokens: %+v", d)
	}
	call := `echo '{"type":"tool_call","subtype":"started","call_id":"c%d","model_call_id":"k%d"}'
`
	calls := ""
	for i := range 5 {
		calls += fmt.Sprintf(call, i, i)
	}
	d = drive(t, "agent", "cursor-cli", calls+"sleep 30\n", nil)
	if d.Outcome != "cap" || !strings.HasPrefix(d.Detail, "passed max_calls 3 at call ") {
		t.Fatalf("past max_calls: %+v", d)
	}
	d = drive(t, "agent", "cursor-cli", "echo 'not JSON'\nsleep 30\n", nil)
	if d.Outcome != "cap-unknown" || !strings.HasSuffix(d.Detail, "a line that is not JSON") {
		t.Fatalf("an unreadable stream: %+v", d)
	}
	r := &reader{req: &RunRequest{Cap: 10, MaxSeconds: 90, StallSeconds: 500}, acc: NewAcc()}
	if got, why := r.limit(91*time.Second, "/nowhere/stop"); got != "cap" || why != "passed max_minutes 1.5 of wall time" {
		t.Fatalf("past max_minutes: %s %s", got, why)
	}
	rq := &reader{req: &RunRequest{Cap: 10, StallSeconds: 500}, acc: &Acc{Quota: "five_hour"}}
	if got, why := rq.limit(time.Second, "/nowhere/stop"); got != "quota" || why != "five_hour" {
		t.Fatalf("quota event: %s %s", got, why)
	}
}

// The limits are seconds, not tenths: a loaded machine may take one only to start the CLI.
func TestDriveStalls(t *testing.T) {
	t.Parallel()
	short := func(d *DriveRequest) { d.Settings = Settings{StallSeconds: 3, ToolSeconds: 30} }
	t.Run("silent", func(t *testing.T) {
		t.Parallel()
		d := drive(t, "claude", "claude-cli", fmt.Sprintf(said, 5)+"sleep 30\n", short)
		if d.Outcome != "stalled" || d.Detail != "no output for 3 s" || d.Attempts[0].Tokens != 6 {
			t.Fatalf("a silent CLI: %+v", d)
		}
	})
	t.Run("running tool", func(t *testing.T) {
		t.Parallel()
		tool := `echo '{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}'
sleep 5
echo '{"type":"result","subtype":"success","result":"ok"}'
`
		if d := drive(t, "claude", "claude-cli", tool, short); d.Outcome != "ok" {
			t.Fatalf("a running tool counts under tool_seconds: %+v", d)
		}
	})
	t.Run("quota", func(t *testing.T) {
		t.Parallel()
		d := drive(t, "claude", "claude-cli", "echo 'retrying in 40 s' >&2\nsleep 30\n", short)
		if d.Outcome != "quota" || d.Detail != `claude is out of quota (waited for quota ("retrying in") with no output for 3 s)` {
			t.Fatalf("a CLI that waits for quota: %+v", d)
		}
	})
	t.Run("nested beat", func(t *testing.T) { // a nested step's fresh beat is this step's output
		t.Parallel()
		d := drive(t, "claude", "claude-cli", `for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16; do echo $i > "$BEAT"; sleep 0.3; done
echo '{"type":"result","subtype":"success","result":"ok"}'
`, func(d *DriveRequest) {
			d.Settings = Settings{StallSeconds: 3, ToolSeconds: 3}
			state := filepath.Join(d.StateDir, "1", "nested")
			if err := os.MkdirAll(state, 0o755); err != nil {
				t.Fatal(err)
			}
			d.Env = append(d.Env, "BEAT="+filepath.Join(state, "beat"))
		})
		if d.Outcome != "ok" {
			t.Fatalf("a step whose nested step beats: %+v", d)
		}
	})
}

func alive(t *testing.T, pidFile string) bool {
	t.Helper()
	text, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	if _, err := fmt.Sscan(string(text), &pid); err != nil {
		t.Fatal(err)
	}
	for range 400 {
		if errors.Is(proc.ProbePID(pid), syscall.ESRCH) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

func TestDriveKillsGroup(t *testing.T) {
	t.Parallel()
	child := filepath.Join(t.TempDir(), "child")
	// a child that ignores TERM, left behind by a CLI that ended well, and one under a CLI that is stopped
	leaves := fmt.Sprintf("sh -c 'trap \"\" TERM; echo $$ > %s; sleep 60' >/dev/null 2>&1 &\nwhile [ ! -s %s ]; do sleep 0.05; done\n", child, child)
	if d := drive(t, "claude", "claude-cli", leaves, nil); d.Outcome != "ok" || alive(t, child) {
		t.Fatalf("the CLI's child outlived it: %+v", d)
	}
	_ = os.Remove(child)
	d := drive(t, "claude", "claude-cli", leaves+fmt.Sprintf(said, 5000)+"trap '' TERM; sleep 60\n", nil)
	if d.Outcome != "cap" || alive(t, child) {
		t.Fatalf("the capped CLI's child outlived it: %+v", d)
	}
	var id Identity
	ad, _ := Get("claude-cli")
	state := t.TempDir()
	res := Run(context.Background(), RunRequest{
		Argv: []string{"sleep", "60"}, Env: []string{"PATH=/usr/bin:/bin"}, Cwd: state, Adapter: ad, Cap: 1,
		StallSeconds: 30, ToolSeconds: 30, StateDir: state,
		OnStart: func(got Identity) { id = got },
		OnTick:  func() { _ = os.WriteFile(filepath.Join(state, StopFile), nil, 0o644) },
	})
	if res.Outcome != "stopped" || res.Detail != "stopped by ./zn dispatch stop" {
		t.Fatalf("a stop marker gave %+v", res)
	}
	if id.PGID <= 1 || !errors.Is(proc.ProbeGroup(id.PGID), syscall.ESRCH) {
		t.Fatalf("group %d is still there", id.PGID)
	}
	for _, bad := range []int{-1, 0, 1} {
		called := false
		err := KillGroupWith(bad, time.Millisecond, func(target int, sig syscall.Signal) error {
			called = true
			return nil
		})
		if called || !errors.Is(err, proc.ErrInvalidTarget) {
			t.Fatalf("KillGroupWith(%d): called=%v err=%v, want false and ErrInvalidTarget", bad, called, err)
		}
	}
}

func TestDriveLock(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "run.lock")
	if LockHeld(path) || SameRun(Identity{PGID: 4242, LockFile: path}) {
		t.Fatal("a lock nobody took is held")
	}
	held, ok := HoldLock(path)
	if !ok {
		t.Fatal("the first holder was refused")
	}
	if _, ok := HoldLock(path); ok {
		t.Fatal("a second holder got the lock")
	}
	if !SameRun(Identity{PGID: 4242, LockFile: path}) || SameRun(Identity{PGID: 1, LockFile: path}) || SameRun(Identity{PGID: 4242}) {
		t.Fatal("SameRun does not follow the lock and the group id")
	}
	Release(held)
	if LockHeld(path) {
		t.Fatal("a lock outlived its holder")
	}
	// while a step runs it holds its run's lock, and a second step in the same folder is refused
	ad, _ := Get("claude-cli")
	state := t.TempDir()
	req := RunRequest{Argv: []string{"sleep", "0.5"}, Env: []string{"PATH=/usr/bin:/bin"}, Cwd: state, Adapter: ad, Cap: 1,
		StallSeconds: 30, ToolSeconds: 30, StateDir: state}
	seen, again := false, RunResult{}
	first := req
	first.OnStart = func(id Identity) { seen, again = SameRun(id), Run(context.Background(), req) }
	if res := Run(context.Background(), first); res.Outcome != "ok" || !seen {
		t.Fatalf("the running step: %+v, lock seen %v", res, seen)
	}
	if again.Outcome != "failed" || again.Detail != "the run is held" {
		t.Fatalf("a second step in the same folder: %+v", again)
	}
}

func feedAll(t *testing.T, runtime string, lines ...string) *Acc {
	t.Helper()
	a, err := Get(runtime)
	if err != nil {
		t.Fatal(err)
	}
	acc := NewAcc()
	for _, line := range lines {
		a.Feed(acc, line)
	}
	return acc
}

func TestAdaptersReadTheirStreams(t *testing.T) {
	t.Parallel()
	acc := feedAll(t, "claude-cli",
		`{"type":"system","session_id":"s1","message":"hello"}`,
		`{"type":"assistant","message":{"id":"a","usage":{"input_tokens":5,"cache_creation_input_tokens":2,"cache_read_input_tokens":900,"output_tokens":1},"content":[{"type":"tool_use","id":"t","name":"Bash","input":{"command":"ls  -l"}}]}}`,
		`{"type":"assistant","message":{"id":"a","usage":{"input_tokens":5,"output_tokens":9}}}`)
	if acc.Session != "s1" || acc.Live != 14 || !ToolRunning(acc) || acc.Progress != 2 {
		t.Fatalf("claude: %+v", acc)
	}
	acc = feedAll(t, "claude-cli", `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":1790000000}}`)
	if acc.Quota != "rate limit rejected (five_hour, resets 1790000000)" {
		t.Fatalf("claude's rejected limit: %q", acc.Quota)
	}
	acc = feedAll(t, "grok-cli", `{"type":"tool_call","toolCallId":"x","name":"read"}`, `{"type":"usage","usage":{"input_tokens":4,"output_tokens":2}}`,
		`{"type":"tool_call_update","toolCallId":"x","status":"completed"}`, `{"type":"end","sessionId":"g","usage":{"input_tokens":40,"output_tokens":2}}`)
	if Tokens(acc) != 42 || acc.Live != 6 || acc.Session != "g" || ToolRunning(acc) {
		t.Fatalf("grok: %+v", acc)
	}
	acc = feedAll(t, "agy-cli", `{"event":"init","conversation_id":"c"}`,
		`{"event":"step_update","step_update":{"step_index":3,"step_type":"tool","state":"ACTIVE","tool_name":"run","tool_info":{"parameters":{"CommandLine":"make"}}}}`)
	if acc.Session != "c" || acc.Note != "run make" || !acc.Open["step3"] {
		t.Fatalf("agy: %+v", acc)
	}
	if got, why := Finish(feedAll(t, "agy-cli", `{"event":"result","result":{"status":"ERROR","error":"RESOURCE_EXHAUSTED"}}`), true, "", "agy-cli"); got != "quota" || why != "RESOURCE_EXHAUSTED" {
		t.Fatalf("agy's error: %s %s", got, why)
	}
	turn := []string{`{"type":"thinking"}`, `{"type":"user"}`}
	acc = feedAll(t, "cursor-cli", append(append(append(turn, turn...), turn...), turn...)...)
	if acc.Calls != 4 || acc.Unknown != "3 turns with no model_call_id: max_calls can't be enforced" {
		t.Fatalf("agent without call ids: calls %d, unknown %q", acc.Calls, acc.Unknown)
	}
	if got, why := Finish(NewAcc(), false, "one\nthe last\n", "grok-cli"); got != "failed" || why != "the last" {
		t.Fatalf("a failed exit: %s %s", got, why)
	}
	if got, why := Finish(NewAcc(), true, "", "grok-cli"); got != "ok" || why != "no token count (grok-cli)" {
		t.Fatalf("an exit without a count: %s %s", got, why)
	}
	for text, want := range map[string]bool{"": true, "root agent id": true, "Root agent idle; waiting for 12": true,
		"root agent idle; waiting for 1 background ta": true, "root agent idle; waiting for quota": false, "waiting for": false} {
		if IsAgyBackgroundIdlePrefix(text) != want {
			t.Errorf("IsAgyBackgroundIdlePrefix(%q) = %v", text, !want)
		}
	}
}

func TestKimiCountsFromItsWireFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	wire := filepath.Join(root, "ws", "session_k1", "agents", "main")
	if err := os.MkdirAll(wire, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wire, "wire.jsonl"), []byte(`{"type":"usage.record","usage":{"inputOther":10,"inputCacheRead":500,"inputCacheCreation":3,"output":4}}
{"type":"other"}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	d := drive(t, "kimi", "kimi-cli", `echo '{"type":"session.resume_hint","session_id":"k1"}'`+"\n", func(d *DriveRequest) {
		d.Env = append(d.Env, "PICKMAN_KIMI_SESSIONS="+root)
	})
	if d.Outcome != "ok" || d.Attempts[0].Tokens != 17 {
		t.Fatalf("kimi: %+v", d)
	}
}

func TestCostMeteringAndNoDoubleCount(t *testing.T) {
	t.Parallel()
	// Verify RequestCostMetered flags.
	for rt, want := range map[string]bool{
		"claude-cli": true,
		"grok-cli":   true,
		"agy-cli":    true,
		"cursor-cli": false,
		"kimi-cli":   false,
	} {
		a, err := Get(rt)
		if err != nil || a.RequestCostMetered != want {
			t.Errorf("%s: RequestCostMetered=%v err=%v, want %v", rt, a.RequestCostMetered, err, want)
		}
	}

	pricing := Pricing{InputPerMTok: 10, CacheWritePerMTok: 20, CacheReadPerMTok: 1, OutputPerMTok: 50}
	acc := NewAcc()
	acc.Pricing = &pricing
	// Duplicate assistant content blocks for message m1 must count ONCE.
	claudeFeed(acc, `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100000,"cache_creation_input_tokens":50000,"cache_read_input_tokens":100000,"output_tokens":0}}}`)
	claudeFeed(acc, `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100000,"cache_creation_input_tokens":50000,"cache_read_input_tokens":100000,"output_tokens":0}}}`)
	// Expected: 0.1*10 + 0.05*20 + 0.1*1 = 1.0 + 1.0 + 0.1 = 2.10
	if got := acc.LiveCostUSD; got < 2.0999 || got > 2.1001 {
		t.Fatalf("claude m1 cost = %g, want 2.10 (no double-count)", got)
	}
	// Explicit negative/non-finite stream cost is ignored; higher valid total_cost_usd wins.
	claudeFeed(acc, `{"type":"result","subtype":"success","total_cost_usd":-5.0}`)
	if got := CostUSD(acc); got < 2.0999 || got > 2.1001 {
		t.Fatalf("negative stream cost corrupted CostUSD: %g", got)
	}
	claudeFeed(acc, `{"type":"result","subtype":"success","total_cost_usd":3.5}`)
	if got := CostUSD(acc); got < 3.4999 || got > 3.5001 {
		t.Fatalf("explicit stream total_cost_usd did not win: %g", got)
	}
}

func TestHardCapKillsInclusiveWithBudgetCap(t *testing.T) {
	t.Parallel()
	pricing := Pricing{InputPerMTok: 10}
	script := `echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100000,"output_tokens":0}}}'
sleep 5
`
	d := drive(t, "claude", "claude-cli", script, func(d *DriveRequest) {
		d.HardCapUSD = 1.0 // exact match: $1.00 >= $1.00 must kill immediately
		d.Pricing = &pricing
	})
	if d.Outcome != "budget-cap" {
		t.Fatalf("expected outcome budget-cap, got %+v", d)
	}
	if d.Attempts[0].CostUSD < 0.9999 {
		t.Fatalf("expected CostUSD >= 1.00, got %+v", d.Attempts[0])
	}
}
