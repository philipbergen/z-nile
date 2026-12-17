--!strict
-- c0636 AC1: the nine promoted status/claim/spend acceptance specs narrowed for f0617
-- preserve all unaffected assertions under whole-file @tests/lib/pin checks, with zero
-- undeclared promoted-spec edits and zero runtime source changes.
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
local C0053_ID = renamed.id("c0053")
local C0116_ID = renamed.id("c0116")
local C0522_ID = renamed.id("c0522")
local C0552_ID = renamed.id("c0552")
local C0636_ID = renamed.id("c0636")

local S_CLAIM = `{ACC}/{C0053_ID}/commands-claim.spec.luau`
local S_PREP = `{ACC}/{C0053_ID}/commands-prep.spec.luau`
local S_CLAIMS = `{ACC}/{C0116_ID}/claims.spec.luau`
local S_DOCS = `{ACC}/{C0116_ID}/docs.spec.luau`
local S_DESIGN = `{ACC}/{C0116_ID}/issue-design.spec.luau`
local S_PLAN = `{ACC}/{C0116_ID}/plan-cli.spec.luau`
local S_RECOMBINE = `{ACC}/{C0116_ID}/recombine.spec.luau`
local S_NSC = `{ACC}/{C0522_ID}/new-status-close.spec.luau`
local S_SPEND = `{ACC}/{C0552_ID}/record-spend.spec.luau`

local C0053_CHECK = `.trackers/z-nile/issues/done/{C0053_ID}/check.sh`
local C0116_CHECK = `.trackers/z-nile/issues/done/{C0116_ID}/check.sh`
local C0522_CHECK = `.trackers/z-nile/issues/done/{C0522_ID}/check.sh`
local C0552_CHECK = `.trackers/z-nile/issues/done/{C0552_ID}/check.sh`

type Hunk = { old: string, new: string, label: string }

