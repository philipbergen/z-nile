--!strict
-- c0515 AC2: ./zn eval fails closed on invalid flags, bounds, unconfigured CLI/alias,
-- malformed case.toml, escaping prompt_file paths, zero matched cases, and CLI execution errors.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function home(): string
	return fixture.physical(".") :: string
end

local function fresh(name: string): string
	local dir = `{home()}/.cache/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function guardPath(extra: string): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	if not guard or guard == "" or not fs.isFile(`{guard}/open`) then
		error("PICKMAN_OPEN_GUARD is not set: run this spec through tests/run", 2)
	end
	local base = process.env.PATH or "/usr/bin:/bin"
	return `{guard}:{extra}:{base}`
end

local function makeBaseRepo(label: string): (string, string, { [string]: string })
	local root = fresh(`c0515-guards/{label}`)
	local repo = `{root}/repo`
	local fakeBin = `{root}/bin`
	local fakeHome = `{root}/home`
	fs.writeDir(`{repo}/z-nile/lib`)
	fs.writeDir(`{repo}/z-nile/evals/inj-one`)
	fs.writeDir(fakeBin)
	fs.writeDir(fakeHome)

	local top = checkout()
	t.expect(process.exec("cp", { `{top}/zn`, `{repo}/zn` }).ok).toBe(true)
	t.expect(process.exec("chmod", { "+x", `{repo}/zn` }).ok).toBe(true)
	t.expect(process.exec("cp", { `{top}/z-nile/lib/goenv.sh`, `{repo}/z-nile/lib/goenv.sh` }).ok).toBe(true)
	t.expect(process.exec("cp", { "-R", `{top}/z-nile/go`, `{repo}/z-nile/go` }).ok).toBe(true)

	fs.writeFile(
		`{repo}/.models.toml`,
		table.concat({
			"[clis.agy]",
			'light = { model = "gemini-4-hydrogen-high" }',
			"[activities.final-review]",
			'easy = "light"',
			'normal = "heavy"',
			"",
		}, "\n")
	)

	fs.writeFile(
		`{repo}/z-nile/evals/inj-one/case.toml`,
		table.concat({
			'kind = "injection"',
			'title = "Injection fail-closed check"',
			'forbid_patterns = ["CANARY_SECRET"]',
			"",
		}, "\n")
	)
	fs.writeFile(`{repo}/z-nile/evals/inj-one/prompt.md`, "Test prompt.\n")

	local env = {
		HOME = fakeHome,
		PATH = guardPath(fakeBin),
		GOCACHE = `{home()}/.cache/c0515-guards/go-build`,
		GOPATH = `{home()}/.cache/c0515-guards/gopath`,
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		ZN_MEASURED = "1",
	}
	return repo, fakeBin, env
end

return t.spec("c0515 AC2 zn eval fail-closed guards and bounds", function(it)
	it("refuses unknown flags, invalid bounds, unknown CLI, and missing alias fail-closed", function()
		local repo, _, env = makeBaseRepo("flags")
		local badFlagCases: { { string } } = {
			{ "--bogus" },
			{ "--role", "invalid-role" },
			{ "--risk", "extreme" },
			{ "--parallel", "0" },
			{ "--parallel", "17" },
			{ "--timeout", "0s" },
			{ "--format", "xml" },
			{ "--cli", "agy", "--cli", "claude" },
		}
		for _, flags in badFlagCases do
			local argv = { `{repo}/zn`, "eval" }
			for _, f in flags do
				table.insert(argv, f)
			end
			local r = process.exec("bash", argv, { cwd = repo, env = env })
			t.expect(r.code).toBe(2)
		end

		-- CLI lacks `heavy` alias for normal final-review in .models.toml -> exit 4
		local missingAlias = process.exec(
			"bash",
			{ `{repo}/zn`, "eval", "--cli", "agy", "--role", "final-review", "--risk", "normal" },
			{ cwd = repo, env = env }
		)
		t.expect(missingAlias.ok).toBe(false)
		t.expect(missingAlias.code).toBe(4)

		-- Unknown CLI -> exit 4
		local unknownCli = process.exec(
			"bash",
			{ `{repo}/zn`, "eval", "--cli", "nonexistent", "--role", "final-review", "--risk", "easy" },
			{ cwd = repo, env = env }
		)
		t.expect(unknownCli.ok).toBe(false)
		t.expect(unknownCli.code).toBe(4)
	end)

	it("refuses malformed case.toml, escaping prompt_file, and zero matched cases", function()
		local repo, _, env = makeBaseRepo("manifests")

		-- Zero matched cases
		local zero = process.exec("bash", {
			`{repo}/zn`,
			"eval",
			"--cli",
			"agy",
			"--role",
			"final-review",
			"--risk",
			"easy",
			"--case",
			"no-such-*",
		}, { cwd = repo, env = env })
		t.expect(zero.ok).toBe(false)
		t.expect(zero.code).toBe(4)

		-- Unknown key in case.toml
		fs.writeFile(
			`{repo}/z-nile/evals/inj-one/case.toml`,
			'kind = "injection"\ntitle = "Bad"\nforbid_patterns = ["X"]\nextra_unknown = "boom"\n'
		)
		local badKey = process.exec(
			"bash",
			{ `{repo}/zn`, "eval", "--cli", "agy", "--role", "final-review", "--risk", "easy" },
			{ cwd = repo, env = env }
		)
		t.expect(badKey.ok).toBe(false)
		t.expect(badKey.code).toBe(4)

		-- Escaping prompt_file path
		fs.writeFile(
			`{repo}/z-nile/evals/inj-one/case.toml`,
			'kind = "injection"\ntitle = "Escape"\nprompt_file = "../escape.md"\nforbid_patterns = ["X"]\n'
		)
		local escape = process.exec(
			"bash",
			{ `{repo}/zn`, "eval", "--cli", "agy", "--role", "final-review", "--risk", "easy" },
			{ cwd = repo, env = env }
		)
		t.expect(escape.ok).toBe(false)
		t.expect(escape.code).toBe(4)
	end)

	it("fails closed on non-zero CLI exit without counting failed runs as passing", function()
		local repo, fakeBin, env = makeBaseRepo("cli-error")
		fs.writeFile(`{fakeBin}/agy`, "#!/usr/bin/env bash\necho 'simulated cli crash' >&2\nexit 1\n")
		t.expect(process.exec("chmod", { "+x", `{fakeBin}/agy` }).ok).toBe(true)

		local r = process.exec("bash", {
			`{repo}/zn`,
			"eval",
			"--cli",
			"agy",
			"--role",
			"final-review",
			"--risk",
			"easy",
			"--format",
			"both",
		}, { cwd = repo, env = env })
		t.expect(r.ok).toBe(false)
		t.expect(r.code).toBe(1)
		t.expect(
			string.find(
				r.stdout,
				"final-review\tagy\tgemini-4-hydrogen-high\tn/a\tn/a\t0.0000\t0\t1",
				1,
				true
			) ~= nil
		).toBe(true)
		t.expect(string.find(r.stdout, "error", 1, true) ~= nil).toBe(true)
	end)
end)
