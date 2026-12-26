// Package gittest gives Go tests a git environment that the developer's own git configuration cannot reach: a fixture
// HOME and XDG_CONFIG_HOME, no system config and a global one that only turns background maintenance off, the real git
// (the dispatcher's z-nile/bin wrapper is dropped
// from PATH, as the Wave B tests do: it refuses a fixture's push to its own main), and an @example.invalid identity
// (zz-test: fixtures commit as <name>@example.invalid). `go test ./...` runs outside the spec runner's jail, so a signing key, a hooks path or an
// insteadOf in the person's ~/.gitconfig would otherwise change or break the tests.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"znile/internal/gitx"
)

// Name and Email are the identity every fixture commit carries.
const (
	Name  = "test"
	Email = "test@example.invalid"
)

var homes sync.Map // testing.TB -> fixture home, one per test

// isolated names the variables Env always sets itself, dropping any inherited value, those of a dispatched step, which no fixture may have
// (with the run's broker a fixture's publish asks the real dispatcher to push to the real main), and the gate's switches and cache
// folders: the watch net and `ZN_PROOF_CACHE=off ./zn done` export them, and a test that wants one sets it itself (R0319
// final-review-001 F3). The rest of a step's and a CLI session's variables go too (the check fence's STEP_VARS and
// CLI_VARS, ZN_ACTOR aside): a fixture's ./zn commit read under agy would ask the session's transcript for its model
// (R0338 final-review-001 F1).
var isolated = []string{
	"ZN_PUBLISH_BROKER", "ZN_PUBLISH_TOKEN", "ZN_DISPATCH", "ZN_DISPATCH_DIR", "ZN_AGENT_GH_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
	"ZN_CLI", "ZN_DISPATCH_CLI", "ZN_HEADLESS", "ZN_DISPATCH_HOME", "ZN_DISPATCHER_PID", "ZN_VIA",
	"CLAUDE_CODE_SESSION_ID", "KIMI_SESSION_ID", "GROK_SESSION_ID", "ZN_ACCOUNT",
	"ANTIGRAVITY_CONVERSATION_ID", "ANTIGRAVITY_APP_DATA_DIR", "ANTIGRAVITY_AGENT",
	"ZN_PROOF_CACHE", "ZN_PROOF_CACHE_DIR", "ZN_STATIC_CACHE", "ZN_STATIC_CACHE_DIR", "ZN_GO_TEST_CACHE", "ZN_LUAU_SPECS",
	"ZN_MUTANTS", "ZN_LESSONS_HARVEST", "ZN_PRE_CODE_APPROVAL", "ZN_STAGE_DIR", "ZN_STAGE_ROOT", "ZN_WORK_PROFILE",
	// the caller CLI's session, transcript and account names (fence.luau's CLI_VARS but the agent marker, and the
	// step's ZN_CLI): a test does not depend on which CLI runs go test (R0340 final-review-001 F6)
	"CLAUDE_CODE_SESSION_ID", "KIMI_SESSION_ID", "GROK_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID", "ANTIGRAVITY_APP_DATA_DIR",
	"ZN_CLI", "ZN_DISPATCH_CLI", "ZN_ACCOUNT",
	"HOME", "PATH", "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
}

// Env returns the process environment with git isolated under a per-test fixture home, followed by extra; a name extra
// sets is not inherited.
func Env(t testing.TB, extra ...string) []string {
	t.Helper()
	home := Home(t)
	// A command reads the first value of a name (cli.EnvLookup), so a name extra sets loses its inherited value here:
	// appending after it would leave the session's own value (its ZN_ACTOR, its ZN_LIVE) the one read.
	given := make(map[string]bool, len(extra))
	for _, kv := range extra {
		name, _, _ := strings.Cut(kv, "=")
		given[name] = true
	}
	out := make([]string, 0, len(os.Environ())+len(isolated)+len(extra))
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if keep(name) && !given[name] {
			out = append(out, kv)
		}
	}
	// rokit's tool shims (lune, stylua) find their store from HOME: point them at the person's own store, so a tool a
	// command runs still resolves while git reads nothing from the person's home.
	if _, set := os.LookupEnv("ROKIT_ROOT"); !set {
		if real, err := os.UserHomeDir(); err == nil && real != "" {
			out = append(out, "ROKIT_ROOT="+filepath.Join(real, ".rokit"))
		}
	}
	out = append(out,
		"PATH="+CleanPath(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME="+Name,
		"GIT_AUTHOR_EMAIL="+Email,
		"GIT_COMMITTER_NAME="+Name,
		"GIT_COMMITTER_EMAIL="+Email,
	)
	return append(out, extra...)
}

