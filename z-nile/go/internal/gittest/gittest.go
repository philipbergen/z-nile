// Package gittest gives Go tests a git environment that the developer's own git configuration cannot reach: a fixture
// HOME and XDG_CONFIG_HOME, no global or system config, the real git (the dispatcher's z-nile/bin wrapper is dropped
// from PATH, as the Wave B tests do: it refuses a fixture's push to its own main), and an @example.invalid identity
// (zz-test: fixtures commit as <name>@example.invalid). `go test ./...` runs outside the spec runner's jail, so a signing key, a hooks path or an
// insteadOf in the person's ~/.gitconfig would otherwise change or break the tests.
package gittest

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Name and Email are the identity every fixture commit carries.
const (
	Name  = "test"
	Email = "test@example.invalid"
)

var homes sync.Map // testing.TB -> fixture home, one per test

// isolated names the variables Env always sets itself, dropping any inherited value.
var isolated = []string{
	"HOME", "PATH", "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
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
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME="+Name,
		"GIT_AUTHOR_EMAIL="+Email,
		"GIT_COMMITTER_NAME="+Name,
		"GIT_COMMITTER_EMAIL="+Email,
	)
	return append(out, extra...)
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
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// RealGit is the git binary a fixture runs: ZN_REAL_GIT when the dispatcher names it, else the first git on CleanPath.
func RealGit(t testing.TB) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	for _, seg := range filepath.SplitList(CleanPath()) {
		p := filepath.Join(seg, "git")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	t.Fatal("gittest: no git on PATH outside z-nile/bin")
	return ""
}
