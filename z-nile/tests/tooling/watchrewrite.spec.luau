--!strict
-- Unit tests for pure z-nile/lib/watchrewrite.luau and multi-command watchcmd.capture filter (c0441).
local graph = require("@znile/lib/graph")
local t = require("@tests/lib/t")
local watchrewrite = require("@znile/lib/watchrewrite")

return t.spec("watchrewrite pure planner and multi-command filter", function(it)
	it("parses trace TSV and rejects malformed lines", function()
		local parsed, err = watchrewrite.parseTrace(
			"z-nile/tests/tooling/a.spec.luau\tstamp,audit\nz-nile/tests/tooling/b.spec.luau\t-\n"
		)
		t.expect(err).toBe(nil)
		t.expect(parsed).toEqual({
			["z-nile/tests/tooling/a.spec.luau"] = { "audit", "stamp" },
			["z-nile/tests/tooling/b.spec.luau"] = {},
		})

		local bad1, err1 = watchrewrite.parseTrace("no-tab-line\n")
		t.expect(bad1).toBe(nil)
		t.expect(err1 ~= nil).toBe(true)

		local bad2, err2 = watchrewrite.parseTrace("z-nile/tests/a.spec.luau\t\n")
		t.expect(bad2).toBe(nil)
		t.expect(err2 ~= nil).toBe(true)

		local bad3, err3 = watchrewrite.parseTrace("z-nile/tests/a.spec.luau\tBadName\n")
		t.expect(bad3).toBe(nil)
		t.expect(err3 ~= nil).toBe(true)
	end)

	it(
		"extracts engine refs from double, single, backtick, home-relative, and interpolated cmd literals",
		function()
			local engineFiles: { [string]: boolean } = {
				["z-nile/engine/main.luau"] = true,
				["z-nile/engine/recording.luau"] = true,
				["z-nile/engine/cmd/finish.luau"] = true,
				["z-nile/engine/cmd/land.luau"] = true,
				["z-nile/engine/cmd/done.luau"] = true,
			}
			local specText = table.concat({
				'local a = fs.readFile("engine/recording.luau")',
				"local b = fs.readFile('{TOP}/z-nile/engine/main.luau')",
				"local c = fs.readFile(`{TOP}/z-nile/engine/cmd/{name}.luau`)",
				'local x = body("finish")',
				"local y = body('land')",
			}, "\n")
			t.expect(watchrewrite.engineRefs(specText, engineFiles)).toEqual({
				"z-nile/engine/cmd/finish.luau",
				"z-nile/engine/cmd/land.luau",
				"z-nile/engine/main.luau",
				"z-nile/engine/recording.luau",
			})
		end
	)

	it("computes coreClosure excluding workerlive and commandClosure transitively", function()
		local g: graph.Graph = {
			files = {
				"z-nile/engine/main.luau",
				"z-nile/engine/cli.luau",
				"z-nile/engine/spectrace.luau",
				"z-nile/engine/workerlive.luau",
				"z-nile/engine/models.luau",
				"z-nile/lib/sh.luau",
				"z-nile/engine/cmd/sync.luau",
				"z-nile/engine/cmd/reap.luau",
				"z-nile/engine/reap.luau",
			},
			deps = {
				["z-nile/engine/main.luau"] = {
					"z-nile/engine/cli.luau",
					"z-nile/engine/spectrace.luau",
					"z-nile/engine/workerlive.luau",
					"z-nile/lib/sh.luau",
					"z-nile/engine/cmd/sync.luau",
				},
				["z-nile/engine/cli.luau"] = {},
				["z-nile/engine/spectrace.luau"] = { "z-nile/lib/sh.luau" },
				["z-nile/engine/workerlive.luau"] = { "z-nile/engine/models.luau" },
				["z-nile/engine/models.luau"] = {},
				["z-nile/lib/sh.luau"] = {},
				["z-nile/engine/cmd/sync.luau"] = { "z-nile/engine/cmd/reap.luau" },
				["z-nile/engine/cmd/reap.luau"] = { "z-nile/engine/reap.luau" },
				["z-nile/engine/reap.luau"] = {},
			},
			unresolved = {},
			dynamic = {},
		}
		t.expect(watchrewrite.coreClosure(g)).toEqual({
			"z-nile/engine/cli.luau",
			"z-nile/engine/main.luau",
			"z-nile/engine/spectrace.luau",
			"z-nile/lib/sh.luau",
		})
		t.expect(watchrewrite.commandClosure(g, "sync")).toEqual({
			"z-nile/engine/cmd/reap.luau",
			"z-nile/engine/cmd/sync.luau",
			"z-nile/engine/reap.luau",
		})
		t.expect(watchrewrite.commandClosure(g, "missing")).toBe(nil)
	end)

	it(
		"rewrites watches for traced commands, usage, whole-engine walkers, empty fallback, and unknown commands",
		function()
			local core = {
				"z-nile/engine/cli.luau",
				"z-nile/engine/main.luau",
				"z-nile/engine/spectrace.luau",
				"z-nile/lib/sh.luau",
			}
			local closures = {
				stamp = { "z-nile/engine/cmd/stamp.luau", "z-nile/engine/stamps.luau" },
			}
			local allEngine = {
				"z-nile/engine/cmd/done.luau",
				"z-nile/engine/cmd/stamp.luau",
				"z-nile/engine/main.luau",
			}

			local got, err = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/stamp.watch.txt",
				specPath = "z-nile/tests/tooling/stamp.spec.luau",
				currentPaths = { "z-nile/engine/main.luau" },
				tracedCommands = { "stamp" },
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(err).toBe(nil)
			t.expect(got).toEqual({
				"z-nile/engine/cli.luau",
				"z-nile/engine/cmd/stamp.luau",
				"z-nile/engine/main.luau",
				"z-nile/engine/spectrace.luau",
				"z-nile/engine/stamps.luau",
				"z-nile/lib/sh.luau",
			})

			-- Whole-engine scanner expands to all engine files
			t.expect(watchrewrite.WHOLE_ENGINE_WATCHES["z-nile/tests/tooling/repo-fence.watch.txt"])
				.toBe(true)
			local whole, werr = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/repo-fence.watch.txt",
				specPath = "z-nile/tests/tooling/repo-fence.spec.luau",
				currentPaths = { "z-nile/engine/main.luau" },
				tracedCommands = {},
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(werr).toBe(nil)
			t.expect(whole).toEqual(allEngine)

			-- Usage adds core closure only
			local usage, uerr = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/help.watch.txt",
				specPath = "z-nile/tests/tooling/help.spec.luau",
				currentPaths = { "z-nile/engine/main.luau" },
				tracedCommands = { "usage" },
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(uerr).toBe(nil)
			t.expect(usage).toEqual(core)

			-- Empty result falls back to main.luau so watch-check never sees an empty watch
			local fb, fberr = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/empty.watch.txt",
				specPath = "z-nile/tests/tooling/empty.spec.luau",
				currentPaths = { "z-nile/engine/main.luau" },
				tracedCommands = {},
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(fberr).toBe(nil)
			t.expect(fb).toEqual({ "z-nile/engine/main.luau" })

			-- A spec that runs no command drops main.luau and keeps its other watched paths
			local dropped, derr = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/graph.watch.txt",
				specPath = "z-nile/tests/tooling/graph.spec.luau",
				currentPaths = { "z-nile/engine/main.luau", "z-nile/lib/graph.luau" },
				tracedCommands = {},
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(derr).toBe(nil)
			t.expect(dropped).toEqual({ "z-nile/lib/graph.luau" })

			-- Unknown command fails closed
			local unk, unkErr = watchrewrite.rewrite({
				watchPath = "z-nile/tests/tooling/bad.watch.txt",
				specPath = "z-nile/tests/tooling/bad.spec.luau",
				currentPaths = { "z-nile/engine/main.luau" },
				tracedCommands = { "ghost" },
				coreClosure = core,
				engineClosures = closures,
				allEngineFiles = allEngine,
				literalPaths = {},
			})
			t.expect(unk).toBe(nil)
			t.expect(unkErr ~= nil and string.find(unkErr, "ghost", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"filters cmd modules only in a layer over half the cmd modules, never in a whole-engine watch or a one-command layer",
		function()
			local multiSources = {
				"z-nile/engine/cmd/done.luau",
				"z-nile/engine/cmd/land.luau",
				"z-nile/engine/cmd/lessons.luau",
				"z-nile/lib/locallimit.luau",
			}
			-- Over the bound (3 of 5 cmd modules): a tooling spec keeps non-cmd sources + existing/referenced cmd modules
			local filtered = watchrewrite.filterMultiCmdSources(
				"z-nile/tests/tooling/gatequeue.watch.txt",
				{ "z-nile/engine/cmd/done.luau" },
				multiSources,
				{ ["z-nile/engine/cmd/land.luau"] = true },
				5
			)
			t.expect(filtered).toEqual({
				"z-nile/engine/cmd/done.luau",
				"z-nile/engine/cmd/land.luau",
				"z-nile/lib/locallimit.luau",
			})

			-- At the bound (3 of 6: exactly half) and below it (3 of 67): every source is kept, the Capture union
			for _, total in { 6, 67 } do
				local kept = watchrewrite.filterMultiCmdSources(
					"z-nile/tests/tooling/gatequeue.watch.txt",
					{},
					multiSources,
					{},
					total
				)
				t.expect(kept).toEqual(multiSources)
			end

			-- A two-command layer of 67 modules whose spec names no path keeps both modules (final review 001 F2)
			local twoSources =
				{ "z-nile/engine/cmd/done.luau", "z-nile/engine/cmd/land.luau", "z-nile/engine/store.luau" }
			t.expect(
				watchrewrite.filterMultiCmdSources(
					"z-nile/tests/tooling/new-cli.watch.txt",
					{},
					twoSources,
					{},
					67
				)
			).toEqual(twoSources)

			-- Whole-engine watch keeps all cmd sources, even over the bound
			local whole = watchrewrite.filterMultiCmdSources(
				"z-nile/tests/tooling/repo-fence.watch.txt",
				{},
				multiSources,
				{},
				3
			)
			t.expect(whole).toEqual(multiSources)

			-- Single-command layer leaves sources untouched, even when it is over half of the modules
			local singleSources = { "z-nile/engine/cmd/lessons.luau", "z-nile/lib/locallimit.luau" }
			local single = watchrewrite.filterMultiCmdSources(
				"z-nile/tests/tooling/locallimit.watch.txt",
				{},
				singleSources,
				{},
				1
			)
			t.expect(single).toEqual(singleSources)
		end
	)
end)
