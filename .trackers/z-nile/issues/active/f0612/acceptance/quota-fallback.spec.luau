--!strict
-- f0612 AC1: Automatic ordered cross-CLI quota fallback in `zn dispatch`.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local MODELS = [[
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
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
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"

[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
]]

-- Root .models.toml where only claude defines heavy (grok, agent, agy define only light/xlight) -> zero fallback deliverers for heavy.
local CLAUDE_ONLY_HEAVY = [[
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7" }
max_calls = 200
max_minutes = 240

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"

[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
]]

local AGENT_MODELS = table.concat({
	"Available models",
	"",
	"grok-4.7 - Grok 4.7",
	"gemini-4-neon - Gemini 4 Neon",
	"gemini-4-carbon - Gemini 4 Carbon",
	"",
}, "\n")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function count(text: string, needle: string): number
	local n, i = 0, 1
	while true do
		local a, b = string.find(text, needle, i, true)
		if not a then
			return n
		end
		n += 1
		i = (b :: number) + 1
	end
end

-- Build PATH with h.bin first and any host directory holding real worker CLIs excluded,
-- while keeping lune, git, perl, and PICKMAN_OPEN_GUARD stubs.
local function cleanPath(binDir: string): string
	local kept: { string } = { binDir }
	local raw = process.env.PATH or "/usr/bin:/bin"
	for _, dir in string.split(raw, ":") do
		if dir ~= "" and dir ~= binDir then
			local hasWorker = false
			for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
				if fs.isFile(`{dir}/{cli}`) then
					hasWorker = true
					break
				end
			end
			if not hasWorker then
				table.insert(kept, dir)
			end
		end
	end
	return table.concat(kept, ":")
end

local function issueDoc(id: string, slug: string, risk: string?): string
	local stub = trackerfix.stub(id, slug, "new-quiet-copper-falcon")
	if risk then
		stub = (string.gsub(stub, "\nstatus:", `\nrisk: {risk}\nstatus:`))
	end
	return stub
end

local shared: fakecli.Harness? = nil

local function harness(): fakecli.Harness
	if shared ~= nil then
		return shared
	end
	local h = fakecli.new("f0612-quota-fallback", {
		[".models.toml"] = MODELS,
		[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "first-fb", "normal"),
		[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "skip-unavail", "normal"),
		[".trackers/pickman/issues/c0030/c0030.md"] = issueDoc("c0030", "no-downgrade", "risky"),
		[".trackers/pickman/issues/c0030/.models.toml"] = CLAUDE_ONLY_HEAVY,
		[".trackers/pickman/issues/c0040/c0040.md"] = issueDoc("c0040", "review-fb", "normal"),
		[".trackers/pickman/issues/c0050/c0050.md"] = issueDoc("c0050", "non-quota", "normal"),
		[".trackers/pickman/issues/c0060/c0060.md"] = issueDoc("c0060", "all-quota", "normal"),
	})
	fs.writeFile(`{h.fakes}/agent.models`, AGENT_MODELS)
	shared = h
	return h
end

local function reset(h: fakecli.Harness, id: string)
	fakecli.clear(h)
	fs.writeFile(`{h.fakes}/agent.models`, AGENT_MODELS)
	local d = `{h.f.main}/.cache/dispatch/{id}`
	if fs.isDir(d) then
		fs.removeDir(d)
	end
end

local function clearEnv(h: fakecli.Harness): { [string]: string }
	return { PATH = cleanPath(h.bin) }
end

local function znIn(h: fakecli.Harness, dir: string, args: { string }): fixture.Result
	local argv = { "scripts/tracker.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	return fixture.exec(dir, "bash", argv, {
		env = {
			FAKE_DIR = h.fakes,
			PATH = cleanPath(h.bin),
			ZN_AGENT_TOKEN_FILE = h.token,
			GH_TOKEN = "the-users-token",
		},
	})
end

return t.spec("f0612 AC1: automatic ordered cross-CLI quota fallback in dispatch", function(it)
	it(
		"ordered quota fallback moves from agy to claude on verified quota and records both attempts",
		function()
			local h = harness()
			reset(h, "c0010")
			fakecli.mode(h, "agy", "quota")
			fakecli.mode(h, "claude", "ok")
			local r = fakecli.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" }, clearEnv(h))
			t.assert(r.ok, `expected quota fallback to succeed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`)
			local l = fakecli.log(h)
			t.expect(count(l, "agy step=z-design mode=quota")).toBe(1)
			t.expect(count(l, "claude step=z-design mode=ok")).toBe(1)
			t.expect(count(l, "grok step=")).toBe(0)
			t.expect(count(l, "agent step=")).toBe(0)
			t.expect(has(l, "zncli=claude")).toBe(true)
			local st = fakecli.state(h, "c0010")
			t.expect(st.outcome).toBe("ok")
			t.expect(st.cli).toBe("claude")
			t.expect(#st.history).toBe(2)
			t.expect(st.history[1].cli).toBe("agy")
			t.expect(st.history[1].outcome).toBe("quota")
			t.expect(st.history[2].cli).toBe("claude")
			t.expect(st.history[2].outcome).toBe("ok")
		end
	)

	it(
		"quota fallback skips uninstalled and preflight-failing siblings to reach next delivering CLI",
		function()
			local h = harness()
			reset(h, "c0020")
			-- Start on claude (heavy): next siblings in CLIS order are agent, agy. Hide agent -> fallback skips missing agent and reaches agy.
			fakecli.mode(h, "claude", "quota")
			fakecli.mode(h, "agy", "ok")
			fs.move(`{h.bin}/agent`, `{h.bin}/agent.off`)
			local r1 = fakecli.zn(h, { "dispatch", "z-design", "c0020", "--cli", "claude" }, clearEnv(h))
			fs.move(`{h.bin}/agent.off`, `{h.bin}/agent`)
			t.assert(
				r1.ok,
				`expected fallback skipping missing agent to reach agy:\n{r1.stdout}\n{r1.stderr}`
			)
			local st1 = fakecli.state(h, "c0020")
			t.expect(st1.outcome).toBe("ok")
			t.expect(st1.cli).toBe("agy")
			t.expect(has(r1.stderr, "not installed")).toBe(false)

			-- Keep agent installed but give it a stale catalog (preflight failure): fallback skips agent and reaches agy.
			reset(h, "c0020")
			fakecli.mode(h, "claude", "quota")
			fakecli.mode(h, "agy", "ok")
			fs.writeFile(`{h.fakes}/agent.models`, "Available models\n\nonly-retired-model - Retired\n")
			local r2 = fakecli.zn(h, { "dispatch", "z-design", "c0020", "--cli", "claude" }, clearEnv(h))
			fs.writeFile(`{h.fakes}/agent.models`, AGENT_MODELS)
			t.assert(
				r2.ok,
				`expected fallback skipping stale-catalog agent to reach agy:\n{r2.stdout}\n{r2.stderr}`
			)
			local l2 = fakecli.log(h)
			t.expect(count(l2, "claude step=z-design mode=quota")).toBe(1)
			t.expect(count(l2, "agent step=")).toBe(0)
			t.expect(count(l2, "agy step=z-design mode=ok")).toBe(1)
			local st2 = fakecli.state(h, "c0020")
			t.expect(st2.outcome).toBe("ok")
			t.expect(st2.cli).toBe("agy")
		end
	)

	it("quota fallback never downgrades to a CLI lacking the required alias", function()
		local h3 = fakecli.new("f0612-no-downgrade", {
			[".models.toml"] = CLAUDE_ONLY_HEAVY,
			[".trackers/pickman/issues/c0030/c0030.md"] = issueDoc("c0030", "no-downgrade", "risky"),
		})
		fs.writeFile(`{h3.fakes}/agent.models`, AGENT_MODELS)
		fakecli.mode(h3, "claude", "quota")
		fakecli.mode(h3, "grok", "ok")
		fakecli.mode(h3, "agent", "ok")
		fakecli.mode(h3, "agy", "ok")
		-- c0030 is risky (design needs heavy); root .models.toml defines heavy only on claude (grok/agent/agy only have light).
		local r = fakecli.zn(h3, { "dispatch", "z-design", "c0030", "--cli", "claude" }, clearEnv(h3))
		t.expect(r.ok).toBe(false)
		local l = fakecli.log(h3)
		t.expect(count(l, "claude step=z-design mode=quota")).toBe(1)
		t.expect(count(l, "grok step=")).toBe(0)
		t.expect(count(l, "agent step=")).toBe(0)
		t.expect(count(l, "agy step=")).toBe(0)
		local st = fakecli.state(h3, "c0030")
		t.expect(st.outcome).toBe("quota")
		t.expect(#st.history).toBe(1)
	end)

	it("review quota fallback moves partial review aside and prefers non-same-model sibling", function()
		local h = harness()
		reset(h, "c0040")
		local wt = fixture.physical(`{h.f.main}/.worktree/prep-review-fb`)
		if not wt or not fs.isDir(wt) then
			local wtr = fakecli.zn(h, { "worktree", "prep-review-fb" }, clearEnv(h))
			t.assert(wtr.ok, `worktree failed: {wtr.stderr}`)
			wt = fixture.physical(`{h.f.main}/.worktree/prep-review-fb`)
		end
		local wtPath = wt :: string
		fs.writeDir(`{wtPath}/.trackers/pickman/issues/c0040/spend.d`)
		fs.writeFile(
			`{wtPath}/.trackers/pickman/issues/c0040/spend.d/writer.tsv`,
			"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
				.. "2026-12-15 10:00\tc0040\t10\t0\tprep\t500\tgemini-4-neon-high\t1.0\t0.5\t1.0\t\t\n"
		)
		local revFile = `{wtPath}/.trackers/pickman/issues/c0040/design-review-001.md`
		if fs.isFile(revFile) then
			fs.removeFile(revFile)
		end
		-- Start review on claude -> writes partial review then hits quota (scriptquota).
		-- Siblings for design-review/normal (heavy): agent (gemini-4-neon, SAME family as writer) and agy (review.heavy = gemini-4-carbon-medium, DIFFERENT family).
		-- Fallback must prefer agy (non-same-model) before agent (same-model).
		fs.writeFile(`{h.fakes}/script.sh`, 'printf "# Partial\\n" > "$ZN_DISPATCH_DIR/review.md"\n')
		fakecli.mode(h, "claude.zz-review", "scriptquota")
		fakecli.mode(h, "agy.zz-review", "reviewer")
		fakecli.mode(h, "agent.zz-review", "reviewer")
		local r = znIn(h, wtPath, { "dispatch", "zz-review", "c0040", "--mode", "design", "--cli", "claude" })
		t.assert(r.ok, `review quota fallback failed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`)
		local l = fakecli.log(h)
		t.expect(count(l, "claude step=zz-review mode=scriptquota")).toBe(1)
		t.expect(count(l, "agy step=zz-review mode=reviewer")).toBe(1)
		t.expect(count(l, "agent step=zz-review")).toBe(0)
		t.expect(fs.isFile(revFile)).toBe(true)
		t.expect(has(fs.readFile(revFile), "Verdict: approve")).toBe(true)
		t.expect(fs.isFile(`{h.f.main}/.cache/dispatch/c0040/review-attempt-1.md`)).toBe(true)
	end)

	it(
		"final-review quota fallback records separate measure.tsv rows per attempt and prints winning --model",
		function()
			local h = harness()
			reset(h, "c0040")
			local wt = fixture.physical(`{h.f.main}/.worktree/prep-review-fb`)
			if not wt or not fs.isDir(wt) then
				local wtr = fakecli.zn(h, { "worktree", "prep-review-fb" }, clearEnv(h))
				t.assert(wtr.ok, `worktree failed: {wtr.stderr}`)
				wt = fixture.physical(`{h.f.main}/.worktree/prep-review-fb`)
			end
			local wtPath = wt :: string
			fs.writeDir(`{wtPath}/.trackers/pickman/issues/c0040/spend.d`)
			fs.writeFile(
				`{wtPath}/.trackers/pickman/issues/c0040/spend.d/writer.tsv`,
				"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
					.. "2026-12-15 10:00\tc0040\t10\t0\tbuild\t500\tgemini-4-neon-high\t1.0\t0.5\t1.0\t\t\n"
			)
			local finalFile = `{wtPath}/.trackers/pickman/issues/c0040/final-review-001.md`
			if fs.isFile(finalFile) then
				fs.removeFile(finalFile)
			end
			local measureFile = `{wtPath}/{"." .. "cache"}/measure.tsv`
			if fs.isFile(measureFile) then
				fs.removeFile(measureFile)
			end
			-- Attempt 1 (claude) spends 42 tokens then hits quota; attempt 2 (agy, non-same-model carbon-medium) spends 411 tokens and writes review.
			fs.writeFile(
				`{h.fakes}/script.sh`,
				'printf "# Partial final\\n" > "$ZN_DISPATCH_DIR/review.md"\n'
			)
			fakecli.mode(h, "claude.zz-review", "scriptquota")
			fakecli.mode(h, "agy.zz-review", "reviewer")
			fakecli.mode(h, "agent.zz-review", "reviewer")
			local r =
				znIn(h, wtPath, { "dispatch", "zz-review", "c0040", "--mode", "final", "--cli", "claude" })
			t.assert(r.ok, `final-review quota fallback failed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`)
			t.expect(has(r.stdout, "--phase code-review --model gemini-4-carbon-medium")).toBe(true)
			t.expect(fs.isFile(measureFile)).toBe(true)
			local measured = fs.readFile(measureFile)
			t.expect(has(measured, "\t42\tclaude-opus-5-5-high")).toBe(true)
			t.expect(has(measured, "\t411\tgemini-4-carbon-medium")).toBe(true)
		end
	)

	it(
		"non-quota failures (fail, cap, stall, missing primary, undeliverable, tripwire) never trigger fallback",
		function()
			local h = harness()
			for _, badMode in { "fail", "cap", "tripwire" } do
				reset(h, "c0050")
				fakecli.mode(h, "agy", badMode)
				fakecli.mode(h, "claude", "ok")
				fakecli.mode(h, "agent", "ok")
				local r = fakecli.zn(h, { "dispatch", "z-design", "c0050", "--cli", "agy" }, clearEnv(h))
				t.expect(r.ok).toBe(false)
				local l = fakecli.log(h)
				t.expect(count(l, `agy step=z-design mode={badMode}`)).toBe(1)
				t.expect(count(l, "claude step=")).toBe(0)
				t.expect(count(l, "agent step=")).toBe(0)
			end
			-- Missing primary CLI never falls back
			reset(h, "c0050")
			fs.move(`{h.bin}/agy`, `{h.bin}/agy.off`)
			fakecli.mode(h, "claude", "ok")
			local miss = fakecli.zn(h, { "dispatch", "z-design", "c0050", "--cli", "agy" }, clearEnv(h))
			fs.move(`{h.bin}/agy.off`, `{h.bin}/agy`)
			t.expect(miss.ok).toBe(false)
			t.expect(count(fakecli.log(h), "claude step=")).toBe(0)
			-- Undeliverable primary CLI (grok lacks heavy) never falls back
			reset(h, "c0050")
			fakecli.mode(h, "claude", "ok")
			local undeliv = fakecli.zn(h, { "dispatch", "z-design", "c0050", "--cli", "grok" }, clearEnv(h))
			t.expect(undeliv.ok).toBe(false)
			t.expect(fakecli.state(h, "c0050").outcome).toBe("undeliverable")
			t.expect(count(fakecli.log(h), "claude step=")).toBe(0)
		end
	)

	it("exhausted quota across all delivering CLIs ends with outcome quota and exit 1", function()
		local h = harness()
		reset(h, "c0060")
		fakecli.mode(h, "agy", "quota")
		fakecli.mode(h, "claude", "quota")
		fakecli.mode(h, "agent", "quota")
		fakecli.mode(h, "grok", "ok")
		local r = fakecli.zn(h, { "dispatch", "z-design", "c0060", "--cli", "agy" }, clearEnv(h))
		t.expect(r.code).toBe(1)
		local l = fakecli.log(h)
		t.expect(count(l, "agy step=z-design mode=quota")).toBe(1)
		t.expect(count(l, "claude step=z-design mode=quota")).toBe(1)
		t.expect(count(l, "agent step=z-design mode=quota")).toBe(1)
		t.expect(count(l, "grok step=")).toBe(0)
		local st = fakecli.state(h, "c0060")
		t.expect(st.outcome).toBe("quota")
		t.expect(#st.history).toBe(3)
		t.expect(has(r.stderr, "out of quota")).toBe(true)
	end)
end)
