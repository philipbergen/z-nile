--!strict
-- c0613 AC4: Go z-nile/go/internal/proofcache matches Luau SHA-256 keys byte-for-byte across all
-- 4 receipt kinds (gate-affected, item-check, finish, promote-check), passes unit tests for atomic
-- receipt I/O, dirty rejection, and done validation, and all 8 touched Go packages pass gofmt,
-- go vet, sigguard, and pickman_signal_jail go test -v -count=1 with non-vacuous PASS assertions.
-- c0524: `lune run z-nile/proof-cache` is gone; LUAU_KEYS are the keys its parity-key printed for these four vectors at
-- the merge base (6cf6759c3), and the Go `./zn proof-cache parity-key` must print the same.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0613-go-parity`
local GO_DIR = `{TOP}/z-nile/go`

-- The Luau `lune run z-nile/proof-cache -- parity-key --json` output for each vector below, at the merge base.
local LUAU_KEYS: { [string]: string } = {
	["gate-affected"] = "1d3fd29dfee047166f9f698dbfe74f383d65b12c918c55fa5d3aea32ea4704d1",
	["item-check"] = "6f17bd7182e2fb2cbfddfe9e835eafc846854a7ca8e209ca9dcd1ea0609dbdbe",
	finish = "99421c8b3a14386c1bbe3ec777b14184697d23093b38a28a8db47ba51a37470f",
	["promote-check"] = "5a7a481d8cb260d488120f427cf82021abba1f2aca03856c05d59a94d9c4d287",
}

local TOUCHED_PKGS = {
	"./internal/proofcache",
	"./internal/cmd/deliveryutil",
	"./internal/cmd/check",
	"./internal/cmd/finish",
	"./internal/cmd/done",
	"./internal/cmd/watchcmd",
	"./internal/boundcmd",
	"./cmd/znlive",
}

local FMT_DIRS = {
	"internal/proofcache",
	"internal/cmd/deliveryutil",
	"internal/cmd/check",
	"internal/cmd/finish",
	"internal/cmd/done",
	"internal/cmd/watchcmd",
	"internal/boundcmd",
	"cmd/znlive",
}

local function goEnv(): { [string]: string }
	local cacheDir = `{BASE}/gocache`
	local gopathDir = `{BASE}/gopath`
	local gotmpDir = `{BASE}/gotmp`
	local tmpDir = `{BASE}/tmp`
	fs.writeDir(cacheDir)
	fs.writeDir(gopathDir)
	fs.writeDir(gotmpDir)
	fs.writeDir(tmpDir)
	return {
		GOTOOLCHAIN = "local",
		GOCACHE = cacheDir,
		GOPATH = gopathDir,
		GOTMPDIR = gotmpDir,
		TMPDIR = tmpDir,
		GOTELEMETRY = "off",
		GOFLAGS = "-modcacherw",
	}
end

local function runGo(args: { string }): process.ExecResult
	return process.exec("go", args, {
		cwd = GO_DIR,
		env = goEnv(),
	})
end

return t.spec("c0613 AC4: Go proofcache parity and hygiene", function(it)
	it(
		"Go internal/proofcache matches Luau SHA-256 keys byte-for-byte across all 4 receipt kinds (gate-affected, item-check, finish, promote-check), passes unit tests for atomic receipt I/O, dirty rejection, and done validation, and all 8 touched Go packages pass gofmt, go vet, sigguard, and pickman_signal_jail go test -v -count=1 with non-vacuous per-package PASS assertions",
		function()
			local ok, err = pcall(function()
				t.assert(
					fs.isFile(`{GO_DIR}/internal/proofcache/proofcache.go`),
					"missing z-nile/go/internal/proofcache/proofcache.go"
				)
				t.assert(
					fs.isFile(`{GO_DIR}/internal/proofcache/donevalidate.go`),
					"missing z-nile/go/internal/proofcache/donevalidate.go"
				)
				t.assert(
					fs.isFile(`{GO_DIR}/internal/cmd/proofcache/cmd.go`),
					"missing z-nile/go/internal/cmd/proofcache/cmd.go"
				)

				fs.writeDir(BASE)
				local toolPins = {
					os = "darwin",
					lune = "lune 0.10.5",
					stylua = "stylua 2.5.2",
					selene = "selene 0.31.0",
					luauLsp = "1.70.1",
					rojo = "Rojo 7.7.1",
					goVersion = "go version go1.27.4 darwin/arm64",
					nodeVersion = "v22.0.0",
					rokitSha = string.rep("c", 64),
					globalTypesSha = string.rep("d", 64),
				}
				local gateState = {
					luauSpecs = "suspended",
					goTestCache = "on",
					mutants = "suspended",
					lessonsHarvest = "suspended",
					preCodeApproval = "off",
					envOverrides = {
						ZN_LUAU_SPECS = "",
						ZN_GO_TEST_CACHE = "",
						ZN_MUTANTS = "",
						ZN_LESSONS_HARVEST = "",
						ZN_PRE_CODE_APPROVAL = "",
					},
				}

				-- 1. Compute canonical SHA-256 keys for ALL 4 receipt kinds with `./zn proof-cache parity-key`; each is
				-- the key the Luau proof cache gave (LUAU_KEYS)
				local vectors: { { name: string, body: { [string]: any } } } = {
					{
						name = "gate-affected",
						body = {
							kind = "gate-affected",
							pickedProjects = { "pickman", "z-nile" },
							blastDigest = string.rep("a", 64),
							trackerLuauSha = string.rep("b", 64),
							luauScopeSha = string.rep("e", 64),
							baseEngineSha = string.rep("f", 64),
							toolPins = toolPins,
							gateState = gateState,
							selectedSpecs = {
								"pickman:tests/unit/a.spec.luau",
								"z-nile:tests/meta/architecture.spec.luau",
							},
							goChecks = true,
							appPageWanted = false,
						},
					},
					{
						name = "item-check",
						body = {
							kind = "item-check",
							itemId = "R0010",
							itemKind = "raft",
							blastDigest = string.rep("a", 64),
							trackerLuauSha = string.rep("b", 64),
							itemBlobsSha = string.rep("1", 64),
							memberIds = { "c0010", "c0011" },
							toolPins = toolPins,
							gateState = gateState,
							selectedSpecs = { "pickman:tests/unit/a.spec.luau" },
						},
					},
					{
						name = "finish",
						body = {
							kind = "finish",
							issueId = "c0010",
							baseSha = string.rep("2", 40),
							blastDigest = string.rep("a", 64),
							trackerLuauSha = string.rep("b", 64),
							itemBlobsSha = string.rep("1", 64),
							toolPins = toolPins,
							gateState = gateState,
							selectedSpecs = { "pickman:tests/unit/a.spec.luau" },
						},
					},
					{
						name = "promote-check",
						body = {
							kind = "promote-check",
							itemId = "R0010",
							itemKind = "raft",
							blastDigest = string.rep("a", 64),
							trackerLuauSha = string.rep("b", 64),
							itemBlobsSha = string.rep("1", 64),
							memberIds = { "c0010", "c0011" },
							toolPins = toolPins,
							gateState = gateState,
						},
					},
				}

				local luauKeys: { [string]: string } = {}
				for _, v in vectors do
					local samplePath = `{BASE}/parity-{v.name}.json`
					fs.writeFile(samplePath, serde.encode("json" :: "json", v.body))
					local goRes = process.exec(
						`{TOP}/zn`,
						{ "proof-cache", "parity-key", "--json", samplePath },
						{ cwd = TOP }
					)
					t.assert(
						goRes.ok,
						`zn proof-cache parity-key ({v.name}) failed: {goRes.stdout}{goRes.stderr}`
					)
					local k = trim(goRes.stdout)
					t.expect(#k).toBe(64)
					t.expect({ kind = v.name, key = k }).toEqual({ kind = v.name, key = LUAU_KEYS[v.name] })
					luauKeys[v.name] = k
				end

				-- 2. gofmt -l clean across ALL 8 touched Go packages
				local fmtArgs = { "-l" }
				for _, d in FMT_DIRS do
					table.insert(fmtArgs, d)
				end
				local fmtRes = process.exec("gofmt", fmtArgs, { cwd = GO_DIR })
				t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
				t.expect(trim(fmtRes.stdout)).toBe("")

				-- 3. go vet clean across ALL 8 touched Go packages
				local vetArgs = { "vet" }
				for _, p in TOUCHED_PKGS do
					table.insert(vetArgs, p)
				end
				local vetRes = runGo(vetArgs)
				t.assert(vetRes.ok, `go vet failed:\n{vetRes.stdout}\n{vetRes.stderr}`)

				-- 4. sigguard clean
				local sigRes = runGo({ "run", "./cmd/sigguard", "." })
				t.assert(sigRes.ok, `sigguard failed:\n{sigRes.stdout}\n{sigRes.stderr}`)

				-- 5. pickman_signal_jail go test -v -count=1 across touched Go packages (scoping cmd/znlive to TestLiveSpecsWatchEveryGoSource inside tests/run jail)
				local jailFlag = if process.os == "macos" then "--require " else ""
				local nonDaemonPkgs = {}
				for _, p in TOUCHED_PKGS do
					if p ~= "./cmd/znlive" then
						table.insert(nonDaemonPkgs, p)
					end
				end
				local pkgList = table.concat(nonDaemonPkgs, " ")
				local testCmd = `source "$1/z-nile/lib/fence.sh" && cd "$1/z-nile/go" && pickman_signal_jail {jailFlag}-- go test -v -count=1 {pkgList}`
					.. ` && pickman_signal_jail {jailFlag}-- go test -v -count=1 -run "^TestLiveSpecsWatchEveryGoSource$" ./cmd/znlive`
				local testRes = process.exec("bash", { "-c", testCmd, "--", TOP }, { env = goEnv() })
				t.assert(testRes.ok, `go test failed:\n{testRes.stdout}\n{testRes.stderr}`)
				t.expect(has(testRes.stdout, "[no tests to run]")).toBe(false)
				for _, testName in
					{
						"--- PASS: TestProofCache",
						"--- PASS: TestCheckPathsLint",
						"--- PASS: TestCheckRunsReadsExit75AsRedAndRefusesACList",
						"--- PASS: TestFinishSquashesLayerAndWritesResults",
						"--- PASS: TestDoneLandsTheFixture",
						"--- PASS: TestNetPassThenNothing",
						"--- PASS: TestIsTooling",
						"--- PASS: TestLiveSpecsWatchEveryGoSource",
					}
				do
					t.assert(has(testRes.stdout, testName), `missing expected Go test pass line: {testName}`)
				end

				-- 6. Cross-language SHA-256 parity: Go's TestProofCacheParityVector agrees with Luau on all 4 keys
				local parityCmd =
					`source "$1/z-nile/lib/fence.sh" && cd "$1/z-nile/go" && pickman_signal_jail {jailFlag}-- go test -v -count=1 -run "^TestProofCacheParityVector$" ./internal/proofcache`
				local goParity = process.exec("bash", { "-c", parityCmd, "--", TOP }, { env = goEnv() })
				t.assert(
					goParity.ok,
					`TestProofCacheParityVector failed:\n{goParity.stdout}\n{goParity.stderr}`
				)
				for _, kindName in { "gate-affected", "item-check", "finish", "promote-check" } do
					t.assert(
						has(goParity.stdout, luauKeys[kindName]),
						`Go parity vector missed Luau key for {kindName}: {luauKeys[kindName]}`
					)
				end
			end)
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			if not ok then
				error(err, 0)
			end
		end
	)
end)
