package c0896_test

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	oldBoardTemplate = `fx.write("z-nile/templates/board.html", "<html>{{MARKED}}{{NOTICE}}{{STATS}}<script type=\"application/json\" id=\"board-data\">{{DATA}}</script></html>")`
	newBoardTemplate = `fx.write("z-nile/templates/board.html", "<html><script>{{MARKED}}</script>{{NOTICE}}{{STATS}}<script type=\"application/json\" id=\"board-data\">{{DATA}}</script></html>")`
	oldBoardCall     = `fx.znRun(fx.main, nil, "board", "--out", boardPath)`
	newBoardCall     = `fx.znRun(fx.main, nil, "board", "-O", "--out", boardPath)`
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("C0896_TOP"); root != "" {
		return root
	}
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatalf("could not locate repo root from %s", wd)
		}
	}
}

func targetFile(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("C0896_TARGET"); p != "" {
		return p
	}
	return filepath.Join(repoRoot(t), "z-nile", "tests", "acceptance", "c0250", "cli_block_resolve_test.go")
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		info, err := d.Info()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
}

func TestC0896AC1_BoardTestDoesNotLaunchBrowserAndWrapsMarked(t *testing.T) {
	top := repoRoot(t)
	target := targetFile(t)
	srcBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read %s: %v", target, err)
	}
	src := string(srcBytes)

	if !strings.Contains(src, "<script>{{MARKED}}</script>") {
		t.Errorf("%s: board.html fixture does not wrap {{MARKED}} in <script>{{MARKED}}</script>", target)
	}
	if strings.Contains(src, "<html>{{MARKED}}") {
		t.Errorf("%s: board.html fixture still contains bare {{MARKED}} without <script> tags", target)
	}
	if strings.Contains(src, oldBoardCall) {
		t.Errorf("%s: zn board --out call still omits -O", target)
	}
	if !strings.Contains(src, newBoardCall) && !strings.Contains(src, `fx.znRun(fx.main, nil, "board", "--out", boardPath, "-O")`) {
		t.Errorf("%s: expected zn board call to pass -O alongside --out", target)
	}

	// Copy z-nile/go into a temporary workspace and run TestC0250CLIBoardListStatusRaftPlanFold
	// with recording open/xdg-open stubs prepended to PATH to prove no browser is launched.
	work := t.TempDir()
	goCopy := filepath.Join(work, "go")
	copyDir(t, filepath.Join(top, "z-nile", "go"), goCopy)
	dstTest := filepath.Join(goCopy, "internal", "cmd", "escalation", "c0250_cli_block_resolve_test.go")
	if err := os.WriteFile(dstTest, srcBytes, 0o644); err != nil {
		t.Fatalf("write %s: %v", dstTest, err)
	}

	stubDir := filepath.Join(work, "stubs")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	openLog := filepath.Join(work, "open.log")
	stubScript := "#!/usr/bin/env bash\necho \"$(basename \"$0\") $*\" >> \"" + openLog + "\"\nexit 0\n"
	for _, name := range []string{"open", "xdg-open"} {
		p := filepath.Join(stubDir, name)
		if err := os.WriteFile(p, []byte(stubScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	subTmp := filepath.Join(work, "tmp")
	if err := os.MkdirAll(subTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-timeout", "180s", "-v",
		"-run", "^TestC0250CLIBoardListStatusRaftPlanFold$", "./internal/cmd/escalation")
	cmd.Dir = goCopy
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "PATH="):
			env = append(env, "PATH="+stubDir+string(filepath.ListSeparator)+strings.TrimPrefix(kv, "PATH="))
		case strings.HasPrefix(kv, "TMPDIR="), strings.HasPrefix(kv, "ZN_ROOT="):
			continue
		default:
			env = append(env, kv)
		}
	}
	env = append(env,
		"TMPDIR="+subTmp,
		"ZN_ROOT="+top,
		"GOTOOLCHAIN=local",
		"GOTELEMETRY=off",
	)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("TestC0250CLIBoardListStatusRaftPlanFold failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "--- PASS: TestC0250CLIBoardListStatusRaftPlanFold") {
		t.Fatalf("TestC0250CLIBoardListStatusRaftPlanFold did not report PASS:\n%s", out.String())
	}
	if logged, err := os.ReadFile(openLog); err == nil && len(bytes.TrimSpace(logged)) > 0 {
		t.Fatalf("TestC0250CLIBoardListStatusRaftPlanFold launched browser opener:\n%s", string(logged))
	}
}

func TestC0896AC2_FixturePreservedAndFormatted(t *testing.T) {
	target := targetFile(t)
	srcBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read %s: %v", target, err)
	}
	src := string(srcBytes)

	cmd := exec.Command("gofmt", "-l", target)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gofmt -l %s: %v\n%s", target, err, string(out))
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Errorf("file is not gofmt-clean: %s", trimmed)
	}

	requiredTests := []string{
		"func TestC0250CLIStatusRefusesBlockAndUnblock(",
		"func TestC0250CLIBlockPreparingIssue(",
		"func TestC0250CLIBlockActiveRaftAndArchive(",
		"func TestC0250CLIResolveGuards(",
		"func TestC0250CLIResolveDecisionsAndRulings(",
		"func TestC0250CLIReadyAndResumeAfterResolve(",
		"func TestC0250CLIBoardListStatusRaftPlanFold(",
	}
	for _, fn := range requiredTests {
		if !strings.Contains(src, fn) {
			t.Errorf("%s: missing expected test function %s", target, fn)
		}
	}

	// While sequestered, check.sh supplies C0896_BASE_FILE (merge-base copy) so that c0896
	// cannot alter or drop any line outside its two targeted fixture fixes.
	if basePath := os.Getenv("C0896_BASE_FILE"); basePath != "" {
		baseBytes, err := os.ReadFile(basePath)
		if err != nil {
			t.Fatalf("read base file %s: %v", basePath, err)
		}
		base := string(baseBytes)
		if strings.Count(base, oldBoardTemplate) != 1 {
			t.Fatalf("base file does not contain old board.html template exactly once (got %d)", strings.Count(base, oldBoardTemplate))
		}
		if strings.Count(base, oldBoardCall) != 1 {
			t.Fatalf("base file does not contain old zn board call exactly once (got %d)", strings.Count(base, oldBoardCall))
		}
		wantA := strings.Replace(strings.Replace(base, oldBoardTemplate, newBoardTemplate, 1), oldBoardCall, newBoardCall, 1)
		wantB := strings.Replace(strings.Replace(base, oldBoardTemplate, newBoardTemplate, 1), oldBoardCall, `fx.znRun(fx.main, nil, "board", "--out", boardPath, "-O")`, 1)
		if src != wantA && src != wantB {
			t.Errorf("%s differs from merge-base + c0896's two-line fix (unexpected edits or missing fix)", target)
		}
	}
}
