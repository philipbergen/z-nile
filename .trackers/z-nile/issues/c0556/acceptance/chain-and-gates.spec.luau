--!strict
-- c0556 AC3: z-nile/go/internal/dispatch implements Next, IsLesson, PRMergedFrom, MaxActions, and Exit*
-- with exact precedence and parity to z-nile/engine/dispatch.luau.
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
	"fmt"
	"strings"
	"testing"

	"znile/internal/dispatch"
)

func baseFacts() dispatch.Facts {
	return dispatch.Facts{
		ID:        "c0010",
		Folder:    ".trackers/pickman/issues/c0010",
		Root:      ".trackers/pickman",
		Kind:      "issue",
		Where:     "backlog",
		Status:    "new",
		Design:    "draft",
		AutoMerge: []string{"prep", "raft"},
	}
}

func openPR() *dispatch.PR {
	return &dispatch.PR{
		Number:    7,
		State:     "OPEN",
		Draft:     false,
		Green:     true,
		Mergeable: true,
		Head:      "abc123",
	}
}

func actStr(a dispatch.Action) string {
	switch a.Kind {
	case dispatch.ActionKindStep:
		return fmt.Sprintf("step %s %s", a.Step, a.Target)
	case dispatch.ActionKindMerge:
		return fmt.Sprintf("merge %s %d", a.Gate, a.PR)
	default:
		if a.Gate != "" {
			return fmt.Sprintf("stop %d %s", a.Code, a.Gate)
		}
		return fmt.Sprintf("stop %d", a.Code)
	}
}

