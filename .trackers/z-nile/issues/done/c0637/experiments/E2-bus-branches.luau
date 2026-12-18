--!strict
-- E2 (c0637): the f0617 branches of the five narrowed specs never run on today's tooling, so exercise them here
-- against a throwaway repository under $TMPDIR holding fabricated orphan refs/zn/state/{status,spend} commits
-- in f0617's schema. Run: ./zn run --time 300 -- lune run <this file> -- <narrowed.spec.luau>
-- Writes only under $TMPDIR/c0637-e2.
local fs = require("@lune/fs")
local process = require("@lune/process")

local SPEC = (if process.args[1] == "--" then process.args[2] else process.args[1])
	or error("usage: E2-bus-branches.luau <narrowed.spec.luau>")
local TMP = (string.gsub(process.env.TMPDIR or "/tmp", "/$", ""))
local ROOT = `{TMP}/c0637-e2`
if fs.isDir(ROOT) then
	fs.removeDir(ROOT)
end
fs.writeDir(ROOT)

local GIT_ENV = {
	GIT_CONFIG_GLOBAL = "/dev/null",
	GIT_CONFIG_SYSTEM = "/dev/null",
	GIT_AUTHOR_NAME = "e2",
	GIT_AUTHOR_EMAIL = "e2@example.invalid",
	GIT_COMMITTER_NAME = "e2",
	GIT_COMMITTER_EMAIL = "e2@example.invalid",
}

