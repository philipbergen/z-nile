--!strict
-- f0472 AC5: salvage appears in USAGE, stays out of READ_ONLY and the main-checkout allowed list, enforces
-- refuseInMainCheckout, and is documented in zz-rules, z-stop and zz-execute.
-- c0524: main.luau is gone; the Go zn's USAGE is stateutil.UsageText, its READ_ONLY (the commands the repository
-- guard exempts) for this wave is waveCExemptRepoRoot in cmd/zn/wave_c.go, and salvage is internal/cmd/salvage.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0472 docs and wiring", function(it)
	it("main.luau lists salvage in USAGE, keeps it out of READ_ONLY, and guards the main checkout", function()
		local render = read("z-nile/go/internal/cmd/stateutil/render.go")
		local usage = string.match(render, "const UsageText = `(.-)`")
		t.expect(usage ~= nil).toBe(true)
		t.expect(has(usage, "\n  salvage <R-id> --from <stopped-R-id>")).toBe(true)

		local waveC = read("z-nile/go/cmd/zn/wave_c.go")
		local readOnly = string.match(waveC, "func waveCExemptRepoRoot%(name string%) bool {(.-)\n}")
		t.expect(readOnly ~= nil).toBe(true)
		t.expect(has(readOnly, "salvage")).toBe(false)

		-- c0441 override: salvage moved to its own command file (c0524: the Go internal/cmd/salvage)
		local salvage = read("z-nile/go/internal/cmd/salvage/salvage.go")
		t.expect(has(salvage, 'cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "salvage"')).toBe(true)
	end)

	it(
		"zz-rules, z-stop and zz-execute document ./zn salvage and keep it out of main-checkout allowed commands",
		function()
			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			local allowed = string.match(
				rules,
				"The complete list of commands that may run there:\n(.-)\n   The tracker enforces"
			)
			t.expect(allowed ~= nil).toBe(true)
			t.expect(has(allowed, "`salvage`")).toBe(false)
			t.expect(has(rules, "| salvage | `./zn salvage <R-id> --from <stopped-R-id>` |")).toBe(true)

			local stopSkill = read("z-nile/skills/z-stop/SKILL.md")
			t.expect(has(stopSkill, "./zn salvage")).toBe(true)

			local execSkill = read("z-nile/skills/zz-execute/SKILL.md")
			t.expect(has(execSkill, "./zn salvage")).toBe(true)
		end
	)
end)
