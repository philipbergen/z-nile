--!strict
-- c0614 AC4: Go internal/cmd/done mirrors post-push batched GraphQL + concurrent PR reconciliation
-- with zero pre-push gh calls, non-blocking warnings, stdlib-only hygiene, and sigguard compliance.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0614-done-pr-go`
local GO_DIR = `{TOP}/z-nile/go`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0614 AC4: Go internal/cmd/done post-push batched PR reconciliation", function(it)
	it(
		"Go internal/cmd/done package tests verify batched GraphQL query, concurrent reconciliation, non-blocking failure warnings, and zero pre-push gh calls",
		function()
			local prsyncPath = `{GO_DIR}/internal/cmd/done/prsync.go`
			t.assert(fs.isFile(prsyncPath), `missing {prsyncPath}`)

			fs.writeDir(`{BASE}/gocache`)
			fs.writeDir(`{BASE}/gopath`)
			local env: { [string]: string } = {
				GOCACHE = `{BASE}/gocache`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				GOFLAGS = "-modcacherw",
			}

			local fmt = process.exec("gofmt", { "-l", "internal/cmd/done" }, { cwd = GO_DIR, env = env })
			t.assert(fmt.ok, `gofmt failed: {fmt.stderr}`)
			t.expect(trim(fmt.stdout)).toBe("")

			local vet = process.exec("go", { "vet", "./internal/cmd/done" }, { cwd = GO_DIR, env = env })
			t.assert(vet.ok, `go vet failed: {vet.stdout}{vet.stderr}`)

			local sig = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = GO_DIR, env = env })
			t.assert(sig.ok, `sigguard failed: {sig.stdout}{sig.stderr}`)

			local run = process.exec("go", {
				"test",
				"-count=1",
				"-v",
				"-run",
				"TestPRSync|TestDonePostPushPRSync",
				"./internal/cmd/done",
			}, { cwd = GO_DIR, env = env })
			t.assert(run.ok, `go test internal/cmd/done failed:\n{run.stdout}{run.stderr}`)
			t.assert(has(run.stdout, "--- PASS: TestPRSync"), `missing TestPRSync pass:\n{run.stdout}`)
			t.assert(
				has(run.stdout, "--- PASS: TestDonePostPushPRSync"),
				`missing TestDonePostPushPRSync pass:\n{run.stdout}`
			)
			t.expect(has(run.stdout, "[no tests to run]")).toBe(false)

			-- Also verify done.go no longer calls gh pr view pre-push
			local doneGo = fs.readFile(`{GO_DIR}/internal/cmd/done/done.go`)
			t.expect(has(doneGo, '"pr", "view"')).toBe(false)
			t.expect(has(doneGo, "ReconcilePRs")).toBe(true)
			fs.removeDir(BASE)
		end
	)
end)
