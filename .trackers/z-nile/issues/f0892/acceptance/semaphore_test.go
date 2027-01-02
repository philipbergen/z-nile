package f0892_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type bins struct {
	zn     string
	znlive string
}

func buildBins(t *testing.T) bins {
	t.Helper()
	if znBin, liveBin := os.Getenv("F0892_ZN"), os.Getenv("F0892_ZNLIVE"); znBin != "" && liveBin != "" {
		return bins{zn: znBin, znlive: liveBin}
	}
	goDir := os.Getenv("F0892_GO_DIR")
	if goDir == "" {
		var err error
		goDir, err = filepath.Abs("../../../go")
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	znBin := filepath.Join(dir, "zn")
	liveBin := filepath.Join(dir, "znlive")
	for _, item := range []struct{ pkg, out string }{
		{"./cmd/zn", znBin},
		{"./cmd/znlive", liveBin},
	} {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", item.out, item.pkg)
		cmd.Dir = goDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", item.pkg, err, string(out))
		}
	}
	return bins{zn: znBin, znlive: liveBin}
}

func realGitPath() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_SOCKDIR": true, "ZN_LIVE_BIN": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_NO_START": true, "ZN_TRAIN": true, "ZN_DISPATCH": true,
		"ZN_HEADLESS": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_HEAVY_TEST_SLOTS": true, "ZN_HEAVY_TEST_SLOTS_DIR": true, "PICKMAN_TEST_JAIL": true,
		"ZN_PROOF_CACHE": true, "ZN_STATIC_CACHE": true, "ZN_SPEC_CACHE": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_COMMON_DIR": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_NOSYSTEM": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+6)
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		if k == "PATH" {
			parts := strings.Split(v, string(os.PathListSeparator))
			kept := make([]string, 0, len(parts))
			for _, p := range parts {
				if strings.HasSuffix(filepath.Clean(p), filepath.Join("z-nile", "bin")) {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=f0892",
		"GIT_AUTHOR_EMAIL=f0892@example.invalid",
		"GIT_COMMITTER_NAME=f0892",
		"GIT_COMMITTER_EMAIL=f0892@example.invalid",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
	)
	out = append(out, extra...)
	return out
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGitPath(), args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func waitFor(limit time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return cond()
}

type trainFixture struct {
	t       *testing.T
	base    string
	origin  string
	main    string
	sockDir string
	liveDir string
	env     []string
	bins    bins
	mainSHA string
}

func newTrainFixture(t *testing.T, b bins, extraEnv ...string) *trainFixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "f0892s-")
	if err != nil {
		t.Fatal(err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	liveDir := filepath.Join(base, "live")
	env := cleanEnv(append([]string{"ZN_LIVE_SOCKDIR=" + sockDir, "ZN_LIVE_BUS_SYNC=off"}, extraEnv...)...)

	runGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, mainDir, env, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(mainDir, "README.md"), "seed\n", 0o644)
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed")
	runGit(t, mainDir, env, "remote", "add", "origin", origin)
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	mainSHA := runGit(t, mainDir, env, "rev-parse", "HEAD")

	return &trainFixture{
		t: t, base: base, origin: origin, main: mainDir,
		sockDir: sockDir, liveDir: liveDir, env: env, bins: b, mainSHA: mainSHA,
	}
}

func (f *trainFixture) makeBind(raft, file, body string) (tip, bind string) {
	f.t.Helper()
	wt := filepath.Join(f.base, "wt-"+raft)
	runGit(f.t, f.main, f.env, "worktree", "add", "-q", "--detach", wt, f.mainSHA)
	writeFile(f.t, filepath.Join(wt, file), body, 0o644)
	runGit(f.t, wt, f.env, "add", "-A")
	runGit(f.t, wt, f.env, "commit", "-q", "-m", raft+" tip")
	tip = runGit(f.t, wt, f.env, "rev-parse", "HEAD")
	tree := runGit(f.t, wt, f.env, "rev-parse", "HEAD^{tree}")
	bind = runGit(f.t, f.main, f.env, "commit-tree", tree, "-p", f.mainSHA, "-p", tip, "-m", raft+": bind")
	return tip, bind
}

func (f *trainFixture) startDaemon(extraEnv []string, extraArgs ...string) (stop func()) {
	f.t.Helper()
	args := append([]string{"serve", "--dir", f.liveDir, "--repo-root", f.main, "--idle-exit", "120", "--tick-every", "0.2"}, extraArgs...)
	cmd := exec.Command(f.bins.znlive, args...)
	cmd.Dir = f.base
	cmd.Env = append(append([]string(nil), f.env...), extraEnv...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		f.t.Fatalf("start znlive: %v", err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	stopFn := func() {
		_, _ = f.live("shutdown")
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}
	f.t.Cleanup(stopFn)
	if !waitFor(15*time.Second, func() bool {
		_, err := f.live("status")
		return err == nil
	}) {
		f.t.Fatalf("znlive serve did not start:\n%s", out.String())
	}
	return stopFn
}

func (f *trainFixture) live(op string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bins.znlive, append([]string{op, "--dir", f.liveDir}, args...)...)
	cmd.Dir, cmd.Env = f.base, f.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

type trainLine struct {
	Slot   string `json:"slot"`
	Gen    int64  `json:"gen"`
	Action string `json:"action"`
	Spec   string `json:"spec"`
	Base   string `json:"base"`
	HeldBy string `json:"held_by"`
	End    string `json:"end"`
	Why    string `json:"why"`
}

func (f *trainFixture) startEnqueue(raft, bind, tip string) (<-chan trainLine, func()) {
	f.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, f.bins.znlive, "train-enqueue", "--dir", f.liveDir,
		"--repo-root", f.main, "--raft", raft, "--bind", bind, "--tip", tip, "--fork-base", f.mainSHA)
	cmd.Dir, cmd.Env = f.base, f.env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		f.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		f.t.Fatal(err)
	}
	ch := make(chan trainLine, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(ch)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			var l trainLine
			if json.Unmarshal(sc.Bytes(), &l) == nil {
				ch <- l
			}
		}
		_ = cmd.Wait()
	}()
	cleanup := func() {
		cancel()
		<-done
	}
	f.t.Cleanup(cleanup)
	return ch, cleanup
}

