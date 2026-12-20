--!strict
-- c0546 AC4: Both-form CLI parity spec (engine-Luau-free, run via `lune run z-nile/go-parity`).
-- Exercises all 9 Wave A2 query commands (find, members, list, stamp, guesses, prompt, raft-plan,
-- rounds, workstreams) across documented flags, subdirectories, valid inputs, and error paths.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function writeFile(path: string, content: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, content)
end

local function gitCommit(repo: string, msg: string)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, {
		"-c",
		"user.name=c0546",
		"-c",
		"user.email=c0546@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

local function runZn(repo: string, args: { string }, subdir: string?): process.ExecResult
	fixture.check(repo)
	local znPath = `{repo}/zn`
	if subdir then
		return process.exec(znPath, args, { cwd = `{repo}/{subdir}` })
	end
	return fixture.exec(repo, znPath, args)
end

local top = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

return t.spec("c0546 AC4: Wave A2 query commands both-form CLI parity", function(it)
	it(
		"./zn find, members, list, stamp, guesses, prompt, raft-plan, rounds, and workstreams match across flags, subdirectories, valid inputs, and error paths",
		function()
			local base = `{fixture.physical(".") or "."}/.cache/c0546-cli-parity`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local bare = `{base}/origin.git`
			local mainRepo = `{base}/main`
			local wtRepo = `{base}/wt`

			t.expect(process.exec("git", { "init", "--bare", "-q", "-b", "main", bare }).ok).toBe(true)
			t.expect(process.exec("git", { "clone", "-q", bare, mainRepo }).ok).toBe(true)
			engine.copy(top, mainRepo)
			writeFile(`{mainRepo}/.gitignore`, ".cache/\n.trackers/*/rafts/active/*/prompt.md\n")
			writeFile(`{mainRepo}/.luaurc`, fs.readFile(`{top}/.luaurc`))
			writeFile(
				`{mainRepo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			writeFile(`{mainRepo}/.trackers/next`, "issue 50 seed\nraft 20 seed\n")
			writeFile(`{mainRepo}/pickman/.keep`, "ok\n")
			-- Real repository .models.toml at root + closer .trackers/z-nile/.models.toml setting [rounds]
			writeFile(`{mainRepo}/.models.toml`, fs.readFile(`{top}/.models.toml`))
			writeFile(
				`{mainRepo}/.trackers/z-nile/.models.toml`,
				"[rounds]\ndesign = { normal = 4 }\ncode = { risky = 5 }\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/tributaries.toml`,
				'[[tributary]]\nname = "omarchy"\npurpose = "Go port"\n\n[[tributary]]\nname = "gate"\npurpose = "Gate work"\n'
			)

			-- Backlog prepared solo issue c0010 (picked up by raft-plan, tested by find/guesses/rounds)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0010/c0010.md`,
				table.concat({
					"---",
					"id: c0010",
					"type: chore",
					"title: Prepared solo",
					"slug: prepared-solo",
					"raft:",
					"depends_on: []",
					"tributary: omarchy",
					"risk: normal",
					"emergent: false",
					"design: ready",
					"created: 2026-12-07",
					"status: prepared-amber-otter-lynx",
					"---",
					"",
					"# c0010: Prepared solo",
					"",
					"## Problem",
					"P1",
					"",
					"## Solution",
					"S1",
					"",
					"## Design",
					"D1",
					"",
					"## Acceptance criteria",
					"AC1",
					"",
					"## Test plan",
					"TP1",
					"",
					"## Open to the human",
					"none",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0010/guesses.md`,
				"# guesses\n- G1 (design, 2026-12-07): Open Q. Chose: Choice A. Why: Evidence.\n"
			)

			-- Active readied raft R0010 with two members (c0020 risky, c0030 easy) for members, prompt, guesses, rounds, workstreams
			writeFile(
				`{mainRepo}/.trackers/z-nile/rafts/active/R0010/R0010.md`,
				table.concat({
					"---",
					"id: R0010",
					"type: chore",
					"title: Active raft",
					"slug: active-raft",
					"single: false",
					"issues: [c0020, c0030]",
					"tributary: omarchy",
					"design: ready",
					"created: 2026-12-07",
					"status: active-jolly-falcon-lynx",
					"---",
					"",
					"# R0010: Active raft",
					"",
					"## Order & dependencies",
					"1. c0030",
					"2. c0020",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/active/c0020/c0020.md`,
				table.concat({
					"---",
					"id: c0020",
					"type: chore",
					"title: Second layer",
					"slug: second-layer",
					"raft: R0010",
					"depends_on: [c0030]",
					"tributary: gate",
					"risk: risky",
					"emergent: false",
					"design: ready",
					"created: 2026-12-07",
					"status: active-jolly-falcon-lynx",
					"---",
					"",
					"# c0020: Second layer",
					"",
					"### Touched modules",
					"- `z-nile/b`",
					"",
					"## Acceptance criteria",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/active/c0030/c0030.md`,
				table.concat({
					"---",
					"id: c0030",
					"type: chore",
					"title: First layer",
					"slug: first-layer",
					"raft: R0010",
					"depends_on: []",
					"risk: easy",
					"emergent: false",
					"design: ready",
					"created: 2026-12-07",
					"status: active-jolly-falcon-lynx",
					"---",
					"",
					"# c0030: First layer",
					"",
					"### Touched modules",
					"- `z-nile/a`",
					"",
					"## Acceptance criteria",
					"",
				}, "\n")
			)

			-- Backlog raft R0012 with two parallel non-overlapping issues (c0040, c0041) for workstreams parallel: yes
			writeFile(
				`{mainRepo}/.trackers/z-nile/rafts/R0012/R0012.md`,
				"---\nid: R0012\ntype: chore\ntitle: Parallel raft\nslug: parallel-raft\nissues: [c0040, c0041]\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# R0012\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0040/c0040.md`,
				"---\nid: c0040\ntype: chore\ntitle: Branch A\nslug: branch-a\nraft: R0012\ndepends_on: []\ndesign: ready\n---\n\n# c0040\n\n### Touched modules\n- `z-nile/x`\n\n## Acceptance criteria\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0041/c0041.md`,
				"---\nid: c0041\ntype: chore\ntitle: Branch B\nslug: branch-b\nraft: R0012\ndepends_on: []\ndesign: ready\n---\n\n# c0041\n\n### Touched modules\n- `z-nile/y`\n\n## Acceptance criteria\n"
			)

			-- Retired raft R0005, closed issue c0045, and pickman done issue f0010 (shares 0010 with c0010)
			writeFile(
				`{mainRepo}/.trackers/z-nile/rafts/retired/R0005/R0005.md`,
				"---\nid: R0005\ntype: chore\ntitle: Retired raft\nslug: retired-raft\nissues: []\nretired: R0010\n---\n\n# R0005\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0045/c0045.md`,
				"---\nid: c0045\ntype: chore\ntitle: Closed item\nslug: closed-item\nraft:\ndepends_on: []\nstatus: closed-amber-otter-lynx\nwont_do: duplicate work\n---\n\n# c0045\n"
			)
			writeFile(
				`{mainRepo}/.trackers/pickman/issues/done/f0010/f0010.md`,
				"---\nid: f0010\ntype: feature\ntitle: Pickman done\nslug: pickman-done\nraft:\ndepends_on: []\n---\n\n# f0010\n"
			)

			-- Approved risky issue c0011 (nested acceptance/sub/a.spec.luau), done promoted issue c0050,
			-- post-approval drifted issue c0051, and invalid-.models.toml issue c0052
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0011/c0011.md`,
				table.concat({
					"---",
					"id: c0011",
					"type: chore",
					"title: Approved risky",
					"slug: approved-risky",
					"raft:",
					"depends_on: []",
					"risk: risky",
					"emergent: false",
					"design: reviewed",
					"created: 2026-12-07",
					"status: preparing-amber-otter-lynx",
					"---",
					"",
					"# c0011: Approved risky",
					"",
					"## Problem",
					"P11",
					"",
					"## Solution",
					"S11",
					"",
					"## Design",
					"D11",
					"",
					"## Acceptance criteria",
					"- AC1: works",
					"",
					"## Test plan",
					"- acceptance/sub/a.spec.luau :: works -> AC1",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0011/check.sh`,
				'#!/usr/bin/env bash\ncheck "AC1: works" true\nfinish\n'
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0011/guesses.md`,
				"# guesses\n- G1 (design, 2026-12-07): Choice? Chose: A. Why: B.\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0011/acceptance/sub/a.spec.luau`,
				"--!strict\nreturn true\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0011/approval.md`,
				"# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\t272579fe0f23542fb0ae9f0a5fbf2af2fd435d5f09fb3088a13494214d083d02\tdesign=78f79d41a351e9208ec811673ba51e420c86c61818ce6eea209f90ce6e420319;check.sh=a9c5ad77cf6d465e6fb1fad471b50ebc95a3267da2f574dd7a359217ece51fa9;guesses=611499cc85e4d6940d919d429b8475af3d2f7cda7276ac3b67291cf7a1ffb544;risk=4dc53ebcd4e75d41371ac349e56c185371732524411d5bc2d4c8ea5b7af48d49;sub/a.spec.luau=a47f90985980df742cc3c7f21ea9fb5e7fd928aae053b71e0afa2957da32c5a4\n"
			)

			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/done/c0050/c0050.md`,
				table.concat({
					"---",
					"id: c0050",
					"type: chore",
					"title: Promoted done",
					"slug: promoted-done",
					"raft:",
					"depends_on: []",
					"risk: normal",
					"emergent: false",
					"design: ready",
					"created: 2026-12-07",
					"status: done-amber-otter-lynx",
					"---",
					"",
					"# c0050: Promoted done",
					"",
					"## Problem",
					"P50",
					"",
					"## Solution",
					"S50",
					"",
					"## Design",
					"D50",
					"",
					"## Acceptance criteria",
					"- AC1: done",
					"",
					"## Test plan",
					"- sub/p.spec.luau :: done -> AC1",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/done/c0050/check.sh`,
				'#!/usr/bin/env bash\n# .trackers/z-nile/issues/done/c0050\ncheck "AC1: done" true\nfinish\n'
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/done/c0050/approval.md`,
				"# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\t560256e8abf92e5ad506e240285a9a254de1aeef52eea3cfd45f35ca0ea3737f\tdesign=f37d50d80bc8364379a5bd533203732e1c5588ef196ff01b73fd4e45e0eb55fe;check.sh=4d7840b0d8a64c8785079df757a2ff0a420dd611f454044e16932e08bc49bca3;sub/p.spec.luau=f6a8d058806cabb82802be7af43b4513824e4c2ce5c03ca0ecdb5d4ce980bdc1\n"
			)
			writeFile(`{mainRepo}/z-nile/tests/acceptance/c0050/sub/p.spec.luau`, "--!strict\nreturn 50\n")

			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0051/c0051.md`,
				table.concat({
					"---",
					"id: c0051",
					"type: chore",
					"title: Drifted item",
					"slug: drifted-item",
					"raft:",
					"depends_on: []",
					"risk: normal",
					"emergent: false",
					"design: reviewed",
					"created: 2026-12-07",
					"status: preparing-amber-otter-lynx",
					"---",
					"",
					"# c0051: Drifted item",
					"",
					"## Problem",
					"P51",
					"",
					"## Solution",
					"S51",
					"",
					"## Design",
					"D51 edited",
					"",
					"## Acceptance criteria",
					"- AC1: old",
					"",
					"## Test plan",
					"- a.spec.luau :: old -> AC1",
					"",
				}, "\n")
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0051/check.sh`,
				'#!/usr/bin/env bash\ncheck "AC1: old" true\nfinish\n'
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0051/guesses.md`,
				"# guesses\n- G1 (design, 2026-12-07): Old? Chose: X2. Why: Y.\n"
			)
			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0051/approval.md`,
				"# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\tc7587202e2f968ea53ea463a84a108d0448d076bd86fe314edc0deed4db8c0b5\tdesign=806d0396c992e481057b5584ac376268ddb831ec17fefb010767e68a9ce6be26;check.sh=f32d99cc97a83fb11205229c6d98531ec5f7e48b32270c71b4055606e0a2b979;guesses=a1bf7cfe34b9d3694d336dab30ee8ea177ab1b24dac9a83dd2a7a4ca54946356\n"
			)

			writeFile(
				`{mainRepo}/.trackers/z-nile/issues/c0052/c0052.md`,
				"---\nid: c0052\ntype: chore\ntitle: Bad models\nslug: bad-models\nraft:\ndepends_on: []\ndesign: reviewed\nstatus: preparing-amber-otter-lynx\n---\n\n# c0052\n"
			)
			writeFile(`{mainRepo}/.trackers/z-nile/issues/c0052/.models.toml`, "[order]\na = 1\n")

			gitCommit(mainRepo, "seed parity fixture")
			fixture.git(mainRepo, { "push", "-q", "origin", "main" })
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "wt-parity", wtRepo })

			-- Write ignored prompt.md in main checkout for readied raft R0010
			local promptFile = `{mainRepo}/.trackers/z-nile/rafts/active/R0010/prompt.md`
			writeFile(promptFile, "R0010 prompt content\nsecond line")
			-- Uncommitted working-tree .models.toml in wtRepo (must be ignored by rounds)
			writeFile(`{wtRepo}/.models.toml`, "[rounds]\ndesign = { normal = 99 }\n")

			-- 1. find (root, subdir, missing arg, invalid id, unknown id)
			local r = runZn(wtRepo, { "find", "c0010" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe(".trackers/z-nile/issues/c0010")

			r = runZn(wtRepo, { "find", "c0010" }, "pickman")
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("../.trackers/z-nile/issues/c0010")

			r = runZn(wtRepo, { "find" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: find <id>")

			r = runZn(wtRepo, { "find", "bogus" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr))
				.toBe("tracker find: not a tracker id: bogus (expected f0010, d0020, c0030 or R0010)")

			r = runZn(wtRepo, { "find", "c9999" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("tracker find: no such tracker item: c9999")

			-- 2. members (real raft, subdir relative paths, unknown raft exit 0 empty, missing arg)
			r = runZn(wtRepo, { "members", "R0010" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout))
				.toBe(".trackers/z-nile/issues/active/c0020\n.trackers/z-nile/issues/active/c0030")

			r = runZn(wtRepo, { "members", "R0010" }, "pickman")
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout))
				.toBe("../.trackers/z-nile/issues/active/c0020\n../.trackers/z-nile/issues/active/c0030")

			r = runZn(wtRepo, { "members", "R9999" })
			t.expect(r.code).toBe(0)
			t.expect(r.stdout).toBe("")
			t.expect(r.stderr).toBe("")

			r = runZn(wtRepo, { "members" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: members <R-id>")

			-- 3. list (default hides closed + warns shared 0010, closed, retired, tributary multi-theme, --project, subdir, errors)
			r = runZn(wtRepo, { "list" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "R0005  retired")).toBe(true)
			t.expect(has(r.stdout, "R0010  active")).toBe(true)
			t.expect(has(r.stdout, "c0010  backlog")).toBe(true)
			t.expect(has(r.stdout, "c0045")).toBe(false)
			t.expect(has(r.stderr, "warning: number 0010 is used by c0010, f0010")).toBe(true)

			r = runZn(wtRepo, { "list", "closed" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "c0045  closed")).toBe(true)
			t.expect(has(r.stdout, "(won't do: duplicate work)")).toBe(true)

			r = runZn(wtRepo, { "list", "gate", "active" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "R0010  active")).toBe(true)
			t.expect(has(r.stdout, "c0020")).toBe(false)

			r = runZn(wtRepo, { "list", "earlier-work" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "f0010  done")).toBe(true)
			t.expect(has(r.stdout, "R0010")).toBe(false)

			r = runZn(wtRepo, { "list", "--project", "pickman" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "f0010  done")).toBe(true)
			t.expect(has(r.stdout, "c0010")).toBe(false)

			r = runZn(wtRepo, { "list" }, "pickman")
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "f0010  done")).toBe(true)
			t.expect(has(r.stdout, "c0010")).toBe(false)

			r = runZn(wtRepo, { "list", "bogus" })
			t.expect(r.code).toBe(1)
			t.expect(has(r.stderr, "list: bogus is not a state or a tributary here")).toBe(true)

			r = runZn(wtRepo, { "list", "--project", "bogus" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr))
				.toBe("--project bogus: not a project in z-nile/projects.toml (pickman, z-nile)")

			-- 4. stamp (valid states, closed, distinct values across calls, error)
			local st1 = runZn(wtRepo, { "stamp", "new" })
			local st2 = runZn(wtRepo, { "stamp", "new" })
			local st3 = runZn(wtRepo, { "stamp", "closed" })
			t.expect(st1.code).toBe(0)
			t.expect(st2.code).toBe(0)
			t.expect(st3.code).toBe(0)
			t.expect(string.match(trim(st1.stdout), "^new%-%a+%-%a+%-%a+$") ~= nil).toBe(true)
			t.expect(string.match(trim(st3.stdout), "^closed%-%a+%-%a+%-%a+$") ~= nil).toBe(true)
			t.expect(trim(st1.stdout) ~= trim(st2.stdout)).toBe(true)

			r = runZn(wtRepo, { "stamp", "bogus" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: stamp <new|preparing|prepared|active|done>")

			-- 5. guesses (issue with guess, approved risky+nested, done+promoted approved, drifted, raft Order, --check, unknown option incl --, missing id)
			r = runZn(wtRepo, { "guesses", "c0010" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "c0010: 1 guesses, not approved")).toBe(true)
			t.expect(has(r.stdout, "- G1 (design, 2026-12-07): Open Q. Chose: Choice A. Why: Evidence."))
				.toBe(true)

			r = runZn(wtRepo, { "guesses", "c0011" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "c0011: 1 guesses, approved")).toBe(true)
			t.expect(has(r.stdout, "- G1 (design, 2026-12-07): Choice? Chose: A. Why: B.")).toBe(true)

			r = runZn(wtRepo, { "guesses", "c0050" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("c0050: 0 guesses, approved")

			r = runZn(wtRepo, { "guesses", "c0051" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "c0051: 1 guesses, changed since approval (design, guesses)")).toBe(true)

			r = runZn(wtRepo, { "guesses", "R0010" })
			t.expect(r.code).toBe(0)
			local pos30 = string.find(r.stdout, "c0030: 0 guesses, not approved", 1, true)
			local pos20 = string.find(r.stdout, "c0020: 0 guesses, not approved", 1, true)
			t.expect(pos30 ~= nil and pos20 ~= nil and pos30 < pos20).toBe(true)

			r = runZn(wtRepo, { "guesses", "c0010", "--check" })
			t.expect(r.code).toBe(0)
			t.expect(r.stdout).toBe("")
			t.expect(r.stderr).toBe("")

			r = runZn(wtRepo, { "guesses", "c0010", "--bogus" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: guesses <issue-id|R-id> [--check] (unknown option --bogus)")

			r = runZn(wtRepo, { "guesses", "--", "c0010" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: guesses <issue-id|R-id> [--check] (unknown option --)")

			r = runZn(wtRepo, { "guesses", "c9999" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("tracker guesses: no such tracker item: c9999")

			-- 6. prompt (raw bytes, --path, non-raft id, unreadied raft)
			r = runZn(wtRepo, { "prompt", "R0010" })
			t.expect(r.code).toBe(0)
			t.expect(r.stdout).toBe("R0010 prompt content\nsecond line")

			r = runZn(wtRepo, { "prompt", "R0010", "--path" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe(promptFile)

			r = runZn(wtRepo, { "prompt", "c0010" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("prompt takes a raft id (an issue's raft: ./zn find <id>)")

			r = runZn(wtRepo, { "prompt", "R0012" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr))
				.toBe("R0012 is not readied: run /z-ready R0012 (./zn ready R0012) in the main checkout")

			-- 7. raft-plan (lists c0010, --apply refused in main checkout & allowed in wt, extra arg refused)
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
			t.expect(isValidSkip(r.stdout)).toBe(true)

			r = runZn(mainRepo, { "raft-plan", "--apply" })
			t.expect(r.code).toBe(1)
			t.expect(has(r.stderr, "raft-plan --apply must run inside a worktree")).toBe(true)

			r = runZn(wtRepo, { "raft-plan", "extra" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("usage: raft-plan [--apply]")

			-- 8. rounds (origin/main .models.toml limits, raft default final + risky floor, --kind code, errors)
			r = runZn(wtRepo, { "rounds", "c0010" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout))
				.toBe("c0010 design: no review yet; run design review round 1 of at most 4")

			r = runZn(wtRepo, { "rounds", "R0010" })
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("R0010 final: no review yet; run final review round 1 of at most 5")

			r = runZn(wtRepo, { "rounds", "R0010", "--kind", "code" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "no per-layer code review was filed")).toBe(true)

			r = runZn(wtRepo, { "rounds" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr))
				.toBe("tracker rounds: usage: rounds <issue-or-raft-id> [--kind design|code|final]")

			r = runZn(wtRepo, { "rounds", "c0010", "--kind", "bogus" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr))
				.toBe("tracker rounds: rounds: --kind is design, code or final, not bogus")

			r = runZn(wtRepo, { "rounds", "c0052" })
			t.expect(r.code).toBe(1)
			t.expect(
				has(
					r.stderr,
					"tracker rounds: .trackers/z-nile/issues/c0052/.models.toml: order is gone; a role names its cli, then its fallbacks"
				)
			).toBe(true)

			-- 9. workstreams (parallel: yes, depends_on wave, non-raft refusal, unknown raft)
			r = runZn(wtRepo, { "workstreams", "R0012" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "raft R0012: 2 issues")).toBe(true)
			t.expect(has(r.stdout, "parallel: yes (wave 1: c0040 c0041)")).toBe(true)

			r = runZn(wtRepo, { "workstreams", "R0010" })
			t.expect(r.code).toBe(0)
			t.expect(has(r.stdout, "c0030 wave 1")).toBe(true)
			t.expect(has(r.stdout, "c0020 wave 2 after c0030 (depends_on)")).toBe(true)
			t.expect(has(r.stdout, "parallel: no")).toBe(true)

			r = runZn(wtRepo, { "workstreams", "c0010" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("c0010 is not a raft")

			r = runZn(wtRepo, { "workstreams", "R9999" })
			t.expect(r.code).toBe(1)
			t.expect(trim(r.stderr)).toBe("tracker workstreams: no such tracker item: R9999")
		end
	)
end)
