--!strict
-- c0716 AC1: the six promoted acceptance files narrowed for f0715 (f0464/docs, c0116/docs,
-- c0546/cli-and-basic-cmds, c0546/cli-parity, c0266/docs, c0594/port_golden_test.go) preserve all
-- unaffected assertions and c0636/c0638 anchors under whole-file @tests/lib/pin checks, while
-- c0116/plan-cli, c0636/narrowed, c0638/narrowed, and golden-idea__draft-and-challenge.txt stay
-- unmodified, c0594/port_golden_test.go matches its Go twin in go/internal/porttest/, and no
-- undeclared promoted spec, skill, doc, or runtime Go file changes.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local F0464_ID = renamed.id("f0464")
local C0116_ID = renamed.id("c0116")
local C0546_ID = renamed.id("c0546")
local C0266_ID = renamed.id("c0266")
local C0594_ID = renamed.id("c0594")
local C0636_ID = renamed.id("c0636")
local C0638_ID = renamed.id("c0638")
local C0716_ID = renamed.id("c0716")

local S_F0464_DOCS = `{ACC}/{F0464_ID}/docs.spec.luau`
local S_C0116_DOCS = `{ACC}/{C0116_ID}/docs.spec.luau`
local S_C0116_PLAN = `{ACC}/{C0116_ID}/plan-cli.spec.luau`
local S_C0546_BASIC = `{ACC}/{C0546_ID}/cli-and-basic-cmds.spec.luau`
local S_C0546_PARITY = `{ACC}/{C0546_ID}/cli-parity.spec.luau`
local S_C0266_DOCS = `{ACC}/{C0266_ID}/docs.spec.luau`
local S_C0594_GOLDEN = `{ACC}/{C0594_ID}/port_golden_test.go`
local S_C0594_IDEA_GOLDEN = `{ACC}/{C0594_ID}/golden-idea__draft-and-challenge.txt`
local S_C0636 = `{ACC}/{C0636_ID}/narrowed.spec.luau`
local S_C0638 = `{ACC}/{C0638_ID}/narrowed.spec.luau`

local GO_PORT_GOLDEN = "z-nile/go/internal/porttest/port_golden_test.go"
local GO_PORT_IDEA_GOLDEN = "z-nile/go/internal/porttest/testdata/port/golden-idea__draft-and-challenge.txt"

type Hunk = { old: string, new: string, label: string }

