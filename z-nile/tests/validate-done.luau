--!strict
-- The rules of `./zn done`'s tree check whose owners are the test harness's own modules (c0524 G9, G22): the
-- repository fence (./lib/fencerules), the .cache folders specs may share (./lib/cachepaths) and a Luau file's requires
-- (./lib/graph). The check itself is Go (deliveryutil.ValidateDoneTree; owner ruling on R0319 final-review-001 F6): Go
-- reads the tree's files and hands this CLI their texts, and it asks these rules of their owners in the tree being
-- checked, never of a copy parsed from their text (R0310 final-review-001 F3, F5). This CLI opens no tracker file.
--   lune run z-nile/tests/validate-done --json <path>
-- <path> holds { root, roots, files = { { path, text, fence, requires } } } (Go proofcache.DoneRuleInput). Exit 0 with
-- one JSON object on stdout, { files = { { fence, unresolved, dynamic } }, sharedCacheDirs }, one verdict per file in
-- the order given; exit 2 on a usage error.
local cachepaths = require("./lib/cachepaths")
local fencerules = require("./lib/fencerules")
local fs = require("@lune/fs")
local graph = require("./lib/graph")
local process = require("@lune/process")
local serde = require("@lune/serde")
local stdio = require("@lune/stdio")

type RuleFile = { path: string, text: string, fence: boolean?, requires: boolean? }
type RuleInput = { root: string, roots: { string }?, files: { RuleFile }? }

local USAGE = "usage:\n  lune run z-nile/tests/validate-done --json <path>"

local function failUsage(msg: string): never
	stdio.ewrite(`validate-done: {msg}\n{USAGE}\n`)
	return process.exit(2)
end

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end

local jsonPath: string? = nil
local i = 1
for _ = 1, #args do
	if i > #args then
		break
	end
	local a = args[i]
	if a == "--json" then
		if args[i + 1] == nil then
			failUsage("missing value for --json")
		end
		jsonPath = args[i + 1]
		i += 2
	else
		failUsage(`unknown flag {a}`)
	end
end
if jsonPath == nil or jsonPath == "" or not fs.isFile(jsonPath :: string) then
	failUsage("validate-done requires existing --json <path>")
end
local okDec, payload = pcall(serde.decode, "json" :: "json", fs.readFile(jsonPath :: string))
if not okDec or type(payload) ~= "table" or type(payload.root) ~= "string" or payload.root == "" then
	failUsage("validate-done --json is not a valid rule input")
end

local input = payload :: RuleInput
local roots: { string } = input.roots or {}
local files: { RuleFile } = input.files or {}
local exemptSet = fencerules.exemptSet(roots)
local verdicts: { any } = {}
for _, f in files do
	local fence = if f.fence then fencerules.problemsIn(f.path, f.text, exemptSet) else {}
	local unresolved: { string } = {}
	local dynamic = false
	if f.requires then
		local _, u, d =
			graph.requiresOf(if input.root == "." then f.path else `{input.root}/{f.path}`, f.text)
		unresolved, dynamic = u, d
	end
	table.insert(verdicts, { fence = fence, unresolved = unresolved, dynamic = dynamic })
end
local shared: { string } = {}
for dir in cachepaths.SHARED_BY_DESIGN do
	table.insert(shared, dir)
end
table.sort(shared)
stdio.write(serde.encode("json" :: "json", { files = verdicts, sharedCacheDirs = shared }) .. "\n")
