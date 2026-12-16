--!strict
-- c0557 AC4: z-nile/tests/meta/architecture.spec.luau and z-nile/tests/meta/bound-every-probe.spec.luau
-- reach zero Engine Luau in `./zn go-status` (naming=0, clean>=2), preserve their existing checks against
-- the merge base, bound-every-probe exercises scripts/hooks/pre-bash.sh and graduated.tsv directly while
-- staying excluded from go-parity --list.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil
local REQ = "req" .. "uire"
local AT = "@"
local FORBIDDEN_REQS = {
	AT .. "znile/" .. "engine/",
	AT .. "znile/" .. "lib/",
	AT .. "scripts/",
	"../../lib/graph",
}

-- Strips inline `--` and block `--[=[...]=]` Luau comments while keeping string literals intact (zero while loops).
local function stripLuauComments(src: string): string
	local out: { string } = {}
	local i = 1
	local n = #src
	for _ = 1, n do
		if i > n then
			break
		end
		local b = string.byte(src, i)
		if b == 45 and string.byte(src, i + 1) == 45 then
			local eq = string.match(src, "^%[(=*)%[", i + 2)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 4 + #eq, true)
				i = if closeEnd then closeEnd + 1 else n + 1
			else
				local nl = string.find(src, "\n", i + 2, true)
				if nl then
					table.insert(out, "\n")
					i = nl + 1
				else
					i = n + 1
				end
			end
		elseif b == 91 then
			local eq = string.match(src, "^%[(=*)%[", i)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 2 + #eq, true)
				local stop = closeEnd or n
				table.insert(out, string.sub(src, i, stop))
				i = stop + 1
			else
				table.insert(out, "[")
				i += 1
			end
		elseif b == 34 or b == 39 or b == 96 then
			local j = i + 1
			for _ = j, n do
				if j > n then
					break
				end
				local c = string.byte(src, j)
				if c == 92 then
					j += 2
				elseif c == b then
					j += 1
					break
				else
					j += 1
				end
			end
			table.insert(out, string.sub(src, i, math.min(j - 1, n)))
			i = j
		else
			table.insert(out, string.sub(src, i, i))
			i += 1
		end
	end
	return table.concat(out)
end

local function replaceLiteralOnce(src: string, old: string, repl: string): (string, number)
	local s, e = string.find(src, old, 1, true)
	if not s or not e then
		return src, 0
	end
	local second = string.find(src, old, e + 1, true)
	local count = if second then 2 else 1
	return string.sub(src, 1, s - 1) .. repl .. string.sub(src, e + 1), count
end

local function extractSpan(normSrc: string, rawStart: string, rawEnd: string): string?
	local startMarker = pin.normalise(rawStart)
	local endMarker = pin.normalise(rawEnd)
	local s = string.find(normSrc, startMarker, 1, true)
	if not s then
		return nil
	end
	local _, e = string.find(normSrc, endMarker, s, true)
	if not e then
		return nil
	end
	return string.sub(normSrc, s, e)
end

