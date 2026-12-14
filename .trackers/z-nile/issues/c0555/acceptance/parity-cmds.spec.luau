--!strict
-- c0555 AC5: Both-form parity spec for Wave D1 commands (`work`, `idea`, `watch-kick`, `watch-net`,
-- `watch-bootstrap`) and standalone gate/hook scripts (`affected`, `roots`, `guard-bash`,
-- `watch-check`, `reach-check`, `vacuous-exempt`, `specs`).
-- Reaches zero engine Luau modules so `c0447`'s `lune run z-nile/go-parity` runs it under both
-- `ZN_GO_BIN=""` (Luau) and `ZN_GO_BIN=<built-go-zn>` (Go), and remains cutover-safe after c0524 (F5).
local fence = require("@tests/lib/fence")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function copyTooling(here: string, repo: string)
	local cpZn = process.exec("cp", { `{here}/zn`, `{repo}/zn` })
	t.expect(cpZn.ok).toBe(true)
	if fs.isFile(`{here}/.luaurc`) then
		process.exec("cp", { `{here}/.luaurc`, `{repo}/.luaurc` })
	end
	fs.writeDir(`{repo}/z-nile`)
	for _, entry in
		{
			"engine",
			"lib",
			"templates",
			"skills",
			"affected.luau",
			"roots.luau",
			"guard-bash.luau",
			"watch-check.luau",
			"reach-check.luau",
			"vacuous-exempt.luau",
			"specs.luau",
		}
	do
		local src = `{here}/z-nile/{entry}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{repo}/z-nile/{entry}` })
			t.expect(cp.ok).toBe(true)
		end
	end
	if fs.isFile(`{here}/z-nile/.luaurc`) then
		process.exec("cp", { `{here}/z-nile/.luaurc`, `{repo}/z-nile/.luaurc` })
	end
	fs.writeDir(`{repo}/z-nile/tests/lib`)
	for _, helper in { "vacuous.luau", "slow.luau", "schedule.luau", "fence.luau" } do
		local src = `{here}/z-nile/tests/lib/{helper}`
		if fs.isFile(src) then
			process.exec("cp", { src, `{repo}/z-nile/tests/lib/{helper}` })
		end
	end
	fs.writeDir(`{repo}/z-nile/go/cmd/zn`)
	if fs.isFile(`{here}/z-nile/go/cmd/zn/commands.go`) then
		process.exec("cp", { `{here}/z-nile/go/cmd/zn/commands.go`, `{repo}/z-nile/go/cmd/zn/commands.go` })
	end
end

local function runScriptOrGo(
	repo: string,
	name: string,
	args: { string },
	extraEnv: { [string]: string }?,
	stdinText: string?
): process.ExecResult
	local goBin = process.env.ZN_GO_BIN or ""
	local prebuilt = process.env.ZN_PREBUILT_ZN or ""
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		PICKMAN_PUBLISH = "0",
	}
	if prebuilt ~= "" then
		env.ZN_PREBUILT_ZN = prebuilt
	end
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	if goBin ~= "" then
		local argv = { name }
		for _, a in args do
			table.insert(argv, a)
		end
		return fixture.exec(repo, goBin, argv, { env = env, stdin = stdinText })
	end
	-- Post-c0524 cutover fallback: legacy z-nile/<name>.luau is deleted; invoke native {repo}/zn <name>.
	if not fs.isFile(`{repo}/z-nile/{name}.luau`) then
		local argv = { `{repo}/zn`, name }
		for _, a in args do
			table.insert(argv, a)
		end
		return fixture.exec(repo, "bash", argv, { env = env, stdin = stdinText })
	end
	local argv = { "run", `{repo}/z-nile/{name}` }
	if #args > 0 then
		table.insert(argv, "--")
		for _, a in args do
			table.insert(argv, a)
		end
	end
	return fixture.exec(repo, "lune", argv, { env = env, stdin = stdinText })
end

local MODELS_TOML = [[
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 120

[rounds]
idea = 2
[rounds.design]
easy = 1
normal = 2
risky = 3
[rounds.code]
easy = 1
normal = 2
risky = 3

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }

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
all = "heavy"
]]