// Run runs the real git in dir and returns what it printed on stdout, trimmed; a failure ends the test. Its stderr is kept
// apart: in the spec runner's jail Apple's git shim warns there about a cache it cannot write.
func Run(t testing.TB, dir string, env []string, args ...string) string {
	t.Helper()
	var stderr strings.Builder
	cmd := exec.Command(RealGit(t), args...)
	cmd.Dir, cmd.Env, cmd.Stderr = dir, env, &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s%s", args, err, out, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// Home returns the test's fixture HOME, made once per test under t.TempDir().
func Home(t testing.TB) string {
	t.Helper()
	if h, ok := homes.Load(t); ok {
		return h.(string)
	}
	h := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(filepath.Join(h, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	// After a commit or a fetch git starts its maintenance in the background, which may still write into a repository while
	// the test's folder is removed.
	if err := os.WriteFile(filepath.Join(h, "gitconfig"), []byte("[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	homes.Store(t, h)
	t.Cleanup(func() { homes.Delete(t) })
	return h
}

func keep(name string) bool {
	for _, n := range isolated {
		if name == n {
			return false
		}
	}
	return true
}

// CleanPath is PATH without the dispatcher's z-nile/bin wrapper folder (/usr/bin:/bin when nothing else is left).
func CleanPath() string {
	kept := make([]string, 0)
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

// RealGit is the git binary a fixture runs: ZN_REAL_GIT when the dispatcher names it, else the first git on CleanPath.
func RealGit(t testing.TB) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return gitx.PreferRealGit(g)
	}
	for _, seg := range filepath.SplitList(CleanPath()) {
		p := filepath.Join(seg, "git")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return gitx.PreferRealGit(p)
		}
	}
	t.Fatal("gittest: no git on PATH outside z-nile/bin")
	return ""
}

// Checkouts is a throwaway repository as a tracker command meets it: a bare origin, the main checkout, and a worktree on the branch work.
type Checkouts struct {
	T                  testing.TB
	Env                []string
	Origin, Main, Work string
}

// NewCheckouts commits files in the main checkout, pushes them to origin's main and cuts the worktree from it.
func NewCheckouts(t testing.TB, files map[string]string) *Checkouts {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &Checkouts{T: t, Env: Env(t), Origin: filepath.Join(top, "origin.git"), Main: filepath.Join(top, "main"), Work: filepath.Join(top, "work")}
	c.Git(top, "init", "-q", "--bare", "-b", "main", c.Origin)
	c.Git(top, "init", "-q", "-b", "main", c.Main)
	c.Git(c.Main, "remote", "add", "origin", c.Origin)
	c.Commit(c.Main, "seed", files)
	c.Git(c.Main, "push", "-q", "-u", "origin", "main")
	c.Git(c.Main, "worktree", "add", "-q", "-b", "work", c.Work)
	return c
}

// Git runs git in dir.
func (c *Checkouts) Git(dir string, args ...string) string {
	c.T.Helper()
	return Run(c.T, dir, c.Env, args...)
}

// Write writes files under dir.
func (c *Checkouts) Write(dir string, files map[string]string) {
	c.T.Helper()
	for rel, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			c.T.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			c.T.Fatal(err)
		}
	}
}

// Commit writes files under dir and commits everything there.
func (c *Checkouts) Commit(dir, subject string, files map[string]string) {
	c.T.Helper()
	c.Write(dir, files)
	c.Git(dir, "add", "-A")
	c.Git(dir, "commit", "-q", "--allow-empty", "-m", subject)
}
