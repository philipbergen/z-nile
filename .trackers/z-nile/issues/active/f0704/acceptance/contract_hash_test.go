package f0704_acceptance_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
	buildDir  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func repoTop(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("F0704_TOP")); env != "" {
		return env
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"ZN_TOP":                      true,
		"ZN_CWD":                      true,
		"ZN_CLI":                      true,
		"ZN_ACTOR":                    true,
		"ZN_REAL_GIT":                 true,
		"ZN_REAL_GH":                  true,
		"ZN_AGENT_GH_TOKEN":           true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCHER_PID":           true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_APPROVE_SESSION":          true,
		"ZN_APPROVE_RUN":              true,
		"ZN_HEADLESS":                 true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_LIVE_DIR":                 true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"PICKMAN_PUBLISH":             true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || k == "ZN_LIVE" {
			continue
		}
		if k == "PATH" {
			_, v, _ := strings.Cut(kv, "=")
			var kept []string
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GIT_TERMINAL_PROMPT=0", "ZN_LIVE=off")
	return append(out, extra...)
}

func buildZN(t *testing.T) string {
	t.Helper()
	top := repoTop(t)
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0704-zn-*")
		if err != nil {
			buildErr = err
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		cmd.Env = append(cleanEnv(), "CGO_ENABLED=0", "GOTELEMETRY=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, out)
			return
		}
		builtBin = bin
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func runZNStdin(t *testing.T, bin, dir, stdin string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(extraEnv...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func runZNEnv(t *testing.T, bin, dir string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	return runZNStdin(t, bin, dir, "", extraEnv, args...)
}

func runZN(t *testing.T, bin, dir string, args ...string) (int, string, string) {
	t.Helper()
	return runZNEnv(t, bin, dir, nil, args...)
}

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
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

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normText(s string) string {
	n := strings.ReplaceAll(s, "\r\n", "\n")
	n = strings.ReplaceAll(n, "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func sectionBody(normDoc, heading string) string {
	lines := strings.Split(normDoc, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	target := "## " + heading
	start := -1
	for i, line := range lines {
		if line == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	var acc []string
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

func partRank(name string) int {
	switch name {
	case "design":
		return 0
	case "check.sh":
		return 1
	case "guesses":
		return 2
	case "risk":
		return 3
	default:
		return 4
	}
}

func computeApproval(heads []string, doc, checkSh string, specs map[string]string, guesses string) (string, string) {
	normDoc := normText(doc)
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+sectionBody(normDoc, h))
	}
	parts := map[string]string{
		"design":   normText(strings.Join(chunks, "\n")),
		"check.sh": normText(checkSh),
	}
	for k, v := range specs {
		parts[k] = normText(v)
	}
	if g := normText(guesses); g != "" {
		parts["guesses"] = g
	}
	names := make([]string, 0, len(parts))
	for k := range parts {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		ri, rj := partRank(names[i]), partRank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	var hashChunks, partCells []string
	for _, k := range names {
		v := parts[k]
		hashChunks = append(hashChunks, fmt.Sprintf("%s\n%d\n%s", k, len(v), v))
		partCells = append(partCells, k+"="+sha256Hex(v))
	}
	hash := sha256Hex(strings.Join(hashChunks, "\n"))
	approval := fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-24T00:00:00Z\towner\t%s\t%s\n", hash, strings.Join(partCells, ";"))
	return hash, approval
}

var (
	heads3 = []string{"Problem", "Solution", "Acceptance criteria"}
	heads5 = []string{"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"}
)

const (
	baseCheck   = "#!/usr/bin/env bash\ncheck \"AC1: works\" true\nfinish\n"
	baseSpec    = "--!strict\nreturn true\n"
	baseGuesses = "# guesses\n- G1 (design, 2026-12-24): Format? Chose: plain. Why: simple.\n"
)

func baseDoc(problem, solution, design, ac, testPlan string) string {
	return fmt.Sprintf(`---
id: c0001
type: chore
title: Contract hash check
slug: contract-hash-check
raft:
depends_on: []
risk: normal
emergent: false
design: ready
created: 2026-12-24
idea: challenged
status: prepared-amber-brisk-otter
---

# c0001: Contract hash check

## Problem
%s

## Solution
%s

## Design
%s

## Acceptance criteria
%s

## Test plan
%s
`, problem, solution, design, ac, testPlan)
}

func makeFixture(t *testing.T, heads []string, doc, checkSh, specText, guesses string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	gitExec(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(dir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, filepath.Join(dir, ".trackers", "next"), "issue 10 alpha-bravo-charlie\nraft 1 delta-echo-foxtrot\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), ".cache/\n.worktree/\n")
	hash, approval := computeApproval(heads, doc, checkSh, map[string]string{"ok.spec.luau": specText}, guesses)
	explainer := fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>c0001</title></head><body>`+
		`<section id="idea"><p>Contract hash fixture.</p></section>`+
		`<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>`+
		`<section id="changes"><p>No touched modules listed.</p></section>`+
		`<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>`+
		`<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture</li></ul></div></section>`+
		`</body></html>`+"\n", hash)
	issueDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001")
	writeFile(t, filepath.Join(issueDir, "c0001.md"), doc)
	writeFile(t, filepath.Join(issueDir, "check.sh"), checkSh)
	writeFile(t, filepath.Join(issueDir, "acceptance", "ok.spec.luau"), specText)
	writeFile(t, filepath.Join(issueDir, "guesses.md"), guesses)
	writeFile(t, filepath.Join(issueDir, "approval.md"), approval)
	writeFile(t, filepath.Join(issueDir, "explainer.html"), explainer)
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "fixture init")
	return dir, hash
}

func TestF0704AC1_DesignAndTestPlanEditsKeepApproval(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	origDoc := baseDoc("- Initial problem.", "- Initial solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md")
	dir, hash := makeFixture(t, heads3, origDoc, baseCheck, baseSpec, baseGuesses)

	code, out, errOut := runZN(t, bin, dir, "approve", "c0001", "--check")
	if code != 0 {
		t.Fatalf("initial approve --check failed: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	code, out, errOut = runZN(t, bin, dir, "explain", "c0001")
	if code != 0 || !strings.Contains(out, "contract "+hash) {
		t.Fatalf("initial explain: exit %d, want contract %s, got stdout=%q stderr=%q", code, hash, out, errOut)
	}

	editedDoc := baseDoc(
		"- Initial problem.",
		"- Initial solution.",
		"Reworded design prose.\n\n### Added note\nExtra implementation detail.",
		"- AC1: works",
		"Reworded test plan prose with extra detail.\nMutants: mutants.md",
	)
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), editedDoc)

	code, out, errOut = runZN(t, bin, dir, "approve", "c0001", "--check")
	if code != 0 {
		t.Fatalf("approve --check after Design/Test plan edit failed: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	code, out, errOut = runZN(t, bin, dir, "explain", "c0001")
	if code != 0 || !strings.Contains(out, "contract "+hash) {
		t.Fatalf("explain after Design/Test plan edit: exit %d, want unchanged contract %s, got stdout=%q stderr=%q", code, hash, out, errOut)
	}
	code, out, errOut = runZN(t, bin, dir, "guesses", "c0001")
	if code != 0 || !strings.Contains(out, "c0001: 1 guesses, approved") {
		t.Fatalf("guesses after Design/Test plan edit: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestF0704AC2_ContractChangesStillInvalidateApproval(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	origDoc := baseDoc("- Initial problem.", "- Initial solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md")

	cases := []struct {
		name     string
		doc      string
		checkSh  string
		specText string
		guesses  string
		wantPart string
	}{
		{
			name:     "Problem",
			doc:      baseDoc("- Changed problem.", "- Initial solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md"),
			checkSh:  baseCheck,
			specText: baseSpec,
			guesses:  baseGuesses,
			wantPart: "design",
		},
		{
			name:     "Solution",
			doc:      baseDoc("- Initial problem.", "- Changed solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md"),
			checkSh:  baseCheck,
			specText: baseSpec,
			guesses:  baseGuesses,
			wantPart: "design",
		},
		{
			name:     "Acceptance criteria",
			doc:      baseDoc("- Initial problem.", "- Initial solution.", "Original design prose.", "- AC1: works strictly", "Original test plan prose.\nMutants: mutants.md"),
			checkSh:  baseCheck,
			specText: baseSpec,
			guesses:  baseGuesses,
			wantPart: "design",
		},
		{
			name:     "check.sh",
			doc:      origDoc,
			checkSh:  "#!/usr/bin/env bash\ncheck \"AC1: works\" false\nfinish\n",
			specText: baseSpec,
			guesses:  baseGuesses,
			wantPart: "check.sh",
		},
		{
			name:     "acceptance spec",
			doc:      origDoc,
			checkSh:  baseCheck,
			specText: "--!strict\nreturn false\n",
			guesses:  baseGuesses,
			wantPart: "ok.spec.luau",
		},
		{
			name:     "guesses.md",
			doc:      origDoc,
			checkSh:  baseCheck,
			specText: baseSpec,
			guesses:  baseGuesses + "- G2 (build, 2026-12-24): Extra? Chose: yes. Why: changed.\n",
			wantPart: "guesses",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, _ := makeFixture(t, heads3, origDoc, baseCheck, baseSpec, baseGuesses)
			preCode, preOut, preErr := runZN(t, bin, dir, "approve", "c0001", "--check")
			if preCode != 0 {
				t.Fatalf("%s: initial approve --check failed before edit: exit %d (out=%q err=%q)", tc.name, preCode, preOut, preErr)
			}
			issueDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001")
			writeFile(t, filepath.Join(issueDir, "c0001.md"), tc.doc)
			writeFile(t, filepath.Join(issueDir, "check.sh"), tc.checkSh)
			writeFile(t, filepath.Join(issueDir, "acceptance", "ok.spec.luau"), tc.specText)
			writeFile(t, filepath.Join(issueDir, "guesses.md"), tc.guesses)

			code, out, errOut := runZN(t, bin, dir, "approve", "c0001", "--check")
			combined := out + errOut
			if code != 1 {
				t.Fatalf("%s: expected exit 1, got %d (out=%q err=%q)", tc.name, code, out, errOut)
			}
			wantMsg := "c0001's contract changed since approval: " + tc.wantPart + "."
			if !strings.Contains(combined, wantMsg) {
				t.Fatalf("%s: expected %q, got %q", tc.name, wantMsg, combined)
			}
		})
	}
}

func TestF0704AC3_NoLegacyFiveSectionFallback(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	origDoc := baseDoc("- Initial problem.", "- Initial solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md")
	dir, _ := makeFixture(t, heads5, origDoc, baseCheck, baseSpec, baseGuesses)

	code, out, errOut := runZN(t, bin, dir, "approve", "c0001", "--check")
	combined := out + errOut
	if code != 1 || !strings.Contains(combined, "c0001's contract changed since approval: design.") {
		t.Fatalf("legacy 5-section approval unexpectedly held: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	code, out, errOut = runZN(t, bin, dir, "guesses", "c0001")
	if code != 0 || !strings.Contains(out, "c0001: 1 guesses, changed since approval (design)") {
		t.Fatalf("guesses on legacy 5-section approval: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestF0704AC4_DisplayAndHelperAndDocSync(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	sealBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "tests", "lib", "sealcore.luau"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)local CONTRACT_HEADS\s*=\s*\{[^}]*\}`).FindString(string(sealBytes))
	if m == "" {
		t.Fatal("CONTRACT_HEADS definition not found in z-nile/tests/lib/sealcore.luau")
	}
	for _, want := range []string{`"Problem"`, `"Solution"`, `"Acceptance criteria"`} {
		if !strings.Contains(m, want) {
			t.Errorf("sealcore CONTRACT_HEADS missing %s: %s", want, m)
		}
	}
	for _, forbid := range []string{`"Design"`, `"Test plan"`} {
		if strings.Contains(m, forbid) {
			t.Errorf("sealcore CONTRACT_HEADS still contains %s: %s", forbid, m)
		}
	}

	rulesBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	var approveLine string
	for _, line := range strings.Split(string(rulesBytes), "\n") {
		if strings.HasPrefix(line, "| approve |") {
			approveLine = line
			break
		}
	}
	if approveLine == "" {
		t.Fatal("| approve | row not found in z-nile/skills/zz-rules/SKILL.md")
	}
	if !strings.Contains(approveLine, "(Problem, Solution, Acceptance criteria)") {
		t.Errorf("zz-rules approve row does not name (Problem, Solution, Acceptance criteria)")
	}
	if strings.Contains(approveLine, "(Problem, Solution, Design, Acceptance criteria, Test plan)") {
		t.Errorf("zz-rules approve row still names all 5 sections")
	}

	bin := buildZN(t)
	fencedDoc := baseDoc(
		"- Problem text.",
		"- Solution text.",
		"```md\n## Fenced inside Design\nline 1\nline 2\n```",
		"- AC1: works",
		"```md\n## Fenced inside Test plan\nline 1\n```\nMutants: mutants.md",
	)
	dir, _ := makeFixture(t, heads3, fencedDoc, baseCheck, baseSpec, baseGuesses)
	// Remove approval.md so c0001 appears in approvals.json waiting tickets.
	if err := os.Remove(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "approval.md")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"z-nile/vendor/marked.umd.js", "z-nile/templates/board.html"} {
		b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), string(b))
	}
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "drop approval to expose in approvals.json")
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitExec(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", origin)
	gitExec(t, dir, "remote", "add", "origin", origin)
	gitExec(t, dir, "push", "-q", "-u", "origin", "main")
	liveDir := filepath.Join(t.TempDir(), "live")
	code, out, errOut := runZNEnv(t, bin, dir, []string{"ZN_LIVE_DIR=" + liveDir}, "board")
	if code != 0 {
		t.Fatalf("zn board failed: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(filepath.Join(liveDir, "approvals.json"))
	if err != nil {
		t.Fatalf("read approvals.json: %v", err)
	}
	var facts struct {
		Themes []struct {
			Rafts []struct {
				Tickets []struct {
					ID     string `json:"id"`
					Fenced []struct {
						Heading string `json:"heading"`
						Lines   int    `json:"lines"`
					} `json:"fenced"`
				} `json:"tickets"`
			} `json:"rafts"`
		} `json:"themes"`
	}
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatalf("unmarshal approvals.json: %v", err)
	}
	found := map[string]int{}
	for _, th := range facts.Themes {
		for _, r := range th.Rafts {
			for _, tk := range r.Tickets {
				if tk.ID == "c0001" {
					for _, f := range tk.Fenced {
						found[f.Heading] = f.Lines
					}
				}
			}
		}
	}
	for _, h := range []string{"Design", "Test plan"} {
		if found[h] <= 0 {
			t.Errorf("approvals.json fenced missing %s (got %v, raw=%s)", h, found, string(raw))
		}
	}
}

func TestF0704AC5_DesignReworkUsesDisplayHeads(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := buildZN(t)
	origDoc := baseDoc("- Initial problem.", "- Initial solution.", "Original design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md")
	dir, hash3 := makeFixture(t, heads3, origDoc, baseCheck, baseSpec, baseGuesses)
	fenceBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "lib", "fence.sh"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "z-nile", "lib", "fence.sh"), string(fenceBytes))
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "add fence.sh for publish guard")
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitExec(t, t.TempDir(), "init", "--bare", "-q", "-b", "main", origin)
	gitExec(t, dir, "remote", "add", "origin", origin)
	gitExec(t, dir, "push", "-q", "-u", "origin", "main")

	designReworkHash, _ := computeApproval(heads5, origDoc, baseCheck, map[string]string{"ok.spec.luau": baseSpec}, baseGuesses)
	if designReworkHash == hash3 {
		t.Fatalf("expected 5-section designReworkHash to differ from 3-section hash3 (%s)", hash3)
	}

	// Trigger a real design-stage rework via zn rework; wantHash checks the 3-section approval hash while rejected records the 5-section hash.
	code, out, errOut := runZNStdin(t, bin, dir, "Update ## Design prose.\n", nil,
		"rework", "c0001", "--stage", "design", "--guess", "none", "--owner-apply", "--hash", hash3, "--note-stdin")
	if code != 0 {
		t.Fatalf("zn rework --stage design failed: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	gitExec(t, dir, "fetch", "-q", "origin")
	rwText := gitExec(t, dir, "show", "origin/main:.trackers/z-nile/issues/c0001/rework.md")
	if !strings.Contains(rwText, "- rejected: "+designReworkHash+"\n") {
		t.Fatalf("rework.md did not record 5-section rejected hash %s:\n%s", designReworkHash, rwText)
	}
	if strings.Contains(rwText, "- rejected: "+hash3+"\n") {
		t.Fatalf("rework.md recorded 3-section hash %s instead of 5-section hash %s:\n%s", hash3, designReworkHash, rwText)
	}

	// Pull origin/main (which now has design: draft) and restore design: ready with no prose change: W1 must stay open.
	gitExec(t, dir, "pull", "-q", "--ff-only", "origin", "main")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), origDoc)
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "restore design: ready without edits")
	gitExec(t, dir, "push", "-q", "origin", "main")

	code, out, errOut = runZN(t, bin, dir, "ready", "c0001")
	combined := out + errOut
	if code == 0 || !strings.Contains(combined, "c0001: rework W1 is open") {
		t.Fatalf("no-op design rework should stay open: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}

	// Editing only ## Design closes W1 even though the 3-section approval contract hash did not change; ready then reports reworked since approval (W1).
	editedDoc := baseDoc("- Initial problem.", "- Initial solution.", "Updated design prose.", "- AC1: works", "Original test plan prose.\nMutants: mutants.md")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), editedDoc)
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "update only Design section")
	gitExec(t, dir, "push", "-q", "origin", "main")

	code, out, errOut = runZN(t, bin, dir, "ready", "c0001")
	combined = out + errOut
	if code == 0 || !strings.Contains(combined, "c0001: reworked since approval (W1)") ||
		strings.Contains(combined, "rework W1 is open") ||
		strings.Contains(combined, "contract changed since approval") {
		t.Fatalf("editing ## Design must close W1 with 3-section approval intact (reworked since approval (W1)), got exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
}
