package work

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
)

func TestSubcommandsRejectUnknownFlags(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cases := [][]string{
		{"fanout", "--once"},
		{"queue", "--timeout", "5"},
		{"status", "--cli", "none"},
		{"graph", "R0010", "--back"},
		{"next", "--timeout", "5"},
		{"release", "R0010", "--cli", "claude"},
		{"wait", "--once"},
		{"run", "--cli", "claude", "--back"},
		{"R0010", "--timeout", "5"},
	}
	for _, args := range cases {
		args := args
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()
			var out, errBuf bytes.Buffer
			code := Run(context.Background(), guardutil.Env{
				RepoRoot: dir,
				Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=off"},
				Stdout:   &out,
				Stderr:   &errBuf,
			}, args)
			if code == 0 {
				t.Fatalf("work %v unexpectedly exited 0 (out=%q)", args, out.String())
			}
		})
	}
}

func TestReadyOnBasesPopulated(t *testing.T) {
	t.Parallel()
	d := readyOnBase(RaftFact{ID: "R0030"}, []string{"R0010", "R0020"})
	if !slices.Equal(d.OnBases, []string{"R0010", "R0020"}) {
		t.Fatalf("readyOnBase OnBases = %v, want [R0010 R0020]", d.OnBases)
	}
	iss := IssueFact{ID: "f0030", Deps: []string{"f0010", "f0020"}}
	all := []IssueFact{
		{ID: "f0010", Raft: "R0010", Status: "active"},
		{ID: "f0020", Raft: "R0020", Status: "active"},
		iss,
	}
	rafts := []RaftFact{
		{ID: "R0010", Where: "active", Issues: []string{"f0010"}, Layers: []LayerFact{{Position: 1, Issue: "f0010", Finished: true}}},
		{ID: "R0020", Where: "active", Issues: []string{"f0020"}, Layers: []LayerFact{{Position: 1, Issue: "f0020", Finished: true}}},
	}
	id := issueDecision(iss, "ready", all, rafts)
	if !slices.Equal(id.OnBases, []string{"R0010", "R0020"}) {
		t.Fatalf("issueDecision OnBases = %v, want [R0010 R0020]", id.OnBases)
	}
}

func TestWorkReleaseOwnVsOtherAndDaemonRefusal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "live.log")
	fake := filepath.Join(dir, "fake-znlive")

	write(t, fake, fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  workers) echo '{"ok":true,"workers":[{"id":"claude-4242@h","cli":"claude","state":"working"}],"seq":1}' ;;
  claims)
    if [[ "${OTHER_ONLY:-0}" == "1" ]]; then
      echo '{"ok":true,"claims":[{"unit":"R0010","activity":"draft","worker":"other-999@h"}],"seq":2}'
    else
      echo '{"ok":true,"claims":[{"unit":"R0010","activity":"draft","worker":"claude-4242@h"}],"seq":2}'
    fi
    ;;
  release)
    if [[ "${REFUSE_REL:-0}" == "1" ]]; then
      echo '{"ok":false,"refused":"held","why":"owned by other-999@h","seq":3}'
      exit 1
    fi
    echo '{"ok":true,"seq":3}'
    ;;
  *) echo '{"ok":true,"seq":4}' ;;
