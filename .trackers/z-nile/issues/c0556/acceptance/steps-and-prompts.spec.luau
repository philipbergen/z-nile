--!strict
-- c0556 AC1: z-nile/go/internal/dispatch classifies all 13 steps, renamed skill aliases, read-inside
-- and project-skill refusals, script argv, review mode lessons/phase, and generates exact headless prompts
-- matching z-nile/engine/dispatch.luau.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local ACCEPTANCE_GO = [==[
package dispatch_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/dispatch"
)

func TestC0556StepsClassificationAndMetadata(t *testing.T) {
	// Constants
	if dispatch.StepKindModel != "model" || dispatch.StepKindScript != "script" {
		t.Fatalf("unexpected step kinds: %q %q", dispatch.StepKindModel, dispatch.StepKindScript)
	}
	if dispatch.WhereMain != "main" || dispatch.WhereWorktree != "worktree" {
		t.Fatalf("unexpected where constants: %q %q", dispatch.WhereMain, dispatch.WhereWorktree)
	}

	// MovedSkills returns fresh copy with exact renames
	moved := dispatch.MovedSkills()
	wantMoved := map[string]string{"z-ticket": "z-idea", "z-run": "z-code"}
	if !reflect.DeepEqual(moved, wantMoved) {
		t.Fatalf("MovedSkills() = %v, want %v", moved, wantMoved)
	}
	moved["z-ticket"] = "mutated"
	if dispatch.MovedSkills()["z-ticket"] != "z-idea" {
		t.Fatal("MovedSkills() returned shared mutable map")
	}

	// StepKey and SkillName parity (c0436)
	if got := dispatch.StepKey("z-idea"); got != "z-ticket" {
		t.Errorf("StepKey(z-idea) = %q, want z-ticket", got)
	}
	if got := dispatch.StepKey("z-code"); got != "z-run" {
		t.Errorf("StepKey(z-code) = %q, want z-run", got)
	}
	if got := dispatch.StepKey("z-run"); got != "z-run" {
		t.Errorf("StepKey(z-run) = %q, want z-run", got)
	}
	if got := dispatch.StepKey("z-design"); got != "z-design" {
		t.Errorf("StepKey(z-design) = %q, want z-design", got)
	}
	if got := dispatch.SkillName("z-ticket"); got != "z-idea" {
		t.Errorf("SkillName(z-ticket) = %q, want z-idea", got)
	}
	if got := dispatch.SkillName("z-run"); got != "z-code" {
		t.Errorf("SkillName(z-run) = %q, want z-code", got)
	}
	if got := dispatch.SkillName("z-design"); got != "z-design" {
		t.Errorf("SkillName(z-design) = %q, want z-design", got)
	}

	// All 8 script steps and 5 model steps
	scriptSteps := map[string]struct {
		argv  []string
		where string
	}{
		"z-ready":   {[]string{"./zn", "ready", "R0040"}, "main"},
		"z-stop":    {[]string{"./zn", "stop", "R0040"}, "main"},
		"raft-plan": {[]string{"./zn", "raft-plan", "--apply"}, "worktree"},
		"recombine": {[]string{"./zn", "recombine"}, "worktree"},
		"fold":      {[]string{"./zn", "fold"}, "worktree"},
		"release":   {[]string{"./zn", "release", "R0040"}, "worktree"},
		"spend":     {[]string{"./zn", "spend", "R0040"}, "worktree"},
		"zz-stats":  {[]string{"./zn", "metrics"}, "main"},
	}
	for name, want := range scriptSteps {
		if !dispatch.IsStep(name) {
			t.Errorf("IsStep(%q) = false, want true", name)
		}
		st, err := dispatch.LookupStep(name)
		if err != nil {
			t.Fatalf("LookupStep(%q) err: %v", name, err)
		}
		if st.Kind != dispatch.StepKindScript || st.Where != want.where {
			t.Errorf("LookupStep(%q) = %+v, want script/%s", name, st, want.where)
		}
		// Mutating returned Argv must not corrupt package state
		if len(st.Argv) > 0 {
			st.Argv[0] = "corrupted"
		}
		argv, err := dispatch.ScriptArgv(name, "R0040", nil)
		if err != nil {
			t.Fatalf("ScriptArgv(%q) err: %v", name, err)
		}
		if !reflect.DeepEqual(argv, want.argv) {
			t.Errorf("ScriptArgv(%q, R0040) = %v, want %v", name, argv, want.argv)
		}
		if _, err := dispatch.LessonsOf(name, ""); err == nil || !strings.Contains(err.Error(), "takes no model") {
			t.Errorf("LessonsOf(%q) err = %v, want 'takes no model'", name, err)
		}
		if phase, err := dispatch.PhaseOf(name, ""); err != nil || phase != "build" {
			t.Errorf("PhaseOf(%q) = (%q, %v), want (build, nil)", name, phase, err)
		}
	}

	// ScriptArgv appends extra arguments
	argvExtra, err := dispatch.ScriptArgv("fold", "c0010", []string{"R0040", "c0010"})
	if err != nil || !reflect.DeepEqual(argvExtra, []string{"./zn", "fold", "R0040", "c0010"}) {
		t.Fatalf("ScriptArgv(fold, extra) = (%v, %v)", argvExtra, err)
	}

	// All 5 model steps (plus aliases z-idea and z-code)
	modelExpect := []struct {
		name    string
		lessons string
		phase   string
	}{
		{"z-ticket", "design", "capture"},
		{"z-idea", "design", "capture"},
		{"z-design", "design", "prep"},
		{"z-raft", "design", "prep"},
		{"z-run", "build", "deliver"},
		{"z-code", "build", "deliver"},
		{"zz-review", "design", "design-review"},
	}
	for _, tc := range modelExpect {
		if !dispatch.IsStep(tc.name) {
			t.Errorf("IsStep(%q) = false, want true", tc.name)
		}
		st, err := dispatch.LookupStep(tc.name)
		if err != nil || st.Kind != dispatch.StepKindModel {
			t.Fatalf("LookupStep(%q) = (%+v, %v), want model", tc.name, st, err)
		}
		if _, err := dispatch.ScriptArgv(tc.name, "c0010", nil); err == nil || !strings.Contains(err.Error(), "model step") {
			t.Errorf("ScriptArgv(%q) err = %v, want 'model step'", tc.name, err)
		}
		l, err := dispatch.LessonsOf(tc.name, "")
		if err != nil || l != tc.lessons {
			t.Errorf("LessonsOf(%q, '') = (%q, %v), want %q", tc.name, l, err, tc.lessons)
		}
		p, err := dispatch.PhaseOf(tc.name, "")
		if err != nil || p != tc.phase {
			t.Errorf("PhaseOf(%q, '') = (%q, %v), want %q", tc.name, p, err, tc.phase)
		}
	}

	// Review modes (design, raft, final; code/stream/bogus refused per c0458)
	for _, tc := range []struct {
		mode, lessons, phase string
	}{
		{"design", "design", "design-review"},
		{"raft", "design", "design-review"},
		{"final", "build", "code-review"},
	} {
		rm, ok := dispatch.ReviewModeDef(tc.mode)
		if !ok || rm.Lessons != tc.lessons || rm.Phase != tc.phase {
			t.Errorf("ReviewModeDef(%q) = (%+v, %v)", tc.mode, rm, ok)
		}
		l, err := dispatch.LessonsOf("zz-review", tc.mode)
		if err != nil || l != tc.lessons {
			t.Errorf("LessonsOf(zz-review, %q) = (%q, %v)", tc.mode, l, err)
		}
		p, err := dispatch.PhaseOf("zz-review", tc.mode)
		if err != nil || p != tc.phase {
			t.Errorf("PhaseOf(zz-review, %q) = (%q, %v)", tc.mode, p, err)
		}
	}
	for _, gone := range []string{"code", "stream", "bogus"} {
		if _, ok := dispatch.ReviewModeDef(gone); ok {
			t.Errorf("ReviewModeDef(%q) = ok, want false", gone)
		}
		if _, err := dispatch.LessonsOf("zz-review", gone); err == nil || !strings.Contains(err.Error(), "zz-review has no mode "+gone+" (design, raft, final)") {
			t.Errorf("LessonsOf(zz-review, %q) err = %v", gone, err)
		}
		if _, err := dispatch.PhaseOf("zz-review", gone); err == nil || !strings.Contains(err.Error(), "no mode "+gone) {
			t.Errorf("PhaseOf(zz-review, %q) err = %v", gone, err)
		}
	}

	// Read-inside, project-skill, and unknown refusals
	for _, ri := range []string{"zz-rules", "zz-arch", "zz-test", "zz-execute", "z-work"} {
		if !dispatch.IsReadInside(ri) {
			t.Errorf("IsReadInside(%q) = false, want true", ri)
		}
		if dispatch.IsStep(ri) {
			t.Errorf("IsStep(%q) = true, want false", ri)
		}
		if _, err := dispatch.LookupStep(ri); err == nil || err.Error() != ri+" is not a step: it is read inside one" {
			t.Errorf("LookupStep(%q) err = %v", ri, err)
		}
	}
	if _, err := dispatch.LookupStep("pickman-arch"); err == nil || err.Error() != "pickman-arch is a project's skill, read inside a step: it is not a step" {
		t.Errorf("LookupStep(pickman-arch) err = %v", err)
	}
	if _, err := dispatch.LookupStep("z-deploy"); err == nil || err.Error() != "unknown step z-deploy (model steps: z-ticket, z-design, z-raft, z-run, zz-review)" {
		t.Errorf("LookupStep(z-deploy) err = %v", err)
	}

	// Every committed z-nile skill folder is classified (except human-only z-approve)
	repoTop := os.Getenv("C0556_REPO_TOP")
	if repoTop == "" {
		t.Fatal("missing C0556_REPO_TOP")
	}
	entries, err := os.ReadDir(filepath.Join(repoTop, "z-nile", "skills"))
	if err != nil {
		t.Fatalf("ReadDir z-nile/skills: %v", err)
	}
	checked := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(repoTop, "z-nile", "skills", e.Name(), "SKILL.md")); err != nil {
			continue
		}
		checked++
		_, stepErr := dispatch.LookupStep(e.Name())
		if stepErr != nil && e.Name() != "z-approve" && !dispatch.IsReadInside(e.Name()) {
			t.Errorf("unclassified z-nile skill %q: %v", e.Name(), stepErr)
		}
	}
	if checked < 10 {
		t.Fatalf("expected >=10 z-nile skills, checked %d", checked)
	}
}

