--!strict
-- Shared tracker CLI helpers (stamps), split from z-nile/engine/main.luau (c0441).
local claimsLib = require("./claims")
local cliLib = require("./cli")
local fs = require("@lune/fs")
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

-- c0116: remembers a rafting claim (`new raft`, `fold`, `recombine`) in this checkout, so a re-run resumes it and
-- `release` gives back only a claim it finds here.
function stamps.rememberClaim(raftId: string, value: string)
	-- in a host's tracker (f0428) a folder that is a link is refused: a write never goes through one
	local why = claimsLib.remember(
		`{(string.gsub(process.cwd, "/+$", ""))}/{stamps.claimFile(raftId)}`,
		value,
		process.env.ZN_FRONT_DOOR == "1"
	)
	if why then
		cliLib.fail(why)
	end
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
