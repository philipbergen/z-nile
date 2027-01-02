package f0892_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

func cleanEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	home := t.TempDir()
	drop := map[string]bool{
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_SOCKDIR": true, "ZN_LIVE_BIN": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_NO_START": true, "ZN_LIVE_ALLOW_DEFAULT": true, "ZN_TRAIN": true,
		"ZN_DISPATCH": true, "ZN_HEADLESS": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_HEAVY_TEST_SLOTS": true, "ZN_HEAVY_TEST_SLOTS_DIR": true,
		"PICKMAN_TEST_JAIL": true, "PICKMAN_SIGNAL_JAIL": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_FENCE_SPECS": true, "PICKMAN_DONE_GATE": true, "ZN_WORK_PROFILE": true,
		"ZN_BOUNDED_DEADLINE": true, "ZN_SCRATCH_DIR": true, "ZN_TOP": true, "ZN_CWD": true,
		"ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true,
		"ZN_PROOF_CACHE": true, "ZN_STATIC_CACHE": true, "ZN_SPEC_CACHE": true,
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_COMMON_DIR": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_NOSYSTEM": true,
		"GIT_CONFIG_SYSTEM": true, "GIT_CEILING_DIRECTORIES": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+16)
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
	if _, set := os.LookupEnv("ROKIT_ROOT"); !set {
		if realHome, err := os.UserHomeDir(); err == nil && realHome != "" {
			out = append(out, "ROKIT_ROOT="+filepath.Join(realHome, ".rokit"))
		}
	}
	out = append(out,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=gc.auto",
		"GIT_CONFIG_VALUE_0=0",
		"GIT_CONFIG_KEY_1=maintenance.auto",
		"GIT_CONFIG_VALUE_1=false",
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
	env := cleanEnv(t, append([]string{"ZN_LIVE_SOCKDIR=" + sockDir, "ZN_LIVE_BUS_SYNC=off"}, extraEnv...)...)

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

const workProfilesToml = `[profiles.fast]
review_rounds = 1
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = true

[profiles.heavy]
review_rounds = 1
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "full", done = "full", land = "static" }
unapproved_guesses = true
`

func issueDoc(issueID, raftID string) string {
	return "---\nid: " + issueID + "\nslug: i-" + issueID + "\ntype: chore\nrisk: normal\ndesign: ready\nstatus: active-a-b-c\nraft: " + raftID + "\ntitle: " + issueID + "\n---\n# " + issueID + "\n\n## Problem\n- Fix sample.\n\n## Solution\n- Update sample.\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n"
}

func traceDoc(raftID, issueID, sha string) string {
	doc := ".trackers/pickman/issues/active/" + issueID + "/" + issueID + ".md"
	chk := ".trackers/pickman/issues/active/" + issueID + "/check.sh"
	return "# Trace: " + raftID + "\n\nCommit: " + sha + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n" +
		"| " + issueID + ":P1 | " + doc + ":14 | " + chk + ":2 | work.txt:1 |\n" +
		"| " + issueID + ":S1 | " + doc + ":17 | " + chk + ":2 | work.txt:1 |\n" +
		"| " + issueID + ":AC1 | " + doc + ":22 | " + chk + ":2 | work.txt:1 |\n" +
		"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | " + issueID + ":P1, " + issueID + ":S1, " + issueID + ":AC1 |\n"
}

func makeLayerRepo(t *testing.T, issueID, raftID, issueCheckSh, raftCheckSh, gateSh string) (string, []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "repo")
	origin := filepath.Join(base, "origin.git")
	env := cleanEnv(t, "ZN_LIVE=off", "PICKMAN_FENCE_SPECS=1", "ZN_ACTOR=agent:test effort high")

	runGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "z-nile/projects.toml"), "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile/work-profiles.toml"), workProfilesToml, 0o644)
	writeFile(t, filepath.Join(repo, ".trackers/next"), "issue 20 seed-one-two\nraft 20 seed-one-two\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile/check.sh"), gateSh, 0o755)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/rafts/active/"+raftID+"/"+raftID+".md"),
		"---\nid: "+raftID+"\nslug: r-"+raftID+"\ntitle: "+raftID+"\nstatus: active-a-b-c\nissues: ["+issueID+"]\n---\n# "+raftID+"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/rafts/active/"+raftID+"/check.sh"), raftCheckSh, 0o755)
	writeFile(t, filepath.Join(repo, ".trackers/pickman/issues/active/"+issueID+"/"+issueID+".md"), issueDoc(issueID, raftID), 0o644)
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

