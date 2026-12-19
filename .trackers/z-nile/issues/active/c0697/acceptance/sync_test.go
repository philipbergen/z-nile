package c0697_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	porttestFile = "z-nile/go/internal/porttest/port_golden_test.go"
	promotedFile = "z-nile/tests/acceptance/c0594/port_golden_test.go"
	oldLine      = `script) sh "$FAKE_DIR/script.sh" >> "$FAKE_DIR/log" 2>&1; echo "script=$?" >> "$FAKE_DIR/log"; ok ;;`
	newLine      = `script) bash "$FAKE_DIR/script.sh" >> "$FAKE_DIR/log" 2>&1; echo "script=$?" >> "$FAKE_DIR/log"; ok ;;`
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func runCmd(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s in %s failed: %v\n%s", name, strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

func acceptanceDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("C0697_ACCEPTANCE"); d != "" {
		return d
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}

func TestAC1_SyncedBashAndExactDiff(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	promotedPath := filepath.Join(root, filepath.FromSlash(promotedFile))
	gotBytes, err := os.ReadFile(promotedPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	if n := strings.Count(got, newLine); n != 1 {
		t.Errorf("%s contains the bash script line %d times, want 1", promotedFile, n)
	}
	if n := strings.Count(got, oldLine); n != 0 {
		t.Errorf("%s still contains the sh script line %d times, want 0", promotedFile, n)
	}

	if os.Getenv("C0697_SEQUESTERED") != "1" {
		return
	}
	porttestPath := filepath.Join(root, filepath.FromSlash(porttestFile))
	wantBytes, err := os.ReadFile(porttestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, wantBytes) {
		t.Errorf("%s is not byte-identical to %s", promotedFile, porttestFile)
	}

	git := gitBin()
	base := strings.TrimSpace(runCmd(t, root, git, "merge-base", "HEAD", "origin/main"))
	changed := strings.TrimSpace(runCmd(t, root, git, "diff", "--name-only", base, "--",
		"z-nile/tests/acceptance/c0594", "z-nile/go/internal/porttest"))
	if changed != promotedFile {
		t.Errorf("changed files under c0594/porttest since merge-base %s:\ngot:  %q\nwant: %q", base, changed, promotedFile)
	}

	diff := runCmd(t, root, git, "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", base, "--", promotedFile)
	lines := strings.Split(diff, "\n")
	hunkOK := false
	for i := 0; i+2 < len(lines); i++ {
		if (lines[i] == "@@ -215 +215 @@" || strings.HasPrefix(lines[i], "@@ -215 +215 @@ ")) &&
			lines[i+1] == "-"+oldLine &&
			lines[i+2] == "+"+newLine {
			hunkOK = true
			break
		}
	}
	if !hunkOK {
		t.Errorf("diff on %s since %s does not contain expected line-215 hunk:\nwant:\n@@ -215 +215 @@\n-%s\n+%s\ngot:\n%s",
			promotedFile, base, oldLine, newLine, diff)
	}
	var added, removed int
	for _, line := range lines {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			added++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			removed++
		}
	}
	if added != 1 || removed != 1 {
		t.Errorf("expected exactly 1 added and 1 removed line in %s diff, got +%d -%d:\n%s",
			promotedFile, added, removed, diff)
	}
}

func TestAC2_StandaloneHygiene(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	accDir := acceptanceDir(t)

	entries, err := os.ReadDir(accDir)
	if err != nil {
		t.Fatal(err)
	}
	var goFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".luau") {
			t.Errorf("acceptance directory holds Luau file %s (Go only)", name)
		}
		if strings.HasSuffix(name, ".go") {
			goFiles = append(goFiles, filepath.Join(accDir, name))
		}
	}

	checkFmt := append([]string{filepath.Join(root, filepath.FromSlash(promotedFile))}, goFiles...)
	if unfmt := strings.TrimSpace(runCmd(t, root, "gofmt", append([]string{"-l"}, checkFmt...)...)); unfmt != "" {
		t.Errorf("files not gofmt-clean:\n%s", unfmt)
	}

	c0594Dir := filepath.Join(root, "z-nile", "tests", "acceptance", "c0594")
	standalone := []string{"port_golden_test.go", "port_cases_test.go", "port_cases_run_test.go"}
	bin := filepath.Join(t.TempDir(), "c0594.test")
	runCmd(t, c0594Dir, "go", append([]string{"test", "-c", "-o", bin}, standalone...)...)
	runCmd(t, c0594Dir, "go", append([]string{"vet"}, standalone...)...)
}
