package d0854_acceptance_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("D0854_TOP")); env != "" {
		return env
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(k, "GIT_"):
		case k == "ZN_REAL_GIT":
			out = append(out, kv)
		case strings.HasPrefix(k, "ZN_"):
		case strings.HasPrefix(k, "PICKMAN_"):
		case k == "PATH":
			_, v, _ := strings.Cut(kv, "=")
			var kept []string
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
		default:
			out = append(out, kv)
		}
	}
	return append(out, "GIT_TERMINAL_PROMPT=0", "ZN_LIVE=off")
}

func buildZN(t *testing.T, root string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	cmd.Env = append(cleanEnv(), "CGO_ENABLED=0", "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitExec(t *testing.T, dir string, args ...string) {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func initFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitExec(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"alpha\"\nroot = \".trackers/alpha\"\n")
	writeFile(t, filepath.Join(dir, ".trackers", "next"), "issue 100 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")
	writeFile(t, filepath.Join(dir, ".trackers/alpha/issues/.gitkeep"), "")
	writeFile(t, filepath.Join(dir, ".trackers/alpha/rafts/.gitkeep"), "")
	writeFile(t, filepath.Join(dir, ".trackers/alpha/issues/c0010/c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Live\nslug: live\nstatus: preparing-a-b-c\n---\n")
	writeFile(t, filepath.Join(dir, ".trackers/alpha/rafts/R0020/R0020.md"),
		"---\nid: R0020\ntype: feature\ntitle: Empty raft\nslug: empty-raft\nissues: []\nstatus: new-a-b-c\n---\n")
	writeFile(t, filepath.Join(dir, ".trackers/alpha/issues/f0030/f0030.md"),
		"---\nid: f0030\ntype: feature\ntitle: Inline ruled\nslug: inline-ruled\nstatus: preparing-a-b-c\n---\n\n## Open to the human\n"+
			"- Q1 (RULED 2026-12-28): Old ruled question.\n"+
			"- S3 (RULED 2026-11-22: accepted as built): Older parenthesized ruled bullet.\n"+
			"- F2: Still open.\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), ".cache/\n.worktree/\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "init")

	writeFile(t, filepath.Join(dir, ".cache/dispatch/c0010/questions.md"), "## Q1: Live q?\n")
	writeFile(t, filepath.Join(dir, ".cache/dispatch/c9999/questions.md"), "## Q1: Deleted q?\n")
	writeFile(t, filepath.Join(dir, ".cache/dispatch/R0020/questions.md"), "## Q1: Empty raft q?\n")
	return dir
}

func runZN(t *testing.T, bin, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("zn %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func TestD0854AC1_SkipsMissingDispatchItems(t *testing.T) {
	bin := buildZN(t, repoTop(t))
	dir := initFixture(t)

	out := runZN(t, bin, dir, "questions")
	if strings.Contains(out, "c9999") {
		t.Errorf("default output should skip missing item c9999:\n%s", out)
	}
	if !strings.Contains(out, "skipped stale: 2") {
		t.Errorf("default output should increment skipped stale count (expected skipped stale: 2):\n%s", out)
	}
	allOut := runZN(t, bin, dir, "questions", "--all")
	if !strings.Contains(allOut, "c9999") || !strings.Contains(allOut, "[stale: missing]") {
		t.Errorf("--all should include c9999 with [stale: missing]:\n%s", allOut)
	}
}

func TestD0854AC2_SkipsEmptyBacklogRafts(t *testing.T) {
	bin := buildZN(t, repoTop(t))
	dir := initFixture(t)

	out := runZN(t, bin, dir, "questions")
	if strings.Contains(out, "R0020") {
		t.Errorf("default output should skip empty raft R0020:\n%s", out)
	}
	if !strings.Contains(out, "skipped stale: 2") {
		t.Errorf("default output should increment skipped stale count (expected skipped stale: 2):\n%s", out)
	}
	allOut := runZN(t, bin, dir, "questions", "--all")
	if !strings.Contains(allOut, "R0020") || !strings.Contains(allOut, "[stale: empty-raft]") {
		t.Errorf("--all should include R0020 with [stale: empty-raft]:\n%s", allOut)
	}
}

func TestD0854AC3_SkipsInlineRuledOpenHumanBullets(t *testing.T) {
	bin := buildZN(t, repoTop(t))
	dir := initFixture(t)

	out := runZN(t, bin, dir, "questions")
	if strings.Contains(out, "Old ruled question") || strings.Contains(out, "Older parenthesized ruled bullet") {
		t.Errorf("default output should skip inline RULED bullets:\n%s", out)
	}
	if !strings.Contains(out, "Still open") {
		t.Errorf("default output should keep unruled bullet:\n%s", out)
	}
}