esac
`, logPath), 0o755)

	// 1. Refuses to steal another worker's claim when ZN_WORKER is unset.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "ZN_CLI=claude", "ZN_WORKER_PID=4242", "OTHER_ONLY=1"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"release", "R0010"})
	if code == 0 || !strings.Contains(errBuf.String(), "other-999@h") {
		t.Fatalf("expected refusal naming other-999@h, got code=%d stderr=%q", code, errBuf.String())
	}

	// 2. Releases own claim matched by claude-4242@h.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "ZN_CLI=claude", "ZN_WORKER_PID=4242"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"release", "R0010", "--back"})
	if code != 0 {
		t.Fatalf("expected own release to succeed, got code=%d stderr=%q", code, errBuf.String())
	}
	raw, _ := os.ReadFile(logPath)
	if !strings.Contains(string(raw), "release --worker claude-4242@h --unit R0010 --outcome back") {
		t.Fatalf("expected release for claude-4242@h, got:\n%s", string(raw))
	}

	// 3. Propagates daemon refusal (code == 1).
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "ZN_WORKER=claude-4242@h", "REFUSE_REL=1"},
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"release", "R0010"})
	if code == 0 || !strings.Contains(errBuf.String(), "owned by other-999@h") {
		t.Fatalf("expected daemon refusal propagated, got code=%d stderr=%q", code, errBuf.String())
	}
}

func TestWorkWaitSinceOmittedGoneAndStop(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "wait.log")
	fake := filepath.Join(dir, "fake-znlive")
	write(t, fake, fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  wait)
    if [[ "${MODE:-}" == "gone" ]]; then
      echo '{"ok":false,"refused":"gone","why":"worker pid gone","seq":5}'
      exit 1
    fi
    if [[ "${MODE:-}" == "stop" ]]; then
      echo '{"ok":true,"stop":true,"seq":6}'
      exit 0
    fi
    echo '{"ok":true,"seq":7}'
    exit 0
    ;;
  *) echo '{"ok":true,"seq":1}' ;;
esac
`, logPath), 0o755)

	// 1. First call omits --since; refused: gone returns gone=true immediately.
	envGone := guardutil.Env{RepoRoot: dir, Environ: []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "MODE=gone"}}
	w := newWorker(context.Background(), envGone)
	ws := &waitState{workerID: "w-1@h", remoteSeconds: 60}
	start := time.Now()
	got, err := ws.waitSlice(context.Background(), w, time.Now().Add(30*time.Second))
	if err != nil || !got.gone || time.Since(start) > 2*time.Second {
		t.Fatalf("expected immediate gone=true, got %+v err=%v elapsed=%v", got, err, time.Since(start))
	}
	raw, _ := os.ReadFile(logPath)
	if strings.Contains(string(raw), "--since") {
		t.Fatalf("expected initial wait call to omit --since, got:\n%s", string(raw))
	}

	// 2. stop: true without event object returns stopped=true.
	envStop := guardutil.Env{RepoRoot: dir, Environ: []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "MODE=stop"}}
	w2 := newWorker(context.Background(), envStop)
	ws2 := &waitState{workerID: "w-1@h", sinceSeq: 5, remoteSeconds: 60}
	got2, err := ws2.waitSlice(context.Background(), w2, time.Now().Add(30*time.Second))
	if err != nil || !got2.stopped {
		t.Fatalf("expected stopped=true on stop flag, got %+v err=%v", got2, err)
	}
	raw, _ = os.ReadFile(logPath)
	if !strings.Contains(string(raw), "--since 5") {
		t.Fatalf("expected subsequent wait call to pass --since 5, got:\n%s", string(raw))
	}
}

func TestWorkRunResolveSafeCLIPathChecksGuard(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	outside := filepath.Join(t.TempDir(), "fake-cli")
	write(t, outside, "#!/usr/bin/env bash\nexit 0\n", 0o755)
	env := []string{"PATH=/usr/bin:/bin", "PICKMAN_TEST_JAIL=1"}
	if _, err := resolveSafeCLIPath(context.Background(), outside, repo, env); err == nil {
		t.Fatalf("expected outside executable %s refused during check run", outside)
	}
	inside := filepath.Join(repo, ".cache", "fake-cli")
	write(t, inside, "#!/usr/bin/env bash\nexit 0\n", 0o755)
	if got, err := resolveSafeCLIPath(context.Background(), inside, repo, env); err != nil || got == "" {
		t.Fatalf("expected executable inside .cache/ allowed, got %q err=%v", got, err)
	}
}