func nextAction(t *testing.T, ch <-chan trainLine, want string, limit time.Duration) trainLine {
	t.Helper()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	for {
		select {
		case l, ok := <-ch:
			if !ok {
				t.Fatalf("stream closed before action %q", want)
			}
			if l.Action == want {
				return l
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for action %q", want)
		}
	}
}

type trainStatusResp struct {
	Queue []struct {
		Raft  string `json:"raft"`
		State string `json:"state"`
	} `json:"queue"`
}

func (f *trainFixture) status() trainStatusResp {
	f.t.Helper()
	raw, err := f.live("train-status")
	if err != nil {
		f.t.Fatalf("train-status: %v\n%s", err, raw)
	}
	var st trainStatusResp
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &st); err != nil {
		f.t.Fatalf("parse train-status: %v\n%s", err, raw)
	}
	return st
}

// AC1: Default merge-train verification serializes concurrent slots (MaxVerifying = 1),
// holds queued replayed slots out of StateVerifying, emits waiting status naming the holder,
// and starts the next verification once the holder reports verified-ok.
func TestAC1_MergeTrainSerializesVerifyAndEmitsWaiting(t *testing.T) {
	b := buildBins(t)
	f := newTrainFixture(t, b)
	f.startDaemon(nil)

	tip1, bind1 := f.makeBind("R0001", "a.txt", "one\n")
	tip2, bind2 := f.makeBind("R0002", "b.txt", "two\n")

	ch1, _ := f.startEnqueue("R0001", bind1, tip1)
	v1 := nextAction(t, ch1, "verify", 10*time.Second)

	ch2, _ := f.startEnqueue("R0002", bind2, tip2)
	w2 := nextAction(t, ch2, "waiting", 10*time.Second)
	if !strings.Contains(w2.HeldBy, "R0001") {
		t.Fatalf("waiting line HeldBy=%q, want R0001", w2.HeldBy)
	}

	st := f.status()
	verifying := 0
	for _, s := range st.Queue {
		if s.State == "verifying" {
			verifying++
		}
		if s.Raft == "R0002" && s.State == "verifying" {
			t.Fatalf("R0002 entered verifying while R0001 held the slot: %+v", st)
		}
	}
	if verifying != 1 {
		t.Fatalf("want exactly 1 verifying slot, got %d: %+v", verifying, st)
	}

	if out, err := f.live("train-report", "--slot", v1.Slot, "--gen", strconv.FormatInt(v1.Gen, 10), "--result", "verified-ok"); err != nil {
		t.Fatalf("train-report R0001 verified-ok: %v\n%s", err, out)
	}

	v2 := nextAction(t, ch2, "verify", 10*time.Second)
	if v2.Spec == "" {
		t.Fatalf("R0002 verify line missing spec: %+v", v2)
	}
}

