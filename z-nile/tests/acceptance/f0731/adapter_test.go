package deliveryutil_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/obsolescence"
	"znile/internal/store"
)

func TestF0731Adapter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "github.com", "acme", "demo.git")
	repo := filepath.Join(tmp, "repo")
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	ghLog := filepath.Join(tmp, "gh.log")
	ghBody := filepath.Join(tmp, "gh-body.txt")
	ghStub := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"" + ghLog + "\"\n" +
		"if [ -n \"${GH_FAIL:-}\" ]; then echo 'gh: down' >&2; exit 1; fi\n" +
		"case \"$1 $2\" in\n" +
		"  \"pr list\") echo 42; exit 0 ;;\n" +
		"  \"pr view\") printf '%s\\n' '## Theme' '' 'Original body.'; exit 0 ;;\n" +
		"  \"pr edit\") cat > \"" + ghBody + "\"; exit 0 ;;\n" +
		"esac\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(ghStub), 0o755); err != nil {
		t.Fatal(err)
	}
	env := gittest.Env(t, "ZN_LIVE=off", "PATH="+bin+":/usr/bin:/bin")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeRel := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRel("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	writeRel("z-nile/old/dead.go", "package old\n")
	writeRel("pickman/src/old.luau", "return {}\n")
	writeRel(".trackers/z-nile/rafts/done/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Landed\nslug: landed\nissues: [f0010]\ndesign: ready\ncreated: 2026-12-21\nstatus: done-a-b-c\n---\n")
	writeRel(".trackers/z-nile/issues/done/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Landed feature\nslug: landed-feature\nraft: R0010\ndepends_on: []\nstatus: done-a-b-c\n---\n")
	// Open backlog ticket in z-nile using repo-root convention.
	backlogZ := "---\nid: c0020\ntype: chore\ntitle: Touches dead go\nslug: touches-dead-go\nraft:\ndepends_on: []\nstatus: new-a-b-c\n---\n\n# c0020\n\n### Touched modules\n- `z-nile/old/dead.go`\n\n## Acceptance criteria\n"
	writeRel(".trackers/z-nile/issues/c0020/c0020.md", backlogZ)
	// Open backlog ticket in pickman using project-home convention.
	backlogP := "---\nid: c0021\ntype: chore\ntitle: Touches dead luau\nslug: touches-dead-luau\nraft:\ndepends_on: []\nstatus: new-a-b-c\n---\n\n# c0021\n\n### Touched modules\n- `src/old.luau`\n\n## Acceptance criteria\n"
	writeRel(".trackers/pickman/issues/c0021/c0021.md", backlogP)
	// Closed backlog ticket must be ignored.
	writeRel(".trackers/z-nile/issues/c0022/c0022.md", "---\nid: c0022\ntype: chore\ntitle: Closed dead go\nslug: closed-dead-go\nraft:\ndepends_on: []\nstatus: closed-a-b-c\nwont_do: done\n---\n\n### Touched modules\n- `z-nile/old/dead.go`\n\n## Acceptance criteria\n")
	// Active ticket must be ignored.
	writeRel(".trackers/z-nile/issues/active/c0023/c0023.md", "---\nid: c0023\ntype: chore\ntitle: Active dead go\nslug: active-dead-go\nraft:\ndepends_on: []\nstatus: active-a-b-c\n---\n\n### Touched modules\n- `z-nile/old/dead.go`\n\n## Acceptance criteria\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "base")
	baseSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	if err := os.Remove(filepath.Join(repo, "z-nile/old/dead.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "pickman/src/old.luau")); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "bind")
	bindSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, err := tracker.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	gEnv := guardutil.Env{RepoRoot: repo, Environ: env, Stdout: &out, Stderr: &errBuf}
	report, err := deliveryutil.RunObsolescenceSweep(ctx, gEnv, tracker, *raftItem, []string{"f0010"}, baseSHA, bindSHA)
	if err != nil {
		t.Fatalf("RunObsolescenceSweep failed: %v", err)
	}
	if len(report.Candidates) != 2 || report.Candidates[0].ID != "c0020" || report.Candidates[1].ID != "c0021" {
		t.Fatalf("unexpected candidates: %+v", report.Candidates)
	}
	// Verify backlog ticket files were never modified.
	if got, _ := os.ReadFile(filepath.Join(repo, ".trackers/z-nile/issues/c0020/c0020.md")); string(got) != backlogZ {
		t.Fatal("c0020.md was modified by RunObsolescenceSweep")
	}
	if got, _ := os.ReadFile(filepath.Join(repo, ".trackers/pickman/issues/c0021/c0021.md")); string(got) != backlogP {
		t.Fatal("c0021.md was modified by RunObsolescenceSweep")
	}

	// Empty section triggers zero gh calls.
	deliveryutil.UpdateObsolescencePR(ctx, gEnv, "R0010/1/f0010", "")
	if raw, _ := os.ReadFile(ghLog); strings.TrimSpace(string(raw)) != "" {
		t.Fatalf("expected zero gh calls for empty section, got %s", string(raw))
	}

	// Non-empty section queries --state all, reads existing body via pr view, writes merged body via pr edit.
	sec := obsolescence.FormatPRSection(report)
	deliveryutil.UpdateObsolescencePR(ctx, gEnv, "R0010/1/f0010", sec)
	logBytes, _ := os.ReadFile(ghLog)
	logText := string(logBytes)
	if !strings.Contains(logText, "pr list --head R0010/1/f0010 --state all") {
		t.Errorf("expected --state all in gh pr list, got:\n%s", logText)
	}
	if !strings.Contains(logText, "pr view 42") || !strings.Contains(logText, "pr edit 42 --body-file -") {
		t.Errorf("expected pr view + pr edit, got:\n%s", logText)
	}
	edited, _ := os.ReadFile(ghBody)
	if !strings.Contains(string(edited), "Original body.") || !strings.Contains(string(edited), "## Obsolescence sweep") {
		t.Errorf("merged PR body missing original or section:\n%s", string(edited))
	}

	// gh failure warns to stderr without panic or error.
	errBuf.Reset()
	failEnv := gEnv
	failEnv.Environ = append(append([]string(nil), env...), "GH_FAIL=1")
	deliveryutil.UpdateObsolescencePR(ctx, failEnv, "R0010/1/f0010", sec)
	if !strings.Contains(errBuf.String(), "warning:") {
		t.Errorf("expected warning on gh failure, got stderr=%q", errBuf.String())
	}
}