local HUNKS: { [string]: { Hunk } } = {
	[S_CLAIM] = {
		{
			label = "helpers",
			old = [==[local function onOrigin(path: string): string? -- the file's text on origin's main, or nil
	local r = fixture.exec(origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end]==],
			new = [==[local function onOrigin(path: string): string? -- the file's text on origin's main, or nil
	local r = fixture.exec(origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end
local function stateRefTip(): string -- refs/zn/state/status tip on origin, or ""
	local r = fixture.exec(origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
	return if r.ok then (string.gsub(r.stdout, "%s+$", "")) else ""
end
-- status stamp from refs/zn/state/status (f0617) or origin/main
local function originStamp(id: string, path: string): string
	local rec = fixture.exec(origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	if rec.ok then
		local baseBlob = string.match(rec.stdout, '"base_doc_blob"%s*:%s*"([^"]+)"')
		local curBlob = fixture.exec(origin, "git", { "rev-parse", `main:{path}` })
		if baseBlob ~= nil and curBlob.ok and (string.gsub(curBlob.stdout, "%s+$", "")) == baseBlob then
			local stamp = string.match(rec.stdout, '"stamp"%s*:%s*"([^"]+)"')
			if stamp then
				return stamp
			end
		end
	end
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
		},
		{
			label = "new-raft-stamps",
			old = [==[		local before = git(origin, { "rev-parse", "main" })
		local r = tr(cap, { "new", "raft", "chore", "demo", "c0240", "c0250", "--project", "pickman" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "c0250")).toBe(true)
		t.expect(has(r.stderr, "preparing")).toBe(true)
		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		t.expect(has(onOrigin(".trackers/pickman/issues/c0240/c0240.md"), "status: new")).toBe(true)
		t.expect(onOrigin(".trackers/pickman/rafts/R0010/R0010.md")).toBe(nil)
		trOk(cap, { "new", "raft", "chore", "demo", "c0240", "--single", "--project", "pickman" })
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local raft = onOrigin(".trackers/pickman/rafts/R0010/R0010.md")
		t.expect(has(raft, "status: preparing")).toBe(true)
		t.expect(has(raft, "issues: [c0240]")).toBe(true)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local member = onOrigin(".trackers/pickman/issues/c0240/c0240.md")
		t.expect(has(member, "status: preparing")).toBe(true)]==],
			new = [==[		local before = git(origin, { "rev-parse", "main" })
		local beforeBus = stateRefTip()
		local r = tr(cap, { "new", "raft", "chore", "demo", "c0240", "c0250", "--project", "pickman" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "c0250")).toBe(true)
		t.expect(has(r.stderr, "preparing")).toBe(true)
		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)
		t.expect(stateRefTip()).toBe(beforeBus)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		-- c0636 override: accept status stamps from either origin/main or refs/zn/state/status (f0617)
		t.expect(string.sub(originStamp("c0240", ".trackers/pickman/issues/c0240/c0240.md"), 1, 3))
			.toBe("new")
		t.expect(onOrigin(".trackers/pickman/rafts/R0010/R0010.md")).toBe(nil)
		trOk(cap, { "new", "raft", "chore", "demo", "c0240", "--single", "--project", "pickman" })
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local raft = onOrigin(".trackers/pickman/rafts/R0010/R0010.md")
		t.expect(string.sub(originStamp("R0010", ".trackers/pickman/rafts/R0010/R0010.md"), 1, 9))
			.toBe("preparing")
		t.expect(has(raft, "issues: [c0240]")).toBe(true)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local member = onOrigin(".trackers/pickman/issues/c0240/c0240.md")
		t.expect(string.sub(originStamp("c0240", ".trackers/pickman/issues/c0240/c0240.md"), 1, 9))
			.toBe("preparing")]==],
		},
		{
			label = "prepared-before",
			old = [==[		local before = git(origin, { "rev-parse", "main" })
		-- it refuses while the design is not ready: the two fields move together]==],
			new = [==[		local before = git(origin, { "rev-parse", "main" })
		local beforeBus = stateRefTip()
		-- it refuses while the design is not ready: the two fields move together]==],
		},
		{
			label = "prepared-after",
			old = [==[		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		t.expect(has(onOrigin(".trackers/pickman/issues/c0240/c0240.md"), "status: preparing")).toBe(true)]==],
			new = [==[		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)
		t.expect(stateRefTip()).toBe(beforeBus)
		-- c0120 / c0636 override: accept origin/main or refs/zn/state/status (f0617)
		t.expect(string.sub(originStamp("c0240", ".trackers/pickman/issues/c0240/c0240.md"), 1, 9))
			.toBe("preparing")]==],
		},
		{
			label = "refusal-wording",
			old = [==[		local before = git(origin, { "rev-parse", "main" })
		local r = tr(cap, { "status", "c0240", "preparing" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr, "is preparing on origin/main")).toBe(true)
		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)]==],
			new = [==[		local before = git(origin, { "rev-parse", "main" })
		local beforeBus = stateRefTip()
		local r = tr(cap, { "status", "c0240", "preparing" })
		t.expect(r.ok).toBe(false)
		-- c0636 override: accept either origin/main or refs/zn/state/status refusal wording (f0617)
		t.expect(
			has(r.stderr, "is preparing on origin/main")
				or has(r.stderr, "is preparing on refs/zn/state/status")
		).toBe(true)
		t.expect(git(origin, { "rev-parse", "main" })).toBe(before)
		t.expect(stateRefTip()).toBe(beforeBus)]==],
		},
	},
	[S_PREP] = {
		{
			label = "helpers",
			old = [==[local function onOrigin(path: string): string? -- the file's text on origin's main, or nil
	local r = fixture.exec(origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end]==],
			new = [==[local function onOrigin(path: string): string? -- the file's text on origin's main, or nil
	local r = fixture.exec(origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end
local function stateRefTip(): string
	local r = fixture.exec(origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
	return if r.ok then (string.gsub(r.stdout, "%s+$", "")) else ""
end
local function stateStatusRecord(id: string): string?
	local r = fixture.exec(origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	return if r.ok then r.stdout else nil
end
local function stateChanged(beforeBus: string): { string }
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return {}
	end
	local out = if beforeBus == ""
		then git(origin, { "ls-tree", "-r", "--name-only", afterBus })
		else git(origin, { "diff", "--name-only", beforeBus, afterBus })
	if out == "" then
		return {}
	end
	local list = string.split(out, "\n")
	table.sort(list)
	return list
end
local function stateCommitCount(beforeBus: string): string
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return "0"
	end
	return if beforeBus == ""
		then git(origin, { "rev-list", "--count", afterBus })
		else git(origin, { "rev-list", "--count", `{beforeBus}..{afterBus}` })
end
local function originStamp(id: string, path: string): string
	local rec = stateStatusRecord(id)
	if rec then
		local baseBlob = string.match(rec, '"base_doc_blob"%s*:%s*"([^"]+)"')
		local curBlob = fixture.exec(origin, "git", { "rev-parse", `main:{path}` })
		if baseBlob ~= nil and curBlob.ok and (string.gsub(curBlob.stdout, "%s+$", "")) == baseBlob then
			local stamp = string.match(rec, '"stamp"%s*:%s*"([^"]+)"')
			if stamp then
				return stamp
			end
		end
	end
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
		},
		{
			label = "abandon-commit",
			old = [==[		local before = git(origin, { "rev-parse", "main" })
		trOk(cap, { "status", rz, "new" })
		local files = git(origin, { "diff", "--name-only", before, "main" })
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		t.expect(has(files, `.trackers/pickman/rafts/{rz}/{rz}.md`)).toBe(true)
		t.expect(has(files, `.trackers/pickman/issues/{zeta}/{zeta}.md`)).toBe(true)
		-- c0282 override: the member's record (the unblocked row) rides the same commit
		t.expect(has(files, `.trackers/pickman/issues/{zeta}/provenance.md`)).toBe(true)
		t.expect(#string.split(files, "\n")).toBe(3)
		t.expect(git(origin, { "rev-list", "--count", `{before}..main` })).toBe("1")]==],
			new = [==[		local before = git(origin, { "rev-parse", "main" })
		local beforeBus = stateRefTip()
		trOk(cap, { "status", rz, "new" })
		-- c0636 override: accept one atomic commit on either origin/main or refs/zn/state/status (f0617)
		if git(origin, { "rev-parse", "main" }) ~= before then
			local files = git(origin, { "diff", "--name-only", before, "main" })
			-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
			t.expect(has(files, `.trackers/pickman/rafts/{rz}/{rz}.md`)).toBe(true)
			t.expect(has(files, `.trackers/pickman/issues/{zeta}/{zeta}.md`)).toBe(true)
			-- c0282 override: the member's record (the unblocked row) rides the same commit
			t.expect(has(files, `.trackers/pickman/issues/{zeta}/provenance.md`)).toBe(true)
			t.expect(#string.split(files, "\n")).toBe(3)
			t.expect(git(origin, { "rev-list", "--count", `{before}..main` })).toBe("1")
		else
			local wantBus = { `items/{rz}.json`, `items/{zeta}.json` }
			table.sort(wantBus)
			t.expect(stateChanged(beforeBus)).toEqual(wantBus)
			t.expect(stateCommitCount(beforeBus)).toBe("1")
			t.expect(has(stateStatusRecord(zeta), '"unblocked"')).toBe(true)
		end]==],
		},
		{
			label = "reopen-stamp",
			old = [==[		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local a = onOrigin(`.trackers/pickman/rafts/{rz}/{rz}.md`)
		t.expect(string.match(a or "", "\nstatus: preparing%-%a+%-%a+%-%a+\n") ~= nil).toBe(true)]==],
			new = [==[		-- c0120 / c0636 override: read fresh preparing stamp from refs/zn/state/status (f0617) or origin/main
		local a = originStamp(rz, `.trackers/pickman/rafts/{rz}/{rz}.md`)
		t.expect(string.match(a, "^preparing%-%a+%-%a+%-%a+$") ~= nil).toBe(true)]==],
		},
		{
			label = "legacy-draft-raft-claim",
			old = [==[			-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
			t.expect(has(onOrigin(".trackers/pickman/rafts/R0800/R0800.md"), "status: preparing-")).toBe(true)
			t.expect(has(onOrigin(".trackers/pickman/issues/c0801/c0801.md"), "status: preparing-"))
				.toBe(true)]==],
			new = [==[			-- c0120 / c0636 override: accept preparing stamp on refs/zn/state/status (f0617) or origin/main
			t.expect(
				string.match(originStamp("R0800", ".trackers/pickman/rafts/R0800/R0800.md"), "^preparing%-")
					~= nil
			).toBe(true)
			t.expect(
				string.match(originStamp("c0801", ".trackers/pickman/issues/c0801/c0801.md"), "^preparing%-")
					~= nil
			).toBe(true)]==],
		},
	},
	[S_CLAIMS] = {
		{
			label = "originStatus-helpers",
			old = [==[local function originStatus(path: string): string
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
			new = [==[local function stateRefTip(): string
	local r = fixture.exec(f.origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
	return if r.ok then (string.gsub(r.stdout, "%s+$", "")) else ""
end
local function stateStatusRecord(id: string): string?
	local r = fixture.exec(f.origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	return if r.ok then r.stdout else nil
end
local function stateChanged(beforeBus: string): { string }
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return {}
	end
	local out = if beforeBus == ""
		then fixture.git(f.origin, { "ls-tree", "-r", "--name-only", afterBus })
		else fixture.git(f.origin, { "diff", "--name-only", beforeBus, afterBus })
	if out == "" then
		return {}
	end
	local list = string.split(out, "\n")
	table.sort(list)
	return list
end
local function stateCommitCount(beforeBus: string): string
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return "0"
	end
	return if beforeBus == ""
		then fixture.git(f.origin, { "rev-list", "--count", afterBus })
		else fixture.git(f.origin, { "rev-list", "--count", `{beforeBus}..{afterBus}` })
end
-- c0636 override: read backlog status stamps from refs/zn/state/status (when base_doc_blob matches main) or origin/main
local function originStatus(path: string): string
	if not has(path, "/active/") and not has(path, "/done/") then
		local id = string.match(path, "/([fdcR]%d+)%.md$")
		if id then
			local rec = stateStatusRecord(id)
			if rec then
				local baseBlob = string.match(rec, '"base_doc_blob"%s*:%s*"([^"]+)"')
				local curBlob = fixture.exec(f.origin, "git", { "rev-parse", `main:{path}` })
				if
					baseBlob ~= nil
					and curBlob.ok
					and (string.gsub(curBlob.stdout, "%s+$", "")) == baseBlob
				then
					local stamp = string.match(rec, '"stamp"%s*:%s*"([^"]+)"')
					if stamp then
						return stamp
					end
				end
			end
		end
	end
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
		},
		{
			label = "refused-bus-invariant",
			old = [==[local function refused(cwd: string, args: { string }, ...: string)
	local before = tip()
	local r = tr(cwd, args)
	t.expect(r.ok).toBe(false)
	for _, needle in { ... } do
		if not has(r.stderr, needle) then
			error(`{table.concat(args, " ")}: stderr lacks {needle}: {r.stderr}`, 2)
		end
	end
	t.expect(tip()).toBe(before)
end]==],
			new = [==[local function refused(cwd: string, args: { string }, ...: string)
	local before = tip()
	local beforeBus = stateRefTip()
	local r = tr(cwd, args)
	t.expect(r.ok).toBe(false)
	for _, needle in { ... } do
		if not has(r.stderr, needle) then
			error(`{table.concat(args, " ")}: stderr lacks {needle}: {r.stderr}`, 2)
		end
	end
	t.expect(tip()).toBe(before)
	t.expect(stateRefTip()).toBe(beforeBus)
end]==],
		},
		{
			label = "release-R2",
			old = [==[				local before = tip()
				local c10 = onOrigin(".trackers/pickman/issues/c0010/c0010.md")
				trOk(B, { "release", R2 })
				local changed =
					string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
				t.expect(changed).toEqual({ `.trackers/pickman/rafts/{R2}/{R2}.md` })
				t.expect(fixture.git(f.origin, { "rev-list", "--count", `{before}..main` })).toBe("1")]==],
			new = [==[				local before = tip()
				local beforeBus = stateRefTip()
				local c10 = onOrigin(".trackers/pickman/issues/c0010/c0010.md")
				trOk(B, { "release", R2 })
				-- c0636 override: accept release commit on either origin/main or refs/zn/state/status (f0617)
				if tip() ~= before then
					local changed =
						string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
					t.expect(changed).toEqual({ `.trackers/pickman/rafts/{R2}/{R2}.md` })
					t.expect(fixture.git(f.origin, { "rev-list", "--count", `{before}..main` })).toBe("1")
				else
					t.expect(stateChanged(beforeBus)).toEqual({ `items/{R2}.json` })
					t.expect(stateCommitCount(beforeBus)).toBe("1")
				end]==],
		},
		{
			label = "fold-claim",
			old = [==[				local before = tip()
				local texts: { [string]: string? } = {}
				for _, id in { "c0010", "c0020", "c0040" } do
					texts[id] = onOrigin(`.trackers/pickman/issues/{id}/{id}.md`)
				end
				trOk(C, { "fold", R, "c0040" })
				t.expect(fixture.git(f.origin, { "diff", "--name-only", before, "main" }))
					.toBe(`.trackers/pickman/rafts/{R}/{R}.md`)]==],
			new = [==[				local before = tip()
				local beforeBus = stateRefTip()
				local texts: { [string]: string? } = {}
				for _, id in { "c0010", "c0020", "c0040" } do
					texts[id] = onOrigin(`.trackers/pickman/issues/{id}/{id}.md`)
				end
				trOk(C, { "fold", R, "c0040" })
				-- c0636 override: accept fold claim on either origin/main or refs/zn/state/status (f0617)
				if tip() ~= before then
					t.expect(fixture.git(f.origin, { "diff", "--name-only", before, "main" }))
						.toBe(`.trackers/pickman/rafts/{R}/{R}.md`)
				else
					t.expect(stateChanged(beforeBus)).toEqual({ `items/{R}.json` })
				end]==],
		},
		{
			label = "second-fold-noop",
			old = [==[				-- this checkout's own claim is resumed: a second fold publishes nothing
				local mid = tip()
				trOk(C, { "fold", R, "c0060" })
				t.expect(tip()).toBe(mid)]==],
			new = [==[				-- this checkout's own claim is resumed: a second fold publishes nothing
				local mid = tip()
				local midBus = stateRefTip()
				trOk(C, { "fold", R, "c0060" })
				t.expect(tip()).toBe(mid)
				t.expect(stateRefTip()).toBe(midBus)]==],
		},
		{
			label = "release-RV",
			old = [==[				local before = tip()
				trOk(O, { "release", RV })
				local changed =
					string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
				table.sort(changed)
				t.expect(changed).toEqual({
					".trackers/pickman/issues/c0025/c0025.md",
					".trackers/pickman/issues/c0026/c0026.md",
					`.trackers/pickman/rafts/{RV}/{RV}.md`,
				})]==],
			new = [==[				local before = tip()
				local beforeBus = stateRefTip()
				trOk(O, { "release", RV })
				-- c0636 override: accept release commit on either origin/main or refs/zn/state/status (f0617)
				if tip() ~= before then
					local changed =
						string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
					table.sort(changed)
					t.expect(changed).toEqual({
						".trackers/pickman/issues/c0025/c0025.md",
						".trackers/pickman/issues/c0026/c0026.md",
						`.trackers/pickman/rafts/{RV}/{RV}.md`,
					})
				else
					local wantBus = { `items/{RV}.json`, "items/c0025.json", "items/c0026.json" }
					table.sort(wantBus)
					t.expect(stateChanged(beforeBus)).toEqual(wantBus)
				end]==],
		},
	},
	[S_DOCS] = {
		{
			label = "claim-it-wording",
			old = [==[		at(s, "- **Claim it**: `./zn status <id> preparing` publishes the claim on `origin/main` at once", w)]==],
			new = [==[		-- c0636 override: accept either legacy origin/main or f0617 refs/zn/state/status claim wording
		at(s, "- **Claim it**: `./zn status <id> preparing`", w)
		local claimLine = string.match(s, "%- %*%*Claim it%*%*:[^\n]+") or ""
		t.expect(
			string.find(claimLine, "publishes the claim on `origin/main` at once", 1, true) ~= nil
				or string.find(claimLine, "`refs/zn/state/status`", 1, true) ~= nil
		).toBe(true)]==],
		},
	},
	[S_DESIGN] = {
		{
			label = "helpers",
			old = [==[local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end]==],
			new = [==[local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end
local function stateRefTip(origin: string): string
	local r = fixture.exec(origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
	return if r.ok then (string.gsub(r.stdout, "%s+$", "")) else ""
end
local function stateStatusRecord(origin: string, id: string): string?
	local r = fixture.exec(origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	return if r.ok then r.stdout else nil
end
local function stateChanged(origin: string, beforeBus: string): { string }
	local afterBus = stateRefTip(origin)
	if afterBus == "" or afterBus == beforeBus then
		return {}
	end
	local out = if beforeBus == ""
		then fixture.git(origin, { "ls-tree", "-r", "--name-only", afterBus })
		else fixture.git(origin, { "diff", "--name-only", beforeBus, afterBus })
	if out == "" then
		return {}
	end
	local list = string.split(out, "\n")
	table.sort(list)
	return list
end
local function readItemSpend(wt: string, dir: string, id: string): string
	if fs.isDir(`{dir}/spend.d`) then
		local names = fs.readDir(`{dir}/spend.d`)
		table.sort(names)
		if #names > 0 then
			return fs.readFile(`{dir}/spend.d/{names[#names]}`)
		end
	end
	local listed =
		fixture.exec(wt, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend", `items/{id}` })
	if listed.ok then
		local paths: { string } = {}
		for line in string.gmatch(listed.stdout, "[^\n]+") do
			table.insert(paths, line)
		end
		table.sort(paths)
		if #paths > 0 then
			local shown = fixture.exec(wt, "git", { "show", `refs/zn/state/spend:{paths[#paths]}` })
			if shown.ok then
				return shown.stdout
			end
		end
	end
	return ""
end]==],
		},
		{
			label = "claim-issue-alone",
			old = [==[		local before = fixture.git(f.origin, { "rev-parse", "main" })
		trackerfix.trOk(f, wt, { "status", id, "preparing" })
		local changed = fixture.git(f.origin, { "diff", "--name-only", before, "main" })
		t.expect(changed).toBe(`.trackers/pickman/issues/{id}/{id}.md`)]==],
			new = [==[		local before = fixture.git(f.origin, { "rev-parse", "main" })
		local beforeBus = stateRefTip(f.origin)
		trackerfix.trOk(f, wt, { "status", id, "preparing" })
		-- c0636 override: accept issue-only claim on either origin/main or refs/zn/state/status (f0617)
		if fixture.git(f.origin, { "rev-parse", "main" }) ~= before then
			local changed = fixture.git(f.origin, { "diff", "--name-only", before, "main" })
			t.expect(changed).toBe(`.trackers/pickman/issues/{id}/{id}.md`)
		else
			t.expect(stateChanged(f.origin, beforeBus)).toEqual({ `items/{id}.json` })
			t.expect(has(stateStatusRecord(f.origin, id), '"preparing"')).toBe(true)
		end]==],
		},
		{
			label = "design-review-spend",
			old = [==[		local names = fs.readDir(`{dir}/spend.d`)
		table.sort(names)
		local spent = fs.readFile(`{dir}/spend.d/{names[#names]}`)]==],
			new = [==[		-- c0636 override: accept spend row in spend.d/ or refs/zn/state/spend (f0617)
		local spent = readItemSpend(wt, dir, id)]==],
		},
		{
			label = "prepared-carried",
			old = [==[		local mid = fixture.git(f.origin, { "rev-parse", "main" })
		trackerfix.trOk(f, wt, { "status", id, "prepared" })
		t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(mid)]==],
			new = [==[		local mid = fixture.git(f.origin, { "rev-parse", "main" })
		local midBus = stateRefTip(f.origin)
		trackerfix.trOk(f, wt, { "status", id, "prepared" })
		t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(mid)
		t.expect(stateRefTip(f.origin)).toBe(midBus)]==],
		},
	},
	[S_PLAN] = {
		{
			label = "originStamp-helper",
			old = [==[local function onOrigin(path: string): string?
	local r = fixture.exec(f.origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end]==],
			new = [==[local function onOrigin(path: string): string?
	local r = fixture.exec(f.origin, "git", { "show", `main:{path}` })
	return if r.ok then r.stdout else nil
end
local function originStamp(id: string, path: string): string
	local rec = fixture.exec(f.origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	if rec.ok then
		local baseBlob = string.match(rec.stdout, '"base_doc_blob"%s*:%s*"([^"]+)"')
		local curBlob = fixture.exec(f.origin, "git", { "rev-parse", `main:{path}` })
		if baseBlob ~= nil and curBlob.ok and (string.gsub(curBlob.stdout, "%s+$", "")) == baseBlob then
			local stamp = string.match(rec.stdout, '"stamp"%s*:%s*"([^"]+)"')
			if stamp then
				return stamp
			end
		end
	end
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
		},
		{
			label = "R0030-claim",
			old = [==[		t.expect(
			string.match(onOrigin(".trackers/pickman/rafts/R0030/R0030.md") or "", "\nstatus: preparing%-")
				~= nil
		).toBe(true)]==],
			new = [==[		-- c0636 override: accept R0030 preparing stamp from refs/zn/state/status (f0617) or origin/main
		t.expect(
			string.match(originStamp("R0030", ".trackers/pickman/rafts/R0030/R0030.md"), "^preparing%-")
				~= nil
		)
			.toBe(true)]==],
		},
	},
	[S_RECOMBINE] = {
		{
			label = "originStatus-helpers",
			old = [==[local function originStatus(path: string): string
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
			new = [==[local function stateRefTip(): string
	local r = fixture.exec(f.origin, "git", { "rev-parse", "--verify", "refs/zn/state/status" })
	return if r.ok then (string.gsub(r.stdout, "%s+$", "")) else ""
end
local function stateStatusRecord(id: string): string?
	local r = fixture.exec(f.origin, "git", { "show", `refs/zn/state/status:items/{id}.json` })
	return if r.ok then r.stdout else nil
end
local function stateChanged(beforeBus: string): { string }
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return {}
	end
	local out = if beforeBus == ""
		then fixture.git(f.origin, { "ls-tree", "-r", "--name-only", afterBus })
		else fixture.git(f.origin, { "diff", "--name-only", beforeBus, afterBus })
	if out == "" then
		return {}
	end
	local list = string.split(out, "\n")
	table.sort(list)
	return list
end
local function stateCommitCount(beforeBus: string): string
	local afterBus = stateRefTip()
	if afterBus == "" or afterBus == beforeBus then
		return "0"
	end
	return if beforeBus == ""
		then fixture.git(f.origin, { "rev-list", "--count", afterBus })
		else fixture.git(f.origin, { "rev-list", "--count", `{beforeBus}..{afterBus}` })
end
-- c0636 override: read backlog status stamps from refs/zn/state/status (when base_doc_blob matches main) or origin/main
local function originStatus(path: string): string
	if not has(path, "/active/") and not has(path, "/done/") then
		local id = string.match(path, "/([fdcR]%d+)%.md$")
		if id then
			local rec = stateStatusRecord(id)
			if rec then
				local baseBlob = string.match(rec, '"base_doc_blob"%s*:%s*"([^"]+)"')
				local curBlob = fixture.exec(f.origin, "git", { "rev-parse", `main:{path}` })
				if
					baseBlob ~= nil
					and curBlob.ok
					and (string.gsub(curBlob.stdout, "%s+$", "")) == baseBlob
				then
					local stamp = string.match(rec, '"stamp"%s*:%s*"([^"]+)"')
					if stamp then
						return stamp
					end
				end
			end
		end
	end
	return string.match(onOrigin(path) or "", "\nstatus: (%S+)\n") or ""
end]==],
		},
		{
			label = "refused-bus-invariant",
			old = [==[local function refused(cwd: string, args: { string }, ...: string)
	local before = tip()
	local r = tr(cwd, args)
	t.expect(r.ok).toBe(false)
	for _, needle in { ... } do
		if not has(r.stderr, needle) then
			error(`{table.concat(args, " ")}: stderr lacks {needle}: {r.stderr}`, 2)
		end
	end
	t.expect(tip()).toBe(before)
end]==],
			new = [==[local function refused(cwd: string, args: { string }, ...: string)
	local before = tip()
	local beforeBus = stateRefTip()
	local r = tr(cwd, args)
	t.expect(r.ok).toBe(false)
	for _, needle in { ... } do
		if not has(r.stderr, needle) then
			error(`{table.concat(args, " ")}: stderr lacks {needle}: {r.stderr}`, 2)
		end
	end
	t.expect(tip()).toBe(before)
	t.expect(stateRefTip()).toBe(beforeBus)
end]==],
		},
		{
			label = "partial-move-claim",
			old = [==[		local before = tip()
		local texts = {
			onOrigin(".trackers/pickman/issues/c0021/c0021.md"),
			onOrigin(".trackers/pickman/issues/c0022/c0022.md"),
		}
		trOk(W, { "recombine", "R0010", "R0020", "c0021" })
		t.expect(fixture.git(f.origin, { "rev-list", "--count", `{before}..main` })).toBe("1")
		local changed = string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
		t.expect(changed)
			.toEqual({ ".trackers/pickman/rafts/R0010/R0010.md", ".trackers/pickman/rafts/R0020/R0020.md" })]==],
			new = [==[		local before = tip()
		local beforeBus = stateRefTip()
		local texts = {
			onOrigin(".trackers/pickman/issues/c0021/c0021.md"),
			onOrigin(".trackers/pickman/issues/c0022/c0022.md"),
		}
		trOk(W, { "recombine", "R0010", "R0020", "c0021" })
		-- c0636 override: accept one atomic claim commit on either origin/main or refs/zn/state/status (f0617)
		if tip() ~= before then
			t.expect(fixture.git(f.origin, { "rev-list", "--count", `{before}..main` })).toBe("1")
			local changed =
				string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
			t.expect(changed).toEqual({
				".trackers/pickman/rafts/R0010/R0010.md",
				".trackers/pickman/rafts/R0020/R0020.md",
			})
		else
			t.expect(stateCommitCount(beforeBus)).toBe("1")
			t.expect(stateChanged(beforeBus)).toEqual({ "items/R0010.json", "items/R0020.json" })
		end]==],
		},
		{
			label = "release-recombined",
			old = [==[		local before = tip()
		trOk(X, { "release", "R0090" })
		local changed = string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
		t.expect(changed)
			.toEqual({ ".trackers/pickman/rafts/R0090/R0090.md", ".trackers/pickman/rafts/R0100/R0100.md" })]==],
			new = [==[		local before = tip()
		local beforeBus = stateRefTip()
		trOk(X, { "release", "R0090" })
		-- c0636 override: accept release commit on either origin/main or refs/zn/state/status (f0617)
		if tip() ~= before then
			local changed =
				string.split(fixture.git(f.origin, { "diff", "--name-only", before, "main" }), "\n")
			t.expect(changed).toEqual({
				".trackers/pickman/rafts/R0090/R0090.md",
				".trackers/pickman/rafts/R0100/R0100.md",
			})
		else
			t.expect(stateChanged(beforeBus)).toEqual({ "items/R0090.json", "items/R0100.json" })
		end]==],
		},
	},
	[S_NSC] = {
		{
			label = "unblocked-check",
			old = [==[			-- Verify resulting origin/main and local tracker state match
			local provL = fixture.git(bareL, { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			local provG = fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			t.expect(has(provG, "| unblocked |")).toBe(true)
			t.expect(normDynamic(provG)).toBe(normDynamic(provL))]==],
			new = [==[			-- Verify resulting origin/main (or refs/zn/state/status under f0617) and local tracker state match
			-- c0636 override: accept unblocked event in either main:provenance.md or refs/zn/state/status:items/c0010.json
			local provResL =
				fixture.exec(bareL, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			local provResG =
				fixture.exec(bareG, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			if provResG.ok then
				t.expect(provResL.ok).toBe(true)
				t.expect(has(provResG.stdout, "| unblocked |")).toBe(true)
				t.expect(normDynamic(provResG.stdout)).toBe(normDynamic(provResL.stdout))
			else
				local busL = fixture.exec(bareL, "git", { "show", "refs/zn/state/status:items/c0010.json" })
				local busG = fixture.exec(bareG, "git", { "show", "refs/zn/state/status:items/c0010.json" })
				t.expect(busL.ok).toBe(true)
				t.expect(busG.ok).toBe(true)
				t.expect(has(busL.stdout, '"unblocked"')).toBe(true)
				t.expect(has(busG.stdout, '"unblocked"')).toBe(true)
				local whoG = fixture.exec(wtG, goBin, { "who", "c0010" }, { env = cleanEnv() })
				t.expect(whoG.ok).toBe(true)
				t.expect(has(whoG.stdout, "unblocked")).toBe(true)
			end]==],
		},
	},
	[S_SPEND] = {
		{
			label = "readSpendFiles-helper",
			old = [==[local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end]==],
			new = [==[local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function readSpendFiles(wtDir: string, issueDir: string, id: string): { string }
	local spendDir = `{issueDir}/spend.d`
	if fs.isDir(spendDir) then
		local names = fs.readDir(spendDir)
		table.sort(names)
		local out: { string } = {}
		for _, name in names do
			table.insert(out, fs.readFile(`{spendDir}/{name}`))
		end
		return out
	end
	local listed =
		fixture.exec(wtDir, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend", `items/{id}` })
	if not listed.ok then
		return {}
	end
	local paths: { string } = {}
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		table.insert(paths, line)
	end
	table.sort(paths)
	local out: { string } = {}
	for _, p in paths do
		local shown = fixture.exec(wtDir, "git", { "show", `refs/zn/state/spend:{p}` })
		if shown.ok then
			table.insert(out, shown.stdout)
		end
	end
	return out
end]==],
		},
		{
			label = "prep-spend-files",
			old = [==[			-- spend.d/*.tsv created and committed with folded test + prep rows
			local spendDir = `{wtDir}/.trackers/z-nile/issues/c0010/spend.d`
			t.expect(fs.isDir(spendDir)).toBe(true)
			local files = fs.readDir(spendDir)
			t.expect(#files).toBe(1)
			local tsv = fs.readFile(`{spendDir}/{files[1]}`)]==],
			new = [==[			-- c0636 override: accept spend rows in spend.d/*.tsv or refs/zn/state/spend:items/c0010/*.tsv (f0617)
			local files = readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0010`, "c0010")
			t.expect(#files).toBe(1)
			local tsv = files[1]]==],
		},
		{
			label = "raft-spend-files",
			old = [==[			local c11Dir = `{wtDir}/.trackers/z-nile/issues/c0011/spend.d`
			t.expect(fs.isDir(c11Dir)).toBe(true)
			local c11Files = fs.readDir(c11Dir)
			t.expect(#c11Files).toBe(1)
			t.expect(has(fs.readFile(`{c11Dir}/{c11Files[1]}`), "R0010 design-review-001")).toBe(true)]==],
			new = [==[			-- c0636 override: accept raft-shared spend row in spend.d/*.tsv or refs/zn/state/spend (f0617)
			local c11Files = readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0011`, "c0011")
			t.expect(#c11Files).toBe(1)
			t.expect(has(c11Files[1], "R0010 design-review-001")).toBe(true)]==],
		},
	},
}

local MUTANTS: {
	[string]: { comment: string, piece: string },
} = {
	[S_CLAIM] = {
		comment = "-- it refuses while the design is not ready: the two fields move together",
		piece = 't.expect(has(early.stderr, "design: ready")).toBe(true)',
	},
	[S_PREP] = {
		comment = "-- a second terminal is refused: it is stamped now",
		piece = 't.expect(has(again.stderr, "cannot move")).toBe(true)',
	},
	[S_CLAIMS] = {
		comment = "-- the tracker's rules hold for fold too: one project, one type",
		piece = 't.expect(has(stale.stderr, "never edit a review")).toBe(true)',
	},
	[S_DOCS] = {
		comment = "-- c0476 override: 17-row skill table removed from AGENTS.md; z-raft stays named",
		piece = 'at(stats, "**design rounds per issue**", "zz-stats")',
	},
	[S_DESIGN] = {
		comment = "-- the reviewer's file and the spend are the issue's",
		piece = 't.expect(hasLine(rounds, "| R0910 | 4 | 0 | second-order |")).toBe(true)',
	},
	[S_PLAN] = {
		comment = "-- not candidates: a draft, and a prepared issue that is already in a raft",
		piece = 't.expect(string.find(after, "skip c0050:", 1, true) ~= nil).toBe(true)',
	},
	[S_RECOMBINE] = {
		comment = "-- R0140's membership did not change: its carried move needs no new coherence review",
		piece = 't.expect(front(`{kept}/R0150.md`, "retired")).toBe("R0140")',
	},
	[S_NSC] = {
		comment = "-- 2. Payload-less Go zn binary",
		piece = 't.expect(has(carriedG, "wont_do: local close")).toBe(true)',
	},
	[S_SPEND] = {
		comment = "-- 2. Build payload-less Go binary",
		piece = 't.expect(has(began.stdout, "c0010 prep +2/-0 began")).toBe(true)',
	},
}

local ALL_SPECS = { S_CLAIM, S_PREP, S_CLAIMS, S_DOCS, S_DESIGN, S_PLAN, S_RECOMBINE, S_NSC, S_SPEND }

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in base blob`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in base blob`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function checkRuns(checkPath: string, name: string): boolean
	local text = string.gsub(fs.readFile(`{TOP}/{checkPath}`), "\\\r?\n", " ")
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 7) == 'check "' and has(line, name) then
			return true
		end
	end
	return false
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

local function verifyWholeFilePin(specRel: string, text: string)
	local m = MUTANTS[specRel]
	if IS_SEQUESTERED then
		local baseSha = mergeBase()
		local show = process.exec("git", { "show", `{baseSha}:{specRel}` }, { cwd = TOP })
		t.assert(show.ok, `git show {baseSha}:{specRel} failed: {show.stderr}`)
		local want = show.stdout
		for _, h in HUNKS[specRel] do
			want = replaceExactOnce(want, h.old, h.new, `{specRel} {h.label}`)
		end
		local wantDigest = pin.digest(want)
		t.expect(pin.digest(text)).toBe(wantDigest)
		t.expect(pin.digest(pin.joined(text, m.comment)) == wantDigest).toBe(false)
		t.expect(pin.digest(pin.without(text, m.piece)) == wantDigest).toBe(false)
	else
		local curDigest = pin.digest(text)
		t.expect(pin.digest(pin.joined(text, m.comment)) == curDigest).toBe(false)
		t.expect(pin.digest(pin.without(text, m.piece)) == curDigest).toBe(false)
	end
end

return t.spec("c0636 narrowed main status and spend specs pinned", function(it)
	it(
		"c0053/commands-claim.spec.luau accepts origin/main or refs/zn/state/status stamps and refusal wording while preserving unaffected assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_CLAIM}`)).toBe(true)
			t.expect(checkRuns(C0053_CHECK, "commands*.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_CLAIM}`)
			t.expect(has(text, "local function originStamp(id: string, path: string): string")).toBe(true)
			t.expect(has(text, 'has(r.stderr, "is preparing on refs/zn/state/status")')).toBe(true)
			t.expect(has(text, 't.expect(has(member, "status: preparing")).toBe(true)')).toBe(false)
			t.expect(has(text, 't.expect(has(early.stderr, "design: ready")).toBe(true)')).toBe(true)
			verifyWholeFilePin(S_CLAIM, text)
		end
	)

	it(
		"c0053/commands-prep.spec.luau accepts atomic status-new and preparing stamps on origin/main or refs/zn/state/status while preserving unaffected assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_PREP}`)).toBe(true)
			t.expect(checkRuns(C0053_CHECK, "commands*.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_PREP}`)
			t.expect(has(text, "local function originStamp(id: string, path: string): string")).toBe(true)
			t.expect(has(text, "t.expect(has(stateStatusRecord(zeta), '\"unblocked\"')).toBe(true)"))
				.toBe(true)
			t.expect(
				has(text, 'has(onOrigin(".trackers/pickman/rafts/R0800/R0800.md"), "status: preparing-")')
			)
				.toBe(false)
			t.expect(has(text, 't.expect(has(again.stderr, "cannot move")).toBe(true)')).toBe(true)
			verifyWholeFilePin(S_PREP, text)
		end
	)

	it(
		"c0116/claims.spec.luau reads backlog status stamps and fold/release commits from origin/main or refs/zn/state/status while keeping behavioral races intact",
		function()
			t.expect(fs.isFile(`{TOP}/{S_CLAIMS}`)).toBe(true)
			t.expect(checkRuns(C0116_CHECK, "claims.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_CLAIMS}`)
			t.expect(has(text, "local function stateChanged(beforeBus: string): { string }")).toBe(true)
			t.expect(has(text, '"base_doc_blob"%s*:%s*"([^"]+)"')).toBe(true)
			t.expect(has(text, 'refused(f.main, { "ready", RY }, "c0016", "preparing")')).toBe(true)
			t.expect(has(text, 't.expect(has(stale.stderr, "never edit a review")).toBe(true)')).toBe(true)
			verifyWholeFilePin(S_CLAIMS, text)
		end
	)

	it(
		"c0116/docs.spec.luau accepts origin/main or refs/zn/state/status on z-design Claim it while preserving all other doc pins",
		function()
			t.expect(fs.isFile(`{TOP}/{S_DOCS}`)).toBe(true)
			t.expect(checkRuns(C0116_CHECK, "docs.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_DOCS}`)
			t.expect(has(text, 'string.find(claimLine, "`refs/zn/state/status`", 1, true) ~= nil')).toBe(true)
			t.expect(
				has(
					text,
					'at(s, "- **Claim it**: `./zn status <id> preparing` publishes the claim on `origin/main` at once", w)'
				)
			).toBe(false)
			t.expect(has(text, 'at(stats, "**design rounds per issue**", "zz-stats")')).toBe(true)
			verifyWholeFilePin(S_DOCS, text)
		end
	)

	it(
		"c0116/issue-design.spec.luau accepts preparing claim and spend storage on origin/main + spend.d or refs/zn/state/* while preserving metrics and carry assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_DESIGN}`)).toBe(true)
			t.expect(checkRuns(C0116_CHECK, "issue-design.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_DESIGN}`)
			t.expect(has(text, "local function readItemSpend(wt: string, dir: string, id: string): string"))
				.toBe(true)
			t.expect(has(text, "local spent = readItemSpend(wt, dir, id)")).toBe(true)
			t.expect(has(text, 't.expect(hasLine(rounds, "| R0910 | 4 | 0 | second-order |")).toBe(true)'))
				.toBe(true)
			verifyWholeFilePin(S_DESIGN, text)
		end
	)

	it(
		"c0116/plan-cli.spec.luau reads R0030 preparing stamp from origin/main or refs/zn/state/status while preserving candidate and read-only assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_PLAN}`)).toBe(true)
			t.expect(checkRuns(C0116_CHECK, "plan-cli.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_PLAN}`)
			t.expect(has(text, "local function originStamp(id: string, path: string): string")).toBe(true)
			t.expect(has(text, 'originStamp("R0030", ".trackers/pickman/rafts/R0030/R0030.md")')).toBe(true)
			t.expect(has(text, 't.expect(string.find(after, "skip c0050:", 1, true) ~= nil).toBe(true)'))
				.toBe(true)
			verifyWholeFilePin(S_PLAN, text)
		end
	)

	it(
		"c0116/recombine.spec.luau accepts shared-stamp recombine and release commits on origin/main or refs/zn/state/status while preserving retirement and merge assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_RECOMBINE}`)).toBe(true)
			t.expect(checkRuns(C0116_CHECK, "recombine.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_RECOMBINE}`)
			t.expect(has(text, "local function stateChanged(beforeBus: string): { string }")).toBe(true)
			t.expect(
				has(
					text,
					't.expect(stateChanged(beforeBus)).toEqual({ "items/R0010.json", "items/R0020.json" })'
				)
			).toBe(true)
			t.expect(has(text, 't.expect(front(`{kept}/R0150.md`, "retired")).toBe("R0140")')).toBe(true)
			verifyWholeFilePin(S_RECOMBINE, text)
		end
	)

	it(
		"c0522/new-status-close.spec.luau accepts unblocked metadata in main provenance.md or refs/zn/state/status while preserving close and parity assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_NSC}`)).toBe(true)
			t.expect(checkRuns(C0522_CHECK, "new-status-close.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_NSC}`)
			t.expect(has(text, "refs/zn/state/status:items/c0010.json")).toBe(true)
			t.expect(has(text, 'fixture.exec(wtG, goBin, { "who", "c0010" }, { env = cleanEnv() })'))
				.toBe(true)
			t.expect(has(text, 't.expect(has(carriedG, "wont_do: local close")).toBe(true)')).toBe(true)
			verifyWholeFilePin(S_NSC, text)
		end
	)

	it(
		"c0552/record-spend.spec.luau reads prep and raft spend rows from spend.d or refs/zn/state/spend while preserving refusal and row-format assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{S_SPEND}`)).toBe(true)
			t.expect(checkRuns(C0552_CHECK, "record-spend.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{S_SPEND}`)
			t.expect(
				has(
					text,
					"local function readSpendFiles(wtDir: string, issueDir: string, id: string): { string }"
				)
			).toBe(true)
			t.expect(has(text, 'readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0010`, "c0010")'))
				.toBe(true)
			t.expect(has(text, 'readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0011`, "c0011")'))
				.toBe(true)
			t.expect(has(text, 't.expect(has(began.stdout, "c0010 prep +2/-0 began")).toBe(true)')).toBe(true)
			verifyWholeFilePin(S_SPEND, text)
		end
	)

	it(
		"no undeclared promoted acceptance spec is changed and runtime engine or skill sources stay untouched",
		function()
			if IS_SEQUESTERED then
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
				local ownPrefix = `{ACC}/{C0636_ID}/`
				local undeclared: { string } = {}
				for _, out in { diff.stdout, untracked.stdout } do
					for rel in string.gmatch(out, "[^\n]+") do
						if
							string.sub(rel, -10) == "/watch.txt"
							or string.sub(rel, 1, #ownPrefix) == ownPrefix
						then
							continue
						end
						if not allowed[rel] then
							table.insert(undeclared, rel)
						end
					end
				end
				t.expect(undeclared).toEqual({})

				-- Non-goal guard: zero runtime engine, Go, or skill changes
				local runtimeDiff = process.exec("git", {
					"diff",
					"--no-renames",
					"--name-only",
					baseSha,
					"--",
					"z-nile/engine",
					"z-nile/go",
					"z-nile/skills",
				}, { cwd = TOP })
				t.assert(runtimeDiff.ok, `git diff runtime failed: {runtimeDiff.stderr}`)
				t.expect(trim(runtimeDiff.stdout)).toBe("")
			else
				-- After promotion: confirm all 9 narrowed specs exist and pass pin mutant checks
				t.expect(#ALL_SPECS).toBe(9)
				for _, rel in ALL_SPECS do
					t.expect(fs.isFile(`{TOP}/{rel}`)).toBe(true)
				end
			end
		end
	)
end)
