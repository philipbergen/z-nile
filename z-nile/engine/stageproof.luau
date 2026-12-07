--!strict
-- Pure parser, canonical non-approval tree hasher, and fail-closed matcher for <raft-dir>/staged.md (f0512).
local serde = require("@lune/serde")

local stageproof = {}

stageproof.FILE = "staged.md"

export type GateMode = "affected" | "promoted"

export type Proof = {
	raft: string,
	main: string,
	tree: string,
	gate: GateMode,
	when: string,
}

local VALID_KEYS: { [string]: boolean } = {
	raft = true,
	main = true,
	tree = true,
	gate = true,
	when = true,
}

local function isLowerHex(s: string, len: number): boolean
	return #s == len and string.match(s, "^[0-9a-f]+$") ~= nil
end

function stageproof.parse(text: string): (Proof?, string?)
	if text == "" then
		return nil, "staged.md is empty"
	end
	local fields: { [string]: string } = {}
	for raw in string.gmatch(text .. "\n", "([^\n]*)\n") do
		local line = (string.gsub(raw, "\r$", ""))
		if line ~= "" then
			local k, v = string.match(line, "^([a-z]+):%s*(.+)$")
			if not k or not v then
				return nil, `staged.md: malformed line: {line}`
			end
			if not VALID_KEYS[k] then
				return nil, `staged.md: unknown key: {k}`
			end
			if fields[k] ~= nil then
				return nil, `staged.md: duplicate key: {k}`
			end
			fields[k] = v
		end
	end
	for k in VALID_KEYS do
		if fields[k] == nil or fields[k] == "" then
			return nil, `staged.md: missing key: {k}`
		end
	end
	if string.match(fields.raft, "^R%d%d%d%d$") == nil then
		return nil, `staged.md: invalid raft id: {fields.raft}`
	end
	if not isLowerHex(fields.main, 40) then
		return nil, `staged.md: invalid main sha: {fields.main}`
	end
	if not isLowerHex(fields.tree, 64) then
		return nil, `staged.md: invalid tree hash: {fields.tree}`
	end
	if fields.gate ~= "affected" and fields.gate ~= "promoted" then
		return nil, `staged.md: invalid gate mode: {fields.gate}`
	end
	if string.match(fields.when, "^%d%d%d%d%-%d%d%-%d%dT%d%d:%d%d:%d%dZ$") == nil then
		return nil, `staged.md: invalid timestamp: {fields.when}`
	end
	return {
		raft = fields.raft,
		main = fields.main,
		tree = fields.tree,
		gate = fields.gate :: GateMode,
		when = fields.when,
	},
		nil
end

function stageproof.render(p: Proof): string
	return `raft: {p.raft}\nmain: {p.main}\ntree: {p.tree}\ngate: {p.gate}\nwhen: {p.when}\n`
end

local function frontRaftOf(doc: string): string?
	local body = string.match(doc, "^%-%-%-\r?\n(.-)\r?\n%-%-%-")
	if not body then
		return nil
	end
	for raw in string.gmatch(body .. "\n", "([^\n]*)\n") do
		local line = (string.gsub(raw, "\r$", ""))
		local val = string.match(line, "^raft:%s*(.-)%s*$")
		if val ~= nil then
			return val
		end
	end
	return nil
end

function stageproof.candidateDocPaths(lsTreeText: string, raftRoot: string): { string }
	if lsTreeText == "" or raftRoot == "" then
		return {}
	end
	local prefix = raftRoot .. "/issues/active/"
	local useNul = string.find(lsTreeText, "\0", 1, true) ~= nil
	local pattern = if useNul then "([^\0]+)" else "([^\n]+)"
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	for raw in string.gmatch(lsTreeText, pattern) do
		local rec = if useNul then raw else (string.gsub(raw, "\r$", ""))
		local path = string.match(rec, "^[0-7]+ %S+ [0-9a-f]+\t(.+)$")
		if path and string.sub(path, 1, #prefix) == prefix then
			local rel = string.sub(path, #prefix + 1)
			local id1, id2 = string.match(rel, "^([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
			if id1 and id1 == id2 and not seen[path] then
				seen[path] = true
				table.insert(out, path)
			end
		end
	end
	table.sort(out)
	return out
end

function stageproof.memberDirsFromDocs(
	docsByPath: { [string]: string },
	raftRoot: string,
	raftId: string
): { string }
	if raftRoot == "" or raftId == "" then
		return {}
	end
	local prefix = raftRoot .. "/issues/active/"
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	for path, doc in docsByPath do
		if doc ~= "" and string.sub(path, 1, #prefix) == prefix then
			local rel = string.sub(path, #prefix + 1)
			local id1, id2 = string.match(rel, "^([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
			if id1 and id1 == id2 and frontRaftOf(doc) == raftId then
				local dir = `{raftRoot}/issues/active/{id1}`
				if not seen[dir] then
					seen[dir] = true
					table.insert(out, dir)
				end
			end
		end
	end
	table.sort(out)
	return out
end

function stageproof.nonApprovalTreeHash(
	lsTreeText: string,
	raftDir: string,
	memberDirs: { string }
): (string?, string?)
	if lsTreeText == "" then
		return nil, "ls-tree output is empty"
	end
	local excluded: { [string]: boolean } = {
		[`{raftDir}/{stageproof.FILE}`] = true,
	}
	for _, dir in memberDirs do
		excluded[`{dir}/approval.md`] = true
		excluded[`{dir}/provenance.md`] = true
	end
	local useNul = string.find(lsTreeText, "\0", 1, true) ~= nil
	local pattern = if useNul then "([^\0]+)" else "([^\n]+)"
	local kept: { string } = {}
	local parsedAny = false
	for raw in string.gmatch(lsTreeText, pattern) do
		local rec = if useNul then raw else (string.gsub(raw, "\r$", ""))
		if rec ~= "" then
			local mode, kind, sha, path = string.match(rec, "^([0-7]+) (%S+) ([0-9a-f]+)\t(.+)$")
			if not mode or not kind or not sha or not path or #sha ~= 40 or path == "" then
				return nil, `malformed ls-tree record: {rec}`
			end
			parsedAny = true
			if not excluded[path] then
				table.insert(kept, rec)
			end
		end
	end
	if not parsedAny then
		return nil, "ls-tree output had no records"
	end
	table.sort(kept)
	return serde.hash("sha256", table.concat(kept, "\n")), nil
end

function stageproof.matches(
	proof: Proof?,
	raftId: string,
	treeHash: string?,
	mainSha: string?,
	requiredGate: GateMode
): boolean
	if proof == nil or treeHash == nil or mainSha == nil then
		return false
	end
	if proof.raft ~= raftId or proof.tree ~= treeHash or proof.main ~= mainSha then
		return false
	end
	return requiredGate == "promoted" or proof.gate == "affected"
end

return stageproof
