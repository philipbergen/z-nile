package f0448_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

func requireContains(t *testing.T, label, got string, wants ...string) {
	t.Helper()
	low := strings.ToLower(got)
	for _, w := range wants {
		if !strings.Contains(low, strings.ToLower(w)) {
			t.Errorf("%s missing %q in:\n%s", label, w, got)
		}
	}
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

type fixture struct {
	t      *testing.T
	bin    string
	gitBin string
	origin string
	repo   string
	env    []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	bin := mustEnv(t, "F0448_ZN_BIN")
	gitBin := resolveRealGit(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	origin := filepath.Join(root, "origin.git")
	repo := filepath.Join(root, "repo")
	tmpDir := filepath.Join(root, "tmp")
	for _, d := range []string{home, tmpDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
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
		"ZN_PRE_CODE_APPROVAL=off",
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"ZN_WATCH_NET=off",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"PICKMAN_LAND_GATE=true",
	}
	f := &fixture{t: t, bin: bin, gitBin: gitBin, origin: origin, repo: repo, env: env}
	f.git(root, "init", "--bare", "-b", "main", origin)
	f.git(root, "clone", origin, repo)
	f.git(repo, "checkout", "-B", "main")
	f.git(repo, "config", "user.name", "Test")
	f.git(repo, "config", "user.email", "test@example.invalid")
	writeFile(t, filepath.Join(repo, ".gitignore"), ".worktree/\n.cache/\n**/prompt.md\n")
	writeFile(t, filepath.Join(repo, "z-nile/projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(repo, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, filepath.Join(repo, ".models.toml"), "[rounds]\nidea = 1\n")
	writeFile(t, filepath.Join(repo, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(repo, "z-nile/templates/prompt.md"),
		"# Mission: {{RAFT_ID}} {{RAFT_TITLE}}\n{{THEME}}\n{{ORDER}}\n{{INTERFACES}}\n{{WORKSTREAMS}}\n{{ARCHITECTURE}}\n{{ISSUES}}\n{{SKILLS}}\n")
	writeFile(t, filepath.Join(repo, "z-nile/templates/raft/doc.md"),
		"---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ntributary:\ndesign: draft\ncreated: {{DATE}}\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- t -->\n\n## Order & dependencies\n<!-- o -->\n")
	writeFile(t, filepath.Join(repo, "z-nile/templates/raft/check.sh"),
		"#!/usr/bin/env bash\ncheck \"RC0: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/z-idea/SKILL.md"), "---\nname: z-idea\ndescription: idea\n---\n# Idea\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/z-design/SKILL.md"), "---\nname: z-design\ndescription: design\n---\n# Design\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/z-raft/SKILL.md"), "---\nname: z-raft\ndescription: raft\n---\n# Raft\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-execute/SKILL.md"), "---\nname: zz-execute\ndescription: execute\n---\n# Execute\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-rules/SKILL.md"), "---\nname: zz-rules\ndescription: rules\n---\n# Rules\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/graduated.tsv"), "")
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

func (f *fixture) commitAll(msg string) {
	f.t.Helper()
	f.git(f.repo, "add", "-A")
	f.git(f.repo, "commit", "-q", "-m", msg)
}

func (f *fixture) zn(args ...string) (string, int) {
	f.t.Helper()
	return f.runCmd(f.repo, f.bin, args...)
}

func (f *fixture) znDir(dir string, args ...string) (string, int) {
	f.t.Helper()
	return f.runCmd(dir, f.bin, args...)
}

