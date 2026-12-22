package d0328accept

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

func cleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	if g, err := exec.LookPath("git"); err == nil {
		return g
	}
	return "git"
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBin(), args...)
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

func runCmd(t *testing.T, bin, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v failed: %v", bin, args, err)
		}
	}
	return code, out.String(), errBuf.String()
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

func claudeJSONL(ts, id, model string, inputTokens int) string {
	return `{"type":"assistant","timestamp":"` + ts + `","message":{"id":"` + id + `","model":"` + model + `","usage":{"input_tokens":` +
		strconv.Itoa(inputTokens) + `,"cache_creation_input_tokens":20,"output_tokens":30}}}` + "\n"
}

func realClaudeFolder(cwd string) string {
	norm := strings.TrimRight(cwd, "/")
	return strings.NewReplacer("/", "-", ".", "-").Replace(norm)
}

func hasCSVToken(csv, want string) bool {
	for _, part := range strings.Split(csv, ",") {
		if strings.TrimSpace(part) == want {
			return true
		}
	}
	return false
}

func TestD0328AC1_SpendMeasuresWorktreeClaudeSession(t *testing.T) {
	t.Parallel()
	znBin := os.Getenv("D0328_ZN")
	if znBin == "" {
		t.Fatal("D0328_ZN must point to the compiled zn binary under test")
	}

	base := t.TempDir()
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanPath(),
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=D0328 Tester",
		"GIT_AUTHOR_EMAIL=d0328@example.invalid",
		"GIT_COMMITTER_NAME=D0328 Tester",
		"GIT_COMMITTER_EMAIL=d0328@example.invalid",
		"ZN_LIVE=off",
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}

	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(mainDir, ".worktree", "prep_d0328")

	runGit(t, base, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, base, env, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, env, "remote", "add", "origin", origin)

	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "lib", "fence.sh"),
		"pickman_guarded() { echo unguarded; return 0; }\n")
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "100\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: c0010\nslug: c0010\nraft: \ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0010\n")

	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-qm", "seed")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-q", "-b", "prep-d0328", wtDir, "origin/main")

	wtReal, err := filepath.EvalSymlinks(wtDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", wtDir, err)
	}

	if code, out, errS := runCmd(t, znBin, wtReal, env, "spend", "c0010", "--phase", "prep", "--begin"); code != 0 {
		t.Fatalf("spend --begin failed: code=%d out=%q err=%q", code, out, errS)
	}

	// Seed the Claude session ONLY under the real project folder name for wtReal ('.' and '/' -> '-', '_' preserved, no trailing '-').
	ts := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	sessionPath := filepath.Join(home, ".claude", "projects", realClaudeFolder(wtReal+"/"), "s1.jsonl")
	writeFile(t, sessionPath, claudeJSONL(ts, "msg_d0328", "claude-test-d0328", 100))

	if code, out, errS := runCmd(t, znBin, wtReal, env, "spend", "c0010", "--phase", "prep"); code != 0 {
		t.Fatalf("spend failed: code=%d out=%q err=%q", code, out, errS)
	}

	listed := runGit(t, wtReal, env, "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/c0010")
	var rowLine, headerLine string
	for _, rel := range strings.Split(listed, "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		tsv := runGit(t, wtReal, env, "show", "refs/zn/state/spend:"+rel)
		lines := strings.Split(strings.TrimSpace(tsv), "\n")
		if len(lines) >= 2 {
			headerLine = lines[0]
			rowLine = lines[len(lines)-1]
		}
	}
	if headerLine == "" || rowLine == "" {
		t.Fatalf("no spend row found in refs/zn/state/spend for items/c0010 (listed=%q)", listed)
	}
	cols := strings.Split(headerLine, "\t")
	vals := strings.Split(rowLine, "\t")
	row := make(map[string]string, len(cols))
	for i, k := range cols {
		if i < len(vals) {
			row[k] = vals[i]
		}
	}
	if row["tokens"] != "150" {
		t.Fatalf("tokens = %q, want 150 (row=%v)", row["tokens"], row)
	}
	if row["ai"] == "" {
		t.Fatalf("ai must be measured (row=%v)", row)
	}
	if row["model"] != "claude-test-d0328" {
		t.Fatalf("model = %q, want claude-test-d0328 (row=%v)", row["model"], row)
	}
	if hasCSVToken(row["unmeasured"], "tokens") || hasCSVToken(row["unmeasured"], "ai") {
		t.Fatalf("unmeasured must contain neither tokens nor ai, got %q (row=%v)", row["unmeasured"], row)
	}
}

