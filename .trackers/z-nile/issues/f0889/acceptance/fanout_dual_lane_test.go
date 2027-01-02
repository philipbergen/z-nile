package f0889_test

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
	AIConcurrency    int               `json:"ai_concurrency"`
	LocalConcurrency int               `json:"local_concurrency"`
	MaxConcurrency   int               `json:"max_concurrency"`
	Tasks            []fanoutTask      `json:"tasks"`
	Skips            []fanoutSkip      `json:"skips"`
	Isolated         map[string]string `json:"isolated"`
}

type fanoutTask struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Activity string   `json:"activity"`
	Lane     string   `json:"lane"`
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
	if top := os.Getenv("F0889_TOP"); top != "" {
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
	if bin := os.Getenv("F0889_ZN"); bin != "" {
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
		"GIT_AUTHOR_NAME=f0889-test",
		"GIT_AUTHOR_EMAIL=f0889-test@example.invalid",
		"GIT_COMMITTER_NAME=f0889-test",
		"GIT_COMMITTER_EMAIL=f0889-test@example.invalid",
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

func runFanoutRaw(t *testing.T, repo string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	full := append([]string{"work", "fanout"}, args...)
	cmd := exec.Command(znBin(t), full...)
	cmd.Dir = repo
	cmd.Env = cleanFixtureEnv(extraEnv)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %s: %v", strings.Join(full, " "), err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func runFanoutDryJSON(t *testing.T, repo string, extraEnv []string, args ...string) (fanoutPlan, map[string]any) {
	t.Helper()
	full := append([]string{"--dry-run", "--json"}, args...)
	code, stdout, stderr := runFanoutRaw(t, repo, extraEnv, full...)
	if code != 0 {
		t.Fatalf("zn work fanout %s failed (%d)\nstdout: %s\nstderr: %s", strings.Join(full, " "), code, stdout, stderr)
	}
	var plan fanoutPlan
	if err := json.Unmarshal([]byte(stdout), &plan); err != nil {
		t.Fatalf("decode fanout plan: %v\nstdout: %s", err, stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("decode raw fanout plan: %v\nstdout: %s", err, stdout)
	}
	return plan, raw
}

func runFanoutExecJSON(t *testing.T, repo string, extraEnv []string, args ...string) fanoutResult {
	t.Helper()
	full := append([]string{"--json"}, args...)
	code, stdout, stderr := runFanoutRaw(t, repo, extraEnv, full...)
	if code != 0 {
		t.Fatalf("zn work fanout %s failed (%d)\nstdout: %s\nstderr: %s", strings.Join(full, " "), code, stdout, stderr)
	}
	var res fanoutResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode fanout result: %v\nstdout: %s", err, stdout)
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
	b.WriteString("created: 2027-01-01\n")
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
	b.WriteString("created: 2027-01-01\n")
	b.WriteString("status: " + status + "\n")
	b.WriteString("---\n\n# " + id + "\n\n## Order\n")
	for _, m := range issues {
		b.WriteString("- " + m + "\n")
	}
	return b.String()
}

func addPreparedRaft(files map[string]string, rid, iid, touched string) {
	files[".trackers/z-nile/issues/"+iid+"/"+iid+".md"] = raftIssueDoc(iid, rid, "prepared-one-two-three", "ready", nil, []string{touched})
	files[".trackers/z-nile/issues/"+iid+"/check.sh"] = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	files[".trackers/z-nile/issues/"+iid+"/idea-review-001.md"] = "# Idea review\n\nVerdict: approve\n"
	files[".trackers/z-nile/rafts/"+rid+"/"+rid+".md"] = raftDoc(rid, "prepared-one-two-three", "ready", []string{iid})
	files[".trackers/z-nile/rafts/"+rid+"/check.sh"] = "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n"
}

func addIdeaIssue(files map[string]string, iid string) {
	files[".trackers/z-nile/issues/"+iid+"/"+iid+".md"] = issueDoc(iid, "new-one-two-three", "draft", "unchallenged", nil, nil)
}

func addDesignIssue(files map[string]string, iid string) {
	files[".trackers/z-nile/issues/"+iid+"/"+iid+".md"] = issueDoc(iid, "new-one-two-three", "draft", "challenged", nil, nil)
	files[".trackers/z-nile/issues/"+iid+"/idea-review-001.md"] = "# Idea review\n\nVerdict: approve\n"
}

// TestF0889AC1_LaneAssignmentAndDefaultCaps checks that zn work fanout assigns ai and local lanes,
// enforces default caps ai=6 and local=2 concurrently without cross-lane starvation, and reports lanes and caps
// in both --dry-run --json and human --dry-run output.
func TestF0889AC1_LaneAssignmentAndDefaultCaps(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	// 3 disjoint prepared rafts (activity "code" -> local lane): 2 selected, 1 skipped.
	addPreparedRaft(files, "R0010", "f0010", "src/alpha")
	addPreparedRaft(files, "R0011", "f0011", "src/beta")
	addPreparedRaft(files, "R0012", "f0012", "src/gamma")
	// 7 independent AI-lane issues (2 unchallenged ideas + 5 challenged designs): 6 selected, 1 skipped.
	addIdeaIssue(files, "f0020")
	addIdeaIssue(files, "f0021")
	addDesignIssue(files, "f0022")
	addDesignIssue(files, "f0023")
	addDesignIssue(files, "f0024")
	addDesignIssue(files, "f0025")
	addDesignIssue(files, "f0026")
	repo := makeFixtureRepo(t, files)

	plan, raw := runFanoutDryJSON(t, repo, nil)
	if plan.AIConcurrency != 6 || plan.LocalConcurrency != 2 {
		t.Fatalf("expected default caps ai=6 local=2, got ai=%d local=%d", plan.AIConcurrency, plan.LocalConcurrency)
	}
	if _, hasMax := raw["max_concurrency"]; hasMax {
		t.Fatalf("expected max_concurrency omitted when --concurrency is unset, got raw=%v", raw["max_concurrency"])
	}
	var aiCount, localCount int
	for _, task := range plan.Tasks {
		switch task.Lane {
		case "ai":
			aiCount++
			if task.Kind != "idea" && task.Kind != "design" && task.Activity != "final-review" && task.Activity != "raft" {
				t.Fatalf("unexpected task in ai lane: %+v", task)
			}
		case "local":
			localCount++
			if task.Kind != "raft" {
				t.Fatalf("unexpected task in local lane: %+v", task)
			}
		default:
			t.Fatalf("task %s missing valid lane (want ai or local), got %+v", task.ID, task)
		}
	}
	if aiCount != 6 || localCount != 2 {
		t.Fatalf("expected 6 ai tasks and 2 local tasks scheduled simultaneously, got ai=%d local=%d tasks=%+v skips=%+v",
			aiCount, localCount, plan.Tasks, plan.Skips)
	}
	skips := skipMap(plan)
	if !strings.Contains(skips["R0012"], "local") {
		t.Fatalf("expected 3rd local raft R0012 skipped for local lane limit, got skips=%+v", skips)
	}
	if !strings.Contains(skips["f0026"], "ai") {
		t.Fatalf("expected 7th ai issue f0026 skipped for ai lane limit, got skips=%+v", skips)
	}

	// Human-readable --dry-run output reports both lane caps and each task's lane.
	code, stdout, stderr := runFanoutRaw(t, repo, nil, "--dry-run")
	if code != 0 {
		t.Fatalf("human --dry-run failed (%d): %s", code, stderr)
	}
	for _, want := range []string{"ai_concurrency=6", "local_concurrency=2", "[raft/local]", "[idea/ai]", "[design/ai]"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("human --dry-run output missing %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "max_concurrency=") {
		t.Fatalf("human --dry-run output must not print max_concurrency when --concurrency is unset:\n%s", stdout)
	}
}

// TestF0889AC2_FlagsOverridesAndMutualExclusion checks --ai-concurrency, --local-concurrency, standalone
// --concurrency as a cross-lane ceiling with default lane caps preserved, mutual exclusion, and invalid values.
func TestF0889AC2_FlagsOverridesAndMutualExclusion(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	addPreparedRaft(files, "R0010", "f0010", "src/alpha")
	addPreparedRaft(files, "R0011", "f0011", "src/beta")
	addPreparedRaft(files, "R0012", "f0012", "src/gamma")
	addDesignIssue(files, "f0020")
	addDesignIssue(files, "f0021")
	addDesignIssue(files, "f0022")
	addDesignIssue(files, "f0023")
	repo := makeFixtureRepo(t, files)

	// Independent lane overrides: ai=2, local=3 -> selects 3 local rafts + 2 ai issues = 5 total.
	plan, _ := runFanoutDryJSON(t, repo, nil, "--ai-concurrency", "2", "--local-concurrency", "3")
	if plan.AIConcurrency != 2 || plan.LocalConcurrency != 3 || plan.MaxConcurrency != 0 {
		t.Fatalf("expected ai=2 local=3 max=0, got %+v", plan)
	}
	var aiCount, localCount int
	for _, task := range plan.Tasks {
		if task.Lane == "ai" {
			aiCount++
		} else if task.Lane == "local" {
			localCount++
		}
	}
	if aiCount != 2 || localCount != 3 {
		t.Fatalf("expected 2 ai + 3 local tasks under --ai-concurrency 2 --local-concurrency 3, got ai=%d local=%d", aiCount, localCount)
	}

	// Standalone --concurrency 4 acts as total cross-lane ceiling while keeping default local=2 and ai=6.
	capped, raw := runFanoutDryJSON(t, repo, nil, "--concurrency", "4")
	if capped.AIConcurrency != 6 || capped.LocalConcurrency != 2 || capped.MaxConcurrency != 4 {
		t.Fatalf("expected ai=6 local=2 max=4 under --concurrency 4, got %+v", capped)
	}
	if _, ok := raw["max_concurrency"]; !ok {
		t.Fatalf("expected max_concurrency present in JSON under --concurrency 4")
	}
	aiCount, localCount = 0, 0
	for _, task := range capped.Tasks {
		if task.Lane == "ai" {
			aiCount++
		} else if task.Lane == "local" {
			localCount++
		}
	}
	if len(capped.Tasks) != 4 || localCount != 2 || aiCount != 2 {
		t.Fatalf("expected 2 local (lane cap) + 2 ai (total ceiling 4) = 4 tasks, got total=%d local=%d ai=%d", len(capped.Tasks), localCount, aiCount)
	}

	// Human --dry-run with --concurrency 4 reports max_concurrency=4 alongside lane caps.
	code, stdout, stderr := runFanoutRaw(t, repo, nil, "--dry-run", "--concurrency", "4")
	if code != 0 {
		t.Fatalf("human --dry-run --concurrency 4 failed (%d): %s", code, stderr)
	}
	for _, want := range []string{"ai_concurrency=6", "local_concurrency=2", "max_concurrency=4"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("human --dry-run --concurrency 4 missing %q:\n%s", want, stdout)
		}
	}

	// Mutual exclusion and invalid flag values must exit non-zero.
	badCases := [][]string{
		{"--dry-run", "--concurrency", "4", "--ai-concurrency", "2"},
		{"--dry-run", "--concurrency", "4", "--local-concurrency", "2"},
		{"--dry-run", "--concurrency", "4", "--ai-concurrency", "2", "--local-concurrency", "2"},
		{"--dry-run", "--ai-concurrency", "0"},
		{"--dry-run", "--ai-concurrency", "-1"},
		{"--dry-run", "--ai-concurrency", "abc"},
		{"--dry-run", "--local-concurrency", "0"},
		{"--dry-run", "--local-concurrency", "-2"},
		{"--dry-run", "--local-concurrency", "xyz"},
	}
	for _, args := range badCases {
		c, out, errOut := runFanoutRaw(t, repo, nil, args...)
		if c == 0 {
			t.Errorf("expected zn work fanout %v to exit non-zero, got 0 (stdout=%q stderr=%q)", args, out, errOut)
		}
	}
}

// TestF0889AC3_LiveDualLaneExecutionBounds verifies live concurrent execution under dual-lane caps:
// 3 ai tasks and 2 local tasks run concurrently while a 3rd local task is not started in the wave,
// and standalone --concurrency 3 caps total execution at 3 while still keeping local capped at 2.
func TestF0889AC3_LiveDualLaneExecutionBounds(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	addPreparedRaft(files, "R0010", "f0010", "src/alpha")
	addPreparedRaft(files, "R0011", "f0011", "src/beta")
	addPreparedRaft(files, "R0012", "f0012", "src/gamma")
	addDesignIssue(files, "f0020")
	addDesignIssue(files, "f0021")
	addDesignIssue(files, "f0022")
	repo := makeFixtureRepo(t, files)

	// Rendezvous stub requiring all 5 admitted tasks (R0010, R0011, f0020, f0021, f0022) to overlap concurrently.
	mark1 := filepath.Join(repo, ".cache", "f0889-ac3-dual")
	stub1 := `#!/usr/bin/env bash
set -euo pipefail
mkdir -p "$F0889_MARK"
id="${@: -1}"
echo "$id" >> "$F0889_MARK/ran.log"
touch "$F0889_MARK/entered-$id"
deadline=$(( $(date +%s) + 5 ))
while true; do
  count=$(ls "$F0889_MARK"/entered-* 2>/dev/null | wc -l | tr -d ' ')
  if (( count >= F0889_WANT )); then
    break
  fi
  if (( $(date +%s) >= deadline )); then
    echo "timed out waiting for $F0889_WANT concurrent peers (saw $count)" >&2
    exit 1
  fi
  sleep 0.05
done
exit 0
`
	writeExec(t, filepath.Join(repo, "zn"), stub1)
	res1 := runFanoutExecJSON(t, repo, []string{"F0889_MARK=" + mark1, "F0889_WANT=5"}, "--max-waves", "1")
	if res1.GlobalStop != "" || len(res1.Stopped) != 0 {
		t.Fatalf("unexpected stop in dual-lane live run: %+v", res1)
	}
	for _, id := range []string{"R0010", "R0011", "f0020", "f0021", "f0022"} {
		if !slices.Contains(res1.Completed, id) {
			t.Fatalf("expected %s completed concurrently, got %+v", id, res1)
		}
	}
	if slices.Contains(res1.Completed, "R0012") {
		t.Fatalf("expected 3rd local raft R0012 capped at local=2, got %+v", res1)
	}

	// Standalone --concurrency 3 caps total concurrent execution at 3 (2 local + 1 ai).
	mark2 := filepath.Join(repo, ".cache", "f0889-ac3-total")
	res2 := runFanoutExecJSON(t, repo, []string{"F0889_MARK=" + mark2, "F0889_WANT=3"}, "--concurrency", "3", "--max-waves", "1")
	if res2.GlobalStop != "" || len(res2.Stopped) != 0 {
		t.Fatalf("unexpected stop in --concurrency 3 live run: %+v", res2)
	}
	if len(res2.Completed) != 3 {
		t.Fatalf("expected exactly 3 tasks completed under --concurrency 3, got %+v", res2.Completed)
	}
	if slices.Contains(res2.Completed, "R0012") {
		t.Fatalf("expected 3rd local raft R0012 still capped at local=2 under --concurrency 3, got %+v", res2.Completed)
	}
}

// TestF0889AC4_GuardsPreservedAcrossBothLanes checks that path-overlap exclusion, unknown-path serialization,
// unapproved-upstream exclusion, and model-capability guards remain enforced across both ai and local lanes.
func TestF0889AC4_GuardsPreservedAcrossBothLanes(t *testing.T) {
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
		"",
	}, "\n")
	files := map[string]string{
		".models.toml": modelsTOML,
	}
	// R0010 (src/alpha) selected; R0011 (src/alpha/sub) excluded for path overlap; R0012 (no touched paths) excluded as unknown;
	// R0013 depends on unlanded f0010 -> excluded for unapproved upstream.
	addPreparedRaft(files, "R0010", "f0010", "src/alpha")
	addPreparedRaft(files, "R0011", "f0011", "src/alpha/sub")
	files[".trackers/z-nile/issues/f0012/f0012.md"] = raftIssueDoc("f0012", "R0012", "prepared-one-two-three", "ready", nil, nil)
	files[".trackers/z-nile/issues/f0012/check.sh"] = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	files[".trackers/z-nile/issues/f0012/idea-review-001.md"] = "# Idea review\n\nVerdict: approve\n"
	files[".trackers/z-nile/rafts/R0012/R0012.md"] = raftDoc("R0012", "prepared-one-two-three", "ready", []string{"f0012"})
	files[".trackers/z-nile/rafts/R0012/check.sh"] = "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n"
	files[".trackers/z-nile/issues/f0013/f0013.md"] = raftIssueDoc("f0013", "R0013", "prepared-one-two-three", "ready", []string{"f0010"}, []string{"src/gamma"})
	files[".trackers/z-nile/issues/f0013/check.sh"] = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n"
	files[".trackers/z-nile/issues/f0013/idea-review-001.md"] = "# Idea review\n\nVerdict: approve\n"
	files[".trackers/z-nile/rafts/R0013/R0013.md"] = raftDoc("R0013", "prepared-one-two-three", "ready", []string{"f0013"})
	files[".trackers/z-nile/rafts/R0013/check.sh"] = "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n"
	// AI-lane tasks: f0020 (idea -> xlight/light), f0021 (design -> heavy).
	addIdeaIssue(files, "f0020")
	addDesignIssue(files, "f0021")
	repo := makeFixtureRepo(t, files)

	// Default CLI (no capability restriction): R0010 (local), f0020 (ai), f0021 (ai) selected; R0011, R0012, R0013 skipped.
	plan, _ := runFanoutDryJSON(t, repo, nil)
	tasks := taskMap(plan)
	skips := skipMap(plan)
	if tasks["R0010"].Lane != "local" || tasks["f0020"].Lane != "ai" || tasks["f0021"].Lane != "ai" {
		t.Fatalf("unexpected task lanes: %+v", plan.Tasks)
	}
	for _, excluded := range []string{"R0011", "R0012", "R0013"} {
		if _, ok := tasks[excluded]; ok {
			t.Fatalf("expected %s excluded, got tasks=%+v", excluded, plan.Tasks)
		}
		if skips[excluded] == "" {
			t.Fatalf("expected skip reason for %s, got skips=%+v", excluded, plan.Skips)
		}
	}

	// Model-capability guard: kimi has only heavy (design), lacking xlight/light (idea and normal code).
	// Both ai-lane f0020 (idea) and local-lane R0010 (code) must be skipped while ai-lane f0021 (design) is kept.
	routed, _ := runFanoutDryJSON(t, repo, []string{"ZN_CLI=kimi"})
	routedTasks := taskMap(routed)
	if _, ok := routedTasks["f0020"]; ok {
		t.Fatalf("expected kimi to skip ai-lane idea f0020, got %+v", routed.Tasks)
	}
	if _, ok := routedTasks["R0010"]; ok {
		t.Fatalf("expected kimi to skip local-lane code R0010, got %+v", routed.Tasks)
	}
	if routedTasks["f0021"].Lane != "ai" || routedTasks["f0021"].Kind != "design" {
		t.Fatalf("expected kimi to keep ai-lane design f0021, got %+v", routed.Tasks)
	}
}