func TestF0448AC1_DefectIdeaCompleteness(t *testing.T) {
	f := newFixture(t)

	// Seed unchallenged defect d0010, feature f0010, and chore c0010 on origin/main.
	stub := func(id, typ, slug string) string {
		return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + id + "\nslug: " + slug +
			"\nraft: \ndepends_on: []\nrisk: normal\ndesign: draft\ncreated: 2026-12-26\nidea: unchallenged\nstatus: new-a-b-c\n---\n# " + id + "\n\n## Problem\n- Something is wrong.\n\n## Solution\n- Fix it.\n"
	}
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0010/d0010.md"), stub("d0010", "defect", "def-idea"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/f0010/f0010.md"), stub("f0010", "feature", "feat-idea"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0010/c0010.md"), stub("c0010", "chore", "chore-idea"))
	f.commitAll("seed stubs")
	f.git(f.repo, "push", "origin", "main")

	// Stage d0010 for capture and test missing/placeholder/fenced Reproduction and Root cause.
	if out, code := f.zn("stage", "d0010", "--kind", "capture"); code != 0 {
		t.Fatalf("stage d0010 failed (%d):\n%s", code, out)
	}
	d10Stage := filepath.Join(f.repo, ".cache/plumbing/d0010/.trackers/z-nile/issues/d0010")
	writeFile(t, filepath.Join(d10Stage, "idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")

	defectDoc := func(problem string) string {
		return "---\nid: d0010\ntype: defect\ntitle: d0010\nslug: def-idea\nraft: \ndepends_on: []\nrisk: normal\ndesign: draft\ncreated: 2026-12-26\nidea: challenged\nstatus: new-a-b-c\n---\n# d0010\n\n## Problem\n" +
			problem + "\n\n## Solution\n- Fix it.\n\n## Steelman\nPremise: none found.\n\n## Open to the human\nnone\n"
	}

	cases := []struct {
		name    string
		problem string
		want    string
	}{
		{"missing both", "- Bug happens.", "reproduction"},
		{"no backtick in reproduction", "- Reproduction: fails on startup\n- Root cause: bad config default from c0001.", "reproduction"},
		{"placeholder root cause", "- Reproduction: `go test ./foo` fails on main.\n- Root cause: TBD", "root cause"},
		{"fenced fields ignored", "```md\n- Reproduction: `go test ./foo` fails.\n- Root cause: introduced by c0001.\n```", "reproduction"},
	}
	for _, tc := range cases {
		writeFile(t, filepath.Join(d10Stage, "d0010.md"), defectDoc(tc.problem))
		if out, code := f.zn("land", "--capture", "d0010"); code == 0 {
			t.Fatalf("expected land --capture d0010 to refuse (%s), got exit 0:\n%s", tc.name, out)
		} else {
			requireContains(t, "land --capture "+tc.name, out, tc.want)
		}
		// Seed the challenged defect on origin/main in a scratch doc check via status preparing? Test on d0011 below.
	}

	// Valid Reproduction (backticked) and Root cause let capture land and status preparing succeed.
	writeFile(t, filepath.Join(d10Stage, "d0010.md"), defectDoc("- Bug happens.\n- **Reproduction**: `go test ./foo` fails on main.\n- **Root cause**: bad default introduced by c0001."))
	if out, code := f.zn("land", "--capture", "d0010"); code != 0 {
		t.Fatalf("expected land --capture d0010 to pass with valid Reproduction and Root cause, got %d:\n%s", code, out)
	}
	f.git(f.repo, "pull", "--ff-only", "origin", "main")
	if out, code := f.zn("status", "d0010", "preparing"); code != 0 {
		t.Fatalf("expected status d0010 preparing to pass with valid Reproduction and Root cause, got %d:\n%s", code, out)
	}

	// Already-challenged defect d0011 missing Reproduction/Root cause on origin/main must fail status preparing.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0011/d0011.md"),
		strings.ReplaceAll(defectDoc("- Bug happens."), "d0010", "d0011"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0011/idea-review-001.md"),
		"# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	f.commitAll("seed challenged incomplete defect d0011")
	f.git(f.repo, "push", "origin", "main")
	if out, code := f.zn("status", "d0011", "preparing"); code == 0 {
		t.Fatalf("expected status d0011 preparing to refuse defect missing Reproduction/Root cause, got exit 0:\n%s", out)
	} else {
		requireContains(t, "status preparing d0011", out, "reproduction", "root cause")
	}

	// Features and chores remain unaffected (no Reproduction or Root cause required).
	for _, pair := range []struct{ id, typ, slug string }{
		{"f0010", "feature", "feat-idea"},
		{"c0010", "chore", "chore-idea"},
	} {
		if out, code := f.zn("stage", pair.id, "--kind", "capture"); code != 0 {
			t.Fatalf("stage %s failed (%d):\n%s", pair.id, code, out)
		}
		stDir := filepath.Join(f.repo, ".cache/plumbing", pair.id, ".trackers/z-nile/issues", pair.id)
		writeFile(t, filepath.Join(stDir, "idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
		writeFile(t, filepath.Join(stDir, pair.id+".md"),
			"---\nid: "+pair.id+"\ntype: "+pair.typ+"\ntitle: "+pair.id+"\nslug: "+pair.slug+
				"\nraft: \ndepends_on: []\nrisk: normal\ndesign: draft\ncreated: 2026-12-26\nidea: challenged\nstatus: new-a-b-c\n---\n# "+pair.id+
				"\n\n## Problem\n- Something is missing.\n\n## Solution\n- Add it.\n\n## Steelman\nPremise: none found.\n\n## Open to the human\nnone\n")
		if out, code := f.zn("land", "--capture", pair.id); code != 0 {
			t.Fatalf("expected land --capture %s to pass without Reproduction/Root cause, got %d:\n%s", pair.id, code, out)
		}
		f.git(f.repo, "pull", "--ff-only", "origin", "main")
		if out, code := f.zn("status", pair.id, "preparing"); code != 0 {
			t.Fatalf("expected status %s preparing to pass without Reproduction/Root cause, got %d:\n%s", pair.id, code, out)
		}
	}
}

func TestF0448AC2_ChecklistAndDocs(t *testing.T) {
	top := mustEnv(t, "F0448_TOP")

	defectChecklist := readFile(t, filepath.Join(top, "z-nile/skills/z-design/checklists/defect.md"))
	requireContains(t, "defect.md Reproduction", defectChecklist, "**Reproduction**:", "confirm", "refine")
	requireContains(t, "defect.md Root cause", defectChecklist, "**Root cause**:", "confirm", "refine")

	// Non-goal 5: these four checklist items keep their exact wording.
	for _, exact := range []string{
		"- **Expected behaviour**: the done issue or the plain expectation it breaks, quoted, and the feature or raft it reworks (zz-stats counts it as rework).",
		"- **Siblings**: every other caller or place that makes the same mistake, each fixed in this issue or captured as its own.",
		"- **Regression guard**: the new spec case is permanent once promoted; name the existing specs the fix could turn red.",
		"- **Smallest change**: no refactor beyond the fix; anything larger is a chore of its own.",
	} {
		if !strings.Contains(defectChecklist, exact) {
			t.Errorf("defect.md altered preserved item:\nwant: %s", exact)
		}
	}

	ideaSkill := readFile(t, filepath.Join(top, "z-nile/skills/z-idea/SKILL.md"))
	requireContains(t, "z-idea/SKILL.md", ideaSkill, "Reproduction:", "Root cause:")

	rulesSkill := readFile(t, filepath.Join(top, "z-nile/skills/zz-rules/SKILL.md"))
	requireContains(t, "zz-rules/SKILL.md", rulesSkill, "escape rework 1", "idea", "design", "implementation")
}

func TestF0448AC3_ThreeStageReworkEscape(t *testing.T) {
	f := newFixture(t)

	// Seed a lesson cited by defect d0010 so real lesson ids and one-off: are both exercised.
	writeFile(t, filepath.Join(f.repo, "z-nile/skills/z-idea/lessons/repro-first.md"),
		"---\ntitle: Repro first\nwhen: design\ntags: [defect]\ncheck: Did idea capture a failing reproduction?\ncause: defect d0010\n---\nAlways reproduce defects first.\n")

	validDefectDoc := func(id, status, design string) string {
		return "---\nid: " + id + "\ntype: defect\ntitle: Defect " + id + "\nslug: def-" + id +
			"\nraft: \ndepends_on: []\nreworks: untracked\nrisk: normal\ndesign: " + design +
			"\ncreated: 2026-12-26\nidea: challenged\nstatus: " + status + "\n---\n# " + id +
			"\n\n## Problem\n- Bug.\n- **Reproduction**: `go test ./bug` fails.\n- **Root cause**: bad check in c0001.\n\n## Solution\n- Fix it.\n\n## Steelman\nSimpler: direct fix.\n\n## Design\n- **Siblings**: checked callers in `bug.go`; no other place repeats the mistake.\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
	}
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"

	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0010/d0010.md"), validDefectDoc("d0010", "preparing-a-b-c", "draft"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0010/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0011/d0011.md"), validDefectDoc("d0011", "preparing-d-e-f", "draft"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0011/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0012/d0012.md"), validDefectDoc("d0012", "prepared-g-h-i", "ready"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0012/check.sh"), checkSh)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0012/harvest.md"),
		"- escape rework 1 (erred z-idea): z-idea/repro-first\n"+
			"- escape rework 1 (erred z-design): one-off: design check gap\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0012/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")

	// Non-defect chore c0010 keeps single rework 1 behavior.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0010/c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Chore rework\nslug: chore-rw\nreworks: untracked\nrisk: easy\ndesign: ready\ncreated: 2026-12-26\nstatus: prepared-c-d-e\n---\n# c0010\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0010/harvest.md"),
		"- escape rework 1 (erred z-design): one-off: chore rework\n")

	// Active raft R0010 with defect d0013 missing implementation stage.
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0010/R0010.md"),
		"---\nid: R0010\ntype: defect\ntitle: Defect raft\nslug: def-raft\nissues: [d0013]\nrisk: normal\ndesign: ready\ncreated: 2026-12-26\nstatus: active-r-s-t\n---\n# R0010\n\n## Theme\nt\n\n## Order & dependencies\nd0013\n\n## Interfaces\nnone\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/rafts/active/R0010/check.sh"), "#!/usr/bin/env bash\ncheck \"RC1: ok\" true\nfinish\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/d0013/d0013.md"),
		strings.Replace(validDefectDoc("d0013", "active-r-s-t", "ready"), "raft: \n", "raft: R0010\n", 1))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/d0013/check.sh"), checkSh)
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/active/d0013/harvest.md"),
		"- escape rework 1 (erred z-idea): z-idea/repro-first\n"+
			"- escape rework 1 (erred z-design): one-off: design check gap\n")
	f.commitAll("seed ac3")
	f.git(f.repo, "push", "origin", "main")

	// All 3 stages missing on d0010.
	uncOut, uncCode := f.zn("lessons", "--uncovered", "d0010")
	if uncCode == 0 {
		t.Fatalf("expected --uncovered d0010 exit 1, got 0:\n%s", uncOut)
	}
	requireContains(t, "--uncovered d0010", uncOut,
		"d0010 escape rework 1 (idea)",
		"d0010 escape rework 1 (design)",
		"d0010 escape rework 1 (implementation)",
	)
	escOut, escCode := f.zn("lessons", "--escapes", "d0010")
	if escCode == 0 {
		t.Fatalf("expected --escapes d0010 exit 1, got 0:\n%s", escOut)
	}
	requireContains(t, "--escapes d0010", escOut,
		"d0010 escape rework 1 (idea)",
		"d0010 escape rework 1 (design)",
		"d0010 escape rework 1 (implementation)",
	)

	// Non-defect chore c0010 still passes with single rework 1 entry.
	if out, code := f.zn("lessons", "--uncovered", "c0010"); code != 0 {
		t.Fatalf("expected chore c0010 single rework 1 to pass --uncovered, got %d:\n%s", code, out)
	}

	// Prep worktree for d0010: two stages fail, duplicate/none fail lessons --check, all three pass.
	wt := filepath.Join(f.repo, ".worktree", "prep-ac3")
	f.git(f.repo, "worktree", "add", "-b", "prep-ac3", wt, "origin/main")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0010/d0010.md"), validDefectDoc("d0010", "preparing-a-b-c", "ready"))
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0010/check.sh"), checkSh)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0010/harvest.md"),
		"- escape rework 1 (erred z-idea): z-idea/repro-first\n"+
			"- escape rework 1 (erred z-design): one-off: missed in design\n")
	if out, code := f.znDir(wt, "status", "d0010", "prepared"); code == 0 {
		t.Fatalf("expected status d0010 prepared to refuse missing implementation stage, got 0:\n%s", out)
	} else {
		requireContains(t, "status prepared missing impl", out, "implementation")
	}

	// Duplicate stage (z-design + z-raft) and erred none must be refused by lessons --check.
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0010/harvest.md"),
		"- escape rework 1 (erred z-idea): z-idea/repro-first\n"+
			"- escape rework 1 (erred z-design): one-off: first design\n"+
			"- escape rework 1 (erred z-raft): one-off: second design\n"+
			"- escape rework 1 (erred none): one-off: invalid none\n")
	if out, code := f.znDir(wt, "lessons", "--check"); code == 0 {
		t.Fatalf("expected lessons --check to reject duplicate design stage and erred none, got 0:\n%s", out)
	} else {
		requireContains(t, "lessons --check defect dup/none", out, "design", "none")
	}

	// All three stages pass status prepared, --uncovered, and --escapes.
	threeStage := "- escape rework 1 (erred z-idea): z-idea/repro-first\n" +
		"- escape rework 1 (erred z-design): one-off: missed in design\n" +
		"- escape rework 1 (erred zz-execute): one-off: missed guard in code\n"
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0010/harvest.md"), threeStage)
	if out, code := f.znDir(wt, "status", "d0010", "prepared"); code != 0 {
		t.Fatalf("expected status d0010 prepared to pass with all 3 stages, got %d:\n%s", code, out)
	}
	if out, code := f.znDir(wt, "lessons", "--uncovered", "d0010"); code != 0 {
		t.Fatalf("expected --uncovered d0010 to pass with all 3 stages, got %d:\n%s", code, out)
	}
	if out, code := f.znDir(wt, "lessons", "--escapes", "d0010"); code != 0 {
		t.Fatalf("expected --escapes d0010 to pass with all 3 stages, got %d:\n%s", code, out)
	}

	// Stagegate check on d0011.
	if out, code := f.zn("stage", "d0011", "--kind", "prep"); code != 0 {
		t.Fatalf("stage d0011 failed (%d):\n%s", code, out)
	}
	d11Stage := filepath.Join(f.repo, ".cache/plumbing/d0011/.trackers/z-nile/issues/d0011")
	writeFile(t, filepath.Join(d11Stage, "d0011.md"), validDefectDoc("d0011", "prepared-d-e-f", "ready"))
	writeFile(t, filepath.Join(d11Stage, "check.sh"), checkSh)
	writeFile(t, filepath.Join(d11Stage, "harvest.md"),
		"- escape rework 1 (erred z-idea): z-idea/repro-first\n"+
			"- escape rework 1 (erred z-design): one-off: missed in design\n")
	if out, code := f.zn("land", "--prep", "d0011"); code == 0 {
		t.Fatalf("expected land --prep d0011 to refuse missing implementation stage, got 0:\n%s", out)
	} else {
		requireContains(t, "stagegate missing impl", out, "implementation")
	}
	writeFile(t, filepath.Join(d11Stage, "harvest.md"), threeStage)
	if out, code := f.zn("land", "--prep", "d0011"); code != 0 {
		t.Fatalf("expected land --prep d0011 to pass with all 3 stages, got %d:\n%s", code, out)
	}
	f.git(f.repo, "pull", "--ff-only", "origin", "main")

	// Ready gate refuses prepared defect d0012 missing implementation stage.
	if out, code := f.zn("ready", "d0012"); code == 0 {
		t.Fatalf("expected zn ready d0012 to refuse missing implementation stage, got 0:\n%s", out)
	} else {
		requireContains(t, "ready missing impl", out, "implementation")
	}

	// Done gate refuses active raft R0010 holding defect d0013 missing implementation stage.
	rWT := filepath.Join(f.repo, ".worktree", "R0010")
	f.git(f.repo, "worktree", "add", "-b", "R0010/1/d0013", rWT, "origin/main")
	writeFile(t, filepath.Join(rWT, "d0013.txt"), "fixed\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-q", "-m", "d0013: fix")
	writeFile(t, filepath.Join(rWT, ".trackers/z-nile/rafts/active/R0010/final-review-001.md"),
		"# Final review 001: R0010\n\n## Findings\nnone\n\nVerdict: approve\n")
	f.git(rWT, "add", "-A")
	f.git(rWT, "commit", "-q", "-m", "tracker: final review R0010")
	if out, code := f.znDir(rWT, "done", "R0010"); code == 0 {
		t.Fatalf("expected zn done R0010 to refuse defect d0013 missing implementation stage, got 0:\n%s", out)
	} else {
		requireContains(t, "done missing impl", out, "implementation")
	}
}

