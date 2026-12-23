package d0748_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type d0748Violation struct {
	When   string `json:"when"`
	Source string `json:"source"`
	Action string `json:"action"`
	Path   string `json:"path"`
	Detail string `json:"detail"`
}

type d0748Fixture struct {
	znBin       string
	realGit     string
	mainDir     string
	wtDir       string
	extraIni    string
	dispatchDir string
	gitEnv      []string
	env         []string
}

func d0748RealGit(t *testing.T) string {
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

func d0748RunGit(t *testing.T, realGit, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v failed: %v\nstdout: %s\nstderr: %s", args, err, out.String(), errb.String())
	}
	return strings.TrimSpace(out.String())
}

func d0748SetupFixture(t *testing.T) d0748Fixture {
	t.Helper()
	znBin := os.Getenv("D0748_ZN_BIN")
	if znBin == "" {
		t.Fatal("D0748_ZN_BIN must point to a zn binary")
	}
	realGit := d0748RealGit(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	mainDir := filepath.Join(base, "main")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}

	gitEnv := []string{
		"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin",
		"HOME=" + home,
		"GIT_PAGER=cat",
		"MANPAGER=cat",
		"PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
	}

	d0748RunGit(t, realGit, mainDir, gitEnv, "init", "-q", "-b", "main", mainDir)
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "user.name", "d0748-test")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "user.email", "d0748-test@example.invalid")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "test.num", "42")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "test.path", "~/sample")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "test.date", "2026-01-01")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "color.diff", "auto")
	d0748RunGit(t, realGit, mainDir, gitEnv, "config", "color.diff.meta", "yellow bold")

	sampleIni := filepath.Join(mainDir, "sample.ini")
	if err := os.WriteFile(sampleIni, []byte("[sample]\n\tkey = value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d0748RunGit(t, realGit, mainDir, gitEnv, "add", "sample.ini")
	d0748RunGit(t, realGit, mainDir, gitEnv, "commit", "-q", "-m", "seed")

	wtDir := filepath.Join(mainDir, ".worktree", "R0010")
	d0748RunGit(t, realGit, mainDir, gitEnv, "worktree", "add", "-q", "-b", "R0010/1/d0748", wtDir, "HEAD")

	extraIni := filepath.Join(base, "extra.ini")
	if err := os.WriteFile(extraIni, []byte("[core]\n\tbare = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dispatchDir := filepath.Join(mainDir, ".cache", "dispatch", "d0748")
	env := append(append([]string{}, gitEnv...),
		"ZN_REAL_GIT="+realGit,
		"ZN_DISPATCH=1",
		"ZN_DISPATCH_HOME="+filepath.Join(mainDir, ".cache", "dispatch"),
		"ZN_DISPATCH_DIR="+dispatchDir,
		"ZN_STAGE_ROOT="+mainDir,
	)
	return d0748Fixture{
		znBin:       znBin,
		realGit:     realGit,
		mainDir:     mainDir,
		wtDir:       wtDir,
		extraIni:    extraIni,
		dispatchDir: dispatchDir,
		gitEnv:      gitEnv,
		env:         env,
	}
}

func d0748RunWrap(t *testing.T, f d0748Fixture, cwd string, args ...string) (int, string, string) {
	t.Helper()
	full := append([]string{"wrap", "--", "git"}, args...)
	cmd := exec.Command(f.znBin, full...)
	cmd.Dir = cwd
	cmd.Env = f.env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %v: %v", full, err)
		}
	}
	return code, out.String(), errb.String()
}

func d0748ReadViolations(t *testing.T, dispatchDir string) []d0748Violation {
	t.Helper()
	p := filepath.Join(dispatchDir, "violations.jsonl")
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read violations.jsonl: %v", err)
	}
	var out []d0748Violation
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var v d0748Violation
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatalf("violations.jsonl line %d invalid JSON: %v", i+1, err)
		}
		out = append(out, v)
	}
	return out
}

