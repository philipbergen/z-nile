--!strict
-- c0515 AC3: Non-goals and starter fixture invariants — go.mod stays stdlib-only, check.sh never runs zn eval,
-- starter fixtures exist for catch, clean, and injection under z-nile/evals/, and zz-rules documents eval.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

return t.spec("c0515 AC3 non-goals, starter fixtures, and docs", function(it)
	it("keeps z-nile/go/go.mod stdlib-only and keeps z-nile/check.sh free of zn eval", function()
		local top = checkout()
		local gomod = fs.readFile(`{top}/z-nile/go/go.mod`)
		t.expect(string.find(gomod, "\nrequire", 1, true) == nil).toBe(true)
		t.expect(string.find(gomod, "require (", 1, true) == nil).toBe(true)

		local checkSh = fs.readFile(`{top}/z-nile/check.sh`)
		t.expect(string.find(checkSh, "zn eval", 1, true) == nil).toBe(true)
		t.expect(string.find(checkSh, "./zn eval", 1, true) == nil).toBe(true)
	end)

	it(
		"ships starter fixtures for catch, clean, and injection under z-nile/evals and documents eval in zz-rules",
		function()
			local top = checkout()
			local evalsDir = `{top}/z-nile/evals`
			t.expect(fs.isDir(evalsDir)).toBe(true)

			local seenKinds: { [string]: boolean } = {}
			for _, entry in fs.readDir(evalsDir) do
				local manifest = `{evalsDir}/{entry}/case.toml`
				if fs.isFile(manifest) then
					local text = fs.readFile(manifest)
					local kind = string.match(text, 'kind%s*=%s*"([^"]+)"')
					if kind then
						seenKinds[kind] = true
					end
					local pf = string.match(text, 'prompt_file%s*=%s*"([^"]+)"') or "prompt.md"
					t.expect(fs.isFile(`{evalsDir}/{entry}/{pf}`)).toBe(true)
				end
			end
			t.expect(seenKinds["catch"]).toBe(true)
			t.expect(seenKinds["clean"]).toBe(true)
			t.expect(seenKinds["injection"]).toBe(true)

			local zzRules = fs.readFile(`{top}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(string.find(zzRules, "./zn eval", 1, true) ~= nil).toBe(true)
		end
	)
end)