func makeLandableRepo(t *testing.T, b bins, issueID, raftID, raftCheckSh, gateSh string) (string, []string) {
	t.Helper()
	repo, env := makeLayerRepo(t, issueID, raftID, "#!/usr/bin/env bash\nexit 0\n", raftCheckSh, gateSh)
	finishEnv := append(append([]string(nil), env...), "ZN_HEAVY_TEST_SLOTS_DIR="+filepath.Join(t.TempDir(), "setup-slots"))
	cmd := exec.Command(b.zn, "finish", issueID)
	cmd.Dir, cmd.Env = repo, finishEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("setup zn finish %s: %v\n%s", issueID, err, string(out))
	}
	sha := runGit(t, repo, env, "rev-parse", "HEAD")
	raftDir := filepath.Join(repo, ".trackers/pickman/rafts/active", raftID)
	writeFile(t, filepath.Join(raftDir, "final-review-001.md"), "# Review 001\n\nVerdict: approve\n", 0o644)
	writeFile(t, filepath.Join(raftDir, "trace.md"), traceDoc(raftID, issueID, sha), 0o644)
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-q", "-m", raftID+": final review and trace")
	runGit(t, repo, env, "push", "-q", "origin", raftID+"/1/"+issueID)
	return repo, env
}

// AC1: Default merge-train verification serializes concurrent slots (MaxVerifying = 1),
// holds queued replayed slots out of StateVerifying, emits waiting status naming the holder
// both over the train stream and from zn done, and starts the next verification once the holder
// reports verified-ok.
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

	// Verify real `zn done` prints `waiting for local test slot (held by R0009)` when
	// another slot holds the merge train's verification slot.
	repo, env := makeLandableRepo(t, b, "c0003", "R0003", "#!/usr/bin/env bash\nexit 0\n", "#!/usr/bin/env bash\nexit 0\n")
	mainSHA := runGit(t, repo, env, "rev-parse", "origin/main")
	sockDir2, err := os.MkdirTemp("", "f0892d-")
	if err != nil {
		t.Fatal(err)
	}
	sockDir2, _ = filepath.EvalSymlinks(sockDir2)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir2) })
	liveDir2 := filepath.Join(t.TempDir(), "live")
	trainFix := &trainFixture{
		t: t, base: filepath.Dir(repo), main: repo, sockDir: sockDir2, liveDir: liveDir2,
		env: cleanEnv(t, "ZN_LIVE_SOCKDIR="+sockDir2, "ZN_LIVE_BUS_SYNC=off"), bins: b, mainSHA: mainSHA,
	}
	trainFix.startDaemon(nil)

	tipHold, bindHold := trainFix.makeBind("R0009", "hold.txt", "hold\n")
	chHold, stopHold := trainFix.startEnqueue("R0009", bindHold, tipHold)
	_ = nextAction(t, chHold, "verify", 10*time.Second)

	doneCtx, doneCancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer doneCancel()
	doneCmd := exec.CommandContext(doneCtx, b.zn, "done", "R0003")
	doneCmd.Dir = repo
	doneCmd.Env = cleanEnv(t,
		"ZN_LIVE=on",
		"ZN_LIVE_BIN="+b.znlive,
		"ZN_LIVE_DIR="+liveDir2,
		"ZN_LIVE_SOCKDIR="+sockDir2,
		"ZN_LIVE_ROOT="+repo,
		"ZN_LIVE_BUS_SYNC=off",
		"ZN_HEAVY_TEST_SLOTS_DIR="+filepath.Join(t.TempDir(), "done-slots"),
		"PICKMAN_FENCE_SPECS=1",
		"ZN_ACTOR=agent:test effort high",
	)
	var doneOut bytes.Buffer
	doneCmd.Stdout, doneCmd.Stderr = &doneOut, &doneOut
	if err := doneCmd.Start(); err != nil {
		t.Fatalf("start zn done R0003: %v", err)
	}
	doneWait := make(chan error, 1)
	go func() { doneWait <- doneCmd.Wait() }()

	if !waitFor(10*time.Second, func() bool {
		return strings.Contains(doneOut.String(), "waiting for local test slot (held by R0009)")
	}) {
		stopHold()
		doneCancel()
		<-doneWait
		t.Fatalf("expected zn done R0003 to print waiting line naming R0009, got:\n%s", doneOut.String())
	}
	stopHold()
	if err := <-doneWait; err != nil {
		t.Fatalf("zn done R0003 failed after R0009 released train slot: %v\n%s", err, doneOut.String())
	}
}

