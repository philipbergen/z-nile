package livecmd

import (
	"bufio"
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"znile/internal/live"
)

func TestFormatTermModes(t *testing.T) {
	t.Parallel()
	in := TermInput{CurrentDir: "/x/repo", AgentState: "working"}
	claim := &live.Claim{Unit: "R0243", Activity: "implement", Step: "R0243/1/f0526"}
	prog := &live.Progress{Session: "s", Unit: "R0001", Status: "working", Done: "Claim R0243", Now: "Implement f0526",
		Next: "Final review", DoneCount: 2, Total: 5}
	cases := []struct {
		name, mode string
		in         TermInput
		state      *SessionState
		want       string
	}{
		{"fallback default", "", TermInput{}, nil, "zn | idle"},
		{"fallback title", "title", in, nil, "repo — working"},
		{"fallback statusline", "statusline", in, &SessionState{}, "repo | working"},
		{"title progress and claim", "title", in, &SessionState{Claim: claim, Progress: prog},
			"[R0243 2/5] Implement f0526 — working"},
		{"statusline progress and claim", "statusline", in, &SessionState{Claim: claim, Progress: prog},
			"R0243 | working (2/5) | Done: Claim R0243 | Now: Implement f0526 | Next: Final review"},
		{"statusline without now takes the claim's activity", "statusline", in,
			&SessionState{Claim: claim, Progress: &live.Progress{Status: "working"}},
			"R0243 | working | Done: none | Now: implement | Next: —"},
		{"title no unit", "title", in, &SessionState{Progress: &live.Progress{Next: "n", DoneCount: 0, Total: 2}},
			"[0/2] n — working"},
		{"title without a total falls to the claim", "title", in, &SessionState{Claim: claim,
			Progress: &live.Progress{Now: "x"}}, "[R0243] implement R0243/1/f0526 — working"},
		{"title claim only", "title", in, &SessionState{Claim: claim}, "[R0243] implement R0243/1/f0526 — working"},
		{"statusline claim only", "statusline", in, &SessionState{Claim: claim},
			"R0243 | working | Now: implement (R0243/1/f0526)"},
		{"statusline empty progress", "statusline", in, &SessionState{Progress: &live.Progress{Skill: "z-work"}},
			"z-work | working | Done: none | Now: none | Next: —"},
		{"statusline done", "statusline", in, &SessionState{Progress: &live.Progress{Status: "done", DoneCount: 1, Total: 1}},
			"repo | done (1/1) | Done: none | Now: none | Next: none"},
		{"idle and unfinished waits", "statusline", TermInput{AgentState: "idle"},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "working", DoneCount: 1, Total: 2}},
			"u | waiting (1/2) | Done: none | Now: none | Next: —"},
		{"blocked stays blocked", "statusline", TermInput{AgentState: "idle"},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "blocked", DoneCount: 1, Total: 2}},
			"u | blocked (1/2) | Done: none | Now: none | Next: —"},
		{"title takes next before done", "title", in,
			&SessionState{Progress: &live.Progress{Done: "d", Next: "n", DoneCount: 1, Total: 2}}, "[1/2] n — working"},
		{"title of a finished run shows the last step done", "title", in,
			&SessionState{Progress: &live.Progress{Status: "done", Done: "d", DoneCount: 2, Total: 2}}, "[2/2] d — done"},
		{"the progress status beats another agent state", "statusline", TermInput{AgentState: "thinking"},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "working", DoneCount: 1, Total: 2}},
			"u | working (1/2) | Done: none | Now: none | Next: —"},
		{"idle with every step counted does not wait", "statusline", TermInput{AgentState: "idle"},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "working", DoneCount: 2, Total: 2}},
			"u | working (2/2) | Done: none | Now: none | Next: —"},
		{"a pending approval waits", "statusline", TermInput{AgentState: "working", ToolConfirmationPending: true},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "working", DoneCount: 1, Total: 2}},
			"u | waiting (1/2) | Done: none | Now: none | Next: —"},
		{"a pending approval waits with no steps to count", "statusline", TermInput{ToolConfirmationPending: true},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "working"}},
			"u | waiting | Done: none | Now: none | Next: —"},
		{"a pending approval waits without progress", "statusline",
			TermInput{AgentState: "working", ToolConfirmationPending: true}, nil, "zn | waiting"},
		{"a pending approval leaves blocked", "statusline", TermInput{ToolConfirmationPending: true},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "blocked", DoneCount: 1, Total: 2}},
			"u | blocked (1/2) | Done: none | Now: none | Next: —"},
		{"a pending approval leaves done", "statusline", TermInput{ToolConfirmationPending: true},
			&SessionState{Progress: &live.Progress{Unit: "u", Status: "done", DoneCount: 2, Total: 2}},
			"u | done (2/2) | Done: none | Now: none | Next: none"},
		{"control characters", "title", in, &SessionState{Progress: &live.Progress{Now: "a\r\nb\tc", Total: 1}},
			"[0/1] a  b c — working"},
	}
	for _, c := range cases {
		if got := FormatTerm(c.mode, c.in, c.state); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	long := &SessionState{Progress: &live.Progress{Unit: "u", Now: strings.Repeat("é", 400), Total: 1}}
	for mode, max := range map[string]int{"title": 72, "statusline": 160} {
		got := FormatTerm(mode, in, long)
		if n := utf8.RuneCountInString(got); n != max || !strings.HasSuffix(got, "...") {
			t.Errorf("%s: %d runes %q", mode, n, got)
		}
	}
}

