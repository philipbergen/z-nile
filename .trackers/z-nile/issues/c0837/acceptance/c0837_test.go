// c0837 acceptance checks (black-box, standard library only).
// Runs cmd/goaffected against this repository to verify narrowed cmd/zn runtime edges.
package c0837_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0837_TOP"); top != "" {
		return top
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/go/go.mod above %s", wd)
		}
	}
}

func goaffectedBin(t *testing.T, root string) string {
	t.Helper()
	buildOnce.Do(func() {
		cacheDir := filepath.Join(root, ".cache", "c0837-bin")
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(cacheDir, "goaffected")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/goaffected")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if msg, err := cmd.CombinedOutput(); err != nil {
			buildErr = &exec.ExitError{}
			t.Fatalf("go build ./cmd/goaffected: %v\n%s", err, msg)
		}
		builtBin = out
	})
	if buildErr != nil || builtBin == "" {
		t.Fatalf("goaffected binary unavailable: %v", buildErr)
	}
	return builtBin
}

func selectPkgs(t *testing.T, bin, root string, changed ...string) []string {
	t.Helper()
	args := append([]string{"--repo-root", root, "--"}, changed...)
	cmd := exec.Command(bin, args...)
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("goaffected %v failed: %v\nstdout:\n%s\nstderr:\n%s", changed, err, stdout.String(), stderr.String())
	}
	var pkgs []string
	for _, line := range strings.Split(stdout.String(), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			pkgs = append(pkgs, trimmed)
		}
	}
	return pkgs
}

func assertHas(t *testing.T, changed string, got []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%s: expected %s in selection, got %v", changed, w, got)
		}
	}
}

func assertLacks(t *testing.T, changed string, got []string, forbid ...string) {
	t.Helper()
	for _, f := range forbid {
		if slices.Contains(got, f) {
			t.Errorf("%s: expected %s to be excluded from selection, got %v", changed, f, got)
		}
	}
}

func TestC0837AC1_UnexercisedLeafExcludesPorttestAndSync(t *testing.T) {
	root := repoRoot(t)
	bin := goaffectedBin(t, root)
	cases := []struct {
		file string
		own  string
	}{
		{"z-nile/go/internal/cmd/dream/dream.go", "./internal/cmd/dream"},
		{"z-nile/go/internal/cmd/pdi/pdi.go", "./internal/cmd/pdi"},
		{"z-nile/go/internal/cmd/eval/eval.go", "./internal/cmd/eval"},
	}
	for _, tc := range cases {
		got := selectPkgs(t, bin, root, tc.file)
		assertHas(t, tc.file, got, tc.own, "./cmd/zn", "./internal/modtest")
		assertLacks(t, tc.file, got, "./internal/porttest", "./internal/cmd/sync")
	}
}

func TestC0837AC2_PorttestExercisedPackagesSelectPorttestOnly(t *testing.T) {
	root := repoRoot(t)
	bin := goaffectedBin(t, root)
	// Exercised by internal/porttest and not imported by internal/cmd/sync.
	porttestOnly := []struct {
		file string
		own  string
	}{
		{"z-nile/go/internal/cmd/land/land.go", "./internal/cmd/land"},
		{"z-nile/go/internal/cmd/compact/compact.go", "./internal/cmd/compact"},
		{"z-nile/go/internal/cmd/idea/idea.go", "./internal/cmd/idea"},
		// Transitive dependency of internal/cmd/compact, not imported by internal/cmd/sync.
		{"z-nile/go/internal/cmd/idutil/ids.go", "./internal/cmd/idutil"},
	}
	for _, tc := range porttestOnly {
		got := selectPkgs(t, bin, root, tc.file)
		assertHas(t, tc.file, got, tc.own, "./cmd/zn", "./internal/porttest", "./internal/modtest")
		assertLacks(t, tc.file, got, "./internal/cmd/sync")
	}
	// Real Go importer case: internal/cmd/sync imports internal/cmd/board, so sync must stay selected.
	boardGot := selectPkgs(t, bin, root, "z-nile/go/internal/cmd/board/board.go")
	assertHas(t, "z-nile/go/internal/cmd/board/board.go", boardGot, "./internal/cmd/board", "./internal/cmd/sync", "./internal/porttest", "./internal/modtest")
}

func TestC0837AC3_DirectCmdZnAndWatchedSeedsRetainEdges(t *testing.T) {
	root := repoRoot(t)
	bin := goaffectedBin(t, root)

	mainGot := selectPkgs(t, bin, root, "z-nile/go/cmd/zn/main.go")
	assertHas(t, "z-nile/go/cmd/zn/main.go", mainGot, "./cmd/zn", "./internal/porttest", "./internal/cmd/sync", "./internal/modtest")

	fenceGot := selectPkgs(t, bin, root, "z-nile/lib/fence.sh")
	assertHas(t, "z-nile/lib/fence.sh", fenceGot, "./cmd/zn", "./internal/porttest", "./internal/cmd/sync", "./internal/proc")

	syncGot := selectPkgs(t, bin, root, "z-nile/go/internal/cmd/sync/sync.go")
	assertHas(t, "z-nile/go/internal/cmd/sync/sync.go", syncGot, "./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/modtest")

	mainTestGot := selectPkgs(t, bin, root, "z-nile/go/cmd/zn/main_test.go")
	assertHas(t, "z-nile/go/cmd/zn/main_test.go", mainTestGot, "./cmd/zn", "./internal/modtest")
	assertLacks(t, "z-nile/go/cmd/zn/main_test.go", mainTestGot, "./internal/porttest", "./internal/cmd/sync")
}
