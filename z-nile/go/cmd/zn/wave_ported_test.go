package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/live"
)

// portedFake runs a ported command in dir. starts counts the programs zn replaced itself with, which is none for a Go
// command.
func portedFake(t *testing.T, dir string, env ...string) (f *fake, starts *int) {
	t.Helper()
	f, starts = newFake(t, false), new(int)
	f.d.cwd = func() (string, error) { return dir, nil }
	f.d.env = append(f.d.env, append([]string{"ZN_LIVE=off"}, env...)...)
	f.d.replaceWith = func(path string, argv, env []string) error {
		*starts++
		f.execs = append(f.execs, execCall{path, argv, env})
		return nil
	}
	return f, starts
}

type portedCall struct {
	args []string
	code int
	err  string // what stderr holds
}

// checkNative runs each call in repo: in Go, with its name in the spec trace; a trace that is no trace folder is refused first.
func checkNative(t *testing.T, repo string, calls []portedCall) {
	t.Helper()
	trace := filepath.Join(resolved(t), ".cache", "spec-trace", "ported")
	if err := os.MkdirAll(trace, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		f, starts := portedFake(t, repo, "ZN_SPEC_TRACE="+trace)
		if code := run(c.args, f.d); code != c.code || *starts != 0 || !strings.Contains(f.errOut.String(), c.err) {
			t.Errorf("%v: exit %d, want %d; %d engines; stderr %q, want %q", c.args, code, c.code, *starts, f.errOut.String(), c.err)
		}
		if _, err := os.Stat(filepath.Join(trace, c.args[0])); err != nil {
			t.Errorf("%v left no spec trace: %v", c.args, err)
		}
		f, starts = portedFake(t, repo, "ZN_SPEC_TRACE=/tmp/no-trace-folder")
		if code := run(c.args, f.d); code != 2 || *starts != 0 || !strings.Contains(f.errOut.String(), "ZN_SPEC_TRACE") {
			t.Errorf("%v with a bad spec trace: exit %d, stderr %q", c.args, code, f.errOut.String())
		}
	}
}

// TestPortedCPULimit: every ported command runs under the engine's CPU limit, ZN_ENGINE_CPU seconds or 1800. guard-bash alone does not: the hook
// that calls it sets its own.
func TestPortedCPULimit(t *testing.T) {
	t.Parallel()
	repo, seen := setupWaveCRepo(t), 0
	for _, wave := range []map[string]waveCommand{waveB3, waveB4, waveD1, waveD2, waveD4} {
		for name, c := range wave {
			for limit, env := range map[uint64][]string{1800: nil, 420: {"ZN_ENGINE_CPU=420"}} {
				f, _ := portedFake(t, repo, env...)
				var lowered []uint64
				f.d.lowerCPU = func(to uint64) { lowered = append(lowered, to) }
				ran := false
				c.run = func(context.Context, guardutil.Env, []string) int { ran = true; return 0 }
				runWave(name, nil, c, f.d)
				want := []uint64{limit}
				if name == "guard-bash" {
					want = nil
				}
				if !ran || !slices.Equal(lowered, want) {
					t.Errorf("%s: ran %v, limit lowered to %v, want %v", name, ran, lowered, want)
				}
			}
			seen++
		}
	}
	if seen < 24 {
		t.Errorf("only %d ported commands", seen)
	}
}