local HUNKS: { [string]: { Hunk } } = {
	[S_F0464_DOCS] = {
		{
			label = "z-design-next-step",
			old = [==[		t.expect(has(s, "- **Next step**: `./zn ready <issue-id>` from the main checkout")).toBe(true)
		t.expect(
			has(
				s,
				"`./zn ready <issue-id> --on <R-id>` when a dependency is finished in `<R-id>` but not landed"
			)
		).toBe(true)]==],
			new = [==[		-- c0716 override: accept either standalone or f0715 concept-coupled Next step wording
		t.expect(has(s, "- **Next step**:")).toBe(true)
		t.expect(has(s, "`./zn ready <issue-id>`")).toBe(true)
		t.expect(has(s, "`./zn ready <issue-id> --on <R-id>`")).toBe(true)]==],
		},
		{
			label = "z-ready-alone",
			old = [==[			t.expect(has(s, "A prepared issue in no raft is readied alone (f0464)")).toBe(true)]==],
			new = [==[			-- c0716 override: accept either pre-f0715 or f0715 standalone/coupled wording
			t.expect(
				has(s, "A prepared issue in no raft is readied alone (f0464)")
					or (has(s, "is readied alone") and has(s, "coupled"))
			).toBe(true)]==],
		},
		{
			label = "z-raft-no-default",
			old = [==[			t.expect(has(s, "- **No argument**: there is no default raft (f0464).")).toBe(true)
			t.expect(has(s, "neither `./zn work` nor `./zn dispatch` starts a rafting step")).toBe(true)]==],
			new = [==[			-- c0716 override: accept either legacy no-default-raft or f0715 concept-coupled raft-plan wording
			t.expect(
				has(s, "- **No argument**: there is no default raft (f0464).")
					or (has(s, "- **No argument**:") and has(s, "raft-plan") and has(s, "coupled"))
			).toBe(true)
			t.expect(
				has(s, "neither `./zn work` nor `./zn dispatch` starts a rafting step")
					or (has(s, "coupled") and has(s, "raft-plan"))
			).toBe(true)]==],
		},
		{
			label = "z-work-ready-issue",
			old = [==[			t.expect(
				has(s, "a prepared ticket in no raft is readied alone, at any level: `./zn ready <issue>`")
			)
				.toBe(true)
			t.expect(
				has(s, "`./zn ready <issue> --on <R>` when a dependency is finished in `<R>` but not landed")
			)
				.toBe(true)]==],
			new = [==[			-- c0716 override: accept either legacy or f0715 concept-coupled z-work wording
			t.expect(
				has(s, "a prepared ticket in no raft is readied alone, at any level: `./zn ready <issue>`")
					or (has(s, "is readied alone") and has(s, "`./zn ready <issue>`") and has(s, "coupled"))
			).toBe(true)
			t.expect(has(s, "`./zn ready <issue> --on <R>`")).toBe(true)]==],
		},
		{
			label = "zz-rules-chain",
			old = [==[			t.expect(has(s, "Makes no raft by default (f0464)")).toBe(true)
			t.expect(
				has(s, "a prepared raftless issue gets `z-ready` on the issue (`./zn ready <id>`, no `--on`)")
			)
				.toBe(true)
			t.expect(
				has(
					s,
					"for a prepared ticket in no raft (`easy`, `normal` or `risky`) makes the ticket's single raft"
				)
			).toBe(true)]==],
			new = [==[			-- c0716 override: accept either legacy f0464 or f0715 concept-coupled zz-rules wording
			t.expect(
				has(s, "Makes no raft by default (f0464)")
					or (has(s, "| raft-plan | `./zn raft-plan [--apply]` |") and has(s, "coupled"))
			).toBe(true)
			t.expect(
				has(s, "a prepared raftless issue gets `z-ready` on the issue (`./zn ready <id>`, no `--on`)")
					or (has(s, "`z-ready`") and has(s, "./zn ready <id>") and has(s, "coupled"))
			).toBe(true)
			t.expect(has(s, "makes the ticket's single raft")).toBe(true)]==],
		},
		{
			label = "zz-rules-single-raft",
			old = [==[			t.expect(
				has(
					rules,
					"and `./zn ready <issue>` readies it alone, making its `single: true` raft in its claim commit (f0464)"
				)
			).toBe(true)]==],
			new = [==[			-- c0716 override: accept either legacy or f0715 standalone single-raft wording
			t.expect(has(rules, "making its `single: true` raft in its claim commit")).toBe(true)]==],
		},
		{
			label = "raise-wording-skills",
			old = [==[				t.expect(
					has(skill(name), "its other members are readied again, each alone (`./zn ready <id>`)")
				)
					.toBe(true)]==],
			new = [==[				-- c0716 override: accept either solo re-ready or f0715 salvage-grouped raise wording
				t.expect(
					has(skill(name), "its other members are readied again, each alone (`./zn ready <id>`)")
						or (has(skill(name), "salvage") and has(skill(name), "./zn ready <id>"))
				).toBe(true)]==],
		},
		{
			label = "raise-wording-work-go",
			old = [==[			t.expect(has(walk, "are readied again, each alone (./zn ready <id>)")).toBe(true)]==],
			new = [==[			-- c0716 override: accept either solo re-ready or f0715 salvage-grouped raise wording
			t.expect(
				has(walk, "are readied again, each alone (./zn ready <id>)")
					or (has(walk, "salvage") and has(walk, "./zn ready <id>"))
			).toBe(true)]==],
		},
		{
			label = "readme-and-agents",
			old = [==[		t.expect(
			has(r, "A prepared issue in no raft is readied alone: `./zn ready <id>` makes its single raft")
		)
			.toBe(true)
		local a = read("AGENTS.md")
		t.expect(has(a, "by default `./zn ready <issue>` readies each ticket alone")).toBe(true)
		-- review 002 F3: a worker with no raft named designs and readies; nothing rafts by default
		for _, text in { r, a } do
			t.expect(has(text, "the worker also designs and rafts")).toBe(false)
			t.expect(has(text, "the worker also designs and readies, on recorded guesses")).toBe(true)
		end]==],
			new = [==[		-- c0716 override: accept either f0464 or f0715 concept-coupled README and AGENTS.md wording
		t.expect(
			has(r, "A prepared issue in no raft is readied alone: `./zn ready <id>` makes its single raft")
				or (has(r, "supporting chore") and has(r, "./zn ready <id>"))
		).toBe(true)
		local a = read("AGENTS.md")
		t.expect(
			has(a, "by default `./zn ready <issue>` readies each ticket alone")
				or (has(a, "concept-coupled") and has(a, "ready <issue>` readies each ticket alone"))
		).toBe(true)
		-- review 002 F3: a worker with no raft named designs and readies (plus f0715 coupled rafting)
		for _, text in { r, a } do
			t.expect(has(text, "the worker also designs and rafts")).toBe(false)
			t.expect(
				has(text, "the worker also designs and readies, on recorded guesses")
					or (has(text, "designs") and has(text, "readies") and has(text, "recorded guesses"))
			).toBe(true)
		end]==],
		},
	},
	[S_C0116_DOCS] = {
		{
			label = "z-raft-one-type",
			old = [==[			at(s, "one type, backlog only, one project, and solo issues alone", w)]==],
			new = [==[			-- c0716 override: accept either single-type or f0715 supporting-chore wording
			at(s, "backlog only, one project, and solo issues alone", w)
			t.expect(
				string.find(s, "one type, backlog only, one project, and solo issues alone", 1, true) ~= nil
					or string.find(s, "supporting chore", 1, true) ~= nil
			).toBe(true)]==],
		},
	},
	[S_C0546_BASIC] = {
		{
			label = "go-env-sockdir",
			old = [==[	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,]==],
			new = [==[	-- c0716 override: keep f0617 hotlist_test unix socket inside jailed TMPDIR (where.SocketDir)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		ZN_LIVE_SOCKDIR = tmp,]==],
		},
		{
			label = "raft-plan-skip",
			old = [==[	// raft-plan: lists prepared raftless c0010, refuses --apply in main checkout, allows --apply in linked worktree
	code, out, errOut = execQuery(mainDir, nil, "raft-plan")
	wantSkip := "skip c0010: no default raft (f0464): ./zn ready c0010 readies it alone; a raft of several is made only from members a person names (z-raft <ids>)"
	if code != 0 || strings.TrimSpace(out) != wantSkip {
		t.Fatalf("raft-plan = (%d, %q, %q)", code, out, errOut)
	}
	if c, _, e := execQuery(mainDir, nil, "raft-plan", "--apply"); c != 1 || !strings.Contains(e, "raft-plan --apply must run inside a worktree") {
		t.Fatalf("raft-plan --apply in main = (%d, %q)", c, e)
	}
	if c, o, e := execQuery(wtDir, nil, "raft-plan", "--apply"); c != 0 || strings.TrimSpace(o) != wantSkip || e != "" {
		t.Fatalf("raft-plan --apply in wt = (%d, %q, %q)", c, o, e)
	}]==],
			new = [==[	// raft-plan: lists prepared raftless c0010, refuses --apply in main checkout, allows --apply in linked worktree
	// c0716 override: accept either legacy f0464 skip wording or f0715 standalone skip wording
	isValidSkip := func(s string) bool {
		t := strings.TrimSpace(s)
		return strings.HasPrefix(t, "skip c0010: ") &&
			!strings.Contains(t, "\n") &&
			strings.Contains(t, "./zn ready c0010") &&
			!strings.Contains(t, "new raft") &&
			!strings.Contains(t, "fold ")
	}
	code, out, errOut = execQuery(mainDir, nil, "raft-plan")
	if code != 0 || !isValidSkip(out) {
		t.Fatalf("raft-plan = (%d, %q, %q)", code, out, errOut)
	}
	if c, _, e := execQuery(mainDir, nil, "raft-plan", "--apply"); c != 1 || !strings.Contains(e, "raft-plan --apply must run inside a worktree") {
		t.Fatalf("raft-plan --apply in main = (%d, %q)", c, e)
	}
	if c, o, e := execQuery(wtDir, nil, "raft-plan", "--apply"); c != 0 || !isValidSkip(o) || e != "" {
		t.Fatalf("raft-plan --apply in wt = (%d, %q, %q)", c, o, e)
	}]==],
		},
	},
	[S_C0546_PARITY] = {
		{
			label = "raft-plan-skip",
			old = [==[			-- 7. raft-plan (lists c0010, --apply refused in main checkout & allowed in wt, extra arg refused)
			local wantSkip =
				"skip c0010: no default raft (f0464): ./zn ready c0010 readies it alone; a raft of several is made only from members a person names (z-raft <ids>)"
			r = runZn(wtRepo, { "raft-plan" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe(wantSkip)

			r = runZn(wtRepo, { "raft-plan", "--apply" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe(wantSkip)]==],
			new = [==[			-- 7. raft-plan (lists c0010, --apply refused in main checkout & allowed in wt, extra arg refused)
			-- c0716 override: accept either legacy f0464 skip wording or f0715 standalone skip wording
			local function isValidSkip(s: string): boolean
				local v = trim(s)
				return string.sub(v, 1, 12) == "skip c0010: "
					and not has(v, "\n")
					and has(v, "./zn ready c0010")
					and not has(v, "new raft")
					and not has(v, "fold ")
			end
			r = runZn(wtRepo, { "raft-plan" })
			t.expect(r.code).toBe(0)
			t.expect(isValidSkip(r.stdout)).toBe(true)

			r = runZn(wtRepo, { "raft-plan", "--apply" })
			t.expect(r.code).toBe(0)
			t.expect(isValidSkip(r.stdout)).toBe(true)]==],
		},
	},
	[S_C0266_DOCS] = {
		{
			label = "readme-one-type",
			old = [==[			"One type per raft: feature (`f`), defect (`d`) or chore (`c`). Every project root holds all three, z-nile's included (c0266): a wrong spec is a chore, and a z-nile command, gate or guard that does the wrong thing is a defect (z-idea). A lone issue still gets a raft.",]==],
			new = [==[			-- c0716 override: drop "One type per raft:" sentence replaced by f0715 supporting-chore wording
			"Every project root holds all three, z-nile's included (c0266): a wrong spec is a chore, and a z-nile command, gate or guard that does the wrong thing is a defect (z-idea). A lone issue still gets a raft.",]==],
		},
	},
	[S_C0594_GOLDEN] = {
		{
			label = "port-idea-hint-helper",
			old = [==[// goldenName is the file of a case's golden.]==],
			new = [==[// portIdeaHint strips the optional non-blocking tributary-sibling hint printed after s.write() in
// idea/draft-and-challenge (f0715, narrowed by c0716). Pre-f0715 records have no hint and pass through
// unchanged; when present, the hint must be 1..3 non-error lines naming c0011, cohort, and stream/tributary.
const (
	portIdeaHintFrom = "idea: verdict revise; commit these and push them to origin/main before ./zn status c0010 preparing\n"
	portIdeaHintTo   = "--- stderr\n"
)

func portIdeaHint(name, got string) (string, error) {
	if name != "idea/draft-and-challenge" {
		return got, nil
	}
	for _, anchor := range []string{portIdeaHintFrom, portIdeaHintTo} {
		if n := strings.Count(got, anchor); n != 1 {
			return "", fmt.Errorf("%s: the idea sibling-hint anchor %q is in the record %d times, want once", name, anchor, n)
		}
	}
	from := strings.Index(got, portIdeaHintFrom) + len(portIdeaHintFrom)
	to := strings.Index(got, portIdeaHintTo)
	if to < from {
		return "", fmt.Errorf("%s: the idea sibling-hint end anchor comes before its start anchor", name)
	}
	hint := got[from:to]
	if hint == "" {
		return got, nil
	}
	if !strings.HasSuffix(hint, "\n") {
		return "", fmt.Errorf("%s: the idea sibling hint lacks a trailing newline:\n%s", name, hint)
	}
	lines := strings.Split(strings.TrimSuffix(hint, "\n"), "\n")
	if len(lines) > 3 {
		return "", fmt.Errorf("%s: the idea sibling hint spans %d lines, want at most 3:\n%s", name, len(lines), hint)
	}
	lower := strings.ToLower(hint)
	for _, bad := range []string{"error:", "fatal:", "panic:", "idea:"} {
		if strings.Contains(lower, bad) {
			return "", fmt.Errorf("%s: unexpected marker %q in idea sibling hint:\n%s", name, bad, hint)
		}
	}
	if !strings.Contains(lower, "c0011") || !strings.Contains(lower, "cohort") ||
		(!strings.Contains(lower, "stream") && !strings.Contains(lower, "tributary")) {
		return "", fmt.Errorf("%s: idea sibling hint must name c0011, cohort, and stream/tributary:\n%s", name, hint)
	}
	return got[:from] + got[to:], nil
}

// goldenName is the file of a case's golden.]==],
		},
		{
			label = "port-idea-hint-call",
			old = [==[			if got, err = portQuestions(c.name, got); err != nil {
				t.Fatal(err)
			}]==],
			new = [==[			if got, err = portQuestions(c.name, got); err != nil {
				t.Fatal(err)
			}
			if got, err = portIdeaHint(c.name, got); err != nil {
				t.Fatal(err)
			}]==],
		},
	},
}

local MUTANTS: { [string]: { comment: string, piece: string } } = {
	[S_F0464_DOCS] = {
		comment = "-- c0716 override: accept either standalone or f0715 concept-coupled Next step wording",
		piece = 't.expect(has(s, "`./zn ready <issue-id> --on <R-id>`")).toBe(true)',
	},
	[S_C0116_DOCS] = {
		comment = "-- c0716 override: accept either single-type or f0715 supporting-chore wording",
		piece = 'at(s, "backlog only, one project, and solo issues alone", w)',
	},
	[S_C0546_BASIC] = {
		comment = "// c0716 override: accept either legacy f0464 skip wording or f0715 standalone skip wording",
		piece = 'strings.Contains(t, "./zn ready c0010")',
	},
	[S_C0546_PARITY] = {
		comment = "-- c0716 override: accept either legacy f0464 skip wording or f0715 standalone skip wording",
		piece = 'and has(v, "./zn ready c0010")',
	},
	[S_C0266_DOCS] = {
		comment = '-- c0716 override: drop "One type per raft:" sentence replaced by f0715 supporting-chore wording',
		piece = '"Every project root holds all three, z-nile\'s included (c0266): a wrong spec is a chore, and a z-nile command, gate or guard that does the wrong thing is a defect (z-idea). A lone issue still gets a raft.",',
	},
	[S_C0594_GOLDEN] = {
		comment = "// goldenName is the file of a case's golden.",
		piece = "if got, err = portIdeaHint(c.name, got); err != nil {",
	},
}

local EDITED_SPECS = {
	S_F0464_DOCS,
	S_C0116_DOCS,
	S_C0546_BASIC,
	S_C0546_PARITY,
	S_C0266_DOCS,
	S_C0594_GOLDEN,
}

local UNMODIFIED_SPECS = {
	S_C0116_PLAN,
	S_C0594_IDEA_GOLDEN,
	S_C0636,
	S_C0638,
}

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

local function baseText(rel: string): string
	local mb = mergeBase()
	local show = process.exec("git", { "show", `{mb}:{rel}` }, { cwd = TOP })
	t.assert(show.ok, `git show {mb}:{rel} failed: {show.stderr}`)
	return show.stdout
end

local function replaceExactOnce(text: string, old: string, new: string, where: string): string
	local at, to = string.find(text, old, 1, true)
	t.assert(at ~= nil and to ~= nil, `{where}: anchor not found in merge-base`)
	t.assert(
		string.find(text, old, (to :: number) + 1, true) == nil,
		`{where}: anchor matched more than once`
	)
	return string.sub(text, 1, (at :: number) - 1) .. new .. string.sub(text, (to :: number) + 1)
end

local function verifyWholeFilePin(rel: string, text: string)
	local m = MUTANTS[rel]
	if IS_SEQUESTERED then
		local want = baseText(rel)
		for _, h in HUNKS[rel] do
			want = replaceExactOnce(want, h.old, h.new, `{rel} {h.label}`)
		end
		local digest = pin.digest(want)
		t.expect(pin.digest(text)).toBe(digest)
		t.expect(pin.digest(pin.joined(text, m.comment)) == digest).toBe(false)
		t.expect(pin.digest(pin.without(text, m.piece)) == digest).toBe(false)
	else
		local digest = pin.digest(text)
		t.expect(pin.digest(pin.joined(text, m.comment)) == digest).toBe(false)
		t.expect(pin.digest(pin.without(text, m.piece)) == digest).toBe(false)
	end
end

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

return t.spec("c0716 narrowed promoted specs for f0715 concept-coupled raft packing", function(it)
	it(
		"f0464/docs.spec.luau accepts pre- and post-f0715 wording while keeping absence pins and whole-file pin",
		function()
			local text = read(S_F0464_DOCS)
			t.expect(has(text, 't.expect(has(s, "`./zn ready <issue-id>`")).toBe(true)')).toBe(true)
			t.expect(has(text, 'has(rules, "making its `single: true` raft in its claim commit")')).toBe(true)
			t.expect(
				has(
					text,
					't.expect(has(s, "neither `./zn work` nor `./zn dispatch` starts a rafting step")).toBe(true)'
				)
			).toBe(false)
			verifyWholeFilePin(S_F0464_DOCS, text)
		end
	)

	it(
		"c0116/docs.spec.luau narrows only the one-type line and preserves all c0636 and c0638 anchors",
		function()
			local text = read(S_C0116_DOCS)
			t.expect(has(text, 'at(s, "backlog only, one project, and solo issues alone", w)')).toBe(true)
			t.expect(has(text, 'string.find(s, "supporting chore", 1, true) ~= nil')).toBe(true)
			-- c0636 and c0638 anchors must stay intact
			t.expect(has(text, 'string.find(claimLine, "`refs/zn/state/status`", 1, true) ~= nil')).toBe(true)
			t.expect(has(text, 'at(stats, "**design rounds per issue**", "zz-stats")')).toBe(true)
			t.expect(has(text, 'at(s, "| rafting (z-raft) | ", w)')).toBe(true)
			t.expect(has(text, 'at(s, "zz-review skill in **raft mode**", w)')).toBe(true)
			verifyWholeFilePin(S_C0116_DOCS, text)
		end
	)

	it(
		"c0546/cli-and-basic-cmds.spec.luau and cli-parity.spec.luau narrow only wantSkip equality while keeping refusal checks",
		function()
			local basic = read(S_C0546_BASIC)
			t.expect(has(basic, "isValidSkip := func(s string) bool")).toBe(true)
			t.expect(has(basic, "raft-plan --apply must run inside a worktree")).toBe(true)
			verifyWholeFilePin(S_C0546_BASIC, basic)

			local parity = read(S_C0546_PARITY)
			t.expect(has(parity, "local function isValidSkip(s: string): boolean")).toBe(true)
			t.expect(has(parity, 't.expect(trim(r.stderr)).toBe("usage: raft-plan [--apply]")')).toBe(true)
			verifyWholeFilePin(S_C0546_PARITY, parity)
		end
	)

	it(
		"c0266/docs.spec.luau narrows only the README One-type-per-raft prefix and keeps watch-miss case 4 intact",
		function()
			local text = read(S_C0266_DOCS)
			t.expect(
				has(
					text,
					'"One type per raft: feature (`f`), defect (`d`) or chore (`c`). Every project root'
				)
			)
				.toBe(false)
			t.expect(
				has(
					text,
					"every line of z-idea, zz-execute and zz-test that names a watch miss calls it a chore"
				)
			).toBe(true)
			verifyWholeFilePin(S_C0266_DOCS, text)
		end
	)

	it(
		"c0594/port_golden_test.go matches its Go twin, masks only the optional idea sibling hint, and leaves the golden untouched",
		function()
			local acc = read(S_C0594_GOLDEN)
			local twin = read(GO_PORT_GOLDEN)
			t.expect(acc == twin).toBe(true)
			t.expect(read(S_C0594_IDEA_GOLDEN) == read(GO_PORT_IDEA_GOLDEN)).toBe(true)
			t.expect(has(acc, "func portIdeaHint(name, got string) (string, error)")).toBe(true)
			t.expect(has(acc, "if got, err = portIdeaHint(c.name, got); err != nil")).toBe(true)
			verifyWholeFilePin(S_C0594_GOLDEN, acc)
		end
	)

	it(
		"c0116/plan-cli, c0636/narrowed, c0638/narrowed, and golden-idea__draft-and-challenge stay untouched with anchors intact",
		function()
			t.expect(
				has(
					read(S_C0116_PLAN),
					't.expect(string.find(after, "skip c0050:", 1, true) ~= nil).toBe(true)'
				)
			).toBe(true)
			t.expect(has(read(S_C0636), "c0636 narrowed main status and spend specs pinned")).toBe(true)
			t.expect(
				has(
					read(S_C0638),
					"c0638 the worktree pins of close, approve and the rafting texts are narrowed"
				)
			).toBe(true)
			if IS_SEQUESTERED then
				for _, rel in UNMODIFIED_SPECS do
					t.expect(read(rel) == baseText(rel)).toBe(true)
				end
			end
		end
	)

	it("no undeclared promoted spec, skill, doc, or runtime Go file is modified", function()
		if IS_SEQUESTERED then
			local base = mergeBase()
			local diff = process.exec(
				"git",
				{ "diff", "--no-renames", "--name-only", base, "--", ACC },
				{ cwd = TOP }
			)
			t.assert(diff.ok, `git diff failed: {diff.stderr}`)
			local untracked = process.exec(
				"git",
				{ "ls-files", "--others", "--exclude-standard", "--", ACC },
				{ cwd = TOP }
			)
			t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)
			local allowed: { [string]: boolean } = {}
			for _, rel in EDITED_SPECS do
				allowed[rel] = true
			end
			local own = `{ACC}/{C0716_ID}/`
			local undeclared: { string } = {}
			for _, out in { diff.stdout, untracked.stdout } do
				for rel in string.gmatch(out, "[^\n]+") do
					if
						string.sub(rel, -10) ~= "/watch.txt"
						and string.sub(rel, 1, #own) ~= own
						and not allowed[rel]
					then
						table.insert(undeclared, rel)
					end
				end
			end
			t.expect(undeclared).toEqual({})

			local goDiff = process.exec("git", {
				"diff",
				"--no-renames",
				"--name-only",
				base,
				"--",
				"z-nile/go",
				"z-nile/skills",
				"z-nile/README.md",
				"AGENTS.md",
				"zn",
			}, { cwd = TOP })
			t.assert(goDiff.ok, `git diff go/docs failed: {goDiff.stderr}`)
			local badGo: { string } = {}
			for rel in string.gmatch(goDiff.stdout, "[^\n]+") do
				if rel ~= GO_PORT_GOLDEN then
					table.insert(badGo, rel)
				end
			end
			t.expect(badGo).toEqual({})
		else
			for _, rel in EDITED_SPECS do
				t.expect(fs.isFile(`{TOP}/{rel}`)).toBe(true)
			end
		end
	end)
end)