func TestWorkRunNamedCLIGuardedAndWorkerIDPropagated(t *testing.T) {
	t.Parallel()
	// Verify DriveRequest.Guard refuses a named CLI outside .cache/ during check runs.
	repo := t.TempDir()
	fakeBinDir := t.TempDir()
	fakeClaude := filepath.Join(fakeBinDir, "claude")
	write(t, fakeClaude, "#!/usr/bin/env bash\nexit 0\n", 0o755)
	env := guardutil.Env{
		RepoRoot: repo,
		Environ:  []string{"PATH=" + fakeBinDir + ":/usr/bin:/bin", "PICKMAN_TEST_JAIL=1", "ZN_LIVE=off"},
	}
	c := &command{ctx: context.Background(), env: env}
	w := newWorker(context.Background(), env)
	layers, err := guardutil.Parse("[clis.claude]\nheavy = \"claude-opus-4-6\"\n[activities.design]\nnormal = \"heavy\"\nmax_tokens = 1000\n", ".models.toml")
	if err != nil {
		t.Fatalf("parse models: %v", err)
	}
	w.layersOf = func() []guardutil.ModelsLayer { return []guardutil.ModelsLayer{layers} }
	outcome := c.execRunAction(context.Background(), w, "claude", "", false, "w-1@h", "/nonexistent/zn", repo, "prompt", Decision{Ticket: "f0010", Action: "draft"}, Input{Issues: []IssueFact{{ID: "f0010", Level: "normal"}}})
	if outcome != "failed" {
		t.Fatalf("expected guarded named CLI outside .cache/ to fail, got outcome=%q", outcome)
	}

	// Verify execRunAction mechanical ready passes --on flags from Decision.OnBases.
	argsLog := filepath.Join(repo, "zn-args.log")
	fakeZN := filepath.Join(repo, "fake-zn")
	write(t, fakeZN, fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" > %q\n", argsLog), 0o755)
	out2 := c.execRunAction(context.Background(), w, "none", "", false, "w-1@h", fakeZN, repo, "prompt", Decision{Raft: "R0030", Action: "ready", OnBases: []string{"R0010", "R0020"}}, Input{})
	if out2 != "ok" {
		t.Fatalf("expected mechanical ready to succeed, got %q", out2)
	}
	raw, _ := os.ReadFile(argsLog)
	if got := strings.TrimSpace(string(raw)); got != "ready R0030 --on R0010 --on R0020" {
		t.Fatalf("mechanical ready args = %q, want %q", got, "ready R0030 --on R0010 --on R0020")
	}
}

