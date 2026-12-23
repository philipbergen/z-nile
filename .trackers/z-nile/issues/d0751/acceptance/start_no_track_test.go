package d0751_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type d0751Fixture struct {
	znBin     string
	realGit   string
	mainDir   string
	wtDir     string
	shimBin   string
	switchLog string
	baseEnv   []string
	startEnv  []string
}

func d0751FindRealGit(t *testing.T) string {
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

func d0751Run(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v: %v", name, args, err)
		}
	}
	return code, out.String(), errb.String()
}

func d0751MustGit(t *testing.T, realGit, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errb := d0751Run(t, dir, env, realGit, args...)
	if code != 0 {
		t.Fatalf("git %v exited %d\nstdout: %s\nstderr: %s", args, code, out, errb)
	}
	return strings.TrimSpace(out)
}

func d0751WriteFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func d0751CanSandbox() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		return false
	}
	cmd := exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)", "/usr/bin/true")
	return cmd.Run() == nil
}

func d0751SetupFixture(t *testing.T, active bool) d0751Fixture {
	t.Helper()
	znBin := os.Getenv("D0751_ZN_BIN")
	if znBin == "" {
		t.Fatal("D0751_ZN_BIN must point to a zn binary")
	}
	realGit := d0751FindRealGit(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(mainDir, ".worktree", "R0001")
	shimDir := filepath.Join(base, "shim")
	switchLog := filepath.Join(base, "switch.log")

	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	d0751WriteFile(t, filepath.Join(home, ".gitconfig"), "", 0o644)

	baseEnv := []string{
		"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin",
		"HOME=" + home,
		"GIT_PAGER=cat",
		"MANPAGER=cat",
		"PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
	}

	d0751MustGit(t, realGit, base, baseEnv, "init", "-q", "--bare", "-b", "main", bare)
	d0751MustGit(t, realGit, base, baseEnv, "init", "-q", "-b", "main", mainDir)
	d0751MustGit(t, realGit, mainDir, baseEnv, "config", "user.name", "d0751-test")
	d0751MustGit(t, realGit, mainDir, baseEnv, "config", "user.email", "d0751-test@example.invalid")

	issueSub := "issues/c0001"
	raftSub := "rafts/R0001"
	status := "prepared-alpha-beta-gamma"
	if active {
		issueSub = "issues/active/c0001"
		raftSub = "rafts/active/R0001"
		status = "active-alpha-beta-gamma"
	}

	d0751WriteFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	d0751WriteFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	d0751WriteFile(t, filepath.Join(mainDir, ".trackers/next"), "issue 10 alpha-beta-gamma\nraft 10 delta-echo-foxtrot\n", 0o644)
	d0751WriteFile(t, filepath.Join(mainDir, ".trackers/z-nile", issueSub, "c0001.md"),
		"---\nid: c0001\ntype: chore\ntitle: Demo\nslug: demo\nraft: R0001\ndepends_on: []\nrisk: easy\nemergent: false\ndesign: ready\ncreated: 2026-12-23\nstatus: "+status+"\n---\n\n# c0001: Demo\n\n## Open to the human\nnone\n",
		0o644,
	)
	d0751WriteFile(t, filepath.Join(mainDir, ".trackers/z-nile", issueSub, "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	d0751WriteFile(t, filepath.Join(mainDir, ".trackers/z-nile", raftSub, "R0001.md"),
		"---\nid: R0001\ntype: chore\ntitle: Demo raft\nslug: demo-raft\nissues: [c0001]\ndesign: ready\ncreated: 2026-12-23\nstatus: "+status+"\nsingle: true\n---\n\n# R0001: Demo raft\n\n## Theme\nTest.\n\n## Order & dependencies\nc0001\n\n## Whole-raft design\nNone.\n\n## Open to the human\nnone\n",
		0o644,
	)
	d0751WriteFile(t, filepath.Join(mainDir, ".trackers/z-nile", raftSub, "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	d0751MustGit(t, realGit, mainDir, baseEnv, "add", "-A")
	d0751MustGit(t, realGit, mainDir, baseEnv, "commit", "-q", "-m", "seed")
	d0751MustGit(t, realGit, mainDir, baseEnv, "remote", "add", "origin", bare)
	d0751MustGit(t, realGit, mainDir, baseEnv, "push", "-q", "-u", "origin", "main")
	d0751MustGit(t, realGit, mainDir, baseEnv, "worktree", "add", "-q", "--detach", wtDir, "origin/main")

	// Write a tiny git shim strictly to:
	// 1. Log git switch invocations and optionally confine switch with Seatbelt denying main's .git/config(.lock).
	// 2. Strip -u from git push solely to isolate start.go's switch call from the separate sibling
	//    deliveryutil/recording.go:170 (PushAndOpenPR git push -u), which is outside d0751's scope.
	// switch itself runs straight through real git with no flags added or removed.
	sandboxLine := ""
	if d0751CanSandbox() {
		cfg := filepath.Join(mainDir, ".git", "config")
		cfgLock := cfg + ".lock"
		sandboxLine = `exec /usr/bin/sandbox-exec -p '(version 1)(allow default)(deny file-write* (literal "` + cfg + `") (literal "` + cfgLock + `"))' "` + realGit + `" "$@"`
	} else {
		sandboxLine = `exec "` + realGit + `" "$@"`
	}
	shimScript := `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "switch" ]]; then
  printf '%s\n' "$*" >> "` + switchLog + `"
  ` + sandboxLine + `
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
	shimBin := filepath.Join(shimDir, "git")
	d0751WriteFile(t, shimBin, shimScript, 0o755)

	startEnv := []string{
		"PATH=" + shimDir + ":" + filepath.Dir(realGit) + ":/usr/bin:/bin",
		"HOME=" + home,
		"GIT_PAGER=cat",
		"MANPAGER=cat",
		"PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
	}
	if !active {
		startEnv = append(startEnv, "PICKMAN_PUBLISH=0")
	}
	return d0751Fixture{
		znBin:     znBin,
		realGit:   realGit,
		mainDir:   mainDir,
		wtDir:     wtDir,
		shimBin:   shimBin,
		switchLog: switchLog,
		baseEnv:   baseEnv,
		startEnv:  startEnv,
	}
}

func d0751AssertNoTrackStart(t *testing.T, f d0751Fixture) {
	t.Helper()
	cfgPath := filepath.Join(f.mainDir, ".git", "config")
	before, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read git config before: %v", err)
	}

	code, stdout, stderr := d0751Run(t, f.wtDir, f.startEnv, f.znBin, "start", "R0001")
	if code != 0 {
		t.Fatalf("zn start R0001 exited %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	after, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read git config after: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("main .git/config changed during zn start:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	logBytes, err := os.ReadFile(f.switchLog)
	if err != nil {
		t.Fatalf("expected git switch invocation log: %v", err)
	}
	logText := string(logBytes)
	if !strings.Contains(logText, "--no-track") {
		t.Fatalf("git switch invocation missing --no-track: %q", strings.TrimSpace(logText))
	}

	const branch = "R0001/1/c0001"
	cur := d0751MustGit(t, f.realGit, f.wtDir, f.baseEnv, "branch", "--show-current")
	if cur != branch {
		t.Fatalf("current branch = %q, want %q", cur, branch)
	}
	subj := d0751MustGit(t, f.realGit, f.wtDir, f.baseEnv, "log", "-1", "--format=%s")
	if !strings.HasPrefix(subj, "tracker: start R0001") {
		t.Fatalf("HEAD commit subject = %q, want prefix %q", subj, "tracker: start R0001")
	}

	for _, key := range []string{"branch." + branch + ".remote", "branch." + branch + ".merge"} {
		kCode, kOut, _ := d0751Run(t, f.wtDir, f.baseEnv, f.realGit, "config", "--get", key)
		if kCode == 0 {
			t.Fatalf("unexpected upstream config %s = %q", key, strings.TrimSpace(kOut))
		}
	}
}

func TestD0751AC1_StartReadiedNoTrack(t *testing.T) {
	t.Parallel()
	f := d0751SetupFixture(t, true)
	d0751AssertNoTrackStart(t, f)
}

func TestD0751AC2_StartBacklogNoTrack(t *testing.T) {
	t.Parallel()
	f := d0751SetupFixture(t, false)
	d0751AssertNoTrackStart(t, f)
}
