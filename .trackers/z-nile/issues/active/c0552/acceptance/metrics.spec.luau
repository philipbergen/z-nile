--!strict
-- c0552 AC3: Go internal/cmd/metrics passes unit tests and payload-less native Go black-box checks
-- across git checkouts, .git-less sandboxes (READ_ONLY), --include-active, <id> stages/approvals,
-- f0453 rework classification, lessons split, and unrecorded dispatcher spend.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function issueDoc(id: string, kind: string, raft: string, size: string, extra: string?): string
	local lines = {
		"---",
		`id: {id}`,
		`type: {kind}`,
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		`size: {size}`,
		"emergent: false",
		"design: ready",
		"created: 2026-10-10",
		"status: done-a-b-c",
	}
	if extra and extra ~= "" then
		table.insert(lines, extra)
	end
	table.insert(lines, "---")
	table.insert(lines, "")
	table.insert(lines, `# {id}`)
	return table.concat(lines, "\n") .. "\n"
end

local function raftDoc(id: string, kind: string, members: string): string
	return table.concat({
		"---",
		`id: {id}`,
		`type: {kind}`,
		`title: Raft {id}`,
		`slug: raft-{id}`,
		`issues: [{members}]`,
		"design: ready",
		"created: 2026-10-05",
		"status: done-a-b-c",
		"---",
		"",
		`# {id}`,
	}, "\n") .. "\n"
end

