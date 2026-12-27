package c0316_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normContractText(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func approvalRowFor(when, who, doc, checkSh string) string {
	normDoc := normContractText(doc)
	lines := strings.Split(normDoc, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	heads := []string{"Problem", "Solution", "Acceptance criteria"}
	var chunks []string
	for _, h := range heads {
		target := "## " + h
		start := -1
		for i, l := range lines {
			if l == target {
				start = i
				break
			}
		}
		var body []string
		if start >= 0 {
			for i := start + 1; i < len(lines) && !strings.HasPrefix(lines[i], "## "); i++ {
				body = append(body, lines[i])
			}
		}
		chunks = append(chunks, target+"\n"+strings.Join(body, "\n"))
	}
	designText := normContractText(strings.Join(chunks, "\n"))
	checkText := normContractText(checkSh)
	checkText = strings.ReplaceAll(checkText, "/issues/active/", "/issues/")
	checkText = strings.ReplaceAll(checkText, "/issues/done/", "/issues/")
	checkText = strings.ReplaceAll(checkText, "/rafts/active/", "/rafts/")
	checkText = strings.ReplaceAll(checkText, "/rafts/done/", "/rafts/")
	full := fmt.Sprintf("design\n%d\n%s\ncheck.sh\n%d\n%s", len(designText), designText, len(checkText), checkText)
	hash := sha256Hex(full)
	parts := fmt.Sprintf("design=%s;check.sh=%s", sha256Hex(designText), sha256Hex(checkText))
	return fmt.Sprintf("%s\t%s\t%s\t%s\n", when, who, hash, parts)
}

func mustEnv(t *testing.T, key string) string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		t.Fatalf("%s must be set", key)
	}
	return v
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func normalizeWords(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func sectionBody(doc, heading string) (body string, idx int, ok bool) {
	needle := "\n" + heading + "\n"
	at := strings.Index(doc, needle)
	if at < 0 && strings.HasPrefix(doc, heading+"\n") {
		at = 0
		needle = heading + "\n"
	}
	if at < 0 {
		return "", -1, false
	}
	start := at + len(needle)
	rest := doc[start:]
	next := strings.Index(rest, "\n## ")
	if next < 0 {
		return rest, at, true
	}
	return rest[:next], at, true
}

func findStatement(t *testing.T, top string) string {
	t.Helper()
	if dir := strings.TrimSpace(os.Getenv("C0316_ITEM_DIR")); dir != "" {
		p := filepath.Join(dir, "statement.md")
		if _, err := os.Stat(p); err == nil {
			return readFile(t, p)
		}
	}
	for _, rel := range []string{
		".trackers/z-nile/issues/c0316/statement.md",
		".trackers/z-nile/issues/active/c0316/statement.md",
		".trackers/z-nile/issues/done/c0316/statement.md",
	} {
		p := filepath.Join(top, rel)
		if _, err := os.Stat(p); err == nil {
			return readFile(t, p)
		}
	}
	t.Fatalf("could not locate c0316 statement.md under %s", top)
	return ""
}

func extractStatementBody(t *testing.T, stmt string) string {
	t.Helper()
	startMarker := "**z-nile's goals, in order. When two conflict, the earlier one wins.**"
	endMarker := "The 20% rework figure stays in the report as history."
	s := strings.Index(stmt, startMarker)
	if s < 0 {
		t.Fatalf("statement.md missing start marker")
	}
	e := strings.Index(stmt[s:], endMarker)
	if e < 0 {
		t.Fatalf("statement.md missing end marker")
	}
	return stmt[s : s+e+len(endMarker)]
}

func requireContains(t *testing.T, label, hay string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(hay, n) {
			t.Errorf("%s missing required anchor %q", label, n)
		}
	}
}

func TestC0316AC1_DocsAndFirstLesson(t *testing.T) {
	top := mustEnv(t, "C0316_TOP")
	readme := readFile(t, filepath.Join(top, "z-nile/README.md"))
	goals, goalsAt, ok := sectionBody(readme, "## Goals")
	if !ok {
		t.Fatalf("z-nile/README.md missing ## Goals section")
	}
	_, intentAt, hasIntent := sectionBody(readme, "## Intent")
	if !hasIntent {
		t.Fatalf("z-nile/README.md missing ## Intent section")
	}
	if goalsAt >= intentAt {
		t.Errorf("z-nile/README.md: ## Goals (at %d) must appear before ## Intent (at %d)", goalsAt, intentAt)
	}
	between := strings.TrimSpace(readme[goalsAt+len("\n## Goals\n")+len(goals) : intentAt])
	if between != "" {
		t.Errorf("z-nile/README.md: expected ## Goals directly above ## Intent, found %q between them", between)
	}
	wantStmt := normalizeWords(extractStatementBody(t, findStatement(t, top)))
	if !strings.Contains(normalizeWords(goals), wantStmt) {
		t.Errorf("z-nile/README.md ## Goals does not contain statement.md wording verbatim")
	}
	requireContains(t, "z-nile/README.md ## Goals", goals,
		"Intent",
		"idea, design or implementation",
		"c0321",
	)

	agents := readFile(t, filepath.Join(top, "AGENTS.md"))
	requireContains(t, "AGENTS.md", agents, "z-nile/README.md", "Goals", "only the human")

	rules := readFile(t, filepath.Join(top, "z-nile/skills/zz-rules/SKILL.md"))
	lessonsSec, _, hasLessons := sectionBody(rules, "## Lessons")
	if !hasLessons {
		t.Fatalf("zz-rules/SKILL.md missing ## Lessons")
	}
	requireContains(t, "zz-rules/SKILL.md ## Lessons", lessonsSec, "z-nile/README.md, Goals", "escape")
	requireContains(t, "zz-rules/SKILL.md", rules,
		"- escape redesign <n>",
		"- escape stop <n>",
		"- escape rework 1",
		"upkeep:",
		"--escapes",
		"reworks:",
	)

	review := readFile(t, filepath.Join(top, "z-nile/skills/zz-review/SKILL.md"))
	requireContains(t, "zz-review/SKILL.md", review,
		"one-off",
		"upkeep",
		"reworks:",
		"z-nile/README.md, Goals",
	)

	stats := readFile(t, filepath.Join(top, "z-nile/skills/zz-stats/SKILL.md"))
	requireContains(t, "zz-stats/SKILL.md", stats, "escapes", "history")

	idea := readFile(t, filepath.Join(top, "z-nile/skills/z-idea/SKILL.md"))
	requireContains(t, "z-idea/SKILL.md", idea, "reworks:")

	stopSkill := readFile(t, filepath.Join(top, "z-nile/skills/z-stop/SKILL.md"))
	requireContains(t, "z-stop/SKILL.md", stopSkill, "harvest-", "- escape stop")

	readySkill := readFile(t, filepath.Join(top, "z-nile/skills/z-ready/SKILL.md"))
	requireContains(t, "z-ready/SKILL.md", readySkill, "stop")

	workDoc := readFile(t, filepath.Join(top, "z-nile/go/internal/cmd/work/z-work.md"))
	workSkill := readFile(t, filepath.Join(top, "z-nile/skills/z-work/SKILL.md"))
	requireContains(t, "z-work.md", workDoc, "harvest-", "stop")
	requireContains(t, "z-work/SKILL.md", workSkill, "harvest-", "stop")
	if workDoc != workSkill {
		t.Errorf("z-nile/go/internal/cmd/work/z-work.md and z-nile/skills/z-work/SKILL.md must match byte-for-byte")
	}

	tmpl := readFile(t, filepath.Join(top, "z-nile/templates/issue/doc.md"))
	requireContains(t, "templates/issue/doc.md", tmpl, "reworks:")

	lessonDir := filepath.Join(top, "z-nile/skills/zz-rules/lessons")
	entries, err := os.ReadDir(lessonDir)
	if err != nil {
		t.Fatalf("read %s: %v", lessonDir, err)
	}
	foundLesson := false
	graduated := readFile(t, filepath.Join(top, "z-nile/skills/graduated.tsv"))
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".md") {
			continue
		}
		slug := strings.TrimSuffix(ent.Name(), ".md")
		id := "zz-rules/" + slug
		txt := readFile(t, filepath.Join(lessonDir, ent.Name()))
		low := strings.ToLower(txt)
		if strings.Contains(low, "c0256") && strings.Contains(low, "required check") && strings.Contains(low, "recurs:") {
			if strings.Contains(graduated, id+"\t") {
				t.Errorf("first lesson %s uses a retired id from graduated.tsv", id)
			}
			foundLesson = true
			break
		}
	}
	if !foundLesson {
		t.Errorf("no non-retired first lesson under z-nile/skills/zz-rules/lessons/ covering c0256 skipped required check with recurs:")
	}
}

