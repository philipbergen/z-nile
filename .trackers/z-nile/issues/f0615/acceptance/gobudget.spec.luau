--!strict
-- f0615 AC6: z-nile/go/cmd/gobudget measures `go test -count=1 -json` runs against a budget: it judges the best
-- attempt, stops at the first within budget, names the slowest packages (by CPU with --cpu) and any failing
-- package, waits for the load up to --load-wait, and exits 0 / 1 / 2.
-- Deterministic: the fixture's slow package sleeps far past a tiny budget and far under a large one, and no case
-- asserts a measured time. Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/f0615-gobudget.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0615-gobudget`

local function goEnv(): { [string]: string }
	local home = `{BASE}/home`
	fs.writeDir(`{home}/.config`)
	return {
		HOME = home,
		XDG_CONFIG_HOME = `{home}/.config`,
		GOCACHE = `{BASE}/go-build`,
		GOPATH = `{BASE}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		ZN_MEASURED = "1",
	}
end

local FILES: { [string]: string } = {
	["go.mod"] = "module budgetfix\n\ngo 1.24.0\n",
	["fast/fast.go"] = "// Package fast is quick.\npackage fast\n\n// One is 1.\nfunc One() int { return 1 }\n",
	["fast/fast_test.go"] = 'package fast\n\nimport "testing"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal("one")\n\t}\n}\n',
	["slow/slow.go"] = "// Package slow is slow to test.\npackage slow\n",
	["slow/slow_test.go"] = 'package slow\n\nimport (\n\t"testing"\n\t"time"\n)\n\n// The thing gobudget measures: a package whose test takes 600ms.\nfunc TestSlow(t *testing.T) { time.Sleep(600 * time.Millisecond) }\n',
	["bad/bad.go"] = "// Package bad fails its test.\npackage bad\n",
	["bad/bad_test.go"] = 'package bad\n\nimport "testing"\n\nfunc TestBad(t *testing.T) { t.Fatal("this package fails") }\n',
}

local built: string? = nil

local function setup(): string
	if built then
		return built :: string
	end
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	fs.writeDir(BASE)
	local mod = `{BASE}/mod`
	for rel, text in FILES do
		local dir = string.match(`{mod}/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(dir)
		fs.writeFile(`{mod}/{rel}`, text)
	end
	t.assert(fs.isDir(`{TOP}/z-nile/go/cmd/gobudget`), "missing z-nile/go/cmd/gobudget")
	local bin = `{BASE}/gobudget`
	local b = process.exec(
		"go",
		{ "build", "-o", bin, "./cmd/gobudget" },
		{ cwd = `{TOP}/z-nile/go`, env = goEnv() }
	)
	t.assert(b.ok, `go build ./cmd/gobudget failed:\n{b.stdout}\n{b.stderr}`)
	built = bin
	return bin
end

local function gobudget(args: { string }): process.ExecResult
	local bin = setup()
	return process.exec(bin, args, { cwd = `{BASE}/mod`, env = goEnv() })
end

local function lineWith(text: string, needle: string): string?
	for line in string.gmatch(text, "[^\n]+") do
		if has(line, needle) then
			return line
		end
	end
	return nil
end

return t.spec("f0615 AC6: gobudget", function(it)
	it("within budget: exit 0 after one attempt, the slowest package listed first by elapsed", function()
		local r =
			gobudget({ "--budget", "30s", "--attempts", "3", "--load-wait", "0s", "--", "./fast", "./slow" })
		t.assert(r.code == 0, `want exit 0, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		t.assert(has(r.stdout, "gobudget: attempt 1: "), `no attempt 1 line:\n{r.stdout}`)
		t.assert(has(r.stdout, "within the 30s budget"), `no within line:\n{r.stdout}`)
		t.assert(
			not has(r.stdout, "gobudget: attempt 2: "),
			`a second attempt ran after one within budget:\n{r.stdout}`
		)
		local slowest = lineWith(r.stdout, "slowest by elapsed:")
		t.assert(slowest ~= nil, `no slowest-by-elapsed line:\n{r.stdout}`)
		local s = string.find(slowest :: string, "budgetfix/slow", 1, true)
		local f = string.find(slowest :: string, "budgetfix/fast", 1, true)
		t.assert(s ~= nil and f ~= nil and s < f, `the slow package must come first: {slowest}`)
	end)

	it("over budget: exit 1 after exactly --attempts attempts, each reported over budget", function()
		local r = gobudget({ "--budget", "100ms", "--attempts", "2", "--load-wait", "0s", "--", "./slow" })
		t.assert(r.code == 1, `want exit 1, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		t.assert(has(r.stdout, "gobudget: attempt 1: "), `no attempt 1:\n{r.stdout}`)
		t.assert(has(r.stdout, "gobudget: attempt 2: "), `no attempt 2:\n{r.stdout}`)
		t.assert(not has(r.stdout, "gobudget: attempt 3: "), `more attempts than --attempts:\n{r.stdout}`)
		t.assert(has(r.stdout, "over the 100ms budget"), `no over-budget line:\n{r.stdout}`)
	end)

	it("a failing package: exit 1, the attempt reported FAILED and the package named", function()
		local r =
			gobudget({ "--budget", "30s", "--attempts", "1", "--load-wait", "0s", "--", "./fast", "./bad" })
		t.assert(r.code == 1, `want exit 1, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		t.assert(has(r.stdout, "FAIL budgetfix/bad"), `the failing package is not named:\n{r.stdout}`)
		t.assert(has(r.stdout, ": FAILED"), `the attempt is not reported FAILED:\n{r.stdout}`)
		t.assert(
			not has(r.stdout, "FAIL budgetfix/fast"),
			`a passing package was named as failing:\n{r.stdout}`
		)
	end)

	it("--cpu adds the slowest-by-CPU line and keeps the verdict", function()
		local r = gobudget({
			"--cpu",
			"--budget",
			"30s",
			"--attempts",
			"1",
			"--load-wait",
			"0s",
			"--",
			"./fast",
			"./slow",
		})
		t.assert(r.code == 0, `want exit 0, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		local cpu = lineWith(r.stdout, "slowest by CPU:")
		t.assert(cpu ~= nil, `no slowest-by-CPU line:\n{r.stdout}`)
		t.assert(has(cpu :: string, "budgetfix/"), `the CPU line names no package: {cpu}`)
	end)

	it("the load wait gives up after --load-wait and runs anyway, printing the load", function()
		local r = gobudget({
			"--load-max",
			"0",
			"--load-wait",
			"1s",
			"--budget",
			"30s",
			"--attempts",
			"1",
			"--",
			"./fast",
		})
		t.assert(r.code == 0, `want exit 0, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		t.assert(
			has(r.stdout, "running anyway") or has(r.stdout, "load unknown"),
			`no give-up line (or load unknown):\n{r.stdout}`
		)
		t.assert(has(r.stdout, "gobudget: attempt 1: "), `it did not run after the wait:\n{r.stdout}`)
	end)

	it("a bad flag: exit 2 with usage on stderr and no run", function()
		local r = gobudget({ "--nope" })
		t.assert(r.code == 2, `want exit 2, got {r.code}:\n{r.stdout}\n{r.stderr}`)
		t.assert(has(string.lower(r.stderr), "usage"), `no usage on stderr:\n{r.stderr}`)
		t.assert(not has(r.stdout, "gobudget: attempt"), `it ran despite a bad flag:\n{r.stdout}`)
	end)
end)
