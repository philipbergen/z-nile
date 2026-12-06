--!strict
-- f0526 AC1-AC4: Progress display protocol across z-skills, .agents/hooks.json wiring,
-- scripts/hooks/post-steps.sh, z-nile/scripts/agy-status.sh, and SETUP.md documentation.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HOME = fixture.physical(".") :: string
local DIR = `{HOME}/.cache/f0526-skills-hooks`

local INTERACTIVE_SKILLS = {
	"z-work",
	"z-code",
	"zz-execute",
	"z-design",
	"z-raft",
	"z-idea",
	"z-ready",
	"z-stop",
	"z-approve",
}

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function body(text: string, heading: string): string
	local a, b = string.find(text, "\n" .. heading .. "\n", 1, true)
	t.assert(a ~= nil, `missing heading {heading}`)
	local nxt = string.find(text, "\n## ", b :: number, true)
	return string.sub(text, (b :: number) + 1, if nxt then nxt - 1 else #text)
end

local function setupFixture(): (string, string, string)
	if fs.isDir(DIR) then
		fs.removeDir(DIR)
	end
	local repo = `{DIR}/repo`
	local nonrepo = `{DIR}/nonrepo`
	fs.writeDir(repo)
	fs.writeDir(nonrepo)
	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	fixture.git(repo, { "config", "user.name", "f0526" })
	fixture.git(repo, { "config", "user.email", "f0526@example.invalid" })
	local log = `{DIR}/znlive-calls.log`
	fs.writeDir(`{repo}/.cache/bin`)
	local fake = "#!/usr/bin/env bash\n"
		.. "set -euo pipefail\n"
		.. 'printf "%s\\n" "$*" >> "'
		.. log
		.. '"\n'
		.. 'if [[ "${1:-}" == "term" ]]; then\n'
		.. '  mode="statusline"\n'
		.. "  shift\n"
		.. "  while (( $# > 0 )); do\n"
		.. '    case "$1" in\n'
		.. '      --mode) mode="${2:-statusline}"; shift 2 ;;\n'
		.. '      --mode=*) mode="${1#--mode=}"; shift ;;\n'
		.. "      *) shift ;;\n"
		.. "    esac\n"
		.. "  done\n"
		.. "  cat >/dev/null\n"
		.. '  printf "FAKE-TERM %s\\n" "$mode"\n'
		.. "  exit 0\n"
		.. "fi\n"
		.. "printf '{\"ok\":true}\\n'\n"
	fs.writeFile(`{repo}/.cache/bin/znlive`, fake)
	process.exec("chmod", { "+x", `{repo}/.cache/bin/znlive` })
	return repo, nonrepo, log
end

return t.spec("f0526: skills Progress display, post-steps hook, and agy-status wrapper", function(it)
	it(
		"zz-rules defines Progress display and interactive skills reference it without bloating aliases",
		function()
			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			local sec = body(rules, "## Progress display")
			for _, phrase in
				{
					"update_steps",
					"in_progress",
					"failed",
					"pending",
					"Status",
					"Completed",
					"Working on",
					"Next",
					"ZN_DISPATCH=1",
					"zz-review",
				}
			do
				t.assert(has(sec, phrase), `zz-rules ## Progress display missing: {phrase}`)
			end
			-- Ensure ## Progress display appears before ## Lessons so c0457's Lessons section stays intact.
			local pIdx = string.find(rules, "\n## Progress display\n", 1, true)
			local lIdx = string.find(rules, "\n## Lessons\n", 1, true)
			t.assert(
				pIdx ~= nil and lIdx ~= nil and (pIdx :: number) < (lIdx :: number),
				"Progress display must precede Lessons"
			)

			for _, name in INTERACTIVE_SKILLS do
				local text = fs.readFile(`{TOP}/z-nile/skills/{name}/SKILL.md`)
				local ptr = body(text, "## Progress display")
				t.assert(
					has(
						ptr,
						"Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
					),
					`{name} missing Progress display pointer`
				)
			end

			local prompt = fs.readFile(`{TOP}/z-nile/templates/prompt.md`)
			t.assert(has(prompt, "## Progress display"), "prompt.md missing Progress display reference")

			for _, alias in { "z-ticket", "z-run" } do
				local text = fs.readFile(`{TOP}/z-nile/skills/{alias}/SKILL.md`)
				t.expect(select(2, string.gsub(text, "\n", "\n")) < 12).toBe(true)
				t.expect((string.find(text, "\n## ", 1, true))).toBe(nil)
			end
		end
	)

	it(
		".agents/hooks.json wires update_steps to post-steps.sh and SETUP.md documents agy-status.sh",
		function()
			local cfg = serde.decode("json", fs.readFile(`{TOP}/.agents/hooks.json`)) :: { [string]: any }
			local found = false
			for _, entry in cfg do
				if
					type(entry) == "table"
					and entry.enabled ~= false
					and type(entry.PostToolUse) == "table"
				then
					for _, group in entry.PostToolUse do
						if
							type(group) == "table"
							and group.matcher == "update_steps"
							and type(group.hooks) == "table"
						then
							for _, h in group.hooks do
								if type(h) == "table" and h.command == "../scripts/hooks/post-steps.sh" then
									found = true
								end
							end
						end
					end
				end
			end
			t.assert(
				found,
				".agents/hooks.json missing PostToolUse update_steps -> ../scripts/hooks/post-steps.sh"
			)
			t.expect(fs.isFile(`{TOP}/scripts/hooks/post-steps.sh`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/scripts/agy-status.sh`)).toBe(true)
			t.expect(process.exec("test", { "-x", `{TOP}/scripts/hooks/post-steps.sh` }).ok).toBe(true)
			t.expect(process.exec("test", { "-x", `{TOP}/z-nile/scripts/agy-status.sh` }).ok).toBe(true)

			local setup = fs.readFile(`{TOP}/SETUP.md`)
			t.assert(has(setup, "z-nile/scripts/agy-status.sh"), "SETUP.md missing agy-status.sh")
			t.assert(has(setup, "statusLine"), "SETUP.md missing statusLine config")
			t.assert(has(setup, '"title"'), "SETUP.md missing title config")
		end
	)

	it(
		"post-steps.sh forwards valid update_steps payloads and skips hostile or fenced calls safely",
		function()
			local repo, _, log = setupFixture()
			local hook = `{TOP}/scripts/hooks/post-steps.sh`
			local payload = serde.encode("json", {
				hookEventName = "PostToolUse",
				conversationId = "conv-f0526-1",
				cwd = repo,
				toolCall = {
					name = "update_steps",
					args = {
						steps = {
							{ title = "Claim R0243", status = "done" },
							{ title = "Implement f0526", status = "in_progress" },
							{ title = "Run final review", status = "pending" },
						},
					},
				},
			})
			local cleanEnv = {
				ZN_LIVE = "",
				ZN_LIVE_BIN = `{repo}/.cache/bin/znlive`,
				PICKMAN_FENCE_SPECS = "",
				PICKMAN_TEST_FENCE = "",
				ZN_BOUNDED_DEADLINE = "",
			}
			local okRes = fixture.exec(repo, "bash", { hook }, { env = cleanEnv, stdin = payload })
			t.expect(okRes.code).toBe(0)
			t.expect(trim(okRes.stdout)).toBe("{}")
			t.assert(fs.isFile(log), "expected fake znlive to be called")
			local logged = fs.readFile(log)
			t.assert(has(logged, "progress"), `missing progress op in: {logged}`)
			t.assert(has(logged, "--session conv-f0526-1"), `missing --session in: {logged}`)
			t.assert(has(logged, "--done Claim R0243"), `missing --done in: {logged}`)
			t.assert(has(logged, "--now Implement f0526"), `missing --now in: {logged}`)
			t.assert(has(logged, "--next Run final review"), `missing --next in: {logged}`)
			t.assert(has(logged, "--status working"), `missing --status in: {logged}`)
			t.assert(has(logged, "--done-count 1"), `missing --done-count in: {logged}`)
			t.assert(has(logged, "--total 3"), `missing --total in: {logged}`)

			-- Hostile conversationId, ZN_LIVE=off, and spec fence must skip znlive and still exit 0 with {}.
			fs.removeFile(log)
			local badPayload = serde.encode("json", {
				hookEventName = "PostToolUse",
				conversationId = "../evil",
				cwd = repo,
				toolCall = { args = { steps = { { title = "Bad", status = "in_progress" } } } },
			})
			local r1 = fixture.exec(repo, "bash", { hook }, { env = cleanEnv, stdin = badPayload })
			t.expect(r1.code).toBe(0)
			t.expect(trim(r1.stdout)).toBe("{}")
			t.expect(fs.isFile(log)).toBe(false)

			local offEnv = table.clone(cleanEnv)
			offEnv.ZN_LIVE = "off"
			local r2 = fixture.exec(repo, "bash", { hook }, { env = offEnv, stdin = payload })
			t.expect(r2.code).toBe(0)
			t.expect(trim(r2.stdout)).toBe("{}")
			t.expect(fs.isFile(log)).toBe(false)

			local fencedEnv = table.clone(cleanEnv)
			fencedEnv.PICKMAN_FENCE_SPECS = "1"
			local r3 = fixture.exec(repo, "bash", { hook }, { env = fencedEnv, stdin = payload })
			t.expect(r3.code).toBe(0)
			t.expect(trim(r3.stdout)).toBe("{}")
			t.expect(fs.isFile(log)).toBe(false)
		end
	)

	it("agy-status.sh delegates to znlive term when present and falls back cleanly with exit 0", function()
		local repo, nonrepo, log = setupFixture()
		local script = `{TOP}/z-nile/scripts/agy-status.sh`
		local payload = serde.encode("json", {
			conversation_id = "conv-f0526-2",
			agent_state = "working",
			workspace = { current_dir = repo },
		})
		local env = { ZN_LIVE = "", ZN_LIVE_BIN = "" }
		local rTitle = fixture.exec(repo, "bash", { script, "title" }, { env = env, stdin = payload })
		t.expect(rTitle.code).toBe(0)
		t.expect(trim(rTitle.stdout)).toBe("FAKE-TERM title")

		local rBar = fixture.exec(repo, "bash", { script, "statusline" }, { env = env, stdin = payload })
		t.expect(rBar.code).toBe(0)
		t.expect(trim(rBar.stdout)).toBe("FAKE-TERM statusline")
		t.assert(has(fs.readFile(log), "term --mode title"), "expected znlive term --mode title call")

		-- Missing binary or non-repo directory still exits 0 with one-line fallback.
		fs.removeFile(`{repo}/.cache/bin/znlive`)
		local fbTitle = fixture.exec(repo, "bash", { script, "title" }, { env = env, stdin = payload })
		t.expect(fbTitle.code).toBe(0)
		t.assert(
			has(trim(fbTitle.stdout), "repo") and has(trim(fbTitle.stdout), "working"),
			`bad title fallback: {fbTitle.stdout}`
		)

		local nonPayload = serde.encode("json", {
			conversation_id = "conv-f0526-3",
			agent_state = "idle",
			workspace = { current_dir = nonrepo },
		})
		local fbNon = process.exec(
			"bash",
			{ script, "statusline" },
			{ cwd = nonrepo, env = env, stdin = nonPayload }
		)
		t.expect(fbNon.code).toBe(0)
		t.assert(
			has(trim(fbNon.stdout), "nonrepo") and has(trim(fbNon.stdout), "idle"),
			`bad nonrepo fallback: {fbNon.stdout}`
		)
	end)
end)