type fixture struct {
	t      *testing.T
	bin    string
	gitBin string
	home   string
	origin string
	repo   string
	env    []string
}

func resolveRealGit(t *testing.T) string {
	t.Helper()
	if rg := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); rg != "" {
		return rg
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	return p
}

func cleanPath(orig string) string {
	var out []string
	for _, dir := range filepath.SplitList(orig) {
		if strings.HasSuffix(filepath.ToSlash(dir), "/z-nile/bin") || filepath.ToSlash(dir) == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	bin := mustEnv(t, "C0316_ZN_BIN")
	gitBin := resolveRealGit(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	origin := filepath.Join(root, "origin.git")
	repo := filepath.Join(root, "repo")
	tmpDir := filepath.Join(root, "tmp")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatalf("mkdir tmp: %v", err)
	}
	env := []string{
		"PATH=" + cleanPath(os.Getenv("PATH")),
		"HOME=" + home,
		"TMPDIR=" + tmpDir,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LESSONS_HARVEST=on",
		"ZN_PRE_CODE_APPROVAL=on",
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"ZN_WATCH_NET=off",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"PICKMAN_LAND_GATE=true",
	}
	f := &fixture{t: t, bin: bin, gitBin: gitBin, home: home, origin: origin, repo: repo, env: env}
	f.git(root, "init", "--bare", "-b", "main", origin)
	f.git(root, "clone", origin, repo)
	f.git(repo, "checkout", "-B", "main")
	f.git(repo, "config", "user.name", "Test")
	f.git(repo, "config", "user.email", "test@example.invalid")
	writeFile(t, filepath.Join(repo, ".gitignore"), ".worktree/\n.cache/\n**/prompt.md\n")
	writeFile(t, filepath.Join(repo, "z-nile/projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(repo, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, filepath.Join(repo, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(repo, "z-nile/templates/prompt.md"),
		"# Mission: {{RAFT_ID}} {{RAFT_TITLE}}\n{{THEME}}\n{{ORDER}}\n{{INTERFACES}}\n{{WORKSTREAMS}}\n{{ARCHITECTURE}}\n{{ISSUES}}\n{{SKILLS}}\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/z-idea/SKILL.md"), "---\nname: z-idea\ndescription: idea\n---\n# Idea\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/z-design/SKILL.md"), "---\nname: z-design\ndescription: design\n---\n# Design\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-execute/SKILL.md"), "---\nname: zz-execute\ndescription: execute\n---\n# Execute\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-rules/SKILL.md"), "---\nname: zz-rules\ndescription: rules\n---\n# Rules\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/graduated.tsv"), "id\ttitle\treason\titems\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/legacy-lessons.txt"), "")
	writeFile(t, filepath.Join(repo, ".trackers/next"), "issue 100 alpha\nraft 100 alpha\n")
	f.commitAll("init fixture")
	f.git(repo, "push", "-u", "origin", "main")
	return f
}

