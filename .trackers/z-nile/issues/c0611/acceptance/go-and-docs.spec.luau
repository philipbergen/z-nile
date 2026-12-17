--!strict
-- c0611 AC4: Go quality gates (gofmt, go vet, sigguard, stdlib-only go.mod, doc comments on the new files' exported
-- identifiers, the approval guard, TestNativeGoCommands), the restated docs and .cache list, and the two promoted specs
-- c0611 narrows (c0191/hooks, c0524/gate-and-hooks): they must exist, be narrowed as the Overrides line says, and start
-- no real zn. Missing promoted specs fail here (R0322 final-review-001 F1: no `if fs.isFile` pass); check.sh's AC4 line
-- also runs both of them.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-quality`
local ACC_PREFIX = "z-nile/" .. "tests/" .. "acceptance/"

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, from: string, to: string): string
	local a = string.find(text, from, 1, true)
	t.assert(a ~= nil, `missing section {from}`)
	local b = string.find(text, to, (a :: number) + #from, true)
	t.assert(b ~= nil, `missing section end {to}`)
	return string.sub(text, a :: number, (b :: number) - 1)
end

local function checkExportedDocs(relFiles: { string }): { string }
	local missing: { string } = {}
	for _, rel in relFiles do
		local lines = string.split(read(rel), "\n")
		for idx, line in lines do
			local name = string.match(line, "^func%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^func%s+%b()%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^type%s+([A-Z][A-Za-z0-9_]*)%s+")
				or string.match(line, "^const%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^var%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^%s+([A-Z][A-Za-z0-9_]*)%s+[A-Za-z]+%s*=%s*iota")
			if name then
				local prev = if idx > 1 then lines[idx - 1] else ""
				if not string.match(prev, "^%s*//") then
					table.insert(missing, `{rel}:{idx} {name}`)
				end
			end
		end
	end
	return missing
end

-- active Luau lines: no comment-only lines (a commented-out assertion is not a pin)
local function noCommentedExpect(text: string): boolean
	for line in string.gmatch(pin.normalise(text), "[^\n]+") do
		if string.match(line, "%-%-.*t%.expect%(") or string.match(line, "%-%-.*t%.assert%(") then
			return false
		end
	end
	return true
end

return t.spec("c0611 AC4 Go quality gates, restated docs and the narrowed promoted specs", function(it)
	it(
		"gofmt, vet, sigguard, stdlib-only go.mod, doc comments, approval guard, TestNativeGoCommands",
		function()
			local goMod = read("z-nile/go/go.mod")
			t.expect(has(goMod, "module znile")).toBe(true)
			t.expect(string.match(goMod, "\nrequire[%s(]") == nil).toBe(true)

			t.expect(checkExportedDocs({
				"z-nile/go/internal/cmd/hook/hook.go",
				"z-nile/go/internal/cmd/hook/postedit.go",
				"z-nile/go/internal/cmd/hook/poststeps.go",
				"z-nile/go/internal/cmd/hook/sessionend.go",
				"z-nile/go/internal/host/gitplaces.go",
				"z-nile/go/internal/host/gitindex.go",
				"z-nile/go/internal/cmd/query/list.go",
				"z-nile/go/internal/cmd/query/frontcache.go",
				"z-nile/go/internal/cmd/cli/status.go",
			})).toEqual({})

			local godir = `{BASE}/go`
			if fs.isDir(godir) then
				fs.removeDir(godir)
			end
			fs.writeDir(BASE)
			t.assert(process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir }).ok, "cp z-nile/go")
			local env = {
				GOCACHE = `{HERE}/.cache/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				GOFLAGS = "-buildvcs=false",
				CGO_ENABLED = "0",
			}
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
			t.expect(fmtRes.stdout).toBe("")
			local vet = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			t.assert(vet.ok, `go vet ./... failed ({vet.code}):\n{vet.stdout}\n{vet.stderr}`)
			local sig = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = godir, env = env })
			t.assert(sig.ok, `sigguard failed ({sig.code}):\n{sig.stdout}\n{sig.stderr}`)
			for _, case in
				{
					{ pkg = "./internal/web", name = "TestNoGoSourceRecordsAnApproval" },
					{ pkg = "./cmd/zn", name = "TestNativeGoCommands" },
				}
			do
				local listed = process.exec(
					"go",
					{ "test", "-list", `^{case.name}$`, case.pkg },
					{ cwd = godir, env = env }
				)
				t.assert(listed.ok and has(listed.stdout, case.name), `{case.pkg} has no test {case.name}`)
				local r = process.exec(
					"go",
					{ "test", "-count=1", "-run", `^{case.name}$`, case.pkg },
					{ cwd = godir, env = env }
				)
				t.assert(r.ok, `{case.name} failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			end
		end
	)

	it("cachepaths, usage and skills restate the hooks and the cache", function()
		local cp = read("z-nile/tests/lib/cachepaths.luau")
		t.expect(has(cp, '["scripts/hooks/post-steps.sh"]')).toBe(false)
		t.expect(has(cp, "z-nile/go/internal/cmd/hook/poststeps.go")).toBe(true)
		t.expect(has(cp, "z-nile/go/internal/cmd/query/frontcache.go")).toBe(true)

		t.expect(has(read("z-nile/go/cmd/zn/main.go"), "hook <pre-bash|post-edit|post-steps|session-end>"))
			.toBe(true)

		local rules = read("z-nile/skills/zz-rules/SKILL.md")
		t.expect(has(section(rules, "## Worktrees", "\n## "), "`hook`")).toBe(true)
		t.expect(has(section(rules, "## Other commands", "\n## "), "./zn hook")).toBe(true)

		local arch = read("z-nile/skills/zz-arch/SKILL.md")
		t.expect(has(arch, "internal/cmd/hook")).toBe(true)
		t.expect(has(arch, "gitindex.go")).toBe(true)
		t.expect(has(arch, "list-front.v1")).toBe(true)

		local test = read("z-nile/skills/zz-test/SKILL.md")
		t.expect(has(test, "zn hook")).toBe(true)
		t.expect(has(test, ".cache/zn/list-front.v1")).toBe(true)
	end)

	it("the promoted c0191 and c0524 specs exist, are narrowed as Overrides says, and pass", function()
		-- c0191: the stand-in zn answers `hook pre-bash` and `hook session-end`; the CPU limits stay pinned; the
		-- retired calls are gone; no case starts a real zn
		local c0191 = read(`{ACC_PREFIX}{renamed.id("c0191")}/hooks.spec.luau`)
		t.expect(has(c0191, "hook pre-bash")).toBe(true)
		t.expect(has(c0191, "hook session-end")).toBe(true)
		t.expect(has(c0191, "ulimit -t")).toBe(true)
		t.expect(has(c0191, '"15\\n"')).toBe(true)
		t.expect(has(c0191, "reap --session-end")).toBe(false)
		t.expect(has(c0191, "guard-bash")).toBe(false)
		for _, realZn in { "ZN_PREBUILT_ZN", "ZN_GO_BIN", "{root}/zn", "{root}/.cache/bin/zn" } do
			t.assert(not has(c0191, realZn), `c0191/hooks.spec.luau reaches a real zn through {realZn}`)
		end
		t.expect(noCommentedExpect(c0191)).toBe(true)

		-- c0524: must exist (c0611 depends on c0524 and is readied only after it is done)
		local c0524Rel = `{ACC_PREFIX}{renamed.id("c0524")}/gate-and-hooks.spec.luau`
		t.assert(
			fs.isFile(`{TOP}/{c0524Rel}`),
			`{c0524Rel} is missing: c0611 builds only on a main where c0524 is done and its specs are promoted`
		)
		local c0524 = fs.readFile(`{TOP}/{c0524Rel}`)
		local function escape(text: string): string
			return (string.gsub(text, "[%-%.%(%)%+%*%?%[%]%^%$%%]", "%%%0"))
		end
		-- a pin of the shape t.expect(has(activeText("<file>"), "<word>")).toBe(<want>)
		local function pinned(file: string, word: string, want: string): boolean
			local pat = escape(file) .. '"%)%s*,%s*"' .. escape(word) .. '"%)%)%s*%.toBe%(' .. want .. "%)"
			return string.find(c0524, pat) ~= nil
		end
		t.expect(pinned("scripts/hooks/pre-bash.sh", "hook pre-bash", "true")).toBe(true)
		t.expect(pinned("scripts/hooks/pre-bash.sh", "guard-bash", "true")).toBe(false)
		t.expect(pinned("scripts/hooks/post-edit.sh", "perl", "false")).toBe(true)
		t.expect(pinned("scripts/hooks/post-edit.sh", "hook post-edit", "true")).toBe(true)
		t.expect(pinned("scripts/hooks/session-end.sh", "perl", "false")).toBe(true)
		t.expect(pinned("scripts/hooks/session-end.sh", "hook session-end", "true")).toBe(true)
		t.expect(pinned("scripts/hooks/post-edit.sh", "perl", "true")).toBe(false)
		t.expect(pinned("scripts/hooks/session-end.sh", "perl", "true")).toBe(false)
		-- fence.sh keeps its inline perl pin
		t.expect(string.find(c0524, 'has%(fenceSh,%s*"perl"%)%)%s*%.toBe%(true%)') ~= nil).toBe(true)
		t.expect(noCommentedExpect(c0524)).toBe(true)
	end)
end)
