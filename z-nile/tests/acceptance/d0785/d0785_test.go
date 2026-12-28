// Acceptance checks for d0785: z-nile/check.sh uses process substitution instead of Bash 3.2
// here-strings (which create temp files in /tmp and fail inside a macOS jail) and guards
// ${go_test_pkgs[*]-} so --plan stays safe when go_test_pkgs is empty.
package d0785

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("D0785_REPO_TOP")); env != "" {
		return env
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "check.sh")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/check.sh above %s", wd)
		}
	}
}

func runBash(t *testing.T, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("/bin/bash", args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run /bin/bash %v: %v", args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dst, err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("readdir %s: %v", src, err)
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyDir(t, s, d)
			continue
		}
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatalf("read %s: %v", s, err)
		}
		info, err := e.Info()
		if err != nil {
			t.Fatalf("stat %s: %v", s, err)
		}
		writeFile(t, d, string(b), info.Mode())
	}
}

func filterEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if v == "" {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func stripComments(src string) []struct {
	num  int
	text string
} {
	var out []struct {
		num  int
		text string
	}
	for i, line := range strings.Split(src, "\n") {
		trim := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trim, "#") {
			continue
		}
		out = append(out, struct {
			num  int
			text string
		}{num: i + 1, text: line})
	}
	return out
}

