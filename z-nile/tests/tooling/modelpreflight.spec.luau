--!strict
-- Pure unit tests for z-nile/engine/modelpreflight.luau (c0494).
local fs = require("@lune/fs")
local modelpreflight = require("@znile/engine/modelpreflight")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local FIXTURES = "tests/fixtures/models"

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0494 modelpreflight pure logic", function(it)
	it(
		"parseCatalog parses agy (tab, spaces, CR spinner, CRLF), grok, agent, and kimi JSON catalogs",
		function()
			local agyIds, agyErr = modelpreflight.parseCatalog(
				"agy",
				"\r⠋ Fetching available models...\rgemini-4-neon-high             Gemini 4 Neon (High)\r\ngemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)\r\nFetching available models...\n"
			)
			t.expect(agyErr).toBe(nil)
			t.expect(agyIds).toEqual({ "gemini-4-hydrogen-medium", "gemini-4-neon-high" })

			-- Single space separator on agy is prose, not a model row
			local singleSpaceIds, singleSpaceErr = modelpreflight.parseCatalog("agy", "Usage: agy models\n")
			t.expect(#singleSpaceIds).toBe(0)
			t.expect(singleSpaceErr).toBe("returned no models")

			local agyFix, agyFixErr =
				modelpreflight.parseCatalog("agy", fs.readFile(`{FIXTURES}/agy-models.txt`))
			t.expect(agyFixErr).toBe(nil)
			t.expect(#agyFix).toBe(27)

			local grokFix, grokErr =
				modelpreflight.parseCatalog("grok", fs.readFile(`{FIXTURES}/grok-models.txt`))
			t.expect(grokErr).toBe(nil)
			t.expect(grokFix).toEqual({ "grok-4.5", "grok-4.6", "grok-4.7", "grok-4.7-build-fast" })

			local agentFix, agentErr =
				modelpreflight.parseCatalog("agent", fs.readFile(`{FIXTURES}/agent-models.txt`))
			t.expect(agentErr).toBe(nil)
			t.expect(#agentFix).toBe(284)
			local bullets, bulletErr = modelpreflight.parseCatalog(
				"agent",
				"Available models:\n  - default\n  * grok-4.7 (default)\n  - gemini-4-neon\n  - gemini-4-carbon\n"
			)
			t.expect(bulletErr).toBe(nil)
			t.expect(bullets).toEqual({ "gemini-4-carbon", "gemini-4-neon", "grok-4.7" })

			local kimiIds, kimiErr = modelpreflight.parseCatalog(
				"kimi",
				'{"models":{"kimi-code/k3.1-pro":{"displayName":"K3.1"},"kimi-code/k3":{"displayName":"K3"}}}'
			)
			t.expect(kimiErr).toBe(nil)
			t.expect(kimiIds).toEqual({ "kimi-code-k3", "kimi-code-k3.1-pro" })

			local emptyIds, emptyErr = modelpreflight.parseCatalog("agy", "Fetching available models...\n")
			t.expect(#emptyIds).toBe(0)
			t.expect(emptyErr).toBe("returned no models")

			local badKimi, badKimiErr = modelpreflight.parseCatalog("kimi", "{not json")
			t.expect(#badKimi).toBe(0)
			t.expect(has(badKimiErr, "invalid JSON")).toBe(true)

			local noMapKimi, noMapErr = modelpreflight.parseCatalog("kimi", '{"providers":{}}')
			t.expect(#noMapKimi).toBe(0)
			t.expect(has(noMapErr, "missing models map")).toBe(true)

			local unsup, unsupErr = modelpreflight.parseCatalog("claude", "claude-opus-5-5\tClaude\n")
			t.expect(#unsup).toBe(0)
			t.expect(has(unsupErr, "unsupported catalog CLI")).toBe(true)
		end
	)

	it(
		"configuredEntries extracts new-shape [clis.*], [clis.*.review], list/models, direct activity, and legacy [roles.*]/[fallback.*]",
		function()
			local newLayers = {
				models.parse(
					[[
[clis.agy]
xlight = [{ model = "gemini-4-hydrogen-medium" }, { model = "gemini-4-hydrogen-low" }]
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
models = ["gemini-4-hydrogen-medium", "gemini-4-neon-high"]
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = { model = "gemini-4-neon-high" }
]],
					".models.toml"
				),
			}
			local agyEntries = modelpreflight.configuredEntries(newLayers, "agy")
			local agyKeys: { string } = {}
			for _, e in agyEntries do
				table.insert(agyKeys, e.key)
			end
			t.expect(table.find(agyKeys, "[clis.agy].xlight") ~= nil).toBe(true)
			t.expect(table.find(agyKeys, "[clis.agy].xlight[2]") ~= nil).toBe(true)
			t.expect(table.find(agyKeys, "[clis.agy].models[1]") ~= nil).toBe(true)
			t.expect(table.find(agyKeys, "[clis.agy.review].heavy") ~= nil).toBe(true)
			t.expect(table.find(agyKeys, "[activities.approve].all") ~= nil).toBe(true)

			local agentEntries = modelpreflight.configuredEntries(newLayers, "agent")
			t.expect(#agentEntries).toBe(1)
			t.expect(agentEntries[1].key).toBe("[clis.agent].heavy")
			t.expect(agentEntries[1].effort).toBe("high")

			local okAgent, looked =
				modelpreflight.matchesCatalog("agent", agentEntries[1], { ["claude-opus-5-5-high"] = true })
			t.expect(okAgent).toBe(true)
			t.expect(looked).toBe("claude-opus-5-5-high")

			local okBare, _ = modelpreflight.matchesCatalog(
				"agent",
				{ cli = "agent", key = "[fallback.agent].model", model = "claude-opus-5-5" },
				{ ["claude-opus-5-5-medium"] = true }
			)
			t.expect(okBare).toBe(true)

			local missBare, _ = modelpreflight.matchesCatalog(
				"agent",
				{ cli = "agent", key = "[fallback.agent].model", model = "claude-opus-4-retired" },
				{ ["claude-opus-5-5-medium"] = true }
			)
			t.expect(missBare).toBe(false)

			-- Exact match required for agy
			local exactAgy, _ = modelpreflight.matchesCatalog(
				"agy",
				{ cli = "agy", key = "[clis.agy].xlight", model = "gemini-4-hydrogen-medium" },
				{ ["gemini-4-hydrogen-high"] = true }
			)
			t.expect(exactAgy).toBe(false)

			-- Legacy config extraction
			local legacyLayers = {
				models.parse(
					[[
[roles.idea]
model = "grok-4.7"
cli = "grok"
runtime = "grok-cli"
rank = 1
max_tokens = 500000
fallbacks = ["agent"]

[fallback.agent]
model = "claude-opus-5-5"
runtime = "cursor-cli"
max_calls = 100
max_minutes = 60
]],
					".models.toml"
				),
			}
			local leg = modelpreflight.configuredEntries(legacyLayers, nil)
			t.expect(#leg).toBe(2)
			t.expect(leg[1].cli).toBe("agent")
			t.expect(leg[1].key).toBe("[fallback.agent].model")
			t.expect(leg[2].cli).toBe("grok")
			t.expect(leg[2].key).toBe("[roles.idea].model")
		end
	)

	it(
		"suggestReplacements ranks same family, then same prefix+effort, non-xhigh first, skipping auto",
		function()
			local catalog = {
				"auto",
				"claude-opus-5-5-high",
				"gemini-4-carbon-high",
				"gemini-4-hydrogen-high",
				"gemini-4-hydrogen-low",
				"gemini-4-hydrogen-xhigh",
				"gemini-4-neon-high",
			}
			local sameFam = modelpreflight.suggestReplacements("gemini-4-hydrogen-medium", catalog, 4)
			t.expect(sameFam).toEqual({
				"gemini-4-hydrogen-high",
				"gemini-4-hydrogen-low",
				"gemini-4-hydrogen-xhigh",
				"gemini-4-carbon-high",
			})
			local retiredFam = modelpreflight.suggestReplacements("gemini-4-argon-high", catalog, 4)
			t.expect(retiredFam[1]).toBe("gemini-4-carbon-high")
			t.expect(retiredFam[2]).toBe("gemini-4-hydrogen-high")
			t.expect(retiredFam[3]).toBe("gemini-4-neon-high")
		end
	)

	it(
		"evaluateCli fails closed on errors/timeout/empty/missing and warns on uninstalled or claude",
		function()
			local entries = {
				{ cli = "agy", key = "[clis.agy].xlight", model = "gemini-3.8-flash-high" },
			}
			t.expect(modelpreflight.evaluateCli("agy", entries, false, nil).status).toBe("warn")
			t.expect(modelpreflight.evaluateCli("claude", {}, true, nil).status).toBe("warn")
			t.expect(modelpreflight.evaluateCli("agy", entries, true, nil).status).toBe("fail")
			t.expect(modelpreflight.evaluateCli("agy", entries, true, {
				ok = false,
				stdout = "",
				stderr = "",
				code = 1,
				guardError = "guard refused",
			}).status).toBe("fail")
			t.expect(modelpreflight.evaluateCli("agy", entries, true, {
				ok = false,
				stdout = "",
				stderr = "",
				code = 124,
				timedOut = true,
			}).status).toBe("fail")
			local errProbe = modelpreflight.evaluateCli("agy", entries, true, {
				ok = false,
				stdout = "",
				stderr = "",
				code = 2,
			})
			t.expect(errProbe.status).toBe("fail")
			t.expect(has(errProbe.detail, "exit 2")).toBe(true)

			local stale = modelpreflight.evaluateCli("agy", entries, true, {
				ok = true,
				stdout = "gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)\n",
				stderr = "",
				code = 0,
			})
			t.expect(stale.status).toBe("fail")
			t.expect(has(stale.detail, "[clis.agy].xlight=gemini-3.8-flash-high")).toBe(true)
			t.expect(has(stale.detail, "gemini-4-hydrogen-medium")).toBe(true)
			local ref = modelpreflight.formatRefusal("dispatch", stale)
			t.expect(has(ref, "dispatch: live model preflight failed for agy:")).toBe(true)

			local okRes = modelpreflight.evaluateCli(
				"agy",
				{ { cli = "agy", key = "[clis.agy].xlight", model = "gemini-4-hydrogen-medium" } },
				true,
				{
					ok = true,
					stdout = "gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)\n",
					stderr = "",
					code = 0,
				}
			)
			t.expect(okRes.status).toBe("ok")
			t.expect(modelpreflight.formatRefusal("dispatch", okRes)).toBe(nil)
		end
	)

	it(
		"probeCli enforces guard before exec, preserves clean stdout/stderr, kills timed-out child groups at timeoutSeconds, and cleans up child groups on SIGTERM or parent SIGKILL",
		function()
			local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
			local base = `{here}/.cache/c0494-probe-unit`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local pathEnv = process.env.PATH or "/usr/bin:/bin"

			local function trim(s: string): string
				return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
			end
			local function alive(pid: string): boolean
				return string.match(pid, "^%d+$") ~= nil and process.exec("kill", { "-0", pid }).ok
			end
			local function waitUntil(seconds: number, ready: () -> boolean): boolean
				local waited = 0
				while not ready() do
					if waited >= seconds then
						return false
					end
					waited += task.wait(0.05)
				end
				return true
			end

			-- (a) guard returning a non-nil string stops before executing bin
			local ranFile = `{base}/guard-ran`
			local guardBin = `{base}/guard-cli.sh`
			fs.writeFile(guardBin, `#!/bin/sh\ntouch "{ranFile}"\nexit 0\n`)
			assert(process.exec("chmod", { "+x", guardBin }).ok, "chmod guardBin")
			local guarded = modelpreflight.probeCli("agy", guardBin, pathEnv, function(bin)
				return `refused {bin}`
			end, 2)
			t.expect(guarded.ok).toBe(false)
			t.expect(guarded.guardError).toBe(`refused {guardBin}`)
			t.expect(fs.isFile(ranFile)).toBe(false)

			-- (b) successful probeCli returns stdout cleanly with empty stderr
			local okBin = `{base}/ok-cli.sh`
			fs.writeFile(
				okBin,
				'#!/bin/sh\nprintf "gemini-4-hydrogen-medium\\tGemini 4 Hydrogen (Medium)\\n"\n'
			)
			assert(process.exec("chmod", { "+x", okBin }).ok, "chmod okBin")
			local cleanProbe = modelpreflight.probeCli("agy", okBin, pathEnv, nil, 5)
			t.expect(cleanProbe.ok).toBe(true)
			t.expect(cleanProbe.code).toBe(0)
			t.expect(cleanProbe.stderr).toBe("")
			t.expect(cleanProbe.stdout).toBe("gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)\n")

			-- (c) failing probeCli preserves real CLI stderr and empty-stderr fallback in evaluateCli
			local errBin = `{base}/err-cli.sh`
			fs.writeFile(errBin, '#!/bin/sh\necho "auth token expired" >&2\nexit 2\n')
			assert(process.exec("chmod", { "+x", errBin }).ok, "chmod errBin")
			local errProbe = modelpreflight.probeCli("agy", errBin, pathEnv, nil, 5)
			t.expect(errProbe.ok).toBe(false)
			t.expect(errProbe.code).toBe(2)
			local errEval = modelpreflight.evaluateCli(
				"agy",
				{ { cli = "agy", key = "[clis.agy].xlight", model = "gemini-4-hydrogen-medium" } },
				true,
				errProbe
			)
			t.expect(errEval.status).toBe("fail")
			t.expect(has(errEval.detail, "agy models failed (auth token expired)")).toBe(true)

			local silentErrBin = `{base}/silent-err-cli.sh`
			fs.writeFile(silentErrBin, "#!/bin/sh\nexit 2\n")
			assert(process.exec("chmod", { "+x", silentErrBin }).ok, "chmod silentErrBin")
			local silentProbe = modelpreflight.probeCli("agy", silentErrBin, pathEnv, nil, 5)
			t.expect(silentProbe.ok).toBe(false)
			t.expect(silentProbe.code).toBe(2)
			local silentEval = modelpreflight.evaluateCli(
				"agy",
				{ { cli = "agy", key = "[clis.agy].xlight", model = "gemini-4-hydrogen-medium" } },
				true,
				silentProbe
			)
			t.expect(silentEval.status).toBe("fail")
			t.expect(has(silentEval.detail, "agy models failed (exit 2)")).toBe(true)

			-- (d) timeoutSeconds = 1 kills a hung child group (sleep 3 fails fast if timeout is disabled)
			local timeoutPidFile = `{base}/timeout.pid`
			local hungBin = `{base}/hung-cli.sh`
			fs.writeFile(hungBin, `#!/bin/sh\necho $$ > "{timeoutPidFile}"\nexec sleep 3\n`)
			assert(process.exec("chmod", { "+x", hungBin }).ok, "chmod hungBin")
			local timed = modelpreflight.probeCli("agy", hungBin, pathEnv, nil, 1)
			t.expect(timed.ok).toBe(false)
			t.expect(timed.timedOut).toBe(true)
			t.expect(timed.code).toBe(124)
			local hungPid = trim(fs.readFile(timeoutPidFile))
			t.expect(string.match(hungPid, "^%d+$") ~= nil).toBe(true)
			local hungDead = waitUntil(2, function()
				return not alive(hungPid)
			end)
			if not hungDead then
				process.exec("kill", { "-KILL", hungPid })
			end
			t.expect(hungDead).toBe(true)

			-- (e) SIGTERM to TIMEOUT_PERL wrapper terminates the child process group
			local sigPidFile = `{base}/sig.pid`
			local sigBin = `{base}/sig-cli.sh`
			fs.writeFile(sigBin, `#!/bin/sh\necho $$ > "{sigPidFile}"\nexec sleep 5\n`)
			assert(process.exec("chmod", { "+x", sigBin }).ok, "chmod sigBin")
			local launched = process.exec("sh", {
				"-c",
				'perl -e "$1" 15 "$2" >/dev/null 2>&1 & echo $!',
				"_",
				modelpreflight.TIMEOUT_PERL,
				sigBin,
			})
			assert(launched.ok, launched.stderr)
			local perlPid = trim(launched.stdout)
			t.expect(waitUntil(3, function()
				return fs.isFile(sigPidFile) and trim(fs.readFile(sigPidFile)) ~= ""
			end)).toBe(true)
			local sigChildPid = trim(fs.readFile(sigPidFile))
			t.expect(alive(sigChildPid)).toBe(true)
			process.exec("kill", { "-TERM", perlPid })
			local bothDead = waitUntil(3, function()
				return not alive(perlPid) and not alive(sigChildPid)
			end)
			if alive(sigChildPid) then
				process.exec("kill", { "-KILL", sigChildPid })
			end
			if alive(perlPid) then
				process.exec("kill", { "-KILL", perlPid })
			end
			t.expect(bothDead).toBe(true)

			-- (f) SIGKILLing TIMEOUT_PERL's parent stops perl and its child process group within 2s
			local parentFile = `{base}/parent.pid`
			local perlFile = `{base}/perl.pid`
			local orphanChildFile = `{base}/orphan-child.pid`
			local orphanBin = `{base}/orphan-cli.sh`
			local parentScript = `{base}/parent.sh`
			fs.writeFile(orphanBin, `#!/bin/sh\necho $$ > "{orphanChildFile}"\nexec sleep 5\n`)
			fs.writeFile(
				parentScript,
				'#!/bin/sh\necho $$ > "$3"\nperl -e "$1" 15 "$2" >/dev/null 2>&1 &\necho $! > "$4"\nwait\n'
			)
			assert(process.exec("chmod", { "+x", orphanBin, parentScript }).ok, "chmod orphan scripts")
			local launchParent = process.exec("sh", {
				"-c",
				'"$5" "$1" "$2" "$3" "$4" >/dev/null 2>&1 &',
				"_",
				modelpreflight.TIMEOUT_PERL,
				orphanBin,
				parentFile,
				perlFile,
				parentScript,
			})
			assert(launchParent.ok, launchParent.stderr)
			t.expect(waitUntil(3, function()
				return fs.isFile(parentFile)
					and trim(fs.readFile(parentFile)) ~= ""
					and fs.isFile(perlFile)
					and trim(fs.readFile(perlFile)) ~= ""
					and fs.isFile(orphanChildFile)
					and trim(fs.readFile(orphanChildFile)) ~= ""
			end)).toBe(true)
			local parentPid = trim(fs.readFile(parentFile))
			local orphanPerlPid = trim(fs.readFile(perlFile))
			local orphanChildPid = trim(fs.readFile(orphanChildFile))
			t.expect(alive(parentPid) and alive(orphanPerlPid) and alive(orphanChildPid)).toBe(true)
			process.exec("kill", { "-KILL", parentPid })
			local orphanDead = waitUntil(2, function()
				return not alive(orphanPerlPid) and not alive(orphanChildPid)
			end)
			if alive(orphanChildPid) then
				process.exec("kill", { "-KILL", orphanChildPid })
			end
			if alive(orphanPerlPid) then
				process.exec("kill", { "-KILL", orphanPerlPid })
			end
			t.expect(orphanDead).toBe(true)
			fs.removeDir(base)
		end
	)
end)
