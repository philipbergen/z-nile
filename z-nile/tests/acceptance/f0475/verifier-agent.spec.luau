--!strict
-- f0475 AC3: `.agents/agents/verifier.md` defines a read-only sandboxed verification subagent restricted to
-- inspection tools (including `read_file`) and sandboxed command execution via a YAML block-list `tools:`,
-- requiring `mainAgent: false`, zero mutating tools, and zero unknown frontmatter keys.
local doctor = require("@znile/engine/doctor")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function joined(list: { string }): string
	return table.concat(list, "\n")
end

local VALID = [[---
name: verifier
description: Read-only sandboxed verification subagent.
subagent: true
mainAgent: false
model: inherit
commandExecutionPolicy: sandbox
tools:
  - read_file
  - view_file
  - list_dir
  - find_by_name
  - grep_search
  - run_command
---

# Verifier
Verify changes without modifying repository files.
]]

return t.spec("f0475 read-only sandboxed verifier subagent", function(it)
	it("checkVerifier accepts valid read-only sandboxed verifier and refuses violations", function()
		t.expect(doctor.checkVerifier(VALID)).toEqual({})
		t.expect(has(joined(doctor.checkVerifier(nil)), "missing")).toBe(true)
		t.expect(has(joined(doctor.checkVerifier("# no frontmatter\n")), "frontmatter")).toBe(true)

		-- inline scalar CSV `tools:` is refused because agy YAML unmarshaling requires []string (F4)
		local csvTools = string.gsub(
			VALID,
			"tools:\n  %- read_file\n  %- view_file\n  %- list_dir\n  %- find_by_name\n  %- grep_search\n  %- run_command",
			"tools: read_file, view_file, run_command"
		)
		t.expect(has(joined(doctor.checkVerifier(csvTools)), "tools")).toBe(true)

		-- non-sandbox commandExecutionPolicy is refused
		local autoPolicy =
			string.gsub(VALID, "commandExecutionPolicy: sandbox", "commandExecutionPolicy: auto")
		t.expect(has(joined(doctor.checkVerifier(autoPolicy)), "sandbox")).toBe(true)

		-- subagent: false is refused
		local notSub = string.gsub(VALID, "subagent: true", "subagent: false")
		t.expect(has(joined(doctor.checkVerifier(notSub)), "subagent")).toBe(true)

		-- missing mainAgent or mainAgent: true is refused (F11a)
		local noMain = string.gsub(VALID, "mainAgent: false\n", "")
		t.expect(has(joined(doctor.checkVerifier(noMain)), "mainAgent")).toBe(true)
		local trueMain = string.gsub(VALID, "mainAgent: false", "mainAgent: true")
		t.expect(has(joined(doctor.checkVerifier(trueMain)), "mainAgent")).toBe(true)

		-- unknown frontmatter keys (such as mcpServers or inheritMcp) are refused fail-closed (F11a)
		local withMcp = string.gsub(VALID, "model: inherit\n", "model: inherit\nmcpServers: [write]\n")
		t.expect(has(joined(doctor.checkVerifier(withMcp)), "mcpServers")).toBe(true)
		local withInherit = string.gsub(VALID, "model: inherit\n", "model: inherit\ninheritMcp: true\n")
		t.expect(has(joined(doctor.checkVerifier(withInherit)), "inheritMcp")).toBe(true)

		-- mutating tools are refused by name
		for _, tool in
			{
				"write_to_file",
				"replace_file_content",
				"multi_replace_file_content",
				"write_file",
				"edit_file",
				"define_subagent",
			}
		do
			local mut = string.gsub(VALID, "  %- run_command", `  - run_command\n  - {tool}`)
			local probs = doctor.checkVerifier(mut)
			t.expect(#probs > 0).toBe(true)
			t.expect(has(joined(probs), tool)).toBe(true)
		end

		-- missing run_command or missing inspection tool is refused
		local noRun = string.gsub(VALID, "  %- run_command\n", "")
		t.expect(has(joined(doctor.checkVerifier(noRun)), "run_command")).toBe(true)
		local onlyRun = string.gsub(
			VALID,
			"tools:\n  %- read_file\n  %- view_file\n  %- list_dir\n  %- find_by_name\n  %- grep_search\n  %- run_command",
			"tools:\n  - run_command"
		)
		t.expect(#doctor.checkVerifier(onlyRun) > 0).toBe(true)
	end)

	it("real checkout .agents/agents/verifier.md is read-only and sandboxed", function()
		local path = `{TOP}/.agents/agents/verifier.md`
		t.expect(fs.isFile(path)).toBe(true)
		local text = fs.readFile(path)
		t.expect(doctor.checkVerifier(text)).toEqual({})
		t.expect(has(text, "name: verifier")).toBe(true)
		t.expect(has(text, "subagent: true")).toBe(true)
		t.expect(has(text, "mainAgent: false")).toBe(true)
		t.expect(has(text, "commandExecutionPolicy: sandbox")).toBe(true)
		t.expect(has(text, "  - read_file")).toBe(true)
		t.expect(has(text, "  - run_command")).toBe(true)
		for _, forbidden in
			{
				"write_to_file",
				"replace_file_content",
				"multi_replace_file_content",
				"write_file",
				"edit_file",
			}
		do
			t.expect(has(text, `- {forbidden}`)).toBe(false)
		end
	end)
end)
