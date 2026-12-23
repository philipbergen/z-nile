package pdi

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "PICKMAN_") || strings.HasPrefix(k, "GIT_") {
			continue
		}
		if k == "PATH" {
			var parts []string
			for _, dir := range filepath.SplitList(v) {
				s := filepath.ToSlash(filepath.Clean(dir))
				if dir != "" && !strings.HasSuffix(s, "/z-nile/bin") && s != "z-nile/bin" {
					parts = append(parts, dir)
				}
			}
			out = append(out, "PATH="+strings.Join(parts, string(filepath.ListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
		"PICKMAN_PUBLISH=0",
		"ZN_LIVE=off",
	)
}

func gitExec(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(gitBin(), args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
}

func setupRepo(t *testing.T) (mainDir, wtDir string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir = filepath.Join(tmp, "main")
	wtDir = filepath.Join(tmp, "wt")
	gitExec(t, tmp, "init", "--bare", "-b", "main", origin)
	gitExec(t, tmp, "init", "-b", "main", mainDir)
	gitExec(t, mainDir, "remote", "add", "origin", origin)

	mustWrite(t, mainDir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	mustWrite(t, mainDir, ".trackers/next", "issue 10 a\nraft 10 b\n")
	mustWrite(t, mainDir, ".trackers/z-nile/issues/f0042/f0042.md", "---\nid: f0042\ntype: feature\ntitle: Existing\nslug: existing\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# f0042: Existing\n")
	mustWrite(t, mainDir, ".trackers/z-nile/pdis/P0005/P0005.md", "---\nid: P0005\ntitle: Remote seed\nslug: remote-seed\nproject: z-nile\nstatus: open\ncreated: 2026-12-01\npromoted_issue:\nclose_reason:\n---\n\n# P0005: Remote seed\n")

	gitExec(t, mainDir, "add", "-A")
	gitExec(t, mainDir, "commit", "-m", "seed")
	gitExec(t, mainDir, "push", "-u", "origin", "main")
	gitExec(t, mainDir, "worktree", "add", "-b", "pdi-wt", wtDir, "origin/main")
	return mainDir, wtDir
}

func mustWrite(t *testing.T, base, rel, content string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func call(root string, deps Deps, args ...string) (int, string, string) {
	var out, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: root,
		Environ:  cleanEnv(),
		Stdout:   &out,
		Stderr:   &errBuf,
	}
	code := RunWithDeps(context.Background(), env, args, deps)
	return code, out.String(), errBuf.String()
}

func validRep() string {
	return "# Report: P0006\n\n## Scope\nRead-only.\n\n## Findings\n### Measurements\n1ms.\n\n### Code inspection\na.go:1.\n\n### Logs\nnone — clean.\n\n### Web research & prior art\nnone — local.\n\n## Recommendation\npromote — real.\n"
}

func TestNewScansOriginMainAndPromoteWithExistingIssue(t *testing.T) {
	t.Parallel()
	_, wt := setupRepo(t)
	// Remove P0005 from working tree; origin/main still holds it, so next ID must be P0006.
	if err := os.RemoveAll(filepath.Join(wt, ".trackers/z-nile/pdis/P0005")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := call(wt, Deps{}, "new", "from-origin", "--project", "z-nile", "--hunch", "check origin scan")
	if code != 0 || !strings.Contains(out, "P0006") {
		t.Fatalf("expected P0006 from origin/main scan, got code=%d out=%q err=%q", code, out, errOut)
	}

	mustWrite(t, wt, ".trackers/z-nile/pdis/P0006/report.md", validRep())
	if code, _, errOut := call(wt, Deps{}, "report", "P0006"); code != 0 {
		t.Fatalf("report failed: %s", errOut)
	}

	// Promote linking an existing issue via --issue.
	code, out, errOut = call(wt, Deps{}, "promote", "P0006", "--issue", "f0042")
	if code != 0 || !strings.Contains(out, "f0042") {
		t.Fatalf("promote --issue failed: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/pdis/P0006/P0006.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "status: promoted") || !strings.Contains(string(raw), "promoted_issue: f0042") {
		t.Fatalf("unexpected promoted doc:\n%s", string(raw))
	}
}

func TestPromoteInjectableAndListFilters(t *testing.T) {
	t.Parallel()
	_, wt := setupRepo(t)
	code, _, errOut := call(wt, Deps{}, "new", "inject-test", "--project", "pickman", "--hunch", "h")
	if code != 0 {
		t.Fatalf("new failed: %s", errOut)
	}
	mustWrite(t, wt, ".trackers/pickman/pdis/P0006/report.md", validRep())
	if code, _, errOut := call(wt, Deps{}, "report", "P0006"); code != 0 {
		t.Fatalf("report failed: %s", errOut)
	}

	var gotArgs []string
	deps := Deps{
		NewIssue: func(_ context.Context, _ guardutil.Env, args []string) (string, error) {
			gotArgs = args
			return "c0123", nil
		},
	}
	code, out, errOut := call(wt, deps, "promote", "P0006", "--type", "c", "--slug", "injected-chore")
	if code != 0 || !strings.Contains(out, "c0123") {
		t.Fatalf("promote injected failed: code=%d out=%q err=%q", code, out, errOut)
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "issue c injected-chore --project pickman") || !strings.Contains(joined, ".trackers/pickman/pdis/P0006/report.md") {
		t.Fatalf("unexpected NewIssue args: %v", gotArgs)
	}

	// Filter list by project and status.
	code, out, errOut = call(wt, Deps{}, "list", "--project", "pickman", "--status", "promoted")
	if code != 0 || !strings.Contains(out, "P0006") || strings.Contains(out, "P0005") {
		t.Fatalf("filtered list mismatch: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestCheckUncommittedNewPDIAndNestedUntracked(t *testing.T) {
	t.Parallel()
	_, wt := setupRepo(t)
	// .trackers/pickman/pdis/ does not exist on origin/main.
	code, _, errOut := call(wt, Deps{}, "new", "uncommitted-pdi", "--project", "pickman", "--hunch", "check uncommitted")
	if code != 0 {
		t.Fatalf("new failed: %s", errOut)
	}
	mustWrite(t, wt, ".trackers/pickman/pdis/P0006/report.md", validRep())
	if code, _, errOut := call(wt, Deps{}, "report", "P0006"); code != 0 {
		t.Fatalf("report failed: %s", errOut)
	}

	// Uncommitted new PDI inside a brand-new pdis/ directory must pass pdi check.
	code, out, errOut := call(wt, Deps{}, "check", "P0006")
	if code != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("expected uncommitted pdi check ok, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Untracked protected config file inside the PDI folder must be caught by exact path.
	modelsPath := ".trackers/pickman/pdis/P0006/.models.toml"
	mustWrite(t, wt, modelsPath, "[models]\n")
	code, _, errOut = call(wt, Deps{}, "check", "P0006")
	if code == 0 || !strings.Contains(errOut, modelsPath) {
		t.Fatalf("expected check failure naming %s, got code=%d err=%q", modelsPath, code, errOut)
	}
	if err := os.Remove(filepath.Join(wt, filepath.FromSlash(modelsPath))); err != nil {
		t.Fatal(err)
	}

	// Untracked file inside a new directory outside P0006/ must be caught by exact path.
	strayPath := ".trackers/pickman/pdis/P0099/stray.md"
	mustWrite(t, wt, strayPath, "stray\n")
	code, _, errOut = call(wt, Deps{}, "check", "P0006")
	if code == 0 || !strings.Contains(errOut, strayPath) {
		t.Fatalf("expected check failure naming %s, got code=%d err=%q", strayPath, code, errOut)
	}
}

func TestCheckFailsClosedWithoutOriginMain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitExec(t, dir, "init", "-b", "main")
	mustWrite(t, dir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	mustWrite(t, dir, ".trackers/z-nile/pdis/P0001/P0001.md", "---\nid: P0001\ntitle: Local only\nslug: local-only\nproject: z-nile\nstatus: open\ncreated: 2026-12-01\npromoted_issue:\nclose_reason:\n---\n\n# P0001: Local only\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-m", "seed")

	code, _, errOut := call(dir, Deps{}, "check", "P0001")
	if code == 0 || !strings.Contains(errOut, "origin/main") || !strings.Contains(errOut, "--base") {
		t.Fatalf("expected fail-closed error mentioning origin/main and --base, got code=%d err=%q", code, errOut)
	}
}

func TestCheckAndListRejectIdentityMismatch(t *testing.T) {
	t.Parallel()
	_, wt := setupRepo(t)
	docRel := ".trackers/z-nile/pdis/P0006/P0006.md"

	// Frontmatter id mismatch.
	mustWrite(t, wt, docRel, "---\nid: P0099\ntitle: Mismatch ID\nslug: mismatch-id\nproject: z-nile\nstatus: open\ncreated: 2026-12-01\npromoted_issue:\nclose_reason:\n---\n\n# P0099: Mismatch ID\n")
	for _, args := range [][]string{{"check", "P0006"}, {"list"}} {
		code, _, errOut := call(wt, Deps{}, args...)
		if code == 0 || !strings.Contains(errOut, docRel) || !strings.Contains(errOut, "id") || !strings.Contains(errOut, "P0006") || !strings.Contains(errOut, "P0099") {
			t.Fatalf("pdi %v should reject id mismatch, got code=%d err=%q", args, code, errOut)
		}
	}

	// Frontmatter project mismatch.
	mustWrite(t, wt, docRel, "---\nid: P0006\ntitle: Mismatch Project\nslug: mismatch-project\nproject: pickman\nstatus: open\ncreated: 2026-12-01\npromoted_issue:\nclose_reason:\n---\n\n# P0006: Mismatch Project\n")
	for _, args := range [][]string{{"check", "P0006"}, {"list"}} {
		code, _, errOut := call(wt, Deps{}, args...)
		if code == 0 || !strings.Contains(errOut, docRel) || !strings.Contains(errOut, "project") || !strings.Contains(errOut, "z-nile") || !strings.Contains(errOut, "pickman") {
			t.Fatalf("pdi %v should reject project mismatch, got code=%d err=%q", args, code, errOut)
		}
	}
}
