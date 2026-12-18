--!strict
-- c0637 AC1: the five remaining promoted status/spend acceptance specs narrowed for f0617
-- (refs/zn/state/{status,spend}) keep every unaffected assertion under whole-file @tests/lib/pin
-- checks, with zero undeclared promoted-spec edits and zero runtime source changes.
-- Requires only @lune/* and @tests/lib/* (c0460). Read-only over the checkout's own files.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0117_ID = renamed.id("c0117")
local C0467_ID = renamed.id("c0467")
local C0522_ID = renamed.id("c0522")
local C0552_ID = renamed.id("c0552")
local C0637_ID = renamed.id("c0637")

local S_CMD = `{ACC}/{C0522_ID}/cmd-dispatch.spec.luau`
local S_P22 = `{ACC}/{C0522_ID}/parity-cmds.spec.luau`
local S_P52 = `{ACC}/{C0552_ID}/parity-cmds.spec.luau`
local S_SLIM = `{ACC}/{C0467_ID}/slim-skills.spec.luau`
local S_DOCS = `{ACC}/{C0117_ID}/docs.spec.luau`

local ALL_SPECS = { S_CMD, S_P22, S_P52, S_SLIM, S_DOCS }

local CHECK_OF: { [string]: string } = {
	[S_CMD] = `.trackers/z-nile/issues/done/{C0522_ID}/check.sh`,
	[S_P22] = `.trackers/z-nile/issues/done/{C0522_ID}/check.sh`,
	[S_P52] = `.trackers/z-nile/issues/done/{C0552_ID}/check.sh`,
	[S_SLIM] = `.trackers/z-nile/issues/done/{C0467_ID}/check.sh`,
	[S_DOCS] = `.trackers/z-nile/issues/done/{C0117_ID}/check.sh`,
}

type Hunk = { old: string, new: string, label: string }

-- Each hunk's `old` must occur exactly once in the spec's text at the merge base; `new` replaces it.
local HUNKS: { [string]: { Hunk } } = {
	[S_CMD] = {
		{
			label = "host-preparing-stamp",
			old = [==[		doc := gitOut(t, bare, "show", "main:.trackers/up/issues/f0001/f0001.md")
		if !strings.Contains(doc, "status: preparing-") {
			t.Errorf("tracker bare main missing preparing status on f0001:\n%s", doc)
		}]==],
			new = [==[		// c0637 override: the preparing stamp is on bare main or on refs/zn/state/status (f0617)
		doc := gitOut(t, bare, "show", "main:.trackers/up/issues/f0001/f0001.md")
		if !strings.Contains(doc, "status: preparing-") {
			rec := ""
			if gitOut(t, bare, "for-each-ref", "--format=%(refname)", "refs/zn/state/status") != "" {
				rec = strings.ReplaceAll(gitOut(t, bare, "show", "refs/zn/state/status:items/f0001.json"), " ", "")
			}
			blob := gitOut(t, bare, "rev-parse", "main:.trackers/up/issues/f0001/f0001.md")
			if !strings.Contains(rec, "\"state\":\"preparing\"") || !strings.Contains(rec, "\"stamp\":\"preparing-") || !strings.Contains(rec, "\"base_doc_blob\":\""+blob+"\"") {
				t.Errorf("tracker bare main and refs/zn/state/status both missing preparing status on f0001:\n%s\n%s", doc, rec)
			}
		}]==],
		},
	},
	[S_P22] = {
		{
			label = "unblocked-record",
			old = [==[			local prov = fixture.git(bare, { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			t.expect(has(prov, "| unblocked |")).toBe(true)]==],
			new = [==[			-- c0637 override: unblocked is recorded in main's provenance.md or on refs/zn/state/status (f0617)
			local prov =
				fixture.exec(bare, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			if not (prov.ok and has(prov.stdout, "| unblocked |")) then
				local rec = fixture.git(bare, { "show", "refs/zn/state/status:items/c0010.json" })
				t.expect(string.match(rec, '"state"%s*:%s*"([^"]+)"')).toBe("new")
				t.expect(has(rec, '"unblocked"')).toBe(true)
				local who = runZn(wt, { "who", "c0010" })
				t.expect(who.code).toBe(0)
				t.expect(has(who.stdout, "unblocked")).toBe(true)
			end]==],
		},
	},
	[S_P52] = {
		{
			label = "prep-spend-row",
			old = [==[			local spendFiles = fs.readDir(`{wtDir}/.trackers/z-nile/issues/c0010/spend.d`)
			t.expect(#spendFiles).toBe(1)
			local spendTsv = fs.readFile(`{wtDir}/.trackers/z-nile/issues/c0010/spend.d/{spendFiles[1]}`)]==],
			new = [==[			-- c0637 override: the prep row is read from spend.d/ or from refs/zn/state/spend (f0617)
			local spendDir = `{wtDir}/.trackers/z-nile/issues/c0010/spend.d`
			local spendTsv: string
			if fs.isDir(spendDir) then
				local spendFiles = fs.readDir(spendDir)
				t.expect(#spendFiles).toBe(1)
				spendTsv = fs.readFile(`{spendDir}/{spendFiles[1]}`)
			else
				t.expect(fixture.git(origin, { "for-each-ref", "refs/zn/state/spend" })).toBe("")
				local names =
					fixture.git(wtDir, { "ls-tree", "--name-only", "refs/zn/state/spend", "items/c0010/" })
				t.expect(names ~= "").toBe(true)
				local busFiles = string.split(names, "\n")
				t.expect(#busFiles).toBe(1)
				spendTsv = fixture.git(wtDir, { "show", `refs/zn/state/spend:{busFiles[1]}` })
			end]==],
		},
	},
	[S_SLIM] = {
		{
			label = "claim-it-wording",
			old = [==[			-- Replacement naming command, moment, and unprinted publish effect
			t.expect(
				has(
					s1,
					"- **Claim it**: `./zn status <id> preparing` publishes the claim on `origin/main` at once; run it before drafting."
				)
			).toBe(true)]==],
			new = [==[			-- Replacement naming command, moment, and unprinted publish effect
			-- c0637 override: the claim publishes on `origin/main` or on `refs/zn/state/status` (f0617)
			local claimLine = string.match(s1, "%- %*%*Claim it%*%*:[^\n]+") or ""
			t.expect(has(claimLine, "- **Claim it**: `./zn status <id> preparing`")).toBe(true)
			t.expect(
				has(claimLine, "publishes the claim on `origin/main` at once")
					or has(claimLine, "`refs/zn/state/status`")
			).toBe(true)
			t.expect(has(claimLine, "run it before drafting.")).toBe(true)]==],
		},
	},
	[S_DOCS] = {
		{
			label = "dispatcher-spend-rows",
			old = [==[		at(rules, "| the dispatcher's own spend rows | `zn-dispatch` |", "zz-rules worktree table")]==],
			new = [==[		-- c0637 override: the dispatcher's spend rows go to the `zn-dispatch` worktree or to refs/zn/state/spend (f0617)
		if not string.find(rules, "| the dispatcher's own spend rows | `zn-dispatch` |", 1, true) then
			local spendBullet = string.match(d, "\n%- %*%*Spend%.%*%*[^\n]+") or ""
			at(spendBullet, "`refs/zn/state/spend`", "zz-rules Dispatch Spend")
			absent(spendBullet, "on the `zn-dispatch` branch", "zz-rules Dispatch Spend")
		end]==],
		},
	},
}

-- The careless edits the whole-file pin must notice: a check swallowed by the comment above it, and a check deleted.
local MUTANTS: { [string]: { comment: string, piece: string } } = {
	[S_CMD] = {
		comment = "// c0637 override: the preparing stamp is on bare main or on refs/zn/state/status (f0617)",
		piece = [==[blob := gitOut(t, bare, "rev-parse", "main:.trackers/up/issues/f0001/f0001.md")]==],
	},
	[S_P22] = {
		comment = "-- c0637 override: unblocked is recorded in main's provenance.md or on refs/zn/state/status (f0617)",
		piece = [==[t.expect(has(rec, '"unblocked"')).toBe(true)]==],
	},
	[S_P52] = {
		comment = "-- c0637 override: the prep row is read from spend.d/ or from refs/zn/state/spend (f0617)",
		piece = [==[spendTsv = fixture.git(wtDir, { "show", `refs/zn/state/spend:{busFiles[1]}` })]==],
	},
	[S_SLIM] = {
		comment = "-- c0637 override: the claim publishes on `origin/main` or on `refs/zn/state/status` (f0617)",
		piece = [==[t.expect(has(claimLine, "run it before drafting.")).toBe(true)]==],
	},
	[S_DOCS] = {
		comment = "-- c0637 override: the dispatcher's spend rows go to the `zn-dispatch` worktree or to refs/zn/state/spend (f0617)",
		piece = [==[at(spendBullet, "`refs/zn/state/spend`", "zz-rules Dispatch Spend")]==],
	},
}

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in the merge-base text`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in the merge-base text`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

-- the finished item's check.sh still names the spec, so the narrowed spec keeps running for its owner
local function checkNames(specRel: string): boolean
	local base = string.match(specRel, "[^/]+$") :: string
	return has(fs.readFile(`{TOP}/{CHECK_OF[specRel]}`), base)
end

local function verifyWholeFilePin(specRel: string, text: string)
	local m = MUTANTS[specRel]
	local want = text
	if IS_SEQUESTERED then
		local baseSha = mergeBase()
		local show = process.exec("git", { "show", `{baseSha}:{specRel}` }, { cwd = TOP })
		t.assert(show.ok, `git show {baseSha}:{specRel} failed: {show.stderr}`)
		want = show.stdout
		for _, h in HUNKS[specRel] do
			want = replaceExactOnce(want, h.old, h.new, `{specRel} {h.label}`)
		end
	end
	local wantDigest = pin.digest(want)
	t.expect(pin.digest(text)).toBe(wantDigest)
	t.expect(pin.digest(pin.joined(text, m.comment)) == wantDigest).toBe(false)
	t.expect(pin.digest(pin.without(text, m.piece)) == wantDigest).toBe(false)
end

local function narrowed(specRel: string, present: { string }, gone: { string })
	t.expect(fs.isFile(`{TOP}/{specRel}`)).toBe(true)
	t.expect(checkNames(specRel)).toBe(true)
	local text = fs.readFile(`{TOP}/{specRel}`)
	for _, needle in present do
		t.expect(has(text, needle)).toBe(true)
	end
	for _, needle in gone do
		t.expect(has(text, needle)).toBe(false)
	end
	verifyWholeFilePin(specRel, text)
end

return t.spec("c0637 narrowed remaining status and spend specs pinned", function(it)
	it(
		"c0522/cmd-dispatch.spec.luau accepts the host preparing stamp on bare main or refs/zn/state/status while preserving the host isolation assertions",
		function()
			narrowed(S_CMD, {
				[==[rec = strings.ReplaceAll(gitOut(t, bare, "show", "refs/zn/state/status:items/f0001.json"), " ", "")]==],
				[==[!strings.Contains(rec, "\"base_doc_blob\":\""+blob+"\"")]==],
				[==[t.Error("host git history or worktree changed under hostile process env")]==],
			}, {
				[==[t.Errorf("tracker bare main missing preparing status on f0001:\n%s", doc)]==],
			})
		end
	)

	it(
		"c0522/parity-cmds.spec.luau accepts unblocked in main provenance.md or refs/zn/state/status while preserving status and close assertions",
		function()
			narrowed(S_P22, {
				[==[fixture.git(bare, { "show", "refs/zn/state/status:items/c0010.json" })]==],
				[==[local who = runZn(wt, { "who", "c0010" })]==],
				[==[t.expect(has(clPub.stdout, "closed c0010 on origin/main")).toBe(true)]==],
			}, {
				[==[t.expect(has(prov, "| unblocked |")).toBe(true)]==],
			})
		end
	)

	it(
		"c0552/parity-cmds.spec.luau reads the prep spend row from spend.d or refs/zn/state/spend while preserving the no-push and row-format assertions",
		function()
			narrowed(S_P52, {
				[==["ls-tree", "--name-only", "refs/zn/state/spend", "items/c0010/"]==],
				[==[t.expect(fixture.git(origin, { "for-each-ref", "refs/zn/state/spend" })).toBe("")]==],
				[==[t.expect(trim(fixture.git(origin, { "rev-parse", "main" }))).toBe(originTip)]==],
				[==[t.expect(has(spendTsv, "\tparity-run\t0\t0\ttest\t")).toBe(true)]==],
			}, {
				[==[local spendFiles = fs.readDir(`{wtDir}/.trackers/z-nile/issues/c0010/spend.d`)]==],
			})
		end
	)

	it(
		"c0467/slim-skills.spec.luau accepts origin/main or refs/zn/state/status on z-design Claim it while preserving the other slim-skill pins",
		function()
			narrowed(S_SLIM, {
				[==[has(claimLine, "`refs/zn/state/status`")]==],
				[==[t.expect(has(s1, "Give a claim back with `./zn status <id> new`.")).toBe(true)]==],
				[==[(carried: it edits the local document)]==],
			}, {
				[==["- **Claim it**: `./zn status <id> preparing` publishes the claim on `origin/main` at once; run it before drafting."]==],
			})
		end
	)

	it(
		"c0117/docs.spec.luau accepts the zn-dispatch worktree row or refs/zn/state/spend for dispatcher spend while preserving the other doc pins",
		function()
			narrowed(S_DOCS, {
				[==[at(spendBullet, "`refs/zn/state/spend`", "zz-rules Dispatch Spend")]==],
				[==[absent(spendBullet, "on the `zn-dispatch` branch", "zz-rules Dispatch Spend")]==],
				[==[at(rules, "and a tenth, model, once any row of the file records the model", "zz-rules Spend")]==],
			}, {
				[==[at(rules, "| the dispatcher's own spend rows | `zn-dispatch` |", "zz-rules worktree table")]==],
			})
		end
	)

	it(
		"no undeclared promoted acceptance spec is changed and runtime engine, Go or skill sources stay untouched",
		function()
			if not IS_SEQUESTERED then
				-- after promotion the merge base is gone: the five narrowed specs exist and keep their pins (cases above)
				t.expect(#ALL_SPECS).toBe(5)
				for _, rel in ALL_SPECS do
					t.expect(fs.isFile(`{TOP}/{rel}`)).toBe(true)
				end
				return
			end
			local baseSha = mergeBase()
			local diff = process.exec(
				"git",
				{ "diff", "--no-renames", "--name-only", baseSha, "--", ACC },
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
			for _, rel in ALL_SPECS do
				allowed[rel] = true
			end
			local ownPrefix = `{ACC}/{C0637_ID}/`
			local undeclared: { string } = {}
			for _, out in { diff.stdout, untracked.stdout } do
				for rel in string.gmatch(out, "[^\n]+") do
					if string.sub(rel, 1, #ownPrefix) ~= ownPrefix and not allowed[rel] then
						table.insert(undeclared, rel)
					end
				end
			end
			t.expect(undeclared).toEqual({})
			local runtime = process.exec("git", {
				"diff",
				"--no-renames",
				"--name-only",
				baseSha,
				"--",
				"z-nile/engine",
				"z-nile/go",
				"z-nile/skills",
				"z-nile/lib",
				"zn",
			}, { cwd = TOP })
			t.assert(runtime.ok, `git diff runtime failed: {runtime.stderr}`)
			t.expect(trim(runtime.stdout)).toBe("")
		end
	)
end)
