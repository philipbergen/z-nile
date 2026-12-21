--!strict
-- d0603 AC5: z-nile/check.sh --plan lists go signal-guard and signal-jailed go test,
-- z-nile/check.sh fails in sigguard before executing a violating Go test and runs clean Go
-- tests inside pickman_signal_jail, and suspend.GUARDS includes d0603 signal-jail.spec.luau.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local suspend = require("@tests/lib/suspend")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("d0603 AC5 gate wiring and fail-before-exec ordering", function(it)
	it("check.sh --plan lists go signal-guard and signal-jailed go test", function()
		local r = process.exec(
			"bash",
			{ `{TOP}/z-nile/check.sh`, "--full", "--project", "z-nile", "--plan" },
			{
				cwd = TOP,
			}
		)
		t.assert(r.ok, `check.sh --plan failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
		t.assert(has(r.stdout, "go signal-guard:"), `missing go signal-guard in plan:\n{r.stdout}`)
		t.assert(
			has(r.stdout, "go test: pickman_signal_jail"),
			`go test plan line lacks pickman_signal_jail:\n{r.stdout}`
		)
	end)

	it(
		"check.sh fails in sigguard before executing a violating Go test and runs clean Go tests inside pickman_signal_jail",
		function()
			t.assert(fs.isDir(`{TOP}/z-nile/go/internal/sigguard`), "missing z-nile/go/internal/sigguard")
			t.assert(fs.isDir(`{TOP}/z-nile/go/cmd/sigguard`), "missing z-nile/go/cmd/sigguard")

			local f = trackerfix.new("d0603-gate")
			-- Make fixture clean for unrelated static checks (lint/types/skills/agents)
			for _, cfg in { ".luaurc", "z-nile/.luaurc", "selene.toml", "stylua.toml" } do
				if fs.isFile(`{TOP}/{cfg}`) then
					t.assert(process.exec("cp", { `{TOP}/{cfg}`, `{f.main}/{cfg}` }).ok, `cp {cfg} failed`)
				end
			end
			for _, rmDir in { "z-nile/skills", ".agents", "scripts" } do
				if fs.isDir(`{f.main}/{rmDir}`) then
					fs.removeDir(`{f.main}/{rmDir}`)
				end
			end
			fs.writeDir(`{f.main}/z-nile/tests`)
			t.assert(
				process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{f.main}/z-nile/tests/lib` }).ok,
				"cp z-nile/tests/lib failed"
			)

			local goDir = `{f.main}/z-nile/go`
			if fs.isDir(goDir) then
				fs.removeDir(goDir)
			end
			fs.writeDir(`{goDir}/cmd/znlive`)
			fs.writeDir(`{goDir}/internal/bad`)
			fs.writeFile(`{goDir}/go.mod`, "module znile\n\ngo 1.24.0\n")
			fs.writeFile(`{goDir}/cmd/znlive/main.go`, "package main\n\nfunc main() {}\n")
			t.assert(
				process.exec("cp", { "-R", `{TOP}/z-nile/go/internal/sigguard`, `{goDir}/internal/sigguard` }).ok,
				"cp internal/sigguard failed"
			)
			t.assert(
				process.exec("cp", { "-R", `{TOP}/z-nile/go/cmd/sigguard`, `{goDir}/cmd/sigguard` }).ok,
				"cp cmd/sigguard failed"
			)

			-- Pre-populate the global types stub so check.sh does not attempt curl inside the jail
			local cacheDir = `{f.main}/` .. ".cache"
			fs.writeDir(cacheDir)
			fs.writeFile(`{cacheDir}/globalTypes.d.luau`, "-- fixture stub\n")

			local marker = `{cacheDir}/d0603-gate-bad-test-executed`
			local badTest = string.format(
				'package bad_test\n\nimport (\n\t"os"\n\t"syscall"\n\t"testing"\n)\n\n'
					.. "func TestViolatingGuard(t *testing.T) {\n"
					.. '\t_ = os.WriteFile(%q, []byte("ran"), 0o644)\n'
					.. "\tif false {\n\t\t_ = syscall.Kill(-1, syscall.SIGTERM)\n\t}\n"
					.. "}\n",
				marker
			)
			fs.writeFile(`{goDir}/internal/bad/bad_test.go`, badTest)

			local env: { [string]: string } = {
				GOPATH = `{cacheDir}/d0603-gate-gopath`,
				GOFLAGS = "-modcacherw",
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				ZN_MEASURED = "1",
			}

			-- 1. Negative: violating test fails in sigguard and never executes
			local badRes = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--static" },
				{
					env = env,
				}
			)
			t.expect(badRes.ok).toBe(false)
			t.assert(
				has(badRes.stdout .. badRes.stderr, "unguarded-syscall-kill"),
				`expected unguarded-syscall-kill in gate output:\n{badRes.stdout}\n{badRes.stderr}`
			)
			t.expect(fs.isFile(marker)).toBe(false)

			-- 2. Positive: clean test runs inside pickman_signal_jail and records PICKMAN_SIGNAL_JAIL
			fs.removeDir(`{goDir}/internal/bad`)
			fs.writeDir(`{goDir}/internal/good`)
			local jailRecord = `{cacheDir}/d0603-gate-good-jail`
			local goodTest = string.format(
				'package good_test\n\nimport (\n\t"os"\n\t"testing"\n)\n\n'
					.. "func TestGoodRunsJailed(t *testing.T) {\n"
					.. '\tif err := os.WriteFile(%q, []byte(os.Getenv("PICKMAN_SIGNAL_JAIL")), 0o644); err != nil {\n'
					.. "\t\tt.Fatal(err)\n\t}\n"
					.. "}\n",
				jailRecord
			)
			fs.writeFile(`{goDir}/internal/good/good_test.go`, goodTest)

			local goodRes = fixture.exec(
				f.main,
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--static" },
				{
					env = env,
				}
			)
			t.assert(
				goodRes.ok,
				`clean gate --static failed ({goodRes.code}):\n{goodRes.stdout}\n{goodRes.stderr}`
			)
			t.assert(fs.isFile(jailRecord), "good_test.go did not execute under check.sh")
			local gotJail = trim(fs.readFile(jailRecord))
			if process.os == "macos" then
				t.assert(
					gotJail == "outer-sandbox" or string.sub(gotJail, 1, 8) == "sandbox-",
					`expected macOS signal jail marker, got {gotJail}`
				)
			else
				t.expect(gotJail).toBe("none")
			end
		end
	)

	it("suspend.GUARDS lists d0603 signal-jail.spec.luau", function()
		-- c0720 override: signal-jail runs natively in Go (internal/znguards/repoguards) instead of suspend.GUARDS
		local old = "tests/" .. "acceptance/" .. renamed.id("d0603") .. "/signal-jail.spec.luau"
		t.assert(table.find(suspend.GUARDS, old) == nil, `suspend.GUARDS still lists ported {old}`)
		t.assert(
			fs.isFile(`{TOP}/z-nile/go/internal/znguards/repoguards/signaljail_test.go`),
			"missing z-nile/go/internal/znguards/repoguards/signaljail_test.go"
		)
	end)
end)