local function git(dir: string, args: { string }, stdin: string?): string
	local r = process.exec("git", args, { cwd = dir, env = GIT_ENV, stdio = { stdin = stdin } } :: any)
	if not r.ok then
		error(`git {table.concat(args, " ")}: {r.stderr}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local fails = 0
local function expect(label: string, got: boolean, want: boolean)
	print(`{if got == want then "ok  " else "FAIL"} {label}: got {got}, want {want}`)
	if got ~= want then
		fails += 1
	end
end

-- a bare origin whose main holds f0001 (status new) and c0010; refs/zn/state/* are orphan commits
local bare = `{ROOT}/origin.git`
local work = `{ROOT}/work`
git(ROOT, { "init", "-q", "-b", "main", work })
fs.writeDir(`{work}/.trackers/up/issues/f0001`)
fs.writeFile(
	`{work}/.trackers/up/issues/f0001/f0001.md`,
	"---\nid: f0001\nstatus: new-amber-otter-lynx\n---\n"
)
fs.writeDir(`{work}/.trackers/z-nile/issues/c0010`)
fs.writeFile(
	`{work}/.trackers/z-nile/issues/c0010/c0010.md`,
	"---\nid: c0010\nstatus: new-amber-otter-lynx\n---\n"
)
git(work, { "add", "-A" })
git(work, { "commit", "-qm", "seed" })
git(ROOT, { "clone", "-q", "--bare", work, bare }) -- no push: the z-nile git wrapper refuses one to main
local fBlob = git(work, { "rev-parse", "main:.trackers/up/issues/f0001/f0001.md" })
local cBlob = git(work, { "rev-parse", "main:.trackers/z-nile/issues/c0010/c0010.md" })

local function orphan(dir: string, ref: string, files: { [string]: string })
	-- index-free: one blob per file, nested trees built bottom-up with mktree
	local function tree(prefix: string): string
		local entries: { string } = {}
		local subdirs: { [string]: boolean } = {}
		for path, body in files do
			if string.sub(path, 1, #prefix) == prefix then
				local rest = string.sub(path, #prefix + 1)
				local slash = string.find(rest, "/", 1, true)
				if slash then
					subdirs[string.sub(rest, 1, slash - 1)] = true
				else
					local blob = git(dir, { "hash-object", "-w", "--stdin" }, body)
					table.insert(entries, `100644 blob {blob}\t{rest}`)
				end
			end
		end
		for name in subdirs do
			table.insert(entries, `040000 tree {tree(prefix .. name .. "/")}\t{name}`)
		end
		table.sort(entries)
		return git(dir, { "mktree" }, table.concat(entries, "\n") .. "\n")
	end
	local commit = git(dir, { "commit-tree", tree(""), "-m", "state" })
	git(dir, { "update-ref", ref, commit })
end

local function statusJson(id: string, state: string, blob: string, unblocked: boolean): string
	local lines = {
		"{",
		'  "version": 1,',
		`  "id": "{id}",`,
		`  "state": "{state}",`,
		`  "stamp": "{state}-quiet-copper-falcon",`,
		`  "base_doc_blob": "{blob}",`,
		'  "updated_at": 1797400000.123,',
		'  "actor": "agent:e2",',
	}
	if unblocked then
		table.insert(lines, '  "via": "status",')
		table.insert(lines, '  "unblocked": [{"when": "2026-12-15 20:15", "actor": "human:e2"}]')
	else
		table.insert(lines, '  "via": "status"')
	end
	table.insert(lines, "}")
	table.insert(lines, "")
	return table.concat(lines, "\n")
end

-- 1. Go: the cmd-dispatch hunk, compiled and run as written in narrowed.spec.luau
local specText = fs.readFile(SPEC)
local at = string.find(specText, 'label = "host-preparing-stamp"', 1, true) :: number
local _, newStart = string.find(specText, "new = [==[", at, true)
local e0 = string.find(specText, "]==]", newStart, true) :: number
local snippet = string.sub(specText, (newStart :: number) + 1, e0 - 1)
local mod = `{ROOT}/gomod`
fs.writeDir(mod)
fs.writeFile(`{mod}/go.mod`, "module e2\n\ngo 1.21\n")
fs.writeFile(
	`{mod}/e2_test.go`,
	table.concat({
		"package e2",
		'import ("os"; "os/exec"; "strings"; "testing")',
		"func gitOut(t *testing.T, dir string, args ...string) string {",
		'\tout, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()',
		'\tif err != nil { t.Fatalf("git %v: %v", args, err) }',
		"\treturn strings.TrimSpace(string(out))",
		"}",
		"func TestSnippet(t *testing.T) {",
		'\tbare := os.Getenv("E2_BARE")',
		snippet,
		"}",
		"",
	}, "\n")
)
local function goCase(label: string, want: boolean)
	local r = process.exec("go", { "test", "-count=1", "./..." }, {
		cwd = mod,
		env = { E2_BARE = bare, GOFLAGS = "-mod=mod", GOTOOLCHAIN = "local", GOTELEMETRY = "off" },
	})
	-- a refusal must be the snippet's own error, never a build failure
	local why = r.stdout .. r.stderr
	expect(`go {label}`, r.ok, want)
	if not want then
		expect(`go {label} (its own error)`, has(why, "both missing preparing status on f0001"), true)
	end
end
goCase("no bus ref, main says new: refuses", false)
orphan(
	bare,
	"refs/zn/state/status",
	{ ["items/f0001.json"] = statusJson("f0001", "preparing", fBlob, false) }
)
goCase("bus preparing on the current blob: passes", true)
orphan(
	bare,
	"refs/zn/state/status",
	{ ["items/f0001.json"] = statusJson("f0001", "preparing", cBlob, false) }
)
goCase("bus preparing on a stale blob (superseded): refuses", false)
orphan(bare, "refs/zn/state/status", { ["items/f0001.json"] = statusJson("f0001", "new", fBlob, false) })
goCase("bus says new: refuses", false)

-- 2. c0522/parity-cmds: unblocked on the bus when main has no provenance.md
orphan(bare, "refs/zn/state/status", { ["items/c0010.json"] = statusJson("c0010", "new", cBlob, true) })
local prov = process.exec(
	"git",
	{ "show", "main:.trackers/z-nile/issues/c0010/provenance.md" },
	{ cwd = bare, env = GIT_ENV }
)
expect(
	"parity: main has no provenance.md, so the bus branch runs",
	not (prov.ok and has(prov.stdout, "| unblocked |")),
	true
)
local rec = git(bare, { "show", "refs/zn/state/status:items/c0010.json" })
expect("parity: state new", string.match(rec, '"state"%s*:%s*"([^"]+)"') == "new", true)
expect("parity: unblocked present", has(rec, '"unblocked"'), true)
orphan(bare, "refs/zn/state/status", { ["items/c0010.json"] = statusJson("c0010", "new", cBlob, false) })
expect(
	"parity: a record with no unblocked fails",
	has(git(bare, { "show", "refs/zn/state/status:items/c0010.json" }), '"unblocked"'),
	false
)

-- 3. c0552/parity-cmds: the prep row read from refs/zn/state/spend:items/c0010/<writer>.tsv, nothing on origin
local header = "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
local row = "2026-12-15 20:15\tparity-run\t0\t0\ttest\t\t\t2.000\t0.500\t\t2.000\t\n"
orphan(work, "refs/zn/state/spend", { ["items/c0010/host-00000001.tsv"] = header .. row })
local names = git(work, { "ls-tree", "--name-only", "refs/zn/state/spend", "items/c0010/" })
local busFiles = string.split(names, "\n")
expect("spend: one writer file", names ~= "" and #busFiles == 1, true)
local tsv = git(work, { "show", `refs/zn/state/spend:{busFiles[1]}` })
expect("spend: the row reads back", has(tsv, "\tparity-run\t0\t0\ttest\t"), true)
expect("spend: origin holds no spend ref", git(bare, { "for-each-ref", "refs/zn/state/spend" }) == "", true)
local none = git(work, { "ls-tree", "--name-only", "refs/zn/state/spend", "items/c0099/" })
expect('spend: another item lists nothing (the names ~= "" check fails)', none == "", true)

-- 4. c0467/slim-skills: the Claim it line, today's wording and an f0617 wording, and an unrelated one
local function claimOk(s1: string): boolean
	local claimLine = string.match(s1, "%- %*%*Claim it%*%*:[^\n]+") or ""
	return has(claimLine, "- **Claim it**: `./zn status <id> preparing`")
		and (has(claimLine, "publishes the claim on `origin/main` at once") or has(
			claimLine,
			"`refs/zn/state/status`"
		))
		and has(claimLine, "run it before drafting.")
end
expect(
	"slim: today's line",
	claimOk(
		"\n- **Claim it**: `./zn status <id> preparing` publishes the claim on `origin/main` at once; run it before drafting.\n"
	),
	true
)
expect(
	"slim: an f0617 line",
	claimOk(
		"\n- **Claim it**: `./zn status <id> preparing` publishes the claim on `refs/zn/state/status` at once, off `main`; run it before drafting.\n"
	),
	true
)
expect(
	"slim: a line naming neither",
	claimOk("\n- **Claim it**: `./zn status <id> preparing` records the claim; run it before drafting.\n"),
	false
)
expect("slim: no Claim it line", claimOk("\n- **Claim**: something\n"), false)

-- 5. c0117/docs: the Dispatch Spend bullet once the zn-dispatch row is gone
local function spendOk(d: string): boolean
	local spendBullet = string.match(d, "\n%- %*%*Spend%.%*%*[^\n]+") or ""
	return has(spendBullet, "`refs/zn/state/spend`") and not has(spendBullet, "on the `zn-dispatch` branch")
end
expect(
	"docs: an f0617 Spend bullet",
	spendOk(
		"\n- **Spend.** The dispatcher writes each step's measured row itself: a row on `refs/zn/state/spend`.\n"
	),
	true
)
expect(
	"docs: today's Spend bullet without the row",
	spendOk(
		"\n- **Spend.** The dispatcher writes ... a row in `spend.d/<writer>.tsv` on the `zn-dispatch` branch.\n"
	),
	false
)
expect(
	"docs: a bullet naming both",
	spendOk("\n- **Spend.** a row on `refs/zn/state/spend`, once on the `zn-dispatch` branch.\n"),
	false
)

print(if fails == 0 then "E2 PASSED" else `E2 FAILED: {fails}`)
process.exit(if fails == 0 then 0 else 1)
