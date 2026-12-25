package dispatch

import (
	"reflect"
	"strings"
	"testing"
)

func pr(number int, change func(*PR)) *PR {
	p := PR{Number: number, State: "OPEN", Green: true, Mergeable: true, Head: "abc"}
	if change != nil {
		change(&p)
	}
	return &p
}

// Each row is one state of an item and what the chain does next. Rows with a Last hold what only a moved item may do.
func TestNextAction(t *testing.T) {
	t.Parallel()
	issue := func(change func(*Facts)) Facts {
		f := Facts{ID: "c0010", Kind: "issue", Where: "backlog", Status: "new", AutoMerge: []string{GatePrep, GateRaft}}
		change(&f)
		return f
	}
	raft := func(change func(*Facts)) Facts {
		f := Facts{ID: "R0010", Kind: "raft", Where: "active", Status: "active", AutoMerge: []string{GatePrep, GateRaft}}
		change(&f)
		return f
	}
	prepared := func(f *Facts) { f.Status, f.Design = "prepared", "ready" }
	rows := []struct {
		name  string
		facts Facts
		want  Action // Why holds a part of the reason
	}{
		{"new issue", issue(func(*Facts) {}), Action{Kind: ActionKindStep, Step: "z-design", Target: "c0010"}},
		{"unknown item", Facts{ID: "c0010", Kind: "none"}, Action{Kind: ActionKindStop, Code: ExitFailure, Why: "is not on origin/main"}},
		{"new text", Facts{Kind: "none", Description: "words"}, Action{Kind: ActionKindStep, Step: "z-ticket"}},
		{"done issue", issue(func(f *Facts) { f.Where = "done" }), Action{Kind: ActionKindStop, Code: ExitDone, Why: "c0010 is done"}},
		{"closed issue", issue(func(f *Facts) { f.Status = "closed" }), Action{Kind: ActionKindStop, Code: ExitDone, Why: "won't do"}},
		{"another terminal's", issue(func(f *Facts) { f.Status = "preparing" }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "another terminal"}},
		{"own claim goes on", issue(func(f *Facts) { f.Status, f.OwnClaim = "preparing", true }), Action{Kind: ActionKindStep, Step: "z-design", Target: "c0010"}},
		{"prep merges", issue(func(f *Facts) { f.PR = pr(7, nil) }), Action{Kind: ActionKindMerge, Gate: GatePrep, PR: 7, Target: "c0010", Head: "abc"}},
		{"prep red", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.Green = false }) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "green CI"}},
		{"prep draft", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.Draft = true }) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "is a draft"}},
		{"prep conflict", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.Mergeable = false }) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "not mergeable"}},
		{"prep not its to merge", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.Judged = "it changes zn" }) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "waits for a human: it changes zn"}},
		{"prep headless", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.Head = "" }) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "head commit is unknown"}},
		{"prep left to a person", issue(func(f *Facts) { f.PR, f.AutoMerge = pr(7, nil), nil }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GatePrep, PR: 7, Why: "auto_merge"}},
		{"prep closed", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.State = "CLOSED" }) }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "closed without merging"}},
		{"prep merged unseen", issue(func(f *Facts) { f.PR = pr(7, func(p *PR) { p.State = "MERGED" }) }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "./zn sync"}},
		{"prepared alone", issue(prepared), Action{Kind: ActionKindStep, Step: "raft-plan", Target: "c0010"}},
		{"prepared without a design", issue(func(f *Facts) { f.Status = "prepared" }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "nothing to run"}},
		{"rafted here", issue(func(f *Facts) { prepared(f); f.LocalRaft = "R0010" }), Action{Kind: ActionKindStep, Step: "z-raft", Target: "R0010"}},
		{"rafted, no PR", issue(func(f *Facts) { prepared(f); f.LocalRaft, f.Last = "R0010", &LastStep{"z-raft", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "rafting PR is not open"}},
		{"rafting merges", issue(func(f *Facts) { prepared(f); f.PR = pr(8, nil) }), Action{Kind: ActionKindMerge, Gate: GateRaft, PR: 8, Target: "c0010", Head: "abc"}},
		{"follows its raft", issue(func(f *Facts) { prepared(f); f.Raft = "R0010" }), Action{Kind: ActionKindStep, Step: StepFollow, Target: "R0010"}},
		{"follows its active raft", issue(func(f *Facts) { f.Where, f.Status, f.Raft = "active", "active", "R0010" }), Action{Kind: ActionKindStep, Step: StepFollow, Target: "R0010"}},
		{"its own old claim on a prepared issue", issue(func(f *Facts) { prepared(f); f.OwnClaim = true }), Action{Kind: ActionKindStep, Step: "raft-plan", Target: "c0010"}},
		{"standalone after raft-plan falls through to z-ready", issue(func(f *Facts) { prepared(f); f.Last = &LastStep{"raft-plan", OutcomeOK} }), Action{Kind: ActionKindStep, Step: "z-ready", Target: "c0010"}},
		{"designed, not prepared", issue(func(f *Facts) { f.Status, f.Design = "blocked", "ready" }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "c0010 is blocked with design: ready"}},
		{"planned, then rafted", issue(func(f *Facts) { prepared(f); f.LocalRaft, f.Last = "R0010", &LastStep{"raft-plan", OutcomeOK} }), Action{Kind: ActionKindStep, Step: "z-raft", Target: "R0010"}},
		{"an active raft is not readied again", raft(func(f *Facts) { f.Status = "prepared" }), Action{Kind: ActionKindStep, Step: "z-run", Target: "R0010"}},
		{"raft whose PR is not open", raft(func(f *Facts) { f.PR = pr(9, func(p *PR) { p.State = "CLOSED" }) }), Action{Kind: ActionKindStep, Step: "z-run", Target: "R0010"}},
		{"a merge check that failed", raft(func(f *Facts) { f.Last = &LastStep{StepMergeCheck, "failed"} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "ended failed"}},
		{"raft to ready", raft(func(f *Facts) { f.Where, f.Status = "backlog", "prepared" }), Action{Kind: ActionKindStep, Step: "z-ready", Target: "R0010"}},
		{"raft not prepared", raft(func(f *Facts) { f.Where, f.Status = "backlog", "new" }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "z-raft prepares it first"}},
		{"raft runs", raft(func(*Facts) {}), Action{Kind: ActionKindStep, Step: "z-run", Target: "R0010"}},
		{"raft's draft runs on", raft(func(f *Facts) { f.PR = pr(9, func(p *PR) { p.Draft = true }) }), Action{Kind: ActionKindStep, Step: "z-run", Target: "R0010"}},
		{"implementation is a person's", raft(func(f *Facts) { f.PR = pr(9, nil) }), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GateRun, PR: 9, Outcome: OutcomeAwaitingLand, Why: "a human's to land (auto_merge does not name run)"}},
		{"implementation lands under auto_merge run", raft(func(f *Facts) { f.PR = pr(9, nil); f.AutoMerge = append(f.AutoMerge, GateRun) }), Action{Kind: ActionKindMerge, Gate: GateRun, PR: 9, Target: "R0010", Head: "abc"}},
		{"a draft top layer after z-code lands under run", raft(func(f *Facts) {
			f.PR, f.Last = pr(9, func(p *PR) { p.Draft = true }), &LastStep{"z-run", OutcomeOK}
			f.AutoMerge = append(f.AutoMerge, GateRun)
		}), Action{Kind: ActionKindMerge, Gate: GateRun, PR: 9, Target: "R0010", Head: "abc"}},
		{"a draft top layer after z-code without run is a person's", raft(func(f *Facts) {
			f.PR, f.Last = pr(9, func(p *PR) { p.Draft = true }), &LastStep{"z-run", OutcomeOK}
		}), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GateRun, PR: 9, Outcome: OutcomeAwaitingLand, Why: "a human's to land"}},
		{"a draft top layer before z-code gets z-code", raft(func(f *Facts) {
			f.PR = pr(9, func(p *PR) { p.Draft = true })
			f.AutoMerge = append(f.AutoMerge, GateRun)
		}), Action{Kind: ActionKindStep, Step: "z-run", Target: "R0010"}},
		{"a red run PR stops under run", raft(func(f *Facts) {
			f.PR = pr(9, func(p *PR) { p.Green = false })
			f.AutoMerge = append(f.AutoMerge, GateRun)
		}), Action{Kind: ActionKindStop, Code: ExitGate, Gate: GateRun, PR: 9, Why: "waits for green CI"}},
		{"done raft flushes", raft(func(f *Facts) { f.Where = "done" }), Action{Kind: ActionKindStop, Step: StepFlush, Code: ExitDone, Why: "R0010 is done"}},
		{"questions first", raft(func(f *Facts) { f.Questions, f.Where = true, "done" }), Action{Kind: ActionKindStop, Code: ExitUser, Why: "questions.md"}},
		{"questions before a tripwire", raft(func(f *Facts) { f.Questions, f.Last = true, &LastStep{"z-run", OutcomeTripwire} }), Action{Kind: ActionKindStop, Code: ExitUser, Why: "questions.md"}},
		{"open findings before a tripwire", raft(func(f *Facts) { f.OpenHuman, f.Last = []string{"F1"}, &LastStep{"z-run", OutcomeTripwire} }), Action{Kind: ActionKindStop, Code: ExitUser, Why: "F1"}},
		{"open findings", raft(func(f *Facts) { f.OpenHuman = []string{"F1", "F2"} }), Action{Kind: ActionKindStop, Code: ExitUser, Why: "F1, F2"}},
		{"failed step", raft(func(f *Facts) { f.Last = &LastStep{"z-run", "stall"} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "z-run ended stall"}},
		{"tripwire", raft(func(f *Facts) { f.Last = &LastStep{"z-run", OutcomeTripwire} }), Action{Kind: ActionKindStop, Code: ExitTripwire, Why: "z-run tripped the wire"}},
		{"merge tripwire", raft(func(f *Facts) { f.Last = &LastStep{StepMergeCheck, OutcomeTripwire} }), Action{Kind: ActionKindStop, Code: ExitTripwire, Why: "a gate merge"}},
		{"paused-main", raft(func(f *Facts) { f.Last = &LastStep{"z-run", OutcomePausedMain} }), Action{Kind: ActionKindStop, Code: ExitPaused, Why: "unverified external commit"}},
		{"paused-main blocks staged gate", issue(func(f *Facts) {
			f.StagedGate, f.StagedID, f.Last = GatePrep, "c0010", &LastStep{"z-design", OutcomePausedMain}
		}), Action{Kind: ActionKindStop, Code: ExitPaused, Why: "unverified external commit"}},
		{"network", raft(func(f *Facts) { f.Last = &LastStep{"z-run", OutcomeNetwork} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "transient network error"}},
		{"network blocks staged gate", issue(func(f *Facts) {
			f.StagedGate, f.StagedID, f.Last = GatePrep, "c0010", &LastStep{"z-design", OutcomeNetwork}
		}), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "transient network error"}},
		{"unharvested", raft(func(f *Facts) { f.Last, f.Uncovered = &LastStep{"z-run", OutcomeOK}, []string{"final-review-001 F1"} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "unharvested findings (final-review-001 F1)"}},
		{"unharvested before a script step", raft(func(f *Facts) {
			f.Last, f.Uncovered, f.Where, f.Status = &LastStep{"release", OutcomeOK}, []string{"F1"}, "backlog", "prepared"
		}), Action{Kind: ActionKindStep, Step: "z-ready", Target: "R0010"}},
		{"design claimed nothing", issue(func(f *Facts) { f.Last = &LastStep{"z-design", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "it claimed nothing"}},
		{"design opened no PR", issue(func(f *Facts) { f.Status, f.OwnClaim, f.Last = "preparing", true, &LastStep{"z-design", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "without opening"}},
		{"ready moved no raft", raft(func(f *Facts) { f.Where, f.Status, f.Last = "backlog", "prepared", &LastStep{"z-ready", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "is not active"}},
		{"ready made no raft", issue(func(f *Facts) { prepared(f); f.Last = &LastStep{"z-ready", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "has no raft"}},
		{"run left no pull request", raft(func(f *Facts) { f.Last = &LastStep{"z-run", OutcomeOK} }), Action{Kind: ActionKindStop, Code: ExitFailure, Why: "has no open pull request"}},
	}
	for _, row := range rows {
		got := Next(row.facts)
		if !strings.Contains(got.Why, row.want.Why) || (row.want.Why == "") != (got.Why == "") {
			t.Errorf("%s: why %q does not hold %q", row.name, got.Why, row.want.Why)
		}
		got.Why, row.want.Why = "", ""
		if got != row.want {
			t.Errorf("%s: got %+v, want %+v", row.name, got, row.want)
		}
	}
}

func TestPrompt(t *testing.T) {
	t.Parallel()
	base := PromptInput{ID: "R0010", SkillPath: "s.md", Worktree: "/w", StateDir: "/s"}
	with := func(change func(*PromptInput)) string {
		in := base
		change(&in)
		return Prompt(in)
	}
	rows := []struct {
		name string
		text string
		has  []string
		not  []string
	}{
		{"a capture", with(func(in *PromptInput) { in.Step, in.ID, in.Description, in.Project = "z-ticket", "", "fix it", "snake" }),
			[]string{"step z-ticket, headless", `one issue in the snake project: "fix it".`, "`/s/questions.md`", "working directory",
				"Missing credentials, `REPOSITORY CHANGED` tripwires, and red `main` stop immediately.", "enumerate 2 to 3 concrete alternatives with plain-English trade-offs and a recommendation",
				"(including those 2 to 3 concrete alternatives, plain-English trade-offs, and your recommendation for non-credential, non-tripwire blocks)"}, []string{"for R0010"}},
		{"a run", with(func(in *PromptInput) { in.Step, in.PromptPath = "z-run", "/r/prompt.md" }), []string{"for R0010, headless", "`/r/prompt.md`"}, []string{"--path"}},
		{"a run with no prompt path", with(func(in *PromptInput) { in.Step = "z-run" }), []string{"`/s/prompt.md`"}, []string{"--path"}},
		{"a design", with(func(in *PromptInput) { in.Step = "z-design" }), []string{"Read `s.md` and follow it for R0010."}, nil},
		{"a first review", with(func(in *PromptInput) { in.Step, in.Round = review, 1 }), []string{"in design mode", "lessons --check-review /s/review.md"}, []string{"This is round"}},
		{"a later review", with(func(in *PromptInput) { in.Step, in.Mode, in.Round = review, "final", 2 }),
			[]string{"final mode", "This is round 2", "final-review-001.md and final-refute-001.md", FinalBrief("R0010")}, []string{"readied as light"}},
		{"a lapsed light raft", with(func(in *PromptInput) { in.Step, in.Mode, in.Lapsed = review, "final", "it grew" }), []string{LapsedNote("it grew")}, nil},
		{"a raft review", with(func(in *PromptInput) { in.Step, in.Mode, in.Round = review, "raft", 2 }), []string{"in raft mode"}, []string{"This is round"}},
	}
	for _, row := range rows {
		for _, want := range row.has {
			if !strings.Contains(row.text, want) {
				t.Errorf("%s: the prompt does not hold %q:\n%s", row.name, want, row.text)
			}
		}
		for _, unwanted := range row.not {
			if strings.Contains(row.text, unwanted) {
				t.Errorf("%s: the prompt holds %q", row.name, unwanted)
			}
		}
	}
	if checks := CodeChecks(); !strings.Contains(FinalBrief("R0010"), "("+strings.Join(checks, ", ")+")") {
		t.Error("the final brief does not name every check")
	}
}

func TestSteps(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ name, want string }{
		{"zz-rules", "read inside one"}, {"pickman-arch", "a project's skill"}, {"deploy", "unknown step deploy"},
	} {
		if _, err := LookupStep(row.name); err == nil || !strings.Contains(err.Error(), row.want) {
			t.Errorf("LookupStep(%s) = %v, want %q", row.name, err, row.want)
		}
	}
	if _, err := ScriptArgv("z-run", "R0010", nil); err == nil {
		t.Error("a model step has no command")
	}
	if _, err := PhaseOf(review, "bogus"); err == nil || !strings.Contains(err.Error(), "no mode bogus") {
		t.Errorf("an unknown mode: %v", err)
	}
	if phase, err := PhaseOf(review, "code"); err != nil || phase != "code-review" {
		t.Errorf("code mode phase = (%q, %v), want (\"code-review\", nil)", phase, err)
	}
	if lessons, _ := LessonsOf("z-code", ""); lessons != "build" {
		t.Errorf("z-code reads the %s lessons", lessons)
	}
}

// A step that ended ok and moved nothing is told so only while every part of the reason holds.
func TestMovedNothing(t *testing.T) {
	t.Parallel()
	rows := []struct {
		done, why string
		facts     Facts
		moved     map[string]func(*Facts) // one part changed: the step did move the item, or the reason is not about it
	}{
		{"z-design", "claimed nothing", Facts{Kind: "issue", Status: "new"}, map[string]func(*Facts){
			"a raft": func(f *Facts) { f.Kind = "raft" }, "claimed": func(f *Facts) { f.Status = "prepared" }}},
		{"z-design", "without opening", Facts{Kind: "issue", Status: "preparing"}, map[string]func(*Facts){
			"a raft": func(f *Facts) { f.Kind = "raft" }, "prepared": func(f *Facts) { f.Status = "prepared" }, "a PR": func(f *Facts) { f.PR = pr(7, nil) }}},
		{"z-ready", "is not active", Facts{Kind: "raft", Where: "backlog"}, map[string]func(*Facts){"active": func(f *Facts) { f.Where = "active" }}},
		{"z-ready", "has no raft", Facts{Kind: "issue"}, map[string]func(*Facts){"a raft": func(f *Facts) { f.Kind = "raft" }, "in one": func(f *Facts) { f.Raft = "R0010" }}},
		{"z-run", "has no open pull request", Facts{Kind: "raft", Where: "active"}, map[string]func(*Facts){
			"an issue": func(f *Facts) { f.Kind = "issue" }, "done": func(f *Facts) { f.Where = "done" }, "an open PR": func(f *Facts) { f.PR = pr(9, nil) },
			"an open draft": func(f *Facts) { f.PR = pr(9, func(p *PR) { p.Draft = true }) }}},
		{"z-run", "has no open pull request", Facts{Kind: "raft", Where: "active", PR: &PR{State: "CLOSED"}}, nil},
	}
	for _, row := range rows {
		if got := movedNothing(row.facts, row.done); !strings.Contains(got, row.why) {
			t.Errorf("%s: %q does not hold %q", row.done, got, row.why)
		}
		if got := movedNothing(row.facts, "another step"); got != "" {
			t.Errorf("%s: another step is told %q", row.done, got)
		}
		for name, change := range row.moved {
			facts := row.facts
			change(&facts)
			if got := movedNothing(facts, row.done); got != "" {
				t.Errorf("%s, %s: %q", row.done, name, got)
			}
		}
	}
	if got := movedNothing(Facts{Kind: "issue", Status: "prepared", Design: "ready"}, "raft-plan"); got != "" {
		t.Errorf("raft-plan with empty LocalRaft should fall through to z-ready, got %q", got)
	}
}

func TestCheckPRMerged(t *testing.T) {
	t.Parallel()
	const merged = `[{"merged_at":"2026-01-01T00:00:00Z","merge_commit_sha":"abc","base":{"ref":"main"}}]`
	asked := []string{}
	answers := func(bodies ...string) func(string) (string, bool) {
		asked = nil
		return func(endpoint string) (string, bool) {
			body := bodies[len(asked)]
			asked = append(asked, endpoint)
			return body, body != ""
		}
	}
	if !CheckPRMerged("abc", answers(merged)) || len(asked) != 1 {
		t.Errorf("the commit's own list answers alone: asked %v", asked)
	}
	if !CheckPRMerged("abc", answers("[]", merged)) || asked[1] != PRMergedPullsEndpoint {
		t.Errorf("a lagging index falls back to the pull requests: asked %v", asked)
	}
	for _, bodies := range [][]string{{"", ""}, {"[]", "{"}, {strings.Replace(merged, "main", "other", 1), "[]"}, {strings.Replace(merged, "abc", "abd", 1), "[]"}, {strings.Replace(merged, `"2026-01-01T00:00:00Z"`, "null", 1), "[]"}} {
		if CheckPRMerged("abc", answers(bodies...)) {
			t.Errorf("%v confirms nothing", bodies)
		}
	}
	if CheckPRMerged("abc", func(string) (string, bool) { return merged, false }) {
		t.Error("a request that failed confirms nothing, whatever it printed")
	}
	if CheckPRMerged("", answers()) {
		t.Error("no commit, no merge")
	}
}

func TestPlanFiling(t *testing.T) {
	t.Parallel()
	const record = "\nGrouped: [c0001@aa, c0002@bb]\n"
	rows := []struct {
		name string
		in   FilingInput
		want Filing
	}{
		{"first", FilingInput{}, Filing{Number: 1}},
		{"one round only", FilingInput{Reviews: map[string]string{"p-001.md": ""}}, Filing{Refusal: "d already has p-001.md: one round, then the author answers it; there is no second round"}},
		{"the rule's round", FilingInput{Step: &RoundStep{Kind: "file", Number: 3}}, Filing{Number: 3}},
		{"unanswered", FilingInput{Step: &RoundStep{Kind: "answer", Number: 1, Max: 3}}, Filing{Refusal: "d/p-001.md is not answered: answer every finding in its refute file before round 2"}},
		{"unanswered last", FilingInput{Step: &RoundStep{Kind: "answer", Number: 3, Max: 3}}, Filing{Refusal: "d/p-003.md is not answered: it is round 3 of 3, the last; what stays open goes to the human"}},
		{"settled", FilingInput{Step: &RoundStep{Kind: "settled", Number: 2, Max: 3}}, Filing{Refusal: "d/p-002.md settled the review (approve, or answered at round 2 of 3): there is no further round"}},
		{"malformed", FilingInput{Step: &RoundStep{Kind: "malformed", Reason: "p-001.md: no verdict"}}, Filing{Refusal: "d/p-001.md: no verdict"}},
		{"raft's next record", FilingInput{Mode: "raft", Grouped: "[c0001@cc]", Reviews: map[string]string{"p-001.md": record}}, Filing{Number: 2}},
		{"raft's malformed record", FilingInput{Mode: "raft", Grouped: "[x]"}, Filing{Refusal: "R0010: grouped: entry is not <id>@<hash>: x: fix it before a review runs"}},
	}
	for _, row := range rows {
		row.in.Dir, row.in.Prefix, row.in.RaftID = "d", "p-", "R0010"
		if got := PlanFiling(row.in); !reflect.DeepEqual(got, row.want) {
			t.Errorf("%s: got %+v, want %+v", row.name, got, row.want)
		}
	}
	covered := FilingInput{Mode: "raft", Dir: "d", Prefix: "design-review-", RaftID: "R0010", Grouped: "[c0001@aa]", Reviews: map[string]string{"design-review-001.md": record}}
	if got := PlanFiling(covered); !strings.Contains(got.Refusal, "one review per record") {
		t.Errorf("a covered record is refused: %+v", got)
	}
}

func TestReports(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		id, phase, state string
		members          bool
		want             string
	}{
		{"c0010", "prep", "backlog", false, "written by the next run of c0010"},
		{"R0010", "deliver", "done", true, "written by the next run of R0010"},
		{"R0010", "deliver", "done", false, "never written: R0010's row was recorded before"},
		{"c0010", "prep", "", false, "never written while"},
		{"R0010", "deliver", "active", true, "written once R0010 is done"},
		{"c0010", "prep", "done", false, "a prep row waits for backlog"},
	} {
		if got := PendingFate(row.id, row.phase, row.state, row.members); !strings.Contains(got, row.want) {
			t.Errorf("PendingFate(%s, %s, %q) = %q", row.id, row.phase, row.state, got)
		}
	}
	spec := ModelSpec{CLI: "claude", Runtime: "api", Model: "m", Effort: "high", MaxTokens: 5, MaxMinutes: 2}
	if got := Describe(&spec, ""); got[0] != "cli=claude runtime=api model=m-high max_tokens=5 max_minutes=2" {
		t.Errorf("Describe = %q", got)
	}
	text := strings.Repeat("a\n\n", 10)
	if got := TrailReport(text, 7, true); len(got) != 10 || got[0] != "trail: 10 lines, last 8" || got[9] != "tokens: 7 running" {
		t.Errorf("TrailReport = %q", got)
	}
}

func TestAwaitingOutcomesAndMovedNothing(t *testing.T) {
	t.Parallel()
	if !IsAwaitingOutcome(OutcomeAwaitingApproval) || !IsAwaitingOutcome(OutcomeAwaitingLand) {
		t.Fatal("IsAwaitingOutcome must accept both awaiting constants")
	}
	for _, bad := range []string{"", OutcomeOK, OutcomeTripwire, "failed", "running"} {
		if IsAwaitingOutcome(bad) {
			t.Errorf("IsAwaitingOutcome(%q) = true, want false", bad)
		}
	}
	if got := AwaitingApprovalDetail("R0010", []string{"c0011 (no approval)", "c0012"}); !strings.Contains(got, "c0011, c0012") || !strings.Contains(got, "./zn approve c0011 c0012") || !strings.Contains(got, "./zn done R0010") {
		t.Errorf("AwaitingApprovalDetail = %q", got)
	}
	if got := AwaitingLandDetail("R0010", 42); !strings.Contains(got, "PR #42") || !strings.Contains(got, "./zn done R0010") {
		t.Errorf("AwaitingLandDetail(42) = %q", got)
	}
	if got := AwaitingLandDetail("R0010", 0); strings.Contains(got, "PR #") || !strings.Contains(got, "./zn done R0010") {
		t.Errorf("AwaitingLandDetail(0) = %q", got)
	}

	// F2: z-run ended ok with PR == nil on a ReadyToFinish raft.
	cases := []struct {
		name      string
		autoMerge []string
		unapp     []string
		wantCode  int
		wantOut   string
	}{
		{"unapproved awaits approval", []string{GateRun}, []string{"c0010 (no approval)"}, ExitGate, OutcomeAwaitingApproval},
		{"approved without auto_merge run awaits land", nil, nil, ExitGate, OutcomeAwaitingLand},
		{"approved with auto_merge run and nil PR fails to prevent loop", []string{GateRun}, nil, ExitFailure, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Next(Facts{
				ID: "R0010", Kind: "raft", Where: "active", Status: "active",
				AutoMerge: tc.autoMerge, ReadyToFinish: true, Unapproved: tc.unapp,
				Last: &LastStep{Step: "z-run", Outcome: OutcomeOK},
			})
			if got.Kind != ActionKindStop || got.Code != tc.wantCode || got.Outcome != tc.wantOut {
				t.Errorf("Next() = %+v, want stop code=%d outcome=%q", got, tc.wantCode, tc.wantOut)
			}
		})
	}

	// Prompt keeps the awaiting sentence strictly inside c0633's single-line masked span.
	p := Prompt(PromptInput{Step: "z-run", ID: "R0010", SkillPath: "z-nile/skills/z-code/SKILL.md", Worktree: "/w", StateDir: "/s"})
	i, j := strings.Index(p, "When a decision still needs the user"), strings.Index(p, "A review that leaves a refutation")
	if i < 0 || j <= i {
		t.Fatalf("c0633 anchors missing: from=%d to=%d", i, j)
	}
	span := p[i:j]
	if strings.Contains(span, "\n") || !strings.Contains(span, "awaiting-approval") || !strings.Contains(span, "awaiting-land") {
		t.Errorf("invalid prompt span: %q", span)
	}
}

func TestFinalPromptTraceFileAndMarked(t *testing.T) {
	t.Parallel()
	marked := Prompt(PromptInput{Step: "zz-review", Mode: "final", ID: "R0010", Marked: true, Through: "c0010", SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(marked, "--through c0010 --check --file /s/trace.md") || !strings.Contains(marked, "`trace-NNN.md`") {
		t.Errorf("marked final prompt unexpected: %q", marked)
	}
	unmarked := Prompt(PromptInput{Step: "zz-review", Mode: "final", ID: "R0010", Marked: false, SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(unmarked, "--check --file /s/trace.md") || !strings.Contains(unmarked, "`trace.md`") || strings.Contains(unmarked, "trace-NNN.md") {
		t.Errorf("unmarked final prompt unexpected: %q", unmarked)
	}
	// Landing 2 round 1 (Round: 2, MinRound: 2) must omit LaterRule.
	l2r1 := Prompt(PromptInput{Step: "zz-review", Mode: "final", ID: "R0010", Marked: true, Round: 2, MinRound: 2, SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if strings.Contains(l2r1, "not round 1") || strings.Contains(l2r1, "final-review-001.md") || strings.Contains(l2r1, "Round 1 reviewed everything") {
		t.Errorf("landing 2 round 1 must omit LaterRule: %q", l2r1)
	}
	// Landing 2 round 2 (Round: 3, MinRound: 2) prints relative round 2 and names round 002 files.
	l2r2 := Prompt(PromptInput{Step: "zz-review", Mode: "final", ID: "R0010", Marked: true, Round: 3, MinRound: 2, SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(l2r2, "This is round 2, not round 1.") || !strings.Contains(l2r2, "final-review-002.md") || !strings.Contains(l2r2, "final-refute-002.md") {
		t.Errorf("landing 2 round 2 prompt unexpected: %q", l2r2)
	}
}

func TestIsLesson(t *testing.T) {
	t.Parallel()
	allowed := []string{
		"z-nile/skills/z-design/lessons/a.md",
		"z-nile/skills/z-design/lessons/my-lesson-2.md",
		"pickman/skills/pickman-arch/lessons/a-lesson.md",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09-c0291-note.md",
		"pickman/skills/pickman-arch/lessons/a-lesson/2026-11-09-c0010-review-001-f1.md",
	}
	for _, p := range allowed {
		if !IsLesson(p) {
			t.Errorf("IsLesson(%q) = false, want true", p)
		}
	}

	refused := []string{
		"z-nile/skills/z-design/lessons/CLAUDE.md",
		"z-nile/skills/z-design/lessons/AGENTS.md",
		"z-nile/skills/z-design/lessons/Upper.md",
		"z-nile/skills/z-design/lessons/a--b.md",
		"z-nile/skills/z-design/lessons/a-.md",
		"z-nile/skills/z-design/lessons/-a.md",
		"z-nile/skills/z-design/lessons/a-lesson/also.md",
		"z-nile/skills/z-design/lessons/a-lesson/CLAUDE.md",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09-a.txt",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09-a--b.md",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09-a-.md",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09--a.md",
		"z-nile/skills/z-design/lessons/a-lesson/2026-11-09-Upper.md",
		"z-nile/skills/z-design/lessons/a-lesson/26-11-09-a.md",
		"z-nile/skills/z-design/lessons/Upper/2026-11-09-a.md",
		"z-nile/skills/z-design/lessons/a-lesson/sub/2026-11-09-a.md",
	}
	for _, p := range refused {
		if IsLesson(p) {
			t.Errorf("IsLesson(%q) = true, want false", p)
		}
	}
}
