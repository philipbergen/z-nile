--!strict
-- c0441 AC5: tests/run --trace-out refuses paths outside .cache/ before acquiring the machine-wide
-- gatequeue lock, accepts both relative .cache/... and absolute <home>/.cache/... paths, does not write
-- trace-out when a spec fails, and z-nile/watch-trace rewrites watch files from main.luau to each spec's
-- exact exercised cmd/<name>.luau + transitive closure + backtick/home-relative/interpolated engine refs
-- + whole-engine scanner expansions, failing closed on any failing spec.
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function hasLine(text: string, line: string): boolean
	return string.find("\n" .. text, "\n" .. line .. "\n", 1, true) ~= nil
end

local function copyRunner(dest: string)
	fs.writeDir(`{dest}/z-nile/tests`)
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/tests/run.luau`, `{dest}/z-nile/tests/run.luau` })
	if not cp.ok then
		error(`cp run.luau failed: {cp.stderr}`)
	end
	local cpLib = process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{dest}/z-nile/tests/lib` })
	if not cpLib.ok then
		error(`cp tests/lib failed: {cpLib.stderr}`)
	end
	fs.writeFile(`{dest}/.luaurc`, fs.readFile(`{TOP}/.luaurc`))
	fs.writeFile(`{dest}/z-nile/.luaurc`, fs.readFile(`{TOP}/z-nile/.luaurc`))
end

