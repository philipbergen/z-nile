--!strict
-- Unit and edge I/O specs for c0613 proofcache (content-addressed blast-radius tree-SHA proof receipts).
local cachepaths = require("@tests/lib/cachepaths")
local fencerules = require("@tests/lib/fencerules")
local fs = require("@lune/fs")
local graph = require("@znile/lib/graph")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local proofcache = require("@znile/lib/proofcache")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0613-unit-proofcache`

local function sampleToolPins(): proofcache.ToolPins
	return {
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
end

local function sampleGateState(): proofcache.GateState
	return {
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
end

local function sampleGateInput(): proofcache.GateKeyInput
	return {
		pickedProjects = { "pickman", "z-nile" },
		blastDigest = string.rep("a", 64),
		trackerLuauSha = string.rep("b", 64),
		luauScopeSha = string.rep("e", 64),
		baseEngineSha = string.rep("f", 64),
		toolPins = sampleToolPins(),
		gateState = sampleGateState(),
		selectedSpecs = {
			"pickman:tests/unit/a.spec.luau",
			"z-nile:tests/meta/architecture.spec.luau",
		},
		goChecks = true,
		appPageWanted = false,
	}
end

local function sampleItemInput(): proofcache.ItemCheckKeyInput
	return {
		itemId = "R0010",
		itemKind = "raft",
		blastDigest = string.rep("a", 64),
		trackerLuauSha = string.rep("b", 64),
		itemBlobsSha = string.rep("1", 64),
		memberIds = { "c0010", "c0011" },
		toolPins = sampleToolPins(),
		gateState = sampleGateState(),
		selectedSpecs = { "pickman:tests/unit/a.spec.luau" },
	}
end

local function sampleFinishInput(): proofcache.FinishKeyInput
	return {
		issueId = "c0010",
		baseSha = string.rep("2", 40),
		blastDigest = string.rep("a", 64),
		trackerLuauSha = string.rep("b", 64),
		itemBlobsSha = string.rep("1", 64),
		toolPins = sampleToolPins(),
		gateState = sampleGateState(),
		selectedSpecs = { "pickman:tests/unit/a.spec.luau" },
	}
end

local function samplePromoteInput(): proofcache.PromoteCheckKeyInput
	return {
		itemId = "R0010",
		itemKind = "raft",
		blastDigest = string.rep("a", 64),
		trackerLuauSha = string.rep("b", 64),
		itemBlobsSha = string.rep("1", 64),
		memberIds = { "c0010", "c0011" },
		toolPins = sampleToolPins(),
		gateState = sampleGateState(),
	}
end

return t.spec("proofcache unit and safety specs", function(it)
	it(
		"isDisabled and proofDir honor ZN_PROOF_CACHE, ZN_PROOF_CACHE_DIR, PICKMAN_TEST_JAIL, XDG_CACHE_HOME, and HOME",
		function()
			t.expect(proofcache.isDisabled("off")).toBe(true)
			t.expect(proofcache.isDisabled("on")).toBe(false)
			t.expect(proofcache.isDisabled(nil)).toBe(false)

			t.expect(proofcache.proofDir({ ZN_PROOF_CACHE = "off", HOME = "/u/a" })).toBe(nil)
			t.expect(proofcache.proofDir({
				ZN_PROOF_CACHE = "off",
				ZN_PROOF_CACHE_DIR = "/tmp/custom-proofs",
			})).toBe(nil)
			t.expect(proofcache.proofDir({
				ZN_PROOF_CACHE_DIR = "/tmp/custom-proofs///",
				PICKMAN_TEST_JAIL = "jailed",
				HOME = "/u/a",
			})).toBe("/tmp/custom-proofs")
			t.expect(proofcache.proofDir({ PICKMAN_TEST_JAIL = "jailed", HOME = "/u/a" })).toBe(nil)
			t.expect(proofcache.proofDir({ XDG_CACHE_HOME = "/xdg///", HOME = "/u/a" }))
				.toBe("/xdg/zn/proofs")
			t.expect(proofcache.proofDir({ HOME = "/u/a///" })).toBe("/u/a/.cache/zn/proofs")
			t.expect(proofcache.proofDir({})).toBe(nil)
		end
	)

	it(
		"gateKey, itemCheckKey, finishKey, and promoteCheckKey are order-independent, sensitive to every input, and fail closed on malformed inputs",
		function()
			local g1 = proofcache.gateKey(sampleGateInput())
			t.assert(g1 ~= nil and #g1 == 64, "expected valid 64-hex gateKey")
			local gOrder = sampleGateInput()
			gOrder.pickedProjects = { "z-nile", "pickman" }
			gOrder.selectedSpecs = {
				"z-nile:tests/meta/architecture.spec.luau",
				"pickman:tests/unit/a.spec.luau",
			}
			t.expect(proofcache.gateKey(gOrder)).toBe(g1)

			local gDiffBlast = sampleGateInput()
			gDiffBlast.blastDigest = string.rep("9", 64)
			t.expect(proofcache.gateKey(gDiffBlast) ~= g1).toBe(true)

			local gDiffLuau = sampleGateInput()
			gDiffLuau.luauScopeSha = string.rep("8", 64)
			t.expect(proofcache.gateKey(gDiffLuau) ~= g1).toBe(true)

			local gDiffBase = sampleGateInput()
			gDiffBase.baseEngineSha = ""
			t.expect(proofcache.gateKey(gDiffBase) ~= g1).toBe(true)

			local gDiffEnv = sampleGateInput()
			gDiffEnv.gateState.envOverrides.ZN_LUAU_SPECS = "run"
			t.expect(proofcache.gateKey(gDiffEnv) ~= g1).toBe(true)

			local gBad = sampleGateInput()
			gBad.blastDigest = "not-hex64"
			t.expect(proofcache.gateKey(gBad)).toBe(nil)

			local i1 = proofcache.itemCheckKey(sampleItemInput())
			t.assert(i1 ~= nil and #i1 == 64, "expected valid itemCheckKey")
			local iDiffMem = sampleItemInput()
			iDiffMem.memberIds = { "c0010", "c0011", "c0012" }
			t.expect(proofcache.itemCheckKey(iDiffMem) ~= i1).toBe(true)
			local iBad = sampleItemInput()
			iBad.itemKind = "other"
			t.expect(proofcache.itemCheckKey(iBad)).toBe(nil)

			local f1 = proofcache.finishKey(sampleFinishInput())
			t.assert(f1 ~= nil and #f1 == 64, "expected valid finishKey")
			local fDiffBase = sampleFinishInput()
			fDiffBase.baseSha = string.rep("3", 40)
			t.expect(proofcache.finishKey(fDiffBase) ~= f1).toBe(true)
			local fBad = sampleFinishInput()
			fBad.baseSha = "short"
			t.expect(proofcache.finishKey(fBad)).toBe(nil)

			local p1 = proofcache.promoteCheckKey(samplePromoteInput())
			t.assert(p1 ~= nil and #p1 == 64, "expected valid promoteCheckKey")
			local pDiff = samplePromoteInput()
			pDiff.itemBlobsSha = string.rep("7", 64)
			t.expect(proofcache.promoteCheckKey(pDiff) ~= p1).toBe(true)

			-- All 4 kinds are domain-separated even with identical hashes
			t.expect(g1 ~= i1 and i1 ~= f1 and f1 ~= p1 and g1 ~= p1).toBe(true)
		end
	)

	-- R0310 final-review-001 F6: one case per field of each key input, so dropping any field from a canonical text fails
	it("every field of every key input changes its key, one field at a time (table-driven)", function()
		local function changed(v: any): any
			if type(v) == "boolean" then
				return not v
			elseif type(v) == "table" then
				local copy = table.clone(v)
				table.insert(copy, "z-nile:tests/extra.spec.luau")
				return copy
			elseif #v == 64 and string.match(v, "^%x+$") then
				return if v == string.rep("9", 64) then string.rep("8", 64) else string.rep("9", 64)
			elseif #v == 40 and string.match(v, "^%x+$") then
				return string.rep("9", 40)
			elseif v == "" then
				return "set"
			end
			return v .. "-changed"
		end
		local PIN_FIELDS = {
			"os",
			"lune",
			"stylua",
			"selene",
			"luauLsp",
			"rojo",
			"goVersion",
			"nodeVersion",
			"rokitSha",
			"globalTypesSha",
		}
		local STATE_FIELDS = { "luauSpecs", "goTestCache", "mutants", "lessonsHarvest", "preCodeApproval" }
		local OVERRIDES = {
			"ZN_LUAU_SPECS",
			"ZN_GO_TEST_CACHE",
			"ZN_MUTANTS",
			"ZN_LESSONS_HARVEST",
			"ZN_PRE_CODE_APPROVAL",
		}
		type Kind = { name: string, sample: () -> any, key: (any) -> string?, fields: { string } }
		local kinds: { Kind } = {
			{
				name = "gate-affected",
				sample = sampleGateInput,
				key = proofcache.gateKey :: any,
				fields = {
					"pickedProjects",
					"blastDigest",
					"trackerLuauSha",
					"luauScopeSha",
					"baseEngineSha",
					"selectedSpecs",
					"goChecks",
					"appPageWanted",
				},
			},
			{
				name = "item-check",
				sample = sampleItemInput,
				key = proofcache.itemCheckKey :: any,
				fields = {
					"itemId",
					"itemKind",
					"blastDigest",
					"trackerLuauSha",
					"itemBlobsSha",
					"memberIds",
					"selectedSpecs",
				},
			},
			{
				name = "finish",
				sample = sampleFinishInput,
				key = proofcache.finishKey :: any,
				fields = {
					"issueId",
					"baseSha",
					"blastDigest",
					"trackerLuauSha",
					"itemBlobsSha",
					"selectedSpecs",
				},
			},
			{
				name = "promote-check",
				sample = samplePromoteInput,
				key = proofcache.promoteCheckKey :: any,
				fields = {
					"itemId",
					"itemKind",
					"blastDigest",
					"trackerLuauSha",
					"itemBlobsSha",
					"memberIds",
				},
			},
		}
		local checked = 0
		for _, k in kinds do
			local base = k.key(k.sample())
			t.assert(base ~= nil, `{k.name}: the sample has no key`)
			local function expectChanged(label: string, input: any)
				local got = k.key(input)
				t.assert(got ~= nil, `{k.name}: changing {label} made the input invalid`)
				t.assert(got ~= base, `{k.name}: changing {label} left the key unchanged`)
				checked += 1
			end
			for _, field in k.fields do
				local input = k.sample()
				input[field] = if field == "itemKind"
					then (if input.itemKind == "raft" then "issue" else "raft")
					else changed(input[field])
				expectChanged(field, input)
			end
			for _, field in PIN_FIELDS do
				local input = k.sample()
				input.toolPins[field] = changed(input.toolPins[field])
				expectChanged(`toolPins.{field}`, input)
			end
			for _, field in STATE_FIELDS do
				local input = k.sample()
				input.gateState[field] = changed(input.gateState[field])
				expectChanged(`gateState.{field}`, input)
			end
			for _, name in OVERRIDES do
				local input = k.sample()
				input.gateState.envOverrides[name] = "off"
				expectChanged(`gateState.envOverrides.{name}`, input)
			end
		end
		-- 8 + 7 + 6 + 6 own fields, and 20 shared fields for each of the four kinds
		t.expect(checked).toBe(27 + 4 * 20)
	end)

	it(
		"validateReceipt enforces version, key, kind, ok, head, blastSha, size bound, and finish resultsText grammar",
		function()
			local key = string.rep("a", 64)
			local head = string.rep("b", 40)
			local blast = string.rep("c", 64)
			local valid = serde.encode("json" :: "json", {
				version = 1,
				key = key,
				kind = "gate-affected",
				ok = true,
				head = head,
				blastSha = blast,
			})
			local rec = proofcache.validateReceipt(valid, key, "gate-affected")
			t.assert(rec ~= nil, "valid gate-affected receipt must parse")
			t.expect((rec :: proofcache.Receipt).head).toBe(head)
			t.expect(proofcache.validateReceipt(valid, key, "item-check")).toBe(nil)
			t.expect(proofcache.validateReceipt(valid, string.rep("d", 64), "gate-affected")).toBe(nil)
			t.expect(proofcache.validateReceipt("{bad", key, "gate-affected")).toBe(nil)
			t.expect(
				proofcache.validateReceipt(
					string.rep(" ", proofcache.MAX_RECEIPT_BYTES + 1),
					key,
					"gate-affected"
				)
			).toBe(nil)

			-- finish receipt requires valid trace.parseResults resultsText
			local noRes = serde.encode("json" :: "json", {
				version = 1,
				key = key,
				kind = "finish",
				ok = true,
				head = head,
				blastSha = blast,
			})
			t.expect(proofcache.validateReceipt(noRes, key, "finish")).toBe(nil)

			local badRes = serde.encode("json" :: "json", {
				version = 1,
				key = key,
				kind = "finish",
				ok = true,
				head = head,
				blastSha = blast,
				resultsText = "\torphan-case-without-spec\n",
			})
			t.expect(proofcache.validateReceipt(badRes, key, "finish")).toBe(nil)

			local goodFinish = serde.encode("json" :: "json", {
				version = 1,
				key = key,
				kind = "finish",
				ok = true,
				head = head,
				blastSha = blast,
				resultsText = "pickman/tests/unit/a.spec.luau\n\tcase1\n",
			})
			local frec = proofcache.validateReceipt(goodFinish, key, "finish")
			t.assert(frec ~= nil, "valid finish receipt must parse")
			t.expect((frec :: proofcache.Receipt).resultsText)
				.toBe("pickman/tests/unit/a.spec.luau\n\tcase1\n")
		end
	)

	it("readReceipt, writeReceipt, and dirSafe write atomically and refuse symlinks", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)
		local ok, err = pcall(function()
			local dir = `{BASE}/proofs`
			local key = string.rep("e", 64)
			local head = string.rep("1", 40)
			local blast = string.rep("2", 64)
			t.expect(proofcache.readReceipt(dir, key, "gate-affected")).toBe(nil)
			t.expect(fs.isDir(dir)).toBe(false) -- readReceipt is strictly read-only

			local wrote = proofcache.writeReceipt(dir, {
				version = 1,
				key = key,
				kind = "gate-affected",
				ok = true,
				head = head,
				blastSha = blast,
			})
			t.expect(wrote).toBe(true)
			t.expect(proofcache.dirSafe(dir, BASE)).toBe(true)
			local got = proofcache.readReceipt(dir, key, "gate-affected")
			t.assert(got ~= nil, "expected receipt hit")
			t.expect((got :: proofcache.Receipt).key).toBe(key)

			-- Symlinked receipt file fails closed
			local decoy = `{dir}/decoy.json`
			fs.writeFile(decoy, fs.readFile(`{dir}/{key}.json`))
			fs.removeFile(`{dir}/{key}.json`)
			t.assert(process.exec("ln", { "-s", decoy, `{dir}/{key}.json` }).ok, "symlink receipt")
			t.expect(proofcache.readReceipt(dir, key, "gate-affected")).toBe(nil)

			-- Symlinked ancestor dir fails closed on read and write
			local realDir = `{BASE}/real-dir`
			local linkDir = `{BASE}/sym-dir`
			fs.writeDir(realDir)
			t.assert(process.exec("ln", { "-s", realDir, linkDir }).ok, "symlink dir")
			t.expect(proofcache.dirSafe(linkDir, BASE)).toBe(false)
			t.expect(proofcache.dirSafe(`{linkDir}/sub`, BASE)).toBe(false)
			t.expect(proofcache.writeReceipt(`{linkDir}/sub`, {
				version = 1,
				key = key,
				kind = "gate-affected",
				ok = true,
				head = head,
				blastSha = blast,
			})).toBe(false)
		end)
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		if not ok then
			error(err, 0)
		end
	end)

	-- R0310 final-review-001 F3, F5: the done tree's static check applies the owners' rules, evaluated (the fence's
	-- module, cachepaths' shared folders, graph's requires), so it accepts what the gate accepts. The real tree passes
	-- the gate, so every promoted file in it must pass the fast check too: a rule stricter than its owner fails here.
	it(
		"every promoted file of the real tree passes the done tree's per-file check (differential with the guards)",
		function()
			local reg = projects.load(TOP)
			local exemptSet = fencerules.exemptSet(projects.roots(reg))
			local rules: proofcache.DoneRules = {
				fenceProblems = function(path: string, text: string): { string }
					return fencerules.problemsIn(path, text, exemptSet)
				end,
				sharedCacheDirs = cachepaths.SHARED_BY_DESIGN,
			}
			local problems: { string } = {}
			local checked = 0
			local seen: { [string]: boolean } = {}
			for _, p in reg.projects do
				local acc = if p.home == "." then "tests/acceptance" else `{p.home}/tests/acceptance`
				if not seen[acc] and fs.isDir(`{TOP}/{acc}`) then
					seen[acc] = true
					for _, id in fs.readDir(`{TOP}/{acc}`) do
						local dir = `{acc}/{id}`
						if fs.isDir(`{TOP}/{dir}`) then
							for _, name in fs.readDir(`{TOP}/{dir}`) do
								local rel = `{dir}/{name}`
								if name ~= "watch.txt" and fs.isFile(`{TOP}/{rel}`) then
									checked += 1
									for _, problem in
										proofcache.promotedFileProblems(
											TOP,
											rel,
											fs.readFile(`{TOP}/{rel}`),
											rules
										)
									do
										table.insert(problems, problem)
									end
								end
							end
						end
					end
				end
			end
			t.assert(checked > 100, `only {checked} promoted files found under {TOP}`)
			t.assert(
				#problems == 0,
				`the fast check refuses what the gate accepts:\n{table.concat(problems, "\n")}`
			)

			-- a computed allow-list key (renamed.id, as compaction needs) is seen, and the same text anywhere else is refused
			local c0610 = `z-nile/tests/acceptance/{renamed.id("c0610")}/cleanup-and-scratch.spec.luau`
			local text = fs.readFile(`{TOP}/{c0610}`)
			t.expect(#proofcache.promotedFileProblems(TOP, c0610, text, rules)).toBe(0)
			local elsewhere = proofcache.promotedFileProblems(
				TOP,
				"z-nile/tests/acceptance/c0610/not-allowed.spec.luau",
				text,
				rules
			)
			t.assert(
				#elsewhere > 0 and string.find(elsewhere[1], "repo-fence banned token", 1, true) ~= nil,
				table.concat(elsewhere, "\n")
			)
		end
	)

	it(
		"the gate's tracker stages are one list: check.sh's function, finish's and done's (R0310 F7)",
		function()
			local gate = fs.readFile(`{TOP}/z-nile/check.sh`)
			local body = string.match(gate, "\ngate_tracker_stages%(%) {(.-)\n}\n")
			t.assert(body ~= nil, "z-nile/check.sh defines no gate_tracker_stages function")
			local inGate: { string } = {}
			for stage in string.gmatch(body :: string, "lune run z%-nile/([%w%-]+)") do
				table.insert(inGate, stage)
			end
			t.expect(table.concat(inGate, ",")).toBe(table.concat(proofcache.TRACKER_STAGES, ","))
			-- the gate runs the function on a hit and on a miss, and runs neither stage anywhere else
			local _, calls = string.gsub(gate, "\n%s*gate_tracker_stages %$", "")
			t.expect(calls).toBe(2)
			for _, stage in proofcache.TRACKER_STAGES do
				local _, uses = string.gsub(gate, `lune run z%-nile/{string.gsub(stage, "%-", "%%-")}`, "")
				t.expect(uses).toBe(1)
			end
			-- finish and done take the list from proofcache, in Luau and in Go, and act on each stage: read as code (comments
			-- removed, strings blanked), a call in a comment or a loop that drops the result does not pass (final-review-002 F5).
			-- What done does on a red stage is left to the post-landing net; the gate's hit path is proved by gate-proof-tracker.
			local function luauCode(f: string): string
				return graph.stripComments(fs.readFile(`{TOP}/{f}`), true)
			end
			local function goCode(f: string): string
				local out: { string } = {}
				for line in string.gmatch(fs.readFile(`{TOP}/{f}`), "[^\n]+") do
					local code = string.gsub(line, '"[^"]*"', '""')
					code = string.gsub(code, "//.*$", "")
					table.insert(out, code)
				end
				return table.concat(out, "\n")
			end
			t.assert(
				string.find(
					luauCode("z-nile/engine/cmd/done.luau"),
					'for _, stageArgs in proofcache%.trackerStageArgs%(nil%) do%s+if not sh%.stream%("", stageArgs%) then%s+rollback%(%)'
				) ~= nil,
				"done.luau runs each tracker stage on the done tree and rolls back on a failure"
			)
			t.assert(
				string.find(
					luauCode("z-nile/engine/cmd/finish.luau"),
					'for _, args in proofcache%.trackerStageArgs%(nil%) do%s+if not sh%.run%("", args%)%.ok then%s+print%(``%)%s+return false'
				) ~= nil,
				"finish.luau writes no gate receipt when a tracker stage fails"
			)
			t.assert(
				string.find(
					goCode("z-nile/go/internal/cmd/done/done.go"),
					'for _, stageArgs := range proofcache%.TrackerStageArgs%(""%) {%s+if ok, _ := deliveryutil%.StreamCommand%(ctx, e%.RepoRoot, e%.Environ, e%.Stdout, e%.Stderr, "", stageArgs%.%.%.%); !ok {%s+if rerr := rollback%(%)'
				) ~= nil,
				"done.go runs each tracker stage on the done tree and rolls back on a failure"
			)
			t.assert(
				string.find(
					goCode("z-nile/go/internal/cmd/finish/finish.go"),
					'for _, args := range proofcache%.TrackerStageArgs%(""%) {%s+if _, _, code, err := deliveryutil%.CaptureCommand%(ctx, e%.RepoRoot, e%.Environ, "", args%.%.%.%); err != nil || code != 0 {'
				) ~= nil,
				"finish.go writes no gate receipt when a tracker stage fails"
			)
			local args = proofcache.trackerStageArgs("abc")
			t.expect(#args).toBe(2)
			t.expect(table.concat(args[1], " ")).toBe("run z-nile/watch-check")
			t.expect(table.concat(args[2], " ")).toBe("run z-nile/reach-check --base abc")
			t.expect(table.concat(proofcache.trackerStageArgs(nil)[2], " ")).toBe("run z-nile/reach-check")
		end
	)

	it(
		"a gate receipt from finish needs every spec the gate runs in results.txt (R0310 F7, final-review-002 F2)",
		function()
			local homes = { ["z-nile"] = "z-nile", root = "." }
			local slow = { ["z-nile"] = { ["tests/slow.spec.luau"] = 1.5 } }
			local results =
				"z-nile/tests/a.spec.luau\n\tcase\ntests/b.spec.luau\n\tcase\nz-nile/tests/suspended.spec.luau\n"
			local cases: { { selected: { string }, results: string, missing: string } } = {
				{
					selected = { "z-nile:tests/a.spec.luau", "root:tests/b.spec.luau" },
					results = results,
					missing = "",
				},
				{ selected = {}, results = "", missing = "" },
				{
					selected = { "z-nile:tests/a.spec.luau", "z-nile:tests/meta/architecture.spec.luau" },
					results = results,
					missing = "z-nile:tests/meta/architecture.spec.luau",
				},
				-- the path is the home's, not the bare home-relative one
				{
					selected = { "z-nile:tests/b.spec.luau" },
					results = results,
					missing = "z-nile:tests/b.spec.luau",
				},
				{
					selected = { "nobody:tests/a.spec.luau" },
					results = results,
					missing = "nobody:tests/a.spec.luau",
				},
				{
					selected = { "z-nile:tests/a.spec.luau" },
					results = "\tcase without a spec\n",
					missing = "z-nile:tests/a.spec.luau",
				},
				-- the gate runs its selection with --exclude-slow: a slow-tier spec finish did not run earns the receipt
				{
					selected = { "z-nile:tests/a.spec.luau", "z-nile:tests/slow.spec.luau" },
					results = results,
					missing = "",
				},
				-- the tier is z-nile's: the same path in another project is not slow
				{
					selected = { "root:tests/slow.spec.luau" },
					results = results,
					missing = "root:tests/slow.spec.luau",
				},
				-- a spec the runner recorded with no case (suspended, skipped as the gate skips it) counts as passed
				{ selected = { "z-nile:tests/suspended.spec.luau" }, results = results, missing = "" },
			}
			for i, c in cases do
				local got =
					table.concat(proofcache.specsMissingFromResults(c.selected, homes, slow, c.results), ",")
				t.assert(got == c.missing, `case {i}: missing {got}, want {c.missing}`)
			end
			-- finish reads the tier through the gate's own reader, in both languages
			t.assert(
				string.find(
					fs.readFile(`{TOP}/z-nile/engine/cmd/finish.luau`),
					"req" .. 'uire("../../tests/lib/slow")',
					1,
					true
				) ~= nil,
				"finish.luau reads the slow tier through tests/lib/slow"
			)
			t.assert(
				string.find(
					fs.readFile(`{TOP}/z-nile/go/internal/cmd/finish/finish.go`),
					"slowtier.Load(",
					1,
					true
				) ~= nil,
				"finish.go reads the slow tier through internal/slowtier"
			)
		end
	)

	it(
		"the fence's rules live in tests/lib/fencerules alone: repo-fence.spec holds none of its own (final-review-002 F3)",
		function()
			local spec =
				graph.stripComments(fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`), true)
			t.assert(string.find(spec, '"@tests/lib/fencerules"', 1, true) == nil, "strings are blanked")
			local raw = graph.stripComments(fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`))
			t.assert(
				string.find(raw, '"@tests/lib/fencerules"', 1, true) ~= nil,
				"repo-fence.spec reads fencerules"
			)
			-- What is allowed, not what is forbidden (final-review-003 F1): each of the four names is bound in the spec only
			-- from `fencerules.` (a type annotation allowed), never assigned again, indexed-assigned or passed to
			-- table.insert. A helper table under another name merged in later is left to the review of a protected file.
			local RULES = { "NAMES", "ALLOWED", "EXEMPT", "EXEMPT_DIRS" }
			local function ownRules(text: string): string?
				local code = graph.stripComments(text, true)
				for _, name in RULES do
					if string.find(code, "table%.insert%(%s*" .. name .. "%f[^%w_]") then
						return `{name}: table.insert`
					end
					for at, after in string.gmatch(code, "()%f[%w_]" .. name .. "%f[^%w_]()") do
						local before = string.sub(code, 1, (tonumber(at) :: number) - 1)
						local rest = string.sub(code, tonumber(after) :: number)
						if string.sub(before, -1) == "." then
							continue -- a field of another table, such as fencerules.ALLOWED
						end
						if string.find(rest, "^%s*%b[]%s*=[^=]") then
							return `{name}: an entry assigned`
						end
						if string.find(before, "%f[%w_]local%s+$") then
							local rhs = string.match(rest, "^%s*:[^=]*=%s*(.*)$")
								or string.match(rest, "^%s*=%s*(.*)$")
							if rhs == nil or string.sub(rhs, 1, 11) ~= "fencerules." then
								return `{name}: bound to something other than fencerules`
							end
						elseif string.find(rest, "^%s*=[^=]") then
							return `{name}: assigned again`
						end
					end
				end
				return nil
			end
			local samples: { { text: string, refused: boolean } } = {
				{ text = 'local NAMES = { "x" }', refused = true },
				{ text = 'local NAMES: { string } = { "x" }', refused = true },
				{
					text = 'local ALLOWED: { [string]: { [string]: string } } = { ["x"] = {} }',
					refused = true,
				},
				{ text = 'local EXEMPT: { [string]: boolean } = { ["x"] = true }', refused = true },
				{ text = 'local EXEMPT_DIRS = { "x/" }', refused = true },
				{ text = 'local ALLOWED = fencerules.ALLOWED\nALLOWED["x"] = {}', refused = true },
				{ text = 'local NAMES = fencerules.NAMES\ntable.insert(NAMES, "x")', refused = true },
				{ text = "local NAMES = fencerules.NAMES\nNAMES = {}", refused = true },
				{
					text = "local ALLOWED: { [string]: { [string]: string } } = fencerules.ALLOWED",
					refused = false,
				},
				{
					text = "local EXEMPT = fencerules.exemptSet(ROOTS)\nlocal x = ALLOWED[path] or {}",
					refused = false,
				},
				{ text = "-- local NAMES = { 1 }\nlocal s = 'ALLOWED[1] = 2'", refused = false },
			}
			for i, c in samples do
				local said = ownRules(c.text)
				t.assert((said ~= nil) == c.refused, `sample {i} ({c.text}): {said or "accepted"}`)
			end
			local said = ownRules(fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`))
			t.assert(said == nil, `repo-fence.spec holds rules of its own: {said}`)
			local rules = fs.readFile(`{TOP}/z-nile/tests/lib/fencerules.luau`)
			for _, name in { "NAMES", "ALLOWED" } do
				t.assert(
					string.find(rules, `fencerules.{name} = `, 1, true) ~= nil,
					`fencerules exports {name}`
				)
			end
		end
	)

	it(
		"requiresOf tells a require written in a string from a dynamic one (R0310 final-review-002 F4)",
		function()
			-- each source is built from parts, so this file holds none of them for a scanner to read
			local R = "req" .. "uire"
			local BT = "`"
			local cases: { { src: string, edges: number, dynamic: boolean } } = {
				{ src = R .. "(" .. BT .. "./{name}" .. BT .. ")", edges = 0, dynamic = true },
				{ src = R .. "(" .. BT .. "./foo" .. BT .. ")", edges = 0, dynamic = true },
				{ src = R .. "([[./foo]])", edges = 0, dynamic = true },
				{ src = R .. "([==[./foo]==])", edges = 0, dynamic = true },
				{ src = R .. "(name)", edges = 0, dynamic = true },
				{ src = R .. "( (name) )", edges = 0, dynamic = true },
				{ src = 'local s = "' .. R .. '(name)"', edges = 0, dynamic = false },
				{ src = "local s = '" .. R .. "(name)'", edges = 0, dynamic = false },
				{ src = 'local s = "x"\nreturn ' .. R .. '("./graph")', edges = 1, dynamic = false },
			}
			for i, c in cases do
				local deps, _, dynamic = graph.requiresOf(`{TOP}/z-nile/lib/probe.luau`, c.src)
				t.assert(#deps == c.edges, `case {i} ({c.src}): {#deps} edges, want {c.edges}`)
				t.assert(dynamic == c.dynamic, `case {i} ({c.src}): dynamic {dynamic}, want {c.dynamic}`)
			end
		end
	)

	it("proof-cache CLI exits 2 on unknown subcommand or missing required flags", function()
		local r1 = process.exec("lune", { "run", "z-nile/proof-cache", "--", "bogus-sub" }, { cwd = TOP })
		t.expect(r1.code).toBe(2)
		local r2 = process.exec("lune", { "run", "z-nile/proof-cache", "--", "record-gate" }, { cwd = TOP })
		t.expect(r2.code).toBe(2)
	end)
end)