func TestD0328AC2_SessionSpanAndRunningMapOnlySlashAndDot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	cwdNoSlash := filepath.Join(base, "a_b", ".worktree", "item_one")
	cwdWithSlash := cwdNoSlash + "/"

	now := time.Now().UTC().Truncate(time.Second)
	t1 := now.Add(-10 * time.Second).Format("2006-01-02T15:04:05.000Z")
	t2 := now.Format("2006-01-02T15:04:05.000Z")
	sinceISO := now.Add(-60 * time.Second).Format("2006-01-02T15:04:05.000Z")
	untilISO := now.Add(60 * time.Second).Format("2006-01-02T15:04:05.999Z")
	sinceUnix := now.Add(-60 * time.Second).Unix()
	untilUnix := now.Add(60 * time.Second).Unix()

	goodBody := claudeJSONL(t1, "msg_1", "claude-test-d0328", 100) +
		`{"type":"assistant","timestamp":"` + t2 + `","message":{"id":"msg_2","model":"claude-test-d0328","usage":{"input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":0}}}` + "\n"

	projects := filepath.Join(home, ".claude", "projects")
	goodEnc := realClaudeFolder(cwdWithSlash)
	writeFile(t, filepath.Join(projects, goodEnc, "s1.jsonl"), goodBody)

	// Decoys for the three wrong spellings: trailing '-', unmapped '.', and mapped '_'.
	decoys := map[string]string{
		goodEnc + "-":                            "claude-wrong-trailing",
		strings.ReplaceAll(cwdNoSlash, "/", "-"): "claude-wrong-dot",
		strings.NewReplacer("/", "-", ".", "-", "_", "-").Replace(cwdNoSlash): "claude-wrong-underscore",
	}
	for enc, model := range decoys {
		if enc == goodEnc {
			t.Fatalf("decoy encoding %q collided with good encoding %q", enc, goodEnc)
		}
		writeFile(t, filepath.Join(projects, enc, "s1.jsonl"), claudeJSONL(t2, "msg_bad", model, 90000))
	}

	env := map[string]string{
		"HOME":                   home,
		"CLAUDE_CODE_SESSION_ID": "s1",
	}

	span := guardutil.SessionSpan(cwdWithSlash, sinceISO, sinceUnix, untilISO, untilUnix, env, false, false, nil)
	if !span.HasTokens || span.Tokens != 150 {
		t.Fatalf("SessionSpan tokens = (%v, %d), want (true, 150); full=%+v", span.HasTokens, span.Tokens, span)
	}
	if !span.HasAI || span.AI <= 0 {
		t.Fatalf("SessionSpan AI = (%v, %v), want (true, >0); full=%+v", span.HasAI, span.AI, span)
	}
	if span.Model != "claude-test-d0328" {
		t.Fatalf("SessionSpan model = %q, want claude-test-d0328; full=%+v", span.Model, span)
	}
	if hasCSVToken(span.Unmeasured, "tokens") || hasCSVToken(span.Unmeasured, "ai") {
		t.Fatalf("SessionSpan unmeasured = %q, want neither tokens nor ai", span.Unmeasured)
	}

	running := guardutil.SessionRunning(cwdWithSlash, env, false)
	if !running.HasTokens || running.Tokens != 150 {
		t.Fatalf("SessionRunning tokens = (%v, %d), want (true, 150); full=%+v", running.HasTokens, running.Tokens, running)
	}
	if !running.HasAI || running.AI <= 0 {
		t.Fatalf("SessionRunning AI = (%v, %v), want (true, >0); full=%+v", running.HasAI, running.AI, running)
	}
	if running.Model != "claude-test-d0328" {
		t.Fatalf("SessionRunning model = %q, want claude-test-d0328; full=%+v", running.Model, running)
	}
}
