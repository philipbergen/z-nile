--!strict
-- f0484 AC3: milestone comments ("started", "choice needed", "pull request opened", "done") post once to eligible
-- labeled/foldered remote sources, skip unbridged/local/unmatched sources, record bridge-ledger.tsv (owed/posted),
-- never block on post failures, retry oldest-first, and surface owed comments in `./zn status` including done tickets.
local approval = require("@znile/engine/approval")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local serde = require("@lune/serde")
local store = require("@znile/engine/store")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function issueDoc(id: string, raft: string, origin: string?): string
	local origLine = if origin then `origin: {origin}\n` else ""
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Issue {id}`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"created: 2026-11-29",
		`{origLine}status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		`Problem for {id}.`,
		"",
		"## Solution",
		`Solution for {id}.`,
		"",
		"## Design",
		`Design for {id}.`,
		"",
		"## Acceptance criteria",
		`- AC1: {id} works`,
		"",
		"## Test plan",
		"- ok",
		"",
	}, "\n")
end

local function raftDoc(id: string, slug: string, issues: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {slug}`,
		`slug: {slug}`,
		"single: true",
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-11-29",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Order & dependencies",
		issues,
		"",
	}, "\n")
end

type PostedComment = { kind: string, target: string, body: string }

local function startMilestoneServer(): (number, { PostedComment }, { failPost: boolean }, () -> ())
	local posted: { PostedComment } = {}
	local state = { failPost = false }
	for _ = 1, 25 do
		local port = math.random(35000, 59000)
		local ok, handle = pcall(net.serve, port, function(req: any): any
			if req.path == "/linear/graphql" then
				local body = serde.decode("json", req.body or "{}")
				local query = tostring(body.query or "")
				if string.find(query, "commentCreate", 1, true) then
					if state.failPost then
						return { status = 500, body = "linear outage" }
					end
					local vars = body.variables or {}
					local cbody = tostring(vars.body or (vars.input and vars.input.body) or "")
					local cid = tostring(vars.issueId or (vars.input and vars.input.issueId) or "ENG-10")
					table.insert(posted, { kind = "linear", target = cid, body = cbody })
					return {
						status = 200,
						headers = { ["Content-Type"] = "application/json" },
						body = serde.encode("json", {
							data = { commentCreate = { success = true, comment = { id = "cm-1" } } },
						}),
					}
				end
				-- Issue metadata lookup by key
				local key = "ENG-10"
				if string.find(req.body or "", "ENG-99", 1, true) then
					key = "ENG-99"
				elseif string.find(req.body or "", "ENG-20", 1, true) then
					key = "ENG-20"
				end
				local labels = if key == "ENG-99" then { { name = "unrelated" } } else { { name = "zn" } }
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						data = {
							issue = {
								id = `uuid-{key}`,
								identifier = key,
								title = `Linear {key}`,
								description = "Body",
								labels = { nodes = labels },
								team = { key = "ENG" },
							},
						},
					}),
				}
			elseif req.path == "/notion/v1/pages/01234567-89ab-cdef-0123-456789abcdef" then
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						id = "01234567-89ab-cdef-0123-456789abcdef",
						parent = { type = "database_id", database_id = "db-sync" },
						properties = { Name = { type = "title", title = { { plain_text = "Notion Sync" } } } },
					}),
				}
			elseif req.path == "/notion/v1/comments" and req.method == "POST" then
				if state.failPost then
					return { status = 500, body = "notion outage" }
				end
				local payload = serde.decode("json", req.body or "{}")
				local text = ""
				for _, rt in (payload.rich_text or {}) do
					text ..= tostring((rt.text and rt.text.content) or rt.plain_text or "")
				end
				table.insert(posted, { kind = "notion", target = "notion-page", body = text })
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = '{"id":"nc-1"}',
				}
			elseif req.path == "/drive/v3/files/doc_eligible" then
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", { id = "doc_eligible", parents = { "fld-sync" } }),
				}
			elseif req.path == "/drive/v3/files/doc_eligible/comments" and req.method == "POST" then
				if state.failPost then
					return { status = 500, body = "drive outage" }
				end
				local payload = serde.decode("json", req.body or "{}")
				table.insert(
					posted,
					{ kind = "docs", target = "doc_eligible", body = tostring(payload.content or "") }
				)
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = '{"id":"dc-1"}',
				}
			end
			return { status = 404, body = `not found: {req.path}` }
		end)
		if ok then
			local srv = handle :: net.ServeHandle
			return port, posted, state, function()
				srv.stop()
			end
		end
	end
	error("failed to bind milestone stub port", 0)
end

local function makeGhStub(binDir: string)
	fs.writeDir(binDir)
	fs.writeFile(`{binDir}/gh`, table.concat({
		"#!/bin/sh",
		'case "$1 $2" in',
		'  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;',
		'  "pr create") echo https://github.com/acme/repo/pull/99; exit 0 ;;',
		'  "pr edit") exit 0 ;;',
		'  "pr view") echo main; exit 0 ;;',
		"esac",
		"exit 0",
	}, "\n") .. "\n")
	process.exec("chmod", { "+x", `{binDir}/gh` })
end

local function reapproveActive(wt: string, id: string)
	local dir = `pickman/.tracker/issues/active/{id}`
	local item: store.Item = {
		id = id,
		kind = "issue",
		state = "active",
		dir = dir,
		doc = `{dir}/{id}.md`,
		slug = id,
		root = "pickman/.tracker",
	}
	local text = approval.append(wt, item, "fixture", "2026-11-29T00:00:00Z")
	if text then
		fs.writeFile(`{wt}/{approval.file(item)}`, text)
	end
end

local function trOkEnv(
	f: trackerfix.Fixture,
	cwd: string,
	args: { string },
	env: { [string]: string }
): string
	local r = trackerfix.tr(f, cwd, args, env)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

return t.spec("f0484 milestone comments, idempotency, non-blocking failures, and status", function(it)
	it("skips unbridged projects, local Obsidian files, and unmatched labels/folders", function()
		local port, posted, _, stopApi = startMilestoneServer()
		local okRun, errRun = pcall(function()
			local noteFile = "/tmp/unused-local.md"
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["pickman/.tracker/architecture.md"] = fs.readFile(`{TOP}/pickman/.tracker/architecture.md`),
				["pickman/.tracker/rafts/R0010/R0010.md"] = raftDoc("R0010", "unbridged", "c0010"),
				["pickman/.tracker/rafts/R0010/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0010/c0010.md"] = issueDoc("c0010", "R0010", "ENG-10"),
				["pickman/.tracker/issues/c0010/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0010/origin-snapshot.md"] = "# Linear ENG-10\n\nBody\n",
				-- Bridged project with label filter: ENG-99 lacks "zn"; local .md gets no comments
				["z-nile/.tracker/bridges.toml"] = '[linear]\nenabled = true\nlabel = "zn"\n[obsidian]\nenabled = true\n',
				["z-nile/.tracker/rafts/R0020/R0020.md"] = raftDoc("R0020", "unmatched", "c0020"),
				["z-nile/.tracker/rafts/R0020/check.sh"] = CHECK,
				["z-nile/.tracker/issues/c0020/c0020.md"] = issueDoc("c0020", "R0020", "ENG-99"),
				["z-nile/.tracker/issues/c0020/check.sh"] = CHECK,
				["z-nile/.tracker/issues/c0020/origin-snapshot.md"] = "# Linear ENG-99\n\nBody\n",
				["z-nile/.tracker/rafts/R0030/R0030.md"] = raftDoc("R0030", "local-obs", "c0030"),
				["z-nile/.tracker/rafts/R0030/check.sh"] = CHECK,
				["z-nile/.tracker/issues/c0030/c0030.md"] = issueDoc("c0030", "R0030", noteFile),
				["z-nile/.tracker/issues/c0030/check.sh"] = CHECK,
				["z-nile/.tracker/issues/c0030/origin-snapshot.md"] = "# Local\n\nBody\n",
			}
			local f = trackerfix.new("f0484-milestones-skip", seed)
			local env = {
				ZN_LINEAR_API_URL = `http://127.0.0.1:{port}/linear/graphql`,
				LINEAR_API_KEY = "lin-token",
			}
			trOkEnv(f, f.main, { "ready", "R0010" }, env)
			trOkEnv(f, f.main, { "ready", "R0020" }, env)
			trOkEnv(f, f.main, { "ready", "R0030" }, env)
			t.expect(#posted).toBe(0)
			local ledgerPath = `{f.main}/` .. "." .. "cache/bridge/bridge-ledger.tsv"
			t.expect(fs.isFile(ledgerPath)).toBe(false)
		end)
		stopApi()
		if not okRun then
			error(errRun, 0)
		end
	end)

	it("posts started, choice needed, pull request opened, and done once and idempotently", function()
		local port, posted, _, stopApi = startMilestoneServer()
		local okRun, errRun = pcall(function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["pickman/.tracker/architecture.md"] = fs.readFile(`{TOP}/pickman/.tracker/architecture.md`),
				["pickman/.tracker/bridges.toml"] = '[linear]\nenabled = true\nlabel = "zn"\n[notion]\nenabled = true\nfolder = "db-sync"\n[docs]\nenabled = true\nfolder = "fld-sync"\n',
				["pickman/.tracker/rafts/R0010/R0010.md"] = raftDoc("R0010", "eligible", "c0010"),
				["pickman/.tracker/rafts/R0010/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0010/c0010.md"] = issueDoc("c0010", "R0010", "ENG-10"),
				["pickman/.tracker/issues/c0010/check.sh"] = CHECK,
				["pickman/.tracker/issues/c0010/origin-snapshot.md"] = "# Linear ENG-10\n\nBody\n",
				["pickman/.tracker/issues/c0010/acceptance/.gitkeep"] = "",
			}
			local f = trackerfix.new("f0484-milestones-github.com", seed)
			local bin = `{f.base}/gh-bin`
			makeGhStub(bin)
			local env = {
				PATH = `{bin}:{process.env.PATH or "/usr/bin:/bin"}`,
				ZN_LINEAR_API_URL = `http://127.0.0.1:{port}/linear/graphql`,
				ZN_NOTION_API_URL = `http://127.0.0.1:{port}/notion/v1`,
				ZN_DOCS_API_URL = `http://127.0.0.1:{port}/docs/v1`,
				ZN_DRIVE_API_URL = `http://127.0.0.1:{port}/drive/v3`,
				LINEAR_API_KEY = "lin-token",
				NOTION_TOKEN = "not-token",
				GOOGLE_OAUTH_ACCESS_TOKEN = "doc-token",
			}

			-- 1. ready -> "started"; stop + ready -> NO second "started"
			trOkEnv(f, f.main, { "ready", "R0010" }, env)
			t.expect(#posted).toBe(1)
			t.expect(string.find(string.lower(posted[1].body), "started", 1, true) ~= nil).toBe(true)
			trOkEnv(f, f.main, { "stop", "R0010" }, env)
			trOkEnv(f, f.main, { "ready", "R0010" }, env)
			t.expect(#posted).toBe(1)

			-- 2. start -> "pull request opened"
			local wt = trOkEnv(f, f.main, { "worktree", "R0010" }, env)
			trOkEnv(f, wt, { "start", "R0010" }, env)
			t.expect(#posted).toBe(2)
			t.expect(string.find(string.lower(posted[2].body), "pull request", 1, true) ~= nil).toBe(true)

			-- 3. first guess -> "choice needed"; second guess -> NO second "choice needed"
			trOkEnv(
				f,
				wt,
				{ "guess", "c0010", "--step", "build", "--open", "q1", "--chose", "a1", "--why", "w1" },
				env
			)
			t.expect(#posted).toBe(3)
			t.expect(string.find(string.lower(posted[3].body), "choice needed", 1, true) ~= nil).toBe(true)
			trOkEnv(
				f,
				wt,
				{ "guess", "c0010", "--step", "build", "--open", "q2", "--chose", "a2", "--why", "w2" },
				env
			)
			t.expect(#posted).toBe(3)

			-- 4. finish + seal + done -> "done"
			reapproveActive(wt, "c0010")
			fixture.git(wt, { "add", "-A" })
			trOkEnv(f, wt, { "commit", "-m", "c0010: record guesses" }, env)
			trOkEnv(f, wt, { "finish", "c0010" }, env)
			seal.trace(wt, "R0010")
			trOkEnv(f, wt, { "done", "R0010" }, env)
			t.expect(#posted).toBe(4)
			t.expect(string.find(string.lower(posted[4].body), "done", 1, true) ~= nil).toBe(true)

			local ledger = fs.readFile(`{f.main}/` .. "." .. "cache/bridge/bridge-ledger.tsv")
			t.expect(string.find(ledger, "\tstarted\tposted\t", 1, true) ~= nil).toBe(true)
			t.expect(string.find(ledger, "\tchoice needed\tposted\t", 1, true) ~= nil).toBe(true)
			t.expect(string.find(ledger, "\tpull request opened\tposted\t", 1, true) ~= nil).toBe(true)
			t.expect(string.find(ledger, "\tdone\tposted\t", 1, true) ~= nil).toBe(true)
		end)
		stopApi()
		if not okRun then
			error(errRun, 0)
		end
	end)

	it(
		"handles post failures non-blockingly, retries oldest-first, and lists owed in zn status including done tickets",
		function()
			local port, posted, srv, stopApi = startMilestoneServer()
			local okRun, errRun = pcall(function()
				local seed: { [string]: string } = {
					[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
					["pickman/.tracker/architecture.md"] = fs.readFile(
						`{TOP}/pickman/.tracker/architecture.md`
					),
					["pickman/.tracker/bridges.toml"] = '[linear]\nenabled = true\nlabel = "zn"\n',
					["pickman/.tracker/rafts/R0010/R0010.md"] = raftDoc("R0010", "fail-first", "c0010"),
					["pickman/.tracker/rafts/R0010/check.sh"] = CHECK,
					["pickman/.tracker/issues/c0010/c0010.md"] = issueDoc("c0010", "R0010", "ENG-20"),
					["pickman/.tracker/issues/c0010/check.sh"] = CHECK,
					["pickman/.tracker/issues/c0010/origin-snapshot.md"] = "# Linear ENG-20\n\nBody\n",
					["pickman/.tracker/issues/c0010/acceptance/.gitkeep"] = "",
				}
				local f = trackerfix.new("f0484-milestones-retry-github.com", seed)
				local bin = `{f.base}/gh-bin`
				makeGhStub(bin)
				local env = {
					PATH = `{bin}:{process.env.PATH or "/usr/bin:/bin"}`,
					ZN_LINEAR_API_URL = `http://127.0.0.1:{port}/linear/graphql`,
					LINEAR_API_KEY = "lin-token",
				}

				-- Inject HTTP 500 on comment POSTs
				srv.failPost = true
				local rReady = trackerfix.tr(f, f.main, { "ready", "R0010" }, env)
				t.expect(rReady.code).toBe(0)
				local readyWarn = rReady.stderr .. rReady.stdout
				t.expect(string.find(readyWarn, "c0010", 1, true) ~= nil).toBe(true)
				t.expect(string.find(readyWarn, "ENG-20", 1, true) ~= nil).toBe(true)
				t.expect(string.find(string.lower(readyWarn), "started", 1, true) ~= nil).toBe(true)
				t.expect(#posted).toBe(0)

				-- Record second owed milestone while still failing
				local wt = trOkEnv(f, f.main, { "worktree", "R0010" }, env)
				trOkEnv(f, wt, { "start", "R0010" }, env)
				local rGuess = trackerfix.tr(
					f,
					wt,
					{ "guess", "c0010", "--step", "build", "--open", "q1", "--chose", "a1", "--why", "w1" },
					env
				)
				t.expect(rGuess.code).toBe(0)
				t.expect(#posted).toBe(0)

				-- ./zn status lists owed comments
				local st1 = trOkEnv(f, f.main, { "status" }, env)
				t.expect(string.find(st1, "c0010", 1, true) ~= nil).toBe(true)
				t.expect(string.find(st1, "owed", 1, true) ~= nil).toBe(true)

				-- Finish and land while still failing: done completes cleanly and ./zn status STILL lists done ticket owing comments!
				reapproveActive(wt, "c0010")
				fixture.git(wt, { "add", "-A" })
				trOkEnv(f, wt, { "commit", "-m", "c0010: guesses" }, env)
				trOkEnv(f, wt, { "finish", "c0010" }, env)
				seal.trace(wt, "R0010")
				local rDone = trackerfix.tr(f, wt, { "done", "R0010" }, env)
				t.expect(rDone.code).toBe(0)
				local stDone = trOkEnv(f, f.main, { "status" }, env)
				t.expect(string.find(stDone, "c0010", 1, true) ~= nil).toBe(true)
				t.expect(string.find(stDone, "done", 1, true) ~= nil).toBe(true)

				-- Recover server and run `zn bridge sync`: retries all owed oldest-first!
				srv.failPost = false
				trOkEnv(f, f.main, { "bridge", "sync" }, env)
				t.expect(#posted).toBe(4)
				t.expect(string.find(string.lower(posted[1].body), "started", 1, true) ~= nil).toBe(true)
				t.expect(string.find(string.lower(posted[2].body), "pull request", 1, true) ~= nil).toBe(true)
				t.expect(string.find(string.lower(posted[3].body), "choice needed", 1, true) ~= nil)
					.toBe(true)
				t.expect(string.find(string.lower(posted[4].body), "done", 1, true) ~= nil).toBe(true)

				-- Once posted, ./zn status no longer lists c0010 as owed
				local stAfter = trOkEnv(f, f.main, { "status" }, env)
				t.expect(string.find(stAfter, "owed", 1, true) == nil).toBe(true)
			end)
			stopApi()
			if not okRun then
				error(errRun, 0)
			end
		end
	)
end)
