package c0321_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildZN(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("C0321_ZN_BIN")
	if bin != "" {
		return bin
	}
	t.Fatal("C0321_ZN_BIN is not set: run through c0321's check.sh")
	return ""
}

type fx struct {
	t      *testing.T
	zn     string
	base   string
	origin string
	main   string
	gitBin string
}

func newFX(t *testing.T) *fx {
	t.Helper()
	zn := buildZN(t)
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	f := &fx{t: t, zn: zn, base: base, origin: origin, main: mainDir, gitBin: gitBin}
	f.git(base, "init", "--bare", "-b", "main", origin)
	f.git(base, "clone", origin, mainDir)
	f.git(mainDir, "config", "user.name", "Ada Tester")
	f.git(mainDir, "config", "user.email", "ada@example.invalid")

	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	f.write(".gitignore", ".worktree/\n.cache/\n")
	f.write(".trackers/next", "issue 100 alpha-beta\nraft 100 gamma-delta\n")
	f.write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	f.write("z-nile/templates/prompt.md", "# Mission: {{RAFT_ID}} {{RAFT_TITLE}}\n")
	f.write("z-nile/skills/zz-rules/SKILL.md", "---\nname: zz-rules\ndescription: rules\n---\n# Rules\n")
	f.write("z-nile/skills/z-idea/SKILL.md", "---\nname: z-idea\n---\n")
	f.write("z-nile/skills/z-design/SKILL.md", "---\nname: z-design\n---\n")
	f.write("z-nile/skills/zz-execute/SKILL.md", "---\nname: zz-execute\n---\n")
	f.write("z-nile/skills/z-design/lessons/clear-design.md", "---\ntitle: Clear design\nwhen: both\ntags: [design]\ncheck: Did design settle it?\nfrom: c0001\n---\nBody.\n")
	f.write("z-nile/skills/legacy-lessons.txt", "z-design/clear-design\n")
	f.write("z-nile/skills/graduated.tsv", "id\ttitle\treason\titems\n")
	f.write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: demo\nslug: demo\nrisk: normal\nstatus: preparing-a-b-c\ndesign: ready\n---\n# c0010: demo\n\n## Problem\nTest.\n\n## Solution\nKeep it.\n\n## Steelman\nSimpler: direct fix.\n\n## Design\nKeep it simple.\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n\n## Open to the human\nnone\n")
	f.write(".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(".trackers/z-nile/issues/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: second\nslug: second\nstatus: preparing-a-b-c\ndesign: draft\n---\n# c0020: second\n\n## Problem\nTest.\n\n## Solution\nKeep it.\n")
	f.write(".trackers/z-nile/issues/c0020/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\ntype: chore\ntitle: third\nslug: third\nstatus: preparing-a-b-c\ndesign: draft\n---\n# c0030: third\n\n## Problem\nTest.\n\n## Solution\nKeep it.\n")
	f.write(".trackers/z-nile/issues/c0030/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.git(mainDir, "add", ".")
	f.git(mainDir, "commit", "-m", "seed")
	f.git(mainDir, "push", "-u", "origin", "main")
	return f
}

func (f *fx) write(rel, content string) {
	f.t.Helper()
	full := filepath.Join(f.main, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.gitBin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fx) worktree(name string) string {
	f.t.Helper()
	wt := filepath.Join(f.main, ".worktree", name)
	f.git(f.main, "worktree", "add", "-b", name, wt, "origin/main")
	return wt
}

func (f *fx) znRun(dir string, extraEnv []string, args ...string) (string, string, int) {
	f.t.Helper()
	cmd := exec.Command(f.zn, args...)
	cmd.Dir = dir
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ZN_") || strings.HasPrefix(kv, "CLAUDE") || strings.HasPrefix(kv, "AI_AGENT=") || strings.HasPrefix(kv, "ANTIGRAVITY_") || strings.HasPrefix(kv, "GROK_") || strings.HasPrefix(kv, "KIMI_") || strings.HasPrefix(kv, "CURSOR_") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			var kept []string
			for _, d := range filepath.SplitList(strings.TrimPrefix(kv, "PATH=")) {
				if d != "" && !strings.HasSuffix(filepath.ToSlash(d), "/z-nile/bin") && filepath.ToSlash(d) != "z-nile/bin" {
					kept = append(kept, d)
				}
			}
			env = append(env, "PATH="+strings.Join(kept, string(filepath.ListSeparator)))
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GIT_ALLOW_PROTOCOL=file",
		"ZN_LESSONS_HARVEST=on",
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"ZN_WATCH_NET=off",
	)
	env = append(env, extraEnv...)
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
			f.t.Fatalf("zn %v: %v", args, err)
		}
	}
	return out.String(), errBuf.String(), code
}

