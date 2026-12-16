--!strict
-- c0609 AC6: protected files, boundcmd TOOLING, engine.STATE fixture isolation, and restated skills/usage docs.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0609 AC6: guards, fixture isolation, and restated docs", function(it)
	it(
		"protected files, TOOLING allowlist, and engine.copy fixture isolation cover the new settings reader",
		function()
			-- Luau & Go light.PROTECTED lists include the new settings reader and CLI entry.
			local lightLuau = read("z-nile/engine/light.luau")
			local lightGo = read("z-nile/go/internal/cmd/deliveryutil/readycheck.go")
			for _, p in { '"z-nile/lib/settings.luau"', '"z-nile/settings.luau"' } do
				t.assert(has(lightLuau, p), `light.luau missing {p}`)
				t.assert(has(lightGo, p), `deliveryutil/readycheck.go missing {p}`)
			end

			-- Luau & Go boundcmd TOOLING lists include z-nile/settings.
			t.assert(
				has(read("z-nile/engine/boundcmd.luau"), '"z-nile/settings"'),
				"boundcmd.luau missing z-nile/settings"
			)
			t.assert(
				has(read("z-nile/go/internal/boundcmd/boundcmd.go"), '"z-nile/settings"'),
				"boundcmd.go missing z-nile/settings"
			)

			-- engine.luau excludes settings.toml from copied/emptied fixtures so future owner switches never break suite fixtures.
			local eng = read("z-nile/tests/lib/engine.luau")
			t.assert(has(eng, '["settings.toml"] = true'), "engine.STATE does not exclude settings.toml")
			t.assert(
				has(eng, ":(exclude)z-nile/settings.toml"),
				"engine.PATHSPECS does not exclude z-nile/settings.toml"
			)
		end
	)

	it(
		"skills and usage document the four switches, narrowed app_page, shared GOCACHE, async sync --sync-board, and conditional z-idea G1 risk guess",
		function()
			local zzTest = read("z-nile/skills/zz-test/SKILL.md")
			for _, phrase in { "go_test_cache", "ZN_GO_TEST_CACHE", "app page (node)", "go-build" } do
				t.assert(has(zzTest, phrase), `zz-test missing {phrase}`)
			end

			local zzRules = read("z-nile/skills/zz-rules/SKILL.md")
			for _, phrase in { "--sync-board", "pre_code_approval", "lessons_harvest", "mutants" } do
				t.assert(has(zzRules, phrase), `zz-rules missing {phrase}`)
			end

			local zIdea = read("z-nile/skills/z-idea/SKILL.md")
			t.assert(
				has(zIdea, "pre_code_approval"),
				"z-idea/SKILL.md does not note pre_code_approval = off drops mandatory G1 risk guess"
			)

			local zzExec = read("z-nile/skills/zz-execute/SKILL.md")
			t.assert(
				has(zzExec, "mutants") and has(zzExec, "lessons_harvest"),
				"zz-execute/SKILL.md missing mutants/lessons_harvest switches"
			)

			local mainUsage = read("z-nile/engine/main.luau")
			local goUsage = read("z-nile/go/internal/cmd/stateutil/render.go")
			t.assert(has(mainUsage, "--sync-board"), "main.luau usage missing --sync-board")
			t.assert(has(goUsage, "--sync-board"), "stateutil/render.go usage missing --sync-board")
		end
	)
end)