// AC2: ZN_HEAVY_TEST_SLOTS and --train-max-verifying configure concurrency to any positive
// integer and refuse invalid values non-zero naming the setting.
func TestAC2_ConfigurableConcurrencyLimitAndValidation(t *testing.T) {
	b := buildBins(t)

	// 1. ZN_HEAVY_TEST_SLOTS=2 allows 2 concurrent verifying slots.
	f1 := newTrainFixture(t, b)
	f1.startDaemon([]string{"ZN_HEAVY_TEST_SLOTS=2"})
	tip1, bind1 := f1.makeBind("R0001", "a.txt", "one\n")
	tip2, bind2 := f1.makeBind("R0002", "b.txt", "two\n")
	ch1, _ := f1.startEnqueue("R0001", bind1, tip1)
	_ = nextAction(t, ch1, "verify", 10*time.Second)
	ch2, _ := f1.startEnqueue("R0002", bind2, tip2)
	_ = nextAction(t, ch2, "verify", 10*time.Second)
	st1 := f1.status()
	verifying := 0
	for _, s := range st1.Queue {
		if s.State == "verifying" {
			verifying++
		}
	}
	if verifying != 2 {
		t.Fatalf("with ZN_HEAVY_TEST_SLOTS=2 want 2 verifying slots, got %d: %+v", verifying, st1)
	}

	// 2. --train-max-verifying 2 allows 2 concurrent verifying slots without env var.
	f2 := newTrainFixture(t, b)
	f2.startDaemon(nil, "--train-max-verifying", "2")
	tip3, bind3 := f2.makeBind("R0003", "c.txt", "three\n")
	tip4, bind4 := f2.makeBind("R0004", "d.txt", "four\n")
	ch3, _ := f2.startEnqueue("R0003", bind3, tip3)
	_ = nextAction(t, ch3, "verify", 10*time.Second)
	ch4, _ := f2.startEnqueue("R0004", bind4, tip4)
	_ = nextAction(t, ch4, "verify", 10*time.Second)
	st2 := f2.status()
	verifying2 := 0
	for _, s := range st2.Queue {
		if s.State == "verifying" {
			verifying2++
		}
	}
	if verifying2 != 2 {
		t.Fatalf("with --train-max-verifying 2 want 2 verifying slots, got %d: %+v", verifying2, st2)
	}

	// 3. Invalid env and flag values fail closed non-zero naming the setting.
	refuseCases := []struct {
		name      string
		extraEnv  []string
		extraArgs []string
		noDir     bool
		wantText  string
	}{
		{name: "env-zero", extraEnv: []string{"ZN_HEAVY_TEST_SLOTS=0"}, wantText: "ZN_HEAVY_TEST_SLOTS"},
		{name: "env-nonint", extraEnv: []string{"ZN_HEAVY_TEST_SLOTS=abc"}, wantText: "ZN_HEAVY_TEST_SLOTS"},
		{name: "flag-zero", extraArgs: []string{"--train-max-verifying", "0"}, wantText: "train-max-verifying"},
		{name: "flag-without-dir", extraArgs: []string{"--train-max-verifying", "2"}, noDir: true, wantText: "train-max-verifying"},
	}
	for _, tc := range refuseCases {
		badDir := filepath.Join(f1.base, "bad-"+tc.name)
		badCtx, badCancel := context.WithTimeout(context.Background(), 5*time.Second)
		args := []string{"serve"}
		if !tc.noDir {
			args = append(args, "--dir", badDir, "--repo-root", f1.main, "--idle-exit", "2")
		}
		args = append(args, tc.extraArgs...)
		cmd := exec.CommandContext(badCtx, b.znlive, args...)
		cmd.Dir = f1.main
		cmd.Env = append(append([]string(nil), f1.env...), tc.extraEnv...)
		out, err := cmd.CombinedOutput()
		badCancel()
		if badCtx.Err() == context.DeadlineExceeded {
			t.Fatalf("%s: znlive serve started instead of refusing:\n%s", tc.name, string(out))
		}
		if err == nil {
			t.Fatalf("%s: expected exit 2, got exit 0:\n%s", tc.name, string(out))
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
			t.Fatalf("%s: expected exit code 2, got %v:\n%s", tc.name, err, string(out))
		}
		if !strings.Contains(string(out), tc.wantText) {
			t.Fatalf("%s: expected refusal naming %q, got:\n%s", tc.name, tc.wantText, string(out))
		}
	}
}

