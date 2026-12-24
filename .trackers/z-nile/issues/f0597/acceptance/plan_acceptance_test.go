package f0597_acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		root := repoRoot()
		if root == "" {
			buildErr = fmt.Errorf("cannot locate ZN_ROOT")
			return
		}
		dir := os.Getenv("TMPDIR")
		if dir == "" {
			dir = filepath.Join(root, "z-nile", ".cache")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(dir, "f0597-zn")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %w\n%s", err, string(b))
			return
		}
		builtBin = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func repoRoot() string {
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func cleanFixturePATH(pathEnv string) string {
	var keep []string
	for _, dir := range filepath.SplitList(pathEnv) {
		norm := filepath.ToSlash(filepath.Clean(dir))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		keep = append(keep, dir)
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

func findRealGit(t *testing.T) string {
	t.Helper()
	cleaned := cleanFixturePATH(os.Getenv("PATH"))
	for _, dir := range filepath.SplitList(cleaned) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatalf("could not locate real git outside z-nile/bin in PATH=%q", os.Getenv("PATH"))
	return ""
}

// cleanBaseEnv preserves ac.sh/fence.sh GIT_* fence guards while stripping wrapper/session/agent vars.
func cleanBaseEnv(extra ...string) []string {
	drop := map[string]bool{
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_CLI": true,
		"ZN_ACTOR": true, "ZN_VIA": true, "ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true,
		"ZN_LIVE": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"PICKMAN_PUBLISH": true,
		"CLAUDECODE":      true, "AI_AGENT": true, "CURSOR_AGENT": true,
		"CLAUDE_CODE_SESSION_ID": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"PATH": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+8)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	out = append(out,
		"PATH="+cleanFixturePATH(os.Getenv("PATH")),
		"ZN_LIVE=off",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
	)
	return append(out, extra...)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(findRealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = cleanBaseEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return string(out)
}

func runZN(t *testing.T, dir string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	bin := znBinary(t)
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = cleanBaseEnv(extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func initFixtureRepo(t *testing.T, files map[string]string) (work, origin string) {
	t.Helper()
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	work = filepath.Join(base, "repo")
	runGit(t, base, "init", "--bare", "-b", "main", origin)
	runGit(t, base, "init", "-b", "main", work)
	runGit(t, work, "remote", "add", "origin", origin)
	writeFile(t, work, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, work, "z-nile/lib/fence.sh", mustReadRepoFile(t, "z-nile/lib/fence.sh"))
	writeFile(t, work, "z-nile/templates/board.html", mustReadRepoFile(t, "z-nile/templates/board.html"))
	writeFile(t, work, "z-nile/vendor/marked.umd.js", mustReadRepoFile(t, "z-nile/vendor/marked.umd.js"))
	writeFile(t, work, ".trackers/z-nile/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n\n"+
			"[[tributary]]\nname = \"beta\"\npurpose = \"Beta.\"\n\n"+
			"[[tributary]]\nname = \"alpha-work\"\npurpose = \"Hyphenated tributary.\"\n")
	writeFile(t, work, ".trackers/next", "issue 100 alpha-bravo\nraft 100 charlie-delta\n")
	for rel, body := range files {
		writeFile(t, work, rel, body)
	}
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-m", "fixture: init")
	runGit(t, work, "push", "-u", "origin", "main")
	return work, origin
}

func mustReadRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read repo file %s: %v", rel, err)
	}
	return string(raw)
}

func issueDoc(id, status, design, raft, trib, risk string, deps []string) string {
	depLine := "[]"
	if len(deps) > 0 {
		depLine = "[" + strings.Join(deps, ", ") + "]"
	}
	if risk == "" {
		risk = "normal"
	}
	wontDo := ""
	if strings.HasPrefix(status, "closed-") {
		wontDo = "wont_do: duplicate\n"
	}
	return fmt.Sprintf(`---
id: %s
type: feature
title: Issue %s
slug: issue-%s
raft: %s
depends_on: %s
tributary: %s
emergent: false
risk: %s
idea: challenged
design: %s
created: 2026-12-20
status: %s
%s---

# %s: Issue %s

## Problem
- Problem %s.

## Solution
- Solution %s.

## Design
Design %s.

## Acceptance criteria
- AC1: works
`, id, id, id, raft, depLine, trib, risk, design, status, wontDo, id, id, id, id, id)
}

func passingIdeaReview() string {
	return "# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n"
}

func raftDoc(id, status, design, trib string, issues []string) string {
	return fmt.Sprintf(`---
id: %s
type: feature
title: Raft %s
slug: raft-%s
single: false
issues: [%s]
tributary: %s
design: %s
created: 2026-12-20
status: %s
---

# %s: Raft %s

## Order & dependencies
%s
`, id, id, id, strings.Join(issues, ", "), trib, design, status, id, id, strings.Join(issues, ", "))
}

func extractBoardModel(t *testing.T, html string) map[string]any {
	t.Helper()
	re := regexp.MustCompile(`(?s)<script[^>]*id="board-data"[^>]*>(.*?)</script>`)
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("could not locate embedded board model JSON (#board-data) in board.html")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &out); err != nil {
		t.Fatalf("unmarshal board model JSON: %v", err)
	}
	return out
}

func stringSliceField(t *testing.T, m map[string]any, path ...string) []string {
	t.Helper()
	var cur any = m
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("board model path %v: expected object at %q, got %T", path, key, cur)
		}
		cur, ok = obj[key]
		if !ok {
			t.Fatalf("board model path %v: missing key %q", path, key)
		}
	}
	arr, ok := cur.([]any)
	if !ok {
		t.Fatalf("board model path %v: expected array, got %T", path, cur)
	}
	res := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("board model path %v: expected string element, got %T", path, item)
		}
		res = append(res, s)
	}
	return res
}

