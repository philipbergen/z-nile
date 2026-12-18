package wire_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/wire"
)

// startPool serves a pool-exec stub on a socket in a short temp dir; chal names the challenge folder ("" turns it off).
func startPool(t *testing.T, chal string, exec func(context.Context, live.PoolRequest, func(string, []byte) error) (live.Reply, error)) string {
	t.Helper()
	sock := filepath.Join(shortDir(t), "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv := &wire.Server{Core: live.New(live.Config{Host: "h"}), Dir: stateDir, Shutdown: cancel, PID: os.Getpid(),
		PoolExec: exec, PoolChallengeDir: chal,
		PoolDrain: func(string, string) live.Reply { return live.Reply{"ok": true, "drained": 0} }}
	done := make(chan struct{})
	go func() { srv.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("Serve did not return")
		}
	})
	return sock
}

func poolReq(op string) []byte {
	b, _ := json.Marshal(live.Request{Op: op, Dir: stateDir, Proto: live.Proto,
		Pool: &live.PoolRequest{Kind: "signal", Command: []string{"go", "test"}}})
	return append(b, '\n')
}

func readLine(t *testing.T, br *bufio.Reader) map[string]any {
	t.Helper()
	line, err := br.ReadBytes('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("not JSON: %q", line)
	}
	return m
}

// final-review-001 F2: a caller that does not create the file the daemon names (a write-jailed one cannot) is refused
// before anything runs, for pool-exec and pool-drain alike; one that creates it is accepted.
// serial: swaps the package-level ioTimeout (wire.SetIOTimeout)
func TestPoolChallengeGatesExecAndDrain(t *testing.T) {
	defer wire.SetIOTimeout(300 * time.Millisecond)()
	chal := filepath.Join(shortDir(t), "zl.chal")
	if err := os.Mkdir(chal, 0o700); err != nil {
		t.Fatal(err)
	}
	var ran atomic.Int32
	sock := startPool(t, chal, func(context.Context, live.PoolRequest, func(string, []byte) error) (live.Reply, error) {
		ran.Add(1)
		return live.Reply{"ok": true, "exit_code": 0}, nil
	})
	for _, op := range []string{"pool-exec", "pool-drain"} {
		c, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Write(poolReq(op))
		br := bufio.NewReader(c)
		ch := readLine(t, br)
		path, _ := ch["challenge"].(string)
		if !strings.HasPrefix(path, chal+"/") {
			t.Fatalf("%s: first line is not a challenge in %s: %v", op, chal, ch)
		}
		rep := readLine(t, br)
		if rep["ok"] != false || rep["refused"] != "unavailable" || !strings.Contains(rep["why"].(string), "challenge") {
			t.Fatalf("%s: unanswered challenge not refused: %v", op, rep)
		}
		c.Close()
	}
	if ran.Load() != 0 {
		t.Fatalf("pool-exec ran %d times without an answered challenge", ran.Load())
	}

	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write(poolReq("pool-exec"))
	br := bufio.NewReader(c)
	path, _ := readLine(t, br)["challenge"].(string)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if acc := readLine(t, br); acc["accepted"] != true {
		t.Fatalf("answered challenge not accepted: %v", acc)
	}
	if rep := readLine(t, br); rep["ok"] != true || ran.Load() != 1 {
		t.Fatalf("answered pool-exec did not run: %v ran=%d", rep, ran.Load())
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("challenge file %s left behind: %v", path, err)
	}
}

// final-review-001 F5: a reader that pauses longer than the write limit still gets every byte and the child's exit code.
// serial: swaps the package-level ioTimeout (wire.SetIOTimeout)
func TestPoolStreamSurvivesStalledReader(t *testing.T) {
	defer wire.SetIOTimeout(100 * time.Millisecond)()
	chunk := strings.Repeat("x", 64<<10)
	const chunks = 64 // 4 MiB: far more than a socket buffer holds
	sock := startPool(t, "", func(ctx context.Context, _ live.PoolRequest, out func(string, []byte) error) (live.Reply, error) {
		for i := 0; i < chunks; i++ {
			if err := out("stdout", []byte(chunk)); err != nil {
				return live.Reply{"ok": true, "exit_code": 137}, nil
			}
		}
		return live.Reply{"ok": true, "exit_code": 7}, nil
	})
	c, err := wire.Dial(sock, "")
	if err != nil {
		t.Fatal(err)
	}
	r := live.Request{Op: "pool-exec", Dir: stateDir, Proto: live.Proto, Pool: &live.PoolRequest{Kind: "signal"}}
	got := 0
	first := true
	res, err := wire.Call(c, r, wire.Patience(r), func(line []byte) error {
		if first {
			first = false
			time.Sleep(500 * time.Millisecond) // five times the write limit
		}
		var m struct {
			DataB64 string `json:"data_b64"`
		}
		_ = json.Unmarshal(line, &m)
		got += len(m.DataB64)
		return nil
	})
	if err != nil || res.Reply["exit_code"] != float64(7) {
		t.Fatalf("stalled reader lost the run: err=%v reply=%v", err, res.Reply)
	}
	if want := chunks * ((len(chunk) + 2) / 3 * 4); got != want {
		t.Fatalf("stalled reader got %d base64 bytes, want %d", got, want)
	}
}

// final-review-001 F6: a pool-exec's limit is the caller's, not clamped; none means no read deadline at all.
func TestPoolTimeoutIsTheCallers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		timeout float64
		want    time.Duration
	}{{0, 0}, {-1, 0}, {7200, 7200*time.Second + 5*time.Second}, {2, 7 * time.Second}} {
		if got := wire.Patience(live.Request{Op: "pool-exec", Timeout: tc.timeout}); got != tc.want {
			t.Fatalf("Patience(timeout %v) = %v, want %v", tc.timeout, got, tc.want)
		}
	}
	sock := startPool(t, "", func(ctx context.Context, _ live.PoolRequest, _ func(string, []byte) error) (live.Reply, error) {
		dl, ok := ctx.Deadline()
		return live.Reply{"ok": true, "has_deadline": ok, "left": time.Until(dl).Seconds()}, nil
	})
	for _, tc := range []struct {
		timeout float64
		has     bool
	}{{0, false}, {7200, true}} {
		c, err := wire.Dial(sock, "")
		if err != nil {
			t.Fatal(err)
		}
		r := live.Request{Op: "pool-exec", Dir: stateDir, Proto: live.Proto, Timeout: tc.timeout, Pool: &live.PoolRequest{}}
		res, err := wire.Call(c, r, 5*time.Second, nil)
		if err != nil || res.Reply["has_deadline"] != tc.has {
			t.Fatalf("timeout %v: %v %v", tc.timeout, res.Reply, err)
		}
		if tc.has && res.Reply["left"].(float64) < 7000 {
			t.Fatalf("timeout 7200 was clamped: %v", res.Reply)
		}
	}
}