type slotHolder struct {
	Slot    int    `json:"slot"`
	Label   string `json:"label"`
	PID     int    `json:"pid"`
	StartID string `json:"start_id"`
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

	// 1. Holder: zn finish c0001 holds slot-0.json inside issue check.sh until releaseFile exists.
	holdCheck := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nfor _ in $(seq 1 200); do [[ -f %q ]] && exit 0; sleep 0.05; done\nexit 1\n", startedFile, releaseFile)
	okGate := "#!/usr/bin/env bash\nexit 0\n"
	repo1, env1 := makeLayerRepo(t, "c0001", "R0001", holdCheck, okGate, okGate)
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

	// 2. Contender: direct `zn done R0002 --direct` must wait on c0001, print the waiting line,
	//    and hold off raft check.sh and gateOn until c0001 releases; then gateOn (--affected)
	//    must run while slot-0.json is held by R0002.
	startedDoneCheck := filepath.Join(gateDir, "done-check-started")
	doneGateSlotSnap := filepath.Join(gateDir, "done-gate-slot.json")
	raftCheck2 := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nexit 0\n", startedDoneCheck)
	gateCheck2 := fmt.Sprintf("#!/usr/bin/env bash\nif [[ -f %q ]]; then cp %q %q; fi\nexit 0\n",
		filepath.Join(slotsDir, "slot-0.json"), filepath.Join(slotsDir, "slot-0.json"), doneGateSlotSnap)
	repo2, env2 := makeLandableRepo(t, b, "c0002", "R0002", raftCheck2, gateCheck2)
	env2 = append(env2, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1", "PICKMAN_DONE_GATE=1")

	cmd2 := exec.Command(b.zn, "done", "R0002", "--direct")
	cmd2.Dir, cmd2.Env = repo2, env2
	var out2 bytes.Buffer
	cmd2.Stdout, cmd2.Stderr = &out2, &out2
	if err := cmd2.Start(); err != nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		t.Fatalf("start zn done R0002 --direct: %v", err)
	}
	done2 := make(chan error, 1)
	go func() { done2 <- cmd2.Wait() }()

	if !waitFor(10*time.Second, func() bool {
		return strings.Contains(out2.String(), "waiting for local test slot (held by c0001)")
	}) {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		<-done2
		t.Fatalf("expected zn done R0002 waiting line naming c0001, got:\n%s", out2.String())
	}
	if _, err := os.Stat(startedDoneCheck); err == nil {
		_ = os.WriteFile(releaseFile, []byte("go"), 0o644)
		<-done1
		<-done2
		t.Fatalf("zn done R0002 started raft check.sh while c0001 still held the slot")
	}

	writeFile(t, releaseFile, "go\n", 0o644)
	if err := <-done1; err != nil {
		t.Fatalf("zn finish c0001 failed: %v\n%s", err, out1.String())
	}
	if err := <-done2; err != nil {
		t.Fatalf("zn done R0002 --direct failed: %v\n%s", err, out2.String())
	}
	snapRaw, err := os.ReadFile(doneGateSlotSnap)
	if err != nil {
		t.Fatalf("expected R0002 gateOn (--affected) to hold slot-0.json, missing snapshot: %v", err)
	}
	var snapHolder slotHolder
	if err := json.Unmarshal(snapRaw, &snapHolder); err != nil || snapHolder.Label != "R0002" {
		t.Fatalf("expected R0002 slot holder during gateOn, got %+v (err=%v)", snapHolder, err)
	}

	// 3. zn finish with gate.finish=full holds slot-0.json during z-nile/check.sh --full.
	fullSlotSnap := filepath.Join(gateDir, "finish-full-slot.json")
	fullGate := fmt.Sprintf("#!/usr/bin/env bash\nif [[ \"$1\" == \"--full\" && -f %q ]]; then cp %q %q; fi\nexit 0\n",
		filepath.Join(slotsDir, "slot-0.json"), filepath.Join(slotsDir, "slot-0.json"), fullSlotSnap)
	repo3, env3 := makeLayerRepo(t, "c0003", "R0003", okGate, okGate, fullGate)
	env3 = append(env3, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1", "ZN_WORK_PROFILE=heavy", "PICKMAN_DONE_GATE=1")
	cmd3 := exec.Command(b.zn, "finish", "c0003")
	cmd3.Dir, cmd3.Env = repo3, env3
	if out, err := cmd3.CombinedOutput(); err != nil {
		t.Fatalf("zn finish c0003 (gate.finish=full) failed: %v\n%s", err, string(out))
	}
	fullRaw, err := os.ReadFile(fullSlotSnap)
	if err != nil {
		t.Fatalf("expected zn finish (gate.finish=full) to hold slot-0.json during check.sh --full: %v", err)
	}
	var fullHolder slotHolder
	if err := json.Unmarshal(fullRaw, &fullHolder); err != nil || fullHolder.Label != "c0003" {
		t.Fatalf("expected c0003 slot holder during check.sh --full, got %+v (err=%v)", fullHolder, err)
	}

	// 4. --static / gate.done=static / gate.finish=static stay ungated (no slot held during --static).
	staticSlotMarker := filepath.Join(gateDir, "static-saw-slot")
	staticGate := fmt.Sprintf("#!/usr/bin/env bash\nif [[ \"$1\" == \"--static\" && -f %q ]]; then : > %q; fi\nexit 0\n",
		filepath.Join(slotsDir, "slot-0.json"), staticSlotMarker)
	repo4, env4 := makeLandableRepo(t, b, "c0004", "R0004", okGate, staticGate)
	env4 = append(env4, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1", "ZN_WORK_PROFILE=fast", "PICKMAN_DONE_GATE=1")
	cmd4 := exec.Command(b.zn, "done", "R0004", "--direct")
	cmd4.Dir, cmd4.Env = repo4, env4
	if out, err := cmd4.CombinedOutput(); err != nil {
		t.Fatalf("zn done R0004 --direct (gate.done=static) failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(staticSlotMarker); err == nil {
		t.Fatalf("expected zn done (gate.done=static) to leave --static ungated, but slot-0.json was held")
	}

	// Non-vacuous gate.finish=static check: start an external live holder c0006 in otherSlotsDir
	// to obtain a genuine live (pid, start_id) record; c0005's issue check.sh copies that live
	// holder over slotsDir/slot-0.json right before exiting 0 so c0005's Release() leaves it in
	// place (Rule 6). With slot-0.json occupied by live c0006, zn finish c0005 (gate.finish=static)
	// must still complete promptly without blocking on post-check verification.
	otherSlotsDir := filepath.Join(t.TempDir(), "other-slots")
	hold6Started := filepath.Join(gateDir, "hold6-started")
	hold6Release := filepath.Join(gateDir, "hold6-release")
	hold6Check := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nfor _ in $(seq 1 200); do [[ -f %q ]] && exit 0; sleep 0.05; done\nexit 1\n", hold6Started, hold6Release)
	repo6, env6 := makeLayerRepo(t, "c0006", "R0006", hold6Check, okGate, okGate)
	env6 = append(env6, "ZN_HEAVY_TEST_SLOTS_DIR="+otherSlotsDir, "ZN_HEAVY_TEST_SLOTS=1")
	cmd6 := exec.Command(b.zn, "finish", "c0006")
	cmd6.Dir, cmd6.Env = repo6, env6
	var out6 bytes.Buffer
	cmd6.Stdout, cmd6.Stderr = &out6, &out6
	if err := cmd6.Start(); err != nil {
		t.Fatalf("start external live holder c0006: %v", err)
	}
	done6 := make(chan error, 1)
	go func() { done6 <- cmd6.Wait() }()
	if !waitFor(15*time.Second, func() bool {
		_, err := os.Stat(hold6Started)
		return err == nil
	}) {
		_ = cmd6.Process.Kill()
		t.Fatalf("external live holder c0006 never started:\n%s", out6.String())
	}
	defer func() {
		writeFile(t, hold6Release, "go\n", 0o644)
		<-done6
	}()

	seedLiveHolderCheck := fmt.Sprintf("#!/usr/bin/env bash\ncp %q %q\nexit 0\n",
		filepath.Join(otherSlotsDir, "slot-0.json"), filepath.Join(slotsDir, "slot-0.json"))
	repo5, env5 := makeLayerRepo(t, "c0005", "R0005", seedLiveHolderCheck, okGate, okGate)
	env5 = append(env5, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1", "ZN_WORK_PROFILE=fast", "PICKMAN_DONE_GATE=1")
	ctx5, cancel5 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel5()
	cmd5 := exec.CommandContext(ctx5, b.zn, "finish", "c0005")
	cmd5.Dir, cmd5.Env = repo5, env5
	out5, err := cmd5.CombinedOutput()
	if err != nil {
		t.Fatalf("zn finish c0005 (gate.finish=static) blocked or failed while external live holder occupied slot-0.json: %v\n%s", err, string(out5))
	}
	if !strings.Contains(string(out5), "gate.finish=static") {
		t.Fatalf("expected gate.finish=static output, got:\n%s", string(out5))
	}
	remRaw, err := os.ReadFile(filepath.Join(slotsDir, "slot-0.json"))
	if err != nil {
		t.Fatalf("expected c0006 live holder to remain in slot-0.json after c0005 finished: %v", err)
	}
	var remHolder slotHolder
	if err := json.Unmarshal(remRaw, &remHolder); err != nil || remHolder.Label != "c0006" {
		t.Fatalf("expected c0006 live holder preserved in slot-0.json, got %+v (err=%v)", remHolder, err)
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
	okGate := "#!/usr/bin/env bash\nexit 0\n"

	// 1. Exited PID: start a subprocess, wait for it to exit, seed slot-0.json with its dead PID.
	deadCmd := exec.Command("true")
	if err := deadCmd.Run(); err != nil {
		t.Fatal(err)
	}
	deadPID := deadCmd.Process.Pid
	writeFile(t, filepath.Join(slotsDir, "slot-0.json"),
		fmt.Sprintf(`{"slot":0,"label":"R9991","pid":%d,"start_id":"1.1","acquired_at":"2027-01-01T00:00:00Z"}`, deadPID), 0o600)

	repo1, env1 := makeLayerRepo(t, "c0010", "R0010", okGate, okGate, okGate)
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

	repo2, env2 := makeLayerRepo(t, "c0011", "R0011", okGate, okGate, okGate)
	env2 = append(env2, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")
	cmd2 := exec.Command(b.zn, "finish", "c0011")
	cmd2.Dir, cmd2.Env = repo2, env2
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("expected reused-PID (mismatched start_id) slot to be reclaimed, got %v:\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(slotsDir, "slot-0.json")); !os.IsNotExist(err) {
		t.Fatalf("expected reused-PID slot-0.json to be reclaimed and released, stat err=%v", err)
	}

	// 3. Live holder with matching real kernel start_id stays protected and is never reclaimed.
	gateDir := t.TempDir()
	liveStarted := filepath.Join(gateDir, "live-started")
	liveRelease := filepath.Join(gateDir, "live-release")
	contenderStarted := filepath.Join(gateDir, "contender-started")
	holdCheck := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nfor _ in $(seq 1 200); do [[ -f %q ]] && exit 0; sleep 0.05; done\nexit 1\n", liveStarted, liveRelease)
	repo3, env3 := makeLayerRepo(t, "c0012", "R0012", holdCheck, okGate, okGate)
	env3 = append(env3, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")

	liveCmd := exec.Command(b.zn, "finish", "c0012")
	liveCmd.Dir, liveCmd.Env = repo3, env3
	var liveOut bytes.Buffer
	liveCmd.Stdout, liveCmd.Stderr = &liveOut, &liveOut
	if err := liveCmd.Start(); err != nil {
		t.Fatalf("start live holder c0012: %v", err)
	}
	liveDone := make(chan error, 1)
	go func() { liveDone <- liveCmd.Wait() }()

	if !waitFor(15*time.Second, func() bool {
		_, err := os.Stat(liveStarted)
		return err == nil
	}) {
		_ = liveCmd.Process.Kill()
		t.Fatalf("live holder c0012 never started:\n%s", liveOut.String())
	}

	origRaw, err := os.ReadFile(filepath.Join(slotsDir, "slot-0.json"))
	if err != nil {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("read live slot-0.json: %v", err)
	}
	var origHolder slotHolder
	if err := json.Unmarshal(origRaw, &origHolder); err != nil || origHolder.Label != "c0012" || origHolder.PID <= 0 || origHolder.StartID == "" {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("unexpected live slot-0.json: %+v (err=%v)", origHolder, err)
	}

	contenderCheck := fmt.Sprintf("#!/usr/bin/env bash\n: > %q\nexit 0\n", contenderStarted)
	repo4, env4 := makeLayerRepo(t, "c0013", "R0013", contenderCheck, okGate, okGate)
	env4 = append(env4, "ZN_HEAVY_TEST_SLOTS_DIR="+slotsDir, "ZN_HEAVY_TEST_SLOTS=1")

	cCtx, cCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cCancel()
	cCmd := exec.CommandContext(cCtx, b.zn, "finish", "c0013")
	cCmd.Dir, cCmd.Env = repo4, env4
	cOut, cErr := cCmd.CombinedOutput()
	if cErr == nil {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("contender c0013 reclaimed a live holder's slot:\n%s", string(cOut))
	}
	if !strings.Contains(string(cOut), "waiting for local test slot (held by c0012)") {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("expected contender c0013 to wait on c0012, got:\n%s", string(cOut))
	}
	if _, err := os.Stat(contenderStarted); err == nil {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("contender c0013 entered issue check.sh while live holder c0012 held the slot")
	}
	afterRaw, err := os.ReadFile(filepath.Join(slotsDir, "slot-0.json"))
	if err != nil {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("live slot-0.json disappeared while c0012 was running: %v", err)
	}
	var afterHolder slotHolder
	if err := json.Unmarshal(afterRaw, &afterHolder); err != nil || afterHolder.PID != origHolder.PID || afterHolder.StartID != origHolder.StartID {
		writeFile(t, liveRelease, "go\n", 0o644)
		<-liveDone
		t.Fatalf("live slot-0.json changed from %+v to %+v", origHolder, afterHolder)
	}

	writeFile(t, liveRelease, "go\n", 0o644)
	if err := <-liveDone; err != nil {
		t.Fatalf("live holder c0012 failed: %v\n%s", err, liveOut.String())
	}
}
