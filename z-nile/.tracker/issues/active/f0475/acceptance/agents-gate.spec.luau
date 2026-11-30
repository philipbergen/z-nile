--!strict
-- f0475 AC7: `.agents/` files are kept in tooling watch lists (`watch.forSuite`, `watch.isSource`), trigger
-- z-nile static stages (`sel.forces`), are protected by `light.PROTECTED` (with `guard-bash.luau`,
-- `doctor.luau`, and `select.luau`), and `z-nile/check.sh --static` runs `./zn doctor --parity` when
-- `.agents/` exists, failing when `.agents/agents/verifier.md` gains a write tool or `.agents/hooks.json`
-- drops a guard. Fixture lives under `.cache/f0475-gate` (trackerfix).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local light = require("@znile/engine/light")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local sel = require("@znile/lib/select")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")
local watch = require("@znile/lib/watch")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function realLune(): string
	local r = process.exec("/usr/bin/which", { "lune" })
	local p = (string.gsub(r.stdout, "%s+$", ""))
	if not (r.ok and string.sub(p, 1, 1) == "/") then
		r = process.exec("sh", { "-c", "command -v lune" })
		p = (string.gsub(r.stdout, "%s+$", ""))
	end
	assert(r.ok and string.sub(p, 1, 1) == "/", "missing system tool lune")
	local home = process.env.HOME or ""
	if home ~= "" and has(p, "/.rokit/bin/") then
		local root = `{home}/.rokit/tool-storage/lune-org/lune`
		if fs.isDir(root) then
			local dirs = fs.readDir(root)
			table.sort(dirs)
			for i = #dirs, 1, -1 do
				local cand = `{root}/{dirs[i]}/lune`
				if fs.isFile(cand) then
					return cand
				end
			end
		end
	end
	return p
end

local function buildFastGateBin(base: string): (string, string)
	local bin = `{base}/gate-bin`
	local fakeHome = `{base}/gate-home`
	if fs.isDir(bin) then
		fs.removeDir(bin)
	end
	fs.writeDir(bin)
	local ln = process.exec("ln", { "-s", realLune(), `{bin}/lune` })
	assert(ln.ok, ln.stderr)
	-- Provide fake Lune typedefs so check.sh does not run `lune setup` inside the fixture
	local lv = string.match(process.exec("lune", { "--version" }).stdout, "%S+%s+(%S+)") or "0.10.5"
	fs.writeDir(`{fakeHome}/.lune/.typedefs/{lv}`)
	for _, tool in { "stylua", "selene", "luau-lsp" } do
		fs.writeFile(`{bin}/{tool}`, "#!/bin/sh\nexit 0\n")
		process.exec("chmod", { "+x", `{bin}/{tool}` })
	end
	-- Stub go as unavailable so check.sh --static skips cold znlive compilation inside the jailed spec (R2 F4)
	fs.writeFile(`{bin}/go`, "#!/bin/sh\nexit 1\n")
	process.exec("chmod", { "+x", `{bin}/go` })
	-- Keep curl offline-safe in case globalTypes.d.luau is not cached in the fixture
	fs.writeFile(
		`{bin}/curl`,
		'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
	)
	process.exec("chmod", { "+x", `{bin}/curl` })
	return bin, fakeHome
end

