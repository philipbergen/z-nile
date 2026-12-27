package c0161_acceptance_test

// Black-box acceptance tests for c0161 (Closure skips design review, Go redesign scoped to c0435/c0458/c0666).
// Runs only the compiled Go `zn` binary against throwaway temp repositories with bare local origins
// committing as @example.invalid. One TestACn function per checked criterion (AC1..AC6).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtDir  string
	builtZn   string
	buildErr  error
	hex12Re   = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

const (
	zRoot = ".trackers/z-nile"
	cmdTO = 60 * time.Second
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		if _, err := os.Stat(filepath.Join(root, "z-nile", "projects.toml")); err == nil {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
	}
}

func znBin(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		builtDir, buildErr = os.MkdirTemp("", "c0161-zn-*")
		if buildErr != nil {
			return
		}
		builtZn = filepath.Join(builtDir, "zn")
		cmd := exec.Command("go", "build", "-o", builtZn, "./cmd/zn")
		cmd.Dir = filepath.Join(repoRoot(t), "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w: %s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtZn
}

func cleanPath(p string) string {
	parts := filepath.SplitList(p)
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		norm := filepath.ToSlash(filepath.Clean(d))
		if norm == "z-nile/bin" || strings.HasSuffix(norm, "/z-nile/bin") {
			continue
		}
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, d := range filepath.SplitList(cleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(d, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found on cleaned PATH")
	return ""
}

func fixtureEnv(home string, extra ...string) []string {
	drop := map[string]bool{
		"ZN_TOP": true, "ZN_CWD": true, "ZN_LAUNCHER_TOP": true,
		"ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true,
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true, "ZN_DISPATCH_CLI": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_AGENT_GH_TOKEN": true,
		"ZN_APPROVE_SESSION": true, "ZN_APPROVE_RUN": true,
		"ZN_HEADLESS": true, "ZN_CLI": true, "PICKMAN_PUBLISH": true,
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true,
		"ANTIGRAVITY_CONVERSATION_ID": true, "ANTIGRAVITY_SOURCE_METADATA": true,
		"GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_NOSYSTEM": true, "GIT_CONFIG_COUNT": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+6)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || drop[k] {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+cleanPath(kv[len("PATH="):]))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"ZN_LIVE=off",
		"PICKMAN_PUBLISH=1",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	return append(out, extra...)
}

type fixture struct {
	origin string
	main   string
	home   string
	git    string
	zn     string
}

func newFixture(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("evalsymlinks: %v", err)
	}
	f := &fixture{
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		home:   filepath.Join(base, "home"),
		git:    realGit(t),
		zn:     znBin(t),
	}
	if err := os.MkdirAll(f.home, 0o755); err != nil {
		t.Fatal(err)
	}
	f.mustGit(t, base, "init", "-q", "--bare", "-b", "main", f.origin)
	f.mustGit(t, base, "clone", "-q", f.origin, f.main)
	f.mustGit(t, f.main, "checkout", "-q", "-B", "main")
	f.mustGit(t, f.main, "config", "user.name", "Fixture")
	f.mustGit(t, f.main, "config", "user.email", "fixture@example.invalid")

	writeFile(t, f.main, ".gitignore", ".cache/\n.worktree/\n")
	writeFile(t, f.main, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, f.main, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n")
	writeFile(t, f.main, "z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { exit 0; }\n")
	for _, rel := range []string{
		"z-nile/lib/fence.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
	} {
		raw, rerr := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		writeFile(t, f.main, rel, string(raw))
	}
	writeFile(t, f.main, ".trackers/next", "issue 100 alpha-bravo-gamma\nraft 100 charlie-delta-echo\n")
	for rel, content := range files {
		writeFile(t, f.main, rel, content)
	}
	f.mustGit(t, f.main, "add", "-A")
	f.mustGit(t, f.main, "commit", "-q", "-m", "fixture seed")
	f.mustGit(t, f.main, "push", "-q", "-u", "origin", "main")
	f.mustGit(t, f.main, "fetch", "-q", "origin")
	return f
}

func (f *fixture) mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cmdTO)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.git, args...)
	cmd.Dir = dir
	cmd.Env = fixtureEnv(f.home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

func (f *fixture) runZn(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cmdTO)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.zn, args...)
	cmd.Dir = dir
	cmd.Env = fixtureEnv(f.home, "ZN_REAL_GIT="+f.git)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("zn %s: %v", strings.Join(args, " "), err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func (f *fixture) mustZn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out, errOut := f.runZn(t, dir, args...)
	if code != 0 {
		t.Fatalf("zn %s (in %s) failed: exit=%d\nstdout: %s\nstderr: %s", strings.Join(args, " "), dir, code, out, errOut)
	}
	return out
}

func (f *fixture) addWT(t *testing.T, name string) string {
	t.Helper()
	wt := filepath.Join(f.main, ".worktree", name)
	f.mustGit(t, f.main, "worktree", "add", "-q", "-b", name, wt, "origin/main")
	f.mustGit(t, wt, "config", "user.name", "Fixture")
	f.mustGit(t, wt, "config", "user.email", "fixture@example.invalid")
	return wt
}

func (f *fixture) pushMain(t *testing.T, wt, msg string) {
	t.Helper()
	f.mustGit(t, wt, "add", "-A")
	f.mustGit(t, wt, "commit", "-q", "-m", msg)
	f.mustGit(t, wt, "push", "-q", "origin", "HEAD:main")
	f.mustGit(t, f.main, "fetch", "-q", "origin")
	f.mustGit(t, f.main, "merge", "-q", "--ff-only", "origin/main")
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasSuffix(rel, ".sh") {
		mode = 0o755
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func issueDoc(id, typ, slug, risk, design, status, raft, designBody string) string {
	extra := ""
	if typ == "defect" {
		extra = "\nSiblings: checked all callers; none found.\n"
	}
	return fmt.Sprintf(`---
id: %s
type: %s
title: Title %s
slug: %s
raft: %s
depends_on: []
risk: %s
emergent: false
design: %s
created: 2026-12-01
status: %s
---

# %s: Title %s

## Problem
Problem for %s.

## Solution
Solution for %s.

## Steelman
Simpler: single file. This design matches the scope.

## Design
%s%s

### Touched modules
- `+"`z-nile/go/internal/trackerfmt/designrecord.go`"+`

## Unknowns & experiments
- E1 (read): none.

## Regression guard
Overrides: none

## Test plan
- test :: AC1 -> AC1
Mutants: mutants.md

## Acceptance criteria
### Checked
- AC1: works.

## Implementation steps
1. Do it.
`, id, typ, id, slug, raft, risk, design, status, id, id, id, id, designBody, extra)
}

func trivialCheck(id string) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
check "AC1: %s ok" true
finish
`, id)
}

func approvingReview(hash string) string {
	if hash == "" {
		return "# Review 001\n\nVerdict: approve\n"
	}
	return fmt.Sprintf("# Review 001\n\nVerdict: approve\nDesign record: %s\n", hash)
}

func seedIssueFiles(id, typ, slug, risk, design, status, raft, designBody string) map[string]string {
	dir := zRoot + "/issues/" + id
	return map[string]string{
		dir + "/" + id + ".md": issueDoc(id, typ, slug, risk, design, status, raft, designBody),
		dir + "/check.sh":      trivialCheck(id),
	}
}

func mergeFiles(dst, src map[string]string) {
	for k, v := range src {
		dst[k] = v
	}
}

func replaceFront(doc, key, val string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:.*$`)
	return re.ReplaceAllString(doc, key+": "+val)
}

func TestAC1_DesignRecordHashAndRefusals(t *testing.T) {
	seed := map[string]string{}
	mergeFiles(seed, seedIssueFiles("c0010", "chore", "rec-demo", "normal", "draft", "new-a-b-c", "", "Initial design."))
	seed[zRoot+"/rafts/R0010/R0010.md"] = "---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nissues: [c0010]\ndesign: draft\nstatus: new-a-b-c\n---\n\n# R0010\n"
	f := newFixture(t, seed)

	// Main checkout with origin and no stage must refuse.
	code, _, errOut := f.runZn(t, f.main, "design-record", "c0010")
	if code == 0 || !strings.Contains(strings.ToLower(errOut), "worktree") {
		t.Fatalf("expected main-checkout refusal naming worktree, got exit=%d stderr=%q", code, errOut)
	}

	wt := f.addWT(t, "prep-rec-demo")
	// Non-issue ID must refuse.
	if rcode, _, rerr := f.runZn(t, wt, "design-record", "R0010"); rcode == 0 || rerr == "" {
		t.Fatalf("expected refusal for raft id R0010, got exit=%d stderr=%q", rcode, rerr)
	}

	baseHash := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0010"))
	if !hex12Re.MatchString(baseHash) {
		t.Fatalf("design-record = %q, want 12 lowercase hex digits", baseHash)
	}

	dir := zRoot + "/issues/c0010"
	// Process frontmatter fields and auxiliary files must not change the record.
	doc := readFile(t, wt, dir+"/c0010.md")
	doc = replaceFront(doc, "status", "preparing-x-y-z")
	doc = replaceFront(doc, "raft", "R0010")
	doc = replaceFront(doc, "design", "ready")
	writeFile(t, wt, dir+"/c0010.md", doc)
	for rel, content := range map[string]string{
		"design-review-001.md": "# Review 001\nVerdict: approve\n",
		"design-refute-001.md": "- F1: fixed; consequences: none\n",
		"harvest.md":           "- note x (erred z-design): one-off: y\n",
		"spend.md":             "# spend\n",
		"guesses.md":           "# guesses\n",
		"approval.md":          "# approval\n",
		"explainer.html":       "<!doctype html>\n",
	} {
		writeFile(t, wt, dir+"/"+rel, content)
	}
	afterIgnored := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0010"))
	if afterIgnored != baseHash {
		t.Fatalf("ignored files/frontmatter changed record: got %q, want %q", afterIgnored, baseHash)
	}

	// Uncommitted edits to document body, check.sh, acceptance/, and experiments/ must each change the record.
	prev := baseHash
	mutations := []struct {
		name string
		rel  string
		body string
	}{
		{"body", dir + "/c0010.md", strings.Replace(doc, "Initial design.", "Changed design.", 1)},
		{"check.sh", dir + "/check.sh", trivialCheck("c0010") + "# changed\n"},
		{"acceptance", dir + "/acceptance/sample_test.go", "package sample_test\n"},
		{"experiments", dir + "/experiments/probe.txt", "probe\n"},
	}
	for _, m := range mutations {
		writeFile(t, wt, m.rel, m.body)
		got := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0010"))
		if !hex12Re.MatchString(got) || got == prev {
			t.Fatalf("%s change did not alter record: prev=%q got=%q", m.name, prev, got)
		}
		prev = got
	}
}

func TestAC2_StatusPreparedPolicyAndQuoteRules(t *testing.T) {
	seed := map[string]string{}
	mergeFiles(seed, seedIssueFiles("d0010", "defect", "closure-easy", "easy", "ready", "new-a-b-c", "", "No code change. Did not reproduce."))
	mergeFiles(seed, seedIssueFiles("f0011", "feature", "risky-feat", "risky", "ready", "new-a-b-c", "", "Risky change."))
	mergeFiles(seed, seedIssueFiles("c0012", "chore", "easy-plain", "easy", "ready", "new-a-b-c", "", "Small chore."))
	mergeFiles(seed, seedIssueFiles("c0013", "chore", "normal-plain", "normal", "ready", "new-a-b-c", "", "Normal chore."))
	mergeFiles(seed, seedIssueFiles("c0014", "chore", "normal-reviewed", "normal", "ready", "new-a-b-c", "", "Normal reviewed chore."))
	f := newFixture(t, seed)
	wt := f.addWT(t, "prep-ac2")

	for _, id := range []string{"d0010", "f0011", "c0012", "c0013", "c0014"} {
		f.mustZn(t, wt, "status", id, "preparing")
	}

	// Unreviewed easy and normal non-closures must pass under c0435/c0458/c0666.
	f.mustZn(t, wt, "status", "c0012", "prepared")
	f.mustZn(t, wt, "status", "c0013", "prepared")

	// Defect closure (even risk: easy) and risk: risky without design-review-001.md must be refused without editing status.
	for _, id := range []string{"d0010", "f0011"} {
		code, _, errOut := f.runZn(t, wt, "status", id, "prepared")
		if code == 0 || !strings.Contains(errOut, id) || !strings.Contains(errOut, "design-review-001.md") {
			t.Fatalf("expected refusal for unreviewed %s, got exit=%d stderr=%q", id, code, errOut)
		}
		if strings.Contains(readFile(t, wt, zRoot+"/issues/"+id+"/"+id+".md"), "status: prepared-") {
			t.Fatalf("refused %s must not be marked prepared locally", id)
		}
	}

	// Valid approving hash-quoted round lets defect closure and risky issue pass.
	for _, id := range []string{"d0010", "f0011"} {
		h := strings.TrimSpace(f.mustZn(t, wt, "design-record", id))
		writeFile(t, wt, zRoot+"/issues/"+id+"/design-review-001.md", approvingReview(h))
		f.mustZn(t, wt, "status", id, "prepared")
	}

	// Optional design review on a normal issue binds strictly: missing quote, changes, duplicate lines, annotated quote, and stale hash must refuse.
	dir14 := zRoot + "/issues/c0014"
	h14 := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0014"))
	badReviews := []struct {
		name string
		text string
	}{
		{"missing quote", "# Review 001\n\nVerdict: approve\n"},
		{"verdict changes", fmt.Sprintf("# Review 001\n\nVerdict: changes\nDesign record: %s\n", h14)},
		{"duplicate quote", fmt.Sprintf("# Review 001\n\nVerdict: approve\nDesign record: %s\nDesign record: %s\n", h14, h14)},
		{"duplicate verdict", fmt.Sprintf("# Review 001\n\nVerdict: approve\nVerdict: approve\nDesign record: %s\n", h14)},
		{"annotated quote", fmt.Sprintf("# Review 001\n\nVerdict: approve\nDesign record: %s extra\n", h14)},
		{"stale hash", "# Review 001\n\nVerdict: approve\nDesign record: 000000000000\n"},
	}
	for _, br := range badReviews {
		writeFile(t, wt, dir14+"/design-review-001.md", br.text)
		code, _, errOut := f.runZn(t, wt, "status", "c0014", "prepared")
		if code == 0 || !strings.Contains(errOut, "c0014") || !strings.Contains(errOut, "design-review-001.md") {
			t.Fatalf("expected refusal for %s, got exit=%d stderr=%q", br.name, code, errOut)
		}
	}
	writeFile(t, wt, dir14+"/design-review-001.md", approvingReview(h14))
	f.mustZn(t, wt, "status", "c0014", "prepared")
}

func TestAC3_RaftCarriedMoveMembersOnly(t *testing.T) {
	seed := map[string]string{}
	mergeFiles(seed, seedIssueFiles("d0010", "defect", "raft-closure", "normal", "ready", "new-a-b-c", "R0010", "No code change. Not reproducible."))
	seed[zRoot+"/rafts/R0010/R0010.md"] = `---
id: R0010
type: defect
title: Raft AC3
slug: raft-ac3
issues: [d0010]
design: ready
status: new-a-b-c
---

# R0010: Raft AC3

## Theme
Test carried move member check.

## Order & dependencies
1. d0010
`
	seed[zRoot+"/rafts/R0010/check.sh"] = trivialCheck("R0010")
	f := newFixture(t, seed)
	wt := f.addWT(t, "prep-ac3")

	f.mustZn(t, wt, "status", "R0010", "preparing")

	// Raft folder's own review is NOT a stand-in for preparing member d0010.
	hd := strings.TrimSpace(f.mustZn(t, wt, "design-record", "d0010"))
	writeFile(t, wt, zRoot+"/rafts/R0010/design-review-001.md", approvingReview(hd))
	code, _, errOut := f.runZn(t, wt, "status", "R0010", "prepared")
	if code == 0 || !strings.Contains(errOut, "d0010") {
		t.Fatalf("expected refusal naming member d0010 (raft folder must not stand in), got exit=%d stderr=%q", code, errOut)
	}

	// Putting the approving hash-quoted round on d0010 itself lets the carried raft move pass.
	writeFile(t, wt, zRoot+"/issues/d0010/design-review-001.md", approvingReview(hd))
	f.mustZn(t, wt, "status", "R0010", "prepared")
}

func TestAC4_CheckAtNextReadAndRaftPlan(t *testing.T) {
	seed := map[string]string{}
	mergeFiles(seed, seedIssueFiles("c0010", "chore", "quoted-stale", "normal", "ready", "prepared-a-b-c", "", "Design v1."))
	mergeFiles(seed, seedIssueFiles("c0011", "chore", "exempt-unquoted", "normal", "ready", "prepared-a-b-c", "", "Legacy design."))
	mergeFiles(seed, seedIssueFiles("c0012", "chore", "quoted-fresh", "normal", "ready", "prepared-a-b-c", "", "Design fresh."))
	seed[zRoot+"/issues/c0010/design-review-001.md"] = approvingReview("111111111111")
	seed[zRoot+"/issues/c0011/design-review-001.md"] = approvingReview("") // no Design record quote -> exempt
	f := newFixture(t, seed)

	wt := f.addWT(t, "prep-ac4")
	h12 := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0012"))
	writeFile(t, wt, zRoot+"/issues/c0012/design-review-001.md", approvingReview(h12))
	f.pushMain(t, wt, "tracker: seed fresh quote on c0012")

	// raft-plan skips stale quoted c0010 and keeps matching c0012 / exempt c0011.
	planOut := f.mustZn(t, wt, "raft-plan")
	if !strings.Contains(planOut, "skip c0010") {
		t.Fatalf("expected raft-plan to skip stale c0010, got:\n%s", planOut)
	}

	// new raft refuses stale c0010 on origin/main and accepts matching c0012 and exempt c0011.
	if code, _, errOut := f.runZn(t, wt, "new", "raft", "chore", "bad-raft", "c0010", "--project", "z-nile"); code == 0 || !strings.Contains(errOut, "c0010") {
		t.Fatalf("expected new raft refusal for stale c0010, got exit=%d stderr=%q", code, errOut)
	}
	f.mustZn(t, wt, "new", "raft", "chore", "good-raft", "c0012", "--project", "z-nile")
	f.mustZn(t, wt, "new", "raft", "chore", "exempt-raft", "c0011", "--project", "z-nile")

	// fold refuses stale c0010 on origin/main (even when c0010 looks fresh locally).
	if code, _, errOut := f.runZn(t, wt, "fold", "R0100", "c0010"); code == 0 || !strings.Contains(errOut, "c0010") {
		t.Fatalf("expected fold refusal for stale c0010, got exit=%d stderr=%q", code, errOut)
	}

	// Refresh c0010 with a newer approving round quoting its current record -> new raft accepts it.
	h10 := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0010"))
	writeFile(t, wt, zRoot+"/issues/c0010/design-review-002.md", approvingReview(h10))
	f.pushMain(t, wt, "tracker: refresh c0010 round 2")
	f.mustZn(t, wt, "new", "raft", "chore", "refreshed-raft", "c0010", "--project", "z-nile")

	// Editing c0012 on origin/main after its quote makes ready refuse the prepared raft.
	r100Path := zRoot + "/rafts/R0100/R0100.md"
	r100Doc := readFile(t, wt, r100Path)
	r100Doc = replaceFront(r100Doc, "status", "prepared-a-b-c")
	r100Doc = replaceFront(r100Doc, "design", "ready")
	writeFile(t, wt, r100Path, r100Doc)
	dir12 := zRoot + "/issues/c0012"
	writeFile(t, wt, dir12+"/c0012.md", strings.Replace(readFile(t, wt, dir12+"/c0012.md"), "Design fresh.", "Design edited.", 1))
	f.pushMain(t, wt, "tracker: stale c0012")
	if code, _, errOut := f.runZn(t, f.main, "ready", "R0100"); code == 0 || !strings.Contains(errOut, "c0012") {
		t.Fatalf("expected ready refusal for stale c0012, got exit=%d stderr=%q", code, errOut)
	}
}

func TestAC5_KeepRecordsBeforeGrouped(t *testing.T) {
	seed := map[string]string{}
	mergeFiles(seed, seedIssueFiles("c0010", "chore", "target-one", "normal", "ready", "prepared-a-b-c", "", "References nothing."))
	mergeFiles(seed, seedIssueFiles("c0011", "chore", "ref-holder", "normal", "ready", "prepared-a-b-c", "", "Mentions c0010 in design."))
	f := newFixture(t, seed)

	wt := f.addWT(t, "renum-ac5")
	h11 := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0011"))
	writeFile(t, wt, zRoot+"/issues/c0011/design-review-001.md", approvingReview("deadbeef0000"))
	writeFile(t, wt, zRoot+"/issues/c0011/design-review-002.md", approvingReview(h11))
	f.pushMain(t, wt, "tracker: seed quotes on c0011")

	// Renumber c0010 -> c0050: c0011 was not renamed, yet its design text changed, so its matching quote must update while non-matching stays stale.
	f.mustZn(t, wt, "renumber", "c0010", "c0050")
	afterH11 := strings.TrimSpace(f.mustZn(t, wt, "design-record", "c0011"))
	if afterH11 == h11 {
		t.Fatalf("expected c0011 design-record to change after renumbering c0010 -> c0050")
	}
	rev1 := readFile(t, wt, zRoot+"/issues/c0011/design-review-001.md")
	if !strings.Contains(rev1, "Design record: deadbeef0000") {
		t.Fatalf("expected non-matching quote to remain untouched, got:\n%s", rev1)
	}
	rev2 := readFile(t, wt, zRoot+"/issues/c0011/design-review-002.md")
	if !strings.Contains(rev2, "Design record: "+afterH11) {
		t.Fatalf("expected renumber to re-record c0011's matching quote to %s, got:\n%s", afterH11, rev2)
	}
}

func TestAC6_SkillsDocumentPolicyAndRecovery(t *testing.T) {
	root := repoRoot(t)
	checks := []struct {
		rel      string
		required []string
	}{
		{"z-nile/skills/z-design/SKILL.md", []string{"design-record", "Design record:", "defect closure", "0 design-review rounds"}},
		{"z-nile/skills/z-design/checklists/defect.md", []string{"Closure", "No code change"}},
		{"z-nile/skills/zz-review/SKILL.md", []string{"Design record:", "design-record", "Closure"}},
		{"z-nile/skills/zz-rules/SKILL.md", []string{"design-record", "Design record:"}},
		{"z-nile/skills/z-raft/SKILL.md", []string{"unfold", "fold", "Design record:"}},
		{"z-nile/skills/z-ready/SKILL.md", []string{"Design record:"}},
	}
	for _, c := range checks {
		text := readFile(t, root, c.rel)
		low := strings.ToLower(text)
		for _, tok := range c.required {
			if !strings.Contains(low, strings.ToLower(tok)) {
				t.Errorf("%s missing anchor phrase %q", c.rel, tok)
			}
		}
	}
}