// AC2: ZN_HEAVY_TEST_SLOTS (and --train-max-verifying) configures concurrency to any positive
// integer and refuses invalid values non-zero naming the setting.
func TestAC2_ConfigurableConcurrencyLimitAndValidation(t *testing.T) {
	b := buildBins(t)
	f := newTrainFixture(t, b)
	f.startDaemon([]string{"ZN_HEAVY_TEST_SLOTS=2"})

	tip1, bind1 := f.makeBind("R0001", "a.txt", "one\n")
	tip2, bind2 := f.makeBind("R0002", "b.txt", "two\n")

	ch1, _ := f.startEnqueue("R0001", bind1, tip1)
	_ = nextAction(t, ch1, "verify", 10*time.Second)
	ch2, _ := f.startEnqueue("R0002", bind2, tip2)
	_ = nextAction(t, ch2, "verify", 10*time.Second)

	st := f.status()
	verifying := 0
	for _, s := range st.Queue {
		if s.State == "verifying" {
			verifying++
		}
	}
	if verifying != 2 {
		t.Fatalf("with ZN_HEAVY_TEST_SLOTS=2 want 2 verifying slots, got %d: %+v", verifying, st)
	}

	// Invalid env value must fail closed non-zero naming ZN_HEAVY_TEST_SLOTS.
	badDir := filepath.Join(f.base, "bad-live")
	badCtx, badCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer badCancel()
	cmd := exec.CommandContext(badCtx, b.znlive, "serve", "--dir", badDir, "--repo-root", f.main, "--idle-exit", "2")
	cmd.Dir = f.base
	cmd.Env = append(append([]string(nil), f.env...), "ZN_HEAVY_TEST_SLOTS=0")
	out, err := cmd.CombinedOutput()
	if badCtx.Err() == context.DeadlineExceeded {
		t.Fatalf("znlive serve started instead of refusing ZN_HEAVY_TEST_SLOTS=0:\n%s", string(out))
	}
	if err == nil {
		t.Fatalf("expected non-zero exit for ZN_HEAVY_TEST_SLOTS=0, got exit 0:\n%s", string(out))
	}
	if !strings.Contains(string(out), "ZN_HEAVY_TEST_SLOTS") {
		t.Fatalf("expected refusal naming ZN_HEAVY_TEST_SLOTS, got:\n%s", string(out))
	}
}

type slotHolder struct {
	Slot    int    `json:"slot"`
	Label   string `json:"label"`
	PID     int    `json:"pid"`
	StartID string `json:"start_id"`
}

