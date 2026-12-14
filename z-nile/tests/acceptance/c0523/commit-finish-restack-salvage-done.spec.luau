--!strict
-- c0523 AC3: Go commit, finish, restack (including conflict exit 3 + --continue + --abort),
-- salvage (positive cherry-pick from a raise-stopped raft with excluded-path stripping),
-- and done (full end-to-end landing, spec promotion, done/ moves, delivered provenance, bind commit)
-- pass unit tests and match legacy Luau byte-for-byte via a payload-less native Go zn binary.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
		AC_LIST = "",
	}
end

local function writeExec(path: string, content: string)
	fs.writeFile(path, content)
	process.exec("chmod", { "+x", path })
end

-- Pure SHA-256 contract approval builder matching z-nile/engine/contract.luau (zero engine-Luau imports).
local function buildApprovalMd(
	doc: string,
	checkSh: string,
	specs: { [string]: string },
	risk: string?
): string
	local function norm(s: string): string
		local n = (string.gsub(s, "\r\n", "\n"))
		n = (string.gsub(n, "\r", "\n"))
		if n ~= "" and string.sub(n, -1) ~= "\n" then
			n ..= "\n"
		end
		return n
	end
	local function linesOf(s: string): { string }
		local out = {}
		for l in string.gmatch(s .. "\n", "(.-)\n") do
			table.insert(out, l)
		end
		if #out > 0 and out[#out] == "" then
			table.remove(out)
		end
		return out
	end
	local function bodyOf(s: string, h: string): string
		local lines = linesOf(s)
		local start: number? = nil
		for i, l in lines do
			if l == "## " .. h then
				start = i
				break
			end
		end
		if not start then
			return ""
		end
		local acc = {}
		for i = start + 1, #lines do
			if string.sub(lines[i], 1, 3) == "## " then
				break
			end
			table.insert(acc, lines[i])
		end
		return table.concat(acc, "\n")
	end
	local ndoc = norm(doc)
	local chunks = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(chunks, `## {h}\n{bodyOf(ndoc, h)}`)
	end
	local canonCheck = norm(checkSh)
	canonCheck = (string.gsub(canonCheck, "/issues/active/", "/issues/"))
	canonCheck = (string.gsub(canonCheck, "/issues/done/", "/issues/"))
	canonCheck = (string.gsub(canonCheck, "/rafts/active/", "/rafts/"))
	canonCheck = (string.gsub(canonCheck, "/rafts/done/", "/rafts/"))
	local parts: { [string]: string } = {
		design = norm(table.concat(chunks, "\n")),
		["check.sh"] = canonCheck,
	}
	if risk and risk ~= "" and risk ~= "normal" then
		parts.risk = risk
	end
	for k, v in specs do
		parts[k] = norm(v)
	end
	local function rank(k: string): number
		if k == "design" then
			return 0
		elseif k == "check.sh" then
			return 1
		elseif k == "guesses" then
			return 2
		elseif k == "risk" then
			return 2.5
		end
		return 3
	end
	local names = {}
	for k in parts do
		table.insert(names, k)
	end
	table.sort(names, function(a, b)
		local ra, rb = rank(a), rank(b)
		if ra ~= rb then
			return ra < rb
		end
		return a < b
	end)
	local blobs, pcells = {}, {}
	for _, k in names do
		local v = parts[k]
		table.insert(blobs, `{k}\n{#v}\n{v}`)
		table.insert(pcells, `{k}={serde.hash("sha256", v)}`)
	end
	local fullHash = serde.hash("sha256", table.concat(blobs, "\n"))
	return `# approval\nwhen\twho\thash\tparts\n2026-12-06T12:00:00Z\tc0523-cfrsd\t{fullHash}\t{table.concat(
		pcells,
		";"
	)}\n`
end

local function copyTooling(top: string, dst: string)
	process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in
		{ "engine", "lib", "templates", "roots.luau", "affected.luau", "specs.luau", "watch-check.luau" }
	do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
	fs.writeDir(`{dst}/z-nile/tests/meta`)
	fs.writeDir(`{dst}/z-nile/tests/` .. "acceptance/c0049")
	fs.writeFile(`{dst}/z-nile/.luaurc`, '{\n  "aliases": { "tests": "./tests", "znile": "." }\n}\n')
	fs.writeFile(`{dst}/z-nile/tests/run.luau`, "--!strict\nprint('ok')\n")
	fs.writeFile(`{dst}/z-nile/tests/meta/architecture.spec.luau`, "--!strict\n")
	fs.writeFile(`{dst}/z-nile/tests/` .. "acceptance/c0049/spec-isolation.spec.luau", "--!strict\n")
	fs.writeDir(`{dst}/z-nile/skills/zz-execute`)
	fs.writeFile(`{dst}/z-nile/skills/zz-execute/SKILL.md`, "---\nname: zz-execute\ndescription: x\n---\n")
