--!strict
-- Shared tracker CLI helpers (stamps), split from z-nile/engine/main.luau (c0441).
local claimsLib = require("./claims")
local cliLib = require("./cli")
local fs = require("@lune/fs")
local heartbeat = require("./heartbeat")
local process = require("@lune/process")
local sh = require("../lib/sh")
local statusLib = require("./status")

local stamps = {}

stamps.RETIRED = "retired" -- <root>/rafts/retired/<R-id>: rafts recombine retired (c0116)

-- Real entropy, folded into 31 bits: Lune's math.randomseed saturates larger seeds, so seeding with
-- os.time() plus os.clock() (seconds since boot) gave every process the same stamp.
function stamps.entropy(): number
	local r = sh.run("od", { "-An", "-N4", "-tu4", "/dev/urandom" })
	local n = tonumber(sh.trim(r.stdout))
	if r.ok and n then
		return n % 2147483647
	end
	return (os.time() * 31 + math.floor((os.clock() % 1) * 1e6)) % 2147483647
end

local seeded = false

function stamps.stamp(state: string): string
	if not seeded then
		math.randomseed(stamps.entropy())
		seeded = true
	end
	return statusLib.stamp(state, function(n: number): number
		return math.random(1, n)
	end)
end

function stamps.phrase(): string
	return (string.match(stamps.stamp("new"), "^%a+%-(.+)$")) :: string
end

function stamps.claimFile(raftId: string): string
	return `.cache/tracker-claim-{raftId}`
end

-- c0274: the stamp of the claim THIS checkout works under, one file per item (a file of its own: tracker-claim-<id>
-- keeps c0116's meaning, "this checkout owns the rafting claim"). Written by every claim publish and by an adoption in
-- a worktree (never in the main checkout, which holds no work), read by the beat, the carried `prepared` and `done`
-- to tell an old owner it lost the claim. It is dropped only by a claim-ending command run in this checkout, never by
-- the observation that triggers a refusal (dropping it would let the old owner's next move through).
function stamps.stampFile(id: string): string
	return `.cache/tracker-stamp-{id}`
end

local function writeMemory(file: string, value: string)
	-- in a host's tracker (f0428) a folder that is a link is refused: a write never goes through one
	local why = claimsLib.remember(
		`{(string.gsub(process.cwd, "/+$", ""))}/{file}`,
		value,
		process.env.ZN_FRONT_DOOR == "1"
	)
	if why then
		cliLib.fail(why)
	end
	-- c0277: a taker who starts in a numbered copy marks it fresh; holding claim memory ends that
	if fs.isFile(heartbeat.FRESH) then
		fs.removeFile(heartbeat.FRESH)
	end
end

function stamps.rememberStamp(id: string, value: string)
	writeMemory(stamps.stampFile(id), value)
end

-- stampMemory falls back to the c0116 claim file, so ending the memory removes both
function stamps.dropStamp(id: string)
	for _, file in { stamps.stampFile(id), stamps.claimFile(id) } do
		if fs.isFile(file) then
			fs.removeFile(file)
		end
	end
end

-- The stamp this checkout remembers for `id`, "" for none. A checkout that claimed before this existed holds only
-- tracker-claim-<id> (the same stamp for the claims it made), which is read when the stamp file is absent.
-- `dir`: another checkout's folder (c0275: the dispatcher reads its step worktree's memory)
function stamps.stampMemory(id: string, dir: string?): string
	local base = if dir then `{dir}/` else ""
	for _, name in { stamps.stampFile(id), stamps.claimFile(id) } do
		local file = base .. name
		if fs.isFile(file) then
			return sh.trim(fs.readFile(file))
		end
	end
	return ""
end

-- c0116: remembers a rafting claim (`new raft`, `fold`, `recombine`) in this checkout, so a re-run resumes it and
-- `release` gives back only a claim it finds here.
function stamps.rememberClaim(raftId: string, value: string)
	writeMemory(stamps.claimFile(raftId), value)
	stamps.rememberStamp(raftId, value)
end

-- The claim this checkout remembers for an item (a raft, or an issue z-design claimed here), or "".
function stamps.rememberedClaim(raftId: string): string
	return if fs.isFile(stamps.claimFile(raftId)) then sh.trim(fs.readFile(stamps.claimFile(raftId))) else ""
end

-- c0116 (review 001 F2): where `recombine` keeps a retired raft's folder: beside the backlog, never a lifecycle folder.
function stamps.retiredDir(root: string, raftId: string): string
	return `{root}/rafts/{stamps.RETIRED}/{raftId}`
end

return stamps
