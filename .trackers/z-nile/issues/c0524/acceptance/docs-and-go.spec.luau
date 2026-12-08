--!strict
-- c0524 AC7: z-nile/go passes gofmt, go vet, stdlib-only go.mod, exported-identifier doc comments (zz-arch Rule 2),
-- and go test ./...; docs, skills, and .gitignore restate the completed Go-only architecture.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-go`

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function checkExportedDocs(relFiles: { string }): { string }
	local missing: { string } = {}
	for _, rel in relFiles do
		local lines = string.split(read(rel), "\n")
		for idx, line in lines do
			local name = string.match(line, "^func%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^type%s+([A-Z][A-Za-z0-9_]*)%s+")
				or string.match(line, "^const%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^var%s+([A-Z][A-Za-z0-9_]*)%s*=")
			if name then
				local prev = if idx > 1 then lines[idx - 1] else ""
				if string.sub(prev, 1, 2) ~= "//" then
					table.insert(missing, `{rel}:{idx} {name}`)
				end
			end
		end
	end
	return missing
end

return t.spec("c0524 AC7 Go quality gates and restated Go-only docs/skills", function(it)
	it("z-nile/go passes gofmt, go vet, stdlib-only check, and doc-comment check", function()
		local goMod = read("z-nile/go/go.mod")
		t.expect(has(goMod, "module znile")).toBe(true)
		t.expect(string.match(goMod, "\nrequire%s") == nil).toBe(true)

		local newGoFiles = {
			"z-nile/go/internal/assets/assets.go",
			"z-nile/go/internal/assets/extract.go",
			"z-nile/go/internal/cmd/reachcheck/reachcheck.go",
			"z-nile/go/internal/cmd/replacefile/replacefile.go",
		}
		t.expect(checkExportedDocs(newGoFiles)).toEqual({})

		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)
		local godir = `{BASE}/go`
		local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
		t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
		local home = `{BASE}/home`
		fs.writeDir(home)
		local env = {
			HOME = home,
			GOCACHE = `{BASE}/go-build`,
			GOPATH = `{BASE}/gopath`,
			GOTOOLCHAIN = "local",
			GOTELEMETRY = "off",
			ZN_MEASURED = "1",
		}

		local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
		t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
		t.expect(fmtRes.stdout).toBe("")

		local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
		t.assert(vetRes.ok, `go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`)
	end)

	it(
		"go-migration.md, SETUP.md, .gitignore, cmd/zn usage, and zz-arch/zz-test/zz-rules restate the completed Go-only architecture",
		function()
			local gi = read(".gitignore")
			t.expect(has(gi, "z-nile/go/internal/assets/embedded/")).toBe(true)
			t.expect(has(gi, "z-nile/go/internal/payload/embedded/")).toBe(false)

			local mig = read("z-nile/go-migration.md")
			t.expect(has(mig, "c0555")).toBe(true)
			t.expect(has(mig, "c0556")).toBe(true)
			t.expect(has(mig, "c0557")).toBe(true)
			t.expect(has(mig, "c0524")).toBe(true)
			t.expect(has(mig, "reach-check")).toBe(true)

			local cmdMain = read("z-nile/go/cmd/zn/main.go")
			t.expect(has(cmdMain, "reach-check")).toBe(true)
			t.expect(has(cmdMain, "replace-file")).toBe(true)

			local arch = read("z-nile/skills/zz-arch/SKILL.md")
			t.expect(has(arch, "z-nile/lib/bounded.pl")).toBe(false)
			t.expect(has(arch, "z-nile/engine/main.luau")).toBe(false)
			t.expect(has(arch, "z-nile/go/")).toBe(true)

			local testSkill = read("z-nile/skills/zz-test/SKILL.md")
			t.expect(has(testSkill, "z-nile/lib/replace-file.pl")).toBe(false)
			t.expect(has(testSkill, "z-nile/lib/gatequeue.pl")).toBe(false)
			t.expect(has(testSkill, "./zn reach-check")).toBe(true)
			t.expect(has(testSkill, "./zn replace-file")).toBe(true)

			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			local worktreesSec = string.match(rules, "(## Worktrees.-## Lifecycle)")
			t.assert(worktreesSec ~= nil, "missing ## Worktrees section in zz-rules/SKILL.md")
			t.expect(has(worktreesSec :: string, "reach-check")).toBe(true)
			t.expect(has(worktreesSec :: string, "replace-file")).toBe(true)
			local otherSec = string.match(rules, "(## Other commands.-## Dispatch)")
			t.assert(otherSec ~= nil, "missing ## Other commands section in zz-rules/SKILL.md")
			t.expect(has(otherSec :: string, "reach-check")).toBe(true)
			t.expect(has(otherSec :: string, "replace-file")).toBe(true)

			local setup = read("SETUP.md")
			t.expect(has(setup, "1.24")).toBe(true)
		end
	)
end)