return t.spec("c0441 tests/run --trace-out and watch-trace rewriter", function(it)
	it(
		"tests/run --trace-out refuses bad paths before gatequeue lock, accepts relative and absolute .cache paths, and writes nothing on failure",
		function()
			local f = trackerfix.new("c0441-wtrace-run")
			fs.writeDir(`{f.main}/z-nile/tests/tooling`)
			copyRunner(f.main)

			local specA = "tests/tooling/a.spec.luau"
			fs.writeFile(`{f.main}/z-nile/{specA}`, table.concat({
				"--!strict",
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'return t.spec("a", function(it)',
				'\tit("runs stamp", function()',
				'\t\tlocal r = process.exec("bash", { "../zn", "stamp", "new" })',
				"\t\tt.expect(r.ok).toBe(true)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			local specB = "tests/tooling/b.spec.luau"
			fs.writeFile(`{f.main}/z-nile/{specB}`, table.concat({
				"--!strict",
				'local t = require("@tests/lib/t")',
				'return t.spec("b", function(it)',
				'\tit("pure", function()',
				"\t\tt.expect(1 + 1).toBe(2)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			local specFail = "tests/tooling/fail.spec.luau"
			fs.writeFile(`{f.main}/z-nile/{specFail}`, table.concat({
				"--!strict",
				'local t = require("@tests/lib/t")',
				'return t.spec("fail", function(it)',
				'\tit("fails", function()',
				"\t\tt.expect(1).toBe(2)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")

			-- F3: hold a throwaway gatequeue lock so if gatequeue.pl ran before --trace-out validation,
			-- tests/run would exit 75 instead of 2.
			local qdir = `{f.main}/.cache/c0441-wtrace-gq`
			fs.writeDir(qdir)
			local upFile = `{qdir}/up`
			local relFile = `{qdir}/rel`
			local holderDone = false
			task.spawn(function()
				process.exec("perl", {
					`{TOP}/z-nile/lib/gatequeue.pl`,
					"--dir",
					qdir,
					"--mode",
					"hold",
					"--checkout",
					"/fixture/hold",
					"--",
					"perl",
					"-e",
					'open(my $fh, ">", $ARGV[0]); close($fh); my $n=0; while (!-e $ARGV[1] && $n < 400) { select(undef,undef,undef,0.05); $n++; }',
					upFile,
					relFile,
				}, { env = { ZN_GATE_QUEUE = "", ZN_GATE_WAIT = "5", ZN_MEASURED = "" } })
				holderDone = true
			end)
			local waited = 0
			while not fs.isFile(upFile) and waited < 5 do
				task.wait(0.05)
				waited += 0.05
			end
			t.expect(fs.isFile(upFile)).toBe(true)

			local bad = process.exec(
				"lune",
				{ "run", "tests/run", "--", "--trace-out", "/tmp/outside-trace.tsv", specA },
				{
					cwd = `{f.main}/z-nile`,
					env = {
						ZN_MEASURED = "",
						ZN_GATE_QUEUE = "",
						ZN_GATE_QUEUE_DIR = qdir,
						ZN_GATE_WAIT = "0",
					},
				}
			)
			fs.writeFile(relFile, "")
			local drain = 0
			while not holderDone and drain < 5 do
				task.wait(0.05)
				drain += 0.05
			end
			t.expect(bad.code).toBe(2)

			-- Relative .cache/... path records exact commands per spec
			local outRel = ".cache/c0441-wtrace-out.tsv"
			local okRel = process.exec(
				"lune",
				{ "run", "tests/run", "--", "--trace-out", outRel, specA, specB },
				{ cwd = `{f.main}/z-nile`, env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } }
			)
			t.expect(okRel.ok).toBe(true)
			local relOutFile = `{f.main}/z-nile/{outRel}`
			t.expect(fs.isFile(relOutFile)).toBe(true)
			local textRel = fs.readFile(relOutFile)
			t.expect(hasLine(textRel, "z-nile/tests/tooling/a.spec.luau\tstamp")).toBe(true)
			t.expect(hasLine(textRel, "z-nile/tests/tooling/b.spec.luau\t-")).toBe(true)

			-- Absolute <home>/.cache/... path also succeeds
			local physHome = (
				string.gsub(process.exec("pwd", { "-P" }, { cwd = `{f.main}/z-nile` }).stdout, "%s+$", "")
			)
			local absOutFile = `{physHome}/.cache/c0441-wtrace-abs.tsv`
			local okAbs = process.exec(
				"lune",
				{ "run", "tests/run", "--", "--trace-out", absOutFile, specA },
				{ cwd = `{f.main}/z-nile`, env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } }
			)
			t.expect(okAbs.ok).toBe(true)
			t.expect(fs.isFile(absOutFile)).toBe(true)
			t.expect(hasLine(fs.readFile(absOutFile), "z-nile/tests/tooling/a.spec.luau\tstamp")).toBe(true)

			-- F2: subdirectory symlink at --trace-out is replaced atomically without touching its target,
			-- and tests/run.luau adds zero external imports outside @lune/* and ./lib/*
			local symSub = `{physHome}/.cache/c0441-wtrace-sub`
			local symTarget = `{physHome}/.cache/c0441-wtrace-target.txt`
			local symLink = `{symSub}/out.tsv`
			fs.writeDir(symSub)
			fs.writeFile(symTarget, "untouched\n")
			local ln = process.exec("ln", { "-s", "../c0441-wtrace-target.txt", symLink })
			t.expect(ln.ok).toBe(true)
			local okSym = process.exec(
				"lune",
				{ "run", "tests/run", "--", "--trace-out", ".cache/c0441-wtrace-sub/out.tsv", specA },
				{ cwd = `{f.main}/z-nile`, env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } }
			)
			t.expect(okSym.ok).toBe(true)
			t.expect(process.exec("test", { "-L", symLink }).ok).toBe(false)
			t.expect(hasLine(fs.readFile(symLink), "z-nile/tests/tooling/a.spec.luau\tstamp")).toBe(true)
			t.expect(fs.readFile(symTarget)).toBe("untouched\n")

			local runText = fs.readFile(`{TOP}/z-nile/tests/run.luau`)
			local reqPat = "req" .. 'uire%(%s*"([^"]+)"%s*%)'
			local badReqs: { string } = {}
			for target in string.gmatch(runText, reqPat) do
				if string.sub(target, 1, 6) ~= "@lune/" and string.sub(target, 1, 6) ~= "./lib/" then
					table.insert(badReqs, target)
				end
			end
			t.expect(table.concat(badReqs, ",")).toBe("")

			-- Failing spec writes no trace-out file (and removes any pre-existing file there)
			local failOutFile = `{physHome}/.cache/c0441-wtrace-fail.tsv`
			fs.writeFile(failOutFile, "stale\n")
			local failRes = process.exec(
				"lune",
				{ "run", "tests/run", "--", "--trace-out", failOutFile, specA, specFail },
				{ cwd = `{f.main}/z-nile`, env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } }
			)
			t.expect(failRes.ok).toBe(false)
			t.expect(fs.isFile(failOutFile)).toBe(false)
		end
	)

	it(
		"watch-trace rewrites exercised cmd closures, backtick/home-relative/interpolated refs, whole-engine walkers, unions acceptance folders, drops unused main.luau, and fails closed",
		function()
			local f = trackerfix.new("c0441-wtrace", {
				[".trackers/next"] = "issue 1000 alpha-bravo-charlie\nraft 1000 delta-echo-foxtrot\n",
			})
			fs.writeDir(`{f.main}/z-nile/tests/tooling`)
			fs.writeDir(`{f.main}/z-nile/tests/` .. "acceptance/c9001")
			copyRunner(f.main)

			-- 1) Tooling spec that invokes `./zn stamp new`
			fs.writeFile(`{f.main}/z-nile/tests/tooling/calls-stamp.spec.luau`, table.concat({
				"--!strict",
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'return t.spec("calls-stamp", function(it)',
				'\tit("runs stamp", function()',
				'\t\tlocal r = process.exec("bash", { "../zn", "stamp", "new" })',
				"\t\tt.expect(r.ok).toBe(true)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(`{f.main}/z-nile/tests/tooling/calls-stamp.watch.txt`, "z-nile/engine/main.luau\n")

			-- 2) Pure tooling spec that neither runs ./zn nor reads main.luau
			fs.writeFile(`{f.main}/z-nile/tests/tooling/pure-only.spec.luau`, table.concat({
				"--!strict",
				'local t = require("@tests/lib/t")',
				'return t.spec("pure-only", function(it)',
				'\tit("pure", function()',
				"\t\tt.expect(true).toBe(true)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(
				`{f.main}/z-nile/tests/tooling/pure-only.watch.txt`,
				"z-nile/engine/main.luau\nz-nile/lib/sh.luau\n"
			)

			-- 3) Spec reading main.luau via backtick interpolation without invoking ./zn (F1: like tracker-guarded)
			fs.writeFile(`{f.main}/z-nile/tests/tooling/reads-main-bt.spec.luau`, table.concat({
				"--!strict",
				'local fs = require("@lune/fs")',
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))',
				'return t.spec("reads-main-bt", function(it)',
				'\tit("reads main via backtick", function()',
				"\t\tt.expect(#fs.readFile(`{TOP}/z-nile/engine/main.luau`) > 0).toBe(true)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(
				`{f.main}/z-nile/tests/tooling/reads-main-bt.watch.txt`,
				"z-nile/engine/main.luau\nz-nile/lib/sh.luau\n"
			)

			-- 4) Spec reading home-relative "engine/recording.luau" and interpolated `z-nile/engine/cmd/{name}.luau` (F1)
			fs.writeFile(`{f.main}/z-nile/tests/tooling/reads-split.spec.luau`, table.concat({
				"--!strict",
				'local fs = require("@lune/fs")',
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))',
				"local function body(name: string): string",
				"\treturn fs.readFile(`{TOP}/z-nile/engine/cmd/{name}.luau`)",
				"end",
				'return t.spec("reads-split", function(it)',
				'\tit("reads recording and cmd/finish", function()',
				'\t\tt.expect(#fs.readFile("engine/recording.luau") > 0).toBe(true)',
				'\t\tt.expect(#body("finish") > 0).toBe(true)',
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(
				`{f.main}/z-nile/tests/tooling/reads-split.watch.txt`,
				"z-nile/engine/main.luau\nz-nile/lib/sh.luau\n"
			)

			-- 5) Multi-spec acceptance folder (union of stamp + audit)
			local accDir = `{f.main}/z-nile/tests/` .. "acceptance/c9001"
			fs.writeFile(`{accDir}/one.spec.luau`, table.concat({
				"--!strict",
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'return t.spec("one", function(it)',
				'\tit("runs stamp", function()',
				'\t\tt.expect(process.exec("bash", { "../zn", "stamp", "new" }).ok).toBe(true)',
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(`{accDir}/two.spec.luau`, table.concat({
				"--!strict",
				'local process = require("@lune/process")',
				'local t = require("@tests/lib/t")',
				'return t.spec("two", function(it)',
				'\tit("runs audit", function()',
				'\t\tt.expect(process.exec("bash", { "../zn", "audit" }).ok).toBe(true)',
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(`{accDir}/watch.txt`, "z-nile/engine/main.luau\n")

			-- 6) Whole-engine scanner watch (F1: repo-fence.watch.txt expands to all engine/**/*.luau)
			fs.writeFile(`{f.main}/z-nile/tests/tooling/repo-fence.spec.luau`, table.concat({
				"--!strict",
				'local t = require("@tests/lib/t")',
				'return t.spec("repo-fence-stub", function(it)',
				'\tit("ok", function()',
				"\t\tt.expect(true).toBe(true)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			fs.writeFile(`{f.main}/z-nile/tests/tooling/repo-fence.watch.txt`, "z-nile/engine/main.luau\n")

			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "seed watch-trace fixture" })

			local run = fixture.exec(f.main, "lune", {
				"run",
				"z-nile/watch-trace",
				"--",
				"--watch",
				"z-nile/tests/tooling/calls-stamp.watch.txt",
				"--watch",
				"z-nile/tests/tooling/pure-only.watch.txt",
				"--watch",
				"z-nile/tests/tooling/reads-main-bt.watch.txt",
				"--watch",
				"z-nile/tests/tooling/reads-split.watch.txt",
				"--watch",
				"z-nile/tests/" .. "acceptance/c9001/watch.txt",
				"--watch",
				"z-nile/tests/tooling/repo-fence.watch.txt",
			}, { env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } })
			if not run.ok then
				error(`watch-trace failed ({run.code}):\n{run.stdout}{run.stderr}`)
			end

			-- calls-stamp watches cmd/stamp + transitive closure + main.luau, NOT cmd/done or cmd/audit
			local stampW = fs.readFile(`{f.main}/z-nile/tests/tooling/calls-stamp.watch.txt`)
			t.expect(hasLine(stampW, "z-nile/engine/cmd/stamp.luau")).toBe(true)
			t.expect(hasLine(stampW, "z-nile/engine/stamps.luau")).toBe(true)
			t.expect(hasLine(stampW, "z-nile/engine/main.luau")).toBe(true)
			t.expect(hasLine(stampW, "z-nile/engine/cmd/done.luau")).toBe(false)
			t.expect(hasLine(stampW, "z-nile/engine/cmd/audit.luau")).toBe(false)

			-- pure-only dropped main.luau and kept sh.luau
			local pureW = fs.readFile(`{f.main}/z-nile/tests/tooling/pure-only.watch.txt`)
			t.expect(hasLine(pureW, "z-nile/engine/main.luau")).toBe(false)
			t.expect(hasLine(pureW, "z-nile/lib/sh.luau")).toBe(true)

			-- reads-main-bt kept main.luau via backtick detection without adding unrelated command modules
			local readsW = fs.readFile(`{f.main}/z-nile/tests/tooling/reads-main-bt.watch.txt`)
			t.expect(hasLine(readsW, "z-nile/engine/main.luau")).toBe(true)
			t.expect(hasLine(readsW, "z-nile/engine/cmd/stamp.luau")).toBe(false)

			-- reads-split gained recording.luau (home-relative) and cmd/finish.luau (interpolated), dropped main.luau
			local splitW = fs.readFile(`{f.main}/z-nile/tests/tooling/reads-split.watch.txt`)
			t.expect(hasLine(splitW, "z-nile/engine/recording.luau")).toBe(true)
			t.expect(hasLine(splitW, "z-nile/engine/cmd/finish.luau")).toBe(true)
			t.expect(hasLine(splitW, "z-nile/engine/main.luau")).toBe(false)
			t.expect(hasLine(splitW, "z-nile/engine/cmd/done.luau")).toBe(false)

			-- multi-spec acceptance folder has union of cmd/stamp and cmd/audit
			local accW = fs.readFile(`{accDir}/watch.txt`)
			t.expect(hasLine(accW, "z-nile/engine/cmd/stamp.luau")).toBe(true)
			t.expect(hasLine(accW, "z-nile/engine/cmd/audit.luau")).toBe(true)
			t.expect(hasLine(accW, "z-nile/engine/cmd/done.luau")).toBe(false)

			-- whole-engine scanner watch expands to all engine/**/*.luau files (F1)
			local fenceW = fs.readFile(`{f.main}/z-nile/tests/tooling/repo-fence.watch.txt`)
			t.expect(hasLine(fenceW, "z-nile/engine/main.luau")).toBe(true)
			t.expect(hasLine(fenceW, "z-nile/engine/cmd/stamp.luau")).toBe(true)
			t.expect(hasLine(fenceW, "z-nile/engine/cmd/done.luau")).toBe(true)
			t.expect(hasLine(fenceW, "z-nile/engine/stamps.luau")).toBe(true)

			-- Failing spec leaves watch file untouched and exits non-zero (fail closed)
			fs.writeFile(`{f.main}/z-nile/tests/tooling/broken.spec.luau`, table.concat({
				"--!strict",
				'local t = require("@tests/lib/t")',
				'return t.spec("broken", function(it)',
				'\tit("fails", function()',
				"\t\tt.expect(1).toBe(2)",
				"\tend)",
				"end)",
			}, "\n") .. "\n")
			local before = "z-nile/engine/main.luau\n"
			fs.writeFile(`{f.main}/z-nile/tests/tooling/broken.watch.txt`, before)
			local failRun = fixture.exec(f.main, "lune", {
				"run",
				"z-nile/watch-trace",
				"--",
				"--watch",
				"z-nile/tests/tooling/broken.watch.txt",
			}, { env = { ZN_MEASURED = "1", ZN_GATE_QUEUE = "off" } })
			t.expect(failRun.ok).toBe(false)
			t.expect(fs.readFile(`{f.main}/z-nile/tests/tooling/broken.watch.txt`)).toBe(before)
		end
	)
end)