func (f *fixture) runCmd(dir, name string, args ...string) (out string, code int) {
	f.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return buf.String(), ee.ExitCode()
		}
		f.t.Fatalf("exec %s %v: %v", name, args, err)
	}
	return buf.String(), 0
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	out, code := f.runCmd(dir, f.gitBin, args...)
	if code != 0 {
		f.t.Fatalf("git %v failed (%d):\n%s", args, code, out)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) zn(args ...string) (string, int) {
	return f.runCmd(f.repo, f.bin, args...)
}

func (f *fixture) znDir(dir string, args ...string) (string, int) {
	return f.runCmd(dir, f.bin, args...)
}

func (f *fixture) commitAll(msg string) string {
	f.t.Helper()
	f.git(f.repo, "add", "-A")
	f.git(f.repo, "commit", "-m", msg)
	return f.git(f.repo, "rev-parse", "HEAD")
}

func writeLesson(t *testing.T, repo, skill, slug, when, checkQ string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, "z-nile/skills", skill, "lessons", slug+".md"), fmt.Sprintf(`---
title: %s
when: %s
tags: [escapes]
check: %s?
---
Rule body for %s.
`, slug, when, checkQ, slug))
}

func TestC0316AC2_EscapeEntriesAndCheck(t *testing.T) {
	f := newFixture(t)
	writeLesson(t, f.repo, "z-design", "escape-rule", "both", "Was the rule checked")
	writeLesson(t, f.repo, "z-idea", "idea-rule", "design", "Was the idea clear")

	hA := strings.Repeat("a", 64)
	hB := strings.Repeat("b", 64)
	h1 := strings.Repeat("1", 64)
	h2 := strings.Repeat("2", 64)
	// Valid item c0010 with repeated hash (rows 1 & 2 same, row 3 changed => only redesign 3 exists).
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: First\nslug: first\nreworks: untracked\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0010\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T01:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T02:00:00Z\tOwner\t"+hB+"\tdesign="+h2+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/design-review-001.md"),
		"# Review 001: c0010 (design mode)\n### F1 [high] gap\nErred: z-idea\nUpstream: none\nVerdict: changes\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/harvest.md"),
		"- design-review-001 F1 (erred z-idea): z-idea/idea-rule\n"+
			"- escape redesign 3 (erred z-design): z-design/escape-rule\n"+
			"- escape rework 1 (erred z-design): z-design/escape-rule\n")

	// Second item c0011 with invalid escape entries to reject.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Second\nslug: second\nreworks: c9999\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0011\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0011/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T01:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0011/harvest.md"),
		"- escape redesign 2 (erred z-design): z-design/escape-rule\n"+
			"- escape redesign 3 (erred z-design): z-design/escape-rule\n"+
			"- escape stop 1 (erred zz-execute): upkeep: not allowed on stop\n"+
			"- escape rework 2 (erred z-design): z-design/escape-rule\n"+
			"- escape bogus 1 (erred z-design): one-off: bad kind\n"+
			"- note second idea (erred z-idea): z-idea/idea-rule\n")

	// Item c0012 with pending changed contract against existing approval.md (row 1 hash != current contract).
	// Pending redesign 2 must be accepted; redesign 3 must be refused.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0012/c0012.md"),
		"---\nid: c0012\ntype: chore\ntitle: Pending\nslug: pending\ndesign: ready\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# c0012\n\n## Problem\nchanged\n\n## Solution\nchanged\n\n## Design\nchanged\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\nMutants: mutants.md\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0012/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0012/harvest.md"),
		"- escape redesign 2 (erred z-design): upkeep: pending rebase\n"+
			"- escape redesign 3 (erred z-design): upkeep: too far ahead\n")

	// Backlog item c0013 with UNCHANGED approved contract (exact SHA-256 hash) must refuse redesign 2.
	c13Doc := "---\nid: c0013\ntype: chore\ntitle: Unchanged\nslug: unchanged\ndesign: ready\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# c0013\n\n## Problem\nsame\n\n## Solution\nsame\n\n## Design\nsame\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\nMutants: mutants.md\n"
	c13Check := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0013/c0013.md"), c13Doc)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0013/check.sh"), c13Check)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0013/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+approvalRowFor("2026-12-01T00:00:00Z", "Owner", c13Doc, c13Check))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0013/harvest.md"),
		"- escape redesign 2 (erred z-design): upkeep: bogus on unchanged\n")

	// Raft with non-numeric stops: abc must fail closed.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0010/R0010.md"), "---\nid: R0010\ntype: chore\ntitle: Bad stops\nslug: bad-stops\nissues: []\nstops: abc\ndesign: draft\nstatus: new-a-b-c\n---\n# R0010\n")

	f.commitAll("seed ac2")
	out, code := f.zn("lessons", "--check")
	if code == 0 {
		t.Fatalf("expected lessons --check to fail on invalid escapes, got exit 0:\n%s", out)
	}
	sawC11Redesign3 := false
	sawC13Redesign2 := false
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "c0010/") {
			t.Errorf("valid item c0010 reported unexpected problem: %s", line)
		}
		if strings.Contains(line, "c0012/harvest.md") && strings.Contains(line, "redesign 2") {
			t.Errorf("pending changed contract c0012 should accept redesign 2, got: %s", line)
		}
		if strings.Contains(line, "c0011/harvest.md") && strings.Contains(line, "redesign 3") {
			sawC11Redesign3 = true
		}
		if strings.Contains(line, "c0013/harvest.md") && strings.Contains(line, "redesign 2") {
			sawC13Redesign2 = true
		}
	}
	if !sawC11Redesign3 {
		t.Errorf("done item c0011/harvest.md must refuse redesign 3 (PendingRedesign is backlog-only):\n%s", out)
	}
	if !sawC13Redesign2 {
		t.Errorf("unchanged approved backlog item c0013/harvest.md must refuse redesign 2:\n%s", out)
	}
	requireContains(t, "lessons --check problems", out,
		"redesign 2",
		"redesign 3",
		"upkeep",
		"rework 2",
		"bogus",
		"c9999",
		"stops",
	)
}

