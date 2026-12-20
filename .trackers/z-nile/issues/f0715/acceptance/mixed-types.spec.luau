--!strict
-- f0715 AC4: supporting chore layers are allowed inside feature and defect rafts across `new raft`, `fold`,
-- and `recombine`, while chore rafts continue rejecting feature/defect members and feature <-> defect mixing
-- stays rejected (both publishing and PICKMAN_PUBLISH=0 local modes).
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local KINDS = { f = "feature", d = "defect", c = "chore" }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issue(id: string, raft: string): string
	return `---\nid: {id}\ntype: {KINDS[string.sub(id, 1, 1)]}\ntitle: {id}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Design\n\n### Touched modules\n- \`pickman/src/{id}.luau\`\n`
end

local function raftDoc(id: string, kind: string, issues: string): string
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {string.lower(id)}\nsingle: false\nissues: [{issues}]\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Theme\nSeeded.\n\n## Order & dependencies\nBy id.\n`
end

local function seedOf(docs: { [string]: string }): { [string]: string }
	local seed: { [string]: string } = {
		[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
		["pickman/architecture.md"] = "# Architecture\n",
	}
	for path, text in docs do
		seed[path] = text
		seed[(string.gsub(path, "/[^/]+$", "/check.sh"))] = CHECK
	end
	return seed
end

return t.spec("f0715 mixed supporting chore layers", function(it)
	it("AC4: allows chore inside feature and defect rafts via new raft and fold", function()
		local f = trackerfix.new(
			"f0715-mixed-allow",
			seedOf({
				[".trackers/pickman/issues/f0010/f0010.md"] = issue("f0010", ""),
				[".trackers/pickman/issues/c0011/c0011.md"] = issue("c0011", ""),
				[".trackers/pickman/issues/d0020/d0020.md"] = issue("d0020", "R0020"),
				[".trackers/pickman/issues/c0021/c0021.md"] = issue("c0021", ""),
				[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc("R0020", "defect", "d0020"),
			})
		)
		local wt = trackerfix.trOk(f, f.main, { "worktree", "raft-mix" })
		local nr = trackerfix.tr(
			f,
			wt,
			{ "new", "raft", "feature", "feat-plus-chore", "f0010", "c0011", "--project", "pickman" }
		)
		t.expect(nr.ok).toBe(true)
		local fd = trackerfix.tr(f, wt, { "fold", "R0020", "c0021" })
		t.expect(fd.ok).toBe(true)
	end)

	it("AC4: allows recombining a chore raft into a feature raft", function()
		local f = trackerfix.new(
			"f0715-mixed-recombine",
			seedOf({
				[".trackers/pickman/issues/f0010/f0010.md"] = issue("f0010", "R0010"),
				[".trackers/pickman/issues/c0011/c0011.md"] = issue("c0011", "R0011"),
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", "feature", "f0010"),
				[".trackers/pickman/rafts/R0011/R0011.md"] = raftDoc("R0011", "chore", "c0011"),
			})
		)
		local wt = trackerfix.trOk(f, f.main, { "worktree", "raft-recomb" })
		local rc = trackerfix.tr(f, wt, { "recombine", "R0010", "R0011" })
		t.expect(rc.ok).toBe(true)
	end)

	it(
		"AC4: still refuses feature in chore raft and defect in feature raft across new raft, fold, and recombine",
		function()
			local f = trackerfix.new(
				"f0715-mixed-refuse",
				seedOf({
					[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "R0010"),
					[".trackers/pickman/issues/f0011/f0011.md"] = issue("f0011", ""),
					[".trackers/pickman/issues/f0020/f0020.md"] = issue("f0020", "R0020"),
					[".trackers/pickman/issues/d0021/d0021.md"] = issue("d0021", ""),
					[".trackers/pickman/issues/c0030/c0030.md"] = issue("c0030", ""),
					[".trackers/pickman/issues/f0031/f0031.md"] = issue("f0031", "R0030"),
					[".trackers/pickman/issues/d0041/d0041.md"] = issue("d0041", "R0040"),
					[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", "chore", "c0010"),
					[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc("R0020", "feature", "f0020"),
					[".trackers/pickman/rafts/R0030/R0030.md"] = raftDoc("R0030", "feature", "f0031"),
					[".trackers/pickman/rafts/R0040/R0040.md"] = raftDoc("R0040", "defect", "d0041"),
				})
			)
			local wt = trackerfix.trOk(f, f.main, { "worktree", "raft-refuse" })

			-- fold refusals
			local r1 = trackerfix.tr(f, wt, { "fold", "R0010", "f0011" })
			t.expect(r1.ok).toBe(false)
			t.expect(has(r1.stderr, "cannot contain it")).toBe(true)
			local r2 = trackerfix.tr(f, wt, { "fold", "R0020", "d0021" })
			t.expect(r2.ok).toBe(false)
			t.expect(has(r2.stderr, "cannot contain it")).toBe(true)

			-- new raft refusals (publishing path)
			local n1 = trackerfix.tr(
				f,
				wt,
				{ "new", "raft", "chore", "bad-chore", "c0030", "f0011", "--project", "pickman" }
			)
			t.expect(n1.ok).toBe(false)
			t.expect(has(n1.stderr, "cannot contain it")).toBe(true)
			local n2 = trackerfix.tr(
				f,
				wt,
				{ "new", "raft", "feature", "bad-feat", "f0011", "d0021", "--project", "pickman" }
			)
			t.expect(n2.ok).toBe(false)
			t.expect(has(n2.stderr, "cannot contain it")).toBe(true)

			-- new raft refusals (local PICKMAN_PUBLISH=0 path)
			local l1 = trackerfix.tr(
				f,
				wt,
				{ "new", "raft", "chore", "bad-local", "c0030", "f0011", "--project", "pickman" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.expect(l1.ok).toBe(false)
			t.expect(has(l1.stderr, "cannot contain it")).toBe(true)
			local l2 = trackerfix.tr(
				f,
				wt,
				{ "new", "raft", "feature", "bad-local-fd", "f0011", "d0021", "--project", "pickman" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.expect(l2.ok).toBe(false)
			t.expect(has(l2.stderr, "cannot contain it")).toBe(true)

			-- recombine refusals (feature into chore, defect into feature)
			local rc1 = trackerfix.tr(f, wt, { "recombine", "R0010", "R0030" })
			t.expect(rc1.ok).toBe(false)
			t.expect(has(rc1.stderr, "cannot contain it")).toBe(true)
			local rc2 = trackerfix.tr(f, wt, { "recombine", "R0020", "R0040" })
			t.expect(rc2.ok).toBe(false)
			t.expect(has(rc2.stderr, "cannot contain it")).toBe(true)
		end
	)
end)
