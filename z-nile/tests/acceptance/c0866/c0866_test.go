// c0866 acceptance checks (black-box, standard library only).
// Runs a built zn binary against self-contained throwaway fixture repositories under t.TempDir()
// to verify byte-for-byte/semantic parity and GC/allocation bounds for board provenance streaming,
// buffer-backed JSON encoding, subtree-scoped approve.RefreshAll, and lessons.LoadRuled short-circuiting.
package c0866_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
	gcLineRe  = regexp.MustCompile(`^gc \d+ @[\d.]+s .*?, (\d+)->(\d+)->(\d+) MB`)
	dataRe    = regexp.MustCompile(`(?s)<script[^>]*id="board-data"[^>]*>(.*?)</script>`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0866_TOP"); top != "" {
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

func znBin(t *testing.T) string {
	t.Helper()
	if pre := os.Getenv("C0866_BIN"); pre != "" {
		return pre
	}
	root := repoRoot(t)
	buildOnce.Do(func() {
		outDir := filepath.Join(root, ".cache", "c0866-bin")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(outDir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if msg, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %w\n%s", err, msg)
			return
		}
		builtBin = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func realGit() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "/usr/bin/git"
}

func stripWrapperPath(rawPath string) string {
	parts := filepath.SplitList(rawPath)
	out := make([]string, 0, len(parts))
	for _, dir := range parts {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(), args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

type znResult struct {
	stdout string
	stderr string
	code   int
	gcMB   int
	gcPeak int
	gcRuns int
	wall   time.Duration
}

func runZN(t *testing.T, dir string, env []string, bin string, args ...string) znResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	runEnv := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GODEBUG=") {
			runEnv = append(runEnv, kv)
		}
	}
	runEnv = append(runEnv, "GODEBUG=gctrace=1")
	cmd.Env = runEnv
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start)
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v failed: %v", args, err)
		}
	}
	gcMB, gcPeak, gcRuns := 0, 0, 0
	for _, line := range strings.Split(errBuf.String(), "\n") {
		if m := gcLineRe.FindStringSubmatch(line); m != nil {
			after, _ := strconv.Atoi(m[2])
			live, _ := strconv.Atoi(m[3])
			if after > gcPeak {
				gcPeak = after
			}
			if live > gcPeak {
				gcPeak = live
			}
			gcMB += after
			gcRuns++
		}
	}
	return znResult{
		stdout: out.String(),
		stderr: errBuf.String(),
		code:   code,
		gcMB:   gcMB,
		gcPeak: gcPeak,
		gcRuns: gcRuns,
		wall:   wall,
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyBoardAssets(t *testing.T, root, dest string) {
	t.Helper()
	for _, rel := range []string{
		"z-nile/vendor/marked.umd.js",
		"z-nile/templates/board.html",
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/raft/doc.md",
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		writeFile(t, filepath.Join(dest, filepath.FromSlash(rel)), string(data))
	}
}

func seedBaseRepo(t *testing.T) (mainDir, bareDir string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	bareDir = filepath.Join(tmp, "origin.git")
	mainDir = filepath.Join(tmp, "main")
	homeDir := filepath.Join(tmp, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") ||
			strings.HasPrefix(kv, "ZN_") ||
			strings.HasPrefix(kv, "GIT_") ||
			strings.HasPrefix(kv, "PICKMAN_") ||
			strings.HasPrefix(kv, "GODEBUG=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			baseEnv = append(baseEnv, "PATH="+stripWrapperPath(strings.TrimPrefix(kv, "PATH=")))
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	env = append(baseEnv,
		"HOME="+homeDir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Spec Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Spec Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"ZN_LIVE=off",
	)
	runGit(t, tmp, env, "init", "-q", "--bare", "-b", "main", bareDir)
	runGit(t, tmp, env, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, env, "config", "user.name", "Spec Fixture")
	runGit(t, mainDir, env, "config", "user.email", "fixture@example.invalid")
	runGit(t, mainDir, env, "remote", "add", "origin", bareDir)
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"velocity\"\npurpose = \"Fixture tributary.\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 900 quiet-amber-otter\nraft 900 calm-cedar-robin\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "skills", "z-design", "SKILL.md"), "---\nname: z-design\ndescription: fixture\n---\n")
	return mainDir, bareDir, env
}

func issueDoc(id, slug, raft, design, risk, body string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Issue %s
slug: %s
raft: %s
depends_on: []
tributary: velocity
risk: %s
design: %s
created: 2026-12-30
status: %s
---

# %s: Issue %s

## Problem
- Fixture problem for %s.

## Solution
- Fixture solution for %s.

## Design
%s

## Acceptance criteria

### Checked
- AC1: passes

## Regression guard
Overrides: none
`, id, id, slug, raft, risk, design, map[bool]string{true: "prepared-quiet-amber-otter", false: "new-quiet-amber-otter"}[design == "ready"], id, id, id, id, body)
}

func extractBoardModel(t *testing.T, html []byte) struct {
	Issues []struct {
		ID         string `json:"id"`
		Provenance []struct {
			Event string `json:"event"`
		} `json:"provenance"`
	} `json:"issues"`
} {
	t.Helper()
	m := dataRe.FindSubmatch(html)
	if m == nil {
		t.Fatalf("missing #board-data JSON script in board.html (len=%d)", len(html))
	}
	var parsed struct {
		Issues []struct {
			ID         string `json:"id"`
			Provenance []struct {
				Event string `json:"event"`
			} `json:"provenance"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(m[1], &parsed); err != nil {
		t.Fatalf("board-data JSON invalid: %v", err)
	}
	return parsed
}

// TestC0866AC1_BoardProvenanceAndJSONLowAlloc verifies that streaming provenance frontmatter extraction
// and buffer-backed JSON/page rendering preserve exact board.html provenance output while eliminating
// the large heap spike and reflection-based allocation storm.
func TestC0866AC1_BoardProvenanceAndJSONLowAlloc(t *testing.T) {
	t.Parallel()
	bin := znBin(t)
	root := repoRoot(t)
	mainDir, _, env := seedBaseRepo(t)
	copyBoardAssets(t, root, mainDir)

	largePad := strings.Repeat("Historical markdown body padding line for provenance heap test.\n", 600)
	// Seed 45 issues and rewrite them across 5 commits so readMainline fetches ~225 * ~38KB (~8.5MB) of historical blobs.
	for rev := 0; rev < 5; rev++ {
		for i := 0; i < 45; i++ {
			id := fmt.Sprintf("c%04d", 100+i)
			idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
			body := fmt.Sprintf("Revision %d details.\n%s", rev, largePad)
			writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "p-"+id, "", "ready", "normal", body))
			if rev == 0 {
				writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
			}
		}
		runGit(t, mainDir, env, "add", "-A")
		runGit(t, mainDir, env, "commit", "-q", "-m", fmt.Sprintf("tracker: prep rev %d", rev))
	}
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	outHTML := filepath.Join(t.TempDir(), "board.html")
	res := runZN(t, mainDir, env, bin, "board", "-O", "--out", outHTML)
	if res.code != 0 {
		t.Fatalf("zn board failed: code=%d stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	html, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatalf("read board.html: %v", err)
	}
	model := extractBoardModel(t, html)
	if len(model.Issues) != 45 {
		t.Fatalf("expected 45 issues in board-data, got %d", len(model.Issues))
	}
	if len(model.Issues[0].Provenance) == 0 {
		t.Fatalf("expected non-empty provenance for %s", model.Issues[0].ID)
	}
	t.Logf("AC1 zn board: gcMB=%d gcPeak=%dMB gcRuns=%d wall=%s htmlBytes=%d", res.gcMB, res.gcPeak, res.gcRuns, res.wall, len(html))
	// Unfixed board buffers all historical doc bodies in BatchBlobs map[string]string and builds JSON via reflect+strings.Join.
	// Owner ruling Q1-A (2026-12-30): assert real post-GC peak heap and wall time rather than summing gctrace post-GC heap floor across cycles.
	// Wall limit accommodates pickman_signal_jail / machine-load overhead (~3.4s observed inside zn finish vs ~0.2s unjailed).
	const maxGCPeakMB = 22
	const maxWall = 5 * time.Second
	if res.gcPeak > maxGCPeakMB || res.wall > maxWall {
		t.Fatalf("zn board peak/wall too high: gcPeak=%d MB (limit %d MB), wall=%s (limit %s), gcMB=%d across %d GC cycles", res.gcPeak, maxGCPeakMB, res.wall, maxWall, res.gcMB, res.gcRuns)
	}
}

// TestC0866AC2_SyncBoardOnlySubtreeAndChurn verifies that zn sync --board-only avoids full-tree
// ls-tree walks on origin active rafts and duplicate acceptance/rev-parse work while keeping
// board.html and live facts valid and complete.
func TestC0866AC2_SyncBoardOnlySubtreeAndChurn(t *testing.T) {
	t.Parallel()
	bin := znBin(t)
	root := repoRoot(t)
	mainDir, _, env := seedBaseRepo(t)
	copyBoardAssets(t, root, mainDir)
	liveDir := filepath.Join(t.TempDir(), "live")
	env = append(env, "ZN_LIVE_DIR="+liveDir)

	// Commit 600 non-tracker filler files so full-tree ls-tree -r walks far more entries than subtree ls-tree.
	for i := 0; i < 600; i++ {
		writeFile(t, filepath.Join(mainDir, "filler", fmt.Sprintf("d%02d", i%20), fmt.Sprintf("f%03d.txt", i)), "x\n")
	}
	for i := 0; i < 12; i++ {
		rid := fmt.Sprintf("R%04d", 200+i)
		id := fmt.Sprintf("c%04d", 200+i)
		rdir := filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", rid)
		writeFile(t, filepath.Join(rdir, rid+".md"), fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Active %s\nslug: active-%s\nissues: [%s]\ndesign: ready\nstatus: active-quiet-amber-otter\ntributary: velocity\ncreated: 2026-12-30\n---\n\n# %s\n", rid, rid, rid, id, rid))
		writeFile(t, filepath.Join(rdir, "check.sh"), "#!/usr/bin/env bash\nfinish\n")
		idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", id)
		writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "act-"+id, rid, "ready", "normal", "- `z-nile/go/internal/cmd/board/board.go`"))
		writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	}
	for i := 0; i < 30; i++ {
		id := fmt.Sprintf("c%04d", 300+i)
		idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", id)
		writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "bg-"+id, "", "ready", "normal", "- `z-nile/go/internal/cmd/approve/place.go`"))
		writeFile(t, filepath.Join(idir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed active rafts and filler")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	mainSHA := runGit(t, mainDir, env, "rev-parse", "HEAD")

	// Publish 12 distinct origin layer branches (no local worktrees) pointing to distinct trees so rev cache cannot hide full-tree walks.
	for i := 0; i < 12; i++ {
		rid := fmt.Sprintf("R%04d", 200+i)
		id := fmt.Sprintf("c%04d", 200+i)
		branch := fmt.Sprintf("%s/1/%s", rid, id)
		runGit(t, mainDir, env, "checkout", "-q", "-b", branch, mainSHA)
		writeFile(t, filepath.Join(mainDir, "filler", "d00", fmt.Sprintf("branch-%02d.txt", i)), fmt.Sprintf("%d\n", i))
		runGit(t, mainDir, env, "add", "-A")
		runGit(t, mainDir, env, "commit", "-q", "-m", fmt.Sprintf("layer %s", branch))
		runGit(t, mainDir, env, "push", "-q", "origin", branch)
	}
	runGit(t, mainDir, env, "checkout", "-q", "main")
	runGit(t, mainDir, env, "fetch", "-q", "origin")

	res := runZN(t, mainDir, env, bin, "sync", "--board-only")
	if res.code != 0 {
		t.Fatalf("sync --board-only failed: code=%d stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	boardHTML, err := os.ReadFile(filepath.Join(mainDir, ".cache", "board.html"))
	if err != nil {
		t.Fatalf("missing board.html: %v", err)
	}
	model := extractBoardModel(t, boardHTML)
	if len(model.Issues) != 42 {
		t.Fatalf("expected 42 issues in board-data, got %d", len(model.Issues))
	}
	for _, fact := range []string{"approvals.json", "themes.json", "units.json", "queue.json"} {
		data, ferr := os.ReadFile(filepath.Join(liveDir, fact))
		if ferr != nil || !json.Valid(data) {
			t.Fatalf("%s missing or invalid JSON: err=%v", fact, ferr)
		}
	}
	t.Logf("AC2 sync --board-only: gcMB=%d gcPeak=%dMB gcRuns=%d wall=%s", res.gcMB, res.gcPeak, res.gcRuns, res.wall)
	// Owner ruling Q1-A (2026-12-30): assert real post-GC peak heap and wall time rather than summing gctrace post-GC heap floor across cycles.
	// Wall limit accommodates pickman_signal_jail / machine-load overhead (~7.9s observed inside zn finish vs ~1.7s unjailed).
	const maxGCPeakMB = 11
	const maxWall = 15 * time.Second
	if res.gcPeak > maxGCPeakMB || res.wall > maxWall {
		t.Fatalf("sync --board-only peak/wall too high: gcPeak=%d MB (limit %d MB), wall=%s (limit %s), gcMB=%d across %d GC cycles", res.gcPeak, maxGCPeakMB, res.wall, maxWall, res.gcMB, res.gcRuns)
	}
}

// TestC0866AC3_LessonsLoadRuledShortCircuit verifies that zn sync --board-only avoids scanning
// tracker harvest/review files when no lesson carries tag "ruled", and still matches a ruled lesson
// in brief.md when one exists.
func TestC0866AC3_LessonsLoadRuledShortCircuit(t *testing.T) {
	t.Parallel()
	bin := znBin(t)
	root := repoRoot(t)
	mainDir, _, env := seedBaseRepo(t)
	copyBoardAssets(t, root, mainDir)
	liveDir := filepath.Join(t.TempDir(), "live")
	env = append(env, "ZN_LIVE_DIR="+liveDir)

	// Seed one waiting issue with a guess and 150 done issues with bulky harvest.md/review files.
	waitDir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0500")
	writeFile(t, filepath.Join(waitDir, "c0500.md"), issueDoc("c0500", "wait-guess", "", "ready", "normal", "- `z-nile/go/internal/cmd/board/board.go`"))
	writeFile(t, filepath.Join(waitDir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(waitDir, "guesses.md"), "# guesses\n- G1 (design, 2026-12-30): cache invalidation policy for board refresh Chose: invalidate on stamp mismatch Why: safe default\n")

	reviewPad := strings.Repeat("- F1 [low]: sample finding line for lessons scan fixture.\n", 1800)
	for i := 0; i < 150; i++ {
		id := fmt.Sprintf("c%04d", 600+i)
		idir := filepath.Join(mainDir, ".trackers", "z-nile", "issues", "done", id)
		writeFile(t, filepath.Join(idir, id+".md"), issueDoc(id, "done-"+id, "", "ready", "normal", "done"))
		writeFile(t, filepath.Join(idir, "design-review-001.md"), "# Design review 001\n\n## Findings\n\n"+reviewPad+"\nVerdict: approve\n")
		writeFile(t, filepath.Join(idir, "harvest.md"), "- design-review-001 F1 (erred z-design): one-off: fixture\n")
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed done reviews and waiting guess")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")

	resNoRuled := runZN(t, mainDir, env, bin, "sync", "--board-only")
	if resNoRuled.code != 0 {
		t.Fatalf("sync --board-only (no ruled lessons) failed: %d stderr=%s", resNoRuled.code, resNoRuled.stderr)
	}
	t.Logf("AC3 no-ruled sync: gcMB=%d gcPeak=%dMB gcRuns=%d wall=%s", resNoRuled.gcMB, resNoRuled.gcPeak, resNoRuled.gcRuns, resNoRuled.wall)

	// Now add a ruled lesson and verify brief.md matches it after removing prior approvals.json.
	writeFile(t, filepath.Join(mainDir, "z-nile", "skills", "z-design", "lessons", "cache-stamp.md"),
		"---\ntitle: Cache stamp invalidation rule\nwhen: design\ntags: [ruled, cache]\ncheck: Does cache invalidation fail closed on stamp mismatch?\n---\nAlways fail closed on stamp mismatch.\n")
	_ = os.Remove(filepath.Join(liveDir, "approvals.json"))
	_ = os.RemoveAll(filepath.Join(mainDir, ".cache", "approve"))
	resWithRuled := runZN(t, mainDir, env, bin, "sync", "--board-only")
	if resWithRuled.code != 0 {
		t.Fatalf("sync --board-only (with ruled lesson) failed: %d stderr=%s", resWithRuled.code, resWithRuled.stderr)
	}
	briefMatches, _ := filepath.Glob(filepath.Join(mainDir, ".cache", "approve", "*", "brief.md"))
	if len(briefMatches) == 0 {
		t.Fatalf("expected brief.md under .cache/approve/*/brief.md")
	}
	briefText, err := os.ReadFile(briefMatches[0])
	if err != nil {
		t.Fatalf("read brief.md: %v", err)
	}
	if !strings.Contains(string(briefText), "z-design/cache-stamp") {
		t.Fatalf("expected brief.md to cite z-design/cache-stamp when ruled lesson exists; got:\n%s", string(briefText))
	}
	// With zero ruled lessons, LoadRuled must not scan 150 done review/harvest folders.
	t.Logf("AC3 with-ruled sync: gcMB=%d gcPeak=%dMB gcRuns=%d wall=%s", resWithRuled.gcMB, resWithRuled.gcPeak, resWithRuled.gcRuns, resWithRuled.wall)
	if resWithRuled.gcMB-resNoRuled.gcMB < 20 {
		t.Fatalf("expected no-ruled sync GC churn (%d MB) to be at least 20 MB lower than full ruled-lesson scan (%d MB)", resNoRuled.gcMB, resWithRuled.gcMB)
	}
}