func (f *fx) onOrigin(rel string) (string, bool) {
	cmd := exec.Command(f.gitBin, "show", "main:"+rel)
	cmd.Dir = f.origin
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

func draftQuestion(headers string) string {
	return headers + "## Question\nShould this check run in full?\n\n## What was tried\nMeasured runtime.\n\n## Open findings or error\nNo ruling.\n\n## Options\n- retry: run it in full (recommended)\n- amend-design: revise design\n"
}

// TestC0321AC2_CLIBlockRecordsStageAndVerdict pins AC2.
func TestC0321AC2_CLIBlockRecordsStageAndVerdict(t *testing.T) {
	t.Parallel()
	f := newFX(t)
	wt := f.worktree("prep-c0010")
	notePath := filepath.Join(wt, ".trackers/z-nile/issues/c0010/escalation.md")
	if err := os.WriteFile(notePath, []byte(draftQuestion("")), 0o644); err != nil {
		t.Fatal(err)
	}

	// Bare main checkout without matching ZN_STAGE_DIR stays refused.
	if _, _, code := f.znRun(f.main, nil, "block", "c0010", "design-gap", "--stage", "implementation"); code != 1 {
		t.Errorf("bare main checkout block succeeded (code=%d), want exit 1", code)
	}

	// Missing --stage, --stage idea, design without avoidable/reason, and avoidable on non-design are refused.
	for name, args := range map[string][]string{
		"missing stage":             {"block", "c0010", "design-gap"},
		"idea stage":                {"block", "c0010", "design-gap", "--stage", "idea"},
		"design missing avoidable":  {"block", "c0010", "design-gap", "--stage", "design", "--avoidable-reason", "why"},
		"design missing reason":     {"block", "c0010", "design-gap", "--stage", "design", "--avoidable", "avoidable"},
		"non-design with avoidable": {"block", "c0010", "red-gate", "--stage", "implementation", "--avoidable", "avoidable"},
	} {
		if _, _, code := f.znRun(wt, nil, args...); code != 1 {
			t.Errorf("case %q: zn %v succeeded (code=%d), want exit 1", name, args, code)
		}
	}

	// Flag-vs-draft header mismatch is refused.
	if err := os.WriteFile(notePath, []byte(draftQuestion("Stage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nCheck cost: yes\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code := f.znRun(wt, nil, "block", "c0010", "design-gap", "--stage", "implementation"); code != 1 {
		t.Errorf("stage mismatch succeeded (code=%d), want exit 1", code)
	}

	// Valid design block inheriting draft headers succeeds with no duplicate keys.
	_, stderr, code := f.znRun(wt, nil, "block", "c0010", "design-gap")
	if code != 0 {
		t.Fatalf("draft-header inheritance block failed: code=%d stderr=%q", code, stderr)
	}
	note, ok := f.onOrigin(".trackers/z-nile/issues/c0010/escalation.md")
	if !ok {
		t.Fatal("escalation.md missing on origin")
	}
	for _, want := range []string{
		"Stage: design",
		"Avoidable: not-avoidable",
		"Avoidable reason: api",
		"Check cost: yes",
	} {
		if strings.Count(note, want) != 1 {
			t.Errorf("origin escalation.md count(%q) != 1:\n%s", want, note)
		}
	}

	// Valid non-design block on c0020 succeeds via flags.
	wt2 := f.worktree("prep-c0020")
	note2Path := filepath.Join(wt2, ".trackers/z-nile/issues/c0020/escalation.md")
	if err := os.WriteFile(note2Path, []byte(draftQuestion("")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr2, code2 := f.znRun(wt2, nil, "block", "c0020", "red-gate", "--stage", "implementation"); code2 != 0 {
		t.Fatalf("implementation block failed: code=%d stderr=%q", code2, stderr2)
	}
	note2, ok := f.onOrigin(".trackers/z-nile/issues/c0020/escalation.md")
	if !ok || !strings.Contains(note2, "Stage: implementation") || strings.Contains(note2, "Avoidable:") {
		t.Fatalf("c0020 escalation.md unexpected:\n%s", note2)
	}

	// Staged ZN_STAGE_DIR block (f0618) on c0030 from main checkout succeeds and clears stage note.
	if _, stderrS, codeS := f.znRun(f.main, nil, "stage", "c0030", "--kind", "prep"); codeS != 0 {
		t.Fatalf("stage c0030 failed: code=%d stderr=%q", codeS, stderrS)
	}
	stageDir := filepath.Join(f.main, ".cache", "plumbing", "c0030")
	stageNote := filepath.Join(stageDir, ".trackers", "z-nile", "issues", "c0030", "escalation.md")
	if err := os.WriteFile(stageNote, []byte(draftQuestion("")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr3, code3 := f.znRun(f.main, []string{"ZN_STAGE_DIR=" + stageDir}, "block", "c0030", "design-gap", "--stage", "verification"); code3 != 0 {
		t.Fatalf("staged block failed: code=%d stderr=%q", code3, stderr3)
	}
	if _, err := os.Stat(stageNote); !os.IsNotExist(err) {
		t.Error("staged escalation.md was not removed after zn block")
	}
	note3, ok := f.onOrigin(".trackers/z-nile/issues/c0030/escalation.md")
	if !ok || !strings.Contains(note3, "Stage: verification") {
		t.Fatalf("c0030 origin escalation.md missing Stage: verification:\n%s", note3)
	}
}

// TestC0321AC4_LessonsAndGatesQuestionEscapes pins AC4.
func TestC0321AC4_LessonsAndGatesQuestionEscapes(t *testing.T) {
	t.Parallel()
	f := newFX(t)

	// Item with no question escapes: --uncovered stays clean.
	if out, stderr, code := f.znRun(f.main, nil, "lessons", "--uncovered", "c0010"); code != 0 || !strings.Contains(out, "every finding is covered") {
		t.Fatalf("clean --uncovered: code=%d out=%q stderr=%q", code, out, stderr)
	}

	// Add archived non-escape design question (question 1), archived escape question (question 2), and current implementation escape (question 3).
	f.write(".trackers/z-nile/issues/c0010/escalation-001.md",
		"# Escalation: c0010\nItem: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: new API fact\nActor: human:Ada\nWhen: 2026-12-27 10:00\n\n"+draftQuestion("")+"\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-27 10:05\n")
	f.write(".trackers/z-nile/issues/c0010/escalation-002.md",
		"# Escalation: c0010\nItem: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: avoidable\nAvoidable reason: idea missed it\nActor: human:Ada\nWhen: 2026-12-27 10:30\n\n"+draftQuestion("")+"\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-27 10:35\n")
	f.write(".trackers/z-nile/issues/c0010/escalation.md",
		"# Escalation: c0010\nItem: c0010\nReason: red-gate\nFrom: preparing\nStage: implementation\nActor: human:Ada\nWhen: 2026-12-27 11:00\n\n"+draftQuestion("")+"\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-27 11:05\n")
	// Resolved amend-design note from retired raft R0090 copied to Layer c0020 transfers ownership to c0020 (counted once, never on R0090).
	f.write(".trackers/z-nile/rafts/retired/R0090/R0090.md", "---\nid: R0090\ntype: chore\ntitle: old\nslug: old\nstatus: new-a-b-c\nissues: []\n---\n")
	f.write(".trackers/z-nile/rafts/retired/R0090/escalation.md",
		"# Escalation: R0090\nItem: R0090\nReason: red-gate\nFrom: active\nLayer: c0020\nStage: implementation\nActor: human:Ada\nWhen: 2026-12-27 09:00\n\n"+draftQuestion("")+"\n## Resolution\nDecision: amend-design\nAnswer: unfold\nBy: human:Ada\nWhen: 2026-12-27 09:05\n")
	f.write(".trackers/z-nile/issues/c0020/escalation.md",
		"# Escalation: R0090\nItem: R0090\nReason: red-gate\nFrom: active\nLayer: c0020\nStage: implementation\nActor: human:Ada\nWhen: 2026-12-27 09:00\n\n"+draftQuestion("")+"\n## Resolution\nDecision: amend-design\nAnswer: unfold\nBy: human:Ada\nWhen: 2026-12-27 09:05\n")
	f.git(f.main, "add", ".")
	f.git(f.main, "commit", "-m", "add escalation history")
	f.git(f.main, "push", "origin", "main")

	// --uncovered and --escapes list c0010 questions 2 & 3 plus c0020 question 1 (once), never c0010 question 1 or R0090.
	out, _, code := f.znRun(f.main, nil, "lessons", "--uncovered", "c0010", "c0020", "R0090")
	if code != 1 || !strings.Contains(out, "c0010 escape question 2") || !strings.Contains(out, "c0010 escape question 3") ||
		strings.Count(out, "c0020 escape question 1") != 1 ||
		strings.Contains(out, "c0010 escape question 1") || strings.Contains(out, "R0090 escape question") {
		t.Fatalf("--uncovered unexpected: code=%d out=%q", code, out)
	}
	eOut, _, eCode := f.znRun(f.main, nil, "lessons", "--escapes", "c0010", "c0020", "R0090")
	if eCode != 1 || !strings.Contains(eOut, "c0010 escape question 2") || !strings.Contains(eOut, "c0010 escape question 3") ||
		strings.Count(eOut, "c0020 escape question 1") != 1 ||
		strings.Contains(eOut, "c0010 escape question 1") || strings.Contains(eOut, "R0090 escape question") {
		t.Fatalf("--escapes unexpected: code=%d out=%q", eCode, eOut)
	}

	// Gate (status prepared) check 1: refuses uncovered question escape via deliveryutil.HarvestProblem.
	wt := f.worktree("prep-c0010")
	if _, stderrP, codeP := f.znRun(wt, nil, "status", "c0010", "prepared"); codeP != 1 || !strings.Contains(stderrP, "escape question") {
		t.Fatalf("status prepared allowed uncovered question escape: code=%d stderr=%q", codeP, stderrP)
	}

	// Reject upkeep: on question escape, reject non-escape question 1, reject missing question 99.
	f.write(".trackers/z-nile/issues/c0010/harvest.md",
		"- escape question 1 (erred z-design): z-design/clear-design\n"+
			"- escape question 2 (erred z-design): upkeep: invalid on question\n"+
			"- escape question 99 (erred z-design): z-design/clear-design\n")
	if cOut, _, cCode := f.znRun(f.main, nil, "lessons", "--check"); cCode != 1 || !strings.Contains(cOut, "upkeep") || !strings.Contains(cOut, "question 1") || !strings.Contains(cOut, "question 99") {
		t.Fatalf("expected --check to reject upkeep, question 1, and question 99: code=%d out=%q", cCode, cOut)
	}

	// Covering question 2 and 3 clears --uncovered and --escapes.
	validHarvest := "- escape question 2 (erred z-design): z-design/clear-design\n" +
		"- escape question 3 (erred z-design): z-design/clear-design\n"
	f.write(".trackers/z-nile/issues/c0010/harvest.md", validHarvest)
	if out2, _, code2 := f.znRun(f.main, nil, "lessons", "--uncovered", "c0010"); code2 != 0 {
		t.Fatalf("covered --uncovered failed: code=%d out=%q", code2, out2)
	}
	if out3, _, code3 := f.znRun(f.main, nil, "lessons", "--escapes", "c0010"); code3 != 0 {
		t.Fatalf("covered --escapes failed: code=%d out=%q", code3, out3)
	}

	// Unreadable escalation.md fails closed in --check, --uncovered, --escapes, AND status prepared (check 2).
	validCurrentNote := "# Escalation: c0010\nItem: c0010\nReason: red-gate\nFrom: preparing\nStage: implementation\nActor: human:Ada\nWhen: 2026-12-27 11:00\n\n" + draftQuestion("") + "\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-27 11:05\n"
	f.write(".trackers/z-nile/issues/c0010/escalation.md", "not a valid escalation\n")
	if bOut, _, bCode := f.znRun(f.main, nil, "lessons", "--check"); bCode != 1 || !strings.Contains(bOut, "escalation") {
		t.Fatalf("expected --check to fail closed on unreadable escalation.md: code=%d out=%q", bCode, bOut)
	}
	if uOut, _, uCode := f.znRun(f.main, nil, "lessons", "--uncovered", "c0010"); uCode != 1 || !strings.Contains(uOut, "escalation") {
		t.Fatalf("expected --uncovered to fail closed on unreadable escalation.md: code=%d out=%q", uCode, uOut)
	}
	if esOut, _, esCode := f.znRun(f.main, nil, "lessons", "--escapes", "c0010"); esCode != 1 || !strings.Contains(esOut, "escalation") {
		t.Fatalf("expected --escapes to fail closed on unreadable escalation.md: code=%d out=%q", esCode, esOut)
	}
	wtEsc := filepath.Join(wt, ".trackers/z-nile/issues/c0010/escalation.md")
	wtHarvest := filepath.Join(wt, ".trackers/z-nile/issues/c0010/harvest.md")
	if err := os.WriteFile(wtEsc, []byte("not a valid escalation\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderrB, codeB := f.znRun(wt, nil, "status", "c0010", "prepared"); codeB != 1 || !strings.Contains(stderrB, "escalation") {
		t.Fatalf("status prepared allowed unreadable escalation.md: code=%d stderr=%q", codeB, stderrB)
	}

	// Gate (status prepared) check 3: valid escalation.md + covering harvest.md in wt passes with exit 0.
	if err := os.WriteFile(wtEsc, []byte(validCurrentNote), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wtHarvest, []byte(validHarvest), 0o644); err != nil {
		t.Fatal(err)
	}
	if outOK, stderrOK, codeOK := f.znRun(wt, nil, "status", "c0010", "prepared"); codeOK != 0 {
		t.Fatalf("status prepared with valid escalation and covering harvest failed: code=%d out=%q stderr=%q", codeOK, outOK, stderrOK)
	}
}