func TestC0316AC3_UncoveredAndEscapesCLI(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Plain\nslug: plain\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0010\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/design-review-001.md"),
		"# Review 001: c0010 (design mode)\n### F1 [high] gap\nErred: z-idea\nUpstream: none\nVerdict: changes\n")
	f.commitAll("plain finding")

	// With no escapes, --uncovered prints findings only and --escapes finds none (0 and 1 positional IDs).
	uncPlain, code := f.zn("lessons", "--uncovered", "c0010")
	if code == 0 || strings.TrimSpace(uncPlain) != "c0010 design-review-001 F1" {
		t.Fatalf("plain --uncovered = (%d, %q), want (1, %q)", code, uncPlain, "c0010 design-review-001 F1")
	}
	if escZero, eCode := f.zn("lessons", "--escapes"); eCode != 0 {
		t.Fatalf("plain --escapes (0 args) = (%d, %q), want exit 0", eCode, escZero)
	}
	if escOne, eCode := f.zn("lessons", "--escapes", "c0010"); eCode != 0 {
		t.Fatalf("plain --escapes (1 arg) = (%d, %q), want exit 0", eCode, escOne)
	}

	// Add changed approval (row 2 unchanged, row 3 changed), stops, and reworks.
	hA := strings.Repeat("a", 64)
	hB := strings.Repeat("b", 64)
	h1 := strings.Repeat("1", 64)
	h2 := strings.Repeat("2", 64)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T01:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T02:00:00Z\tOwner\t"+hB+"\tdesign="+h2+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Plain\nslug: plain\nreworks: untracked\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0010\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0010/R0010.md"), "---\nid: R0010\ntype: chore\ntitle: Stopped\nslug: stopped\nissues: []\nstops: 1\ndesign: draft\nstatus: new-a-b-c\n---\n# R0010\n")
	f.commitAll("add escapes")

	uncBoth, code := f.zn("lessons", "--uncovered", "c0010", "R0010")
	if code == 0 {
		t.Fatalf("expected --uncovered exit 1, got 0:\n%s", uncBoth)
	}
	wantLines := []string{
		"c0010 design-review-001 F1",
		"c0010 escape redesign 3",
		"c0010 escape rework 1",
		"R0010 escape stop 1",
	}
	for _, w := range wantLines {
		if !strings.Contains(uncBoth, w) {
			t.Errorf("--uncovered missing %q in:\n%s", w, uncBoth)
		}
	}
	if strings.Contains(uncBoth, "redesign 2") {
		t.Errorf("--uncovered must not list unchanged approval row redesign 2:\n%s", uncBoth)
	}
	if strings.Index(uncBoth, "c0010 design-review-001 F1") > strings.Index(uncBoth, "c0010 escape redesign 3") {
		t.Errorf("--uncovered must print findings before escapes:\n%s", uncBoth)
	}

	// Two positional IDs prove --escapes is registered as a bool flag (does not swallow c0010).
	escOnly, code := f.zn("lessons", "--escapes", "c0010", "R0010")
	if code == 0 {
		t.Fatalf("expected --escapes (2 args) exit 1, got 0:\n%s", escOnly)
	}
	if strings.Contains(escOnly, "design-review-001 F1") {
		t.Errorf("--escapes must list escapes only, not findings:\n%s", escOnly)
	}
	requireContains(t, "--escapes", escOnly, "c0010 escape redesign 3", "c0010 escape rework 1", "R0010 escape stop 1")
}