return t.spec("c0557 AC4 z-nile/tests/meta decoupling", function(it)
	it(
		"z-nile/tests/meta architecture and bound-every-probe specs reach zero Engine Luau, preserve checks, and stay excluded from go-parity",
		function()
			-- 0. Self-check comment stripper preserves `--` inside strings while stripping inline/block comments
			local sample =
				`local a = "x -- {AT}scripts/keep"\nlocal b = 1 -- {AT}scripts/drop\n--[=[ {AT}scripts/block ]=] local c = 2`
			local sampleOut = stripLuauComments(sample)
			t.expect(string.find(sampleOut, AT .. "scripts/keep", 1, true) ~= nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/drop", 1, true) == nil).toBe(true)
			t.expect(string.find(sampleOut, AT .. "scripts/block", 1, true) == nil).toBe(true)

			-- 0b. When sequestered, verify all merge-base anchors up front so prep proves every baseSha anchor
			local expArchDigest: string? = nil
			local helpersSpan: string? = nil
			local agentsSpan: string? = nil
			local retiredLine = pin.normalise(
				"t.expect(fs.isFile(`{TOP}/z-nile/skills/zz-review/lessons/bound-every-probe.md`)).toBe(false)"
			)
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
				local baseSha = trim(mb.stdout)

				local archShow = process.exec(
					"git",
					{ "show", `{baseSha}:z-nile/tests/meta/architecture.spec.luau` },
					{ cwd = TOP }
				)
				t.assert(archShow.ok, `git show architecture.spec.luau failed: {archShow.stderr}`)
				local expArch, archCount = replaceLiteralOnce(
					archShow.stdout,
					`{REQ}("../../lib/graph")`,
					`{REQ}("{AT}tests/lib/graph")`
				)
				t.assert(archCount == 1, `architecture.spec.luau base blob moved: count={archCount}`)
				expArchDigest = pin.digest(expArch)

				local bpShow = process.exec(
					"git",
					{ "show", `{baseSha}:z-nile/tests/meta/bound-every-probe.spec.luau` },
					{ cwd = TOP }
				)
				t.assert(bpShow.ok, `git show bound-every-probe.spec.luau failed: {bpShow.stderr}`)
				local baseNorm = pin.normalise(bpShow.stdout)
				helpersSpan = extractSpan(
					baseNorm,
					"local ENFORCING = {",
					"return if to then string.sub(agents, from, to) else nil\nend"
				)
				t.assert(helpersSpan ~= nil, "missing ENFORCING..sentence span in base bound-every-probe")
				agentsSpan = extractSpan(
					baseNorm,
					'local rule = sentence(read("AGENTS.md"))',
					"t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)\n\tend"
				)
				t.assert(agentsSpan ~= nil, "missing AGENTS.md..ENFORCING span in base bound-every-probe")
				t.assert(
					string.find(baseNorm, retiredLine, 1, true) ~= nil,
					"missing retired-file-absent assertion in base bound-every-probe"
				)
			end

			-- 1. go-status shows z-nile/tests/meta with naming=0 and clean>=2
			local st = process.exec("bash", { `{TOP}/zn`, "go-status" }, { cwd = TOP })
			t.assert(st.ok, `go-status failed ({st.code}):\n{st.stderr}{st.stdout}`)
			local row = string.match(st.stdout, "\nz%-nile/tests/meta  [^\n]+")
			t.assert(row ~= nil, "go-status missing z-nile/tests/meta row")
			local naming = tonumber(string.match(row :: string, "naming=(%d+)")) or -1
			local clean = tonumber(string.match(row :: string, "clean=(%d+)")) or -1
			t.expect(naming).toBe(0)
			t.expect(clean >= 2).toBe(true)

			-- 2. architecture.spec.luau and bound-every-probe.spec.luau have zero Engine Luau requires in code
			for _, rel in
				{
					"z-nile/tests/meta/architecture.spec.luau",
					"z-nile/tests/meta/bound-every-probe.spec.luau",
				}
			do
				local codeOnly = stripLuauComments(fs.readFile(`{TOP}/{rel}`))
				for _, bad in FORBIDDEN_REQS do
					t.expect(`{rel} names {bad}: {string.find(codeOnly, bad, 1, true) ~= nil}`)
						.toBe(`{rel} names {bad}: false`)
				end
			end

			-- 3. bound-every-probe.spec.luau exercises pre-bash.sh (exit 2 naming {TOP}/zn run --time + exit 0) and graduated.tsv directly
			local bpText = fs.readFile(`{TOP}/z-nile/tests/meta/bound-every-probe.spec.luau`)
			local bpCode = stripLuauComments(bpText)
			t.expect(string.find(bpCode, "pre-bash.sh", 1, true) ~= nil).toBe(true)
			t.expect(string.find(bpCode, "/zn run --time", 1, true) ~= nil).toBe(true)
			t.expect(string.find(bpCode, "toBe(2)", 1, true) ~= nil).toBe(true)
			t.expect(string.find(bpCode, "toBe(0)", 1, true) ~= nil).toBe(true)
			t.expect(string.find(bpCode, "graduated.tsv", 1, true) ~= nil).toBe(true)
			t.expect(string.find(bpCode, "zz-review/bound-every-probe\\t", 1, true) ~= nil).toBe(true)

			-- 4. Sequestered merge-base pins for architecture.spec.luau (whole-file) and bound-every-probe.spec.luau
			--    (preserved ENFORCING, sentence, AGENTS.md, and retired-file-absent blocks)
			if IS_SEQUESTERED then
				local headArch = fs.readFile(`{TOP}/z-nile/tests/meta/architecture.spec.luau`)
				t.expect(pin.digest(headArch)).toBe(expArchDigest :: string)

				local headNorm = pin.normalise(bpText)
				t.expect(string.find(headNorm, helpersSpan :: string, 1, true) ~= nil).toBe(true)
				t.expect(string.find(headNorm, agentsSpan :: string, 1, true) ~= nil).toBe(true)
				t.expect(string.find(headNorm, retiredLine, 1, true) ~= nil).toBe(true)
			end

			-- 5. scripts/hooks/pre-bash.sh refuses bare probe (exit 2 naming {TOP}/zn run --time via ZN_CHECKOUT) and accepts wrapped
			local bare = process.exec("bash", { `{TOP}/scripts/hooks/pre-bash.sh` }, {
				cwd = TOP,
				stdio = { stdin = '{"tool_input":{"command":"lune run probe.luau"}}' },
			})
			t.expect(bare.code).toBe(2)
			t.expect(string.find(bare.stderr, `{TOP}/zn run --time`, 1, true) ~= nil).toBe(true)
			local wrapped = process.exec("bash", { `{TOP}/scripts/hooks/pre-bash.sh` }, {
				cwd = TOP,
				stdio = { stdin = '{"tool_input":{"command":"./zn run --time 60 -- lune run probe.luau"}}' },
			})
			t.expect(wrapped.code).toBe(0)

			-- 6. Pre-cutover only: bound-every-probe.spec.luau stays excluded from go-parity --list
			if fs.isFile(`{TOP}/z-nile/go-parity.luau`) then
				local gp = process.exec(
					"lune",
					{ "run", `{TOP}/z-nile/go-parity`, "--", "--list" },
					{ cwd = TOP }
				)
				t.assert(gp.ok, `go-parity --list failed ({gp.code}):\n{gp.stderr}{gp.stdout}`)
				t.expect(
					string.find(gp.stdout, "z-nile/tests/meta/bound-every-probe.spec.luau", 1, true) == nil
				)
					.toBe(true)
			end
		end
	)
end)
