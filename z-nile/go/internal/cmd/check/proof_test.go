package check

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/proc"
	"znile/internal/proofcache"
	"znile/internal/store"
)

// TestCheckReusesItemCheckReceipt drives `zn check` through a miss (the check runs and a receipt is written), a hit
// (the check does not run), a tracker-only commit (still a hit), and a source change and a check.sh change (each a
// miss again): R0310 final-review-001 F4, the Go mirror's wiring of item-check receipts.
func TestCheckReusesItemCheckReceipt(t *testing.T) {
	t.Parallel()
	// affected: rokit.toml
	top, err := filepath.Abs("../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	rokit, err := os.ReadFile(filepath.Join(top, "rokit.toml"))
	if err != nil {
		t.Skipf("no rokit.toml at %s: the tool pins cannot resolve", top)
	}
	issue := ".trackers/z-nile/issues/active/c0001"
	ran := filepath.Join(t.TempDir(), "ran.log")
	check := "#!/usr/bin/env bash\necho ran >> \"$CHECK_LOG\"\nexit 0\n"
	c := gittest.NewCheckouts(t, map[string]string{
		"rokit.toml":           string(rokit),
		".gitignore":           ".cache/\n",
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n",
		"z-nile/lib/a.luau":    "--!strict\nreturn 1\n",
		issue + "/c0001.md":    "---\nid: c0001\ntype: chore\nslug: demo\nstatus: active\n---\n# c0001\n",
		issue + "/check.sh":    check,
	})
	// ZN_PROOF_CACHE is the outer gate's switch: a gate run with it off must not turn the hits below into misses
	env := gittest.Env(t, "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+filepath.Join(t.TempDir(), "proofs"), "CHECK_LOG="+ran, "ZN_LIVE=off")
	if real, herr := os.UserHomeDir(); herr == nil {
		for i, kv := range env {
			if strings.HasPrefix(kv, "PATH=") {
				env[i] = "PATH=" + filepath.Join(real, ".rokit", "bin") + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			}
		}
	}
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "rojo", "lune"} {
		cmd := exec.Command(tool, "--version")
		cmd.Dir, cmd.Env = c.Work, env
		if err := cmd.Run(); err != nil {
			t.Skipf("%s is not installed here (%v): no tool pins, so no receipt", tool, err)
		}
	}
	runs := func(t *testing.T) (int, string) {
		t.Helper()
		_ = os.Remove(ran)
		var out, errBuf bytes.Buffer
		if code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"}); code != 0 {
			t.Fatalf("zn check exit %d\n%s%s", code, out.String(), errBuf.String())
		}
		raw, _ := os.ReadFile(ran)
		return strings.Count(string(raw), "ran"), out.String()
	}

	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("the first check ran %d times and said %q: it is a miss", n, said)
	}
	if n, said := runs(t); n != 0 || !strings.Contains(said, "proof-cache: hit item-check c0001") {
		t.Fatalf("the second check ran %d times and said %q: it is a hit", n, said)
	}
	c.Commit(c.Work, "a tracker-only commit", map[string]string{issue + "/c0001.md": "---\nid: c0001\ntype: chore\nslug: demo\nstatus: active\n---\n# c0001\n\nmore notes\n"})
	if n, said := runs(t); n != 0 || !strings.Contains(said, "proof-cache: hit item-check c0001") {
		t.Fatalf("after a tracker-only commit the check ran %d times and said %q: it is still a hit", n, said)
	}
	c.Commit(c.Work, "a source change", map[string]string{"z-nile/lib/a.luau": "--!strict\nreturn 2\n"})
	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("after a source change the check ran %d times and said %q: it is a miss", n, said)
	}
	c.Commit(c.Work, "a check.sh change", map[string]string{issue + "/check.sh": check + "# changed\n"})
	if n, said := runs(t); n != 1 || strings.Contains(said, "proof-cache: hit") {
		t.Fatalf("after a check.sh change the check ran %d times and said %q: it is a miss", n, said)
	}
}

type waitSignalWriter struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	needle string
	seen   chan struct{}
	once   sync.Once
}

func (w *waitSignalWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if w.needle != "" && strings.Contains(w.buf.String(), w.needle) {
		w.once.Do(func() { close(w.seen) })
	}
	return n, err
}