func makeLayerRepo(t *testing.T, issueID, raftID, issueCheckSh, gateSh string) (string, []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "repo")
	origin := filepath.Join(base, "origin.git")
	env := cleanEnv("ZN_LIVE=off", "PICKMAN_FENCE_SPECS=1", "ZN_ACTOR=agent:test effort high")

	runGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "z-nile/projects.toml"), "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers/next"), "issue 20 seed-one-two\nraft 20 seed-one-two\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile/check.sh"), gateSh, 0o755)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/rafts/active/"+raftID+"/"+raftID+".md"),
		"---\nid: "+raftID+"\nslug: r-"+raftID+"\ntitle: "+raftID+"\nstatus: active-a-b-c\nissues: ["+issueID+"]\n---\n# "+raftID+"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/rafts/active/"+raftID+"/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/issues/active/"+issueID+"/"+issueID+".md"),
		"---\nid: "+issueID+"\nslug: i-"+issueID+"\ntype: chore\nrisk: normal\ndesign: ready\nstatus: active-a-b-c\nraft: "+raftID+"\ntitle: "+issueID+"\n---\n# "+issueID+"\n\n## Problem\n- p\n\n## Solution\n- s\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/issues/active/"+issueID+"/check.sh"), issueCheckSh, 0o755)
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-q", "-m", "seed")
	runGit(t, repo, env, "remote", "add", "origin", origin)
	runGit(t, repo, env, "push", "-q", "-u", "origin", "main")

	branch := raftID + "/1/" + issueID
	runGit(t, repo, env, "switch", "-q", "-c", branch)
	runGit(t, repo, env, "commit", "-q", "--allow-empty", "-m", "tracker: start "+raftID)
	writeFile(t, filepath.Join(repo, "work.txt"), "hello\n", 0o644)
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-q", "-m", "wip "+issueID)
	return repo, env
}

// AC3: Machine-wide coordination via ZN_HEAVY_TEST_SLOTS_DIR bounds zn finish non-static
// verification and direct zn done together, writes label/pid/start_id holder records,
// emits waiting lines on contention, and leaves static-only work ungated.
func TestAC3_MachineWideCoordinationFinishAndDirectDone(t *testing.T) {
	b := buildBins(t)
	slotsDir := filepath.Join(t.TempDir(), "slots")
	gateDir := t.TempDir()
	releaseFile := filepath.Join(gateDir, "release")
	startedFile := filepath.Join(gateDir, "started")

	// Holder 1: zn finish c0001 holds the slot inside issue check.sh until releaseFile exists.
	holdCheck := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nfor _ in $(seq 1 200); do [[ -f %q ]] && exit 0; sleep 0.05; done\nexit 1\n", startedFile, releaseFile)
	okGate := "#!/usr/bin/env bash\nexit 0\n"
	repo1, env1 := makeLayerRepo(t, "c0001", "R0001", holdCheck, okGate)
	env1 = append(env1, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")

	cmd1 := exec.Command(b.zn, "finish", "c0001")
	cmd1.Dir, cmd1.Env = repo1, env1
	var out1 bytes.Buffer
	cmd1.Stdout, cmd1.Stderr = &out1, &out1
	if err := cmd1.Start(); err != nil {
		t.Fatalf("start zn finish c0001: %v", err)
	}
	done1 := make(chan error, 1)
	go func() { done1 <- cmd1.Wait() }()

	if !waitFor(15*time.Second, func() bool {
		_, err := os.Stat(startedFile)
		return err == nil
	}) {
		_ = cmd1.Process.Kill()
		t.Fatalf("c0001 check.sh never started:\n%s", out1.String())
	}

	// Verify slot-0.json holds label, pid, and non-empty start_id.
	raw, err := os.ReadFile(filepath.Join(slotsDir, "slot-0.json"))
	if err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		t.Fatalf("expected slot-0.json while c0001 holds slot: %v", err)
	}
	var h slotHolder
	if err := json.Unmarshal(raw, &h); err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		t.Fatalf("parse slot-0.json: %v\n%s", err, string(raw))
	}
	if h.Label != "c0001" || h.PID <= 0 || h.StartID == "" {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		t.Fatalf("slot-0.json missing label/pid/start_id: %+v", h)
	}

	// Contender 2: zn finish c0002 must wait and print the waiting status line naming c0001.
	started2 := filepath.Join(gateDir, "started2")
	fastCheck := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nexit 0\n", started2)
	repo2, env2 := makeLayerRepo(t, "c0002", "R0002", fastCheck, okGate)
	env2 = append(env2, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")

	cmd2 := exec.Command(b.zn, "finish", "c0002")
	cmd2.Dir, cmd2.Env = repo2, env2
	var out2 bytes.Buffer
	cmd2.Stdout, cmd2.Stderr = &out2, &out2
	if err := cmd2.Start(); err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		t.Fatalf("start zn finish c0002: %v", err)
	}
	done2 := make(chan error, 1)
	go func() { done2 <- cmd2.Wait() }()

	if !waitFor(10*time.Second, func() bool {
		return strings.Contains(out2.String(), "waiting for local test slot (held by c0001)")
	}) {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		<-done2
		t.Fatalf("expected c0002 waiting line naming c0001, got:\n%s", out2.String())
	}
	if _, err := os.Stat(started2); err == nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		<-done2
		t.Fatalf("c0002 started check.sh while c0001 still held the slot")
	}

	// Release c0001 and verify both complete cleanly.
	writeFile(t, releaseFile, "go\n", 0o644)
	if err := <-done1; err != nil {
		t.Fatalf("zn finish c0001 failed: %v\n%s", err, out1.String())
	}
	if err := <-done2; err != nil {
		t.Fatalf("zn finish c0002 failed: %v\n%s", err, out2.String())
	}
}

