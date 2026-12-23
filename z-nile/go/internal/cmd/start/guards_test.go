package start

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
)

// F3 (final-review-001): each guard start runs before it moves anything has a case only it refuses, with its own
// message and an unchanged repository.

func startOn(t *testing.T, r *deliverytest.Repo, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, args)
	return code, out.String(), errBuf.String()
}

func refused(t *testing.T, r *deliverytest.Repo, want string) {
	t.Helper()
	before := r.Snapshot()
	code, out, errOut := startOn(t, r, "R0001")
	if code != 1 || errOut != want {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%q", want, code, out, errOut)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// M4: a readied raft starts only from a clean tree.
func TestStartRefusesADirtyTree(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.Write("stray.txt", "x\n")
	refused(t, r, "working tree is not clean\n")
}

// A raft origin/main does not hold readied (here: moved back to the backlog there) is never started.
func TestStartRefusesARaftOriginDoesNotHoldReadied(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.Git(r.Main, "switch", "-q", "-c", "elsewhere")
	if err := os.MkdirAll(filepath.Join(r.Main, ".trackers/pickman/rafts/backlog"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "mv", deliverytest.RaftDir, ".trackers/pickman/rafts/backlog/R0001")
	r.Git(r.Main, "commit", "-q", "-m", "unready on origin")
	r.Git(r.Main, "push", "-q", "origin", "HEAD:main")
	r.Git(r.Main, "switch", "-q", "main")
	r.Git(r.Main, "branch", "-q", "-D", "elsewhere")
	r.Git(r.Main, "fetch", "-q", "origin")
	refused(t, r, "R0001 is not readied on origin/main: run ./zn ready R0001 in the main checkout\n")
}

// F5: a status git cannot give is never read as a clean tree.
func TestStartStopsWhenGitStatusFails(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	if err := os.WriteFile(filepath.Join(r.Main, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := startOn(t, r, "R0001")
	if code != 1 || !strings.HasPrefix(errOut, "tracker start: git status --porcelain failed (128):\n") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// F2: an unknown id is an engine error, with the "tracker start: " prefix.
func TestStartUnknownIDHasTheEnginePrefix(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	code, _, errOut := startOn(t, r, "R9999")
	if code != 1 || errOut != "tracker start: no such tracker item: R9999\n" {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

func withEnvVar(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		out = append(out, entry)
	}
	return append(out, prefix+value)
}

func findRealGitForTest(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find git: %v", err)
	}
	return p
}

func writeSwitchLogShim(t *testing.T, realGit, logPath string, failSwitch bool) string {
	t.Helper()
	shimDir := t.TempDir()
	failBlock := ""
	if failSwitch {
		failBlock = "  echo \"forced switch failure\" >&2\n  exit 128\n"
	}
	script := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "switch" ]]; then
  printf '%s\n' "$*" >> "` + logPath + `"
` + failBlock + `  exec "` + realGit + `" "$@"
fi
if [[ "${1:-}" == "push" ]]; then
  args=()
  for a in "$@"; do
    if [[ "$a" == "-u" || "$a" == "--set-upstream" ]]; then
      continue
    fi
    args+=("$a")
  done
  exec "` + realGit + `" "${args[@]}"
fi
exec "` + realGit + `" "$@"
`
	shim := filepath.Join(shimDir, "git")
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return shimDir
}

func runStartNoTrackCase(t *testing.T, readied bool) {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	if !readied {
		r.Git(r.Main, "mv", deliverytest.RaftDir, ".trackers/pickman/rafts/R0001")
		r.Git(r.Main, "mv", deliverytest.IssueDir, ".trackers/pickman/issues/c0001")
		r.Write(".trackers/pickman/rafts/R0001/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: prepared-alpha-beta-gamma\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n")
		r.Write(".trackers/pickman/issues/c0001/c0001.md", "---\nid: c0001\nslug: sample\ntype: chore\nrisk: normal\ndesign: ready\nstatus: prepared-alpha-beta-gamma\nraft: R0001\ntitle: "+deliverytest.Title+"\n---\n"+deliverytest.IssueBody)
		r.Git(r.Main, "add", "-A")
		r.Git(r.Main, "commit", "-q", "-m", "move to backlog")
		r.Git(r.Main, "push", "-q", "origin", "HEAD:main")
	}

	wtDir := filepath.Join(r.Main, ".worktree", "R0001")
	r.Git(r.Main, "worktree", "add", "-q", "--detach", wtDir, "origin/main")

	realGit := findRealGitForTest(t)
	logPath := filepath.Join(t.TempDir(), "switch.log")
	shimDir := writeSwitchLogShim(t, realGit, logPath, false)
	env := withEnvVar(r.Env, "PATH", shimDir+":"+filepath.Dir(realGit)+":/usr/bin:/bin")
	if !readied {
		env = withEnvVar(env, "PICKMAN_PUBLISH", "0")
	}

	cfgPath := filepath.Join(r.Main, ".git", "config")
	beforeCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
	if code != 0 {
		t.Fatalf("zn start R0001 failed: code=%d\nstdout=%s\nstderr=%s", code, out.String(), errBuf.String())
	}

	afterCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeCfg, afterCfg) {
		t.Fatalf("main .git/config changed during zn start:\nbefore:\n%s\nafter:\n%s", beforeCfg, afterCfg)
	}

	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read switch log: %v", err)
	}
	if !strings.Contains(string(logBytes), "--no-track") {
		t.Fatalf("git switch invocation missing --no-track: %q", strings.TrimSpace(string(logBytes)))
	}

	for _, key := range []string{"branch." + deliverytest.Layer + ".remote", "branch." + deliverytest.Layer + ".merge"} {
		cmd := exec.Command(realGit, "config", "--get", key)
		cmd.Dir = wtDir
		cmd.Env = r.Env
		if out, err := cmd.Output(); err == nil {
			t.Fatalf("unexpected upstream config %s=%q", key, strings.TrimSpace(string(out)))
		}
	}
}

func runStartNoTrackFailureCase(t *testing.T, readied bool) {
	t.Helper()
	r := deliverytest.New(t, deliverytest.Options{})
	if !readied {
		r.Git(r.Main, "mv", deliverytest.RaftDir, ".trackers/pickman/rafts/R0001")
		r.Git(r.Main, "mv", deliverytest.IssueDir, ".trackers/pickman/issues/c0001")
		r.Write(".trackers/pickman/rafts/R0001/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: prepared-alpha-beta-gamma\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n")
		r.Write(".trackers/pickman/issues/c0001/c0001.md", "---\nid: c0001\nslug: sample\ntype: chore\nrisk: normal\ndesign: ready\nstatus: prepared-alpha-beta-gamma\nraft: R0001\ntitle: "+deliverytest.Title+"\n---\n"+deliverytest.IssueBody)
		r.Git(r.Main, "add", "-A")
		r.Git(r.Main, "commit", "-q", "-m", "move to backlog")
		r.Git(r.Main, "push", "-q", "origin", "HEAD:main")
	}

	wtDir := filepath.Join(r.Main, ".worktree", "R0001")
	r.Git(r.Main, "worktree", "add", "-q", "--detach", wtDir, "origin/main")

	realGit := findRealGitForTest(t)
	logPath := filepath.Join(t.TempDir(), "switch.log")
	shimDir := writeSwitchLogShim(t, realGit, logPath, true)
	env := withEnvVar(r.Env, "PATH", shimDir+":"+filepath.Dir(realGit)+":/usr/bin:/bin")
	if !readied {
		env = withEnvVar(env, "PICKMAN_PUBLISH", "0")
	}

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
	if code == 0 {
		t.Fatalf("expected failure when git switch fails; stdout=%s", out.String())
	}
	if !strings.Contains(errBuf.String(), "git switch --no-track -c "+deliverytest.Layer+" origin/main failed") {
		t.Fatalf("expected GitFailure stderr to include --no-track command, got %q", errBuf.String())
	}
}

// d0751: both readied and backlog raft starts pass --no-track to git switch -c and leave .git/config unchanged.
func TestStartNoTrackReadiedAndBacklog(t *testing.T) {
	t.Parallel()
	t.Run("readied", func(t *testing.T) {
		t.Parallel()
		runStartNoTrackCase(t, true)
	})
	t.Run("backlog", func(t *testing.T) {
		t.Parallel()
		runStartNoTrackCase(t, false)
	})
	t.Run("readied-failure-message", func(t *testing.T) {
		t.Parallel()
		runStartNoTrackFailureCase(t, true)
	})
	t.Run("backlog-failure-message", func(t *testing.T) {
		t.Parallel()
		runStartNoTrackFailureCase(t, false)
	})
}
