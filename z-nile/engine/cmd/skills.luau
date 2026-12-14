--!strict
-- Tracker CLI command `skills`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local skillsLib = require("../skills")

-- `skills [--check]` (c0115): one relative link in .claude/skills per skill folder. --check only reads (the gate
-- runs it); without it the links are written, so it refuses in the main checkout like every other writer.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--check" then
			cliLib.fail(`usage: ./zn skills [--check] (unknown option {k})`)
		end
	end
	if #pos > 0 then
		cliLib.fail("usage: ./zn skills [--check]")
	end
	if opts["--check"] then
		local count, planProblems, parityProblems = skillsLib.checkRoot(".")
		if #planProblems > 0 then
			cliLib.fail(table.concat(planProblems, "\n"))
		end
		if #parityProblems > 0 then
			cliLib.fail(
				table.concat(parityProblems, "\n") .. "\nrun ./zn skills in a worktree to fix the links"
			)
		end
		print(`skills: {count} skills, one link each, .agents/skills.json ok`)
		return
	end
	local found, present = skillsLib.load(".")
	local list, problems = skillsLib.plan(found)
	if #problems > 0 then
		cliLib.fail(table.concat(problems, "\n"))
	end
	gitroot.refuseInMainCheckout("skills")
	-- a linked .claude/.agents or directory at .agents/skills.json refuses before modifying anything
	local parents = skillsLib.linkedParents(".")
	if #parents > 0 then
		cliLib.fail(table.concat(parents, "\n"))
	end
	local _, manifestErr = skillsLib.readAgentsManifest(".")
	if manifestErr ~= nil then
		cliLib.fail(manifestErr)
	end
	local done, refused = skillsLib.apply(".", list, present)
	if #refused > 0 then
		cliLib.fail(table.concat(refused, "\n"))
	end
	local folders: { skillsLib.Folder } = {}
	for _, f in found do
		table.insert(folders, f.folder)
	end
	local agentsDone, agentsRefused = skillsLib.applyAgents(".", folders)
	if #agentsRefused > 0 then
		cliLib.fail(table.concat(agentsRefused, "\n"))
	end
	for _, line in done do
		print(line)
	end
	for _, line in agentsDone do
		print(line)
	end
	print(`skills: {#list} skills linked`)
end
