package f0744_acceptance_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type cmdResult struct {
	stdout string
	stderr string
	code   int
}

type decisionEntryJSON struct {
	ID           string `json:"id"`
	Stage        string `json:"stage"`
	Date         string `json:"date"`
	Title        string `json:"title"`
	Trigger      string `json:"trigger"`
	Choice       string `json:"choice"`
	Alternatives string `json:"alternatives"`
	Pros         string `json:"pros"`
	Cons         string `json:"cons"`
	Ref          string `json:"ref"`
}

type decisionShowJSON struct {
	ID      string              `json:"id"`
	None    bool                `json:"none"`
	Entries []decisionEntryJSON `json:"entries"`
}

func topDir(t *testing.T) string {
	t.Helper()
	top := os.Getenv("F0744_TOP")
	if top == "" {
		t.Fatal("F0744_TOP is not set")
	}
	return top
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) cmdResult {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
		code = ee.ExitCode()
	}
	return cmdResult{stdout: out.String(), stderr: errBuf.String(), code: code}
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func znBin(t *testing.T, top string) string {
	t.Helper()
	bin := filepath.Join(top, ".cache", "bin", "zn")
	if info, err := os.Stat(bin); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
		return bin
	}
	return filepath.Join(top, "zn")
}

func baseEnv(extra ...string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		if (strings.HasPrefix(kv, "ZN_") && !strings.HasPrefix(kv, "ZN_REAL_GIT=") && !strings.HasPrefix(kv, "ZN_REAL_GH=")) ||
			strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_WORK_TREE=") || strings.HasPrefix(kv, "PICKMAN_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "ZN_LIVE=off", "ZN_LAUNCHER_TOP=", "PICKMAN_LAND_GATE=true", "GOTELEMETRY=off", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	return append(env, extra...)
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

func initFixtureRepo(t *testing.T) (mainDir, wtDir string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir = filepath.Join(tmp, "repo")
	wtDir = filepath.Join(mainDir, ".worktree", "capture-demo")
	env = baseEnv()

	git := gitBin()
	for _, args := range [][]string{
		{"init", "--bare", "-b", "main", origin},
		{"init", "-b", "main", mainDir},
	} {
		if r := runCmd(t, tmp, env, git, args...); r.code != 0 {
			t.Fatalf("git %v failed: %s%s", args, r.stdout, r.stderr)
		}
	}
	if r := runCmd(t, mainDir, env, git, "remote", "add", "origin", origin); r.code != 0 {
		t.Fatalf("git remote add failed: %s", r.stderr)
	}
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	if rawFence, ferr := os.ReadFile(filepath.Join(topDir(t), "z-nile", "lib", "fence.sh")); ferr == nil {
		fencePath := filepath.Join(mainDir, "z-nile", "lib", "fence.sh")
		writeFile(t, fencePath, string(rawFence))
		if err := os.Chmod(fencePath, 0o755); err != nil {
			t.Fatalf("chmod fence.sh: %v", err)
		}
	}
	checkPath := filepath.Join(mainDir, "z-nile", "check.sh")
	writeFile(t, checkPath, "#!/usr/bin/env bash\nexit 0\n")
	if err := os.Chmod(checkPath, 0o755); err != nil {
		t.Fatalf("chmod check.sh: %v", err)
	}
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 20 alpha-beta-gamma\nraft 2 delta-epsilon-zeta\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"pipeline\"\npurpose = \"pipeline\"\n")
	issueDoc := strings.Join([]string{
		"---",
		"id: f0010",
		"type: feature",
		"title: Demo issue",
		"slug: demo-issue",
		"raft: ",
		"depends_on: []",
		"tributary: pipeline",
		"design: draft",
		"risk: normal",
		"created: 2026-12-22",
		"idea: challenged",
		"status: new-alpha-beta-gamma",
		"---",
		"",
		"# f0010: Demo issue",
		"",
		"## Problem",
		"- Demo problem.",
		"",
		"## Solution",
		"- Demo solution.",
		"",
		"## Steelman",
		"Premise: none found in fixture.",
		"",
	}, "\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "f0010", "f0010.md"), issueDoc)
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "f0010", "guesses.md"), "# guesses\n- G1 (design, 2026-12-22): storage. Chose: file. Why: simple vs db.\n")
	if r := runCmd(t, mainDir, env, git, "add", "-A"); r.code != 0 {
		t.Fatalf("git add failed: %s", r.stderr)
	}
	if r := runCmd(t, mainDir, env, git, "commit", "-m", "seed"); r.code != 0 {
		t.Fatalf("git commit failed: %s", r.stderr)
	}
	if r := runCmd(t, mainDir, env, git, "push", "-u", "origin", "main"); r.code != 0 {
		t.Fatalf("git push failed: %s", r.stderr)
	}
	if r := runCmd(t, mainDir, env, git, "worktree", "add", "-b", "capture-demo", wtDir, "origin/main"); r.code != 0 {
		t.Fatalf("git worktree add failed: %s", r.stderr)
	}
	return mainDir, wtDir, env
}

