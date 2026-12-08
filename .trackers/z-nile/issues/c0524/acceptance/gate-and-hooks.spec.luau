--!strict
-- c0524 AC6: Gate, lib shims, spec runner, hostile helper, and pre-bash hook invoke Go zn with zero
-- z-nile/lib/*.pl or Lune engine calls while keeping standalone inline perl in fence.sh and hooks.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- Strip shell/Luau comment lines before checking live invocations.
local function activeText(rel: string): string
	local isLuau = string.sub(rel, -5) == ".luau"
	local out: { string } = {}
	for line in string.gmatch(read(rel), "[^\n]+") do
		local isComment = if isLuau
			then string.match(line, "^%s*%-%-") ~= nil
			else string.match(line, "^%s*#") ~= nil
		if not isComment then
			table.insert(out, line)
		end
	end
	return table.concat(out, "\n")
end

return t.spec("c0524 AC6 gate, runner, libs, and hooks wired to Go zn", function(it)
	it(
		"gate, lib shims, spec runner, hostile helper, homespec, cachepaths, tooling guards, and pre-bash hook call Go zn with zero lib/*.pl or Lune engine calls while keeping inline perl in fence/hooks",
		function()
			local rewired = {
				"z-nile/check.sh",
				"z-nile/lib/gatequeue.sh",
				"z-nile/lib/ac.sh",
				"z-nile/lib/fence.sh",
				"z-nile/tests/run.luau",
				"z-nile/tests/lib/hostile.luau",
				"z-nile/tests/lib/homespec.luau",
				"z-nile/tests/tooling/repo-fence.spec.luau",
				"z-nile/tests/tooling/own-acceptance-callers.spec.luau",
				"scripts/hooks/pre-bash.sh",
			}
			local forbidden = {
				"bounded.pl",
				"gatequeue.pl",
				"measure.pl",
				"replace-file.pl",
				"lune run z-nile/roots",
				"lune run z-nile/affected",
				"lune run z-nile/watch-check",
				"lune run z-nile/reach-check",
				"lune run z-nile/guard-bash",
				"z-nile/roots.luau",
			}
			local bad: { string } = {}
			for _, rel in rewired do
				local code = activeText(rel)
				for _, pat in forbidden do
					if has(code, pat) then
						table.insert(bad, `{rel}: {pat}`)
					end
				end
			end
			t.expect(bad).toEqual({})

			-- Positive checks for Go zn wiring
			local checkSh = activeText("z-nile/check.sh")
			t.expect(has(checkSh, "zn reach-check")).toBe(true)
			t.expect(has(checkSh, "zn replace-file")).toBe(true)
			t.expect(has(checkSh, "zn watch-check")).toBe(true)
			t.expect(has(checkSh, "zn roots")).toBe(true)
			t.expect(has(checkSh, "zn affected")).toBe(true)
			t.expect(has(checkSh, "gobuild.sh")).toBe(true)

			t.expect(has(activeText("z-nile/lib/gatequeue.sh"), "gate-queue")).toBe(true)
			t.expect(has(activeText("z-nile/lib/ac.sh"), "roots --projects")).toBe(true)
			t.expect(has(activeText("z-nile/lib/fence.sh"), "roots --projects")).toBe(true)
			t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "guard-bash")).toBe(true)
			t.expect(has(activeText("z-nile/tests/run.luau"), "ZN_PREBUILT_ZN")).toBe(true)
			t.expect(has(activeText("z-nile/tests/lib/homespec.luau"), "roots")).toBe(true)

			-- cachepaths.luau scans root zn and non-test Go files, supports Go filepath.Join(".cache", "<dir>"),
			-- and anchors EXTERNAL_DIRS.zn at assets/extract.go
			local cpText = activeText("z-nile/tests/lib/cachepaths.luau")
			t.expect(has(cpText, "internal/payload/safe.go")).toBe(false)
			t.expect(has(cpText, "z-nile/go/internal/assets/extract.go")).toBe(true)
			t.expect(has(cpText, "%.go$")).toBe(true)
			t.expect(has(cpText, "GO_CACHE_DIR_PAT")).toBe(true)

			-- repo-fence.spec.luau reads projects.toml via zn roots (not z-nile/engine/projects.luau);
			-- own-acceptance-callers.spec.luau scans z-nile/go
			local rfText = activeText("z-nile/tests/tooling/repo-fence.spec.luau")
			t.expect(has(rfText, "z-nile/engine/projects.luau")).toBe(false)
			t.expect(has(rfText, "roots")).toBe(true)
			local oaText = activeText("z-nile/tests/tooling/own-acceptance-callers.spec.luau")
			t.expect(has(oaText, "z-nile/go")).toBe(true)

			-- User Ruling Q4A: standalone inline perl in fence.sh and post-edit/session-end hooks stays intact
			t.expect(has(activeText("z-nile/lib/fence.sh"), "perl")).toBe(true)
			t.expect(has(activeText("scripts/hooks/post-edit.sh"), "perl")).toBe(true)
			t.expect(has(activeText("scripts/hooks/session-end.sh"), "perl")).toBe(true)
		end
	)

	it("z-nile/check.sh --plan passes on the real repository", function()
		local r = process.exec("bash", { "z-nile/check.sh", "--plan" }, {
			cwd = TOP,
			env = { ZN_MEASURED = "1" },
		})
		t.assert(r.ok, `z-nile/check.sh --plan failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
		t.expect(has(r.stdout, "go build: znlive\n")).toBe(true)
		t.expect(has(r.stdout, "go build: zn\n")).toBe(true)
	end)
end)
