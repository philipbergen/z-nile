package spend

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	"znile/internal/gitx"
	"znile/internal/statebus"
)

func cleanTestPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func cleanTestEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Spend Tester",
		"GIT_AUTHOR_EMAIL=spend@example.invalid",
		"GIT_COMMITTER_NAME=Spend Tester",
		"GIT_COMMITTER_EMAIL=spend@example.invalid",
		"ZN_LIVE=off",
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}
	return append(env, extra...)
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		var err error
		gitBin, err = exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
	}
	gitBin = gitx.PreferRealGit(gitBin)
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s%s", args, dir, err, string(out), errBuf.String())
	}
	return strings.TrimSpace(string(out))
}

// spendFixture is a main checkout with an origin and a prep worktree, holding the prepared raft R0010 (c0010, c0011)
// and the active c0020.
type spendFixture struct {
	env                          []string
	home, origin, mainDir, wtDir string
}

func (f spendFixture) run(dir string, env []string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: env, Stdout: &out, Stderr: &errOut, SkipBeat: true}, args)
	return code, out.String(), errOut.String()
}

func newSpendFixture(t *testing.T) spendFixture {
	t.Helper()
	env := cleanTestEnv(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt")
	runGit(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, tmp, env, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, env, "remote", "add", "origin", origin)
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), []byte("pickman_guarded() { echo unguarded; return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, ".gitignore"), []byte(".cache/\n.worktree/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mkIssue := func(rel, id, raft, status string) {
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		doc := "---\nid: " + id + "\ntype: chore\ntitle: " + id + "\nslug: " + id + "\nraft: " + raft + "\ndepends_on: []\nstatus: " + status + "\n---\n# " + id + "\n"
		if err := os.WriteFile(filepath.Join(p, id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkIssue(".trackers/z-nile/issues/c0010", "c0010", "R0010", "prepared-a-b-c")
	mkIssue(".trackers/z-nile/issues/c0011", "c0011", "R0010", "prepared-a-b-c")
	mkIssue(".trackers/z-nile/issues/active/c0020", "c0020", "R0020", "active-a-b-c")
	rDir := filepath.Join(mainDir, ".trackers/z-nile/rafts/R0010")
	if err := os.MkdirAll(rDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rDir, "R0010.md"), []byte("---\nid: R0010\ntype: chore\ntitle: R\nslug: r\nissues: [c0010, c0011]\nstatus: prepared-a-b-c\n---\n# R0010\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-qm", "seed")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-q", "-b", "prep-c0010", wtDir, "origin/main")
	home := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
	}
	return spendFixture{env: env, home: home, origin: origin, mainDir: mainDir, wtDir: wtDir}
}

func TestSpendRefusalsBeginFoldAndRaftSharing(t *testing.T) {
	t.Parallel()
	f := newSpendFixture(t)
	env, origin, mainDir, wtDir, runSpend := f.env, f.origin, f.mainDir, f.wtDir, f.run
	originBefore := runGit(t, origin, env, "rev-parse", "main")

	if code, _, errS := runSpend(mainDir, env, "c0010", "--phase", "prep"); code != 1 || !strings.Contains(errS, "not the main checkout") {
		t.Fatalf("main refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runSpend(wtDir, append(env, "PICKMAN_PUBLISH=0"), "c0010", "--phase", "prep"); code != 1 || !strings.Contains(errS, "origin remote") {
		t.Fatalf("offline refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runSpend(wtDir, env, "c0010", "--phase", "build"); code != 1 || !strings.Contains(errS, "recorded with ./zn commit --phase") {
		t.Fatalf("build refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runSpend(wtDir, env, "c0020", "--phase", "prep"); code != 1 || !strings.Contains(errS, "was readied before its prep spend") {
		t.Fatalf("active refusal: code=%d err=%q", code, errS)
	}
	if code, _, errS := runSpend(wtDir, env, "c0010", "--phase", "prep", "--model", "bad model!"); code != 1 || !strings.Contains(errS, "spend --model takes one model id") {
		t.Fatalf("bad model refusal: code=%d err=%q", code, errS)
	}

	// Commit check.sh (+2 lines) on prep branch, run --begin then spend --phase prep
	if err := os.WriteFile(filepath.Join(wtDir, ".trackers/z-nile/issues/c0010/check.sh"), []byte("#!/usr/bin/env bash\necho ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, wtDir, env, "add", ".trackers/z-nile/issues/c0010/check.sh")
	runGit(t, wtDir, env, "commit", "-qm", "add check.sh")

	if code, out, errS := runSpend(wtDir, env, "c0010", "--phase", "prep", "--begin"); code != 0 || !strings.Contains(out, "c0010 prep +2/-0 began") {
		t.Fatalf("begin failed: code=%d out=%q err=%q", code, out, errS)
	}
	code, out, errS := runSpend(wtDir, env, "c0010", "--phase", "prep", "--time", "5", "--model", "claude-opus-4-6")
	if code != 0 {
		t.Fatalf("spend prep failed: code=%d err=%q", code, errS)
	}
	if !strings.Contains(errS, "spend: --time and --tokens are ignored; cost is measured") {
		t.Errorf("missing ignored warning in stderr: %q", errS)
	}
	if !strings.Contains(out, "c0010 prep +2/-0 measured") {
		t.Errorf("unexpected stdout: %q", out)
	}
	if originAfter := runGit(t, origin, env, "rev-parse", "main"); originAfter != originBefore {
		t.Fatalf("origin/main moved during spend: before=%q after=%q", originBefore, originAfter)
	}

	// Raft-level design-review shares across c0010 and c0011
	code, out, errS = runSpend(wtDir, env, "R0010", "--phase", "design-review", "--model", "claude-opus-4-6", "--note", "design-review-001")
	if code != 0 {
		t.Fatalf("raft design-review failed: code=%d err=%q", code, errS)
	}
	if !strings.Contains(out, "c0010 design-review +0/-0 measured") || !strings.Contains(out, "c0011 design-review +0/-0 measured") {
		t.Fatalf("unexpected raft output: %q", out)
	}
}

func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// spendFiles lists an issue's spend.d/*.tsv files in the fixture worktree.
func (f spendFixture) spendFiles(t *testing.T, id string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(f.wtDir, ".trackers/z-nile/issues", id, "spend.d", "*.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// busSpendBlobs reads an issue's TSV blobs from refs/zn/state/spend.
func (f spendFixture) busSpendBlobs(t *testing.T, id string) map[string]string {
	t.Helper()
	bus := &statebus.Bus{RepoRoot: f.wtDir, Remote: "origin", Env: f.env}
	m, err := bus.ReadSpendForItem(context.Background(), id)
	if err != nil {
		t.Fatalf("%s: ReadSpendForItem: %v", id, err)
	}
	return m
}

// lastRow parses an issue's latest row from refs/zn/state/spend.
func (f spendFixture) lastRow(t *testing.T, id string) spendutil.Row {
	t.Helper()
	blobs := f.busSpendBlobs(t, id)
	if len(blobs) == 0 {
		t.Fatalf("%s: want refs/zn/state/spend entries, got none", id)
	}
	var all []spendutil.Row
	for w, body := range blobs {
		rows, err := spendutil.ParseTSV(body)
		if err != nil {
			t.Fatalf("%s: parse writer %s: %v", id, w, err)
		}
		all = append(all, rows...)
	}
	if len(all) == 0 {
		t.Fatalf("%s: no rows parsed from refs/zn/state/spend", id)
	}
	return all[len(all)-1]
}

func TestSpendRollbackRestoresFilesAndKeepsBuffer(t *testing.T) {
	t.Parallel()
	f := newSpendFixture(t)
	if code, _, errS := f.run(f.wtDir, f.env, "c0010", "--phase", "design-review", "--model", "claude-opus-4-6"); code != 0 {
		t.Fatalf("seed spend: code=%d err=%q", code, errS)
	}
	if len(f.spendFiles(t, "c0010")) != 0 {
		t.Fatalf("seed spend must not create spend.d files: %v", f.spendFiles(t, "c0010"))
	}
	if len(f.busSpendBlobs(t, "c0010")) != 1 {
		t.Fatalf("seed spend must write 1 writer blob to refs/zn/state/spend")
	}
	if len(f.busSpendBlobs(t, "c0011")) != 0 {
		t.Fatal("c0011 must start with no spend bus entry")
	}
	if code, _, errS := f.run(f.wtDir, f.env, "R0010", "--phase", "design-review", "--begin"); code != 0 {
		t.Fatalf("begin: code=%d err=%q", code, errS)
	}
	bufPath := filepath.Join(f.wtDir, ".cache", "measure.tsv")
	bufBefore := readFile(t, bufPath)
	if !strings.Contains(bufBefore, "R0010") {
		t.Fatalf("the begin line is not in the buffer: %q", bufBefore)
	}

	// Block refs/zn/state/spend updates via a lock file so AppendLocalSpend fails cleanly and keeps the buffer untouched.
	lockPath := filepath.Join(f.mainDir, ".git", "refs", "zn", "state", "spend.lock")
	writeFile(t, lockPath, "locked\n", 0o644)
	t.Cleanup(func() { _ = os.Remove(lockPath) })
	code, _, errS := f.run(f.wtDir, f.env, "R0010", "--phase", "design-review", "--model", "claude-opus-4-6")
	if code != 1 || !strings.Contains(errS, "could not write the measured row") {
		t.Fatalf("failed bus write: code=%d err=%q", code, errS)
	}
	if got := f.spendFiles(t, "c0011"); len(got) != 0 {
		t.Fatalf("failed write left a spend.d file: %v", got)
	}
	if got := readFile(t, bufPath); got != bufBefore {
		t.Fatalf("a failed write changed the buffer:\nbefore %q\nafter  %q", bufBefore, got)
	}
}

func TestSpendSpanReadsSessionsAndSharesTokensOnce(t *testing.T) {
	t.Parallel()
	f := newSpendFixture(t)
	if code, _, errS := f.run(f.wtDir, f.env, "R0010", "--phase", "design-review", "--begin"); code != 0 {
		t.Fatalf("begin: code=%d err=%q", code, errS)
	}
	now := time.Now().UTC()
	ts := now.Format("2006-01-02T15:04:05.000Z")
	claudeLine := func(id string, in int) string {
		return `{"type":"assistant","timestamp":"` + ts + `","message":{"id":"` + id + `","model":"claude-test-1","usage":{"input_tokens":` +
			strconv.Itoa(in) + `,"cache_creation_input_tokens":20,"output_tokens":30}}}` + "\n"
	}
	// This checkout's Claude and Grok sessions, inside the span.
	claudeEnc := strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimRight(f.wtDir, "/"))
	writeFile(t, filepath.Join(f.home, ".claude", "projects", claudeEnc, "s1.jsonl"), claudeLine("msg_1", 100), 0o644)
	writeFile(t, filepath.Join(f.home, ".grok", "sessions", guardutil.EncodePath(f.wtDir), "g1", "updates.jsonl"),
		`{"timestamp":`+strconv.FormatInt(now.Unix(), 10)+`,"totalTokens":1000}`+"\n", 0o644)
	// Another checkout's session in the same window must not count.
	writeFile(t, filepath.Join(f.home, ".claude", "projects", "-elsewhere-checkout", "s2.jsonl"), claudeLine("msg_2", 90000), 0o644)

	code, out, errS := f.run(f.wtDir, f.env, "R0010", "--phase", "design-review", "--model", "claude-opus-4-6", "--note", "design-review-001")
	if code != 0 {
		t.Fatalf("spend: code=%d out=%q err=%q", code, out, errS)
	}
	primary := f.lastRow(t, "c0010")
	if primary.Tokens == nil || *primary.Tokens != 1150 {
		t.Fatalf("c0010 must carry the span's 150 Claude + 1000 Grok tokens: %+v", primary)
	}
	if primary.AI == nil {
		t.Fatalf("c0010 must carry the span's AI time: %+v", primary)
	}
	if primary.Model != "claude-test-1" {
		t.Fatalf("the model read from the session must win over --model: %q", primary.Model)
	}
	if !strings.Contains(primary.Subject, "grok tokens=1000") {
		t.Fatalf("the row's note must name the Grok reading: %q", primary.Subject)
	}
	other := f.lastRow(t, "c0011")
	if other.Tokens != nil || other.AI != nil {
		t.Fatalf("c0011 must carry neither tokens nor AI time: %+v", other)
	}
	for _, cell := range []string{"tokens", "ai"} {
		if !strings.Contains(","+other.Unmeasured+",", ","+cell+",") {
			t.Fatalf("c0011's unmeasured cells must name %s: %q", cell, other.Unmeasured)
		}
	}
}

func TestSpendCommitsOnlyItsRow(t *testing.T) {
	t.Parallel()
	f := newSpendFixture(t)
	headBefore := runGit(t, f.wtDir, f.env, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(f.wtDir, "unrelated.txt"), "other work\n", 0o644)
	runGit(t, f.wtDir, f.env, "add", "unrelated.txt")
	if code, _, errS := f.run(f.wtDir, f.env, "c0010", "--phase", "design-review", "--model", "claude-opus-4-6"); code != 0 {
		t.Fatalf("spend: code=%d err=%q", code, errS)
	}
	if headAfter := runGit(t, f.wtDir, f.env, "rev-parse", "HEAD"); headAfter != headBefore {
		t.Fatalf("spend must not advance branch HEAD: before=%s after=%s", headBefore, headAfter)
	}
	if len(f.busSpendBlobs(t, "c0010")) != 1 {
		t.Fatalf("expected c0010 spend entry on refs/zn/state/spend")
	}
	if staged := runGit(t, f.wtDir, f.env, "diff", "--cached", "--name-only"); staged != "unrelated.txt" {
		t.Fatalf("other staged work must stay staged: %q", staged)
	}
}

func TestSpendReportsAnUnwrittenBuffer(t *testing.T) {
	t.Parallel()
	f := newSpendFixture(t)
	if code, _, errS := f.run(f.wtDir, f.env, "c0010", "--phase", "design-review", "--begin"); code != 0 {
		t.Fatalf("begin: code=%d err=%q", code, errS)
	}
	cacheDir := filepath.Join(f.wtDir, ".cache")
	if err := os.Chmod(cacheDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cacheDir, 0o755) })
	code, out, errS := f.run(f.wtDir, f.env, "c0010", "--phase", "design-review", "--model", "claude-opus-4-6")
	if code != 0 || !strings.Contains(out, "c0010 design-review +0/-0 measured") {
		t.Fatalf("the row must still be committed: code=%d out=%q err=%q", code, out, errS)
	}
	if !strings.Contains(errS, "spend: the row is committed, but .cache/measure.tsv was not updated: ") {
		t.Fatalf("an unwritten buffer must be reported: %q", errS)
	}
}