func TestC0316AC4_GatesAndTrace(t *testing.T) {
	f := newFixture(t)
	// Seed d0020 (defect) and c0020 (chore) on origin/main in preparing state so status <id> prepared reaches local gates.
	baseDoc := "---\nid: d0020\ntype: defect\ntitle: Defect without reworks\nslug: def\nraft: \ndepends_on: []\nemergent: false\nrisk: normal\ndesign: draft\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# d0020\n\n## Problem\nbug\n\n## Solution\nfix\n"
	c20BaseDoc := "---\nid: c0020\ntype: chore\ntitle: Chore gate fixture\nslug: chore-gate\nraft: \ndepends_on: []\nemergent: false\nrisk: normal\ndesign: draft\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# c0020\n\n## Problem\np\n\n## Solution\ns\n"
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0020/d0020.md"), baseDoc)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0020/c0020.md"), c20BaseDoc)
	f.commitAll("seed d0020 and c0020")
	f.git(f.repo, "push", "origin", "main")
	wt := filepath.Join(f.repo, ".worktree", "prep-ac4")
	f.git(f.repo, "worktree", "add", "-b", "prep-ac4", wt, "origin/main")

	readyDoc := "---\nid: d0020\ntype: defect\ntitle: Defect without reworks\nslug: def\nraft: \ndepends_on: []\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# d0020\n\n## Problem\nbug\n\n## Solution\nfix\n\n## Steelman\nSimpler: direct fix.\n\n## Design\nfix\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
	d20Check := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/d0020.md"), readyDoc)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/check.sh"), d20Check)

	// Precedence step 1: defect missing reworks: refuses before HarvestProblem checks.
	out, code := f.znDir(wt, "status", "d0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse defect missing reworks, got 0:\n%s", out)
	}
	requireContains(t, "defect reworks refusal", out, "reworks:")

	// Use type: chore fixture c0020 with reworks: untracked for harvest.md, approval.md, redesign 2, and design-review-001 checks.
	doc := "---\nid: c0020\ntype: chore\ntitle: Chore gate fixture\nslug: chore-gate\nraft: \ndepends_on: []\nreworks: untracked\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-01\nstatus: preparing-a-b-c\n---\n# c0020\n\n## Problem\np\n\n## Solution\ns\n\n## Steelman\nSimpler: direct fix.\n\n## Design\nfix\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
	c20Check := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/c0020.md"), doc)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/check.sh"), c20Check)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"), "- not a valid harvest line\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse unparseable harvest.md, got 0:\n%s", out)
	}
	requireContains(t, "unparseable harvest refusal", out, "harvest.md")

	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"), "")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/approval.md"), "not-valid-approval-tsv\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse unparseable approval.md, got 0:\n%s", out)
	}
	requireContains(t, "unparseable approval refusal", out, "approval.md")

	// Pending changed contract against valid approval.md (with rework 1 already covered) must demand redesign 2,
	// then pass once redesign 2 is harvested.
	hA := strings.Repeat("a", 64)
	h1 := strings.Repeat("1", 64)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"), "- escape rework 1 (erred z-design): one-off: fixture defect\n")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse pending redesign 2, got 0:\n%s", out)
	}
	requireContains(t, "pending redesign refusal", out, "redesign 2")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"),
		"- escape rework 1 (erred z-design): one-off: fixture defect\n"+
			"- escape redesign 2 (erred z-design): upkeep: changed fixture\n")
	if out, code = f.znDir(wt, "status", "c0020", "prepared"); code != 0 {
		t.Fatalf("expected status prepared to pass once pending redesign 2 is harvested, got %d:\n%s", code, out)
	}

	// Unchanged approved contract passes without a redesign entry.
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"), "- escape rework 1 (erred z-design): one-off: fixture defect\n")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+approvalRowFor("2026-12-01T00:00:00Z", "Owner", doc, c20Check))
	if out, code = f.znDir(wt, "status", "c0020", "prepared"); code != 0 {
		t.Fatalf("expected status prepared to pass on unchanged approved contract without redesign entry, got %d:\n%s", code, out)
	}

	// Remove approval.md; unharvested design-review finding refuses, then unharvested rework 1 refuses, then passes.
	if err := os.Remove(filepath.Join(wt, ".trackers/z-nile/issues/c0020/approval.md")); err != nil {
		t.Fatalf("remove approval.md: %v", err)
	}
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"), "")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/design-review-001.md"),
		"# Review 001: c0020 (design mode)\n### F1 [low] wording\nErred: z-design\nUpstream: none\nVerdict: approve\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse unharvested finding, got 0:\n%s", out)
	}
	requireContains(t, "finding refusal", out, "design-review-001 F1")

	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"),
		"- design-review-001 F1 (erred z-design): one-off: wording\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code == 0 {
		t.Fatalf("expected status prepared to refuse unharvested rework escape, got 0:\n%s", out)
	}
	requireContains(t, "rework escape refusal", out, "- escape rework 1")

	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/c0020/harvest.md"),
		"- design-review-001 F1 (erred z-design): one-off: wording\n"+
			"- escape rework 1 (erred z-design): one-off: fixture defect\n")
	out, code = f.znDir(wt, "status", "c0020", "prepared")
	if code != 0 {
		t.Fatalf("expected status prepared to pass once harvested, got %d:\n%s", code, out)
	}

	// Stagegate check: land --prep on a staged issue with an unharvested rework escape must refuse, and pass once harvested.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0021/c0021.md"),
		"---\nid: c0021\ntype: chore\ntitle: Staged\nslug: staged\nraft: \ndepends_on: []\nrisk: easy\ndesign: draft\ncreated: 2026-12-01\nstatus: preparing-s-t-u\n---\n# c0021\n\n## Problem\np\n\n## Solution\ns\n")
	f.commitAll("seed c0021")
	f.git(f.repo, "push", "origin", "main")
	if sOut, sCode := f.zn("stage", "c0021", "--kind", "prep"); sCode != 0 {
		t.Fatalf("stage c0021 failed (%d):\n%s", sCode, sOut)
	}
	stageDir := filepath.Join(f.repo, ".cache/plumbing/c0021/.trackers/z-nile/issues/c0021")
	writeFile(t, filepath.Join(stageDir, "c0021.md"),
		"---\nid: c0021\ntype: chore\ntitle: Staged\nslug: staged\nraft: \ndepends_on: []\nreworks: untracked\nrisk: easy\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-s-t-u\n---\n# c0021\n\n## Problem\np\n\n## Solution\ns\n\n## Design\n### Short note\nProblem: p\nChange: c\nFiles: `a`\nTest: `a.spec.luau`\nRisk: low\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: `a.spec.luau`\n\n## Open to the human\nnone\n")
	writeFile(t, filepath.Join(stageDir, "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: run a.spec.luau\" true a.spec.luau\nfinish\n")
	if lOut, lCode := f.zn("land", "--prep", "c0021"); lCode == 0 {
		t.Fatalf("expected stagegate land --prep c0021 to refuse unharvested rework escape, got 0:\n%s", lOut)
	} else {
		requireContains(t, "stagegate refusal", lOut, "rework 1")
	}
	writeFile(t, filepath.Join(stageDir, "harvest.md"), "- escape rework 1 (erred z-design): one-off: staged rework\n")
	if lOut, lCode := f.zn("land", "--prep", "c0021"); lCode != 0 {
		t.Fatalf("expected stagegate land --prep c0021 to pass once harvested, got %d:\n%s", lCode, lOut)
	}
	f.git(f.repo, "pull", "--ff-only", "origin", "main")

	// Done & trace check: active raft with finished layer, sealed trace.md, then final-review-001.md harvested
	// in <raftDir>/harvest.md + lesson file after trace seal. done refuses unharvested, then trace stays current.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0022/R0022.md"),
		"---\nid: R0022\ntype: chore\ntitle: Trace raft\nslug: trace-raft\nissues: [c0022]\nrisk: easy\ndesign: ready\ncreated: 2026-12-01\nstatus: active-t-r-c\n---\n# R0022\n\n## Theme\nt\n\n## Order & dependencies\nc0022\n\n## Interfaces\nnone\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0022/check.sh"), "#!/usr/bin/env bash\ncheck \"RC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0022/c0022.md"),
		"---\nid: c0022\ntype: chore\ntitle: Traced\nslug: traced\nraft: R0022\ndepends_on: []\nrisk: easy\ndesign: ready\ncreated: 2026-12-01\nstatus: active-t-r-c\n---\n# c0022\n\n## Problem\np\n\n## Solution\ns\n\n## Design\n### Short note\nProblem: p\nChange: c\nFiles: `a.txt`\nTest: `a.spec.luau`\nRisk: low\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: `a.spec.luau`\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0022/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: run a.spec.luau\" true a.spec.luau\nfinish\n")
	f.commitAll("seed R0022")
	f.git(f.repo, "push", "origin", "main")

	rWT := filepath.Join(f.repo, ".worktree", "R0022")
	f.git(f.repo, "worktree", "add", "-b", "R0022/1/c0022", rWT, "origin/main")
	writeFile(t, filepath.Join(rWT, "a.txt"), "ok\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-m", "c0022: Traced")
	finishSHA := f.git(rWT, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(rWT, ".trackers/z-nile/rafts/active/R0022/trace.md"),
		"# Trace: R0022\nCommit: "+finishSHA+"\n\n## Claims\n| claim | design | test | code |\n|---|---|---|---|\n"+
			"| c0022:P1 | .trackers/z-nile/issues/active/c0022/c0022.md:16 | .trackers/z-nile/issues/active/c0022/check.sh:2 | a.txt:1 |\n"+
			"| c0022:S1 | .trackers/z-nile/issues/active/c0022/c0022.md:19 | .trackers/z-nile/issues/active/c0022/check.sh:2 | a.txt:1 |\n"+
			"| c0022:AC1 | .trackers/z-nile/issues/active/c0022/c0022.md:33 | .trackers/z-nile/issues/active/c0022/check.sh:2 | a.txt:1 |\n\n"+
			"## Source files\n| file | claims |\n|---|---|\n| a.txt | c0022:P1, c0022:S1, c0022:AC1 |\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-m", "tracker: trace R0022")
	writeFile(t, filepath.Join(rWT, ".trackers/z-nile/rafts/active/R0022/final-review-001.md"),
		"# Final Review 001: R0022\n### F1 [low] small note\nErred: zz-execute\nUpstream: none\nVerdict: approve\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-m", "tracker: final review 001 R0022")
	if tOut, tCode := f.znDir(rWT, "trace", "R0022", "--check"); tCode != 0 {
		t.Fatalf("expected baseline trace --check green before late harvest, got %d:\n%s", tCode, tOut)
	}

	// done must refuse unharvested raft-folder finding before landing.
	if dOut, dCode := f.znDir(rWT, "done", "R0022"); dCode == 0 {
		t.Fatalf("expected done R0022 to refuse unharvested raft finding, got 0:\n%s", dOut)
	} else {
		requireContains(t, "done harvest refusal", dOut, "final-review-001 F1")
	}

	// Harvesting raft-folder finding + lesson file (matching Erred: zz-execute) after trace seal must leave trace --check green.
	writeLesson(t, rWT, "zz-execute", "late-harvest-lesson", "build", "Was late harvest allowed")
	writeFile(t, filepath.Join(rWT, ".trackers/z-nile/rafts/active/R0022/harvest.md"),
		"- final-review-001 F1 (erred zz-execute): zz-execute/late-harvest-lesson\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-m", "tracker: harvest R0022 final-review-001")
	if tOut, tCode := f.znDir(rWT, "trace", "R0022", "--check"); tCode != 0 {
		t.Fatalf("expected trace --check green after late harvest + lesson, got %d:\n%s", tCode, tOut)
	}
}