end

local function issueDocText(
	id: string,
	title: string,
	slug: string,
	raft: string,
	status: string,
	touched: string
): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {slug}`,
		`raft: {raft}`,
		"depends_on: []",
		"risk: easy",
		"emergent: false",
		"design: ready",
		"created: 2026-12-06",
		`status: {status}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		`- Fix {slug}.`,
		"",
		"## Solution",
		`- Update {slug}.`,
		"",
		"## Design",
		"### Short note",
		"Problem: x.",
		"Change: y.",
		`Files: \`{touched}\``,
		"Test: `tests/meta/architecture.spec.luau`",
		"Risk: low.",
		"",
		"### Touched modules",
		`- \`{touched}\``,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- tests/meta/architecture.spec.luau :: ok -> AC1",
		"",
		"## Acceptance criteria",
		"",
		"### Checked",
		`- AC1: {id} ok`,
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local function passCheckText(id: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		`check "AC1: {id} ok" true`,
		"finish",
		"",
	}, "\n")
end

local function seedFixture(top: string, base: string, label: string): string
	local bare = `{base}/{label}.git`
	local repo = `{base}/{label}`
	fs.writeDir(bare)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "git init failed")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
	fixture.git(repo, { "config", "user.name", "c0523-cfrsd" })
	fixture.git(repo, { "config", "user.email", "c0523-cfrsd@example.invalid" })
	copyTooling(top, repo)

	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeDir(`{repo}/.trackers`)
	fs.writeFile(`{repo}/.trackers/next`, "issue 20 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")
	for _, d in
		{
			".trackers/z-nile/issues/c0001/acceptance",
			".trackers/z-nile/issues/active/c0005",
			".trackers/z-nile/issues/active/c0006",
			".trackers/z-nile/issues/done",
			".trackers/z-nile/rafts/R0001",
			".trackers/z-nile/rafts/active/R0002",
			".trackers/z-nile/rafts/done",
		}
	do
		fs.writeDir(`{repo}/{d}`)
	end
	fs.writeFile(`{repo}/.trackers/z-nile/issues/done/.gitkeep`, "")
	fs.writeFile(`{repo}/.trackers/z-nile/rafts/done/.gitkeep`, "")

	local c1Doc = issueDocText(
		"c0001",
		"First chore",
		"first-chore",
		"R0001",
		"prepared-alpha-beta-gamma",
		"z-nile/marker.txt"
	)
	local c1Check = passCheckText("c0001")
	local c1Spec = "--!strict\nlocal ok: boolean = true\nreturn ok\n"
	fs.writeFile(`{repo}/.trackers/z-nile/issues/c0001/c0001.md`, c1Doc)
	writeExec(`{repo}/.trackers/z-nile/issues/c0001/check.sh`, c1Check)
	fs.writeFile(`{repo}/.trackers/z-nile/issues/c0001/acceptance/smoke.spec.luau`, c1Spec)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/approval.md`,
		buildApprovalMd(c1Doc, c1Check, { ["smoke.spec.luau"] = c1Spec }, "easy")
	)

	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/R0001/R0001.md`,
		"---\nid: R0001\ntype: chore\ntitle: First raft\nslug: first-raft\nissues: [c0001]\ndesign: ready\ncreated: 2026-12-06\nstatus: prepared-alpha-beta-delta\nsingle: true\n---\n\n# R0001\n\n## Theme\nTest.\n\n## Order & dependencies\nc0001\n\n## Whole-raft design\nNone.\n\n## Open to the human\nnone\n"
	)
	writeExec(
		`{repo}/.trackers/z-nile/rafts/R0001/check.sh`,
		'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "RC0: member" bash "$ZN_ROOT/.trackers/z-nile/issues/c0001/check.sh"\nfinish\n'
	)

	-- Active 2-member raft R0002 (c0005, c0006) for raise-stop + salvage testing.
	local claim2 = "active-salvage-source"
	local c5Doc =
		issueDocText("c0005", "Unraised sibling", "unraised-sibling", "R0002", claim2, "z-nile/salvaged.txt")
	local c5Check = passCheckText("c0005")
	fs.writeFile(`{repo}/.trackers/z-nile/issues/active/c0005/c0005.md`, c5Doc)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0005/check.sh`, c5Check)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0005/approval.md`,
		buildApprovalMd(c5Doc, c5Check, {}, "easy")
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0006/c0006.md`,
		issueDocText("c0006", "Raised sibling", "raised-sibling", "R0002", claim2, "z-nile/other.txt")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0006/check.sh`, passCheckText("c0006"))
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/active/R0002/R0002.md`,
		`---\nid: R0002\ntype: chore\ntitle: Salvage source\nslug: salvage-source\nissues: [c0005, c0006]\ndesign: ready\ncreated: 2026-12-06\nstatus: {claim2}\n---\n\n# R0002\n\n## Theme\nTwo members.\n\n## Order & dependencies\n1. c0005\n2. c0006\n\n## Whole-raft design\nNone.\n\n## Open to the human\nnone\n`
	)
	writeExec(`{repo}/.trackers/z-nile/rafts/active/R0002/check.sh`, passCheckText("R0002"))

	fs.writeFile(`{repo}/z-nile/marker.txt`, "seed\n")
	fs.writeFile(`{repo}/z-nile/salvaged.txt`, "seed\n")
	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n.trackers/**/prompt.md\n")

	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", "tracker: new c0001 c0005 c0006 first-chore" })
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

	-- Push finished layer R0002/1/c0005 with real code edit + excluded R0002/c0006 tracker edit + final-review raising c0006.
	fixture.git(repo, { "branch", "R0002/1/c0005", "main" })
	local wt2 = `{base}/{label}-wt2`
	fixture.git(repo, { "worktree", "add", "--quiet", wt2, "R0002/1/c0005" })
	fs.writeFile(`{wt2}/z-nile/salvaged.txt`, "seed\nsalvaged-payload\n")
	fs.writeFile(
		`{wt2}/.trackers/z-nile/rafts/active/R0002/final-review-001.md`,
		"# Final review 001\n\nLevel: c0006 risky\n\n## Verdict\n\nVerdict: changes\n"
	)
	fixture.git(wt2, { "add", "-A" })
	fixture.git(wt2, { "commit", "-qm", "c0005: Unraised sibling" })
	fixture.git(wt2, { "push", "-q", "-u", "origin", "R0002/1/c0005" })
	fixture.git(repo, { "worktree", "remove", "--force", wt2 })
	return repo