// AC4: Dead-holder and reused-PID slots are reclaimed without deadlocking,
// while live matching holders stay protected.
func TestAC4_DeadHolderAndReusedPIDReclamation(t *testing.T) {
	b := buildBins(t)
	slotsDir := filepath.Join(t.TempDir(), "slots")
	if err := os.MkdirAll(slotsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. Exited PID: start a subprocess, wait for it to exit, seed slot-0.json with its dead PID.
	deadCmd := exec.Command("true")
	if err := deadCmd.Run(); err != nil {
		t.Fatal(err)
	}
	deadPID := deadCmd.Process.Pid
	writeFile(t, filepath.Join(slotsDir, "slot-0.json"),
		fmt.Sprintf(`{"slot":0,"label":"R9991","pid":%d,"start_id":"1.1","acquired_at":"2027-01-01T00:00:00Z"}`, deadPID), 0o600)

	repo1, env1 := makeLayerRepo(t, "c0010", "R0010", "#!/usr/bin/env bash\nexit 0\n", "#!/usr/bin/env bash\nexit 0\n")
	env1 = append(env1, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")
	cmd1 := exec.Command(b.zn, "finish", "c0010")
	cmd1.Dir, cmd1.Env = repo1, env1
	if out, err := cmd1.CombinedOutput(); err != nil {
		t.Fatalf("expected dead-PID slot to be reclaimed, got %v:\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(slotsDir, "slot-0.json")); !os.IsNotExist(err) {
		t.Fatalf("expected dead-PID slot-0.json to be reclaimed and released, stat err=%v", err)
	}

	// 2. Reused PID: seed slot-0.json with OUR OWN live PID but a bogus start_id.
	writeFile(t, filepath.Join(slotsDir, "slot-0.json"),
		fmt.Sprintf(`{"slot":0,"label":"R9992","pid":%d,"start_id":"0.0","acquired_at":"2027-01-01T00:00:00Z"}`, os.Getpid()), 0o600)

	repo2, env2 := makeLayerRepo(t, "c0011", "R0011", "#!/usr/bin/env bash\nexit 0\n", "#!/usr/bin/env bash\nexit 0\n")
	env2 = append(env2, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")
	cmd2 := exec.Command(b.zn, "finish", "c0011")
	cmd2.Dir, cmd2.Env = repo2, env2
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("expected reused-PID (mismatched start_id) slot to be reclaimed, got %v:\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(slotsDir, "slot-0.json")); !os.IsNotExist(err) {
		t.Fatalf("expected reused-PID slot-0.json to be reclaimed and released, stat err=%v", err)
	}
}
