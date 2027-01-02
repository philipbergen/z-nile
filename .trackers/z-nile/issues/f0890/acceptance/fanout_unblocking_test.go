package f0890_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fanoutBlocker struct {
	Reason      string `json:"reason"`
	BlockerKind string `json:"blocker_kind"`
	BlockerPath string `json:"blocker_path"`
	BlockedBy   string `json:"blocked_by"`
	NextAction  string `json:"next_action"`
}

type fanoutTask struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Activity string   `json:"activity"`
	Level    string   `json:"level"`
	Argv     []string `json:"argv"`
	Paths    []string `json:"paths"`
	Why      string   `json:"why"`
}

type fanoutSkip struct {
	ID          string `json:"id"`
	Reason      string `json:"reason"`
	BlockerKind string `json:"blocker_kind"`
	BlockerPath string `json:"blocker_path"`
	BlockedBy   string `json:"blocked_by"`
	NextAction  string `json:"next_action"`
}

type fanoutPlan struct {
	MaxConcurrency  int                      `json:"max_concurrency"`
	Tasks           []fanoutTask             `json:"tasks"`
	Skips           []fanoutSkip             `json:"skips"`
	Isolated        map[string]string        `json:"isolated"`
	IsolatedDetails map[string]fanoutBlocker `json:"isolated_details"`
}

type fanoutStop struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exit_code"`
	Reason   string `json:"reason"`
}