// TestPortedWorkerLiveBeat pins that every command with beat: true sends a live worker heartbeat when ZN_LIVE is not off
// and ZN_WORKER is set, and commands with beat: false send none.
func TestPortedWorkerLiveBeat(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	liveDir := resolved(t)
	sockDir, err := os.MkdirTemp("", "znbeat-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "s")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(liveDir, "socket"), []byte(sockPath+"\n"), 0o600); err != nil {
		_ = ln.Close()
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []live.Request
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			br := bufio.NewReader(conn)
			if line, err := br.ReadBytes('\n'); err == nil {
				var req live.Request
				if json.Unmarshal(line, &req) == nil {
					mu.Lock()
					got = append(got, req)
					mu.Unlock()
				}
			}
			_, _ = conn.Write([]byte(`{"ok":true}` + "\n"))
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	wantBeat := map[string]bool{
		"approve": true, "land": true, "publish": true, "sync": true,
		"renumber": true, "compact": true, "remap": true, "migrate": true, "board": true,
		"idea": true, "pdi": true, "watch-bootstrap": true, "watch-kick": true, "watch-net": true,
		"dispatch": true, "eval": true,
	}
	for _, wave := range []map[string]waveCommand{waveB3, waveB4, waveD1, waveD2, waveD4} {
		for name, c := range wave {
			mu.Lock()
			got = nil
			mu.Unlock()
			f := newFake(t, false)
			f.d.cwd = func() (string, error) { return repo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=", "ZN_LIVE_DIR="+liveDir, "ZN_WORKER=w1")
			c.run = func(context.Context, guardutil.Env, []string) int { return 0 }
			runWave(name, nil, c, f.d)
			mu.Lock()
			reqs := append([]live.Request(nil), got...)
			mu.Unlock()
			if wantBeat[name] {
				if len(reqs) != 1 || reqs[0].Op != "beat" || reqs[0].Worker != "w1" {
					t.Errorf("%s: beats = %+v, want 1 beat for w1", name, reqs)
				}
			} else if len(reqs) != 0 {
				t.Errorf("%s: beats = %+v, want none", name, reqs)
			}
		}
	}
}

// checkRepoGuard runs each call in a bare repository and with another repository's GIT_DIR: refused before the command, unless free.
func checkRepoGuard(t *testing.T, calls [][]string, free bool) {
	t.Helper()
	bare, repo, other := filepath.Join(resolved(t), "bare"), setupWaveCRepo(t), setupWaveCRepo(t)
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, bare, "init", "-q", "--bare", "-b", "main")
	for _, args := range calls {
		for where, f := range map[string]*fake{
			"a bare repository": first(portedFake(t, bare)),
			"a foreign GIT_DIR": first(portedFake(t, repo, "GIT_DIR="+filepath.Join(other, ".git"))),
		} {
			code := run(args, f.d)
			if refused := strings.Contains(f.errOut.String(), "refusing to run:"); refused == free || refused && code != 1 {
				t.Errorf("%v in %s: exit %d, refused %v, stderr %q", args, where, code, refused, f.errOut.String())
			}
		}
	}
}

func first(f *fake, _ *int) *fake { return f }

// checkHostRefusal runs each command in a repository z-nile was installed into, and in one that has nothing of it: none works there, in a
// standalone zn or a checkout's.
func checkHostRefusal(t *testing.T, names []string) {
	t.Helper()
	plain := resolved(t)
	gitOut(t, plain, "init", "-q", "-b", "main")
	for i := range 4 {
		embedded, inPlain := i%2 == 1, i > 1
		f, _, _ := initedHost(t)
		if inPlain {
			f.d.cwd = func() (string, error) { return plain, nil }
		}
		standalone := embedded
		f.d.hasAssets = func() bool { return standalone }
		starts := len(f.execs)
		for _, name := range names {
			f.out.Reset()
			f.errOut.Reset()
			if code := run([]string{name}, f.d); code != exitRefused || len(f.execs) != starts || !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
				t.Errorf("%s, standalone %v, plain %v: exit %d, execs %v, stderr %q", name, embedded, inPlain, code, f.execs, f.errOut.String())
			}
			if inPlain { // a wrong spec trace is told first, wherever the command runs
				d := f.d
				d.env = append([]string{"ZN_SPEC_TRACE=/nonexistent/trace"}, f.d.env...)
				if code := run([]string{name}, d); code != 2 {
					t.Errorf("%s with a wrong spec trace: exit %d", name, code)
				}
			}
		}
	}
}

// checkExtracts runs each call in a standalone zn and fails it when it unpacked anything: no command's job needs Lune
// any more (c0524), and only app and live unpack the app's two files.
func checkExtracts(t *testing.T, repo string, calls [][]string) {
	t.Helper()
	for _, args := range calls {
		cache := filepath.Join(resolved(t), "cache")
		f, starts := portedFake(t, repo, "ZN_CACHE="+cache)
		f.d.hasAssets = func() bool { return true }
		run(args, f.d)
		if _, err := os.Stat(filepath.Join(cache, "zn")); err == nil || *starts != 0 {
			t.Errorf("%v: unpacked %v; %d programs started (%s)", args, err == nil, *starts, f.errOut.String())
		}
	}
}

// write makes a file and the folders above it.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