func TestC0556IsLessonAndPRMergedFrom(t *testing.T) {
	if dispatch.MaxActions != 30 {
		t.Fatalf("MaxActions = %d, want 30", dispatch.MaxActions)
	}
	if dispatch.ExitDone != 0 || dispatch.ExitFailure != 1 || dispatch.ExitUser != 3 || dispatch.ExitGate != 4 || dispatch.ExitTripwire != 5 {
		t.Fatalf("unexpected Exit codes: %d %d %d %d %d", dispatch.ExitDone, dispatch.ExitFailure, dispatch.ExitUser, dispatch.ExitGate, dispatch.ExitTripwire)
	}

	// IsLesson
	for _, good := range []string{
		"z-nile/skills/z-design/lessons/foo.md",
		"pickman/skills/pickman-arch/lessons/a-b.md",
	} {
		if !dispatch.IsLesson(good) {
			t.Errorf("IsLesson(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"z-nile/skills/z-design/lessons/sub/foo.md",
		"z-nile/skills/z-design/lessons/foo.txt",
		"z-nile/skills/z-design/lessons/.md",
		"/skills/z-design/lessons/foo.md",
		"z-nile/engine/dispatch.luau",
	} {
		if dispatch.IsLesson(bad) {
			t.Errorf("IsLesson(%q) = true, want false", bad)
		}
	}

	// PRMergedFrom (fail closed: merged into main only)
	const sha = "abc123"
	makeJSON := func(base, merged, commitSHA string) string {
		m := "null"
		if merged != "" {
			m = `"` + merged + `"`
		}
		return fmt.Sprintf(`[{"number":12,"merged_at":%s,"merge_commit_sha":%q,"base":{"ref":%q}}]`, m, commitSHA, base)
	}
	if !dispatch.PRMergedFrom(makeJSON("main", "2026-10-21T00:00:00Z", sha), sha) {
		t.Error("merged PR into main with matching sha should return true")
	}
	if dispatch.PRMergedFrom(makeJSON("side", "2026-10-21T00:00:00Z", sha), sha) {
		t.Error("PR merged into non-main branch must return false")
	}
	if dispatch.PRMergedFrom(makeJSON("main", "", sha), sha) {
		t.Error("unmerged PR (merged_at null) must return false")
	}
	if dispatch.PRMergedFrom(makeJSON("main", "2026-10-21T00:00:00Z", "other"), sha) {
		t.Error("PR with mismatched merge_commit_sha must return false")
	}
	if dispatch.PRMergedFrom(`[{"merged_at":123,"merge_commit_sha":"abc123","base":{"ref":"main"}}]`, sha) {
		t.Error("non-string merged_at must return false")
	}
	if dispatch.PRMergedFrom(`{"merged_at":"2026-10-21T00:00:00Z","merge_commit_sha":"abc123","base":{"ref":"main"}}`, sha) {
		t.Error("JSON object instead of array must return false")
	}
	if dispatch.PRMergedFrom("[]", sha) || dispatch.PRMergedFrom("not json", sha) {
		t.Error("empty array or invalid JSON must return false")
	}
}

func TestC0556ChainNextAndGatesParity(t *testing.T) {
	// 1. User stops & precedence: questions > openHuman > tripwire > failure > uncovered
	f := baseFacts()
	f.Questions = true
	f.OpenHuman = []string{"F2"}
	if a := dispatch.Next(f); actStr(a) != "stop 3" || !strings.Contains(a.Why, "questions.md") {
		t.Errorf("questions precedence = %+v", a)
	}

	f = baseFacts()
	f.OpenHuman = []string{"F2", "JC1"}
	if a := dispatch.Next(f); actStr(a) != "stop 3" || !strings.Contains(a.Why, "F2, JC1") || !strings.Contains(a.Why, "## Open to the human") {
		t.Errorf("openHuman stop = %+v", a)
	}

	// Tripwire: merge-check vs step
	f = baseFacts()
	f.Last = &dispatch.LastStep{Step: "merge-check", Outcome: "tripwire"}
	if a := dispatch.Next(f); actStr(a) != "stop 5" || !strings.Contains(a.Why, "a gate merge did not land") {
		t.Errorf("merge-check tripwire = %+v", a)
	}
	f = baseFacts()
	f.Last = &dispatch.LastStep{Step: "z-design", Outcome: "tripwire"}
	if a := dispatch.Next(f); actStr(a) != "stop 5" || !strings.Contains(a.Why, "z-design tripped the wire") {
		t.Errorf("step tripwire = %+v", a)
	}

	// Failed/capped/lost step stops with ExitFailure
	for _, out := range []string{"cap", "quota", "lost", "failed"} {
		f = baseFacts()
		f.Last = &dispatch.LastStep{Step: "z-design", Outcome: out}
		if a := dispatch.Next(f); actStr(a) != "stop 1" || !strings.Contains(a.Why, "ended "+out) {
			t.Errorf("outcome %s = %+v", out, a)
		}
	}

	// Unharvested findings stop after review steps, NOT after script steps
	f = baseFacts()
	f.Status = "preparing"
	f.OwnClaim = true
	f.PR = openPR()
	f.Last = &dispatch.LastStep{Step: "z-design", Outcome: "ok"}
	f.Uncovered = []string{"design-review-001 F1"}
	if a := dispatch.Next(f); actStr(a) != "stop 1" || !strings.Contains(a.Why, "unharvested findings") {
		t.Errorf("uncovered after review step = %+v", a)
	}
	f = baseFacts()
	f.Status = "prepared"
	f.Design = "ready"
	f.LocalRaft = "R0050"
	f.Last = &dispatch.LastStep{Step: "raft-plan", Outcome: "ok"}
	f.Uncovered = []string{"x"}
	if a := dispatch.Next(f); actStr(a) != "step z-raft R0050" {
		t.Errorf("uncovered after script step should proceed, got %+v", a)
	}

	// 2. No-op ok step detection
	noOpCases := []struct {
		name string
		mod  func(*dispatch.Facts)
		want string
	}{
		{"z-design-still-new", func(x *dispatch.Facts) { x.Last = &dispatch.LastStep{Step: "z-design", Outcome: "ok"} }, "claimed nothing"},
		{"z-design-no-pr", func(x *dispatch.Facts) {
			x.Status = "preparing"
			x.OwnClaim = true
			x.Last = &dispatch.LastStep{Step: "z-design", Outcome: "ok"}
		}, "without opening"},
		{"raft-plan-no-raft", func(x *dispatch.Facts) {
			x.Status = "prepared"
			x.Design = "ready"
			x.Last = &dispatch.LastStep{Step: "raft-plan", Outcome: "ok"}
		}, "put c0010 in no raft"},
		{"z-ready-raft-backlog", func(x *dispatch.Facts) {
			x.Kind = "raft"
			x.ID = "R0050"
			x.Status = "prepared"
			x.Last = &dispatch.LastStep{Step: "z-ready", Outcome: "ok"}
		}, "not active on origin/main"},
		{"z-ready-issue-no-raft", func(x *dispatch.Facts) {
			x.Status = "prepared"
			x.Design = "ready"
			x.Last = &dispatch.LastStep{Step: "z-ready", Outcome: "ok"}
		}, "has no raft on origin/main"},
		{"z-run-still-draft", func(x *dispatch.Facts) {
			x.Kind = "raft"
			x.ID = "R0050"
			x.Where = "active"
			x.Status = "active"
			p := openPR()
			p.Draft = true
			x.PR = p
			x.Last = &dispatch.LastStep{Step: "z-run", Outcome: "ok"}
		}, "still a draft"},
	}
	for _, tc := range noOpCases {
		x := baseFacts()
		tc.mod(&x)
		a := dispatch.Next(x)
		if actStr(a) != "stop 1" || !strings.Contains(a.Why, tc.want) {
			t.Errorf("no-op %s = %+v, want stop 1 with %q", tc.name, a, tc.want)
		}
	}

	// 3. Kind none -> z-ticket with description, stop 1 without
	f = baseFacts()
	f.Kind = "none"
	f.Where = "none"
	f.Status = "none"
	f.Description = "words"
	if got := actStr(dispatch.Next(f)); got != "step z-ticket " {
		t.Errorf("none with desc = %q", got)
	}
	f.Description = ""
	if got := actStr(dispatch.Next(f)); got != "stop 1" {
		t.Errorf("none without desc = %q", got)
	}

	// 4. Issue lifecycle: done, closed, follow, design, prep gate, ready/raft
	f = baseFacts()
	f.Where = "done"
	f.Status = "done"
	if got := actStr(dispatch.Next(f)); got != "stop 0" {
		t.Errorf("done issue = %q", got)
	}
	f = baseFacts()
	f.Status = "closed"
	if a := dispatch.Next(f); actStr(a) != "stop 0" || !strings.Contains(a.Why, "closed (won't do)") {
		t.Errorf("closed issue = %+v", a)
	}
	f = baseFacts()
	f.Status = "prepared"
	f.Design = "ready"
	f.Raft = "R0050"
	if got := actStr(dispatch.Next(f)); got != "step follow R0050" {
		t.Errorf("prepared rafted issue = %q", got)
	}
	f = baseFacts()
	f.Where = "active"
	f.Status = "active"
	f.Raft = "R0050"
	if got := actStr(dispatch.Next(f)); got != "step follow R0050" {
		t.Errorf("active rafted issue = %q", got)
	}
	// New / ownClaim preparing -> z-design or prep gate
	if got := actStr(dispatch.Next(baseFacts())); got != "step z-design c0010" {
		t.Errorf("new issue = %q", got)
	}
	f = baseFacts()
	f.Status = "preparing"
	f.OwnClaim = false
	if a := dispatch.Next(f); actStr(a) != "stop 1" || !strings.Contains(a.Why, "another terminal") {
		t.Errorf("foreign preparing = %+v", a)
	}
	f.OwnClaim = true
	if got := actStr(dispatch.Next(f)); got != "step z-design c0010" {
		t.Errorf("own preparing without PR = %q", got)
	}
	f.PR = openPR()
	if a := dispatch.Next(f); actStr(a) != "merge prep 7" || a.Head != "abc123" || a.Target != "c0010" {
		t.Errorf("auto-merge prep gate = %+v", a)
	}
	// Every gate refusal reason
	gateMutators := []struct {
		name string
		mod  func(*dispatch.Facts)
		want string
		code string
	}{
		{"closed", func(x *dispatch.Facts) { x.PR.State = "CLOSED" }, "closed without merging", "stop 1"},
		{"merged", func(x *dispatch.Facts) { x.PR.State = "MERGED" }, "origin/main does not show it", "stop 1"},
		{"not-auto", func(x *dispatch.Facts) { x.AutoMerge = []string{"raft"} }, "dispatch.auto_merge leaves it to a human", "stop 4 prep"},
		{"draft", func(x *dispatch.Facts) { x.PR.Draft = true }, "is a draft", "stop 4 prep"},
		{"not-green", func(x *dispatch.Facts) { x.PR.Green = false }, "waits for green CI", "stop 4 prep"},
		{"not-mergeable", func(x *dispatch.Facts) { x.PR.Mergeable = false }, "is not mergeable", "stop 4 prep"},
		{"judged", func(x *dispatch.Facts) { x.PR.Judged = "it carries src/x.lua" }, "it carries src/x.lua", "stop 4 prep"},
		{"empty-head", func(x *dispatch.Facts) { x.PR.Head = "" }, "head commit is unknown", "stop 4 prep"},
	}
	for _, tc := range gateMutators {
		x := baseFacts()
		x.Status = "preparing"
		x.OwnClaim = true
		x.PR = openPR()
		tc.mod(&x)
		a := dispatch.Next(x)
		if actStr(a) != tc.code || !strings.Contains(a.Why, tc.want) {
			t.Errorf("gate %s = %+v, want %s with %q", tc.name, a, tc.code, tc.want)
		}
	}

	// Prepared raftless issue -> z-ready (f0464); in-flight rafting -> z-raft / raft gate / stop
	f = baseFacts()
	f.Status = "prepared"
	f.Design = "ready"
	if got := actStr(dispatch.Next(f)); got != "step z-ready c0010" {
		t.Errorf("prepared raftless issue = %q, want step z-ready c0010", got)
	}
	f.LocalRaft = "R0050"
	if got := actStr(dispatch.Next(f)); got != "step z-raft R0050" {
		t.Errorf("prepared localRaft = %q", got)
	}
	f.Last = &dispatch.LastStep{Step: "z-raft", Outcome: "ok"}
	if got := actStr(dispatch.Next(f)); got != "stop 1" {
		t.Errorf("z-raft without PR = %q", got)
	}
	f.PR = openPR()
	if got := actStr(dispatch.Next(f)); got != "merge raft 7" {
		t.Errorf("raft gate merge = %q", got)
	}

	// 5. Raft lifecycle: done (with Step=flush), backlog prepared/preparing, active z-run vs run gate (never auto-merges)
	r := baseFacts()
	r.Kind = "raft"
	r.ID = "R0050"
	r.Where = "done"
	r.Status = "done"
	if a := dispatch.Next(r); actStr(a) != "stop 0" || a.Step != "flush" {
		t.Errorf("done raft = %+v, want stop 0 with Step=flush", a)
	}
	r.Where = "backlog"
	r.Status = "prepared"
	if got := actStr(dispatch.Next(r)); got != "step z-ready R0050" {
		t.Errorf("backlog prepared raft = %q", got)
	}
	r.Status = "preparing"
	if got := actStr(dispatch.Next(r)); got != "stop 1" {
		t.Errorf("backlog preparing raft = %q", got)
	}
	r.Where = "active"
	r.Status = "active"
	if got := actStr(dispatch.Next(r)); got != "step z-run R0050" {
		t.Errorf("active raft no PR = %q", got)
	}
	r.PR = openPR()
	r.PR.Draft = true
	if got := actStr(dispatch.Next(r)); got != "step z-run R0050" {
		t.Errorf("active raft draft PR = %q", got)
	}
	r.PR.Draft = false
	r.AutoMerge = []string{"prep", "raft", "run"}
	if a := dispatch.Next(r); actStr(a) != "stop 4 run" || !strings.Contains(a.Why, "is a human's to merge") {
		t.Errorf("active raft open non-draft PR must stop at run gate even if autoMerge has run: %+v", a)
	}
}
]==]

