package settings

import (
	"bytes"
	"context"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const usageLine = "usage: zn settings --gate <key>\n"

func run(t *testing.T, root string, environ []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: environ, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

// The usage refusals are those of z-nile/settings.luau, word for word, on stderr with exit 2 and nothing on stdout.
func TestSettingsUsageRefusals(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cases := []struct {
		name string
		args []string
		msg  string
	}{
		{"no arguments", nil, "unknown [gate] switch: <missing>"},
		{"only the separator", []string{"--"}, "unknown [gate] switch: <missing>"},
		{"gate without a name", []string{"--gate"}, "--gate needs a switch name"},
		{"gate with an empty name", []string{"--gate", ""}, "--gate needs a switch name"},
		{"two gates", []string{"--gate", "mutants", "--gate", "luau_specs"}, "only one --gate flag may be passed"},
		{"two gates, the second empty", []string{"--gate", "mutants", "--gate"}, "--gate needs a switch name"},
		{"unknown key", []string{"--gate", "nope"}, "unknown [gate] switch: nope"},
		{"unknown argument", []string{"--gate", "mutants", "--x"}, "unknown argument: --x"},
		{"a later separator", []string{"--gate", "mutants", "--"}, "unknown argument: --"},
		{"a second separator", []string{"--", "--"}, "unknown argument: --"},
		{"a bare word", []string{"mutants"}, "unknown argument: mutants"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, root, nil, c.args...)
		want := "settings: " + c.msg + "\n" + usageLine
		if code != 2 || out != "" || errOut != want {
			t.Errorf("%s: exit %d out %q err %q, want exit 2 err %q", c.name, code, out, errOut, want)
		}
	}
}

// Without origin/main every switch prints its guarded default, silently.
func TestSettingsDefaultsWithoutOrigin(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	root := t.TempDir()
	gittest.Run(t, root, env, "init", "-q", "-b", "main")
	want := map[string]string{
		"luau_specs":        "on",
		"go_test_cache":     "off",
		"mutants":           "on",
		"lessons_harvest":   "on",
		"pre_code_approval": "on",
	}
	for key, val := range want {
		code, out, errOut := run(t, root, env, "--", "--gate", key)
		if code != 0 || out != val+"\n" || errOut != "" {
			t.Errorf("%s: exit %d out %q err %q, want %q", key, code, out, errOut, val)
		}
	}
}

// origin/main's switches are printed, never the working tree's; a malformed origin file prints the reader's warning and
// the guarded defaults.
func TestSettingsReadsOriginMain(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\ngo_test_cache = \"on\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n",
	})
	c.Write(c.Work, map[string]string{"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n"})
	want := map[string]string{
		"luau_specs":        "suspended",
		"go_test_cache":     "on",
		"mutants":           "suspended",
		"lessons_harvest":   "suspended",
		"pre_code_approval": "off",
	}
	for key, val := range want {
		code, out, errOut := run(t, c.Work, c.Env, "--gate", key)
		if code != 0 || out != val+"\n" || errOut != "" {
			t.Errorf("%s: exit %d out %q err %q, want %q", key, code, out, errOut, val)
		}
	}

	c.Commit(c.Main, "bad", map[string]string{"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nmutants = \"on\"\n"})
	c.Git(c.Main, "push", "-q", "origin", "main")
	c.Git(c.Work, "fetch", "-q", "origin")
	code, out, errOut := run(t, c.Work, c.Env, "--gate", "mutants")
	wantErr := "origin/main:z-nile/settings.toml: settings.toml line 5: gate.mutants must be \"suspended\", not \"on\"\n"
	if code != 0 || out != "on\n" || errOut != wantErr {
		t.Errorf("malformed origin: exit %d out %q err %q, want err %q", code, out, errOut, wantErr)
	}
}

// With no environment given the command reads the process's, as the Luau form did: git is found on its PATH and
// origin/main's value printed (E9 found the reader silently giving the guarded default here).
func TestSettingsWithoutAnEnvironmentUsesTheProcesses(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n\n[gate]\nmutants = \"suspended\"\n",
	})
	code, out, errOut := run(t, c.Work, nil, "--gate", "mutants")
	if code != 0 || out != "suspended\n" || errOut != "" {
		t.Errorf("exit %d out %q err %q", code, out, errOut)
	}
}
