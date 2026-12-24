--!strict
-- c0547 AC5: Both-form parity spec for all 10 Wave A3 commands (`audit`, `skills`, `doctor`,
-- `model`, `capture`, `stack`, `busy`, `check-design`, `lessons`, `trace`).
-- Reaches zero engine Luau modules. `c0447`'s go-parity ran it under both forms; since the c0524 cutover the
-- fixture's `./zn` is the Go-only launcher, so it runs once, on Go, against the same expected outputs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SELF_MODELS_TOML = table.concat({
	"[clis.claude]",
	'xlight = { model = "claude-haiku-5-5", effort = "low" }',
	'light = { model = "claude-sonnet-5-5", effort = "medium" }',
	'heavy = { model = "claude-opus-5-5", effort = "high" }',
	'ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }',
	"",
	"[clis.grok]",
	'light = { model = "grok-4.7", effort = "high" }',
	"",
	"[clis.agy]",
	'xlight = { model = "gemini-4-hydrogen-medium" }',
	'light = { model = "gemini-4-hydrogen-high" }',
	'heavy = { model = "gemini-4-neon-high" }',
	'ultra = { model = "gemini-4-carbon-high" }',
	"",
	"[activities.idea]",
	"max_tokens = 500000",
	'all = "xlight"',
	"",
	"[activities.idea-challenge]",
	"max_tokens = 500000",
	'all = "light"',
	"",
	"[activities.design]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "heavy"',
	'risky = "heavy"',
	"",
	"[activities.design-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.raft]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.raft-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.code]",
	"max_tokens = 12000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.final-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.approve]",
	"max_tokens = 3000000",
	'all = "heavy"',
	"",
}, "\n")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "lib", "templates" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
end

local function runZn(dir: string, args: { string }, extraEnv: { [string]: string }?): fixture.Result
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	return fixture.exec(dir, "./zn", args, { env = env })
end