func TestF0448AC4_DefectSiblingsGate(t *testing.T) {
	f := newFixture(t)

	threeStage := "- escape rework 1 (erred z-idea): one-off: missed in idea\n" +
		"- escape rework 1 (erred z-design): one-off: missed in design\n" +
		"- escape rework 1 (erred zz-execute): one-off: missed in code\n"
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	makeDoc := func(id, typ, status, designState, designText string) string {
		extra := ""
		if typ == "defect" {
			extra = "reworks: untracked\n"
		}
		problem := "- Item.\n"
		if typ == "defect" {
			problem = "- Bug.\n- **Reproduction**: `go test ./bug` fails.\n- **Root cause**: bad check in c0001.\n"
		}
		return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + id + "\nslug: sib-" + id +
			"\nraft: \ndepends_on: []\n" + extra + "risk: normal\ndesign: " + designState +
			"\ncreated: 2026-12-26\nidea: challenged\nstatus: " + status + "\n---\n# " + id +
			"\n\n## Problem\n" + problem + "\n## Solution\n- Fix it.\n\n## Steelman\nSimpler: direct fix.\n\n## Design\n" +
			designText + "\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
	}

	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0020/d0020.md"), makeDoc("d0020", "defect", "preparing-a-b-c", "draft", "fix"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0020/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0021/d0021.md"), makeDoc("d0021", "defect", "preparing-d-e-f", "draft", "fix"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/d0021/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/f0020/f0020.md"), makeDoc("f0020", "feature", "preparing-g-h-i", "draft", "add feature"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/f0020/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0020/c0020.md"), makeDoc("c0020", "chore", "preparing-j-k-l", "draft", "tidy"))
	writeFile(t, filepath.Join(f.repo, ".trackers/z-nile/issues/c0020/idea-review-001.md"), "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	f.commitAll("seed ac4")
	f.git(f.repo, "push", "origin", "main")

	wt := filepath.Join(f.repo, ".worktree", "prep-ac4")
	f.git(f.repo, "worktree", "add", "-b", "prep-ac4", wt, "origin/main")
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/check.sh"), checkSh)
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/harvest.md"), threeStage)

	for _, bad := range []struct{ name, design string }{
		{"missing", "Direct fix in bug.go."},
		{"placeholder none", "- **Siblings**: none"},
		{"placeholder TBD", "Siblings: TBD"},
		{"fenced", "```md\n- **Siblings**: checked callers in bug.go; none share it.\n```"},
	} {
		writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/d0020.md"), makeDoc("d0020", "defect", "preparing-a-b-c", "ready", bad.design))
		if out, code := f.znDir(wt, "check-design", "d0020"); code == 0 {
			t.Fatalf("expected check-design d0020 to refuse Siblings (%s), got 0:\n%s", bad.name, out)
		} else {
			requireContains(t, "check-design "+bad.name, out, "siblings")
		}
		if out, code := f.znDir(wt, "status", "d0020", "prepared"); code == 0 {
			t.Fatalf("expected status d0020 prepared to refuse Siblings (%s), got 0:\n%s", bad.name, out)
		} else {
			requireContains(t, "status prepared "+bad.name, out, "siblings")
		}
	}

	// Concrete Siblings answer passes check-design and status prepared.
	goodDesign := "- **Siblings**: checked callers in `bug.go`; no other caller makes the same mistake."
	writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues/d0020/d0020.md"), makeDoc("d0020", "defect", "preparing-a-b-c", "ready", goodDesign))
	if out, code := f.znDir(wt, "check-design", "d0020"); code != 0 {
		t.Fatalf("expected check-design d0020 to pass with concrete Siblings, got %d:\n%s", code, out)
	}
	if out, code := f.znDir(wt, "status", "d0020", "prepared"); code != 0 {
		t.Fatalf("expected status d0020 prepared to pass with concrete Siblings, got %d:\n%s", code, out)
	}

	// Stagegate check on d0021.
	if out, code := f.zn("stage", "d0021", "--kind", "prep"); code != 0 {
		t.Fatalf("stage d0021 failed (%d):\n%s", code, out)
	}
	d21Stage := filepath.Join(f.repo, ".cache/plumbing/d0021/.trackers/z-nile/issues/d0021")
	writeFile(t, filepath.Join(d21Stage, "check.sh"), checkSh)
	writeFile(t, filepath.Join(d21Stage, "harvest.md"), threeStage)
	writeFile(t, filepath.Join(d21Stage, "d0021.md"), makeDoc("d0021", "defect", "prepared-d-e-f", "ready", "Direct fix only."))
	if out, code := f.zn("land", "--prep", "d0021"); code == 0 {
		t.Fatalf("expected land --prep d0021 to refuse missing Siblings, got 0:\n%s", out)
	} else {
		requireContains(t, "stagegate Siblings", out, "siblings")
	}
	writeFile(t, filepath.Join(d21Stage, "d0021.md"), makeDoc("d0021", "defect", "prepared-d-e-f", "ready", goodDesign))
	if out, code := f.zn("land", "--prep", "d0021"); code != 0 {
		t.Fatalf("expected land --prep d0021 to pass with concrete Siblings, got %d:\n%s", code, out)
	}

	// Features and chores remain unaffected (no Siblings required).
	for _, pair := range []struct{ id, typ, status string }{
		{"f0020", "feature", "preparing-g-h-i"},
		{"c0020", "chore", "preparing-j-k-l"},
	} {
		writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues", pair.id, "check.sh"), checkSh)
		writeFile(t, filepath.Join(wt, ".trackers/z-nile/issues", pair.id, pair.id+".md"), makeDoc(pair.id, pair.typ, pair.status, "ready", "No Siblings line needed."))
		if out, code := f.znDir(wt, "check-design", pair.id); code != 0 {
			t.Fatalf("expected check-design %s to pass without Siblings, got %d:\n%s", pair.id, code, out)
		}
		if out, code := f.znDir(wt, "status", pair.id, "prepared"); code != 0 {
			t.Fatalf("expected status %s prepared to pass without Siblings, got %d:\n%s", pair.id, code, out)
		}
	}
}
