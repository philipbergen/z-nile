--!strict
-- f0615 AC1: z-nile/go/internal/goaffected and z-nile/go/cmd/goaffected compute the exact transitive
-- reverse-dependency closure of changed Go files via `go list -deps`, scope *_test.go and testdata/**
-- to their owning package, include watched root scripts, and fail closed to ./... on go.mod, deleted/unknown
-- Go files, or go list errors.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/f0615-goaffected.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0615-goaffected`

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function linesOf(s: string): { string }
	local out: { string } = {}
	for line in string.gmatch(s, "[^\r\n]+") do
		local cleaned = trim(line)
		if cleaned ~= "" then
			table.insert(out, cleaned)
		end
	end
	return out
end

local function contains(list: { string }, want: string): boolean
	for _, v in list do
		if v == want then
			return true
		end
	end
	return false
end

return t.spec("f0615 AC1: Go reverse-dependency affected selector", function(it)
	it(
		"internal/goaffected unit tests pass and cmd/goaffected computes exact transitive reverse-dependency closure via go list -deps for leaf, shared, test-only, testdata, watched root-script, deleted/unknown, and invalid-flag inputs",
		function()
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/goaffected/goaffected.go`),
				"missing z-nile/go/internal/goaffected/goaffected.go"
			)
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/goaffected/goaffected_test.go`),
				"missing z-nile/go/internal/goaffected/goaffected_test.go"
			)
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/cmd/goaffected/main.go`),
				"missing z-nile/go/cmd/goaffected/main.go"
			)

			-- Implementation must invoke `go list` with `-deps` (never a hand-rolled import regex).
			local src = fs.readFile(`{TOP}/z-nile/go/internal/goaffected/goaffected.go`)
			t.assert(
				string.find(src, "-deps", 1, true) ~= nil,
				"z-nile/go/internal/goaffected/goaffected.go must compute dependencies via go list -deps"
			)

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local env = goEnv(BASE)
			local goDir = `{TOP}/z-nile/go`

			-- 1. Pure unit tests in internal/goaffected must run and pass.
			local unit = process.exec(
				"go",
				{ "test", "-count=1", "-v", "./internal/goaffected" },
				{ cwd = goDir, env = env }
			)
			t.assert(unit.ok, `go test ./internal/goaffected failed:\n{unit.stdout}\n{unit.stderr}`)
			t.assert(
				string.find(unit.stdout, "--- PASS:", 1, true) ~= nil,
				`internal/goaffected ran zero passing tests:\n{unit.stdout}`
			)

			-- Build cmd/goaffected once into BASE for fast repeated CLI probes.
			local bin = `{BASE}/goaffected-bin`
			local build = process.exec(
				"go",
				{ "build", "-buildvcs=false", "-o", bin, "./cmd/goaffected" },
				{ cwd = goDir, env = env }
			)
			t.assert(build.ok, `go build ./cmd/goaffected failed:\n{build.stdout}\n{build.stderr}`)

			local function runCli(args: { string }): (boolean, number, string, string)
				local r = process.exec(bin, args, { cwd = goDir, env = env })
				return r.ok, r.code, r.stdout, r.stderr
			end

			-- 2. Single leaf package change selects ONLY that package.
			local ok1, _, out1, err1 = runCli({ "--repo-root", TOP, "z-nile/go/cmd/sigguard/main.go" })
			t.assert(ok1, `leaf sigguard failed: {err1}`)
			t.expect(linesOf(out1)).toEqual({ "./cmd/sigguard" })

			-- 3. Package with one reverse dependent (`internal/sigguard` -> `cmd/sigguard`).
			local ok2, _, out2, err2 =
				runCli({ "--repo-root", TOP, "z-nile/go/internal/sigguard/sigguard.go" })
			t.assert(ok2, `internal/sigguard failed: {err2}`)
			t.expect(linesOf(out2)).toEqual({ "./cmd/sigguard", "./internal/sigguard" })

			-- 4. Test-only and testdata changes scope strictly to their owning package (no reverse fan-out).
			local ok3, _, out3, err3 =
				runCli({ "--repo-root", TOP, "z-nile/go/internal/sigguard/sigguard_test.go" })
			t.assert(ok3, `sigguard_test.go failed: {err3}`)
			t.expect(linesOf(out3)).toEqual({ "./internal/sigguard" })

			local ok4, _, out4, err4 =
				runCli({ "--repo-root", TOP, "z-nile/go/internal/sigguard/testdata/sample.go" })
			t.assert(ok4, `sigguard testdata failed: {err4}`)
			t.expect(linesOf(out4)).toEqual({ "./internal/sigguard" })

			local ok5, _, out5, err5 = runCli({
				"--repo-root",
				TOP,
				"z-nile/go/internal/porttest/testdata/port/golden-sync__behind.txt",
			})
			t.assert(ok5, `porttest testdata failed: {err5}`)
			t.expect(linesOf(out5)).toEqual({ "./internal/porttest" })

			-- 5. Runtime edge: production change under cmd/zn (or an imported command package) fans out to internal/porttest.
			local ok6, _, out6, err6 = runCli({ "--repo-root", TOP, "z-nile/go/internal/cmd/sync/sync.go" })
			t.assert(ok6, `internal/cmd/sync failed: {err6}`)
			local syncPkgs = linesOf(out6)
			t.assert(contains(syncPkgs, "./internal/cmd/sync"), `missing ./internal/cmd/sync in {out6}`)
			t.assert(contains(syncPkgs, "./cmd/zn"), `missing ./cmd/zn in {out6}`)
			t.assert(
				contains(syncPkgs, "./internal/porttest"),
				`missing ./internal/porttest runtime edge in {out6}`
			)
			t.expect(contains(syncPkgs, "./cmd/sigguard")).toBe(false)

			-- 6. Shared upstream package (`internal/proc`) fans out transitively to cmd/zn, cmd/znlive, internal/host, internal/porttest, etc., while excluding unrelated leaves like cmd/sigguard.
			local ok7, _, out7, err7 = runCli({ "--repo-root", TOP, "z-nile/go/internal/proc/proc.go" })
			t.assert(ok7, `internal/proc failed: {err7}`)
			local procPkgs = linesOf(out7)
			t.assert(contains(procPkgs, "./internal/proc"), `missing ./internal/proc`)
			t.assert(contains(procPkgs, "./internal/host"), `missing ./internal/host`)
			t.assert(contains(procPkgs, "./cmd/zn"), `missing ./cmd/zn`)
			t.assert(contains(procPkgs, "./cmd/znlive"), `missing ./cmd/znlive`)
			t.assert(contains(procPkgs, "./internal/porttest"), `missing ./internal/porttest`)
			t.expect(contains(procPkgs, "./cmd/sigguard")).toBe(false)

			-- 7. Watched root scripts and cross-package assets trigger watching packages + transitive reverse closure.
			local ok8, _, out8, err8 = runCli({ "--repo-root", TOP, "z-nile/lib/fence.sh" })
			t.assert(ok8, `fence.sh failed: {err8}`)
			local fencePkgs = linesOf(out8)
			t.assert(contains(fencePkgs, "./internal/proc"), `fence.sh missing ./internal/proc: {out8}`)
			t.assert(contains(fencePkgs, "./cmd/zn"), `fence.sh missing ./cmd/zn: {out8}`)
			t.assert(
				contains(fencePkgs, "./internal/porttest"),
				`fence.sh missing ./internal/porttest: {out8}`
			)

			local ok9, _, out9, err9 = runCli({ "--repo-root", TOP, "z-nile/lib/gobuild.sh" })
			t.assert(ok9, `gobuild.sh failed: {err9}`)
			local goBuildPkgs = linesOf(out9)
			t.assert(contains(goBuildPkgs, "./cmd/znlive"), `gobuild.sh missing ./cmd/znlive: {out9}`)
			t.assert(
				contains(goBuildPkgs, "./internal/porttest"),
				`gobuild.sh missing ./internal/porttest: {out9}`
			)

			local ok10, _, out10, err10 = runCli({ "--repo-root", TOP, "z-nile/go/cmd/zn/lune.sum" })
			t.assert(ok10, `lune.sum failed: {err10}`)
			local sumPkgs = linesOf(out10)
			t.assert(contains(sumPkgs, "./cmd/zn"), `lune.sum missing ./cmd/zn: {out10}`)
			t.assert(contains(sumPkgs, "./internal/host"), `lune.sum missing ./internal/host: {out10}`)

			-- 8. Fail-closed cases: go.mod, deleted/unknown path under z-nile/go/ -> ./...
			local ok11, _, out11, err11 = runCli({ "--repo-root", TOP, "z-nile/go/go.mod" })
			t.assert(ok11, `go.mod failed: {err11}`)
			t.expect(linesOf(out11)).toEqual({ "./..." })

			local ok12, _, out12, err12 =
				runCli({ "--repo-root", TOP, "z-nile/go/internal/deletedpkg/gone.go" })
			t.assert(ok12, `deleted pkg failed: {err12}`)
			t.expect(linesOf(out12)).toEqual({ "./..." })

			-- 9. Unrelated non-Go file -> empty output, exit 0.
			local ok13, code13, out13, err13 = runCli({ "--repo-root", TOP, "pickman/src/shared/Foo.luau" })
			t.assert(ok13 and code13 == 0, `unrelated file failed ({code13}): {err13}`)
			t.expect(linesOf(out13)).toEqual({})

			-- 10. Invalid flag -> exit 2 with usage on stderr.
			local ok14, code14, _, err14 = runCli({ "--no-such-flag" })
			t.expect(ok14).toBe(false)
			t.expect(code14).toBe(2)
			t.assert(err14 ~= "", "invalid flag must print diagnostic on stderr")
		end
	)
end)