return t.spec(
	"c0556 AC3 Go internal/dispatch chain decisions, gates, IsLesson, and PRMergedFrom",
	function(it)
		it(
			"matches dispatch.luau for Next, gate auto-merge vs human run gate, IsLesson, and PRMergedFrom",
			function()
				local top = checkout()
				local pkgSrc = `{top}/z-nile/go/internal/dispatch`
				t.expect(fs.isDir(pkgSrc)).toBe(true)

				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/c0556-chain-gates`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				local godir = `{base}/go`
				local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
				t.expect(cp.ok).toBe(true)

				local env = goEnv(base)
				fs.writeFile(`{godir}/internal/dispatch/c0556_chain_gates_test.go`, ACCEPTANCE_GO)
				local res = runGoTest(godir, env, {
					"-v",
					"-count=1",
					"-run",
					"^TestC0556(IsLessonAndPRMergedFrom|ChainNextAndGatesParity)$",
					"./internal/dispatch",
				})
				if not res.ok then
					error(`AC3 acceptance tests failed:\n{res.stdout}\n{res.stderr}`, 2)
				end
				t.expect(
					string.find(res.stdout, "--- PASS: TestC0556IsLessonAndPRMergedFrom ", 1, true) ~= nil
				)
					.toBe(true)
				t.expect(
					string.find(res.stdout, "--- PASS: TestC0556ChainNextAndGatesParity ", 1, true) ~= nil
				)
					.toBe(true)
			end
		)
	end
)