func TestC0316AC5_StopReadyWorkNextAndLand(t *testing.T) {
	f := newFixture(t)
	// Capture with reworks: must pass ./zn land.
	capWT := filepath.Join(f.repo, ".worktree", "capture-rw")
	f.git(f.repo, "worktree", "add", "-b", "capture-rw", capWT, "origin/main")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0030/c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Cap\nslug: cap\nraft: \ndepends_on: []\nrisk: easy\ndesign: draft\ncreated: 2026-12-01\nstatus: new-x-y-z\n---\n# c0030\n\n## Problem\np\n\n## Solution\ns\n")
	f.commitAll("seed c0030")
	f.git(f.repo, "push", "origin", "main")
	f.git(capWT, "merge", "--ff-only", "origin/main")
	writeFile(t, filepath.Join(capWT, ".trackers/z-nile/issues/c0030/c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Cap\nslug: cap\nraft: \ndepends_on: []\nreworks: untracked\nrisk: easy\ndesign: draft\ncreated: 2026-12-01\nstatus: new-x-y-z\n---\n# c0030\n\n## Problem\np\n\n## Solution\ns\n")
	f.git(capWT, "add", "-A")
	f.git(capWT, "commit", "-m", "tracker: new c0030 Cap")
	if out, code := f.znDir(capWT, "land"); code != 0 {
		t.Fatalf("expected ./zn land to accept reworks:, got %d:\n%s", code, out)
	}
	f.git(f.repo, "pull", "--ff-only", "origin", "main")

	// Active raft with a layer branch: stop writes stops: 1 and prints escape notice.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0030/R0030.md"),
		"---\nid: R0030\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0031]\nrisk: easy\ndesign: ready\ncreated: 2026-12-01\nstatus: active-one-two-three\n---\n# R0030\n\n## Theme\nt\n\n## Order & dependencies\nc0031\n\n## Interfaces\nnone\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0030/check.sh"), "#!/usr/bin/env bash\ncheck \"RC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0031/c0031.md"),
		"---\nid: c0031\ntype: chore\ntitle: Mem\nslug: mem\nraft: R0030\ndepends_on: []\nrisk: easy\ndesign: ready\ncreated: 2026-12-01\nstatus: active-one-two-three\n---\n# c0031\n\n## Problem\np\n\n## Solution\ns\n\n## Design\n### Short note\nProblem: p\nChange: c\nFiles: `a`\nTest: `a.spec.luau`\nRisk: low\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: `a.spec.luau`\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0031/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: run a.spec.luau\" true a.spec.luau\nfinish\n")
	f.commitAll("seed R0030")
	f.git(f.repo, "push", "origin", "main")
	f.git(f.repo, "branch", "R0030/1/c0031", "HEAD")
	f.git(f.repo, "push", "origin", "R0030/1/c0031")

	out, code := f.zn("stop", "R0030")
	if code != 0 {
		t.Fatalf("stop R0030 failed (%d):\n%s", code, out)
	}
	requireContains(t, "stop output", out, "stop 1 of R0030 is an escape", "- escape stop 1")
	rDoc := readFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0030/R0030.md"))
	if !regexp.MustCompile(`(?m)^stops:\s*1$`).MatchString(rDoc) {
		t.Errorf("R0030.md missing stops: 1:\n%s", rDoc)
	}
	tip1Re := regexp.MustCompile(`(?m)^stopped_tip:\s*([0-9a-f]{40})$`)
	m1 := tip1Re.FindStringSubmatch(rDoc)
	if m1 == nil {
		t.Fatalf("R0030.md missing stopped_tip sha:\n%s", rDoc)
	}

	// Ready and work next must refuse while stop 1 is unharvested.
	rOut, rCode := f.zn("ready", "R0030")
	if rCode == 0 {
		t.Fatalf("expected ready R0030 to refuse unharvested stop 1, got 0:\n%s", rOut)
	}
	requireContains(t, "ready refusal", rOut, "stop 1", "- escape stop 1")
	wOut, _ := f.zn("work", "next")
	requireContains(t, "work next refusal", wOut, "stop 1")

	// Harvest stop 1 on main, re-ready, and verify stopping with unchanged tip does NOT increment stops:.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0030/harvest.md"), "- escape stop 1 (erred zz-execute): one-off: fixture stop\n")
	f.commitAll("tracker: harvest R0030 stop 1")
	f.git(f.repo, "push", "origin", "main")
	if out2, code2 := f.zn("ready", "R0030"); code2 != 0 {
		t.Fatalf("expected ready R0030 to pass once stop 1 harvested, got %d:\n%s", code2, out2)
	}
	outRe, codeRe := f.zn("stop", "R0030")
	if codeRe != 0 {
		t.Fatalf("second stop (unchanged tip) failed (%d):\n%s", codeRe, outRe)
	}
	if strings.Contains(outRe, "is an escape") {
		t.Errorf("unchanged-tip re-stop must not report an escape:\n%s", outRe)
	}
	rDoc2 := readFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0030/R0030.md"))
	if !regexp.MustCompile(`(?m)^stops:\s*1$`).MatchString(rDoc2) {
		t.Errorf("unchanged-tip re-stop must keep stops: 1:\n%s", rDoc2)
	}

	// Re-ready, push a new commit to the layer branch, and stop again => stops: 2 with updated stopped_tip:.
	if out3, code3 := f.zn("ready", "R0030"); code3 != 0 {
		t.Fatalf("expected re-ready R0030 to pass, got %d:\n%s", code3, out3)
	}
	lWT := filepath.Join(f.repo, ".worktree", "R0030-l1")
	f.git(f.repo, "worktree", "add", lWT, "R0030/1/c0031")
	writeFile(t, filepath.Join(lWT, "new-work.txt"), "progress\n")
	f.git(lWT, "add", "-A")
	f.git(lWT, "commit", "-m", "new work on layer")
	f.git(lWT, "push", "origin", "R0030/1/c0031")
	out4, code4 := f.zn("stop", "R0030")
	if code4 != 0 {
		t.Fatalf("stop 2 failed (%d):\n%s", code4, out4)
	}
	requireContains(t, "stop 2 output", out4, "stop 2 of R0030 is an escape", "- escape stop 2")
	rDoc3 := readFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/R0030/R0030.md"))
	if !regexp.MustCompile(`(?m)^stops:\s*2$`).MatchString(rDoc3) {
		t.Errorf("R0030.md missing stops: 2:\n%s", rDoc3)
	}
	m2 := tip1Re.FindStringSubmatch(rDoc3)
	if m2 == nil || m2[1] == m1[1] {
		t.Errorf("expected stopped_tip to advance on stop 2 (was %s, doc:\n%s)", m1[1], rDoc3)
	}
}