func TestC0556PromptsParity(t *testing.T) {
	// CodeChecks returns fresh 14-element slice
	checks := dispatch.CodeChecks()
	if len(checks) != 14 || checks[0] != "Correctness" || checks[13] != "Mutants" {
		t.Fatalf("CodeChecks() = %v", checks)
	}
	checks[0] = "mutated"
	if dispatch.CodeChecks()[0] != "Correctness" {
		t.Fatal("CodeChecks() returned shared mutable slice")
	}

	// z-design prompt: names skill file, pastes no skill prose, names lessons/worktree/questions/open-human/guards
	pDesign := dispatch.Prompt(dispatch.PromptInput{
		Step:      "z-design",
		ID:        "c0010",
		SkillPath: "z-nile/skills/z-design/SKILL.md",
		Worktree:  "/w/.worktree/prep-x",
		StateDir:  "/w/.cache/dispatch/c0010",
	})
	for _, want := range []string{
		"You are running the z-nile step z-design for c0010, headless and unattended, under ./zn dispatch.",
		"Read `z-nile/skills/z-design/SKILL.md` and follow it for c0010.",
		"Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.",
		"Work only in `/w/.worktree/prep-x`: it is your working directory. Never edit the main checkout.",
		"`/w/.cache/dispatch/c0010/questions.md`",
		"`## Open to the human`",
		"Never merge a pull request and never push to main yourself: the dispatcher merges at its gates, and `git` and `gh` refuse.",
		"Do not pass --time or --tokens. The dispatcher records this session's wall, CPU, tokens and model.",
	} {
		if !strings.Contains(pDesign, want) {
			t.Errorf("z-design prompt missing %q:\n%s", want, pDesign)
		}
	}
	if !strings.HasSuffix(pDesign, "\n") {
		t.Error("prompt must end with trailing newline")
	}
	if strings.Contains(pDesign, "lessons --when design --full") || strings.Contains(pDesign, "The goal is an issue") {
		t.Error("z-design prompt must not paste skill text or legacy --when --full")
	}

	// z-ticket prompt with and without project
	pTicketProj := dispatch.Prompt(dispatch.PromptInput{
		Step:        "z-ticket",
		ID:          "",
		SkillPath:   "z-nile/skills/z-idea/SKILL.md",
		Worktree:    "/w/.worktree/cap",
		StateDir:    "/w/.cache/dispatch/new",
		Description: "add telemetry",
		Project:     "z-nile",
	})
	if !strings.Contains(pTicketProj, "You are running the z-nile step z-ticket, headless and unattended") {
		t.Errorf("z-ticket empty-id header wrong:\n%s", pTicketProj)
	}
	if !strings.Contains(pTicketProj, "capture this as one issue in the z-nile project: \"add telemetry\".") {
		t.Errorf("z-ticket with project wrong:\n%s", pTicketProj)
	}
	pTicketNoProj := dispatch.Prompt(dispatch.PromptInput{
		Step:        "z-ticket",
		SkillPath:   "z-nile/skills/z-idea/SKILL.md",
		Worktree:    "/w",
		StateDir:    "/s",
		Description: "fix bug",
	})
	if !strings.Contains(pTicketNoProj, "capture this as one issue: \"fix bug\".") {
		t.Errorf("z-ticket without project wrong:\n%s", pTicketNoProj)
	}

	// z-run prompt with explicit PromptPath and fallback `./zn prompt <id> --path`
	pRun := dispatch.Prompt(dispatch.PromptInput{
		Step:       "z-run",
		ID:         "R0040",
		SkillPath:  "z-nile/skills/z-code/SKILL.md",
		Worktree:   "/w/.worktree/R0040",
		StateDir:   "/w/.cache/dispatch/R0040",
		PromptPath: "/w/.trackers/z-nile/rafts/active/R0040/prompt.md",
	})
	if !strings.Contains(pRun, "`/w/.trackers/z-nile/rafts/active/R0040/prompt.md`; read the whole file first.") {
		t.Errorf("z-run explicit promptPath wrong:\n%s", pRun)
	}
	pRunDefault := dispatch.Prompt(dispatch.PromptInput{
		Step:      "z-run",
		ID:        "R0040",
		SkillPath: "z-nile/skills/z-code/SKILL.md",
		Worktree:  "/w",
		StateDir:  "/s",
	})
	if !strings.Contains(pRunDefault, "`./zn prompt R0040 --path`; read the whole file first.") {
		t.Errorf("z-run default promptPath wrong:\n%s", pRunDefault)
	}

	// zz-review final mode: trace.md, FinalBrief, LapsedNote, checkReview, and round 2 LaterRule
	pFinal := dispatch.Prompt(dispatch.PromptInput{
		Step:      "zz-review",
		ID:        "R0304",
		Mode:      "final",
		SkillPath: "z-nile/skills/zz-review/SKILL.md",
		Worktree:  "/w/.worktree/R0304",
		StateDir:  "/w/.cache/dispatch/R0304",
		Round:     2,
		Light:     true, // ignored per c0458
		Lapsed:    "diff exceeds 40 lines",
	})
	for _, want := range []string{
		"in final mode. The skeleton is already committed as `trace.md`.",
		"verify with `./zn trace R0304 --check`: a stale line names a commit that came after the table.",
		"This final review is the raft's one adversarial review: no per-layer code review is run.",
		"Correctness, Sequestration, Weak tests, Design adherence, Architecture rules, Performance, Judged criteria, Repository safety, Everything in the first round, Lessons, ruling line, Bounded commands, Overrides, Mutants",
		"./zn model final-review --for R0304 names it",
		"This raft was readied as light (./zn ready <issue> on an easy ticket) and is not light at its tip: diff exceeds 40 lines.",
		"Before you end, run `./zn lessons --check-review /w/.cache/dispatch/R0304/review.md` and fix every problem it names.",
		"This is round 2, not round 1. Round 1 reviewed everything: this round only checks the answers. Read final-review-001.md and final-refute-001.md;",
	} {
		if !strings.Contains(pFinal, want) {
			t.Errorf("zz-review final prompt missing %q:\n%s", want, pFinal)
		}
	}

	// zz-review design mode round 3 vs round 1 vs raft mode (no laterRule on raft or round 1)
	pDesignR3 := dispatch.Prompt(dispatch.PromptInput{
		Step:      "zz-review",
		ID:        "c0010",
		Mode:      "",
		SkillPath: "z-nile/skills/zz-review/SKILL.md",
		Worktree:  "/w",
		StateDir:  "/s",
		Round:     3,
	})
	if !strings.Contains(pDesignR3, "in design mode.") || !strings.Contains(pDesignR3, "This is round 3, not round 1. Round 1 reviewed everything") || !strings.Contains(pDesignR3, "Read design-review-002.md and design-refute-002.md;") {
		t.Errorf("zz-review design round 3 wrong:\n%s", pDesignR3)
	}
	if strings.Contains(pDesignR3, "The skeleton is already committed") {
		t.Error("design review must not include final trace.md sentence")
	}
	pRaftR2 := dispatch.Prompt(dispatch.PromptInput{
		Step:      "zz-review",
		ID:        "R0095",
		Mode:      "raft",
		SkillPath: "z-nile/skills/zz-review/SKILL.md",
		Worktree:  "/w",
		StateDir:  "/s",
		Round:     2,
	})
	if !strings.Contains(pRaftR2, "in raft mode.") || strings.Contains(pRaftR2, "This is round 2") {
		t.Errorf("zz-review raft mode should not emit laterRule:\n%s", pRaftR2)
	}
}
]==]

return t.spec("c0556 AC1 Go internal/dispatch steps classification and prompt generation", function(it)
	it(
		"classifies all steps, aliases, refusals, review modes, and generates exact headless prompts matching dispatch.luau",
		function()
			local top = checkout()
			local pkgSrc = `{top}/z-nile/go/internal/dispatch`
			t.expect(fs.isDir(pkgSrc)).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0556-steps-prompts`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			env.C0556_REPO_TOP = top
			fs.writeFile(`{godir}/internal/dispatch/c0556_steps_prompts_test.go`, ACCEPTANCE_GO)
			local res = runGoTest(godir, env, {
				"-v",
				"-count=1",
				"-run",
				"^TestC0556(StepsClassificationAndMetadata|PromptsParity)$",
				"./internal/dispatch",
			})
			if not res.ok then
				error(`AC1 acceptance tests failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(
				string.find(res.stdout, "--- PASS: TestC0556StepsClassificationAndMetadata ", 1, true) ~= nil
			)
				.toBe(true)
			t.expect(string.find(res.stdout, "--- PASS: TestC0556PromptsParity ", 1, true) ~= nil).toBe(true)
		end
	)
end)