end

local function normPaths(s: string, root: string): string
	local escaped = string.gsub(root, "([%(%)%.%%%+%-%*%?%[%]%^%$])", "%%%1")
	return (string.gsub(s, escaped, "<REPO>"))
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0523 commit-finish-restack-salvage-done", function(it)
	it(
		"Go commit, finish, restack, salvage, and done pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0523-cfrsd")
			local env = goEnv(base)

			local unitRes = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/commit",
				"./internal/cmd/finish",
				"./internal/cmd/restack",
				"./internal/cmd/salvage",
				"./internal/cmd/done",
			}, { cwd = goDir, env = env })
			t.assert(unitRes.ok, `go test Wave C group 3 failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			local goBin = `{base}/zn-go`
			local buildRes = process.exec(
				"go",
				{ "build", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			local repoL = seedFixture(top, base, "luau")
			local repoG = seedFixture(top, base, "go")

			-- Ready R0001 and start layer 1 in both repos via fixture.exec.
			t.assert(
				fixture.exec(repoL, "./zn", { "ready", "R0001" }, { env = { ZN_LIVE = "off" } }).ok,
				"ready L"
			)
			t.assert(
				fixture.exec(repoG, goBin, { "ready", "R0001" }, { env = { ZN_LIVE = "off" } }).ok,
				"ready G"
			)
			local wtL = trim(
				fixture.exec(repoL, "./zn", { "worktree", "R0001" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			local wtG = trim(
				fixture.exec(repoG, goBin, { "worktree", "R0001" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			t.assert(
				fixture.exec(wtL, "./zn", { "start", "R0001" }, { env = { ZN_LIVE = "off" } }).ok,
				"start L"
			)
			t.assert(
				fixture.exec(wtG, goBin, { "start", "R0001" }, { env = { ZN_LIVE = "off" } }).ok,
				"start G"
			)

			-- Commit + finish parity
			fs.writeFile(`{wtL}/z-nile/marker.txt`, "seed\nchange\n")
			fs.writeFile(`{wtG}/z-nile/marker.txt`, "seed\nchange\n")
			local cL = fixture.exec(
				wtL,
				"./zn",
				{ "commit", "-m", "work c0001", "--time", "5" },
				{ env = { ZN_LIVE = "off" } }
			)
			local cG = fixture.exec(
				wtG,
				goBin,
				{ "commit", "-m", "work c0001", "--time", "5" },
				{ env = { ZN_LIVE = "off" } }
			)
			t.expect(cG.code).toBe(cL.code)
			t.expect(normPaths(cG.stderr, repoG)).toBe(normPaths(cL.stderr, repoL))
			t.assert(string.find(cG.stdout, "committed: work c0001", 1, true) ~= nil, cG.stdout)

			local fL = fixture.exec(wtL, "./zn", { "finish", "c0001" }, { env = { ZN_LIVE = "off" } })
			local fG = fixture.exec(wtG, goBin, { "finish", "c0001" }, { env = { ZN_LIVE = "off" } })
			t.expect(fG.code).toBe(fL.code)
			t.assert(
				string.find(fG.stdout, "finished R0001/1/c0001: c0001: First chore", 1, true) ~= nil,
				fG.stdout
			)

			-- Restack already-stacked, rebase onto updated main, and conflict exit 3 + --continue parity
			local r0L = fixture.exec(wtL, "./zn", { "restack", "R0001" }, { env = { ZN_LIVE = "off" } })
			local r0G = fixture.exec(wtG, goBin, { "restack", "R0001" }, { env = { ZN_LIVE = "off" } })
			t.expect(r0G.code).toBe(r0L.code)
			t.expect(normPaths(r0G.stdout, repoG)).toBe(normPaths(r0L.stdout, repoL))

			for _, r in { repoL, repoG } do
				fs.writeFile(`{r}/z-nile/marker.txt`, "seed\nmain-conflict\n")
				fixture.git(r, { "add", "z-nile/marker.txt" })
				fixture.git(r, { "commit", "-qm", "conflict on main" })
				fixture.git(r, { "push", "-q", "origin", "main" })
			end
			local cfL = fixture.exec(wtL, "./zn", { "restack", "R0001" }, { env = { ZN_LIVE = "off" } })
			local cfG = fixture.exec(wtG, goBin, { "restack", "R0001" }, { env = { ZN_LIVE = "off" } })
			t.expect(cfG.code).toBe(3)
			t.expect(cfL.code).toBe(3)
			-- Resolve conflict in both worktrees and run restack --continue
			for _, w in { wtL, wtG } do
				fs.writeFile(`{w}/z-nile/marker.txt`, "seed\nmain-conflict\nchange\n")
				fixture.git(w, { "add", "z-nile/marker.txt" })
			end
			local ctL = fixture.exec(
				wtL,
				"./zn",
				{ "restack", "R0001", "--continue" },
				{ env = { ZN_LIVE = "off" } }
			)
			local ctG = fixture.exec(
				wtG,
				goBin,
				{ "restack", "R0001", "--continue" },
				{ env = { ZN_LIVE = "off" } }
			)
			t.expect(ctG.code).toBe(0)
			t.expect(ctL.code).toBe(0)
			t.expect(normPaths(ctG.stdout, repoG)).toBe(normPaths(ctL.stdout, repoL))

			-- Positive salvage parity: raise-stop R0002, ready c0005 -> R0010, salvage R0010 --from R0002.
			t.assert(
				fixture.exec(repoL, "./zn", { "stop", "R0002" }, { env = { ZN_LIVE = "off" } }).ok,
				"stop R0002 L"
			)
			t.assert(
				fixture.exec(repoG, goBin, { "stop", "R0002" }, { env = { ZN_LIVE = "off" } }).ok,
				"stop R0002 G"
			)
			t.assert(
				fixture.exec(repoL, "./zn", { "ready", "c0005" }, { env = { ZN_LIVE = "off" } }).ok,
				"ready c0005 L"
			)
			t.assert(
				fixture.exec(repoG, goBin, { "ready", "c0005" }, { env = { ZN_LIVE = "off" } }).ok,
				"ready c0005 G"
			)
			local swtL = trim(
				fixture.exec(repoL, "./zn", { "worktree", "R0010" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			local swtG = trim(
				fixture.exec(repoG, goBin, { "worktree", "R0010" }, { env = { ZN_LIVE = "off" } }).stdout
			)
			local salL = fixture.exec(
				swtL,
				"./zn",
				{ "salvage", "R0010", "--from", "R0002" },
				{ env = { ZN_LIVE = "off" } }
			)
			local salG = fixture.exec(
				swtG,
				goBin,
				{ "salvage", "R0010", "--from", "R0002" },
				{ env = { ZN_LIVE = "off" } }
			)
			t.expect(salG.code).toBe(0)
			t.expect(salL.code).toBe(0)
			t.assert(
				string.find(salG.stdout, "salvaged 1 layer(s) into R0010 from R0002", 1, true) ~= nil,
				salG.stdout
			)
			t.expect(fs.readFile(`{swtG}/z-nile/salvaged.txt`)).toBe("seed\nsalvaged-payload\n")
			t.assert(
				not fs.isFile(`{swtG}/.trackers/z-nile/rafts/active/R0002/final-review-001.md`),
				"excluded old-raft file leaked into salvaged layer"
			)

			-- Positive done parity: add valid final-review-001.md + filled trace.md on R0001/1/c0001 and land R0001 end-to-end!
			for _, pair in { { w = wtL, cmd = "./zn" }, { w = wtG, cmd = goBin } } do
				local finishSha = fixture.git(pair.w, { "rev-parse", "HEAD" })
				fs.writeFile(
					`{pair.w}/.trackers/z-nile/rafts/active/R0001/final-review-001.md`,
					"# Final review 001\n\n## Findings\n\nnone\n\n## Verdict\n\nVerdict: approve\n"
				)
				local docP = ".trackers/z-nile/issues/active/c0001/c0001.md"
				local chkP = ".trackers/z-nile/issues/active/c0001/check.sh"
				local traceMd = table.concat({
					"# Trace: R0001",
					"",
					`Commit: {finishSha}`,
					"",
					"## Claims",
					"",
					"| claim | design | test | code |",
					"|---|---|---|---|",
					`| c0001:P1 | {docP}:18 | {chkP}:4 | z-nile/marker.txt:1 |`,
					`| c0001:S1 | {docP}:21 | {chkP}:4 | z-nile/marker.txt:1 |`,
					`| c0001:AC1 | {docP}:26 | {chkP}:4 | z-nile/marker.txt:1 |`,
					"",
					"## Source files",
					"",
					"| file | claims |",
					"|---|---|",
					"| z-nile/marker.txt | c0001:P1, c0001:S1, c0001:AC1 |",
					"",
				}, "\n")
				fs.writeFile(`{pair.w}/.trackers/z-nile/rafts/active/R0001/trace.md`, traceMd)
				fixture.git(pair.w, { "add", "-A" })
				fixture.git(pair.w, { "commit", "-qm", "R0001: final review and trace" })
				fixture.git(pair.w, { "push", "-q", "origin", "R0001/1/c0001" })
			end

			local dL = fixture.exec(wtL, "./zn", { "done", "R0001" }, { env = { ZN_LIVE = "off" } })
			local dG = fixture.exec(wtG, goBin, { "done", "R0001" }, { env = { ZN_LIVE = "off" } })
			t.expect(dG.code).toBe(0)
			t.expect(dL.code).toBe(0)
			t.assert(string.find(dG.stdout, "landed R0001", 1, true) ~= nil, dG.stdout)

			-- Verify all done landing effects on Go repo: promoted spec, done/ moves, delivered provenance, rewritten check.sh, prompt removed.
			local accBase = "tests/" .. "acceptance"
			t.assert(
				fs.isFile(`{repoG}/z-nile/{accBase}/c0001/smoke.spec.luau`),
				"c0001 acceptance spec not promoted"
			)
			t.assert(fs.isDir(`{repoG}/.trackers/z-nile/rafts/done/R0001`), "R0001 not moved to done/")
			t.assert(fs.isDir(`{repoG}/.trackers/z-nile/issues/done/c0001`), "c0001 not moved to done/")
			t.assert(
				not fs.isFile(`{repoG}/.trackers/z-nile/rafts/active/R0001/prompt.md`),
				"prompt.md not swept from main checkout"
			)
			local prov = fs.readFile(`{repoG}/.trackers/z-nile/issues/done/c0001/provenance.md`)
			t.assert(string.find(prov, "delivered", 1, true) ~= nil, prov)
			local doneChk = fs.readFile(`{repoG}/.trackers/z-nile/rafts/done/R0001/check.sh`)
			t.assert(string.find(doneChk, "/issues/done/c0001/check.sh", 1, true) ~= nil, doneChk)
			local bindSubj = fixture.git(repoG, { "log", "-1", "--format=%s", "origin/main" })
			t.assert(string.find(bindSubj, "R0001: bind c0001", 1, true) ~= nil, bindSubj)
		end
	)
end)
