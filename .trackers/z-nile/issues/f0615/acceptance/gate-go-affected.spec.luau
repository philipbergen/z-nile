--!strict
-- f0615 AC2: z-nile/check.sh narrows go test packages in --affected and --static via cmd/goaffected,
-- skips unaffected failing packages while running affected dependents, keeps --full and watch-net on
-- uncached ./..., preserves sigguard, pickman_signal_jail, go_shared_cache, and go_test_flags(), and
-- fails closed to ./... when cmd/goaffected or go.mod is absent.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/f0615-gate-go.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function copyTree(from: string, to: string)
	local parent = string.match(to, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	local r = process.exec("cp", { "-R", from, to })
	t.assert(r.ok, `cp -R {from} {to} failed: {r.stderr}`)
end

return t.spec("f0615 AC2: z-nile/check.sh Go reverse-dependency narrowing", function(it)
	it(
		"check.sh --affected and --static narrow go test packages via cmd/goaffected while skipping unaffected failing packages, keeping --full and watch-net on uncached ./..., preserving sigguard/signal-jail/go_test_flags, and failing closed when cmd/goaffected is absent",
		function()
			t.assert(fs.isDir(`{TOP}/z-nile/go/internal/goaffected`), "missing z-nile/go/internal/goaffected")
			t.assert(fs.isDir(`{TOP}/z-nile/go/cmd/goaffected`), "missing z-nile/go/cmd/goaffected")

			local checkText = fs.readFile(`{TOP}/z-nile/check.sh`)
			t.assert(has(checkText, "./cmd/goaffected"), "z-nile/check.sh does not invoke ./cmd/goaffected")
			t.assert(has(checkText, "./cmd/sigguard"), "z-nile/check.sh lost ./cmd/sigguard")
			t.assert(has(checkText, "pickman_signal_jail"), "z-nile/check.sh lost pickman_signal_jail")
			t.assert(has(checkText, "go_shared_cache"), "z-nile/check.sh lost go_shared_cache")
			t.assert(
				string.match(checkText, "\ngo_test_flags%(%) {\n(.-)\n}\n") ~= nil,
				"z-nile/check.sh lost c0609 go_test_flags() helper"
			)

			-- watch-net must keep --full and ZN_GO_TEST_CACHE=off.
			t.assert(
				has(fs.readFile(`{TOP}/z-nile/engine/watchcmd.luau`), "ZN_GO_TEST_CACHE"),
				"watchcmd.luau lost ZN_GO_TEST_CACHE"
			)
			t.assert(
				has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/watchcmd/net.go`), "ZN_GO_TEST_CACHE"),
				"watchcmd/net.go lost ZN_GO_TEST_CACHE"
			)

			-- Build a minimal multi-package Go fixture inside trackerfix (under .cache/f0615-gate-go).
			local f = trackerfix.new("f0615-gate-go")
			for _, cfg in { ".luaurc", "z-nile/.luaurc", "selene.toml", "stylua.toml" } do
				if fs.isFile(`{TOP}/{cfg}`) then
					writeFile(`{f.main}/{cfg}`, fs.readFile(`{TOP}/{cfg}`))
				end
			end
			for _, rmDir in { "z-nile/skills", ".agents", "scripts", "z-nile/app" } do
				if fs.isDir(`{f.main}/{rmDir}`) then
					fs.removeDir(`{f.main}/{rmDir}`)
				end
			end
			fs.writeDir(`{f.main}/z-nile/tests`)
			copyTree(`{TOP}/z-nile/tests/lib`, `{f.main}/z-nile/tests/lib`)

			local goDir = `{f.main}/z-nile/go`
			if fs.isDir(goDir) then
				fs.removeDir(goDir)
			end
			writeFile(`{goDir}/go.mod`, "module znile\n\ngo 1.24.0\n")
			writeFile(`{goDir}/cmd/znlive/main.go`, "package main\n\nfunc main() {}\n")

			-- Copy real sigguard, goaffected, and minimal dependencies of cmd/goaffected (watchmap + projects + gitx + fsx).
			for _, pkg in
				{
					"internal/sigguard",
					"cmd/sigguard",
					"internal/goaffected",
					"cmd/goaffected",
					"internal/watchmap",
					"internal/projects",
					"internal/gitx",
					"internal/fsx",
				}
			do
				copyTree(`{TOP}/z-nile/go/{pkg}`, `{goDir}/{pkg}`)
			end
			-- Remove copied *_test.go from helper packages so only our fixture packages determine pass/fail.
			for _, pkg in
				{
					"internal/sigguard",
					"internal/goaffected",
					"internal/watchmap",
					"internal/projects",
					"internal/gitx",
					"internal/fsx",
				}
			do
				for _, entry in fs.readDir(`{goDir}/{pkg}`) do
					if string.sub(entry, -8) == "_test.go" then
						fs.removeFile(`{goDir}/{pkg}/{entry}`)
					end
				end
			end

			-- Fixture Go DAG:
			--   internal/shared   (imported by internal/dep)
			--   internal/dep      (has a deliberately failing test)
			--   internal/leaf     (disjoint passing package)
			writeFile(
				`{goDir}/internal/shared/shared.go`,
				"package shared\n\n// Val returns a constant.\nfunc Val() int { return 1 }\n"
			)
			writeFile(
				`{goDir}/internal/dep/dep.go`,
				'package dep\n\nimport "znile/internal/shared"\n\n// Sum returns shared.Val().\nfunc Sum() int { return shared.Val() }\n'
			)
			writeFile(
				`{goDir}/internal/dep/dep_test.go`,
				'package dep\n\nimport "testing"\n\nfunc TestDepFails(t *testing.T) { t.Fatal("intentional failure in dep") }\n'
			)
			writeFile(
				`{goDir}/internal/leaf/leaf.go`,
				"package leaf\n\n// Ok returns true.\nfunc Ok() bool { return true }\n"
			)
			writeFile(
				`{goDir}/internal/leaf/leaf_test.go`,
				'package leaf\n\nimport "testing"\n\nfunc TestLeafPasses(t *testing.T) { if !Ok() { t.Fatal("bad") } }\n'
			)

			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "seed go dag" })
			fixture.git(f.main, { "push", "-q", "origin", "main" })

			local cacheDir = `{f.main}/` .. ".cache"
			fs.writeDir(cacheDir)
			writeFile(`{cacheDir}/globalTypes.d.luau`, "-- stub\n")
			local env: { [string]: string } = {
				HOME = `{cacheDir}/home`,
				ROKIT_ROOT = process.env.ROKIT_ROOT or `{process.env.HOME or ""}/.rokit`,
				GOCACHE = `{cacheDir}/go-build`,
				GOPATH = `{cacheDir}/gopath`,
				GOFLAGS = "-modcacherw",
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				ZN_MEASURED = "1",
			}
			fs.writeDir(`{cacheDir}/home`)

			-- 1. Edit ONLY internal/leaf: --affected --plan lists ONLY ./internal/leaf, and --static PASSES (skipping failing internal/dep).
			writeFile(
				`{goDir}/internal/leaf/leaf.go`,
				"package leaf\n\n// Ok returns true (edited).\nfunc Ok() bool { return true }\n"
			)
			local leafPlan = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan" },
				{ env = env }
			)
			t.assert(leafPlan.ok, `leaf --plan failed: {leafPlan.stdout}{leafPlan.stderr}`)
			t.assert(
				has(leafPlan.stdout, "go test: pickman_signal_jail -- go test ./internal/leaf in z-nile/go"),
				`leaf --plan did not narrow go test to ./internal/leaf:\n{leafPlan.stdout}`
			)

			local leafRun = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--static" },
				{ env = env }
			)
			t.assert(
				leafRun.ok,
				`leaf --static should pass by skipping unaffected failing internal/dep:\n{leafRun.stdout}\n{leafRun.stderr}`
			)

			-- 2. Edit internal/shared (upstream of internal/dep): --affected --plan includes ./internal/dep and ./internal/shared, and --static FAILS on TestDepFails.
			fixture.git(f.main, { "checkout", "--", "z-nile/go/internal/leaf/leaf.go" })
			writeFile(
				`{goDir}/internal/shared/shared.go`,
				"package shared\n\n// Val returns 2.\nfunc Val() int { return 2 }\n"
			)
			local sharedPlan = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan" },
				{ env = env }
			)
			t.assert(sharedPlan.ok, `shared --plan failed: {sharedPlan.stdout}{sharedPlan.stderr}`)
			t.assert(
				has(sharedPlan.stdout, "./internal/dep") and has(sharedPlan.stdout, "./internal/shared"),
				`shared --plan missing reverse closure:\n{sharedPlan.stdout}`
			)
			t.expect(has(sharedPlan.stdout, "./internal/leaf")).toBe(false)

			local sharedRun = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--static" },
				{ env = env }
			)
			t.expect(sharedRun.ok).toBe(false)
			t.assert(
				has(sharedRun.stdout .. sharedRun.stderr, "intentional failure in dep"),
				`shared --static did not run failing reverse dependent:\n{sharedRun.stdout}\n{sharedRun.stderr}`
			)

			-- 3. --full --plan ALWAYS keeps `./...` even when only internal/leaf changed.
			fixture.git(f.main, { "checkout", "--", "z-nile/go/internal/shared/shared.go" })
			writeFile(
				`{goDir}/internal/leaf/leaf.go`,
				"package leaf\n\n// Ok returns true (full).\nfunc Ok() bool { return true }\n"
			)
			local fullPlan = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--full", "--plan" },
				{ env = env }
			)
			t.assert(fullPlan.ok, `full --plan failed: {fullPlan.stdout}{fullPlan.stderr}`)
			t.assert(
				has(fullPlan.stdout, "go test: pickman_signal_jail -- go test ./... in z-nile/go"),
				`--full --plan must keep ./...:\n{fullPlan.stdout}`
			)

			-- 4. Removing cmd/goaffected fails closed to ./... in --affected --plan.
			fs.removeDir(`{goDir}/cmd/goaffected`)
			local fallbackPlan = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan" },
				{ env = env }
			)
			t.assert(fallbackPlan.ok, `fallback --plan failed: {fallbackPlan.stdout}{fallbackPlan.stderr}`)
			t.assert(
				has(fallbackPlan.stdout, "go test: pickman_signal_jail -- go test ./... in z-nile/go"),
				`missing cmd/goaffected must fail closed to ./...:\n{fallbackPlan.stdout}`
			)
		end
	)
end)
