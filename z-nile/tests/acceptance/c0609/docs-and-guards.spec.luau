--!strict
-- c0609 AC6: protected files, boundcmd TOOLING, engine.STATE fixture isolation, and restated skills/usage docs.
-- c0524 narrowed it to the Go engine: the Luau engine (light.luau, boundcmd.luau, main.luau) and the standalone
-- z-nile/settings script are gone, the settings reader the runner keeps is z-nile/tests/lib/testsettings.luau, and
-- the gate reads its switches through `./zn settings`, the Go zn under the protected z-nile/go/ folder.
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
			-- the Go light.PROTECTED lists hold the runner's settings reader and the folder of the Go settings command
			local lightGo = read("z-nile/go/internal/cmd/deliveryutil/readycheck.go")
			t.assert(
				has(lightGo, '"z-nile/tests/lib/testsettings.luau"'),
				"deliveryutil/readycheck.go missing z-nile/tests/lib/testsettings.luau"
			)
			t.assert(has(lightGo, '"z-nile/go/"'), "deliveryutil/readycheck.go does not protect z-nile/go/")
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/cmd/settings/settings.go`),
				"no Go settings command (z-nile/go/internal/cmd/settings/settings.go)"
			)

			-- boundcmd's TOOLING lists `lune run` targets; the settings reader is now `./zn settings`, bounded by zn
			-- itself, so it is no `lune run` target any more and the Go list keeps the runner it does start
			local tooling = string.match(
				read("z-nile/go/internal/boundcmd/boundcmd.go"),
				"var ToolingTargets = setOf%((.-)%)"
			) or ""
			t.assert(
				has(tooling, '"z-nile/tests/run"'),
				"boundcmd.go ToolingTargets missing z-nile/tests/run"
			)
			t.assert(
				not has(tooling, '"z-nile/settings"'),
				"boundcmd.go still lists the retired z-nile/settings script"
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

			local goUsage = read("z-nile/go/internal/cmd/stateutil/render.go")
			t.assert(has(goUsage, "--sync-board"), "stateutil/render.go usage missing --sync-board")
		end
	)
end)
