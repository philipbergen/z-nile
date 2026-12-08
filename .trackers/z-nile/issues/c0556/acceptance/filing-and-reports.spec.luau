--!strict
-- c0556 AC2: z-nile/go/internal/dispatch implements ParseGrouped, CoveringReview, PlanFiling,
-- RowWritable, PendingFate, ModelID, Describe, and TrailReport with exact parity to z-nile/engine/dispatch.luau.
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
	"reflect"
	"strings"
	"testing"

	"znile/internal/dispatch"
)

func TestC0556FilingAndGroupedParity(t *testing.T) {
	const oldRec = "[c0030@111111111111]"
	const nowRec = "[c0030@111111111111, c0040@222222222222]"
	const dir = ".trackers/pickman/rafts/R0095"
	rev := func(quoted string) string {
		return "# Review\n\nInputs:\nGrouped: " + quoted + "\n\nVerdict: approve\n"
	}

	// ParseGrouped valid & error cases
	emptyMap, err := dispatch.ParseGrouped("")
	if err != nil || len(emptyMap) != 0 {
		t.Fatalf("ParseGrouped('') = (%v, %v)", emptyMap, err)
	}
	parsed, err := dispatch.ParseGrouped(nowRec)
	if err != nil || parsed["c0030"] != "111111111111" || parsed["c0040"] != "222222222222" {
		t.Fatalf("ParseGrouped(nowRec) = (%v, %v)", parsed, err)
	}
	if _, err := dispatch.ParseGrouped("c0030@1"); err == nil || !strings.Contains(err.Error(), "grouped: is not a list: c0030@1") {
		t.Errorf("ParseGrouped non-list err = %v", err)
	}
	if _, err := dispatch.ParseGrouped("[R0010@abc]"); err == nil || !strings.Contains(err.Error(), "grouped: entry is not <id>@<hash>: R0010@abc") {
		t.Errorf("ParseGrouped raft-id err = %v", err)
	}
	if _, err := dispatch.ParseGrouped("[c0030@zzzz]"); err == nil || !strings.Contains(err.Error(), "grouped: entry is not <id>@<hash>") {
		t.Errorf("ParseGrouped non-hex err = %v", err)
	}
	if _, err := dispatch.ParseGrouped("[c0030@aaa, c0030@bbb]"); err == nil || !strings.Contains(err.Error(), "grouped: names c0030 twice") {
		t.Errorf("ParseGrouped duplicate err = %v", err)
	}

	// CoveringReview name-order determinism and empty map
	if got := dispatch.CoveringReview(map[string]string{
		"design-review-002.md": rev(nowRec),
		"design-review-001.md": rev(nowRec),
		"notes.md":             rev(nowRec),
	}, parsed); got != "design-review-001.md" {
		t.Errorf("CoveringReview = %q, want design-review-001.md", got)
	}
	if got := dispatch.CoveringReview(map[string]string{"notes.md": rev(nowRec)}, parsed); got != "" {
		t.Errorf("CoveringReview non-review file = %q, want empty", got)
	}
	if got := dispatch.CoveringReview(map[string]string{"design-review-001.md": rev(nowRec)}, map[string]string{}); got != "" {
		t.Errorf("CoveringReview empty map = %q, want empty", got)
	}

	// Raft-mode PlanFiling (d0415 parity)
	raftFile := func(reviews map[string]string, grouped string) dispatch.Filing {
		return dispatch.PlanFiling(dispatch.FilingInput{
			Mode:    "raft",
			Dir:     dir,
			Prefix:  "design-review-",
			RaftID:  "R0095",
			Reviews: reviews,
			Grouped: grouped,
		})
	}
	if f := raftFile(nil, nowRec); f.Number != 1 || f.Refusal != "" {
		t.Errorf("empty raft filing = %+v", f)
	}
	if f := raftFile(map[string]string{"design-review-001.md": rev(oldRec)}, nowRec); f.Number != 2 || f.Refusal != "" {
		t.Errorf("refolded raft filing = %+v", f)
	}
	if f := raftFile(map[string]string{
		"design-review-001.md": rev(oldRec),
		"design-review-004.md": rev("[c0030@000000000000]"),
	}, nowRec); f.Number != 5 || f.Refusal != "" {
		t.Errorf("gap raft filing = %+v, want Number 5", f)
	}
	if f := raftFile(map[string]string{"design-review-001.md": rev(nowRec)}, nowRec); f.Number != 0 ||
		f.Refusal != dir+" already has design-review-001.md, which quotes R0095's current grouped: record: one review per record, then the author answers it; there is no second round of it" {
		t.Errorf("covered raft refusal = %+v", f)
	}
	// Larger record covers smaller (unfold needs no new review)
	if f := raftFile(map[string]string{"design-review-001.md": rev(nowRec)}, oldRec); f.Number != 0 || !strings.Contains(f.Refusal, "design-review-001.md") {
		t.Errorf("unfold coverage refusal = %+v", f)
	}
	// Malformed grouped refuses
	if f := raftFile(nil, "c0030@1"); f.Number != 0 || f.Refusal != "R0095: grouped: is not a list: c0030@1: fix it before a review runs" {
		t.Errorf("malformed grouped refusal = %+v", f)
	}
	// Empty grouped falls back to one-round rule even when Step is supplied
	if f := dispatch.PlanFiling(dispatch.FilingInput{
		Mode:    "raft",
		Dir:     dir,
		Prefix:  "design-review-",
		RaftID:  "R0095",
		Reviews: map[string]string{"design-review-001.md": rev(nowRec)},
		Grouped: "",
		Step:    &dispatch.RoundStep{Kind: "file", Number: 7, Max: 9},
	}); f.Number != 0 || f.Refusal != dir+" already has design-review-001.md: one round, then the author answers it; there is no second round" {
		t.Errorf("raft empty-grouped fallback = %+v", f)
	}

	// Step-driven PlanFiling (design/final rounds)
	stepInput := func(mode string, step *dispatch.RoundStep) dispatch.Filing {
		return dispatch.PlanFiling(dispatch.FilingInput{
			Mode:    mode,
			Dir:     ".trackers/pickman/issues/c0010",
			Prefix:  "design-review-",
			RaftID:  "c0010",
			Reviews: map[string]string{"design-review-001.md": "Verdict: changes\n"},
			Step:    step,
		})
	}
	if f := stepInput("design", &dispatch.RoundStep{Kind: "file", Number: 2, Max: 5}); f.Number != 2 || f.Refusal != "" {
		t.Errorf("step file = %+v", f)
	}
	if f := stepInput("design", &dispatch.RoundStep{Kind: "answer", Number: 1, Max: 5}); f.Number != 0 ||
		f.Refusal != ".trackers/pickman/issues/c0010/design-review-001.md is not answered: answer every finding in its refute file before round 2" {
		t.Errorf("step answer below max = %+v", f)
	}
	if f := stepInput("final", &dispatch.RoundStep{Kind: "answer", Number: 2, Max: 2}); f.Number != 0 ||
		f.Refusal != ".trackers/pickman/issues/c0010/design-review-002.md is not answered: it is round 2 of 2, the last; what stays open goes to the human" {
		t.Errorf("step answer at max = %+v", f)
	}
	if f := stepInput("final", &dispatch.RoundStep{Kind: "settled", Number: 3, Max: 9}); f.Number != 0 ||
		f.Refusal != ".trackers/pickman/issues/c0010/design-review-003.md settled the review (approve, or answered at round 3 of 9): there is no further round" {
		t.Errorf("step settled = %+v", f)
	}
	if f := stepInput("design", &dispatch.RoundStep{Kind: "malformed", Number: 1, Max: 2, Reason: "design-review-001.md has no Verdict"}); f.Number != 0 ||
		f.Refusal != ".trackers/pickman/issues/c0010/design-review-001.md has no Verdict" {
		t.Errorf("step malformed with reason = %+v", f)
	}
	if f := stepInput("design", &dispatch.RoundStep{Kind: "rule", Number: 1, Max: 2}); f.Number != 0 ||
		f.Refusal != ".trackers/pickman/issues/c0010/design-review-001.md" {
		t.Errorf("step rule without reason = %+v", f)
	}

	// Non-matching prefixes and non-numeric suffixes are ignored
	if f := dispatch.PlanFiling(dispatch.FilingInput{
		Mode:   "design",
		Dir:    "d",
		Prefix: "design-review-",
		RaftID: "c0010",
		Reviews: map[string]string{
			"other-review-001.md":        "x",
			"design-review-001-notes.md": "x",
		},
	}); f.Number != 1 || f.Refusal != "" {
		t.Errorf("unrelated files should allow round 1: %+v", f)
	}
}

