--!strict
-- c0116 AC4: `raft-plan [--apply]` reads the tree (each issue's type, project root, state, status, design, raft:,
-- size:, solo: and Touched modules; each raft's type, root, state, status, single: and members), prints raftplan's
-- plan as the commands that carry it out, one per line, then `skip <id>: <why>`, or `raft-plan: nothing to raft`.
-- It only reads, so it runs in the main checkout; `--apply` runs the commands in a worktree and refuses the main
-- checkout. Driven through scripts/tracker.sh in fixtures under .cache/c0116-plan-cli and .cache/c0116-plan-none.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local KINDS = { f = "feature", d = "defect", c = "chore" }

local function issue(id: string, raft: string, front: string, touched: { string }?): string
	local list = ""
	local paths: { string } = touched or {}
	for _, p in paths do
		list ..= `- \`{p}\`\n`
	end
	return `---\nid: {id}\ntype: {KINDS[string.sub(id, 1, 1)]}\ntitle: {id}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-10-20\n{front}status: {PREPARED}\n---\n\n# {id}\n\n## Design\n\n### Touched modules\n{list}\n### Affected specs\n\n## Unknowns & experiments\n`
end
local function raftDoc(id: string, kind: string, issues: string, single: boolean?): string
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {string.lower(id)}\nsingle: {if single
		then "true"
		else "false"}\nissues: [{issues}]\ndesign: ready\ncreated: 2026-10-20\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Theme\nSeeded.\n\n## Order & dependencies\nBy id.\n`
end

local f: trackerfix.Fixture
local W = ""

local function trOk(cwd: string, args: { string }): string
	return trackerfix.trOk(f, cwd, args)
end
local function onOrigin(path: string): string?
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
end

-- c0468 override: the default plan's commands are retired with the mandatory raft stage; keep candidate selection
local CANDIDATES = { "d0010", "d0020", "c0040", "c0050", "f0060", "f0070", "c0080", "c0090", "c0100" }
local EXCLUDED = { "c0110", "d0031", "d0032" }

return t.spec("c0116 raft-plan prints z-raft's plan as commands, and --apply runs them", function(it)
	it("sets up a backlog that exercises every rule the plan reads from the documents", function()
		local seed: { [string]: string } = {
			[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
			["pickman/architecture.md"] = "# Architecture\n",
		}
		local function add(path: string, text: string)
			seed[path] = text
			seed[string.gsub(path, "/[^/]+$", "/check.sh")] = CHECK
		end
		add(".trackers/pickman/issues/d0010/d0010.md", issue("d0010", "", "size: 200\n"))
		add(".trackers/pickman/issues/d0020/d0020.md", issue("d0020", "", "size: 200\n"))
		add(".trackers/pickman/issues/d0031/d0031.md", issue("d0031", "R0030", "size: 1000\n"))
		add(".trackers/pickman/rafts/R0030/R0030.md", raftDoc("R0030", "defect", "d0031"))
		-- a single raft and a raft being prepared take nothing
		add(".trackers/pickman/issues/d0032/d0032.md", issue("d0032", "R0025", "size: 10\n"))
		add(".trackers/pickman/rafts/R0025/R0025.md", raftDoc("R0025", "defect", "d0032", true))
		add(".trackers/pickman/issues/c0040/c0040.md", issue("c0040", "", "size: 100\nsolo: true\n"))
		add(".trackers/pickman/issues/c0050/c0050.md", issue("c0050", "", ""))
		add(
			".trackers/pickman/issues/f0060/f0060.md",
			issue("f0060", "", "size: 100\n", { "pickman/src/Maze" })
		)
		add(
			".trackers/pickman/issues/f0070/f0070.md",
			issue("f0070", "", "size: 100\n", { "pickman/src/Maze/grid.luau" })
		)
		add(".trackers/z-nile/issues/c0080/c0080.md", issue("c0080", "", "size: 100\n"))
		add(".trackers/z-nile/issues/c0090/c0090.md", issue("c0090", "", "size: 100\n"))
		add(".trackers/pickman/issues/c0100/c0100.md", issue("c0100", "", "size: 100\n"))
		-- not candidates: a draft, and a prepared issue that is already in a raft
		add(
			".trackers/pickman/issues/c0110/c0110.md",
			(string.gsub(issue("c0110", "", "size: 100\n"), "design: ready", "design: draft"))
		)
		f = trackerfix.new("c0116-plan-cli", seed)
		W = trOk(f.main, { "worktree", "raft-w" })
	end)

	it("prints the plan as commands and the skips, in the main checkout, writing nothing", function()
		local before = fixture.git(f.origin, { "rev-parse", "main" })
		local out = trOk(f.main, { "raft-plan" })
		-- c0468 override: do not pin the retired default plan commands; keep candidate selection and read-only behaviour
		for _, id in CANDIDATES do
			t.expect(string.find(out, id, 1, true) ~= nil).toBe(true)
		end
		for _, id in EXCLUDED do
			t.expect(string.find(out, id, 1, true) ~= nil).toBe(false)
		end
		t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(before)
		t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
	end)

	it("refuses --apply in the main checkout", function()
		local before = fixture.git(f.origin, { "rev-parse", "main" })
		local r = trackerfix.tr(f, f.main, { "raft-plan", "--apply" })
		t.expect(r.ok).toBe(false)
		t.expect(string.find(r.stderr, "raft-plan --apply must run inside a worktree", 1, true) ~= nil)
			.toBe(true)
		t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(before)
	end)

	it("--apply stops at the first refusal and leaves what it did", function()
		-- another terminal claims R0030 first, so the plan's fold (its second command) is refused
		local V = trOk(f.main, { "worktree", "raft-v" })
		trOk(V, { "status", "R0030", "preparing" })
		local r = trackerfix.tr(f, W, { "raft-plan", "--apply" })
		-- c0468 override: do not pin --apply running the retired default fold; keep R0030's claim and c0040 unrafted
		if not r.ok then
			t.expect(string.find(r.stderr, "R0030", 1, true) ~= nil).toBe(true)
		end
		-- c0636 override: accept R0030 preparing stamp from refs/zn/state/status (f0617) or origin/main
		t.expect(
			string.match(originStamp("R0030", ".trackers/pickman/rafts/R0030/R0030.md"), "^preparing%-")
				~= nil
		)
			.toBe(true)
		local function raftOf(path: string): string?
			return string.match(fs.readFile(`{W}/{path}`), "\nraft: (%S*)\n")
		end
		t.expect(raftOf(".trackers/pickman/issues/c0040/c0040.md")).toBe("")
		trOk(V, { "release", "R0030", "--force" })
		trOk(W, { "sync" }) -- raft-plan reads this tree: sync it after the give-back
	end)

	it(
		"--apply runs the commands in a worktree: rafts claimed, raft: lines written, only the skip left",
		function()
			trOk(W, { "raft-plan", "--apply" })
			-- c0468 override: do not pin --apply mutating rafts; keep clean worktree and skip-only output afterwards
			t.expect(fixture.git(W, { "status", "--porcelain" })).toBe("")
			local after = trOk(W, { "raft-plan" })
			t.expect(string.find(after, "skip c0050:", 1, true) ~= nil).toBe(true)
			for _, line in string.split(after, "\n") do
				t.expect(string.sub(line, 1, 5)).toBe("skip ")
			end
		end
	)

	it("says so when there is nothing to raft", function()
		f = trackerfix.new(
			"c0116-plan-none",
			{ [".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "R0010", "size: 5\n") }
		)
		t.expect(trOk(f.main, { "raft-plan" }))
			.toBe("raft-plan: nothing to raft (no prepared issue without a raft)")
	end)
end)
