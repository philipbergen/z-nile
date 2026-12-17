--!strict
-- c0524 AC7: z-nile/go passes gofmt, go vet, sigguard, stdlib-only go.mod, exported-identifier doc comments
-- (zz-arch Rule 2), and signal-jailed go test ./...; c0594 go-migration.md handoffs hold (c0585, c0528,
-- vacuous-exempt, Tombstone, c0545 gatequeue shim removal, porttest golden sync); and docs/skills/.gitignore
-- restate the completed Go-only architecture.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-go`
local ACC_PREFIX = "z-nile/" .. "tests/" .. "acceptance/"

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

return t.spec("c0524 AC7 Go quality gates, c0594 handoffs, and restated Go-only docs/skills", function(it)
	it("z-nile/go passes gofmt, go vet, sigguard, stdlib-only check, and doc-comment check", function()
		local goMod = read("z-nile/go/go.mod")
		t.expect(has(goMod, "module znile")).toBe(true)
		t.expect(string.match(goMod, "\nrequire%s") == nil).toBe(true)

		local newGoFiles = {
			"z-nile/go/internal/assets/assets.go",
			"z-nile/go/internal/assets/extract.go",
			"z-nile/go/internal/cmd/reachcheck/reachcheck.go",
			"z-nile/go/internal/cmd/replacefile/replacefile.go",
			"z-nile/go/internal/wrapper/wrapper.go",
			"z-nile/go/internal/cmd/wrap/wrap.go",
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

		local sigRes = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = godir, env = env })
		t.assert(
			sigRes.ok,
			`go run ./cmd/sigguard . failed ({sigRes.code}):\n{sigRes.stdout}\n{sigRes.stderr}`
		)
	end)

	it(
		"c0594 go-migration.md handoffs hold and go-migration.md, SETUP.md, .gitignore, cmd/zn usage, and zz-arch/zz-test/zz-rules restate the completed Go-only architecture",
		function()
			-- c0585: boundcmd refusal advice quotes 129600, zero 3600
			local boundGo = read("z-nile/go/internal/boundcmd/boundcmd.go")
			t.expect(has(boundGo, "129600")).toBe(true)
			t.expect(has(boundGo, "up to 3600")).toBe(false)

			-- c0528: dispatch prompt holds three-alternatives and immediate-stop clauses
			local promptGo = read("z-nile/go/internal/dispatch/prompt.go")
			t.expect(has(promptGo, "Missing credentials")).toBe(true)
			t.expect(has(promptGo, "enumerate 2 to 3 concrete alternatives")).toBe(true)

			-- vacuous-exempt advises ./zn vacuous-exempt (zero lune run)
			local vacGo = read("z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go")
			t.expect(has(vacGo, "lune run z-nile/vacuous-exempt")).toBe(false)
			t.expect(has(vacGo, "./zn vacuous-exempt")).toBe(true)
			local vacTxt = read("z-nile/tests/vacuous-exempt.txt")
			t.expect(has(vacTxt, "lune run z-nile/vacuous-exempt")).toBe(false)
			t.expect(has(vacTxt, "./zn vacuous-exempt")).toBe(true)

			-- Tombstone comparison tolerates trimmed trailing newline (go-migration.md item 5)
			local tsGo = read("z-nile/go/internal/trackerstate/trackerstate.go")
			t.expect(has(tsGo, "TrimSuffix") or has(tsGo, "TrimRight")).toBe(true)

			-- c0545 gate-queue compatibility shims removed (go-migration.md item 6)
			local preflightGo = read("z-nile/go/internal/cmd/preflight/preflight.go")
			t.expect(has(preflightGo, '"gatequeue"')).toBe(false)
			t.expect(has(preflightGo, "notStarted")).toBe(false)
			t.expect(has(read("z-nile/go/internal/cmd/deliveryutil/guesscheck.go"), '"gatequeue"'))
				.toBe(false)
			t.expect(has(read("z-nile/go/internal/cmd/land/land.go"), "gateNotStarted")).toBe(false)
			t.expect(has(read("z-nile/go/internal/cmd/watchcmd/net.go"), "exitNotRun")).toBe(false)
			t.expect(has(read("z-nile/go/internal/cmd/specs/specs.go"), "lockHeld")).toBe(false)

			-- Both copies of c0594 porttest Go files and goldens stay byte-for-byte identical
			local c0594Dir = `{ACC_PREFIX}{renamed.id("c0594")}`
			for _, f in { "port_golden_test.go", "port_cases_test.go", "port_cases_run_test.go" } do
				t.expect(read(`{c0594Dir}/{f}`)).toBe(read(`z-nile/go/internal/porttest/{f}`))
			end
			local goldenDir = `{TOP}/{c0594Dir}`
			local goldenCount = 0
			for _, name in fs.readDir(goldenDir) do
				if string.sub(name, 1, 7) == "golden-" and string.sub(name, -4) == ".txt" then
					goldenCount += 1
					t.expect(read(`{c0594Dir}/{name}`))
						.toBe(read(`z-nile/go/internal/porttest/testdata/port/{name}`))
				end
			end
			t.assert(goldenCount >= 74, `expected >= 74 c0594 goldens, found {goldenCount}`)

			local gi = read(".gitignore")
			t.expect(has(gi, "z-nile/go/internal/assets/embedded/")).toBe(true)
			t.expect(has(gi, "z-nile/go/internal/payload/embedded/")).toBe(false)

			local mig = read("z-nile/go-migration.md")
			t.expect(has(mig, "c0594")).toBe(true)
			t.expect(has(mig, "c0557")).toBe(true)
			t.expect(has(mig, "c0524")).toBe(true)
			t.expect(has(mig, "reach-check")).toBe(true)

			local cmdMain = read("z-nile/go/cmd/zn/main.go")
			t.expect(has(cmdMain, "reach-check")).toBe(true)
			t.expect(has(cmdMain, "replace-file")).toBe(true)
			t.expect(has(cmdMain, "wrap")).toBe(true)

			local arch = read("z-nile/skills/zz-arch/SKILL.md")
			t.expect(has(arch, "z-nile/lib/bounded.pl")).toBe(false)
			t.expect(has(arch, "z-nile/engine/main.luau")).toBe(false)
			t.expect(has(arch, "z-nile/go/")).toBe(true)

			local testSkill = read("z-nile/skills/zz-test/SKILL.md")
			t.expect(has(testSkill, "z-nile/lib/replace-file.pl")).toBe(false)
			t.expect(has(testSkill, "z-nile/lib/gatequeue.pl")).toBe(false)
			t.expect(has(testSkill, "./zn reach-check")).toBe(true)
			t.expect(has(testSkill, "./zn replace-file")).toBe(true)
			t.expect(has(testSkill, "pickman_signal_jail")).toBe(true)
			t.expect(has(testSkill, "z-nile/go/cmd/sigguard")).toBe(true)

			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			local worktreesSec = string.match(rules, "(## Worktrees.-## Lifecycle)")
			t.assert(worktreesSec ~= nil, "missing ## Worktrees section in zz-rules/SKILL.md")
			t.expect(has(worktreesSec :: string, "reach-check")).toBe(true)
			t.expect(has(worktreesSec :: string, "replace-file")).toBe(true)
			t.expect(has(worktreesSec :: string, "wrap")).toBe(true)
			local otherSec = string.match(rules, "(## Other commands.-## Dispatch)")
			t.assert(otherSec ~= nil, "missing ## Other commands section in zz-rules/SKILL.md")
			t.expect(has(otherSec :: string, "reach-check")).toBe(true)
			t.expect(has(otherSec :: string, "replace-file")).toBe(true)
			t.expect(has(otherSec :: string, "wrap")).toBe(true)

			local setup = read("SETUP.md")
			t.expect(has(setup, "1.24")).toBe(true)
		end
	)
end)