func TestC0556PendingDescribeAndTrailParity(t *testing.T) {
	// RowWritable & PendingFate (d0415)
	if !dispatch.RowWritable("c0030", "design-review", "backlog", false) {
		t.Error("issue backlog design-review should be writable")
	}
	if dispatch.RowWritable("c0030", "design-review", "done", false) {
		t.Error("issue done design-review must not be writable")
	}
	if dispatch.RowWritable("c0030", "deliver", "backlog", false) {
		t.Error("issue backlog deliver must not be writable")
	}
	if !dispatch.RowWritable("R0095", "deliver", "done", true) {
		t.Error("raft done deliver with members should be writable")
	}
	if dispatch.RowWritable("R0070", "design-review", "backlog", false) {
		t.Error("raft without members must not be writable")
	}
	if dispatch.RowWritable("R0070", "design-review", "", true) {
		t.Error("unlisted item must not be writable")
	}

	fateCases := []struct {
		id, phase, state string
		hasMembers       bool
		want             string
	}{
		{"c0030", "design-review", "backlog", false, "written by the next run of c0030"},
		{"R0095", "design-review", "backlog", true, "written by the next run of R0095"},
		{"R0095", "deliver", "done", true, "written by the next run of R0095"},
		{"R0070", "design-review", "backlog", false, "never written: R0070's row was recorded before d0415 and names no members (or its document was not in the step's worktree)"},
		{"R0070", "design-review", "", true, "never written while origin/main does not list R0070"},
		{"R0099", "deliver", "active", true, "written once R0099 is done on origin/main: a deliver row waits for done"},
		{"R0099", "design-review", "active", true, "never written: R0099 is active on origin/main, and a design-review row waits for backlog"},
	}
	for _, tc := range fateCases {
		if got := dispatch.PendingFate(tc.id, tc.phase, tc.state, tc.hasMembers); got != tc.want {
			t.Errorf("PendingFate(%q,%q,%q,%v) =\n  %q\nwant:\n  %q", tc.id, tc.phase, tc.state, tc.hasMembers, got, tc.want)
		}
	}

	// ModelID & Describe
	if got := dispatch.ModelID(dispatch.ModelSpec{Model: "claude-opus-5-5", Effort: "high"}); got != "claude-opus-5-5-high" {
		t.Errorf("ModelID with effort = %q", got)
	}
	if got := dispatch.ModelID(dispatch.ModelSpec{Model: "gemini-4-neon-high"}); got != "gemini-4-neon-high" {
		t.Errorf("ModelID without effort = %q", got)
	}
	if got := dispatch.Describe(nil, ""); !reflect.DeepEqual(got, []string{"refused: no model"}) {
		t.Errorf("Describe(nil, '') = %v", got)
	}
	if got := dispatch.Describe(nil, "cli cannot deliver"); !reflect.DeepEqual(got, []string{"refused: cli cannot deliver"}) {
		t.Errorf("Describe(nil, msg) = %v", got)
	}
	if got := dispatch.Describe(&dispatch.ModelSpec{
		CLI:        "agent",
		Runtime:    "cursor-cli",
		Model:      "gpt-6",
		Effort:     "high",
		MaxTokens:  50000,
		MaxCalls:   40,
		MaxMinutes: 30,
	}, ""); !reflect.DeepEqual(got, []string{"cli=agent runtime=cursor-cli model=gpt-6-high max_tokens=50000 max_calls=40 max_minutes=30"}) {
		t.Errorf("Describe(agent) = %v", got)
	}
	if got := dispatch.Describe(&dispatch.ModelSpec{
		CLI:       "agy",
		Runtime:   "agy-cli",
		Model:     "gemini-4-neon-high",
		MaxTokens: 100000,
	}, ""); !reflect.DeepEqual(got, []string{"cli=agy runtime=agy-cli model=gemini-4-neon-high max_tokens=100000"}) {
		t.Errorf("Describe(agy) = %v", got)
	}

	// TrailReport empty, <=8 lines, >8 lines (keeps last 8), running vs stopped
	if got := dispatch.TrailReport("", 0, false); !reflect.DeepEqual(got, []string{"trail: none", "tokens: 0"}) {
		t.Errorf("TrailReport empty = %v", got)
	}
	if got := dispatch.TrailReport("Bash git status\n\n", 16, true); !reflect.DeepEqual(got, []string{
		"trail: 1 lines, last 1",
		"  Bash git status",
		"tokens: 16 running",
	}) {
		t.Errorf("TrailReport 1 line = %v", got)
	}
	tenLines := strings.Join([]string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10"}, "\n") + "\n"
	wantTen := []string{
		"trail: 10 lines, last 8",
		"  l3", "  l4", "  l5", "  l6", "  l7", "  l8", "  l9", "  l10",
		"tokens: 99",
	}
	if got := dispatch.TrailReport(tenLines, 99, false); !reflect.DeepEqual(got, wantTen) {
		t.Errorf("TrailReport 10 lines = %v, want %v", got, wantTen)
	}
}
]==]

return t.spec("c0556 AC2 Go internal/dispatch filing, pending spend, describe, and trail report", function(it)
	it(
		"matches dispatch.luau for ParseGrouped, CoveringReview, PlanFiling, RowWritable, PendingFate, ModelID, Describe, and TrailReport",
		function()
			local top = checkout()
			local pkgSrc = `{top}/z-nile/go/internal/dispatch`
			t.expect(fs.isDir(pkgSrc)).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0556-filing-reports`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			fs.writeFile(`{godir}/internal/dispatch/c0556_filing_reports_test.go`, ACCEPTANCE_GO)
			local res = runGoTest(godir, env, {
				"-v",
				"-count=1",
				"-run",
				"^TestC0556(FilingAndGroupedParity|PendingDescribeAndTrailParity)$",
				"./internal/dispatch",
			})
			if not res.ok then
				error(`AC2 acceptance tests failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(string.find(res.stdout, "--- PASS: TestC0556FilingAndGroupedParity ", 1, true) ~= nil)
				.toBe(true)
			t.expect(
				string.find(res.stdout, "--- PASS: TestC0556PendingDescribeAndTrailParity ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