func TestTermInputReadsThePendingApproval(t *testing.T) {
	t.Parallel()
	if !termInput([]byte(`{"tool_confirmation_pending":true}`)).ToolConfirmationPending {
		t.Error("true was not read")
	}
	for _, raw := range []string{`{}`, `{"tool_confirmation_pending":false}`, `{"tool_confirmation_pending":"true"}`} {
		if termInput([]byte(raw)).ToolConfirmationPending {
			t.Errorf("%s: read as pending", raw)
		}
	}
}

// serial: changes the process's environment (t.Setenv)
func TestTermNoAutoStartAndFallback(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("ZN_LIVE", "")
	t.Setenv("ZN_LIVE_DIR", state)
	t.Setenv("ZN_WORKER", "")
	run := func(args []string, stdin string) (int, string) {
		var out, errb bytes.Buffer
		code := RunLive(args, Options{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb})
		return code, out.String() + errb.String()
	}
	for _, stdin := range []string{
		`{"conversation_id":"c1","agent_state":"working","workspace":{"current_dir":"` + root + `"}}`,
		`{"conversationId":"c1","agent_state":"working","cwd":"` + root + `","model":{"id":"m"}}`,
	} {
		code, out := run([]string{"term", "--mode", "statusline"}, stdin)
		if code != ExitOK || out != filepath.Base(root)+" | working\n" {
			t.Fatalf("%d %q", code, out)
		}
	}
	for _, stdin := range []string{"", "not json", "[]"} {
		code, out := run([]string{"term"}, stdin)
		if code != ExitOK || strings.Count(out, "\n") != 1 {
			t.Fatalf("%q: %d %q", stdin, code, out)
		}
	}
	if code, _ := run([]string{"session", "--session", "c1"}, ""); code != ExitUnavailable {
		t.Fatalf("session with no daemon: %d", code)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("a read made the state directory: %v", err)
	}
	for _, args := range [][]string{{"term", "--mode", "bogus"}, {"session"}, {"progress"}} {
		if code, _ := run(args, ""); code != ExitUsage && code != ExitUnavailable {
			t.Fatalf("%v: %d", args, code)
		}
	}
	if code, out := run([]string{"term", "--mode", "bogus"}, ""); code != ExitUsage {
		t.Fatalf("bad mode: %d %q", code, out)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestRegisterAntigravitySessionEnv(t *testing.T) {
	for _, name := range sessionEnv {
		t.Setenv(name, "")
	}
	t.Setenv("ZN_WORKER", "w")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-1")
	o := &optsState{limit: limits{}, visited: map[string]bool{}}
	if got := o.request("register", "", "/d").Session; got != "conv-1" {
		t.Fatalf("session %q", got)
	}
	for _, op := range []string{"progress", "session"} {
		r := o.request(op, "", "/d")
		if r.Session != "" || r.Worker != "" {
			t.Fatalf("%s took %q %q from the environment", op, r.Session, r.Worker)
		}
	}
}

// fakeDaemon answers every request on a socket the state directory points at with reply; an empty reply never answers.
// socketDir is a short folder of the test's own temp folder (TMPDIR, which the spec runner's jail lets a test write;
// /tmp it does not), removed after the test. A socket path is limited to about 100 bytes: t.TempDir()'s names are too
// long for it, and only a TMPDIR too long even for this falls back to /tmp.
func socketDir(t *testing.T) string {
	t.Helper()
	base := os.TempDir()
	if strings.HasPrefix(base, "/private/var/") {
		base = strings.TrimPrefix(base, "/private")
	}
	if len(filepath.Join(base, "zt-0123456789", "s")) > 100 {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "zt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func fakeDaemon(t *testing.T, state, reply string) {
	t.Helper()
	sock := filepath.Join(socketDir(t), "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := os.WriteFile(filepath.Join(state, "socket"), []byte(sock+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	go func() { // owner: the test; ends when the listener is closed
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { c.Close() })
			if _, err := bufio.NewReader(c).ReadString('\n'); err == nil && reply != "" {
				c.Write([]byte(reply + "\n"))
				c.Close()
			}
		}
	}()
}

// serial: changes the process's environment (t.Setenv)
func TestTermAsksARunningDaemon(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZN_LIVE", "")
	t.Setenv("ZN_LIVE_DIR", state)
	payload := `{"conversation_id":"c1","agent_state":"working","cwd":"` + root + `"}`
	run := func() string {
		var out, errb bytes.Buffer
		if code := RunLive([]string{"term"}, Options{Stdin: strings.NewReader(payload), Stdout: &out, Stderr: &errb}); code != ExitOK {
			t.Fatalf("%d %s", code, errb.String())
		}
		return out.String()
	}
	fakeDaemon(t, state, `{"ok":true,"seq":1,"progress":{"session":"c1","unit":"R0243","status":"working","now":"x","done_count":1,"total":2}}`)
	if got := run(); got != "R0243 | working (1/2) | Done: none | Now: x | Next: —\n" {
		t.Fatalf("answered: %q", got)
	}
	folder := filepath.Base(root) + " | working\n"
	t.Setenv("ZN_LIVE", "off")
	if got := run(); got != folder {
		t.Fatalf("ZN_LIVE=off: %q", got)
	}
	t.Setenv("ZN_LIVE", "")
	fakeDaemon(t, state, "")
	start := time.Now()
	if got := run(); got != folder {
		t.Fatalf("a silent daemon: %q", got)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("a silent daemon was waited for %v", d)
	}
	// a socket nobody answers on while a daemon holds the lock is dialled again and again: term gives up at its own budget
	stale := socketDir(t)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(stale, "s"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	ln.Close()
	if err := os.WriteFile(filepath.Join(state, "socket"), []byte(filepath.Join(stale, "s")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(state, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	if got := run(); got != folder {
		t.Fatalf("a dead socket: %q", got)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("a dead socket was waited for %v", d)
	}
	// with the state directory there, a session op without --session is a usage refusal, not "unavailable"
	var out, errb bytes.Buffer
	if code := RunLive([]string{"session"}, Options{Stdout: &out, Stderr: &errb}); code != ExitUsage {
		t.Fatalf("session without --session: %d %s", code, errb.String())
	}
}