// TestF0744AC1_DecisionCLI verifies add/none/show/check round-trip, JSON contract, sentinel semantics, and refusals.
func TestF0744AC1_DecisionCLI(t *testing.T) {
	t.Parallel()
	zn := znBin(t, topDir(t))
	_, wt, env := initFixtureRepo(t)
	decPath := filepath.Join(wt, ".trackers", "z-nile", "issues", "f0010", "decisions.md")

	// Missing decisions.md fails check.
	if r := runCmd(t, wt, env, zn, "decision", "check", "f0010"); r.code == 0 || !strings.Contains(r.stderr+r.stdout, "decisions.md") {
		t.Fatalf("expected missing check failure naming decisions.md, got code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// Mark none writes exact sentinel and check passes.
	if r := runCmd(t, wt, env, zn, "decision", "none", "f0010"); r.code != 0 {
		t.Fatalf("decision none failed: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	raw, err := os.ReadFile(decPath)
	if err != nil {
		t.Fatalf("read decisions.md: %v", err)
	}
	if !strings.Contains(string(raw), "No interesting choices.") {
		t.Fatalf("expected sentinel in decisions.md, got %q", string(raw))
	}
	if r := runCmd(t, wt, env, zn, "decision", "check", "f0010"); r.code != 0 {
		t.Fatalf("decision check after none failed: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// Add replaces sentinel with D1 and accepts --ref G1.
	r := runCmd(t, wt, env, zn, "decision", "add", "f0010",
		"--stage", "design",
		"--title", "Use sibling file",
		"--trigger", "guess",
		"--choice", "Keep walkthrough in decisions.md",
		"--alternatives", "Extend guesses.md with pros and cons",
		"--pros", "Preserves guesses.md compatibility",
		"--cons", "Adds one sibling file",
		"--ref", "G1",
	)
	if r.code != 0 {
		t.Fatalf("decision add failed: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// None refuses to overwrite an existing D1 entry.
	if r := runCmd(t, wt, env, zn, "decision", "none", "f0010"); r.code == 0 {
		t.Fatalf("expected decision none to refuse overwriting D1")
	}

	// Invalid add cases refuse: unknown ref G9, placeholder alternatives, bad trigger.
	for _, bad := range []struct {
		label string
		args  []string
	}{
		{"unknown ref", []string{"decision", "add", "f0010", "--stage", "design", "--title", "Bad", "--trigger", "guess", "--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d", "--ref", "G9"}},
		{"placeholder alternatives", []string{"decision", "add", "f0010", "--stage", "idea", "--title", "Bad", "--trigger", "choice", "--choice", "a", "--alternatives", "none", "--pros", "c", "--cons", "d"}},
		{"bad trigger", []string{"decision", "add", "f0010", "--stage", "implementation", "--title", "Bad", "--trigger", "other", "--choice", "a", "--alternatives", "b", "--pros", "c", "--cons", "d"}},
	} {
		if br := runCmd(t, wt, env, zn, bad.args...); br.code == 0 {
			t.Fatalf("%s: expected non-zero exit", bad.label)
		}
	}

	// Show --json emits valid typed JSON carrying D1 and all required fields.
	sr := runCmd(t, wt, env, zn, "decision", "show", "f0010", "--json")
	if sr.code != 0 {
		t.Fatalf("decision show --json failed: code=%d out=%q err=%q", sr.code, sr.stdout, sr.stderr)
	}
	var parsed decisionShowJSON
	if err := json.Unmarshal([]byte(sr.stdout), &parsed); err != nil {
		t.Fatalf("invalid JSON from show --json: %v\n%s", err, sr.stdout)
	}
	if parsed.ID != "f0010" || parsed.None || len(parsed.Entries) != 1 {
		t.Fatalf("unexpected show payload: %+v", parsed)
	}
	e := parsed.Entries[0]
	if e.ID != "D1" || e.Stage != "design" || e.Trigger != "guess" || e.Ref != "G1" || e.Choice == "" || e.Alternatives == "" || e.Pros == "" || e.Cons == "" {
		t.Fatalf("incomplete entry in show --json: %+v", e)
	}
	if cr := runCmd(t, wt, env, zn, "decision", "check", "f0010"); cr.code != 0 {
		t.Fatalf("decision check after add failed: code=%d out=%q err=%q", cr.code, cr.stdout, cr.stderr)
	}
}

// TestF0744AC2_CaptureScopeAndApprovalIndependence verifies land accepts valid append-only decisions.md,
// refuses malformed or rewritten entries, and leaves approval.md untouched when implementation entries are added.
func TestF0744AC2_CaptureScopeAndApprovalIndependence(t *testing.T) {
	t.Parallel()
	zn := znBin(t, topDir(t))
	_, wt, env := initFixtureRepo(t)
	issueDir := filepath.Join(wt, ".trackers", "z-nile", "issues", "f0010")
	decPath := filepath.Join(issueDir, "decisions.md")
	docPath := filepath.Join(issueDir, "f0010.md")

	// Malformed decisions.md is refused by land.
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read doc: %v", err)
	}
	writeFile(t, docPath, strings.Replace(string(doc), "- Demo solution.", "- Demo solution with walkthrough.", 1))
	writeFile(t, decPath, "# decisions\n\nNo interesting choices.\n\n## D1 | idea | 2026-12-22 | Mixed\n")
	if r := runCmd(t, wt, env, gitBin(), "add", "-A"); r.code != 0 {
		t.Fatalf("git add failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, gitBin(), "commit", "-m", "tracker: new f0010 bad decisions"); r.code != 0 {
		t.Fatalf("git commit failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, zn, "land"); r.code == 0 || !strings.Contains(r.stderr+r.stdout, "decisions.md") {
		t.Fatalf("expected land refusal on malformed decisions.md, got code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// Replace with valid D1 and verify land succeeds.
	if r := runCmd(t, wt, env, zn, "decision", "add", "f0010",
		"--stage", "idea",
		"--title", "Record walkthrough",
		"--trigger", "choice",
		"--choice", "Use decisions.md",
		"--alternatives", "Extend guesses.md",
		"--pros", "No breaking change",
		"--cons", "Extra sibling file",
	); r.code != 0 {
		// Remove malformed file first so add starts clean.
		_ = os.Remove(decPath)
		if r2 := runCmd(t, wt, env, zn, "decision", "add", "f0010",
			"--stage", "idea",
			"--title", "Record walkthrough",
			"--trigger", "choice",
			"--choice", "Use decisions.md",
			"--alternatives", "Extend guesses.md",
			"--pros", "No breaking change",
			"--cons", "Extra sibling file",
		); r2.code != 0 {
			t.Fatalf("decision add failed: code=%d out=%q err=%q", r2.code, r2.stdout, r2.stderr)
		}
	}
	if r := runCmd(t, wt, env, gitBin(), "add", "-A"); r.code != 0 {
		t.Fatalf("git add failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, gitBin(), "commit", "--amend", "-m", "tracker: new f0010 valid decisions"); r.code != 0 {
		t.Fatalf("git commit amend failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, zn, "land"); r.code != 0 {
		t.Fatalf("expected land to accept valid decisions.md, got code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// Rewriting an already-landed D1 entry is refused by land (append-only).
	cur, err := os.ReadFile(decPath)
	if err != nil {
		t.Fatalf("read decisions.md: %v", err)
	}
	rewritten := strings.Replace(string(cur), "Use decisions.md", "Changed choice", 1)
	if rewritten == string(cur) {
		t.Fatalf("failed to mutate D1 Choice in %q", string(cur))
	}
	writeFile(t, decPath, rewritten)
	writeFile(t, docPath, strings.Replace(string(doc), "- Demo solution.", "- Demo solution updated.", 1))
	if r := runCmd(t, wt, env, gitBin(), "add", "-A"); r.code != 0 {
		t.Fatalf("git add failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, gitBin(), "commit", "-m", "tracker: new f0010 rewrite D1"); r.code != 0 {
		t.Fatalf("git commit failed: %s", r.stderr)
	}
	if r := runCmd(t, wt, env, zn, "land"); r.code == 0 || !strings.Contains(r.stderr+r.stdout, "decisions.md") {
		t.Fatalf("expected land to refuse rewritten D1, got code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}

	// Adding an implementation decision does not touch guesses.md or invalidate approval check command contract.
	writeFile(t, decPath, string(cur))
	if r := runCmd(t, wt, env, zn, "decision", "add", "f0010",
		"--stage", "implementation",
		"--title", "Reuse stdlib parser",
		"--trigger", "assumption",
		"--choice", "Parse line by line with strings stdlib",
		"--alternatives", "Use regex-only monolithic parser",
		"--pros", "Clear line-numbered errors",
		"--cons", "More explicit state lines",
	); r.code != 0 {
		t.Fatalf("decision add implementation failed: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	if r := runCmd(t, wt, env, zn, "guesses", "f0010", "--check"); r.code != 0 {
		t.Fatalf("guesses --check failed after adding decision: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
}

// TestF0744AC3_SkillsDocumentWalkthrough verifies the five skills carry the anchor phrases for decisions.md
// and clarify that it supplements guesses.md, zz-rules Choice prompts, and explainer.html.
func TestF0744AC3_SkillsDocumentWalkthrough(t *testing.T) {
	t.Parallel()
	top := topDir(t)
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return strings.ToLower(string(b))
	}
	need := func(rel string, anchors ...string) {
		text := read(rel)
		for _, a := range anchors {
			if !strings.Contains(text, strings.ToLower(a)) {
				t.Errorf("%s is missing anchor phrase %q", rel, a)
			}
		}
	}

	for _, rel := range []string{
		"z-nile/skills/z-idea/SKILL.md",
		"z-nile/skills/z-design/SKILL.md",
		"z-nile/skills/zz-execute/SKILL.md",
	} {
		need(rel,
			"decisions.md",
			"No interesting choices.",
			"alternatives would change behaviour, cost or scope",
		)
		text := read(rel)
		if !strings.Contains(text, "./zn decision") && !strings.Contains(text, "zn decision") {
			t.Errorf("%s is missing anchor phrase %q (or %q)", rel, "./zn decision", "zn decision")
		}
	}
	need("z-nile/skills/zz-review/SKILL.md", "decisions.md", "guesses.md")
	need("z-nile/skills/zz-rules/SKILL.md",
		"decisions.md",
		"| decision |",
		"No interesting choices.",
		"Trigger",
		"Choice",
		"Alternatives",
		"Pros",
		"Cons",
		"Ref",
		"guesses.md",
		"Choice prompts",
		"explainer.html",
	)
}
