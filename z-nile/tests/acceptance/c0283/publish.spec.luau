--!strict
-- c0283 AC4: the publish validator accepts an `approved` row of a non-active, non-done issue's
-- `provenance.md` only in the same commit that appends the matching `approval.md` row (or replaces an
-- unreadable `approval.md` with one row), and refuses every mismatched, duplicate, rewritten, active,
-- done, or lone `approved` row naming the file. `provenance.PUBLISHED` stays unwidened.
-- Requires only @tests/lib/* and @lune/* (c0460). c0524 override: the Luau engine is deleted, so the rule is driven in its
-- Go form: a generated Go driver, built from z-nile/go with an -overlay (nothing is written into the module) into
-- `.cache/c0283-publish`, runs Go `publish.Commit` with the guard `./zn approve` publishes with
-- (`approve.ApprovedPublishProblem` for an issue's record beside its approval.md, the default guard otherwise), and
-- prints `stateutil.ProvenancePublishedEvents` (provenance.PUBLISHED's Go form).
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0283-publish`
local ORIGIN = `{BASE}/origin.git`
local WORK = `{BASE}/work`
local DRIVER = `{BASE}/driver`

local ISSUE = ".trackers/pickman/issues/c0010"
local ACTIVE = ".trackers/pickman/issues/active/c0020"
local DONE = ".trackers/pickman/issues/done/c0030"
local HASH = string.rep("ab", 32)
local OTHER = string.rep("cd", 32)

local function git(cwd: string, args: { string }): string
	local r = process.exec("git", args, { cwd = cwd })
	if not r.ok then
		error(`git {table.concat(args, " ")} failed: {r.stderr}{r.stdout}`, 2)
	end
	return trim(r.stdout)
end

local function identity(cwd: string)
	git(cwd, { "config", "user.name", "t" })
	git(cwd, { "config", "user.email", "t@example.invalid" })
end

local function doc(id: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id}\nslug: {id}\nstatus: prepared-a-b-c\n---\n\n# {id}\n`
end

local function approvals(rows: { { who: string, hash: string } }): string
	local lines = { "# approval", "when\twho\thash\tparts" }
	for i, r in rows do
		table.insert(lines, `2026-11-1{i}T09:00:00Z\t{r.who}\t{r.hash}\tdesign={r.hash};check.sh={r.hash}`)
	end
	return table.concat(lines, "\n") .. "\n"
end

local function record(
	id: string,
	rows: { { when: string?, event: string, actor: string, detail: string } }
): string
	local out = { `# Provenance: {id}`, "", "| when | event | actor | detail |", "|---|---|---|---|" }
	for i, r in rows do
		table.insert(out, `| {r.when or `2026-11-1{i} 09:00`} | {r.event} | {r.actor} | {r.detail} |`)
	end
	return table.concat(out, "\n") .. "\n"
end

local function approvedRow(who: string, hash: string, when: string?)
	return {
		when = when,
		event = "approved",
		actor = `human:{who}`,
		detail = `design={string.sub(hash, 1, 12)}`,
	}
end

local ANN = { who = "Ann Lee", hash = HASH }
local BOB = { who = "Bob", hash = OTHER }

local DRIVER_GO = [==[
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/stateutil"
	"znile/internal/publish"
)

type request struct {
	Mode    string           `json:"mode"`
	Cwd     string           `json:"cwd"`
	Message string           `json:"message"`
	Changes []publish.Change `json:"changes"`
}

func say(v any) {
	out, _ := json.Marshal(v)
	fmt.Println(string(out))
}

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		panic(err)
	}
	if req.Mode == "published" {
		say(map[string]any{"published": stateutil.ProvenancePublishedEvents})
		return
	}
	// what each approval.md this publish writes was on origin/main, read again by each attempt (as approve's publish does)
	type was struct {
		text string
		has  bool
	}
	beside := map[string]string{}
	before := map[string]was{}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		for _, c := range req.Changes {
			if strings.HasSuffix(c.Path, "/approval.md") {
				text, ok, err := snap.Read(c.Path)
				if err != nil {
					return nil, err
				}
				dir := strings.TrimSuffix(c.Path, "/approval.md")
				beside[dir] = c.Content
				before[dir] = was{text, ok}
			}
		}
		return req.Changes, nil
	}
	guard := stateutil.GuardOptions(nil)
	if anyApproval(req.Changes) {
		// approve's guard: an approved row only for a backlog issue, beside its approval.md
		guard.ValidateProvenance = func(path, id, existing string, hasExisting bool, content string, active bool) error {
			dir := strings.TrimSuffix(path, "/provenance.md")
			now, ok := beside[dir]
			if active || !ok {
				return errors.New("an approved row is published only for a backlog issue, beside its approval.md")
			}
			w := before[dir]
			return approve.ApprovedPublishProblem(existing, hasExisting, content, id, w.text, w.has, now)
		}
	}
	message := req.Message
	if message == "" {
		message = "tracker: approve c0010"
	}
	_, err = publish.Commit(context.Background(), req.Cwd, build, func() string { return message }, publish.Options{Guard: guard})
	if err != nil {
		say(map[string]any{"ok": false, "reason": err.Error()})
		return
	}
	say(map[string]any{"ok": true})
}

func anyApproval(changes []publish.Change) bool {
	for _, c := range changes {
		if strings.HasSuffix(c.Path, "/approval.md") {
			return true
		}
	}
	return false
}
]==]

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local GODIR = `{TOP}/z-nile/go`

-- builds the driver from z-nile/go with the source overlaid at cmd/c0283driver (the module is only read)
local function buildDriver()
	fs.writeFile(`{BASE}/driver.go`, DRIVER_GO)
	fs.writeFile(
		`{BASE}/overlay.json`,
		serde.encode("json", { Replace = { [`{GODIR}/cmd/c0283driver/main.go`] = `{BASE}/driver.go` } })
	)
	fs.writeDir(`{BASE}/gotmp`)
	if not fs.isDir(`{HERE}/.cache/go-build`) then
		fs.writeDir(`{HERE}/.cache/go-build`)
	end
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	env.GOCACHE = `{HERE}/.cache/go-build`
	env.GOTMPDIR = `{BASE}/gotmp`
	env.GOFLAGS = "-buildvcs=false"
	env.GOTELEMETRY = "off"
	env.CGO_ENABLED = "0"
	local r = process.exec(
		"go",
		{ "build", "-overlay", `{BASE}/overlay.json`, "-o", DRIVER, "./cmd/c0283driver" },
		{ cwd = GODIR, env = env }
	)
	if not r.ok then
		error(`go build of the c0283 driver failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
end

type Change = { path: string, content: string }
type PubResult = { ok: boolean, reason: string? }

local function runDriver(payload: any): any
	local reqFile = `{BASE}/req.json`
	fs.writeFile(reqFile, serde.encode("json", payload))
	local r = process.exec(DRIVER, { reqFile }, { cwd = HERE })
	if not r.ok then
		error(`driver failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return serde.decode("json", trim(r.stdout))
end

return t.spec("c0283 publish validator matching-pair rule", function(it)
	local function tip(): string
		return git(ORIGIN, { "rev-parse", "main" })
	end

	local function commit(changes: { Change }): PubResult
		return runDriver({ mode = "commit", cwd = WORK, changes = changes }) :: PubResult
	end

	local function refused(changes: { Change }, why: string)
		local before = tip()
		local r = commit(changes)
		t.expect(r.ok).toBe(false)
		if not string.find(r.reason or "", why, 1, true) then
			error(`reason lacks "{why}": {r.reason}`, 2)
		end
		t.expect(tip()).toBe(before)
	end

	it("sets up a bare origin with backlog, active, and done issues", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(`{BASE}/seed`)
		git(`{BASE}/seed`, { "init", "-q", "-b", "main" })
		identity(`{BASE}/seed`)
		engine.registry(`{BASE}/seed`)
		for dir, id in { [ISSUE] = "c0010", [ACTIVE] = "c0020", [DONE] = "c0030" } do
			fs.writeDir(`{BASE}/seed/{dir}`)
			fs.writeFile(`{BASE}/seed/{dir}/{id}.md`, doc(id))
		end
		git(`{BASE}/seed`, { "add", "-A" })
		git(`{BASE}/seed`, { "commit", "-q", "-m", "seed" })
		git(BASE, { "clone", "-q", "--bare", `{BASE}/seed`, ORIGIN })
		git(BASE, { "clone", "-q", ORIGIN, WORK })
		identity(WORK)
		buildDriver()
		t.expect(fs.isFile(DRIVER)).toBe(true)
	end)

	it("refuses a lone approved row and keeps provenance.PUBLISHED unwidened", function()
		refused({
			{
				path = `{ISSUE}/provenance.md`,
				content = record("c0010", { approvedRow(ANN.who, ANN.hash) }),
			},
		}, "approved")
		-- beside an empty/unparseable approval.md
		refused({
			{ path = `{ISSUE}/provenance.md`, content = record("c0010", { approvedRow(ANN.who, ANN.hash) }) },
			{ path = `{ISSUE}/approval.md`, content = approvals({}) },
		}, "provenance.md")
		local pub = runDriver({ mode = "published" }) :: { published: { string } }
		t.expect(table.find(pub.published, "approved")).toBe(nil)
	end)

	it(
		"refuses mismatched human or hash, agent actor, wrong prefix length, multiple rows, wrong issue, and active/done issues",
		function()
			local ok = approvals({ ANN })
			local oneRow = record("c0010", { approvedRow(ANN.who, ANN.hash) })
			refused({
				{ path = `{ISSUE}/provenance.md`, content = record("c0010", { approvedRow("Eve", HASH) }) },
				{ path = `{ISSUE}/approval.md`, content = ok },
			}, "human")
			refused({
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", { approvedRow("Ann Lee", OTHER) }),
				},
				{ path = `{ISSUE}/approval.md`, content = ok },
			}, "design=")
			refused({
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", {
						{
							event = "approved",
							actor = "human:Ann Lee",
							detail = `design={string.sub(HASH, 1, 13)}`,
						},
					}),
				},
				{ path = `{ISSUE}/approval.md`, content = ok },
			}, "design=")
			refused({
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", {
						{
							event = "approved",
							actor = "agent:x effort high",
							detail = `design={string.sub(HASH, 1, 12)}`,
						},
					}),
				},
				{ path = `{ISSUE}/approval.md`, content = ok },
			}, "human")
			refused({
				{
					path = `{ISSUE}/provenance.md`,
					content = record(
						"c0010",
						{ approvedRow(ANN.who, ANN.hash), approvedRow(ANN.who, ANN.hash) }
					),
				},
				{ path = `{ISSUE}/approval.md`, content = ok },
			}, "exactly one")
			refused({
				{ path = `{ISSUE}/provenance.md`, content = oneRow },
				{ path = `{ISSUE}/approval.md`, content = approvals({ ANN, BOB }) },
			}, "exactly one")
			-- another issue's approval.md does not match
			refused({
				{ path = `{ISSUE}/provenance.md`, content = oneRow },
				{ path = `{ACTIVE}/approval.md`, content = ok },
			}, "provenance.md")
			-- active and done issues never take a published approved pair
			refused({
				{
					path = `{ACTIVE}/provenance.md`,
					content = record("c0020", { approvedRow(ANN.who, ANN.hash) }),
				},
				{ path = `{ACTIVE}/approval.md`, content = ok },
			}, "active")
			refused({
				{
					path = `{DONE}/provenance.md`,
					content = record("c0030", { approvedRow(ANN.who, ANN.hash) }),
				},
				{ path = `{DONE}/approval.md`, content = ok },
			}, "done")
		end
	)

	it(
		"publishes a matching pair in one commit, appends on re-approval, refuses rewritten old approval rows, and allows replacing an unreadable approval.md",
		function()
			local before = tonumber(git(ORIGIN, { "rev-list", "--count", "main" })) :: number
			local first = commit({
				{ path = `{ISSUE}/approval.md`, content = approvals({ ANN }) },
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", { approvedRow(ANN.who, ANN.hash) }),
				},
			})
			if not first.ok then
				error(first.reason or "first pair failed")
			end
			t.expect(tonumber(git(ORIGIN, { "rev-list", "--count", "main" }))).toBe(before + 1)
			t.expect(git(ORIGIN, { "show", "--name-only", "--format=", "main" }))
				.toBe(`{ISSUE}/approval.md\n{ISSUE}/provenance.md`)

			-- second approval appends to both
			git(WORK, { "pull", "-q", "origin", "main" })
			local second = commit({
				{ path = `{ISSUE}/approval.md`, content = approvals({ ANN, BOB }) },
				{
					path = `{ISSUE}/provenance.md`,
					content = record(
						"c0010",
						{ approvedRow(ANN.who, ANN.hash), approvedRow(BOB.who, BOB.hash) }
					),
				},
			})
			if not second.ok then
				error(second.reason or "second pair failed")
			end

			-- rewritten old approval row is refused
			git(WORK, { "pull", "-q", "origin", "main" })
			refused({
				{
					path = `{ISSUE}/approval.md`,
					content = approvals({ { who = "Eve", hash = HASH }, BOB, ANN }),
				},
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", {
						approvedRow(ANN.who, ANN.hash),
						approvedRow(BOB.who, BOB.hash),
						approvedRow(ANN.who, ANN.hash),
					}),
				},
			}, "differs from origin/main")

			-- replacing an unreadable approval.md on origin/main with 1 row + 1 matching approved row succeeds
			local corrupt = commit({ { path = `{ISSUE}/approval.md`, content = "not an approval\n" } })
			t.expect(corrupt.ok).toBe(true)
			git(WORK, { "pull", "-q", "origin", "main" })
			local replaced = commit({
				{ path = `{ISSUE}/approval.md`, content = approvals({ ANN }) },
				{
					path = `{ISSUE}/provenance.md`,
					content = record("c0010", {
						approvedRow(ANN.who, ANN.hash),
						approvedRow(BOB.who, BOB.hash),
						approvedRow(ANN.who, ANN.hash, "2026-11-15 09:00"),
					}),
				},
			})
			if not replaced.ok then
				error(replaced.reason or "replace unreadable approval.md failed")
			end
			t.expect(replaced.ok).toBe(true)
		end
	)

	it("still publishes an approval.md alone without a provenance.md change", function()
		git(WORK, { "pull", "-q", "origin", "main" })
		local alone = commit({ { path = `{ACTIVE}/approval.md`, content = approvals({ ANN }) } })
		t.expect(alone.ok).toBe(true)
	end)
end)
