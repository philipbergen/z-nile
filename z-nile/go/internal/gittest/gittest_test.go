package gittest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/gitx"
)

// final-review-002 F1: a name Env is given replaces the session's value, which a command would otherwise read first;
// a name it is not given is inherited.
// serial: changes the process's environment (t.Setenv)
func TestEnvExtraReplacesTheInheritedValue(t *testing.T) {
	t.Setenv("ZN_LIVE", "on")
	t.Setenv("ZN_ACTOR", "agent:session effort high")
	env := Env(t, "ZN_LIVE=off")
	if got := cli.EnvLookup(env, "ZN_LIVE"); got != "off" {
		t.Fatalf("ZN_LIVE = %q, want the fixture's off", got)
	}
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "ZN_LIVE=") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("ZN_LIVE is set %d times", n)
	}
	if got := cli.EnvLookup(env, "ZN_ACTOR"); got != "agent:session effort high" {
		t.Fatalf("a name Env is not given must be inherited: ZN_ACTOR = %q", got)
	}
	if got := cli.EnvLookup(env, "GIT_AUTHOR_EMAIL"); got != Email {
		t.Fatalf("GIT_AUTHOR_EMAIL = %q", got)
	}
}

// A commit starts no maintenance of git's own: it would write into the repository while the test's folder is removed.
func TestNoBackgroundMaintenance(t *testing.T) {
	t.Parallel()
	dir, env := t.TempDir(), Env(t)
	Run(t, dir, env, "init", "-q", "-b", "main")
	trace := t.TempDir() + "/trace"
	Run(t, dir, append(env, "GIT_TRACE="+trace), "commit", "-q", "--allow-empty", "-m", "x")
	raw, err := os.ReadFile(trace)
	if err != nil || !strings.Contains(string(raw), "commit") || strings.Contains(string(raw), "maintenance run") {
		t.Errorf("%v: git ran\n%s", err, raw)
	}
}

// A test run inside a dispatched step reaches neither the run's broker, which would take its publish for the step's, nor the agent's credential.
// serial: changes the process's environment (t.Setenv)
func TestEnvDropsTheStep(t *testing.T) {
	names := []string{"ZN_PUBLISH_BROKER", "ZN_PUBLISH_TOKEN", "ZN_DISPATCH", "ZN_DISPATCH_DIR", "ZN_AGENT_GH_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
		"ZN_CLI", "ZN_DISPATCH_CLI", "ZN_HEADLESS", "ZN_DISPATCH_HOME", "ZN_DISPATCHER_PID", "ZN_VIA", "ZN_STAGE_DIR", "ZN_STAGE_ROOT", "ZN_WORK_PROFILE",
		"CLAUDE_CODE_SESSION_ID", "KIMI_SESSION_ID", "GROK_SESSION_ID", "ZN_ACCOUNT",
		"ANTIGRAVITY_CONVERSATION_ID", "ANTIGRAVITY_APP_DATA_DIR", "ANTIGRAVITY_AGENT"}
	for _, name := range names {
		t.Setenv(name, "the-step's")
	}
	for _, kv := range Env(t, "ZN_DISPATCH=given") {
		if name, value, _ := strings.Cut(kv, "="); strings.Contains(value, "the-step's") || name == "ZN_DISPATCH" && value != "given" {
			t.Errorf("a fixture inherits %s", kv)
		}
	}
}

// serial: changes the process's environment (t.Setenv)
func TestCleanPathAndRealGitPreferDarwinMachOGit(t *testing.T) {
	if runtime.GOOS != "darwin" || !gitx.IsXcrunGitShim("/usr/bin/git") {
		t.Skip("darwin xcrun shim only")
	}
	want := gitx.PreferRealGit("/usr/bin/git")
	if want == "/usr/bin/git" {
		t.Skip("no developer-dir git on host")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("ZN_REAL_GIT", "")
	if got := RealGit(t); got != want {
		t.Fatalf("RealGit = %q, want %q", got, want)
	}
	wantDir := filepath.Dir(want)
	if cp := CleanPath(); !strings.HasPrefix(cp, wantDir+":/usr/bin") {
		t.Fatalf("CleanPath = %q, want %s ahead of /usr/bin", cp, wantDir)
	}
}