return t.spec("c0552 AC3: Go metrics command", function(it)
	it(
		"z-nile/go/internal/cmd/metrics passes Go unit tests and payload-less native Go checks across git checkouts, .git-less sandboxes, --include-active, item stages/approvals, rework classification, lessons split, and unrecorded dispatcher spend",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0552-metrics`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Package unit tests
			local ut = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/metrics" },
				{ cwd = goDir, env = env }
			)
			t.expect(ut.ok).toBe(true)

			-- 2. Build payload-less Go binary
			local goBin = `{base}/zn-go`
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(build.ok).toBe(true)

			-- 3. Git repository fixture with done feature, done defect, active chore, retired raft, approval, lessons, and pending dispatch spend
			local repo = `{base}/repo`
			fs.writeDir(repo)
			process.exec("git", { "init", "-q", "-b", "main", repo })
			fixture.git(repo, { "config", "user.name", "Metrics Tester" })
			fixture.git(repo, { "config", "user.email", "metrics@example.invalid" })
			fs.writeDir(`{repo}/z-nile/skills/z-design/lessons`)
			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{repo}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
			fs.writeFile(`{repo}/z-nile/skills/z-design/SKILL.md`, "---\nname: z-design\n---\n# z-design\n")
			fs.writeFile(
				`{repo}/z-nile/skills/z-design/lessons/sample.md`,
				"---\ntitle: Sample\nwhen: design\ntags: [scope]\ncheck: Checked?\n---\nBody.\n"
			)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/done/f0010/spend.d`)
			fs.writeFile(`{repo}/.trackers/next`, "100\n")
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/done/f0010/f0010.md`,
				issueDoc("f0010", "feature", "R0010", "50")
			)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/done/f0010/spend.d/host-00000001.tsv`, table.concat({
				"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured",
				"2026-10-05 10:00\tbuild\t40\t10\tbuild\t500\tclaude-opus-4-6\t2.500\t1.000\t3.000\t\t",
			}, "\n") .. "\n")
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/done/f0010/design-review-001.md`,
				"# Review 001\n\nConsequences: checked.\n"
			)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/done/f0010/harvest.md`,
				"- design-review-001 F1 (erred z-design): z-design/sample\n"
			)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/done/f0010/approval.md`, table.concat({
				"# approval",
				"when\twho\thash\tparts",
				`2026-10-05T09:00:00Z\tAnn\t{string.rep("a", 64)}\tdesign={string.rep("b", 64)};check.sh={string.rep(
					"c",
					64
				)}`,
			}, "\n") .. "\n")
			fs.writeDir(`{repo}/.trackers/z-nile/rafts/done/R0010`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/rafts/done/R0010/R0010.md`,
				raftDoc("R0010", "feature", "f0010")
			)

			fs.writeDir(`{repo}/.trackers/z-nile/issues/done/d0020`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/done/d0020/d0020.md`,
				issueDoc("d0020", "defect", "", "10", "fixes: [f0010]")
			)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/done/d0020/spend.md`, table.concat({
				"# Spend: d0020 Item d0020",
				"",
				"| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens |",
				"|---|---|---|---|---|---|---|---|---|",
				"| 1 | 2026-10-10 12:00 | fix | 10 | 2 | 5.0 | explicit | build | 100 |",
				"",
				"**Total:** +10 / -2 lines, 5.0 agent-minutes, 100 tokens over 1 records",
				"<!-- totals: added=10 removed=2 minutes=5.0 records=1 tokens=100 -->",
			}, "\n") .. "\n")
			fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0030`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/active/c0030/c0030.md`,
				issueDoc("c0030", "chore", "", "20")
			)
			fixture.exec(repo, "git", { "add", "-A" }, {
				env = {
					GIT_AUTHOR_DATE = "2026-10-05T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-05T10:00:00Z",
				},
			})
			fixture.exec(repo, "git", { "commit", "-qm", "seed metrics repo" }, {
				env = {
					GIT_AUTHOR_DATE = "2026-10-05T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-05T10:00:00Z",
				},
			})

			-- Unrecorded dispatcher spend under .cache/dispatch/f0099/state.json
			fs.writeDir(`{repo}/.cache/dispatch/f0099`)
			fs.writeFile(
				`{repo}/.cache/dispatch/f0099/state.json`,
				'{"id":"f0099","pending":[{"id":"f0099","phase":"prep","tokens":1234,"minutes":12.5,"model":"claude-opus-4-6","note":"dispatch z-design"}]}'
			)

			local m1 = fixture.exec(repo, goBin, { "metrics", "f0010" }, { env = { ZN_LIVE = "off" } })
			t.expect(m1.ok).toBe(true)
			t.expect(has(m1.stdout, "Cost per issue (done, plus active with --include-active).")).toBe(true)
			t.expect(has(m1.stdout, "| f0010 | feature | R0010 | 40 | 10 |")).toBe(true)
			t.expect(has(m1.stdout, "| c0030 |")).toBe(false)
			t.expect(has(m1.stdout, "Stages for f0010.")).toBe(true)
			t.expect(has(m1.stdout, "Approvals for f0010: 1 (re-approvals 0).")).toBe(true)
			t.expect(has(m1.stdout, "| R0010 | 1 | 0 | second-order |")).toBe(true)
			t.expect(has(m1.stdout, "| f0010 | 50 | 50 | 1.00 |")).toBe(true)
			t.expect(has(m1.stdout, "| scope | 1 | 1 |")).toBe(true)
			t.expect(has(m1.stdout, "Rework = shipped defects / (shipped defects + features).")).toBe(true)
			t.expect(
				has(
					m1.stdout,
					'unrecorded spend: f0099 prep 1234 tokens, 12.5 min, claude-opus-4-6, note "dispatch z-design"'
				)
			).toBe(true)

			local mActive = fixture.exec(
				repo,
				goBin,
				{ "metrics", "--include-active" },
				{ env = { ZN_LIVE = "off" } }
			)
			t.expect(mActive.ok).toBe(true)
			t.expect(has(mActive.stdout, "| c0030 | chore |")).toBe(true)

			-- 4. .git-less sandbox (READ_ONLY GuardRepoRoot exemption; outside {top} so no parent .trackers/ triggers host.Locate N8)
			local tmpBase = process.env.TMPDIR or "/tmp"
			local sandbox = `{tmpBase}/c0552-nogit-sandbox`
			if fs.isDir(sandbox) then
				fs.removeDir(sandbox)
			end
			fs.writeDir(`{sandbox}/z-nile/.tracker/issues/done/f0010`)
			fs.writeFile(
				`{sandbox}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = "z-nile/.tracker"\n'
			)
			fs.writeFile(
				`{sandbox}/z-nile/.tracker/issues/done/f0010/f0010.md`,
				issueDoc("f0010", "feature", "", "20")
			)
			local mNoGit = process.exec(goBin, { "metrics" }, { cwd = sandbox, env = { ZN_LIVE = "off" } })
			fs.removeDir(sandbox)
			t.expect(mNoGit.ok).toBe(true)
			t.expect(has(mNoGit.stdout, "| f0010 | feature |")).toBe(true)
			t.expect(has(mNoGit.stdout, "no readable git history here:")).toBe(true)
		end
	)
end)