type fanoutResult struct {
	Waves      int               `json:"waves"`
	Completed  []string          `json:"completed"`
	Stopped    []fanoutStop      `json:"stopped"`
	Isolated   map[string]string `json:"isolated"`
	GlobalStop string            `json:"global_stop"`
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0890_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func znBin(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("F0890_ZN"); bin != "" {
		return bin
	}
	return filepath.Join(repoTop(t), "zn")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeExec(t *testing.T, path, content string) {
	t.Helper()
	writeFile(t, path, content)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

func realGit() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func cleanFixtureEnv(extra []string) []string {
	drop := map[string]bool{
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_HEADLESS":                 true,
		"ZN_CLI":                      true,
		"ZN_WORKER":                   true,
		"ZN_WORKER_PID":               true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_TOP":                      true,
		"ZN_LAUNCHER_TOP":             true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"ANTIGRAVITY_AGENT":           true,
		"GIT_DIR":                     true,
		"GIT_WORK_TREE":               true,
		"GIT_INDEX_FILE":              true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+8)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if ok && drop[k] {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=f0890-test",
		"GIT_AUTHOR_EMAIL=f0890-test@example.invalid",
		"GIT_COMMITTER_NAME=f0890-test",
		"GIT_COMMITTER_EMAIL=f0890-test@example.invalid",
		"PICKMAN_PUBLISH=0",
		"ZN_LIVE=off",
	)
	out = append(out, extra...)
	return out
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(), args...)
	cmd.Dir = dir
	cmd.Env = cleanFixtureEnv(nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s in %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), dir, err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func makeFixtureRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	work := filepath.Join(base, "repo")
	gitRun(t, base, "init", "--bare", "-b", "main", origin)
	gitRun(t, base, "init", "-b", "main", work)
	gitRun(t, work, "remote", "add", "origin", origin)
	writeFile(t, filepath.Join(work, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(work, ".trackers", "next"), "issue 100 seed\nraft 100 seed\n")
	writeFile(t, filepath.Join(work, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	for rel, body := range files {
		writeFile(t, filepath.Join(work, filepath.FromSlash(rel)), body)
	}
	gitRun(t, work, "add", ".")
	gitRun(t, work, "commit", "-q", "-m", "fixture seed")
	gitRun(t, work, "push", "-q", "origin", "main")
	gitRun(t, work, "fetch", "-q", "origin", "main")
	return work
}

func commitAndPush(t *testing.T, repo string, files map[string]string, message string) int64 {
	t.Helper()
	for rel, body := range files {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(rel)), body)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-q", "-m", message)
	gitRun(t, repo, "push", "-q", "origin", "main")
	gitRun(t, repo, "fetch", "-q", "origin", "main")
	raw := strings.TrimSpace(gitRun(t, repo, "log", "-1", "--format=%ct", "origin/main"))
	ts, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse commit timestamp %q: %v", raw, err)
	}
	return ts
}

func runFanoutDryJSON(t *testing.T, repo string, extraEnv []string, args ...string) fanoutPlan {
	t.Helper()
	full := append([]string{"work", "fanout", "--dry-run", "--json"}, args...)
	cmd := exec.Command(znBin(t), full...)
	cmd.Dir = repo
	cmd.Env = cleanFixtureEnv(extraEnv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("zn %s failed: %v\nstdout: %s\nstderr: %s", strings.Join(full, " "), err, stdout.String(), stderr.String())
	}
	var plan fanoutPlan
	if err := json.Unmarshal(stdout.Bytes(), &plan); err != nil {
		t.Fatalf("decode fanout json: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	return plan
}

func runFanoutDryText(t *testing.T, repo string, extraEnv []string, args ...string) string {
	t.Helper()
	full := append([]string{"work", "fanout", "--dry-run"}, args...)
	cmd := exec.Command(znBin(t), full...)
	cmd.Dir = repo
	cmd.Env = cleanFixtureEnv(extraEnv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("zn %s failed: %v\nstdout: %s\nstderr: %s", strings.Join(full, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func runFanoutExec(t *testing.T, repo string, extraEnv []string, args ...string) fanoutResult {
	t.Helper()
	full := append([]string{"work", "fanout", "--json"}, args...)
	cmd := exec.Command(znBin(t), full...)
	cmd.Dir = repo
	cmd.Env = cleanFixtureEnv(extraEnv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("zn %s failed: %v\nstdout: %s\nstderr: %s", strings.Join(full, " "), err, stdout.String(), stderr.String())
	}
	var res fanoutResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode fanout result json: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	return res
}

func issueDoc(id, status, design, risk, approval string, deps []string, extraBody string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("id: " + id + "\n")
	b.WriteString("type: feature\n")
	b.WriteString("title: Issue " + id + "\n")
	b.WriteString("slug: issue-" + id + "\n")
	b.WriteString("raft:\n")
	b.WriteString("depends_on: [" + strings.Join(deps, ", ") + "]\n")
	b.WriteString("emergent: false\n")
	b.WriteString("design: " + design + "\n")
	b.WriteString("risk: " + risk + "\n")
	if approval != "" {
		b.WriteString("approval: " + approval + "\n")
	}
	b.WriteString("idea: challenged\n")
	b.WriteString("created: 2027-01-01\n")
	b.WriteString("status: " + status + "\n")
	b.WriteString("---\n\n# " + id + "\n\n## Problem\nTest issue.\n\n## Solution\nTest.\n")
	if extraBody != "" {
		b.WriteString("\n" + extraBody + "\n")
	}
	b.WriteString("\n## Acceptance criteria\n")
	return b.String()
}

func raftDoc(id, status, design string, issues []string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("id: " + id + "\n")
	b.WriteString("type: feature\n")
	b.WriteString("title: Raft " + id + "\n")
	b.WriteString("slug: raft-" + id + "\n")
	b.WriteString("issues: [" + strings.Join(issues, ", ") + "]\n")
	b.WriteString("design: " + design + "\n")
	b.WriteString("risk: normal\n")
	b.WriteString("created: 2027-01-01\n")
	b.WriteString("status: " + status + "\n")
	b.WriteString("---\n\n# " + id + "\n\n## Order\n")
	for _, m := range issues {
		b.WriteString("- " + m + "\n")
	}
	return b.String()
}

func taskByID(plan fanoutPlan) map[string]fanoutTask {
	out := make(map[string]fanoutTask, len(plan.Tasks))
	for _, t := range plan.Tasks {
		out[t.ID] = t
	}
	return out
}

func skipByID(plan fanoutPlan) map[string]fanoutSkip {
	out := make(map[string]fanoutSkip, len(plan.Skips))
	for _, s := range plan.Skips {
		out[s.ID] = s
	}
	return out
}

// TestF0890AC1_AutoReadyStandalonePrepared verifies standalone prepared issues are scheduled as
// `zn ready <id>` tasks while grouped, ReadyWhy-blocked, and dep-blocked standalone issues stay skipped.
func TestF0890AC1_AutoReadyStandalonePrepared(t *testing.T) {
	t.Parallel()
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	ideaRev := "# Idea review\n\nVerdict: approve\n"
	files := map[string]string{
		// Standalone prepared, ready to auto-ready.
		".trackers/z-nile/issues/f0010/f0010.md":           issueDoc("f0010", "prepared-one-two-three", "ready", "normal", "", nil, "## Design\n\n### Touched modules\n- `z-nile/go/internal/cmd/work/fanout.go`"),
		".trackers/z-nile/issues/f0010/check.sh":           checkSh,
		".trackers/z-nile/issues/f0010/idea-review-001.md": ideaRev,
		// Standalone prepared but pre-code approval required (ReadyWhy blocker).
		".trackers/z-nile/issues/f0011/f0011.md":           issueDoc("f0011", "prepared-one-two-four", "ready", "normal", "pre-code", nil, "## Design\n\n### Touched modules\n- `z-nile/go/internal/cmd/work/cmd.go`"),
		".trackers/z-nile/issues/f0011/check.sh":           checkSh,
		".trackers/z-nile/issues/f0011/idea-review-001.md": ideaRev,
		// Standalone prepared but grouped by backlog raft R0010.
		".trackers/z-nile/issues/f0012/f0012.md":           issueDoc("f0012", "prepared-one-two-five", "ready", "normal", "", nil, "## Design\n\n### Touched modules\n- `z-nile/go/internal/cmd/work/hot.go`"),
		".trackers/z-nile/issues/f0012/check.sh":           checkSh,
		".trackers/z-nile/issues/f0012/idea-review-001.md": ideaRev,
		".trackers/z-nile/rafts/R0010/R0010.md":            raftDoc("R0010", "preparing-one-two-five", "draft", []string{"f0012"}),
		// Standalone prepared but depends on unlanded f0010.
		".trackers/z-nile/issues/f0013/f0013.md":           issueDoc("f0013", "prepared-one-two-six", "ready", "normal", "", []string{"f0010"}, "## Design\n\n### Touched modules\n- `z-nile/go/internal/cmd/work/work.go`"),
		".trackers/z-nile/issues/f0013/check.sh":           checkSh,
		".trackers/z-nile/issues/f0013/idea-review-001.md": ideaRev,
	}
	repo := makeFixtureRepo(t, files)

	plan := runFanoutDryJSON(t, repo, nil, "--concurrency", "4")
	tasks := taskByID(plan)
	skips := skipByID(plan)

	got, ok := tasks["f0010"]
	if !ok {
		t.Fatalf("expected standalone prepared f0010 in tasks, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
	}
	if got.Kind != "ready" {
		t.Fatalf("expected f0010 kind=ready, got %+v", got)
	}
	if !slices.Equal(got.Argv, []string{"zn", "ready", "f0010"}) {
		t.Fatalf("expected f0010 argv=[zn ready f0010], got %+v", got.Argv)
	}
	for _, blocked := range []string{"f0011", "f0012", "f0013"} {
		if _, inTasks := tasks[blocked]; inTasks {
			t.Fatalf("expected %s to remain skipped, got tasks=%+v", blocked, plan.Tasks)
		}
		if _, inSkips := skips[blocked]; !inSkips {
			t.Fatalf("expected %s in skips, got skips=%+v", blocked, plan.Skips)
		}
	}

	// Execution mode invokes `zn ready f0010`.
	mark := filepath.Join(repo, ".cache", "f0890-ac1")
	stub := `#!/usr/bin/env bash
set -euo pipefail
mkdir -p "$F0890_MARK"
echo "$*" >> "$F0890_MARK/argv.log"
exit 0
`
	writeExec(t, filepath.Join(repo, "zn"), stub)
	res := runFanoutExec(t, repo, []string{"F0890_MARK=" + mark}, "--concurrency", "4", "--max-waves", "1")
	if !slices.Contains(res.Completed, "f0010") {
		t.Fatalf("expected f0010 completed in exec mode, got %+v", res)
	}
	raw, err := os.ReadFile(filepath.Join(mark, "argv.log"))
	if err != nil {
		t.Fatalf("read argv.log: %v", err)
	}
	if !strings.Contains(string(raw), "ready f0010") {
		t.Fatalf("expected stub to receive `ready f0010`, got %q", string(raw))
	}
}

// TestF0890AC2_IgnoreEmptyBacklogRafts verifies empty backlog rafts (no member issues, even with
// a dispatch questions.md) are ignored by zn work fanout while unrelated ready work runs.
func TestF0890AC2_IgnoreEmptyBacklogRafts(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".trackers/z-nile/rafts/R0080/R0080.md":            raftDoc("R0080", "prepared-empty-one-two", "ready", nil),
		".trackers/z-nile/issues/f0010/f0010.md":           issueDoc("f0010", "new-ready-one-two", "draft", "normal", "", nil, ""),
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
	}
	repo := makeFixtureRepo(t, files)
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "R0080", "questions.md"), "## Q1\nStale empty raft question.\n")

	plan := runFanoutDryJSON(t, repo, nil, "--concurrency", "4")
	tasks := taskByID(plan)
	skips := skipByID(plan)

	if _, ok := tasks["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not appear in tasks, got %+v", plan.Tasks)
	}
	if _, ok := skips["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not appear in skips, got %+v", plan.Skips)
	}
	if _, ok := plan.Isolated["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not appear in isolated, got %+v", plan.Isolated)
	}
	if _, ok := plan.IsolatedDetails["R0080"]; ok {
		t.Fatalf("empty backlog raft R0080 must not appear in isolated_details, got %+v", plan.IsolatedDetails)
	}
	if tasks["f0010"].Kind != "design" {
		t.Fatalf("expected unrelated ready issue f0010 scheduled as design, got %+v", plan.Tasks)
	}
}

// TestF0890AC3_IgnoreStaleDispatchQuestions verifies stale dispatch questions.md files are ignored
// (missing item, inline ruled marker, all Open to the human bullets ruled on origin/main, or mtime
// predating ruling commit) while genuine unanswered questions.md files still block and isolate.
func TestF0890AC3_IgnoreStaleDispatchQuestions(t *testing.T) {
	t.Parallel()
	ideaRev := "# Idea review\n\nVerdict: approve\n"
	files := map[string]string{
		// Inline ruled marker in dispatch questions.md.
		".trackers/z-nile/issues/f0011/f0011.md":           issueDoc("f0011", "new-stale-one-two", "draft", "normal", "", nil, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0011/idea-review-001.md": ideaRev,
		// Every Open to the human bullet already ruled on origin/main.
		".trackers/z-nile/issues/f0012/f0012.md":           issueDoc("f0012", "new-stale-one-three", "draft", "normal", "", nil, "## Open to the human\n- F1: Option A or B.\n  Ruled (user, 2026-12-28): Option A."),
		".trackers/z-nile/issues/f0012/idea-review-001.md": ideaRev,
		// Will gain a ruling commit on origin/main; dispatch file will predate it.
		".trackers/z-nile/issues/f0013/f0013.md":           issueDoc("f0013", "new-stale-one-four", "draft", "normal", "", nil, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0013/idea-review-001.md": ideaRev,
		".trackers/z-nile/issues/f0014/f0014.md":           issueDoc("f0014", "new-stale-one-five", "draft", "normal", "", []string{"f0013"}, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0014/idea-review-001.md": ideaRev,
		// Genuine unanswered dispatch questions.md + dependent.
		".trackers/z-nile/issues/f0015/f0015.md":           issueDoc("f0015", "new-real-one-six", "draft", "normal", "", nil, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0015/idea-review-001.md": ideaRev,
		".trackers/z-nile/issues/f0016/f0016.md":           issueDoc("f0016", "new-real-one-seven", "draft", "normal", "", []string{"f0015"}, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0016/idea-review-001.md": ideaRev,
		// Had an earlier ruling commit, then a NEWER genuine questions.md was written after it.
		".trackers/z-nile/issues/f0017/f0017.md":           issueDoc("f0017", "new-real-one-eight", "draft", "normal", "", nil, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0017/idea-review-001.md": ideaRev,
	}
	repo := makeFixtureRepo(t, files)

	// Record ruling commits for f0013 and f0017 on origin/main.
	rulingTS := commitAndPush(t, repo, map[string]string{
		".trackers/z-nile/issues/f0013/f0013.md": issueDoc("f0013", "new-stale-one-four", "draft", "normal", "", nil, "Scope decision (user, 2026-12-28): \"proceed with Option A\"\n\n## Open to the human\nnone"),
		".trackers/z-nile/issues/f0017/f0017.md": issueDoc("f0017", "new-real-one-eight", "draft", "normal", "", nil, "Scope decision (user, 2026-12-28): \"earlier ruling\"\n\n## Open to the human\nnone"),
	}, "tracker: record 2026-12-28 rulings")

	// Missing tracker item f9999.
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "f9999", "questions.md"), "## Q1\nOrphan question.\n")
	// Inline ruled marker on f0011.
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "f0011", "questions.md"), "## Q1\nShould we proceed?\nRULED 2026-12-28: yes.\n")
	// Already-ruled on origin/main for f0012.
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "f0012", "questions.md"), "## Q1\nOption A or B?\n")
	// Predating ruling commit for f0013.
	q13 := filepath.Join(repo, ".cache", "dispatch", "f0013", "questions.md")
	writeFile(t, q13, "## Q1\nStale pre-ruling question.\n")
	beforeRuling := time.Unix(rulingTS-3600, 0)
	if err := os.Chtimes(q13, beforeRuling, beforeRuling); err != nil {
		t.Fatalf("chtimes f0013: %v", err)
	}
	// Genuine unanswered questions.md for f0015.
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "f0015", "questions.md"), "## Q1\nUnanswered genuine question.\n")
	// Newer genuine questions.md after ruling commit for f0017.
	q17 := filepath.Join(repo, ".cache", "dispatch", "f0017", "questions.md")
	writeFile(t, q17, "## Q1\nFresh post-ruling question.\n")
	afterRuling := time.Unix(rulingTS+3600, 0)
	if err := os.Chtimes(q17, afterRuling, afterRuling); err != nil {
		t.Fatalf("chtimes f0017: %v", err)
	}

	plan := runFanoutDryJSON(t, repo, nil, "--concurrency", "6")
	tasks := taskByID(plan)

	if _, ok := plan.Isolated["f9999"]; ok {
		t.Fatalf("missing tracker item f9999 must not appear in isolated, got %+v", plan.Isolated)
	}
	for _, unblocked := range []string{"f0011", "f0012", "f0013"} {
		if plan.Isolated[unblocked] != "" {
			t.Fatalf("expected stale-question item %s not isolated, got isolated=%+v", unblocked, plan.Isolated)
		}
		if tasks[unblocked].Kind != "design" {
			t.Fatalf("expected stale-question item %s scheduled as design, got tasks=%+v skips=%+v", unblocked, plan.Tasks, plan.Skips)
		}
	}
	if plan.Isolated["f0014"] != "" {
		t.Fatalf("dependent f0014 of unblocked f0013 must not be isolated, got %+v", plan.Isolated)
	}
	for _, blocked := range []string{"f0015", "f0016", "f0017"} {
		if plan.Isolated[blocked] == "" {
			t.Fatalf("expected genuine-question item %s to remain isolated, got isolated=%+v", blocked, plan.Isolated)
		}
		if _, ok := tasks[blocked]; ok {
			t.Fatalf("expected genuine-question item %s excluded from tasks, got %+v", blocked, plan.Tasks)
		}
	}
}

// TestF0890AC4_StructuredBlockerMetadata verifies skips and isolated_details carry blocker_kind,
// blocker_path (when file-backed), blocked_by (when upstream-backed), and next_action in JSON
// while keeping isolated as <id>: <reason>, and verifies --dry-run prints those fields on skip/iso lines.
func TestF0890AC4_StructuredBlockerMetadata(t *testing.T) {
	t.Parallel()
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	ideaRev := "# Idea review\n\nVerdict: approve\n"
	files := map[string]string{
		".trackers/z-nile/issues/f0020/f0020.md":           issueDoc("f0020", "new-blk-one-two", "draft", "normal", "", nil, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0020/idea-review-001.md": ideaRev,
		".trackers/z-nile/issues/f0021/f0021.md":           issueDoc("f0021", "new-blk-one-three", "draft", "normal", "", []string{"f0020"}, "## Open to the human\nnone"),
		".trackers/z-nile/issues/f0021/idea-review-001.md": ideaRev,
		".trackers/z-nile/issues/f0022/f0022.md":           issueDoc("f0022", "prepared-blk-one-four", "ready", "normal", "pre-code", nil, "## Design\n\n### Touched modules\n- `z-nile/go/internal/cmd/work/fanout.go`"),
		".trackers/z-nile/issues/f0022/check.sh":           checkSh,
		".trackers/z-nile/issues/f0022/idea-review-001.md": ideaRev,
	}
	repo := makeFixtureRepo(t, files)
	writeFile(t, filepath.Join(repo, ".cache", "dispatch", "f0020", "questions.md"), "## Q1\nGenuine blocker.\n")

	plan := runFanoutDryJSON(t, repo, nil, "--concurrency", "4")
	skips := skipByID(plan)

	// Backward-compatible isolated map stays <id>: <reason>.
	if plan.Isolated["f0020"] == "" || plan.Isolated["f0021"] == "" {
		t.Fatalf("expected f0020 and f0021 in isolated map, got %+v", plan.Isolated)
	}

	// File-backed blocker f0020 in isolated_details and skips.
	iso20, ok := plan.IsolatedDetails["f0020"]
	if !ok {
		t.Fatalf("expected f0020 in isolated_details, got %+v", plan.IsolatedDetails)
	}
	if iso20.BlockerKind == "" || iso20.BlockerPath != ".cache/dispatch/f0020/questions.md" || iso20.NextAction == "" {
		t.Fatalf("expected file-backed blocker metadata for f0020, got %+v", iso20)
	}
	s20 := skips["f0020"]
	if s20.BlockerKind != iso20.BlockerKind || s20.BlockerPath != iso20.BlockerPath || s20.NextAction == "" {
		t.Fatalf("expected skip f0020 to match isolated_details, got skip=%+v iso=%+v", s20, iso20)
	}

	// Upstream-backed blocker f0021 in isolated_details and skips.
	iso21, ok := plan.IsolatedDetails["f0021"]
	if !ok {
		t.Fatalf("expected f0021 in isolated_details, got %+v", plan.IsolatedDetails)
	}
	if iso21.BlockerKind == "" || iso21.BlockedBy != "f0020" || iso21.NextAction == "" {
		t.Fatalf("expected upstream-backed blocker metadata for f0021, got %+v", iso21)
	}
	s21 := skips["f0021"]
	if s21.BlockerKind != iso21.BlockerKind || s21.BlockedBy != "f0020" || s21.NextAction == "" {
		t.Fatalf("expected skip f0021 to carry blocked_by=f0020 and next_action, got %+v", s21)
	}

	// Approval blocker f0022 in skips.
	s22, ok := skips["f0022"]
	if !ok {
		t.Fatalf("expected f0022 in skips, got %+v", plan.Skips)
	}
	if s22.BlockerKind == "" || !strings.Contains(s22.NextAction, "zn approve f0022") {
		t.Fatalf("expected approval blocker_kind and next_action for f0022, got %+v", s22)
	}

	// Human-readable --dry-run prints non-empty fields on skip and iso lines.
	text := runFanoutDryText(t, repo, nil, "--concurrency", "4")
	var skip20Line, skip21Line, skip22Line, iso20Line, iso21Line string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "skip f0020:"):
			skip20Line = trimmed
		case strings.HasPrefix(trimmed, "skip f0021:"):
			skip21Line = trimmed
		case strings.HasPrefix(trimmed, "skip f0022:"):
			skip22Line = trimmed
		case strings.HasPrefix(trimmed, "iso  f0020:"):
			iso20Line = trimmed
		case strings.HasPrefix(trimmed, "iso  f0021:"):
			iso21Line = trimmed
		}
	}
	for name, line := range map[string]string{
		"skip f0020": skip20Line,
		"iso f0020":  iso20Line,
	} {
		if !strings.Contains(line, "kind="+iso20.BlockerKind) || !strings.Contains(line, "path=.cache/dispatch/f0020/questions.md") || !strings.Contains(line, "next=") {
			t.Fatalf("%s line missing structured fields: %q\nfull output:\n%s", name, line, text)
		}
	}
	for name, line := range map[string]string{
		"skip f0021": skip21Line,
		"iso f0021":  iso21Line,
	} {
		if !strings.Contains(line, "kind="+iso21.BlockerKind) || !strings.Contains(line, "blocked_by=f0020") || !strings.Contains(line, "next=") {
			t.Fatalf("%s line missing structured fields: %q\nfull output:\n%s", name, line, text)
		}
	}
	if !strings.Contains(skip22Line, "kind="+s22.BlockerKind) || !strings.Contains(skip22Line, "zn approve f0022") {
		t.Fatalf("skip f0022 line missing structured fields: %q\nfull output:\n%s", skip22Line, text)
	}
}