return t.spec("f0475 .agents/ gate and watch-map protection", function(it)
	it(
		".agents/ changes select tooling static stages, trigger light.PROTECTED, and fail z-nile/check.sh on violations",
		function()
			-- Pure watch + select rules: .agents/ and .claude/ stay in tooling watches, .agents/agents/*.md is source
			t.expect(watch.isSource(".agents/hooks.json")).toBe(true)
			t.expect(watch.isSource(".agents/skills.json")).toBe(true)
			t.expect(watch.isSource(".agents/agents/verifier.md")).toBe(true)
			t.expect(watch.isSource("README.md")).toBe(false)
			t.expect(watch.isSource("z-nile/README.md")).toBe(false)

			local paths = {
				".agents/hooks.json",
				".agents/skills.json",
				".agents/agents/verifier.md",
				".claude/settings.json",
				"pickman/src/A.luau",
			}
			t.expect(watch.forSuite("z-nile/tests/tooling/a.spec.luau", paths)).toEqual({
				".agents/agents/verifier.md",
				".agents/hooks.json",
				".agents/skills.json",
				".claude/settings.json",
			})
			t.expect(watch.forSuite("pickman/tests/unit/a.spec.luau", paths)).toEqual({
				"pickman/src/A.luau",
			})

			local rules = sel.rules(projects.load(TOP))
			t.expect(sel.forces(rules, ".agents/hooks.json")).toBe("z-nile")
			t.expect(sel.forces(rules, ".agents/agents/verifier.md")).toBe("z-nile")
			t.expect(sel.forces(rules, ".claude/settings.json")).toBe("z-nile")
			t.expect(sel.staticProjects(rules, { ".agents/hooks.json" })).toEqual({ "z-nile" })
			t.expect(sel.staticProjects(rules, { ".agents/agents/verifier.md" })).toEqual({ "z-nile" })

			-- light.PROTECTED flags .agents/*, guard-bash.luau, doctor.luau, and select.luau (F7)
			for _, guardedPath in
				{
					".agents/hooks.json",
					".agents/agents/verifier.md",
					"z-nile/engine/doctor.luau",
					"z-nile/guard-bash.luau",
					"z-nile/lib/select.luau",
				}
			do
				local _, why = light.judgeDiff(`1\t0\t{guardedPath}\n`)
				t.expect(why ~= nil).toBe(true)
				t.expect(has(why or "", guardedPath)).toBe(true)
			end

			-- Fixture: z-nile/check.sh --static --project z-nile executes ./zn doctor --parity end-to-end (F8)
			local f = trackerfix.new("f0475-gate", {
				[".claude/settings.json"] = fs.readFile(`{TOP}/.claude/settings.json`),
				[".agents/hooks.json"] = fs.readFile(`{TOP}/.agents/hooks.json`),
				[".agents/agents/verifier.md"] = fs.readFile(`{TOP}/.agents/agents/verifier.md`),
			})
			local wt = `{f.base}/wt`
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "gate-parity", wt, "main" })
			t.expect(trackerfix.tr(f, wt, { "skills" }).ok).toBe(true)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "parity" })

			local fastBin, fakeHome = buildFastGateBin(f.base)
			local gateEnv = {
				PATH = `{fastBin}:{process.env.PATH or ""}`,
				HOME = fakeHome,
				ZN_MEASURED = "1",
			}

			local okPlan = process.exec("bash", { `{wt}/z-nile/check.sh`, "--plan", "--project", "z-nile" }, {
				cwd = wt,
				env = gateEnv,
			})
			t.expect(okPlan.ok).toBe(true)
			t.expect(has(okPlan.stdout, "agents parity: .agents")).toBe(true)

			-- Healthy tree passes z-nile/check.sh --static --project z-nile
			local okStatic = process.exec(
				"bash",
				{ `{wt}/z-nile/check.sh`, "--static", "--project", "z-nile" },
				{ cwd = wt, env = gateEnv }
			)
			if not okStatic.ok then
				error(
					`healthy check.sh --static failed ({okStatic.code}): {okStatic.stdout}\n{okStatic.stderr}`
				)
			end
			t.expect(has(okStatic.stdout, "GATE PASSED (static)")).toBe(true)

			-- Adding a write tool to verifier.md fails z-nile/check.sh --static --project z-nile (asserting gsub matched, F4)
			local verPath = `{wt}/.agents/agents/verifier.md`
			local origVer = fs.readFile(verPath)
			local mutVer, nReplaced =
				string.gsub(origVer, "  %- run_command", "  - run_command\n  - write_to_file")
			t.expect(nReplaced).toBe(1)
			fs.writeFile(verPath, mutVer)
			local badVerGate = process.exec(
				"bash",
				{ `{wt}/z-nile/check.sh`, "--static", "--project", "z-nile" },
				{ cwd = wt, env = gateEnv }
			)
			t.expect(badVerGate.ok).toBe(false)
			t.expect(has(badVerGate.stdout .. badVerGate.stderr, "parity:verifier")).toBe(true)
			fs.writeFile(verPath, origVer)

			-- Removing guard-bash from .agents/hooks.json fails z-nile/check.sh --static --project z-nile
			local agyHooksFile = `{wt}/.agents/hooks.json`
			local origAgyHooks = fs.readFile(agyHooksFile)
			fs.writeFile(agyHooksFile, "{}\n")
			local badHooksGate = process.exec(
				"bash",
				{ `{wt}/z-nile/check.sh`, "--static", "--project", "z-nile" },
				{ cwd = wt, env = gateEnv }
			)
			t.expect(badHooksGate.ok).toBe(false)
			t.expect(has(badHooksGate.stdout .. badHooksGate.stderr, "parity:hooks")).toBe(true)
			fs.writeFile(agyHooksFile, origAgyHooks)

			-- Removing .agents omits the agents parity stage in --plan (keeps fixtures without .agents green)
			fs.removeDir(`{wt}/.agents`)
			local noAgentsPlan = process.exec(
				"bash",
				{ `{wt}/z-nile/check.sh`, "--plan", "--project", "z-nile" },
				{
					cwd = wt,
					env = gateEnv,
				}
			)
			t.expect(noAgentsPlan.ok).toBe(true)
			t.expect(has(noAgentsPlan.stdout, "agents parity")).toBe(false)
		end
	)
end)