local function freshFixtureDir(suffix: string): string
	local home = fixture.physical(".") :: string
	local dir = `{home}/.cache/c0547-parity-cmds/{suffix}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

return t.spec("c0547 AC5 both-form parity across all 10 Wave A3 commands", function(it)
	it(
		"audit, skills (check and write modes), and doctor match expected outputs and exit codes under both forms",
		function()
			local top = checkout()
			local base = freshFixtureDir("group1")
			local repo = `{base}/repo`
			fs.writeDir(repo)
			copyTooling(top, repo)
			process.exec("git", { "init", "-q", "-b", "main", repo })
			fixture.git(repo, { "config", "user.name", "c0547-p1" })
			fixture.git(repo, { "config", "user.email", "c0547-p1@example.invalid" })

			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{repo}/.models.toml`, SELF_MODELS_TOML)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0010`)
			fs.writeDir(`{repo}/.trackers`)
			fs.writeFile(`{repo}/.trackers/next`, "issue 11 a-b-c\nraft 1 d-e-f\n")
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: Good\nslug: good\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010\n"
			)
			fs.writeDir(`{repo}/z-nile/skills/z-demo`)
			fs.writeFile(
				`{repo}/z-nile/skills/z-demo/SKILL.md`,
				"---\nname: z-demo\ndescription: Demo\n---\n\n# Demo\n"
			)
			fs.writeDir(`{repo}/.claude`)
			fs.writeDir(`{repo}/.agents/agents`)
			fs.writeFile(
				`{repo}/.claude/settings.json`,
				'{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"Edit|Write|MultiEdit","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh"}]}],"SessionEnd":[{"hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh"}]}]}}\n'
			)
			fs.writeFile(
				`{repo}/.agents/hooks.json`,
				'{"default":{"PreToolUse":[{"matcher":"run_command","hooks":[{"type":"command","command":"../scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file","hooks":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}]}],"PreInvocation":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}],"Stop":[{"type":"command","command":"../scripts/hooks/session-end.sh"}]}}\n'
			)
			fs.writeFile(
				`{repo}/.agents/agents/verifier.md`,
				"---\nname: verifier\ndescription: Verifier\nsubagent: true\nmainAgent: false\ncommandExecutionPolicy: sandbox\ntools:\n  - read_file\n  - run_command\n---\n\n# Verifier\n"
			)
			fs.writeDir(`{repo}/scripts/hooks`)
			for _, script in { "pre-bash.sh", "post-edit.sh", "session-end.sh" } do
				local p = `{repo}/scripts/hooks/{script}`
				fs.writeFile(p, "#!/usr/bin/env bash\nexit 0\n")
				process.exec("chmod", { "+x", p })
			end
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "seed" })

			-- audit clean & error
			local aud0 = runZn(repo, { "audit" })
			t.expect(aud0.code).toBe(0)
			t.expect(has(aud0.stdout, "audit: 0 errors, 0 warnings")).toBe(true)

			-- skills --check fails before write, write creates links & manifest, second write is idempotent, --check passes
			local skFail = runZn(repo, { "skills", "--check" })
			t.expect(skFail.code).toBe(1)
			local skWrite = runZn(repo, { "skills" })
			t.expect(skWrite.code).toBe(0)
			t.expect(has(skWrite.stdout, "skills: 1 skills linked")).toBe(true)
			t.expect(fs.isFile(`{repo}/.agents/skills.json`)).toBe(true)
			local rl = process.exec("readlink", { `{repo}/.claude/skills/z-demo` })
			t.expect(trim(rl.stdout)).toBe("../../z-nile/skills/z-demo")
			local skIdemp = runZn(repo, { "skills" })
			t.expect(skIdemp.code).toBe(0)
			local skOk = runZn(repo, { "skills", "--check" })
			t.expect(skOk.code).toBe(0)
			t.expect(has(skOk.stdout, "skills: 1 skills, one link each, .agents/skills.json ok")).toBe(true)

			-- doctor --parity passes, --models passes/fails with .cache/ fake CLI, conflicting flags fail
			local docOk = runZn(repo, { "doctor", "--parity" })
			t.expect(docOk.code).toBe(0)
			t.expect(has(docOk.stdout, "doctor: ok (3 checks, 0 warnings)")).toBe(true)
			local docBad = runZn(repo, { "doctor", "--parity", "--models" })
			t.expect(docBad.code).toBe(1)
			local fakeBin = `{base}/fakebin`
			fs.writeDir(fakeBin)
			fs.writeFile(
				`{fakeBin}/agy`,
				"#!/usr/bin/env bash\nprintf 'gemini-4-hydrogen-medium\\tH med\\ngemini-4-hydrogen-high\\tH high\\ngemini-4-neon-high\\tN high\\ngemini-4-carbon-high\\tC high\\n'\n"
			)
			fs.writeFile(`{fakeBin}/grok`, "#!/usr/bin/env bash\nprintf '  - grok-4.7\\n'\n")
			process.exec("chmod", { "+x", `{fakeBin}/agy` })
			process.exec("chmod", { "+x", `{fakeBin}/grok` })
			local origPath = process.env.PATH or "/usr/bin:/bin"
			local docModOk = runZn(repo, { "doctor", "--models" }, { PATH = `{fakeBin}:{origPath}` })
			t.expect(docModOk.code).toBe(0)
			fs.writeFile(`{fakeBin}/grok`, "#!/usr/bin/env bash\nprintf '  - grok-9.9\\n'\n")
			local docModFail = runZn(repo, { "doctor", "--models" }, { PATH = `{fakeBin}:{origPath}` })
			t.expect(docModFail.code).toBe(1)
			-- doctor --models check-run .cache/ physical-binary confinement guard (symlink escaping .cache/ refused before spawn)
			process.exec("rm", { "-f", `{fakeBin}/agy` })
			process.exec("ln", { "-s", "/usr/bin/true", `{fakeBin}/agy` })
			local docModEscape = runZn(repo, { "doctor", "--models" }, { PATH = `{fakeBin}:{origPath}` })
			t.expect(docModEscape.code).toBe(1)
			t.expect(has(docModEscape.stdout, "FAIL models:live:agy")).toBe(true)
			t.expect(
				has(
					docModEscape.stdout,
					"inside a check run only a CLI under this checkout's .cache may start"
				)
			)
				.toBe(true)
			process.exec("rm", { "-f", `{fakeBin}/agy` })
		end
	)

	it("model, capture, and busy match expected outputs and exit codes under both forms", function()
		local top = checkout()
		local base = freshFixtureDir("group2")
		local origin = `{base}/origin.git`
		local repo = `{base}/repo`
		process.exec("git", { "init", "-q", "--bare", origin })
		fs.writeDir(repo)
		copyTooling(top, repo)
		process.exec("git", { "init", "-q", "-b", "main", repo })
		fixture.git(repo, { "config", "user.name", "c0547-p2" })
		fixture.git(repo, { "config", "user.email", "c0547-p2@example.invalid" })
		fixture.git(repo, { "remote", "add", "origin", origin })
		fs.writeFile(
			`{repo}/z-nile/projects.toml`,
			'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
		)
		fs.writeDir(`{repo}/.trackers`)
		fs.writeFile(`{repo}/.trackers/next`, "issue 11 a-b-c\nraft 1 d-e-f\n")
		fs.writeFile(`{repo}/.models.toml`, SELF_MODELS_TOML)
		fixture.git(repo, { "add", "-A" })
		fixture.git(repo, { "commit", "-q", "-m", "seed" })
		fs.writeDir(`{repo}/.trackers/z-nile/issues/c0010`)
		fs.writeFile(
			`{repo}/.trackers/z-nile/issues/c0010/c0010.md`,
			"---\nid: c0010\ntype: chore\ntitle: Cap\nslug: cap\nraft:\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010\n\n## Problem\nFirst capture.\n"
		)
		fixture.git(repo, { "add", "-A" })
		fixture.git(repo, { "commit", "-q", "-m", "tracker: new c0010 cap" })
		fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

		-- model: --can, undeliverable exit 1, unknown activity exit 2
		local mCan = runZn(repo, { "model", "--can", "--cli", "claude" })
		t.expect(mCan.code).toBe(0)
		t.expect(has(mCan.stdout, "design/normal")).toBe(true)
		local mUndel = runZn(repo, { "model", "design-review", "--risk", "risky", "--cli", "grok" })
		t.expect(mUndel.code).toBe(1)
		local mBad = runZn(repo, { "model", "unknown-act", "--cli", "claude" })
		t.expect(mBad.code).toBe(2)

		-- capture
		local cap = runZn(repo, { "capture", "c0010" })
		t.expect(cap.code).toBe(0)
		t.expect(has(cap.stdout, "First capture.")).toBe(true)
		local capErr = runZn(repo, { "capture", "c9999" })
		t.expect(capErr.code).toBe(1)

		-- busy
		local b0 = runZn(repo, { "busy" })
		t.expect(b0.code).toBe(0)
		fixture.git(repo, { "checkout", "-q", "-b", "side-branch" })
		fs.writeFile(`{repo}/.trackers/z-nile/issues/c0010/extra.txt`, "x\n")
		fixture.git(repo, { "add", "-A" })
		fixture.git(repo, { "commit", "-q", "-m", "side edit" })
		fixture.git(repo, { "checkout", "-q", "main" })
		local b1 = runZn(repo, { "busy" })
		t.expect(b1.code).toBe(1)
		t.expect(has(b1.stdout, "branch side-branch changes")).toBe(true)
	end)

	it(
		"stack, check-design, lessons, and trace match expected outputs and exit codes under both forms",
		function()
			local top = checkout()
			local base = freshFixtureDir("group3")
			local origin = `{base}/origin.git`
			local repo = `{base}/repo`
			process.exec("git", { "init", "-q", "--bare", origin })
			fs.writeDir(repo)
			copyTooling(top, repo)
			process.exec("git", { "init", "-q", "-b", "main", repo })
			fixture.git(repo, { "config", "user.name", "c0547-p3" })
			fixture.git(repo, { "config", "user.email", "c0547-p3@example.invalid" })
			fixture.git(repo, { "remote", "add", "origin", origin })
			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeDir(`{repo}/.trackers`)
			fs.writeFile(`{repo}/.trackers/next`, "issue 12 a-b-c\nraft 2 d-e-f\n")
			fs.writeDir(`{repo}/z-nile/skills/z-design/lessons`)
			fs.writeFile(
				`{repo}/z-nile/skills/z-design/SKILL.md`,
				"---\nname: z-design\ndescription: Design\n---\n\n# Design\n"
			)
			fs.writeFile(`{repo}/z-nile/skills/graduated.tsv`, "")
			fs.writeFile(`{repo}/z-nile/skills/legacy-lessons.txt`, "z-design/sample-rule\n")
			fs.writeFile(
				`{repo}/z-nile/skills/z-design/lessons/sample-rule.md`,
				"---\ntitle: Sample rule\nwhen: design\ntags: [guard]\ncheck: Does sample rule hold?\n---\n\nBody.\n"
			)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0010/acceptance`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: Demo layer\nslug: demo-layer\nraft: R0001\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# c0010: Demo layer\n\n## Problem\n- Must pass.\n\n## Solution\n- Pass it.\n\n## Design\nDetails.\n\n## Unknowns & experiments\n- E1 (read): read repo.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- acceptance/demo.spec.luau :: works -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: works\n\n## Steelman\nSimpler: none simpler.\n"
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/check.sh`,
				'#!/usr/bin/env bash\ncheck "AC1: works" true\nfinish\n'
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau`,
				'--!strict\nit("works", function() end)\n'
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/design-review-001.md`,
				"# Review 001: c0010 (design mode)\n\n### F1 [low] Minor wording.\nErred: z-design\nUpstream: none\n\nVerdict: approve\n"
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/harvest.md`,
				"- design-review-001 F1 (erred z-design): z-design/sample-rule\n"
			)
			fs.writeDir(`{repo}/.trackers/z-nile/rafts/active/R0001`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/rafts/active/R0001/R0001.md`,
				"---\nid: R0001\ntype: chore\ntitle: Demo raft\nslug: demo-raft\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# R0001: Demo raft\n\n## Order & dependencies\n1. c0010\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "tracker: new c0010 demo-layer" })
			fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

			-- stack missing then finished
			local s0 = runZn(repo, { "stack", "R0001" })
			t.expect(s0.code).toBe(0)
			t.expect(has(s0.stdout, "1 R0001/1/c0010 c0010 missing -")).toBe(true)

			fixture.git(repo, { "checkout", "-q", "-b", "R0001/1/c0010" })
			fs.writeFile(`{repo}/z-nile/file.txt`, "x\n")
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0010/results.txt`,
				".trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau\n\tworks\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "c0010: Demo layer" })
			local finishSha = fixture.git(repo, { "rev-parse", "HEAD" })
			fixture.git(repo, { "push", "-q", "origin", "R0001/1/c0010" })
			local s1 = runZn(repo, { "stack", "R0001" })
			t.expect(s1.code).toBe(0)
			t.expect(has(s1.stdout, "finished")).toBe(true)

			-- check-design
			local cd0 = runZn(repo, { "check-design", "c0010" })
			t.expect(cd0.code).toBe(0)
			local cdErr = runZn(repo, { "check-design" })
			t.expect(cdErr.code).toBe(1)

			-- lessons
			local l0 = runZn(repo, { "lessons", "--check" })
			t.expect(l0.code).toBe(0)
			t.expect(has(l0.stdout, "lessons: 1 lessons, 1 harvest entries, ok")).toBe(true)
			local lErr = runZn(repo, { "lessons", "--check", "--tags" })
			t.expect(lErr.code).toBe(2)

			-- trace: skeleton, --check fail before trace.md, --check pass after trace.md
			local tr0 = runZn(repo, { "trace", "R0001" })
			t.expect(tr0.code).toBe(0)
			t.expect(has(tr0.stdout, "c0010:AC1")).toBe(true)
			local tr1 = runZn(repo, { "trace", "R0001", "--check" })
			t.expect(tr1.code).toBe(1)
			local traceDoc = table.concat({
				"# Trace: R0001",
				"",
				`Commit: {finishSha}`,
				"",
				"## Claims",
				"",
				"| claim | design | test | code |",
				"|---|---|---|---|",
				"| c0010:P1: Must pass. | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/file.txt:1 |",
				"| c0010:S1: Pass it. | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/file.txt:1 |",
				"| c0010:AC1: works | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/file.txt:1 |",
				"",
				"## Source files",
				"",
				"| file | claims |",
				"|---|---|",
				"| z-nile/file.txt | c0010:P1, c0010:S1, c0010:AC1 |",
				"",
			}, "\n")
			fs.writeFile(`{repo}/.trackers/z-nile/rafts/active/R0001/trace.md`, traceDoc)
			fixture.git(repo, { "add", ".trackers/z-nile/rafts/active/R0001/trace.md" })
			fixture.git(repo, { "commit", "-q", "-m", "R0001: trace" })
			fixture.git(repo, { "push", "-q", "origin", "R0001/1/c0010" })
			local tr2 = runZn(repo, { "trace", "R0001", "--check" })
			t.expect(tr2.code).toBe(0)
			t.expect(has(tr2.stdout, "ok: R0001")).toBe(true)
		end
	)
end)
