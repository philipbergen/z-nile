--!strict
-- f0475 AC1: `./zn skills` writes and `./zn skills --check` verifies `.agents/skills.json` alongside
-- `.claude/skills/*` from `skills.folders(registry)` via shared `skills.checkRoot`, refusing drift,
-- directories, symlinks, and committed `120000` `.agents/` links, and the repository commits
-- `.agents/skills.json`. Fixtures run under `.cache/f0475-skills` via @tests/lib/trackerfix.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local serde = require("@lune/serde")
local skills = require("@znile/engine/skills")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function doc(name: string): string
	return `---\nname: {name}\ndescription: d\n---\n\n# {name}\n`
end

local function joined(list: { string }): string
	return table.concat(list, "\n")
end

local f: trackerfix.Fixture
local wt = ""
local function zn(args: { string }): fixture.Result
	return trackerfix.tr(f, wt, args)
end

return t.spec("f0475 .agents/skills.json parity", function(it)
	it("agentsManifest emits canonical JSON in skills.folders order", function()
		local reg = projects.parse(
			'retired = []\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
				.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n\n'
				.. '[[project]]\nname = "snake"\nroot = ".trackers/snake"\n'
		) :: projects.Registry
		local folders = skills.folders(reg)
		local text: string = skills.agentsManifest(folders)
		t.expect(string.sub(text, -1)).toBe("\n")
		local decoded = serde.decode("json", text) :: any
		t.expect(type(decoded)).toBe("table")
		t.expect(#decoded.entries).toBe(3)
		t.expect(decoded.entries[1].path).toBe("z-nile/skills")
		t.expect(decoded.entries[2].path).toBe("pickman/skills")
		t.expect(decoded.entries[3].path).toBe("snake/skills")
	end)

	it("diffAgentsManifest detects every drift and ambiguity", function()
		local folders: { skills.Folder } = {
			{ project = "z-nile", path = "z-nile/skills" },
			{ project = "pickman", path = "pickman/skills" },
		}
		local exact: string = skills.agentsManifest(folders)
		t.expect(skills.diffAgentsManifest(folders, exact)).toEqual({})
		t.expect(has(joined(skills.diffAgentsManifest(folders, nil)), ".agents/skills.json: missing"))
			.toBe(true)
		t.expect(has(joined(skills.diffAgentsManifest(folders, "{not json")), "invalid JSON")).toBe(true)
		t.expect(
			has(
				joined(skills.diffAgentsManifest(folders, '{"entries":[{"path":"z-nile/skills"}],"extra":1}')),
				"unexpected key"
			)
		).toBe(true)
		t.expect(
			has(
				joined(skills.diffAgentsManifest(folders, '{"entries":[{"path":"z-nile/skills"}]}')),
				"missing entry pickman/skills"
			)
		).toBe(true)
		t.expect(
			has(
				joined(
					skills.diffAgentsManifest(
						folders,
						'{"entries":[{"path":"z-nile/skills"},{"path":"pickman/skills"},{"path":"other/skills"}]}'
					)
				),
				"unexpected entry other/skills"
			)
		).toBe(true)
		t.expect(
			has(
				joined(
					skills.diffAgentsManifest(
						folders,
						'{"entries":[{"path":"z-nile/skills"},{"path":"z-nile/skills"},{"path":"pickman/skills"}]}'
					)
				),
				"duplicate entry z-nile/skills"
			)
		).toBe(true)
		t.expect(
			has(
				joined(
					skills.diffAgentsManifest(
						folders,
						'{"entries":[{"path":"pickman/skills"},{"path":"z-nile/skills"}]}'
					)
				),
				"out of order"
			)
		).toBe(true)
	end)

	it("zn skills writes and --check verifies .agents/skills.json alongside .claude/skills/*", function()
		f = trackerfix.new("f0475-skills", {
			["pickman/skills/pickman-play/SKILL.md"] = doc("pickman-play"),
		})
		wt = `{f.base}/wt`
		fixture.git(f.main, { "worktree", "add", "-q", "-b", "agents-skills-work", wt, "main" })

		-- before write: --check reports missing .agents/skills.json and creates nothing
		local before = zn({ "skills", "--check" })
		t.expect(before.code).toBe(1)
		t.expect(has(before.stderr, ".agents/skills.json")).toBe(true)
		t.expect(fs.isDir(`{wt}/.agents`)).toBe(false)

		-- write creates both .claude/skills/* and .agents/skills.json
		local wrote = zn({ "skills" })
		if not wrote.ok then
			error(wrote.stderr .. wrote.stdout)
		end
		t.expect(fs.isFile(`{wt}/.agents/skills.json`)).toBe(true)
		local parsed = serde.decode("json", fs.readFile(`{wt}/.agents/skills.json`)) :: any
		t.expect(#parsed.entries).toBe(2)
		t.expect(parsed.entries[1].path).toBe("z-nile/skills")
		t.expect(parsed.entries[2].path).toBe("pickman/skills")
		t.expect(zn({ "skills", "--check" }).code).toBe(0)

		-- shared checkRoot agrees on healthy tree
		local count, planProbs, parityProbs = skills.checkRoot(wt)
		t.expect(count > 0).toBe(true)
		t.expect(planProbs).toEqual({})
		t.expect(parityProbs).toEqual({})

		-- second run is idempotent
		local second = zn({ "skills" })
		t.expect(second.ok).toBe(true)
		t.expect(has(second.stdout, "wrote .agents/skills.json")).toBe(false)

		-- drift in .agents/skills.json fails --check and checkRoot, and zn skills repairs it
		fs.writeFile(`{wt}/.agents/skills.json`, '{"entries":[{"path":"z-nile/skills"}]}\n')
		local drifted = zn({ "skills", "--check" })
		t.expect(drifted.code).toBe(1)
		t.expect(has(drifted.stderr, "pickman/skills")).toBe(true)
		local _, _, driftProbs = skills.checkRoot(wt)
		t.expect(has(joined(driftProbs), "pickman/skills")).toBe(true)
		t.expect(zn({ "skills" }).ok).toBe(true)
		t.expect(zn({ "skills", "--check" }).code).toBe(0)
	end)

	it(
		"symlinked, directory, or committed-symlink .agents paths are refused without writing outside",
		function()
			local outside = `{f.base}/outside-agents`
			fs.writeDir(outside)
			fs.writeFile(`{outside}/skills.json`, "keep-me\n")
			if fs.isDir(`{wt}/.agents`) then
				fs.removeDir(`{wt}/.agents`)
			end
			process.exec("ln", { "-s", outside, `{wt}/.agents` })
			local w = zn({ "skills" })
			t.expect(w.code).toBe(1)
			t.expect(has(w.stderr, ".agents: a link")).toBe(true)
			t.expect(fs.readFile(`{outside}/skills.json`)).toBe("keep-me\n")
			local c = zn({ "skills", "--check" })
			t.expect(c.code).toBe(1)
			t.expect(has(c.stderr, ".agents: a link")).toBe(true)
			-- checkRoot must not read through the linked .agents parent
			local _, _, linkProbs = skills.checkRoot(wt)
			t.expect(has(joined(linkProbs), ".agents: a link")).toBe(true)
			t.expect(has(joined(linkProbs), "invalid JSON")).toBe(false)

			-- directory at .agents/skills.json is refused by both skills and skills --check (F8)
			process.exec("rm", { "-f", `{wt}/.agents` })
			fs.writeDir(`{wt}/.agents/skills.json`)
			local wDir = zn({ "skills" })
			t.expect(wDir.code).toBe(1)
			t.expect(has(wDir.stderr, "directory")).toBe(true)
			local cDir = zn({ "skills", "--check" })
			t.expect(cDir.code).toBe(1)
			t.expect(has(cDir.stderr, "directory")).toBe(true)
			fs.removeDir(`{wt}/.agents/skills.json`)

			-- symlinked .agents/skills.json inside a real .agents dir is refused too
			process.exec("ln", { "-s", `{outside}/skills.json`, `{wt}/.agents/skills.json` })
			local w2 = zn({ "skills" })
			t.expect(w2.code).toBe(1)
			t.expect(has(w2.stderr, ".agents/skills.json: a link")).toBe(true)
			t.expect(fs.readFile(`{outside}/skills.json`)).toBe("keep-me\n")

			-- committed 120000 symlink at .agents/skills.json fails trackedNonLinks / --check even if working tree is replaced (F8)
			fixture.git(wt, { "add", ".agents/skills.json" })
			fixture.git(wt, { "commit", "-q", "-m", "committed symlink manifest" })
			process.exec("rm", { "-f", `{wt}/.agents/skills.json` })
			fs.writeFile(`{wt}/.agents/skills.json`, skills.agentsManifest(skills.folders(projects.load(wt))))
			local cTracked = zn({ "skills", "--check" })
			t.expect(cTracked.code).toBe(1)
			t.expect(has(cTracked.stderr, ".agents/skills.json")).toBe(true)
		end
	)

	it("real checkout .agents/skills.json matches registered skill folders", function()
		local manifestPath = `{TOP}/.agents/skills.json`
		t.expect(fs.isFile(manifestPath)).toBe(true)
		local folders = skills.folders(projects.load(TOP))
		local actual = fs.readFile(manifestPath)
		t.expect(skills.diffAgentsManifest(folders, actual)).toEqual({})
	end)
end)