func TestAC1_PlanCLI(t *testing.T) {
	t.Parallel()
	work, _ := initFixtureRepo(t, map[string]string{
		".trackers/z-nile/issues/f0010/f0010.md": issueDoc("f0010", "prepared-a-b-c", "ready", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0020/f0020.md": issueDoc("f0020", "prepared-a-b-c", "ready", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0030/f0030.md": issueDoc("f0030", "prepared-a-b-c", "ready", "", "alpha", "normal", nil),
	})

	// Missing plan shows empty order.
	code, out, errOut := runZN(t, work, nil, "plan", "show", "alpha", "--json")
	if code != 0 {
		t.Fatalf("plan show missing: exit %d stdout=%q stderr=%q", code, out, errOut)
	}
	var shown struct {
		Order []string `json:"order"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("plan show --json parse: %v (out=%q)", err, out)
	}
	if len(shown.Order) != 0 {
		t.Fatalf("missing plan order = %v, want []", shown.Order)
	}

	// Set, add, move, remove round-trip published to origin/main (and visible immediately in clean main checkout).
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"plan", "set", "alpha", "f0020", "f0010"}, []string{"f0020", "f0010"}},
		{[]string{"plan", "add", "alpha", "f0030", "--before", "f0010"}, []string{"f0020", "f0030", "f0010"}},
		{[]string{"plan", "move", "alpha", "f0010", "--top"}, []string{"f0010", "f0020", "f0030"}},
		{[]string{"plan", "remove", "alpha", "f0020"}, []string{"f0010", "f0030"}},
	} {
		code, out, errOut = runZN(t, work, nil, tc.args...)
		if code != 0 {
			t.Fatalf("%v failed: exit %d stdout=%q stderr=%q", tc.args, code, out, errOut)
		}
		code, out, errOut = runZN(t, work, nil, "plan", "show", "alpha", "--json")
		if code != 0 {
			t.Fatalf("plan show after %v: exit %d stderr=%q", tc.args, code, errOut)
		}
		shown.Order = nil
		if err := json.Unmarshal([]byte(out), &shown); err != nil {
			t.Fatalf("plan show --json after %v: %v", tc.args, err)
		}
		if !slices.Equal(shown.Order, tc.want) {
			t.Fatalf("after %v: order = %v, want %v", tc.args, shown.Order, tc.want)
		}
	}

	// Refusals: unknown tributary, duplicate ID, missing anchor, unknown ID on add, invalid ID syntax.
	for _, bad := range [][]string{
		{"plan", "set", "unknown-trib", "f0010"},
		{"plan", "set", "alpha", "f0010", "f0010"},
		{"plan", "add", "alpha", "f0020", "--before", "f0999"},
		{"plan", "add", "alpha", "f0999"},
		{"plan", "set", "alpha", "not-an-id"},
	} {
		code, _, errOut = runZN(t, work, nil, bad...)
		if code == 0 || strings.TrimSpace(errOut) == "" {
			t.Fatalf("expected refusal for %v, got exit %d stderr=%q", bad, code, errOut)
		}
	}
}

func TestAC2_PlanCheckAndAudit(t *testing.T) {
	t.Parallel()
	work, _ := initFixtureRepo(t, map[string]string{
		".trackers/z-nile/issues/f0010/f0010.md":      issueDoc("f0010", "prepared-a-b-c", "ready", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/done/f0020/f0020.md": issueDoc("f0020", "done-a-b-c", "ready", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0030/f0030.md":      issueDoc("f0030", "closed-a-b-c", "ready", "", "alpha", "normal", nil),
		".trackers/z-nile/plans/alpha.toml":           "order = [\"f0020\", \"f0030\", \"f0010\"]\n",
		".trackers/z-nile/plans/beta.toml":            "order = []\n",
	})

	// Clean fixture: done/closed IDs skipped, empty plan accepted, missing plan (alpha-work) accepted.
	code, out, errOut := runZN(t, work, nil, "plan", "check")
	if code != 0 {
		t.Fatalf("plan check clean failed: exit %d stdout=%q stderr=%q", code, out, errOut)
	}
	code, out, errOut = runZN(t, work, nil, "audit")
	if code != 0 {
		t.Fatalf("audit clean (with done/closed/empty/missing plans) failed: exit %d stdout=%q stderr=%q", code, out, errOut)
	}

	// Missing tracker ID fails both plan check and audit.
	writeFile(t, work, ".trackers/z-nile/plans/alpha.toml", "order = [\"f0010\", \"f0999\"]\n")
	code, _, errOut = runZN(t, work, nil, "plan", "check", "alpha")
	if code == 0 || !strings.Contains(errOut, "f0999") {
		t.Fatalf("plan check missing id: exit %d stderr=%q (want mention of f0999)", code, errOut)
	}
	code, out, _ = runZN(t, work, nil, "audit")
	if code == 0 || !strings.Contains(out, "f0999") {
		t.Fatalf("audit missing id in plan: exit %d stdout=%q (want mention of f0999)", code, out)
	}

	// Unknown key fails closed.
	writeFile(t, work, ".trackers/z-nile/plans/alpha.toml", "order = [\"f0010\"]\nextra = true\n")
	code, _, errOut = runZN(t, work, nil, "plan", "check", "alpha")
	if code == 0 || !strings.Contains(errOut, "extra") {
		t.Fatalf("plan check unknown key: exit %d stderr=%q (want mention of extra)", code, errOut)
	}

	// Undefined tributary file fails closed.
	writeFile(t, work, ".trackers/z-nile/plans/alpha.toml", "order = [\"f0010\"]\n")
	writeFile(t, work, ".trackers/z-nile/plans/ghost.toml", "order = []\n")
	code, _, errOut = runZN(t, work, nil, "plan", "check")
	if code == 0 || !strings.Contains(errOut, "ghost") {
		t.Fatalf("plan check undefined tributary: exit %d stderr=%q (want mention of ghost)", code, errOut)
	}
}

func TestAC3_WorkAndBoardParity(t *testing.T) {
	t.Parallel()
	// f0010 is a raftless prepared issue that unblocks f0030, f0040, and f0050 (unblocks = 3).
	// R0020 is a prepared raft with unblocks = 0.
	// f0050 is listed FIRST in plan but blocked by f0010 (band 1) -> must be filtered out.
	// f0070 is listed SECOND in plan and claimed (status: preparing-a-b-c) -> must be filtered out.
	// f0060 is listed THIRD in plan and unblocked/unclaimed (band 0, unblocks = 0) -> must come FIRST.
	work, _ := initFixtureRepo(t, map[string]string{
		"z-nile/settings.toml":                             "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":           strings.Replace(issueDoc("f0010", "prepared-a-b-c", "ready", "", "alpha", "normal", nil), "emergent: false\n", "emergent: false\nsolo: true\n", 1),
		".trackers/z-nile/issues/f0010/check.sh":           "#!/usr/bin/env bash\nsource z-nile/lib/ac.sh\ncheck \"AC1: ok\" true\nfinish\n",
		".trackers/z-nile/issues/f0021/f0021.md":           issueDoc("f0021", "prepared-a-b-c", "ready", "R0020", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0021/check.sh":           "#!/usr/bin/env bash\nsource z-nile/lib/ac.sh\ncheck \"AC1: ok\" true\nfinish\n",
		".trackers/z-nile/rafts/R0020/R0020.md":            raftDoc("R0020", "prepared-a-b-c", "ready", "alpha", []string{"f0021"}),
		".trackers/z-nile/rafts/R0020/check.sh":            "#!/usr/bin/env bash\nsource z-nile/lib/ac.sh\ncheck \"RC1: ok\" true\nfinish\n",
		".trackers/z-nile/issues/f0030/f0030.md":           issueDoc("f0030", "new-a-b-c", "draft", "", "alpha", "normal", []string{"f0010"}),
		".trackers/z-nile/issues/f0030/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0040/f0040.md":           issueDoc("f0040", "new-a-b-c", "draft", "", "alpha", "normal", []string{"f0010"}),
		".trackers/z-nile/issues/f0040/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0050/f0050.md":           issueDoc("f0050", "new-a-b-c", "draft", "", "alpha", "normal", []string{"f0010"}),
		".trackers/z-nile/issues/f0050/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0060/f0060.md":           issueDoc("f0060", "new-a-b-c", "draft", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0060/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0070/f0070.md":           issueDoc("f0070", "preparing-a-b-c", "draft", "", "alpha", "normal", nil),
		".trackers/z-nile/issues/f0070/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/plans/alpha.toml":                "order = [\"f0050\", \"f0070\", \"f0060\"]\n",
	})

	// With plan: f0060 beats f0010 and R0020; blocked f0050 and claimed f0070 are filtered out.
	boardOut := filepath.Join(t.TempDir(), "board.html")
	code, _, errOut := runZN(t, work, nil, "board", "-O", "--out", boardOut)
	if code != 0 {
		t.Fatalf("board failed: exit %d stderr=%q", code, errOut)
	}
	rawBoard, err := os.ReadFile(boardOut)
	if err != nil {
		t.Fatalf("read board html: %v", err)
	}
	model := extractBoardModel(t, string(rawBoard))
	gotBoard := stringSliceField(t, model, "flow", "tributaryEligible", "z-nile", "alpha")
	wantBoard := []string{"f0060", "f0010", "R0020"}
	if !slices.Equal(gotBoard, wantBoard) {
		t.Fatalf("board flow.tributaryEligible[z-nile][alpha] = %v, want %v", gotBoard, wantBoard)
	}

	code, workOut, errOut := runZN(t, work, nil, "work", "next", "alpha")
	if code != 0 {
		t.Fatalf("work next alpha failed: exit %d stderr=%q", code, errOut)
	}
	if !strings.HasPrefix(workOut, "f0060:") {
		t.Fatalf("work next alpha = %q, want prefix \"f0060:\"", workOut)
	}

	// Empty plan: raftless f0010 (unblocks=3) must beat raft R0020 (unblocks=0) in both board and work next.
	writeFile(t, work, ".trackers/z-nile/plans/alpha.toml", "order = []\n")
	runGit(t, work, "add", ".trackers/z-nile/plans/alpha.toml")
	runGit(t, work, "commit", "-m", "fixture: empty plan")
	runGit(t, work, "push", "origin", "main")

	code, _, errOut = runZN(t, work, nil, "board", "-O", "--out", boardOut)
	if code != 0 {
		t.Fatalf("board (empty plan) failed: exit %d stderr=%q", code, errOut)
	}
	rawBoard, _ = os.ReadFile(boardOut)
	model = extractBoardModel(t, string(rawBoard))
	gotBoard = stringSliceField(t, model, "flow", "tributaryEligible", "z-nile", "alpha")
	wantEmpty := []string{"f0010", "R0020", "f0060"}
	if !slices.Equal(gotBoard, wantEmpty) {
		t.Fatalf("board empty plan order = %v, want %v", gotBoard, wantEmpty)
	}
	code, workOut, errOut = runZN(t, work, nil, "work", "next", "alpha")
	if code != 0 {
		t.Fatalf("work next alpha (empty plan) failed: exit %d stderr=%q", code, errOut)
	}
	if !strings.HasPrefix(workOut, "f0010:") {
		t.Fatalf("work next alpha (empty plan) = %q, want prefix \"f0010:\"", workOut)
	}
}

const testModelsTOML = `
[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-5" }
heavy = { model = "claude-opus-4-6" }
ultra = { model = "claude-opus-4-6" }

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestAC4_CLICapabilityFilter(t *testing.T) {
	t.Parallel()
	work, _ := initFixtureRepo(t, map[string]string{
		".models.toml":                                     testModelsTOML,
		".trackers/z-nile/issues/f0010/f0010.md":           issueDoc("f0010", "new-a-b-c", "draft", "", "alpha", "easy", nil),
		".trackers/z-nile/issues/f0010/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0020/f0020.md":           issueDoc("f0020", "new-a-b-c", "draft", "", "alpha", "risky", nil),
		".trackers/z-nile/issues/f0020/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/plans/alpha.toml":                "order = [\"f0010\", \"f0020\"]\n",
	})

	// Board applies no CLI filter -> f0010 then f0020.
	boardOut := filepath.Join(t.TempDir(), "board.html")
	code, _, errOut := runZN(t, work, nil, "board", "-O", "--out", boardOut)
	if code != 0 {
		t.Fatalf("board failed: exit %d stderr=%q", code, errOut)
	}
	rawBoard, _ := os.ReadFile(boardOut)
	model := extractBoardModel(t, string(rawBoard))
	gotBoard := stringSliceField(t, model, "flow", "tributaryEligible", "z-nile", "alpha")
	if !slices.Equal(gotBoard, []string{"f0010", "f0020"}) {
		t.Fatalf("board order = %v, want [f0010 f0020]", gotBoard)
	}

	// claude can do design/easy (xlight) -> picks f0010.
	code, out, errOut := runZN(t, work, []string{"ZN_CLI=claude"}, "work", "next", "alpha")
	if code != 0 || !strings.HasPrefix(out, "f0010:") {
		t.Fatalf("claude work next alpha: exit %d out=%q err=%q (want f0010:)", code, out, errOut)
	}

	// kimi lacks xlight -> skips f0010 and picks f0020.
	code, out, errOut = runZN(t, work, []string{"ZN_CLI=kimi"}, "work", "next", "alpha")
	if code != 0 || !strings.HasPrefix(out, "f0020:") {
		t.Fatalf("kimi work next alpha: exit %d out=%q err=%q (want f0020:)", code, out, errOut)
	}
}

func TestAC5_DispatchThemePick(t *testing.T) {
	t.Parallel()
	work, _ := initFixtureRepo(t, map[string]string{
		".models.toml":                                     testModelsTOML,
		".trackers/z-nile/issues/f0010/f0010.md":           issueDoc("f0010", "new-a-b-c", "draft", "", "alpha-work", "easy", nil),
		".trackers/z-nile/issues/f0010/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/issues/f0020/f0020.md":           issueDoc("f0020", "new-a-b-c", "draft", "", "alpha-work", "risky", nil),
		".trackers/z-nile/issues/f0020/idea-review-001.md": passingIdeaReview(),
		".trackers/z-nile/plans/alpha-work.toml":           "order = [\"f0010\", \"f0020\"]\n",
	})

	// Hyphenated tributary name resolves cleanly (not caught by stepShape).
	code, out, errOut := runZN(t, work, nil, "dispatch", "alpha-work", "--dry-run", "--cli", "claude")
	if code != 0 || !strings.Contains(out, "f0010") {
		t.Fatalf("dispatch alpha-work --dry-run --cli claude: exit %d out=%q err=%q (want f0010)", code, out, errOut)
	}
	code, out, errOut = runZN(t, work, nil, "dispatch", "alpha-work", "--dry-run", "--cli", "kimi")
	if code != 0 || !strings.Contains(out, "f0020") {
		t.Fatalf("dispatch alpha-work --dry-run --cli kimi: exit %d out=%q err=%q (want f0020)", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(work, ".cache", "dispatch", "alpha-work")); !os.IsNotExist(err) {
		t.Fatalf("dispatch --dry-run created state directory for alpha-work")
	}
}

func TestAC6_RegistrationAndPublishGuard(t *testing.T) {
	t.Parallel()
	root := repoRoot()
	goDir := filepath.Join(root, "z-nile", "go")
	cmdsPath := filepath.Join(goDir, "cmd", "zn", "commands.go")
	raw, err := os.ReadFile(cmdsPath)
	if err != nil {
		t.Fatalf("read commands.go: %v", err)
	}
	src := string(raw)
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("missing nativeGoCommands in commands.go")
	}
	var names []string
	for _, nm := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, nm[1])
	}
	if !slices.IsSorted(names) {
		t.Fatalf("nativeGoCommands is not sorted: %v", names)
	}
	if !slices.Contains(names, "plan") {
		t.Fatalf("nativeGoCommands does not contain \"plan\": %v", names)
	}

	// Verify plan --help exits 0 with usage naming all verbs.
	work, _ := initFixtureRepo(t, nil)
	code, out, errOut := runZN(t, work, nil, "plan", "--help")
	if code != 0 {
		t.Fatalf("plan --help exit %d stderr=%q", code, errOut)
	}
	for _, verb := range []string{"show", "set", "add", "remove", "move", "check"} {
		if !strings.Contains(out, verb) {
			t.Fatalf("plan --help output missing verb %q: %q", verb, out)
		}
	}

	// Verify gofmt -l is empty across new/changed plan packages.
	fmtDirs := []string{
		filepath.Join(goDir, "internal", "tributaryplan"),
		filepath.Join(goDir, "internal", "publish"),
		filepath.Join(goDir, "internal", "cmd", "plan"),
	}
	fcmd := exec.Command("gofmt", append([]string{"-l"}, fmtDirs...)...)
	if b, err := fcmd.CombinedOutput(); err != nil || strings.TrimSpace(string(b)) != "" {
		t.Fatalf("gofmt -l failed (err=%v): %s", err, string(b))
	}

	// Verify go vet and go test pass on affected packages plus TestNativeGoCommands.
	vetCmd := exec.Command("go", "vet", "./internal/tributaryplan", "./internal/publish", "./internal/cmd/plan")
	vetCmd.Dir = goDir
	vetCmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	if b, err := vetCmd.CombinedOutput(); err != nil {
		t.Fatalf("go vet failed: %v\n%s", err, string(b))
	}

	cmd := exec.Command("go", "test", "-count=1", "-run", "^TestNativeGoCommands$", "./cmd/zn")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("TestNativeGoCommands failed: %v\n%s", err, string(b))
	}
	for _, pkg := range []string{"./internal/tributaryplan", "./internal/publish", "./internal/cmd/plan"} {
		tcmd := exec.Command("go", "test", "-count=1", pkg)
		tcmd.Dir = goDir
		tcmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := tcmd.CombinedOutput(); err != nil {
			t.Fatalf("go test %s failed: %v\n%s", pkg, err, string(b))
		}
	}

	// Overlay probe: verify publish.ValidateChanges fails closed when ValidatePlan is nil and enforces mode/CRLF.
	probeSrc := `package publish

import (
	"errors"
	"testing"
)

func TestF0597PublishPlanFailClosedProbe(t *testing.T) {
	roots := []string{".trackers/z-nile"}
	planPath := ".trackers/z-nile/plans/alpha.toml"
	valid := "order = [\"f0010\"]\n"
	noRead := func(string) (string, bool, error) { return "", false, nil }
	empty := map[string]string{}

	if !Allowed(planPath, roots, CounterFile) {
		t.Fatalf("Allowed rejected valid plan path %s", planPath)
	}
	for _, bad := range []string{".trackers/z-nile/plans/sub/alpha.toml", ".trackers/z-nile/plans/done.toml", ".trackers/other/plans/alpha.toml"} {
		if Allowed(bad, roots, CounterFile) {
			t.Fatalf("Allowed accepted bad plan path %s", bad)
		}
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, GuardOptions{}); err == nil {
		t.Fatal("ValidateChanges accepted plan write with nil ValidatePlan")
	}
	accept := GuardOptions{ValidatePlan: func(_, _, _, _ string, _ bool, _ string) error { return nil }}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, accept); err != nil {
		t.Fatalf("ValidateChanges rejected valid plan write: %v", err)
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: "order = [\"f0010\"]\r\n", Mode: "100644"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("ValidateChanges accepted CRLF plan write")
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100755"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("ValidateChanges accepted executable mode 100755 on plan write")
	}
	reject := GuardOptions{ValidatePlan: func(_, _, _, _ string, _ bool, _ string) error { return errors.New("denied") }}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, reject); err == nil {
		t.Fatal("ValidateChanges accepted plan write when ValidatePlan returned error")
	}
}
`
	tmp := t.TempDir()
	probeFile := filepath.Join(tmp, "f0597_probe_test.go")
	if err := os.WriteFile(probeFile, []byte(probeSrc), 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	overlayFile := filepath.Join(tmp, "overlay.json")
	target := filepath.Join(goDir, "internal", "publish", "f0597_probe_test.go")
	overlayJSON, err := json.Marshal(map[string]any{"Replace": map[string]string{target: probeFile}})
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	if err := os.WriteFile(overlayFile, overlayJSON, 0o644); err != nil {
		t.Fatalf("write overlay: %v", err)
	}
	pcmd := exec.Command("go", "test", "-v", "-count=1", "-overlay", overlayFile, "-run", "^TestF0597PublishPlanFailClosedProbe$", "./internal/publish")
	pcmd.Dir = goDir
	pcmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	if b, err := pcmd.CombinedOutput(); err != nil || !strings.Contains(string(b), "--- PASS: TestF0597PublishPlanFailClosedProbe") {
		t.Fatalf("publish fail-closed overlay probe failed (err=%v):\n%s", err, string(b))
	}
}
