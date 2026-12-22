package f0727_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fanoutPlan struct {
	MaxConcurrency int               `json:"max_concurrency"`
	Tasks          []fanoutTask      `json:"tasks"`
	Skips          []fanoutSkip      `json:"skips"`
	Isolated       map[string]string `json:"isolated"`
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
	ID     string `json:"id"`
	Reason string `json:"reason"`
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
	if top := os.Getenv("F0727_TOP"); top != "" {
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
	if bin := os.Getenv("F0727_ZN"); bin != "" {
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
		"GIT_AUTHOR_NAME=f0727-test",
		"GIT_AUTHOR_EMAIL=f0727-test@example.invalid",
		"GIT_COMMITTER_NAME=f0727-test",
		"GIT_COMMITTER_EMAIL=f0727-test@example.invalid",
		"PICKMAN_PUBLISH=0",
		"ZN_LIVE=off",
	)
	out = append(out, extra...)
	return out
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

func runFanoutDry(t *testing.T, repo string, extraEnv []string, args ...string) fanoutPlan {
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

func taskMap(plan fanoutPlan) map[string]fanoutTask {
	out := make(map[string]fanoutTask, len(plan.Tasks))
	for _, task := range plan.Tasks {
		out[task.ID] = task
	}
	return out
}

func skipMap(plan fanoutPlan) map[string]string {
	out := make(map[string]string, len(plan.Skips))
	for _, s := range plan.Skips {
		out[s.ID] = s.Reason
	}
	return out
}

func stopMap(res fanoutResult) map[string]fanoutStop {
	out := make(map[string]fanoutStop, len(res.Stopped))
	for _, s := range res.Stopped {
		out[s.ID] = s
	}
	return out
}

func issueDoc(id, status, design, idea string, deps, touched []string) string {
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
	b.WriteString("risk: normal\n")
	if idea != "" {
		b.WriteString("idea: " + idea + "\n")
	}
	b.WriteString("created: 2026-12-21\n")
	b.WriteString("status: " + status + "\n")
	b.WriteString("---\n\n# " + id + "\n\n## Problem\nTest issue.\n\n## Solution\nTest.\n")
	if len(touched) > 0 {
		b.WriteString("\n## Design\n\n### Touched modules\n")
		for _, p := range touched {
			b.WriteString("- `" + p + "`\n")
		}
	}
	b.WriteString("\n## Acceptance criteria\n")
	return b.String()
}

func raftIssueDoc(id, raft, status, design string, deps, touched []string) string {
	doc := issueDoc(id, status, design, "challenged", deps, touched)
	return strings.Replace(doc, "raft:\n", "raft: "+raft+"\n", 1)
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
	b.WriteString("created: 2026-12-21\n")
	b.WriteString("status: " + status + "\n")
	b.WriteString("---\n\n# " + id + "\n\n## Order\n")
	for _, m := range issues {
		b.WriteString("- " + m + "\n")
	}
	return b.String()
}

func activeRaftDoc(id string, issues []string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("id: " + id + "\n")
	b.WriteString("type: feature\n")
	b.WriteString("title: Raft " + id + "\n")
	b.WriteString("slug: raft-" + id + "\n")
	b.WriteString("issues: [" + strings.Join(issues, ", ") + "]\n")
	b.WriteString("design: ready\n")
	b.WriteString("risk: normal\n")
	b.WriteString("created: 2026-12-21\n")
	b.WriteString("status: active-one-two-three\n")
	b.WriteString("---\n\n# " + id + "\n\n## Order\n")
	for _, m := range issues {
		b.WriteString("- " + m + "\n")
	}
	return b.String()
}

func commitAndPushFiles(t *testing.T, repo string, files map[string]string, message string) {
	t.Helper()
	for rel, body := range files {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(rel)), body)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-q", "-m", message)
	gitRun(t, repo, "push", "-q", "origin", "main")
	gitRun(t, repo, "fetch", "-q", "origin", "main")
}

// TestF0727AC1_IdeaAndDesignFanout checks that zn work fanout --dry-run --json fans out unblocked,
// unclaimed idea and design issues without open questions.md, respects --concurrency, and obeys model routing.
func TestF0727AC1_IdeaAndDesignFanout(t *testing.T) {
	t.Parallel()
	modelsTOML := strings.Join([]string{
		"[clis.claude]",
		`xlight = { model = "claude-haiku-5-5", effort = "low" }`,
		`light = { model = "claude-sonnet-5-5", effort = "medium" }`,
		`heavy = { model = "claude-opus-5-5", effort = "high" }`,
		`ultra = { model = "claude-fable-5-2", effort = "high" }`,
		"",
		"[clis.kimi]",
		`heavy = { model = "kimi-code-k3.1-pro" }`,
		"",
		"[activities.idea]",
		"max_tokens = 500000",
		`all = "xlight"`,
		"[activities.idea-challenge]",
		"max_tokens = 500000",
		`all = "light"`,
		"[activities.design]",
		"max_tokens = 3000000",
		`easy = "xlight"`,
		`normal = "heavy"`,
		`risky = "heavy"`,
		"[activities.design-review]",
		"max_tokens = 3000000",
		`easy = "light"`,
		`normal = "heavy"`,
		`risky = "ultra"`,
		"[activities.raft]",
		"max_tokens = 3000000",
		`easy = "xlight"`,
		`normal = "light"`,
		`risky = "heavy"`,
		"[activities.raft-review]",
		"max_tokens = 3000000",
		`easy = "light"`,
		`normal = "heavy"`,
		`risky = "ultra"`,
		"[activities.code]",
		"max_tokens = 12000000",
		`easy = "xlight"`,
		`normal = "light"`,
		`risky = "heavy"`,
		"[activities.final-review]",
		"max_tokens = 3000000",
		`easy = "light"`,
		`normal = "heavy"`,
		`risky = "ultra"`,
		"[activities.approve]",
		"max_tokens = 3000000",
		`all = "heavy"`,
		"",
	}, "\n")
	files := map[string]string{
		".models.toml":                                     modelsTOML,
		".trackers/z-nile/issues/f0010/f0010.md":           issueDoc("f0010", "new-alpha-beta-gamma", "draft", "unchallenged", nil, nil),
		".trackers/z-nile/issues/f0011/f0011.md":           issueDoc("f0011", "new-alpha-beta-delta", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0011/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0012/f0012.md":           issueDoc("f0012", "new-alpha-beta-epsil", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0012/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0012/questions.md":       "## Q1\nBlocked.\n",
		".trackers/z-nile/issues/f0013/f0013.md":           issueDoc("f0013", "new-alpha-beta-zetas", "draft", "challenged", []string{"f0012"}, nil),
		".trackers/z-nile/issues/f0013/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0014/f0014.md":           issueDoc("f0014", "new-alpha-beta-theta", "draft", "unchallenged", []string{"f0010"}, nil),
		".trackers/z-nile/issues/f0015/f0015.md":           issueDoc("f0015", "new-alpha-beta-iotas", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0015/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
	}
	repo := makeFixtureRepo(t, files)

	// Unfiltered concurrency 4 selects unchallenged idea (f0010) and challenged designs (f0011, f0015),
	// excludes questions.md (f0012), its dependent (f0013), and dependent of undesigned issue (f0014).
	plan := runFanoutDry(t, repo, nil, "--concurrency", "4")
	tasks := taskMap(plan)
	if tasks["f0010"].Kind != "idea" {
		t.Fatalf("expected f0010 as kind=idea, got %+v (tasks=%v)", tasks["f0010"], plan.Tasks)
	}
	for _, id := range []string{"f0011", "f0015"} {
		if tasks[id].Kind != "design" {
			t.Fatalf("expected %s as kind=design, got %+v (tasks=%v)", id, tasks[id], plan.Tasks)
		}
	}
	for _, excluded := range []string{"f0012", "f0013", "f0014"} {
		if _, ok := tasks[excluded]; ok {
			t.Fatalf("expected %s to be excluded from tasks, got %+v", excluded, plan.Tasks)
		}
	}
	if _, ok := plan.Isolated["f0012"]; !ok {
		t.Fatalf("expected f0012 in isolated map, got %+v", plan.Isolated)
	}
	if _, ok := plan.Isolated["f0013"]; !ok {
		t.Fatalf("expected dependent f0013 in isolated map, got %+v", plan.Isolated)
	}

	// Concurrency cap 1 selects at most 1 task.
	capped := runFanoutDry(t, repo, nil, "--concurrency", "1")
	if len(capped.Tasks) != 1 {
		t.Fatalf("expected concurrency=1 to select exactly 1 task, got %d: %+v", len(capped.Tasks), capped.Tasks)
	}

	// Existing model routing filter: kimi only has heavy (design), not light (idea), so f0010 must be skipped.
	routed := runFanoutDry(t, repo, []string{"ZN_CLI=kimi"}, "--concurrency", "4")
	routedTasks := taskMap(routed)
	if _, ok := routedTasks["f0010"]; ok {
		t.Fatalf("expected kimi to skip idea task f0010 per model routing, got %+v", routed.Tasks)
	}
	if routedTasks["f0011"].Kind != "design" {
		t.Fatalf("expected kimi to keep design task f0011, got %+v", routed.Tasks)
	}
}

// TestF0727AC2_IndependentRaftFanout checks dry-run selection and live parallel execution of disjoint ready
// rafts, while excluding overlapping (including mixed home/repo-relative), unknown-path, and unapproved-upstream
// (including active --on) rafts.
func TestF0727AC2_IndependentRaftFanout(t *testing.T) {
	t.Parallel()
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	raftCheckSh := "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n"
	files := map[string]string{
		".trackers/z-nile/issues/f0010/f0010.md":           raftIssueDoc("f0010", "R0010", "prepared-one-two-three", "ready", nil, []string{"src/alpha"}),
		".trackers/z-nile/issues/f0010/check.sh":           checkSh,
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0010/R0010.md":            raftDoc("R0010", "prepared-one-two-three", "ready", []string{"f0010"}),
		".trackers/z-nile/rafts/R0010/check.sh":            raftCheckSh,
		".trackers/z-nile/issues/f0011/f0011.md":           raftIssueDoc("f0011", "R0011", "prepared-one-two-four", "ready", nil, []string{"src/beta"}),
		".trackers/z-nile/issues/f0011/check.sh":           checkSh,
		".trackers/z-nile/issues/f0011/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0011/R0011.md":            raftDoc("R0011", "prepared-one-two-four", "ready", []string{"f0011"}),
		".trackers/z-nile/rafts/R0011/check.sh":            raftCheckSh,
		".trackers/z-nile/issues/f0012/f0012.md":           raftIssueDoc("f0012", "R0012", "prepared-one-two-five", "ready", nil, []string{"src/alpha/sub"}),
		".trackers/z-nile/issues/f0012/check.sh":           checkSh,
		".trackers/z-nile/issues/f0012/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0012/R0012.md":            raftDoc("R0012", "prepared-one-two-five", "ready", []string{"f0012"}),
		".trackers/z-nile/rafts/R0012/check.sh":            raftCheckSh,
		".trackers/z-nile/issues/f0013/f0013.md":           raftIssueDoc("f0013", "R0013", "prepared-one-two-six", "ready", nil, nil),
		".trackers/z-nile/issues/f0013/check.sh":           checkSh,
		".trackers/z-nile/issues/f0013/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0013/R0013.md":            raftDoc("R0013", "prepared-one-two-six", "ready", []string{"f0013"}),
		".trackers/z-nile/rafts/R0013/check.sh":            raftCheckSh,
		".trackers/z-nile/issues/f0014/f0014.md":           raftIssueDoc("f0014", "R0014", "prepared-one-two-seven", "ready", []string{"f0010"}, []string{"src/gamma"}),
		".trackers/z-nile/issues/f0014/check.sh":           checkSh,
		".trackers/z-nile/issues/f0014/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0014/R0014.md":            raftDoc("R0014", "prepared-one-two-seven", "ready", []string{"f0014"}),
		".trackers/z-nile/rafts/R0014/check.sh":            raftCheckSh,
		".trackers/z-nile/issues/f0015/f0015.md":           raftIssueDoc("f0015", "R0015", "prepared-one-two-eight", "ready", nil, []string{"z-nile/src/alpha"}),
		".trackers/z-nile/issues/f0015/check.sh":           checkSh,
		".trackers/z-nile/issues/f0015/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0015/R0015.md":            raftDoc("R0015", "prepared-one-two-eight", "ready", []string{"f0015"}),
		".trackers/z-nile/rafts/R0015/check.sh":            raftCheckSh,
	}
	repo := makeFixtureRepo(t, files)
	commitAndPushFiles(t, repo, map[string]string{
		".trackers/z-nile/issues/active/f0017/f0017.md":           raftIssueDoc("f0017", "R0017", "active-one-two-four", "ready", nil, []string{"src/epsilon"}),
		".trackers/z-nile/issues/active/f0017/check.sh":           checkSh,
		".trackers/z-nile/issues/active/f0017/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/active/R0017/R0017.md":            activeRaftDoc("R0017", []string{"f0017"}),
		".trackers/z-nile/rafts/active/R0017/check.sh":            raftCheckSh,
	}, "tracker: ready R0017")
	commitAndPushFiles(t, repo, map[string]string{
		".trackers/z-nile/issues/active/f0016/f0016.md":           raftIssueDoc("f0016", "R0016", "active-one-two-three", "ready", nil, []string{"src/delta"}),
		".trackers/z-nile/issues/active/f0016/check.sh":           checkSh,
		".trackers/z-nile/issues/active/f0016/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/active/R0016/R0016.md":            activeRaftDoc("R0016", []string{"f0016"}),
		".trackers/z-nile/rafts/active/R0016/check.sh":            raftCheckSh,
	}, "tracker: ready R0016\n\nLands: approved\nOn: R0017")

	// Dry-run selection and exclusion checks.
	plan := runFanoutDry(t, repo, nil, "--concurrency", "4")
	tasks := taskMap(plan)
	skips := skipMap(plan)
	if tasks["R0010"].Kind != "raft" || tasks["R0011"].Kind != "raft" || tasks["R0017"].Kind != "raft" {
		t.Fatalf("expected disjoint ready rafts R0010, R0011, and R0017 selected, got tasks=%+v skips=%+v", plan.Tasks, plan.Skips)
	}
	for _, excluded := range []string{"R0012", "R0013", "R0014", "R0015", "R0016"} {
		if _, ok := tasks[excluded]; ok {
			t.Fatalf("expected %s to be excluded from parallel batch, got tasks=%+v", excluded, plan.Tasks)
		}
		if skips[excluded] == "" {
			t.Fatalf("expected skip reason for %s, got skips=%+v", excluded, plan.Skips)
		}
	}

	// Execution mode: plant fixture ./zn stub with a bounded rendezvous proving R0010 and R0011 actually execute
	// concurrently alongside R0017 (concurrency 3 avoids R0017 starving R0011 under Order).
	markerDir := filepath.Join(repo, ".cache", "f0727-ac2")
	stub := `#!/usr/bin/env bash
set -euo pipefail
mkdir -p "$F0727_MARK"
id="${@: -1}"
echo "$id" >> "$F0727_MARK/ran.log"
if [[ $id == R0010 || $id == R0011 ]]; then
  touch "$F0727_MARK/entered-$id"
  peer="R0011"
  [[ $id == R0011 ]] && peer="R0010"
  deadline=$(( $(date +%s) + 5 ))
  while [[ ! -f "$F0727_MARK/entered-$peer" ]]; do
    if (( $(date +%s) >= deadline )); then
      echo "did not observe concurrent peer $peer" >&2
      exit 1
    fi
    sleep 0.05
  done
fi
exit 0
`
	writeExec(t, filepath.Join(repo, "zn"), stub)
	res := runFanoutExec(t, repo, []string{"F0727_MARK=" + markerDir}, "--concurrency", "3", "--max-waves", "1")
	if res.GlobalStop != "" {
		t.Fatalf("unexpected global stop: %+v", res)
	}
	if !slices.Contains(res.Completed, "R0010") || !slices.Contains(res.Completed, "R0011") {
		t.Fatalf("expected R0010 and R0011 completed concurrently, got %+v", res)
	}
	ranRaw, err := os.ReadFile(filepath.Join(markerDir, "ran.log"))
	if err != nil {
		t.Fatalf("read ran.log: %v", err)
	}
	for _, excluded := range []string{"R0012", "R0013", "R0014", "R0015", "R0016"} {
		if strings.Contains(string(ranRaw), excluded) {
			t.Fatalf("excluded raft %s must not execute; ran.log=%s", excluded, string(ranRaw))
		}
	}
}

// TestF0727AC3_PerItemStopIsolation checks both static dry-run isolation (questions.md) and live multi-wave
// execution isolation for all three stop causes (questions.md exit 3, pending approval exit 4, failing check.sh exit 1),
// verifying transitive dependents stay skipped while unrelated items complete.
func TestF0727AC3_PerItemStopIsolation(t *testing.T) {
	t.Parallel()
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	files := map[string]string{
		".trackers/z-nile/issues/f0020/f0020.md":           issueDoc("f0020", "new-iso-one-two", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0020/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0020/questions.md":       "## Q1\nNeeds human.\n",
		".trackers/z-nile/issues/f0021/f0021.md":           issueDoc("f0021", "new-iso-one-three", "draft", "challenged", []string{"f0020"}, nil),
		".trackers/z-nile/issues/f0021/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0022/f0022.md":           issueDoc("f0022", "new-iso-one-four", "draft", "challenged", []string{"f0021"}, nil),
		".trackers/z-nile/issues/f0022/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0023/f0023.md":           raftIssueDoc("f0023", "R0020", "prepared-iso-two-five", "ready", nil, []string{"src/unrelated"}),
		".trackers/z-nile/issues/f0023/check.sh":           checkSh,
		".trackers/z-nile/issues/f0023/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/rafts/R0020/R0020.md":            raftDoc("R0020", "prepared-iso-two-five", "ready", []string{"f0023"}),
		".trackers/z-nile/rafts/R0020/check.sh":            "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n",
		".trackers/z-nile/issues/f0024/f0024.md":           issueDoc("f0024", "new-iso-one-six", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0024/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
	}
	repo := makeFixtureRepo(t, files)

	// Static dry-run isolation.
	plan := runFanoutDry(t, repo, nil, "--concurrency", "4")
	tasks := taskMap(plan)
	for _, iso := range []string{"f0020", "f0021", "f0022"} {
		if plan.Isolated[iso] == "" {
			t.Fatalf("expected %s in isolated map, got %+v", iso, plan.Isolated)
		}
		if _, ok := tasks[iso]; ok {
			t.Fatalf("expected isolated %s excluded from tasks, got %+v", iso, plan.Tasks)
		}
	}
	if tasks["R0020"].Kind != "raft" || tasks["f0024"].Kind != "design" {
		t.Fatalf("expected unrelated R0020 and f0024 still scheduled, got %+v", plan.Tasks)
	}

	// Live multi-wave runtime stop isolation covering all three stop causes.
	liveFiles := map[string]string{
		".trackers/z-nile/issues/f0030/f0030.md":           issueDoc("f0030", "new-run-one-two", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0030/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0031/f0031.md":           issueDoc("f0031", "new-run-one-three", "draft", "challenged", []string{"f0030"}, nil),
		".trackers/z-nile/issues/f0031/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0032/f0032.md":           issueDoc("f0032", "new-run-one-four", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0032/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0033/f0033.md":           issueDoc("f0033", "new-run-one-five", "draft", "challenged", []string{"f0032"}, nil),
		".trackers/z-nile/issues/f0033/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0034/f0034.md":           issueDoc("f0034", "new-run-one-six", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0034/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0035/f0035.md":           issueDoc("f0035", "new-run-one-seven", "draft", "challenged", []string{"f0034"}, nil),
		".trackers/z-nile/issues/f0035/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
		".trackers/z-nile/issues/f0036/f0036.md":           issueDoc("f0036", "new-run-one-eight", "draft", "challenged", nil, nil),
		".trackers/z-nile/issues/f0036/idea-review-001.md": "# Idea review\n\nVerdict: approve\n",
	}
	liveRepo := makeFixtureRepo(t, liveFiles)
	mark := filepath.Join(liveRepo, ".cache", "f0727-ac3")
	stub := `#!/usr/bin/env bash
set -euo pipefail
mkdir -p "$F0727_MARK"
id="${@: -1}"
echo "$id" >> "$F0727_MARK/ran.log"
case "$id" in
  f0030) echo "needs user questions.md"; exit 3 ;;
  f0032) echo "awaiting approval"; exit 4 ;;
  f0034) echo "check.sh failed"; exit 1 ;;
  f0036) echo "ok"; exit 0 ;;
  *) echo "dependent $id should have been isolated" >&2; exit 1 ;;
esac
`
	writeExec(t, filepath.Join(liveRepo, "zn"), stub)
	res := runFanoutExec(t, liveRepo, []string{"F0727_MARK=" + mark}, "--concurrency", "4", "--max-waves", "2")
	if res.GlobalStop != "" {
		t.Fatalf("unexpected global stop: %+v", res)
	}
	stops := stopMap(res)
	if stops["f0030"].Reason != "questions.md" {
		t.Fatalf("expected f0030 stopped for questions.md, got %+v", stops)
	}
	if stops["f0032"].Reason != "pending approval" {
		t.Fatalf("expected f0032 stopped for pending approval, got %+v", stops)
	}
	if stops["f0034"].Reason != "failing check.sh" {
		t.Fatalf("expected f0034 stopped for failing check.sh, got %+v", stops)
	}
	for _, iso := range []string{"f0030", "f0031", "f0032", "f0033", "f0034", "f0035"} {
		if res.Isolated[iso] == "" {
			t.Fatalf("expected %s in result.Isolated, got %+v", iso, res.Isolated)
		}
	}
	if !slices.Contains(res.Completed, "f0036") {
		t.Fatalf("expected unrelated f0036 completed, got %+v", res)
	}
	ranRaw, err := os.ReadFile(filepath.Join(mark, "ran.log"))
	if err != nil {
		t.Fatalf("read ran.log: %v", err)
	}
	for _, dep := range []string{"f0031", "f0033", "f0035"} {
		if strings.Contains(string(ranRaw), dep) {
			t.Fatalf("dependent %s must not run after upstream stop; ran.log=%s", dep, string(ranRaw))
		}
	}
}

func requirePhrases(t *testing.T, where, text string, phrases []string) {
	t.Helper()
	for _, p := range phrases {
		if !strings.Contains(text, p) {
			t.Errorf("%s missing anchor phrase %q", where, p)
		}
	}
}

// TestF0727AC4_SingleOrchestrationDocs checks that z-work, its embedded copy, zz-rules, and AGENTS.md
// defer to the zn work pull-loop (c0253, ./zn work fanout) as the single orchestration contract.
func TestF0727AC4_SingleOrchestrationDocs(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}
	zwork := read("z-nile/skills/z-work/SKILL.md")
	embedded := read("z-nile/go/internal/cmd/work/z-work.md")
	if embedded != zwork {
		t.Fatalf("z-nile/go/internal/cmd/work/z-work.md must match z-nile/skills/z-work/SKILL.md byte for byte")
	}
	requirePhrases(t, "z-work/SKILL.md", zwork, []string{
		"./zn work fanout",
		"c0253",
		"single orchestration contract",
	})
	rules := read("z-nile/skills/zz-rules/SKILL.md")
	_, idx, ok := strings.Cut(rules, "\n## Eager parallel execution\n")
	if !ok {
		t.Fatalf("zz-rules/SKILL.md missing ## Eager parallel execution")
	}
	sec, _, _ := strings.Cut(idx, "\n## ")
	requirePhrases(t, "zz-rules ## Eager parallel execution", sec, []string{
		"c0253",
		"./zn work fanout",
		"single orchestration contract",
		"defer",
	})
	agents := read("AGENTS.md")
	_, aIdx, ok := strings.Cut(agents, "**Eager parallel execution:**")
	if !ok {
		t.Fatalf("AGENTS.md missing **Eager parallel execution:**")
	}
	para, _, _ := strings.Cut(aIdx, "\n\n")
	requirePhrases(t, "AGENTS.md **Eager parallel execution:**", para, []string{
		"c0253",
		"./zn work fanout",
		"single orchestration contract",
		"defer",
	})
}
