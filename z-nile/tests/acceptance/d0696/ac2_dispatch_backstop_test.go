// d0696 AC2 (dispatch sibling): dispatch.backstop delegates to stagegate.Audit with zero scratch directories or files
// written under d.home and zero git archive / init / add / tar invocations, while preserving clean and audit-error
// verdicts. SEQUESTERED: check.sh runs it in a throwaway copy of z-nile/go under internal/cmd/dispatch.
package dispatch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0696DispatchRealGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func d0696DispatchGitSubcommand(fields []string) string {
	for i := 0; i < len(fields); i++ {
		arg := fields[i]
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
		if arg == "--" {
			return ""
		}
		switch arg {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env":
			i++
		}
	}
	return ""
}

func d0696DispatchSpy(t *testing.T, baseEnv []string) ([]string, string) {
	t.Helper()
	realGit := d0696DispatchRealGit(t)
	bin := t.TempDir()
	logFile := filepath.Join(bin, "git.log")
	gitSpy := `#!/usr/bin/env bash
printf '%s\n' "$*" >> "` + logFile + `"
exec "` + realGit + `" "$@"
`
	tarStub := `#!/usr/bin/env bash
echo "tar stub must not be called: $*" >&2
exit 99
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(gitSpy), 0o755); err != nil {
		t.Fatalf("write git spy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tar"), []byte(tarStub), 0o755); err != nil {
		t.Fatalf("write tar stub: %v", err)
	}
	env := make([]string, 0, len(baseEnv)+1)
	sawPath := false
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			sawPath = true
			env = append(env, "PATH="+bin+string(os.PathListSeparator)+filepath.Dir(realGit)+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		} else {
			env = append(env, kv)
		}
	}
	if !sawPath {
		env = append(env, "PATH="+bin+string(os.PathListSeparator)+filepath.Dir(realGit)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env, logFile
}

func d0696DispatchAssertNoExport(t *testing.T, home, logFile string) {
	t.Helper()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatalf("ReadDir(home): %v", err)
	}
	if len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("backstop wrote scratch entries under d.home: %v", names)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadFile(logFile): %v", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch d0696DispatchGitSubcommand(strings.Fields(line)) {
		case "archive", "init", "add":
			t.Fatalf("backstop ran forbidden git subcommand %q (full log:\n%s)", line, string(raw))
		}
	}
}

func TestD0696AC2_DispatchBackstopNoExport(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	d := r.dispatcher()
	main := need[string](t, "freshMain")(d.freshMain())
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"clean change", map[string]string{items + "c0010/notes.md": "x\n"}, ""},
		{"new audit error", map[string]string{items + "c0010/c0010.md": "no frontmatter\n"}, "its merge would add an audit error: "},
	}
	for _, tc := range cases {
		head := r.change("origin/main", tc.files)
		r.git(r.main, "fetch", "-q", r.other, head)
		spyEnv, logFile := d0696DispatchSpy(t, d.env.Environ)
		home := t.TempDir()
		prevEnv, prevHome := d.env.Environ, d.home
		d.env.Environ, d.home = spyEnv, home
		why, err := d.backstop(1, main, head, []string{".trackers/z-nile", ".trackers/demo"}, []string{"R0013"}, "")
		d.env.Environ, d.home = prevEnv, prevHome
		if err != nil {
			t.Fatalf("%s: backstop error: %v", tc.name, err)
		}
		d0696DispatchAssertNoExport(t, home, logFile)
		expectWhy(t, tc.name, why, tc.want)
	}
}
