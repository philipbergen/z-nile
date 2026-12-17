--!strict
-- c0613 AC5: proof-cache is registered in boundcmd TOOLING (Luau and Go), light.PROTECTED.files
-- (Luau and Go), cachepaths.ALLOWED, watch-net ZN_PROOF_CACHE=off (Luau and Go), live-*.watch.txt,
-- and zz-test/zz-rules skills document proof receipts while keeping c0581/docs.spec.luau green.
-- c0524: the Luau engine and the z-nile/proof-cache script are gone; the gate calls the Go `./zn proof-cache`, which zn
-- bounds itself (no `lune run` TOOLING target), under the protected z-nile/go/ folder, and the watch-net is Go's.
local cachepaths = require("@tests/lib/cachepaths")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0613 AC5: guards, allowlists, watch files, and skills docs", function(it)
	it(
		"proof-cache is registered in boundcmd TOOLING, light.PROTECTED.files (Luau and Go), cachepaths.ALLOWED, watch-net ZN_PROOF_CACHE=off (Luau and Go), live watch files, and zz-test/zz-rules skills document proof receipts",
		function()
			-- 1. boundcmd TOOLING: the proof cache is `./zn proof-cache`, no `lune run` target any more
			local tooling = string.match(
				fs.readFile(`{TOP}/z-nile/go/internal/boundcmd/boundcmd.go`),
				"var ToolingTargets = setOf%((.-)%)"
			) or ""
			t.expect(has(tooling, '"z-nile/tests/run"')).toBe(true)
			t.expect(has(tooling, '"z-nile/proof-cache"')).toBe(false)
			t.expect(fs.isFile(`{TOP}/z-nile/go/internal/cmd/proofcache/cmd.go`)).toBe(true)

			-- 2. light.PROTECTED: the proof cache's Go code is under the protected z-nile/go/ folder
			local goLight = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.expect(has(goLight, '"z-nile/go/"')).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/go/internal/proofcache/proofcache.go`)).toBe(true)

			-- 3. watch-net ZN_PROOF_CACHE=off (Go)
			t.expect(has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/watchcmd/net.go`), "ZN_PROOF_CACHE"))
				.toBe(true)

			-- 4. cachepaths.ALLOWED scan passes with zero unlisted/stale entries
			local problems = cachepaths.scan(cachepaths.files(), cachepaths.ALLOWED)
			t.expect(#problems).toBe(0)

			-- 5. live-*.watch.txt include new Go source files
			-- c0524 override: live-autostart and livecall were white-box specs of the deleted engine, retired with it
			for _, wf in
				{
					"z-nile/tests/tooling/live-cli.watch.txt",
				}
			do
				local wtext = fs.readFile(`{TOP}/{wf}`)
				t.expect(has(wtext, "z-nile/go/internal/proofcache/proofcache.go")).toBe(true)
				t.expect(has(wtext, "z-nile/go/internal/proofcache/donevalidate.go")).toBe(true)
			end

			-- 6. Skills documentation (zz-test and zz-rules)
			local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			t.expect(has(zzTest, "~/.cache/zn/proofs")).toBe(true)
			t.expect(has(zzTest, "ZN_PROOF_CACHE=off")).toBe(true)
			t.expect(has(zzTest, "watch-net")).toBe(true)
			local zzRules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(zzRules, "proof")).toBe(true)
			t.expect(has(zzRules, "ZN_PROOF_CACHE")).toBe(true)
		end
	)
end)