func TestC0316AC6_MetricsEscapesReport(t *testing.T) {
	f := newFixture(t)
	hA := strings.Repeat("a", 64)
	hB := strings.Repeat("b", 64)
	hC := strings.Repeat("c", 64)
	h1 := strings.Repeat("1", 64)
	h2 := strings.Repeat("2", 64)
	h3 := strings.Repeat("3", 64)

	// Done item c0040: rework escape found after merge (made in implementation).
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0040/c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: Done rework\nslug: done-rw\nreworks: untracked\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0040\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0040/harvest.md"),
		"- escape rework 1 (erred zz-execute): one-off: slipped check\n")

	// Done item c0041: upkeep redesign excluded from counts.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0041/c0041.md"),
		"---\nid: c0041\ntype: chore\ntitle: Upkeep\nslug: upkeep\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0041\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0041/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2026-12-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2026-12-01T01:00:00Z\tOwner\t"+hB+"\tdesign="+h2+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0041/harvest.md"),
		"- escape redesign 2 (erred z-design): upkeep: rebased before build\n")

	// Done raft R0040: implementation x implementation stop escape (count 1).
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/done/R0040/R0040.md"),
		"---\nid: R0040\ntype: chore\ntitle: Impl stop\nslug: impl-stop\nissues: []\nstops: 1\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# R0040\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/done/R0040/harvest.md"),
		"- escape stop 1 (erred zz-execute): one-off: mid-build stop\n")

	// Done item c0043: pre-build redesign (row 2 before active move) and post-build redesign (row 3 after active move).
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0043/c0043.md"),
		"---\nid: c0043\ntype: chore\ntitle: Redesigns\nslug: redesigns\ndesign: ready\ncreated: 2026-12-01\nstatus: preparing-x-y-z\n---\n# c0043\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0043/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2020-01-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2020-01-02T00:00:00Z\tOwner\t"+hB+"\tdesign="+h2+"\n")
	f.commitAll("c0043 pre-build redesign")
	if err := os.MkdirAll(filepath.Join(f.repo, ".trackers/z-nile/issues/active"), 0o755); err != nil {
		t.Fatalf("mkdir issues/active: %v", err)
	}
	f.git(f.repo, "mv", ".trackers/z-nile/issues/c0043", ".trackers/z-nile/issues/active/c0043")
	f.commitAll("tracker: ready c0043")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0043/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n"+
			"2020-01-01T00:00:00Z\tOwner\t"+hA+"\tdesign="+h1+"\n"+
			"2020-01-02T00:00:00Z\tOwner\t"+hB+"\tdesign="+h2+"\n"+
			"2099-01-01T00:00:00Z\tOwner\t"+hC+"\tdesign="+h3+"\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/c0043/harvest.md"),
		"- escape redesign 2 (erred z-design): one-off: pre-build redesign\n"+
			"- escape redesign 3 (erred zz-execute): one-off: post-build redesign\n")
	f.git(f.repo, "mv", ".trackers/z-nile/issues/active/c0043", ".trackers/z-nile/issues/done/c0043")
	f.commitAll("c0043 done")

	// Done item c0044: unharvested rework escape => not harvested count 1 (merged).
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/done/c0044/c0044.md"),
		"---\nid: c0044\ntype: chore\ntitle: Unharvested rw\nslug: unharv-rw\nreworks: untracked\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n# c0044\n")

	// Backlog item c0042: excluded by default, included under --include-active.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0042/c0042.md"),
		"---\nid: c0042\ntype: chore\ntitle: Active rework\nslug: act-rw\nreworks: untracked\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n# c0042\n")
	f.commitAll("seed metrics")

	outDone, code := f.zn("metrics")
	if code != 0 {
		t.Fatalf("metrics failed (%d):\n%s", code, outDone)
	}
	escIdx := strings.Index(outDone, "Escapes:")
	rewIdx := strings.Index(outDone, "Rework = shipped defects / (shipped defects + features).")
	if escIdx < 0 || rewIdx < 0 || escIdx >= rewIdx {
		t.Fatalf("expected Escapes: table before Rework = line:\n%s", outDone)
	}
	requireContains(t, "metrics escapes", outDone,
		"| made in | found at design | found at implementation | found after the merge |",
		"| design | 1 | 0 | 0 |",
		"| implementation | 0 | 2 | 1 |",
		"| not harvested | 0 | 0 | 1 |",
		"After the merge: 2 (target 0).",
		"The 20% target is history",
	)
	outAll, code := f.zn("metrics", "--include-active")
	if code != 0 {
		t.Fatalf("metrics --include-active failed (%d):\n%s", code, outAll)
	}
	requireContains(t, "metrics --include-active", outAll,
		"| not harvested | 0 | 0 | 2 |",
		"After the merge: 3 (target 0).",
	)
}