local function fakeAgyScript(counterFile: string, emptyCatalog: boolean): string
	local catalogLines = if emptyCatalog
		then 'echo "other-model  Other"'
		else [[printf '%s\n' \
  "gemini-4-hydrogen-medium  Gemini 4 Hydrogen Medium" \
  "gemini-4-hydrogen-high  Gemini 4 Hydrogen High" \
  "gemini-4-neon-medium  Gemini 4 Neon Medium" \
  "gemini-4-neon-high  Gemini 4 Neon High" \
  "gemini-4-carbon-medium  Gemini 4 Carbon Medium" \
  "gemini-4-carbon-high  Gemini 4 Carbon High"]]
	return "#!/bin/sh\n"
		.. 'if [ "$1" = "models" ]; then\n  '
		.. catalogLines
		.. "\n  exit 0\nfi\n"
		.. [=[prompt=""
while [ $# -gt 0 ]; do
  if [ "$1" = "-p" ]; then
    shift
    prompt="$1"
    break
  fi
  shift
done
case "$prompt" in
  *"Write the idea as checkable outcomes"*)
    printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Problem\n- A required check is missing.\n\n## Solution\n- Add the required check.\n\n## Non-goals\n- Unrelated refactors stay out.","usage":{"input_tokens":10,"output_tokens":15}}}'
    ;;
  *"Challenge this idea once"*)
    n=0
    if [ -f "]=]
		.. counterFile
		.. [=[" ]; then n=$(cat "]=]
		.. counterFile
		.. [=["); fi
    n=$((n + 1))
    echo "$n" > "]=]
		.. counterFile
		.. [=["
    if [ "$n" -eq 1 ]; then
      printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Findings\n- F1: Solution sentence should name the target.\n\n## Verdict\nrevise","usage":{"input_tokens":12,"output_tokens":14}}}'
    else
      printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Findings\nnone\n\n## Verdict\napprove","usage":{"input_tokens":12,"output_tokens":8}}}'
    fi
    ;;
  *"Revise the idea and answer each finding"*)
    printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Problem\n- A required check is missing.\n\n## Solution\n- Add the required check in the engine.\n\n## Non-goals\n- Unrelated refactors stay out.\n\n## Answers\n- F1: revised","usage":{"input_tokens":15,"output_tokens":20}}}'
    ;;
  *)
    printf '%s\n' '{"event":"result","result":{"status":"ERROR","error":"unexpected prompt"}}'
    exit 1
    ;;
esac
]=]
end

return t.spec("c0555 AC5: Wave D1 both-form Go/Luau parity", function(it)
	it(
		"work, idea, watch-kick, watch-net, and watch-bootstrap match Luau under go-parity; affected, roots, guard-bash, watch-check, reach-check, vacuous-exempt, and specs match their Luau scripts",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-parity`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local remote = `{base}/remote.git`
			local repo = `{base}/repo`
			t.expect(process.exec("git", { "init", "-q", "--bare", "-b", "main", remote }).ok).toBe(true)
			t.expect(process.exec("git", { "init", "-q", "-b", "main", repo }).ok).toBe(true)
			fixture.git(repo, { "config", "user.name", "parity" })
			fixture.git(repo, { "config", "user.email", "parity@example.invalid" })
			fixture.git(repo, { "remote", "add", "origin", remote })

			copyTooling(here, repo)

			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{repo}/.models.toml`, MODELS_TOML)
			fs.writeDir(`{repo}/.trackers/z-nile`)
			fs.writeFile(`{repo}/.trackers/next`, "issue 100 alpha\nraft 100 alpha\n")
			fs.writeFile(
				`{repo}/.trackers/z-nile/tributaries.toml`,
				'[[tributary]]\nname = "core"\npurpose = "Core"\n'
			)

			-- Seed a sample spec + watch file + vacuous-exempt list.
			fs.writeDir(`{repo}/z-nile/tests/tooling`)
			fs.writeFile(`{repo}/z-nile/tests/tooling/sample.spec.luau`, "--!strict\nreturn nil\n")
			fs.writeFile(`{repo}/z-nile/tests/tooling/sample.watch.txt`, "z-nile/projects.toml\n")
			fs.writeFile(
				`{repo}/z-nile/tests/vacuous-exempt.txt`,
				"# Exempt item ids: generated by lune run z-nile/vacuous-exempt -- --write\nc0010\n"
			)

			-- Seed c0010 (unchallenged), c0011 (closed), c0012 (challenged new issue for work next + carriers),
			-- and backlog raft R0010 + c0013 (for work graph R0010).
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0010/acceptance`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: Sample chore\nslug: sample-chore\nraft:\ndepends_on: []\ntributary: core\ndesign: draft\ncreated: 2026-12-07\nidea: unchallenged\nstatus: new-alpha-bravo-charlie\n---\n\n# c0010: Sample chore\n\n## Problem\nSample problem.\n\n## Non-goals\nnone\n\n## Solution\nSample solution.\n"
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0010/acceptance/sample.spec.luau`,
				"--!strict\nreturn nil\n"
			)

			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0011`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0011/c0011.md`,
				"---\nid: c0011\ntype: chore\ntitle: Closed chore\nslug: closed-chore\nraft:\ndepends_on: []\ntributary: core\ndesign: draft\ncreated: 2026-12-07\nidea: unchallenged\nstatus: closed-alpha-bravo-charlie\nwont_do: obsolete\n---\n\n# c0011: Closed chore\n"
			)

			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0012`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0012/c0012.md`,
				"---\nid: c0012\ntype: chore\ntitle: Ready to design\nslug: ready-to-design\nraft:\ndepends_on: []\ntributary: core\ndesign: draft\ncreated: 2026-12-07\nidea: challenged\nstatus: new-delta-echo-foxtrot\n---\n\n# c0012: Ready to design\n\n## Problem\n- One thing is missing.\n\n## Non-goals\nnone\n\n## Solution\n- Add the thing.\n\n## Open to the human\nnone\n"
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0012/idea-review-001.md`,
				"# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"
			)

			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0013`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0013/c0013.md`,
				"---\nid: c0013\ntype: chore\ntitle: Raft member\nslug: raft-member\nraft: R0010\ndepends_on: []\ntributary: core\ndesign: draft\ncreated: 2026-12-07\nidea: challenged\nstatus: new-golf-hotel-india\n---\n\n# c0013: Raft member\n"
			)
			fs.writeDir(`{repo}/.trackers/z-nile/rafts/R0010`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/rafts/R0010/R0010.md`,
				"---\nid: R0010\ntype: chore\ntitle: Sample raft\nslug: sample-raft\nissues: [c0013]\ntributary: core\ndesign: draft\ncreated: 2026-12-07\nstatus: new-juliet-kilo-lima\n---\n\n# R0010: Sample raft\n"
			)

			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-qm", "seed" })
			local seedHead = fixture.git(repo, { "rev-parse", "HEAD" })
			fs.writeFile(`{repo}/.trackers/watch-passed`, `{seedHead}\n`)
			fixture.git(repo, { "add", ".trackers/watch-passed" })
			fixture.git(repo, { "commit", "-qm", "watch-net: the suite passed" })
			fixture.git(repo, { "push", "-qu", "origin", "main" })

			local znEnv: { [string]: string } = { ZN_LIVE = "off", PICKMAN_PUBLISH = "0" }
			local prebuilt = process.env.ZN_PREBUILT_ZN or ""
			if prebuilt ~= "" then
				znEnv.ZN_PREBUILT_ZN = prebuilt
			end

			-- 1. work: bare prints skill body, work status, work queue, work graph (seeded + missing), work next + carriers.tsv.
			local wBare = fixture.exec(repo, "bash", { `{repo}/zn`, "work" }, { env = znEnv })
			t.expect(wBare.code).toBe(0)
			t.expect(has(wBare.stdout, "# Work")).toBe(true)

			local wStatus = fixture.exec(repo, "bash", { `{repo}/zn`, "work", "status" }, { env = znEnv })
			t.expect(wStatus.code).toBe(0)
			t.expect(has(wStatus.stdout, "nobody holds a raft")).toBe(true)

			local wQueue = fixture.exec(repo, "bash", { `{repo}/zn`, "work", "queue" }, { env = znEnv })
			t.expect(wQueue.code).toBe(0)

			local wGraphReal = fixture.exec(
				repo,
				"bash",
				{ `{repo}/zn`, "work", "graph", "R0010" },
				{ env = znEnv }
			)
			t.expect(wGraphReal.code).toBe(0)
			t.expect(has(wGraphReal.stdout, "R0010 needs")).toBe(true)

			local wGraphMissing = fixture.exec(
				repo,
				"bash",
				{ `{repo}/zn`, "work", "graph", "R0099" },
				{ env = znEnv }
			)
			t.expect(wGraphMissing.code).toBe(0)
			t.expect(has(wGraphMissing.stdout, "R0099 is not in the tracker")).toBe(true)

			local kimiRoot = `{base}/kimi-sessions`
			local kimiSess = `{kimiRoot}/ws/c0555-parity-sess`
			fs.writeDir(`{kimiSess}/agents/main`)
			fs.writeFile(`{kimiSess}/agents/main/wire.jsonl`, "\n")
			fs.writeFile(`{kimiSess}/state.json`, '{"cwd":"' .. repo .. '"}')
			local nextEnv = table.clone(znEnv)
			nextEnv.PICKMAN_KIMI_SESSIONS = kimiRoot
			nextEnv.KIMI_SESSION_ID = "c0555-parity-sess"
			local wNext = fixture.exec(repo, "bash", { `{repo}/zn`, "work", "next" }, { env = nextEnv })
			t.expect(wNext.code).toBe(0)
			t.expect(has(wNext.stdout, "c0012: draft")).toBe(true)
			t.expect(fs.isFile(`{repo}/.cache/work/carriers.tsv`)).toBe(true)
			t.expect(has(fs.readFile(`{repo}/.cache/work/carriers.tsv`), "c0012\tkimi:c0555-parity-sess\t"))
				.toBe(true)

			local wBad = fixture.exec(
				repo,
				"bash",
				{ `{repo}/zn`, "work", "--unknown-flag" },
				{ env = znEnv }
			)
			t.expect(wBad.code).toBe(1)
			t.expect(has(wBad.stderr, "unknown option")).toBe(true)

			-- 2. idea: main checkout refusal, bad id refusal, closed refusal, non-.cache binary refusal,
			--    modelpreflight missing-model refusal, and full multi-round draft/challenge/answer + stale cleanup.
			local ideaMain = fixture.exec(repo, "bash", { `{repo}/zn`, "idea", "c0010" }, { env = znEnv })
			t.expect(ideaMain.code).toBe(1)
			t.expect(has(ideaMain.stderr, "worktree")).toBe(true)

			local wt = `{base}/wt-idea`
			fixture.git(repo, { "worktree", "add", "-q", "-b", "capture-idea-test", wt, "main" })
			local ideaBadId = fixture.exec(wt, "bash", { `{wt}/zn`, "idea", "notanid" }, { env = znEnv })
			t.expect(ideaBadId.code).toBe(1)
			t.expect(has(ideaBadId.stderr, "usage: idea")).toBe(true)

			local ideaClosed = fixture.exec(wt, "bash", { `{wt}/zn`, "idea", "c0011" }, { env = znEnv })
			t.expect(ideaClosed.code).toBe(1)
			t.expect(has(ideaClosed.stderr, "closed")).toBe(true)

			-- Non-.cache binary refusal inside check run (F3): fake agy under TMPDIR outside .cache must be refused.
			local outsideBin = `{process.env.TMPDIR or "/tmp"}/c0555-outside-bin`
			fs.writeDir(outsideBin)
			fs.writeFile(`{outsideBin}/agy`, "#!/bin/sh\necho bad\nexit 0\n")
			process.exec("chmod", { "+x", `{outsideBin}/agy` })
			local outsideEnv = table.clone(znEnv)
			outsideEnv.ZN_CLI = "agy"
			outsideEnv.PATH = `{outsideBin}:{process.env.PATH or "/usr/bin:/bin"}`
			local ideaOutside = fixture.exec(
				wt,
				"bash",
				{ `{wt}/zn`, "idea", "c0010", "--cli", "agy" },
				{ env = outsideEnv }
			)
			t.expect(ideaOutside.code).toBe(1)
			t.expect(has(ideaOutside.stderr, "inside a check run")).toBe(true)
			fs.removeDir(outsideBin)

			-- modelpreflight missing-model refusal inside .cache before drafting (F3).
			local badCatBin = `{base}/bad-cat-bin`
			fs.writeDir(badCatBin)
			fs.writeFile(`{badCatBin}/agy`, fakeAgyScript(`{badCatBin}/count`, true))
			process.exec("chmod", { "+x", `{badCatBin}/agy` })
			local badCatEnv = table.clone(znEnv)
			badCatEnv.ZN_CLI = "agy"
			badCatEnv.PATH = `{badCatBin}:{process.env.PATH or "/usr/bin:/bin"}`
			local ideaBadCat = fixture.exec(
				wt,
				"bash",
				{ `{wt}/zn`, "idea", "c0010", "--cli", "agy" },
				{ env = badCatEnv }
			)
			t.expect(ideaBadCat.code).toBe(1)
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0010/c0010.md`), "idea: unchallenged"))
				.toBe(true)

			-- Full multi-round idea run with fake .cache agy CLI + stale file cleanup (F3).
			local okBin = `{base}/ok-agy-bin`
			fs.writeDir(okBin)
			fs.writeFile(`{okBin}/agy`, fakeAgyScript(`{okBin}/count`, false))
			process.exec("chmod", { "+x", `{okBin}/agy` })
			fs.writeFile(`{wt}/.trackers/z-nile/issues/c0010/idea-review-003.md`, "# stale\n")
			fs.writeFile(`{wt}/.trackers/z-nile/issues/c0010/idea-refute-003.md`, "# stale\n")
			local okIdeaEnv = table.clone(znEnv)
			okIdeaEnv.ZN_CLI = "agy"
			okIdeaEnv.PATH = `{okBin}:{process.env.PATH or "/usr/bin:/bin"}`
			local ideaOk = fixture.exec(
				wt,
				"bash",
				{ `{wt}/zn`, "idea", "c0010", "--cli", "agy" },
				{ env = okIdeaEnv }
			)
			t.expect(ideaOk.code).toBe(0)
			t.expect(has(ideaOk.stdout, "idea: calls 4")).toBe(true)
			t.expect(has(ideaOk.stdout, "idea: verdict approve")).toBe(true)
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0010/c0010.md`), "idea: challenged"))
				.toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/issues/c0010/idea-review-001.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/issues/c0010/idea-refute-001.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/issues/c0010/idea-review-002.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/issues/c0010/idea-review-003.md`)).toBe(false)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/issues/c0010/idea-refute-003.md`)).toBe(false)

			-- 3. watch-kick, watch-bootstrap, and watch-net (no-op --ready + contended-lock rerun, F3).
			local kickOffEnv = table.clone(znEnv)
			kickOffEnv.PICKMAN_WATCH_NET = "off"
			local kickOff = fixture.exec(repo, "bash", { `{repo}/zn`, "watch-kick" }, { env = kickOffEnv })
			t.expect(kickOff.code).toBe(0)

			local kickDispEnv = table.clone(znEnv)
			kickDispEnv.PICKMAN_WATCH_NET = ""
			kickDispEnv.ZN_DISPATCH = "1"
			local kickDispatched = fixture.exec(
				repo,
				"bash",
				{ `{repo}/zn`, "watch-kick" },
				{ env = kickDispEnv }
			)
			t.expect(kickDispatched.code).toBe(1)
			t.expect(has(kickDispatched.stderr, "dispatched step")).toBe(true)

			local wb = fixture.exec(repo, "bash", { `{repo}/zn`, "watch-bootstrap" }, { env = znEnv })
			t.expect(wb.code).toBe(0)
			t.expect(fs.isFile(`{repo}/z-nile/tests/tooling/sample.watch.txt`)).toBe(true)
			fs.writeFile(`{repo}/z-nile/tests/tooling/sample.watch.txt`, "z-nile/projects.toml\n")

			-- watch-net clean no-op with --ready marker (source unchanged since watch-passed).
			local readyFile = `{base}/net.ready`
			local wnClean = fixture.exec(
				repo,
				"bash",
				{ `{repo}/zn`, "watch-net", "--ready", readyFile },
				{ env = znEnv }
			)
			t.expect(wnClean.code).toBe(0)
			t.expect(fs.isFile(readyFile)).toBe(true)
			t.expect(has(wnClean.stdout, "watch-net: nothing to do")).toBe(true)

			-- watch-net contended lock writes rerun marker and prints already running.
			local myPid = trim(process.exec("sh", { "-c", "echo $PPID" }).stdout)
			local myStart = fence.startOf(myPid)
			t.expect(myStart ~= nil).toBe(true)
			fs.writeDir(`{repo}/.cache/watch-net`)
			fs.writeFile(`{repo}/.cache/watch-net/lock`, `{myPid} {myStart}\n`)
			local wnHeld = fixture.exec(repo, "bash", { `{repo}/zn`, "watch-net" }, { env = znEnv })
			t.expect(wnHeld.code).toBe(0)
			t.expect(has(wnHeld.stdout, "watch-net: already running")).toBe(true)
			t.expect(fs.isFile(`{repo}/.cache/watch-net/rerun`)).toBe(true)
			fs.removeFile(`{repo}/.cache/watch-net/lock`)
			fs.removeFile(`{repo}/.cache/watch-net/rerun`)

			-- 4. roots: bare, --projects, --luau-dirs, unknown project exit 2.
			local rProjects = runScriptOrGo(repo, "roots", { "--projects" })
			t.expect(rProjects.code).toBe(0)
			t.expect(trim(rProjects.stdout)).toBe("z-nile\tz-nile\t.trackers/z-nile")

			local rBadProj = runScriptOrGo(repo, "roots", { "--luau-dirs", "bogus" })
			t.expect(rBadProj.code).toBe(2)

			-- 5. affected: --touches, --static, explicit watched path.
			local aTouch = runScriptOrGo(repo, "affected", { "--touches", "z-nile/go", "z-nile/go/go.mod" })
			t.expect(aTouch.code).toBe(0)
			t.expect(trim(aTouch.stdout)).toBe("yes")

			local aStatic = runScriptOrGo(repo, "affected", { "--static", "z-nile/projects.toml" })
			t.expect(aStatic.code).toBe(0)
			t.expect(trim(aStatic.stdout)).toBe("z-nile")

			local aSpec = runScriptOrGo(repo, "affected", { "z-nile/projects.toml" })
			t.expect(aSpec.code).toBe(0)
			t.expect(has(aSpec.stdout, "z-nile/tests/tooling/sample.spec.luau")).toBe(true)

			-- 6. watch-check: passes on sound watch file, fails closed on missing watched path.
			local wcOk = runScriptOrGo(repo, "watch-check", {})
			t.expect(wcOk.code).toBe(0)

			fs.writeFile(`{repo}/z-nile/tests/tooling/sample.watch.txt`, "z-nile/does-not-exist.luau\n")
			local wcBad = runScriptOrGo(repo, "watch-check", {})
			t.expect(wcBad.code).toBe(1)
			fs.writeFile(`{repo}/z-nile/tests/tooling/sample.watch.txt`, "z-nile/projects.toml\n")

			-- 7. guard-bash: Claude deny exit 2, Antigravity deny exit 0 JSON, bad JSON fail-open exit 0, local-limit allow exit 0.
			local gbClaude = runScriptOrGo(
				repo,
				"guard-bash",
				{},
				nil,
				'{"tool_name":"Bash","tool_input":{"command":"python3 foo.py"}}'
			)
			t.expect(gbClaude.code).toBe(2)
			t.expect(has(gbClaude.stderr, "refused by z-nile")).toBe(true)

			local gbAgy = runScriptOrGo(
				repo,
				"guard-bash",
				{},
				nil,
				'{"hookEventName":"PreToolUse","toolCall":{"args":{"CommandLine":"python3 foo.py"}}}'
			)
			t.expect(gbAgy.code).toBe(0)
			t.expect(has(gbAgy.stdout, '"decision":"deny"')).toBe(true)

			local gbBadJson = runScriptOrGo(repo, "guard-bash", {}, nil, "not-json")
			t.expect(gbBadJson.code).toBe(0)

			local gbLocalLimit = runScriptOrGo(
				repo,
				"guard-bash",
				{},
				nil,
				'{"tool_name":"Bash","tool_input":{"command":"lune run z-nile/local-limit"}}'
			)
			t.expect(gbLocalLimit.code).toBe(0)

			-- 8. vacuous-exempt: --check passes on synced list, --gate-needed returns no on identical ref, bad flag exit 2.
			local veCheck = runScriptOrGo(repo, "vacuous-exempt", { "--check" })
			t.expect(veCheck.code).toBe(0)

			local veGate = runScriptOrGo(repo, "vacuous-exempt", { "--gate-needed", "HEAD", "HEAD" })
			t.expect(veGate.code).toBe(0)
			t.expect(trim(veGate.stdout)).toBe("no")

			local veBad = runScriptOrGo(repo, "vacuous-exempt", { "--unknown" })
			t.expect(veBad.code).toBe(2)

			-- 9. reach-check: unknown flag exit 2, clean exit 0 on fixture.
			local rcBad = runScriptOrGo(repo, "reach-check", { "--unknown" })
			t.expect(rcBad.code).toBe(2)

			local rcOk = runScriptOrGo(repo, "reach-check", {})
			t.expect(rcOk.code).toBe(0)

			-- 10. specs: scope prints ALL on clean tree, unknown subcommand exits 2.
			local spScope = runScriptOrGo(repo, "specs", { "scope" })
			t.expect(spScope.code).toBe(0)
			t.expect(trim(spScope.stdout)).toBe("ALL")

			local spBad = runScriptOrGo(repo, "specs", { "bogus" })
			t.expect(spBad.code).toBe(2)
		end
	)
end)