func (w *waitSignalWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func setupSingleFlightProofFixture(t *testing.T, checkScript string, extraFiles map[string]string) (*gittest.Checkouts, []string, string) {
	t.Helper()
	// affected: rokit.toml
	top, err := filepath.Abs("../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	rokit, err := os.ReadFile(filepath.Join(top, "rokit.toml"))
	if err != nil {
		t.Skipf("no rokit.toml at %s: tool pins cannot resolve", top)
	}
	issue := ".trackers/z-nile/issues/active/c0001"
	files := map[string]string{
		"rokit.toml":           string(rokit),
		".gitignore":           ".cache/\n",
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n",
		"z-nile/lib/a.luau":    "--!strict\nreturn 1\n",
		issue + "/c0001.md":    "---\nid: c0001\ntype: chore\nslug: demo\nstatus: active\n---\n# c0001\n",
		issue + "/check.sh":    checkScript,
	}
	for k, v := range extraFiles {
		files[k] = v
	}
	c := gittest.NewCheckouts(t, files)
	proofDir := filepath.Join(t.TempDir(), "proofs")
	env := gittest.Env(t, "ZN_PROOF_CACHE=on", "ZN_PROOF_CACHE_DIR="+proofDir, "ZN_LIVE=off")
	if real, herr := os.UserHomeDir(); herr == nil {
		for i, kv := range env {
			if strings.HasPrefix(kv, "PATH=") {
				env[i] = "PATH=" + filepath.Join(real, ".rokit", "bin") + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			}
		}
	}
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "rojo", "lune"} {
		cmd := exec.Command(tool, "--version")
		cmd.Dir, cmd.Env = c.Work, env
		if err := cmd.Run(); err != nil {
			t.Skipf("%s is not installed here (%v): no tool pins, so no receipt", tool, err)
		}
	}
	return c, env, proofDir
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for marker file %s", path)
}

func TestCheckSingleFlightConcurrentWaitAndFailureRecovery(t *testing.T) {
	t.Parallel()

	t.Run("concurrent callers share one run and waiter prints waiting and hit lines", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		ranLog := filepath.Join(tmp, "ran.log")
		started := filepath.Join(tmp, "started")
		release := filepath.Join(tmp, "release")
		script := "#!/usr/bin/env bash\necho ran >> \"$CHECK_LOG\"\ntouch \"$CHECK_STARTED\"\ni=0\nwhile [[ ! -f \"$CHECK_RELEASE\" && $i -lt 500 ]]; do\n  sleep 0.02\n  i=$((i + 1))\ndone\n[[ -f \"$CHECK_RELEASE\" ]]\n"
		c, baseEnv, _ := setupSingleFlightProofFixture(t, script, nil)
		env := append(append([]string(nil), baseEnv...), "CHECK_LOG="+ranLog, "CHECK_STARTED="+started, "CHECK_RELEASE="+release)

		var out1, err1 bytes.Buffer
		code1Ch := make(chan int, 1)
		go func() {
			code1Ch <- Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: &out1, Stderr: &err1}, []string{"c0001"})
		}()

		waitForFile(t, started, 30*time.Second)

		w2 := &waitSignalWriter{needle: "proof-cache: waiting on in-flight item-check c0001", seen: make(chan struct{})}
		var err2 bytes.Buffer
		code2Ch := make(chan int, 1)
		go func() {
			code2Ch <- Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: w2, Stderr: &err2}, []string{"c0001"})
		}()

		select {
		case <-w2.seen:
		case <-time.After(30 * time.Second):
			_ = os.WriteFile(release, []byte("go"), 0o600)
			t.Fatalf("caller 2 did not emit waiting status line; stdout=%q stderr=%q", w2.String(), err2.String())
		}

		if err := os.WriteFile(release, []byte("go"), 0o600); err != nil {
			t.Fatal(err)
		}
		if code1 := <-code1Ch; code1 != 0 {
			t.Fatalf("caller 1 exit %d\n%s%s", code1, out1.String(), err1.String())
		}
		if code2 := <-code2Ch; code2 != 0 {
			t.Fatalf("caller 2 exit %d\n%s%s", code2, w2.String(), err2.String())
		}
		raw, err := os.ReadFile(ranLog)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(raw), "ran"); n != 1 {
			t.Fatalf("expected check.sh to run once, ran %d times", n)
		}
		if !strings.Contains(w2.String(), "proof-cache: hit item-check c0001") {
			t.Fatalf("caller 2 expected hit after wait, stdout=%q", w2.String())
		}
	})

	t.Run("failing run releases lease so next caller runs and succeeds", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		failOnce := filepath.Join(tmp, "fail-once")
		if err := os.WriteFile(failOnce, []byte("1"), 0o600); err != nil {
			t.Fatal(err)
		}
		script := "#!/usr/bin/env bash\nif [[ -f \"$FAIL_ONCE\" ]]; then\n  rm -f \"$FAIL_ONCE\"\n  exit 1\nfi\nexit 0\n"
		c, baseEnv, proofDir := setupSingleFlightProofFixture(t, script, nil)
		env := append(append([]string(nil), baseEnv...), "FAIL_ONCE="+failOnce)

		var out1, err1 bytes.Buffer
		if code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: &out1, Stderr: &err1}, []string{"c0001"}); code == 0 {
			t.Fatalf("expected first failing run to exit non-zero")
		}
		entries, _ := os.ReadDir(proofDir)
		for _, ent := range entries {
			if strings.HasSuffix(ent.Name(), ".running.lock") {
				t.Fatalf("failing run left active lease file behind: %s", ent.Name())
			}
		}
		var out2, err2 bytes.Buffer
		if code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: &out2, Stderr: &err2}, []string{"c0001"}); code != 0 {
			t.Fatalf("second run after failure exit %d\n%s%s", code, out2.String(), err2.String())
		}
	})

	t.Run("canceled context while waiting on live lease aborts without running check", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		ranLog := filepath.Join(tmp, "ran.log")
		script := "#!/usr/bin/env bash\necho ran >> \"$CHECK_LOG\"\nexit 0\n"
		c, baseEnv, proofDir := setupSingleFlightProofFixture(t, script, nil)
		env := append(append([]string(nil), baseEnv...), "CHECK_LOG="+ranLog)

		issueDir := ".trackers/z-nile/issues/active/c0001"
		inp, ok := proofcache.ComputeItemInput(context.Background(), c.Work, env, "c0001", "issue", issueDir, nil, nil)
		if !ok {
			t.Fatal("ComputeItemInput failed")
		}
		key, ok := proofcache.ItemCheckKey(inp)
		if !ok {
			t.Fatal("ItemCheckKey failed")
		}
		if err := os.MkdirAll(proofDir, 0o700); err != nil {
			t.Fatal(err)
		}
		sid, err := proc.StartID(os.Getpid())
		if err != nil {
			t.Skipf("proc.StartID unavailable: %v", err)
		}
		rawLease, err := proofcache.FormatLease(proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindItemCheck,
			PID:     os.Getpid(),
			StartID: sid,
			Token:   strings.Repeat("a", 32),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(proofcache.LeasePath(proofDir, key), rawLease, 0o600); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := &waitSignalWriter{needle: "proof-cache: waiting on in-flight item-check c0001", seen: make(chan struct{})}
		var errBuf bytes.Buffer
		type runRes struct {
			ok  bool
			err error
		}
		resCh := make(chan runRes, 1)
		go func() {
			okRun, runErr := deliveryutil.RunCheck(ctx, guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: w, Stderr: &errBuf}, store.Item{
				ID:    "c0001",
				Kind:  store.KindIssue,
				Dir:   issueDir,
				State: store.StateActive,
			}, nil)
			resCh <- runRes{ok: okRun, err: runErr}
		}()
		select {
		case <-w.seen:
			cancel()
		case <-time.After(30 * time.Second):
			cancel()
			t.Fatalf("RunCheck did not enter wait on live lease; stdout=%q stderr=%q", w.String(), errBuf.String())
		}
		got := <-resCh
		if got.ok || !errors.Is(got.err, context.Canceled) {
			t.Fatalf("expected (false, context.Canceled), got (%v, %v)", got.ok, got.err)
		}
		if _, statErr := os.Stat(ranLog); !os.IsNotExist(statErr) {
			t.Fatalf("canceled RunCheck must not execute check.sh uncached")
		}
	})
}

