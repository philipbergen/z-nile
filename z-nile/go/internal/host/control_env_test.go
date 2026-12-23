package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"znile/internal/gittest"
)

// controlEnv is the environment of a control step (d0607): git reads the fixture home's .gitconfig and no other
// config, the file Init's writes read as the user's global config. gittest.Env drops every inherited git setting (the
// session's GIT_CONFIG_GLOBAL, GIT_CONFIG_SYSTEM, GIT_CONFIG_NOSYSTEM, GIT_CONFIG_COUNT, GIT_CONFIG_PARAMETERS and
// XDG_CONFIG_HOME among them), and a name given here replaces its value there (exec keeps the last value of a name).
func controlEnv(t testing.TB, home string) []string {
	t.Helper()
	return gittest.Env(t, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"))
}

// hostileConfig is a git config that would stop every control step: its filter writes no marker, its hooks are nowhere.
const hostileConfig = "[core]\n\thooksPath = /dev/null\n[filter \"evil\"]\n\tsmudge = cat\n\trequired = false\n"

// gitConfigVars are the session's git config variables d0607 names, by the subtest that sets each alone, with a hostile
// value under dir (written there); "count" also sets the two entries it counts.
func gitConfigVars(t *testing.T, dir string) map[string][]string {
	t.Helper()
	bad := filepath.Join(dir, "hostile.gitconfig")
	if err := os.MkdirAll(filepath.Join(dir, "xdg", "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{bad, filepath.Join(dir, "xdg", "git", "config")} {
		if err := os.WriteFile(p, []byte(hostileConfig), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return map[string][]string{
		"global":   {"GIT_CONFIG_GLOBAL=" + bad},
		"system":   {"GIT_CONFIG_SYSTEM=" + bad},
		"nosystem": {"GIT_CONFIG_NOSYSTEM=0"},
		"count": {"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=filter.evil.smudge", "GIT_CONFIG_VALUE_0=cat",
			"GIT_CONFIG_KEY_1=core.hooksPath", "GIT_CONFIG_VALUE_1=/dev/null"},
		"xdg": {"XDG_CONFIG_HOME=" + filepath.Join(dir, "xdg")},
	}
}

// inherit makes the test's environment carry exactly set of the session's git config variables: every one of them
// is unset first (restored when the test ends), then set is given.
func inherit(t *testing.T, set []string) {
	t.Helper()
	for _, n := range []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_COUNT",
		"GIT_CONFIG_PARAMETERS", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_1",
		"XDG_CONFIG_HOME"} {
		t.Setenv(n, "")
		os.Unsetenv(n)
	}
	for _, kv := range set {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
}

// cases are none set, each set alone, and all set at once.
func gitConfigCases(t *testing.T) map[string][]string {
	t.Helper()
	vars := gitConfigVars(t, realTemp(t))
	cases := map[string][]string{"none": nil}
	var names []string
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		cases[name] = vars[name]
		cases["all"] = append(cases["all"], vars[name]...)
	}
	return cases
}

// d0607: a control step's git reads the fixture home's .gitconfig and no other config, whichever of the session's git
// config variables are set.
// serial: changes the process's environment (t.Setenv)
func TestControlEnvReadsOnlyTheFixtureConfig(t *testing.T) {
	for name, set := range gitConfigCases(t) {
		// serial: runs inside a serial test (changes the process's environment (t.Setenv))
		t.Run(name, func(t *testing.T) {
			inherit(t, set)
			home := realTemp(t)
			own := filepath.Join(home, ".gitconfig")
			if err := os.WriteFile(own, []byte("[zz]\n\tmine = fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("git", "config", "--list", "--show-origin")
			cmd.Dir = home
			cmd.Env = controlEnv(t, home)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v %s", err, out)
			}
			if !strings.Contains(string(out), "zz.mine=fixture") {
				t.Errorf("the fixture's config was not read:\n%s", out)
			}
			for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if !strings.HasPrefix(l, "file:"+own+"\t") {
					t.Errorf("git read config from outside the fixture's file: %s", l)
				}
			}
		})
	}
}

// d0607: the control steps of the Init tests run their program with none of the session's git config variables set
// and with all of them set to hostile values, so those tests prove what they claim in any session.
// serial: changes the process's environment (t.Setenv)
func TestInitControlsUnderInheritedGitConfig(t *testing.T) {
	cases := gitConfigCases(t)
	for _, name := range []string{"none", "all"} {
		// serial: runs inside a serial test (changes the process's environment (t.Setenv))
		t.Run(name, func(t *testing.T) {
			inherit(t, cases[name])
			// serial: runs inside a serial test (changes the process's environment (t.Setenv))
			t.Run("TestInitCheckoutIsOfTheScannedCommit", runInitCheckoutIsOfTheScannedCommit)
			// serial: runs inside a serial test (changes the process's environment (t.Setenv))
			t.Run("TestInitRunsNoGlobalHooks", runInitRunsNoGlobalHooks)
			// serial: runs inside a serial test (changes the process's environment (t.Setenv))
			t.Run("TestInitHostileTracker", runInitHostileTracker)
		})
	}
}

// d0607 (R5, R6): XDG_CONFIG_HOME in a control step is the fixture home's .config whatever the session carries (git
// ignores it while GIT_CONFIG_GLOBAL is set, so the origin check cannot see it), and the "all" case carries every
// variable, so the wrapper's hostile run is the one the design names.
// serial: changes the process's environment (t.Setenv)
func TestControlEnvPinsXDGAndAllCaseHasEveryVariable(t *testing.T) {
	cases := gitConfigCases(t)
	inherit(t, cases["all"])
	home := realTemp(t)
	want := "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")
	var got string
	for _, kv := range controlEnv(t, home) {
		if strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			got = kv
		}
	}
	if got != want {
		t.Errorf("control env has %q, want %q", got, want)
	}
	joined := strings.Join(cases["all"], "\n")
	for _, k := range []string{"GIT_CONFIG_GLOBAL=", "GIT_CONFIG_SYSTEM=", "GIT_CONFIG_NOSYSTEM=", "GIT_CONFIG_COUNT=", "XDG_CONFIG_HOME="} {
		if !strings.Contains(joined, k) {
			t.Errorf("the all case does not set %s", k)
		}
	}
}