func TestWorkRunLiveRegisterClaimReleaseAndFailedRegisterOffline(t *testing.T) {
	t.Parallel()
	seedRepo := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()
		origin := filepath.Join(root, "origin.git")
		mainDir := filepath.Join(root, "main")
		env := []string{
			"PATH=/usr/bin:/bin",
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		}
		mustGit := func(dir string, args ...string) {
			t.Helper()
			if _, stderr, code, err := cli.GitRun(context.Background(), dir, env, args...); err != nil || code != 0 {
				t.Fatalf("git %v failed (%d %v): %s", args, code, err, stderr)
			}
		}
		mustGit(root, "init", "--bare", "-b", "main", origin)
		mustGit(root, "clone", origin, mainDir)
		mustGit(mainDir, "checkout", "-b", "main")
		write(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		write(t, filepath.Join(mainDir, ".trackers/z-nile/tributaries.toml"), "[[tributary]]\nname = \"pipeline\"\npurpose = \"p\"\n", 0o644)
		write(t, filepath.Join(mainDir, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
		write(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0010/f0010.md"), "---\nid: f0010\ntype: feature\ntitle: Draft one\nslug: draft-one\nraft: \ndepends_on: []\ntributary: pipeline\ndesign: draft\nrisk: normal\ncreated: 2026-12-25\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010: Draft one\n", 0o644)
		write(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0010/idea-review-001.md"), "# Idea Review 001\n\nVerdict: approve\n", 0o644)
		mustGit(mainDir, "config", "user.name", "T")
		mustGit(mainDir, "config", "user.email", "t@example.invalid")
		mustGit(mainDir, "add", "-A")
		mustGit(mainDir, "commit", "-m", "seed")
		mustGit(mainDir, "push", "-u", "origin", "main")
		return mainDir
	}

	t.Run("success_registers_run_claims_and_releases_same_id", func(t *testing.T) {
		t.Parallel()
		mainDir := seedRepo(t)
		logPath := filepath.Join(mainDir, "live.log")
		childEnvPath := filepath.Join(mainDir, "child.txt")
		standIn := filepath.Join(mainDir, ".cache", "standin-cli")
		write(t, standIn, fmt.Sprintf("#!/usr/bin/env bash\necho \"${ZN_WORKER:-}\" > %q\n", childEnvPath), 0o755)
		fake := filepath.Join(mainDir, "fake-znlive")
		write(t, fake, fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  register) echo '{"ok":true,"worker":"run-77@h","seq":1}' ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  claims) echo '{"ok":true,"claims":[],"seq":3}' ;;
  claim) echo '{"ok":true,"seq":4}' ;;
  release) echo '{"ok":true,"seq":5}' ;;
  *) echo '{"ok":true,"seq":6}' ;;
esac
`, logPath), 0o755)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: mainDir,
			Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "ZN_ACCOUNT=acct-1"},
			Stdout:   &out,
			Stderr:   &errBuf,
		}, []string{"run", "--cli", standIn, "--once"})
		if code != 0 {
			t.Fatalf("work run exited %d: out=%q err=%q", code, out.String(), errBuf.String())
		}
		raw, _ := os.ReadFile(logPath)
		logged := string(raw)
		if strings.Count(logged, "register ") != 1 || !strings.Contains(logged, "--mode run") || strings.Contains(logged, "--mode session") {
			t.Fatalf("expected exactly one register --mode run and zero --mode session, got:\n%s", logged)
		}
		if !strings.Contains(logged, "--account acct-1") {
			t.Fatalf("expected --account acct-1 in register call, got:\n%s", logged)
		}
		if !strings.Contains(logged, "claim --worker run-77@h --unit f0010 --activity draft") {
			t.Fatalf("expected claim under run-77@h, got:\n%s", logged)
		}
		if !strings.Contains(logged, "release --worker run-77@h --unit f0010 --outcome done") {
			t.Fatalf("expected release under run-77@h, got:\n%s", logged)
		}
		childWorker, _ := os.ReadFile(childEnvPath)
		if got := strings.TrimSpace(string(childWorker)); got != "run-77@h" {
			t.Fatalf("child ZN_WORKER = %q, want run-77@h", got)
		}
	})

	t.Run("failed_register_stays_offline_without_session_or_release", func(t *testing.T) {
		t.Parallel()
		mainDir := seedRepo(t)
		logPath := filepath.Join(mainDir, "live.log")
		standIn := filepath.Join(mainDir, ".cache", "standin-cli")
		write(t, standIn, "#!/usr/bin/env bash\nexit 0\n", 0o755)
		fake := filepath.Join(mainDir, "fake-znlive")
		write(t, fake, fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  register) echo '{"ok":false,"refused":"denied","why":"no room","seq":1}'; exit 1 ;;
  *) echo '{"ok":true,"seq":2}' ;;
esac
`, logPath), 0o755)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: mainDir,
			Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=on", "ZN_LIVE_BIN=" + fake, "ZN_CLI=claude", "ZN_WORKER_PID=4242"},
			Stdout:   &out,
			Stderr:   &errBuf,
		}, []string{"run", "--cli", standIn, "--once"})
		if code != 0 {
			t.Fatalf("work run exited %d: out=%q err=%q", code, out.String(), errBuf.String())
		}
		raw, _ := os.ReadFile(logPath)
		logged := string(raw)
		if strings.Contains(logged, "--mode session") || strings.Contains(logged, "release ") || strings.Contains(logged, "claim ") {
			t.Fatalf("expected no session register, claim, or release after failed register, got:\n%s", logged)
		}
	})
}

func TestWorkRunCwdForDecisionAndCLIFlagValidation(t *testing.T) {
	t.Parallel()
	mainDir := t.TempDir()
	wtDir := filepath.Join(mainDir, ".worktree", "R0010")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	c := &command{env: guardutil.Env{RepoRoot: mainDir}}
	for _, tc := range []struct {
		action string
		want   string
	}{
		{"ready", mainDir},
		{"release", mainDir},
		{"restack", wtDir},
		{"done", wtDir},
		{"stage", wtDir},
	} {
		if got := c.cwdForDecision(mainDir, Decision{Action: tc.action, Raft: "R0010"}); got != tc.want {
			t.Fatalf("cwdForDecision(%s) = %q, want %q", tc.action, got, tc.want)
		}
	}

	for _, args := range [][]string{
		{"next", "--cli", "claude", "--cli", "grok"},
		{"next", "--cli", ""},
		{"wait", "--cli", "claude", "--cli", "grok"},
		{"wait", "--cli", ""},
		{"run", "--cli", "claude", "--cli", "grok"},
		{"run", "--cli", "   "},
	} {
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: mainDir,
			Environ:  []string{"PATH=/usr/bin:/bin", "ZN_LIVE=off"},
			Stdout:   &out,
			Stderr:   &errBuf,
		}, args)
		if code == 0 {
			t.Fatalf("zn work %v exited 0; want non-zero usage refusal (out=%q)", args, out.String())
		}
	}
}