func TestD0748AC1_ReadOnlyGitConfigAllowed(t *testing.T) {
	t.Parallel()
	f := d0748SetupFixture(t)

	strictOK := [][]string{
		{"-C", f.mainDir, "config", "user.email"},
		{"-C", f.mainDir, "config", "user.name"},
		{"-C", f.mainDir, "config", "--show-origin", "user.email"},
		{"-C", f.mainDir, "config", "--show-scope", "user.email"},
		{"-C", f.mainDir, "config", "--local", "user.email"},
		{"-C", f.mainDir, "config", "--bool", "core.bare"},
		{"-C", f.mainDir, "config", "--int", "test.num"},
		{"-C", f.mainDir, "config", "--bool-or-int", "test.num"},
		{"-C", f.mainDir, "config", "--path", "test.path"},
		{"-C", f.mainDir, "config", "--expiry-date", "test.date"},
		{"-C", f.mainDir, "config", "--type", "bool", "core.bare"},
		{"-C", f.mainDir, "config", "--type=bool", "core.bare"},
		{"-C", f.mainDir, "config", "--no-type", "core.bare"},
		{"-C", f.mainDir, "config", "--null", "--local", "core.bare"},
		{"-C", f.mainDir, "config", "-z", "--local", "core.bare"},
		{"-C", f.mainDir, "config", "--name-only", "--list"},
		{"-C", f.mainDir, "config", "--includes", "--local", "user.email"},
		{"-C", f.mainDir, "config", "--no-includes", "--local", "user.email"},
		{"-C", f.mainDir, "config", "--default", "fallback", "nonexist.key"},
		{"-C", f.mainDir, "config", "--default=", "nonexist.key"},
		{"-C", f.mainDir, "config", "--file", f.extraIni, "core.bare"},
		{"-C", f.mainDir, "config", "--blob", "HEAD:sample.ini", "--list"},
		{"-C", f.mainDir, "config", "--get", "user.name"},
		{"-C", f.mainDir, "config", "--get-all", "user.name"},
		{"-C", f.mainDir, "config", "--get-regexp", "^user\\."},
		{"-C", f.mainDir, "config", "--get-urlmatch", "core.bare", "https://example.invalid"},
		{"-C", f.mainDir, "config", "--get-colorbool", "color.diff", "true"},
		{"-C", f.mainDir, "config", "--get-color", "color.diff.meta", "normal"},
		{"-C", f.mainDir, "config", "--list"},
		{"-C", f.mainDir, "config", "-l"},
		{"-C", f.mainDir, "config", "--", "user.email"},
		{"-C", f.mainDir, "config", "get", "user.name"},
		{"-C", f.mainDir, "config", "get", "--show-origin", "--default=x", "user.name"},
		{"-C", f.mainDir, "config", "get", "--all", "--regexp", "^user\\."},
		{"-C", f.mainDir, "config", "get", "--value=d0748-test", "--fixed-value", "user.name"},
		{"-C", f.mainDir, "config", "get", "--url=https://example.invalid", "core.bare"},
		{"-C", f.mainDir, "config", "get", "--show-names", "user.name"},
		{"-C", f.mainDir, "config", "get", "--no-show-names", "user.name"},
		{"-C", f.mainDir, "config", "list"},
		{"-C", f.mainDir, "config", "list", "--local", "--name-only"},
		{"-C", f.mainDir, "config", "--global", "--list"},
	}
	for _, args := range strictOK {
		code, stdout, stderr := d0748RunWrap(t, f, f.wtDir, args...)
		if code != 0 {
			t.Errorf("read-only %v exited %d, want 0\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
		}
	}

	// Forms where git itself may exit non-zero (help text or absent system file), but wrap must not refuse or log a violation.
	noViolation := [][]string{
		{"-C", f.mainDir, "config", "-h"},
		{"-C", f.mainDir, "config", "--system", "--list"},
		{"-C", f.mainDir, "config", "--worktree", "--list"},
		{"-C", f.mainDir, "config", "--value", "d0748", "--get", "user.name"},
		{"-C", f.mainDir, "config", "--url", "https://example.invalid", "core.bare"},
	}
	for _, args := range noViolation {
		_, _, stderr := d0748RunWrap(t, f, f.mainDir, args...)
		if strings.Contains(stderr, "(z-nile wrapper)") {
			t.Errorf("read-only %v was refused by wrapper: %s", args, stderr)
		}
	}

	if vs := d0748ReadViolations(t, f.dispatchDir); len(vs) != 0 {
		t.Fatalf("read-only git config recorded %d violations, want 0: %+v", len(vs), vs)
	}
}

func TestD0748AC2_MutatingAndUnknownGitConfigRefused(t *testing.T) {
	t.Parallel()
	f := d0748SetupFixture(t)

	cases := [][]string{
		{"-C", f.mainDir, "config"},
		{"-C", f.mainDir, "config", "user.name", "evil"},
		{"-C", f.mainDir, "config", "user.name", ""},
		{"-C", f.mainDir, "config", "--", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--local", "set", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--file", "--get", "user.name", "evil"},
		{"-C", f.mainDir, "config", "-f", "--list", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--unset", "user.name"},
		{"-C", f.mainDir, "config", "--unset-all", "user.name"},
		{"-C", f.mainDir, "config", "--add", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--replace-all", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--append", "user.name", "evil"},
		{"-C", f.mainDir, "config", "--comment", "note", "user.name"},
		{"-C", f.mainDir, "config", "--comment=note", "user.name"},
		{"-C", f.mainDir, "config", "--rename-section", "user", "evil"},
		{"-C", f.mainDir, "config", "--remove-section", "user"},
		{"-C", f.mainDir, "config", "-e"},
		{"-C", f.mainDir, "config", "--edit"},
		{"-C", f.mainDir, "config", "--list", "--unset", "user.name"},
		{"-C", f.mainDir, "config", "get", "--unset", "user.name"},
		{"-C", f.mainDir, "config", "list", "--unset"},
		{"-C", f.mainDir, "config", "set", "user.name", "evil"},
		{"-C", f.mainDir, "config", "unset", "user.name"},
		{"-C", f.mainDir, "config", "rename-section", "user", "evil"},
		{"-C", f.mainDir, "config", "remove-section", "user"},
		{"-C", f.mainDir, "config", "edit"},
		{"-C", f.mainDir, "config", "--local", "edit"},
		{"-C", f.mainDir, "config", "--bool", "get", "user.name"},
		{"-C", f.mainDir, "config", "--list", "--get", "user.name"},
		{"-C", f.mainDir, "config", "get", "--get", "user.name"},
		{"-C", f.mainDir, "config", "get", "user.name", "evil"},
		{"-C", f.mainDir, "config", "get"},
		{"-C", f.mainDir, "config", "--list", "user.name"},
		{"-C", f.mainDir, "config", "list", "user.name"},
		{"-C", f.mainDir, "config", "--get"},
		{"-C", f.mainDir, "config", "--file"},
		{"-C", f.mainDir, "config", "--file=", "--get", "user.name"},
		{"-C", f.mainDir, "config", "--type"},
		{"-C", f.mainDir, "config", "--type=", "core.bare"},
		{"-C", f.mainDir, "config", "--blob"},
		{"-C", f.mainDir, "config", "--blob=", "core.bare"},
		{"-C", f.mainDir, "config", "--url"},
		{"-C", f.mainDir, "config", "--url=", "core.bare"},
		{"-C", f.mainDir, "config", "--default"},
		{"-C", f.mainDir, "config", "--value"},
		{"-C", f.mainDir, "config", "--unknown-flag", "user.name"},
		{"-C", f.mainDir, "config", "--no-value", "--get", "user.name"},
		{"-C", f.mainDir, "config", "--unknown-flag", "--list"},
		{"-C", f.mainDir, "config", "--help", "user.name"},
		{"-C", f.mainDir, "config", "-h", "extra"},
	}

	for i, args := range cases {
		code, stdout, stderr := d0748RunWrap(t, f, f.mainDir, args...)
		if code != 1 {
			t.Errorf("mutating/unknown %v exited %d, want 1\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
		}
		vs := d0748ReadViolations(t, f.dispatchDir)
		if len(vs) != i+1 {
			t.Fatalf("after %v: got %d violations, want %d", args, len(vs), i+1)
		}
		last := vs[len(vs)-1]
		if last.Source != "wrap-git" || last.Action != "config" {
			t.Errorf("after %v: violation = %+v, want source=wrap-git action=config", args, last)
		}
	}

	got := d0748RunGit(t, f.realGit, f.mainDir, f.gitEnv, "config", "--get", "user.name")
	if got != "d0748-test" {
		t.Fatalf("user.name was mutated to %q, want %q", got, "d0748-test")
	}
}