func TestPromoteCheckSingleFlightAndCancel(t *testing.T) {
	t.Parallel()

	issueDir := ".trackers/z-nile/issues/active/c0001"
	extra := map[string]string{
		issueDir + "/acceptance/smoke.spec.luau": "--!strict\n",
	}

	t.Run("waiter observes live lease and reuses promote-check receipt", func(t *testing.T) {
		t.Parallel()
		c, env, proofDir := setupSingleFlightProofFixture(t, "#!/usr/bin/env bash\nexit 0\n", extra)

		inp, ok := proofcache.ComputePromoteInput(context.Background(), c.Work, env, "c0001", "issue", issueDir, nil, nil)
		if !ok {
			t.Fatal("ComputePromoteInput failed")
		}
		key, ok := proofcache.PromoteCheckKey(inp)
		if !ok {
			t.Fatal("PromoteCheckKey failed")
		}
		if err := os.MkdirAll(proofDir, 0o700); err != nil {
			t.Fatal(err)
		}
		sid, err := proc.StartID(os.Getpid())
		if err != nil {
			t.Skipf("proc.StartID unavailable: %v", err)
		}
		rawLease, err := proofcache.FormatLease(proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindPromoteCheck,
			PID:     os.Getpid(),
			StartID: sid,
			Token:   strings.Repeat("b", 32),
		})
		if err != nil {
			t.Fatal(err)
		}
		leasePath := proofcache.LeasePath(proofDir, key)
		if err := os.WriteFile(leasePath, rawLease, 0o600); err != nil {
			t.Fatal(err)
		}

		w := &waitSignalWriter{needle: "proof-cache: waiting on in-flight promote-check c0001", seen: make(chan struct{})}
		var errBuf bytes.Buffer
		codeCh := make(chan int, 1)
		go func() {
			codeCh <- RunPromoteCheck(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: w, Stderr: &errBuf}, []string{"c0001"})
		}()

		select {
		case <-w.seen:
		case <-time.After(30 * time.Second):
			_ = os.Remove(leasePath)
			t.Fatalf("promote-check waiter did not emit waiting line; stdout=%q stderr=%q", w.String(), errBuf.String())
		}

		if !proofcache.WriteReceipt(proofDir, proofcache.Receipt{
			Version:  proofcache.Version,
			Key:      key,
			Kind:     proofcache.KindPromoteCheck,
			OK:       true,
			Head:     strings.Repeat("1", 40),
			BlastSHA: inp.BlastDigest,
		}) {
			t.Fatal("WriteReceipt failed")
		}
		if err := os.Remove(leasePath); err != nil {
			t.Fatal(err)
		}

		if code := <-codeCh; code != 0 {
			t.Fatalf("RunPromoteCheck exit %d\n%s%s", code, w.String(), errBuf.String())
		}
		if !strings.Contains(w.String(), "proof-cache: hit promote-check c0001") || !strings.Contains(w.String(), "promote-check OK") {
			t.Fatalf("expected hit and promote-check OK in stdout, got %q", w.String())
		}
	})

	t.Run("canceled context while waiting on live promote-check lease returns context.Canceled", func(t *testing.T) {
		t.Parallel()
		c, env, proofDir := setupSingleFlightProofFixture(t, "#!/usr/bin/env bash\nexit 0\n", extra)

		inp, ok := proofcache.ComputePromoteInput(context.Background(), c.Work, env, "c0001", "issue", issueDir, nil, nil)
		if !ok {
			t.Fatal("ComputePromoteInput failed")
		}
		key, ok := proofcache.PromoteCheckKey(inp)
		if !ok {
			t.Fatal("PromoteCheckKey failed")
		}
		if err := os.MkdirAll(proofDir, 0o700); err != nil {
			t.Fatal(err)
		}
		sid, err := proc.StartID(os.Getpid())
		if err != nil {
			t.Skipf("proc.StartID unavailable: %v", err)
		}
		rawLease, err := proofcache.FormatLease(proofcache.LeaseRecord{
			Version: proofcache.Version,
			Key:     key,
			Kind:    proofcache.KindPromoteCheck,
			PID:     os.Getpid(),
			StartID: sid,
			Token:   strings.Repeat("c", 32),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(proofcache.LeasePath(proofDir, key), rawLease, 0o600); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		w := &waitSignalWriter{needle: "proof-cache: waiting on in-flight promote-check c0001", seen: make(chan struct{})}
		var errBuf bytes.Buffer
		errCh := make(chan error, 1)
		go func() {
			errCh <- runPromoteCheck(ctx, guardutil.Env{RepoRoot: c.Work, Environ: env, Stdout: w, Stderr: &errBuf}, []string{"c0001"})
		}()
		select {
		case <-w.seen:
			cancel()
		case <-time.After(30 * time.Second):
			cancel()
			t.Fatalf("runPromoteCheck did not enter wait on live lease; stdout=%q stderr=%q", w.String(), errBuf.String())
		}
		if runErr := <-errCh; !errors.Is(runErr, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", runErr)
		}
	})
}