func makePlanFixture(t *testing.T, root string) (repo string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	repo = filepath.Join(tmp, "repo")
	workTmp := filepath.Join(tmp, "tmp")
	stubBin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(workTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stubBin, 0o755); err != nil {
		t.Fatal(err)
	}

	checkSrc, err := os.ReadFile(filepath.Join(root, "z-nile", "check.sh"))
	if err != nil {
		t.Fatalf("read z-nile/check.sh: %v", err)
	}
	writeFile(t, filepath.Join(repo, "z-nile", "check.sh"), string(checkSrc), 0o755)
	copyDir(t, filepath.Join(root, "z-nile", "lib"), filepath.Join(repo, "z-nile", "lib"))

	// Minimal z-nile/go layout so check.sh invokes cmd/goaffected via the stub go binary.
	writeFile(t, filepath.Join(repo, "z-nile", "go", "go.mod"), "module znile\n\ngo 1.24\n", 0o644)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "go", "cmd", "goaffected"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Bait file to detect accidental glob expansion of ./internal/glob/*
	writeFile(t, filepath.Join(repo, "z-nile", "go", "internal", "glob", "oops"), "bait\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"), "[projects.z-nile]\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".luaurc"), "{}\n", 0o644)

	// Stub go returns multiline packages including blank line, root ".", and glob literal.
	goStub := `#!/bin/sh
if [ "$1" = version ]; then echo "go version go1.24.0 darwin/arm64"; exit 0; fi
if [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo "go1.24.0"; exit 0; fi
if [ "$1" = run ] && [ "$2" = ./cmd/goaffected ]; then
  printf './internal/alpha\n\n./internal/beta\n.\n./internal/glob/*\n'
  exit 0
fi
exit 0
`
	writeFile(t, filepath.Join(stubBin, "go"), goStub, 0o755)

	znStub := `#!/bin/sh
case "$1" in
  roots)
    if [ "${2:-}" = --projects ]; then
      printf 'z-nile\tz-nile\t.trackers/z-nile\n'
    else
      echo z-nile
    fi
    exit 0
    ;;
  affected)
    for a in "$@"; do
      if [ "$a" = --go ]; then
        printf './internal/alpha\n\n./internal/beta\n.\n./internal/glob/*\n'
        exit 0
      fi
    done
    echo no
    exit 0
    ;;
  *)
    exit 0
    ;;
esac
`
	writeFile(t, filepath.Join(stubBin, "zn"), znStub, 0o755)
	writeFile(t, filepath.Join(repo, "zn"), znStub, 0o755)

	// Initialize a tiny git repo with a clean origin/main so check.sh takes its normal git path.
	gitEnv := filterEnv(os.Environ(), map[string]string{
		"GIT_AUTHOR_NAME":     "test",
		"GIT_AUTHOR_EMAIL":    "test@example.invalid",
		"GIT_COMMITTER_NAME":  "test",
		"GIT_COMMITTER_EMAIL": "test@example.invalid",
	})
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-q", "-m", "fixture"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = gitEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	env = filterEnv(os.Environ(), map[string]string{
		"PATH":            stubBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"TMPDIR":          workTmp,
		"GOTMPDIR":        filepath.Join(workTmp, "gotmp"),
		"GOCACHE":         filepath.Join(workTmp, "gocache"),
		"ZN_GO_BIN":       filepath.Join(stubBin, "zn"),
		"ZN_MEASURED":     "1",
		"ZN_PROOF_CACHE":  "off",
		"ZN_STATIC_CACHE": "off",
		"ZN_LIVE":         "off",
		"ZN_SCRATCH_DIR":  "",
	})
	if err := os.MkdirAll(filepath.Join(workTmp, "gotmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workTmp, "gocache"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo, env
}

func TestD0785AC1_GoAffectedPlanUsesProcessSubstitution(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	checkPath := filepath.Join(root, "z-nile", "check.sh")
	raw, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatalf("read %s: %v", checkPath, err)
	}
	src := string(raw)

	// 1. Structural contract: go_sel loop uses process substitution, not a here-string.
	var goSelLoopLine string
	var goTestPrintfLine string
	for _, l := range stripComments(src) {
		if strings.Contains(l.text, "go_sel") && strings.Contains(l.text, "done ") {
			goSelLoopLine = strings.TrimSpace(l.text)
		}
		if strings.Contains(l.text, "go test: pickman_signal_jail -- go test") {
			goTestPrintfLine = strings.TrimSpace(l.text)
		}
	}
	if goSelLoopLine == "" {
		t.Fatalf("%s: could not find go_sel loop terminator line", checkPath)
	}
	if strings.Contains(goSelLoopLine, "<<<") {
		t.Errorf("%s: go_sel loop still uses a Bash here-string: %s", checkPath, goSelLoopLine)
	}
	if !strings.Contains(goSelLoopLine, "< <(") {
		t.Errorf("%s: go_sel loop must use process substitution (< <(...)), got: %s", checkPath, goSelLoopLine)
	}

	// 2. Empty go_test_pkgs safety: the go test: printf line must not crash under set -euo pipefail.
	if goTestPrintfLine == "" {
		t.Fatalf("%s: could not find go test: plan printf line", checkPath)
	}
	emptyScript := fmt.Sprintf("set -euo pipefail\ngo_test_pkgs=()\n%s\n", goTestPrintfLine)
	code, out, errOut := runBash(t, root, nil, "-c", emptyScript)
	if code != 0 {
		t.Errorf("go test: printf line failed with empty go_test_pkgs (exit %d): stdout=%q stderr=%q line=%q", code, out, errOut, goTestPrintfLine)
	}

	// 3. Redirection kind check: verify the extracted go_sel redirection delivers stdin via a pipe (no /tmp file).
	if idx := strings.Index(goSelLoopLine, "done "); idx >= 0 {
		redir := strings.TrimSpace(strings.TrimPrefix(goSelLoopLine[idx:], "done"))
		pipeScript := fmt.Sprintf("set -euo pipefail\ngo_sel='alpha'\n{ test -p /dev/fd/0; } %s\n", redir)
		if c, o, e := runBash(t, root, nil, "-c", pipeScript); c != 0 {
			t.Errorf("go_sel redirection %q does not feed stdin via a pipe (exit %d): stdout=%q stderr=%q", redir, c, o, e)
		}
	}

	// 4. End-to-end --affected --plan under /bin/bash with multiline go_sel fixture.
	repo, env := makePlanFixture(t, root)
	wantLine := "go test: pickman_signal_jail -- go test ./internal/alpha ./internal/beta . ./internal/glob/* in z-nile/go"
	c, o, e := runBash(t, repo, env, "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan")
	if c != 0 {
		t.Errorf("plan: exit %d\nstdout=%s\nstderr=%s", c, o, e)
		return
	}
	if !strings.Contains(o, wantLine) {
		t.Errorf("plan: missing expected line %q\nstdout=%s\nstderr=%s", wantLine, o, e)
	}
	if !strings.Contains(o, "go build: znlive") {
		t.Errorf("plan: missing 'go build: znlive'\nstdout=%s\nstderr=%s", o, e)
	}
}

func TestD0785AC2_NoHereStringsAndRecordReadParity(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	checkPath := filepath.Join(root, "z-nile", "check.sh")
	raw, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatalf("read %s: %v", checkPath, err)
	}
	src := string(raw)

	// 1. No Bash here-strings (<<<) remain anywhere in z-nile/check.sh.
	var offending []string
	var recReadLine string
	readRe := regexp.MustCompile(`IFS='\|'\s+read\s+-r\s+rc_kind\s+rc_home\s+rc_proj\s+rc_key\b`)
	for _, l := range stripComments(src) {
		if strings.Contains(l.text, "<<<") {
			offending = append(offending, fmt.Sprintf("line %d: %s", l.num, strings.TrimSpace(l.text)))
		}
		if readRe.MatchString(l.text) {
			recReadLine = strings.TrimSpace(l.text)
		}
	}
	if len(offending) > 0 {
		t.Errorf("%s still contains Bash here-string(s):\n%s", checkPath, strings.Join(offending, "\n"))
	}

	// 2. Runtime parity of the pending_cache_records read line extracted from z-nile/check.sh.
	if recReadLine == "" {
		t.Fatalf("%s: could not find pending_cache_records IFS='|' read line", checkPath)
	}
	if strings.Contains(recReadLine, "<<<") || !strings.Contains(recReadLine, "< <(") {
		t.Errorf("%s: pending_cache_records read must use process substitution (< <(...)), got: %s", checkPath, recReadLine)
	}
	cases := []struct {
		rec  string
		want string
	}{
		{"stylua|z-nile||abc123", "[stylua]|[z-nile]|[]|[abc123]"},
		{"rojo|pickman|default.project.json|deadbeef", "[rojo]|[pickman]|[default.project.json]|[deadbeef]"},
		{"stylua|z-nile||", "[stylua]|[z-nile]|[]|[]"},
	}
	for _, tc := range cases {
		script := fmt.Sprintf("set -euo pipefail\nrec=%q\n%s\nprintf '[%%s]|[%%s]|[%%s]|[%%s]' \"$rc_kind\" \"$rc_home\" \"$rc_proj\" \"$rc_key\"\n", tc.rec, recReadLine)
		code, out, errOut := runBash(t, root, nil, "-c", script)
		if code != 0 || out != tc.want {
			t.Errorf("record read %q: code=%d got=%q want=%q stderr=%q", tc.rec, code, out, tc.want, errOut)
		}
	}

	// 3. Syntax check under macOS /bin/bash.
	if code, out, errOut := runBash(t, root, nil, "-n", checkPath); code != 0 {
		t.Errorf("/bin/bash -n %s failed (exit %d): stdout=%q stderr=%q", checkPath, code, out, errOut)
	}
}
