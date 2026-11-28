--!strict
-- c0455 (one-time, run by check.sh only, never promoted): the prune's plan and writer in a tree built under
-- .cache/c0455-prune (tests/lib/engine's registry): the fixture's own files are the only ones written.
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local prune = require("./prune-lib")
local t = require("@tests/lib/t")

local ROOT = ".cache/c0455-prune"

local function lessonText(from: string?): string
	local fromLine = if from then `from: {from}\n` else ""
	return `---\ntitle: T\nwhen: both\ntags: [wiring]\ncheck: Is it pinned?\n{fromLine}---\nBody.\n`
end
local function put(path: string, text: string)
	local full = `{ROOT}/{path}`
	fs.writeDir(string.match(full, "^(.*)/[^/]+$") :: string)
	fs.writeFile(full, text)
end
local function build(files: { [string]: string })
	if fs.isDir(ROOT) then
		fs.removeDir(ROOT)
	end
	fs.writeDir(ROOT)
	engine.registry(ROOT)
	put("z-nile/skills/z-design/SKILL.md", "---\nname: z-design\ndescription: x\n---\n")
	for path, text in files do
		put(path, text)
	end
end
local function load(): lessons.Tree
	return lessons.load(ROOT)
end
local function note(id: string): string
	return `- note n{id} (erred z-design): {id}\n`
end
local function ids(plan: prune.Plan): { string }
	local out = {}
	for _, p in plan.prune do
		table.insert(out, p.id)
	end
	return out
end

local function noRestore(id: string): string
	error(`unexpected restore of {id}`)
end

local LES = "z-nile/skills/z-design/lessons"
local HARVEST = "z-nile/.tracker/rafts/R0010/harvest.md"

return t.spec("c0455 the prune", function(it)
	it(
		"prunes a lesson with no from and one citing item (twice by one item counts once) and nothing else",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[`{LES}/twice-one-item.md`] = lessonText(),
				[`{LES}/two-items.md`] = lessonText(),
				[`{LES}/old.md`] = lessonText("a user"),
				[`{LES}/frozen.md`] = lessonText(),
				[HARVEST] = note("z-design/once")
					.. note("z-design/twice-one-item")
					.. "- note again (erred z-design): z-design/twice-one-item\n"
					.. note("z-design/two-items")
					.. note("z-design/frozen"),
				["z-nile/.tracker/rafts/R0020/harvest.md"] = "- note b (erred z-design): z-design/two-items\n",
			})
			local plan = prune.plan(load(), { "z-design/frozen", "z-design/old" })
			t.expect(plan.stop).toEqual({})
			t.expect(ids(plan)).toEqual({ "z-design/once", "z-design/twice-one-item" })
			t.expect(plan.prune[1].items).toEqual({ "R0010" })
		end
	)

	it(
		"a lesson with a from: key that is not frozen, and a frozen id with no file, stop the write",
		function()
			build({ [`{LES}/old.md`] = lessonText("a user"), [HARVEST] = note("z-design/old") })
			local plan = prune.plan(load(), { "z-design/gone" })
			t.expect(#plan.stop).toBe(2)
			local ok = pcall(prune.apply, ROOT, load(), plan, noRestore)
			t.expect(ok).toBe(false)
			t.expect(fs.isFile(`{ROOT}/{LES}/old.md`)).toBe(true)
		end
	)

	it(
		"apply writes the ledger and the legacy list, deletes the pruned files and leaves every harvest.md byte for byte",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[`{LES}/frozen.md`] = lessonText("a user"),
				[HARVEST] = note("z-design/once") .. note("z-design/frozen"),
			})
			local before = fs.readFile(`{ROOT}/{HARVEST}`)
			local tree = load()
			prune.apply(ROOT, tree, prune.plan(tree, { "z-design/frozen" }), noRestore)
			t.expect(fs.readFile(`{ROOT}/{HARVEST}`)).toBe(before)
			t.expect(fs.isFile(`{ROOT}/{LES}/once.md`)).toBe(false)
			t.expect(fs.isFile(`{ROOT}/{LES}/frozen.md`)).toBe(true)
			t.expect(fs.readFile(`{ROOT}/{lessons.LEDGER_PATH}`)).toBe("z-design/once\tT\tpruned\tR0010\n")
			t.expect(fs.readFile(`{ROOT}/{lessons.LEGACY_PATH}`)).toBe("z-design/frozen\n")
			t.expect(lessons.check(load())).toEqual({})
		end
	)

	it("a second run keeps the first run's rows and adds the newcomer's", function()
		build({
			[`{LES}/once.md`] = lessonText(),
			[`{LES}/frozen.md`] = lessonText("a user"),
			[HARVEST] = note("z-design/once") .. note("z-design/frozen"),
		})
		local tree = load()
		prune.apply(ROOT, tree, prune.plan(tree, { "z-design/frozen" }), noRestore)
		put(`{LES}/late.md`, lessonText())
		put("z-nile/.tracker/rafts/R0030/harvest.md", note("z-design/late"))
		local again = load()
		local plan = prune.plan(again, { "z-design/frozen" })
		t.expect(ids(plan)).toEqual({ "z-design/late" })
		prune.apply(ROOT, again, plan, noRestore)
		t.expect(fs.readFile(`{ROOT}/{lessons.LEDGER_PATH}`))
			.toBe("z-design/once\tT\tpruned\tR0010\nz-design/late\tT\tpruned\tR0030\n")
		t.expect(lessons.check(load())).toEqual({})
	end)

	it(
		"a legacy file that is not the frozen list, or a graduated ledger id that is still a file, refuses the write",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[HARVEST] = note("z-design/once"),
				[lessons.LEGACY_PATH] = "z-design/other\n",
			})
			local tree = load()
			t.expect(pcall(prune.apply, ROOT, tree, prune.plan(tree, {}), noRestore)).toBe(false)
			build({
				[`{LES}/once.md`] = lessonText(),
				[HARVEST] = note("z-design/once"),
				[lessons.LEDGER_PATH] = "z-design/once\tT\tgraduated: z-design checklist\tR0010\n",
			})
			t.expect(#prune.plan(load(), {}).stop > 0).toBe(true)
		end
	)

	it(
		"a pruned lesson that gains a second citing item is revived: its file comes back and its row goes",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[`{LES}/frozen.md`] = lessonText("a user"),
				[HARVEST] = note("z-design/once") .. note("z-design/frozen"),
			})
			local tree = load()
			prune.apply(ROOT, tree, prune.plan(tree, { "z-design/frozen" }), noRestore)
			t.expect(fs.isFile(`{ROOT}/{LES}/once.md`)).toBe(false)
			put("z-nile/.tracker/rafts/R0040/harvest.md", note("z-design/once"))
			local again = load()
			local plan = prune.plan(again, { "z-design/frozen" })
			t.expect(plan.revive).toEqual({ "z-design/once" })
			prune.apply(ROOT, again, plan, function(): string
				return lessonText()
			end)
			t.expect(fs.isFile(`{ROOT}/{LES}/once.md`)).toBe(true)
			t.expect(fs.readFile(`{ROOT}/{lessons.LEDGER_PATH}`)).toBe("")
			t.expect(lessons.check(load())).toEqual({})
		end
	)

	it(
		"the audit fails a deleted from: lesson, a two-item lesson and an added or edited retired lesson, and passes the protocol's own lesson files",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[`{LES}/old.md`] = lessonText("a user"),
				[`{LES}/two.md`] = lessonText(),
				[HARVEST] = note("z-design/once") .. note("z-design/old") .. note("z-design/two"),
				["z-nile/.tracker/rafts/R0020/harvest.md"] = note("z-design/two"),
			})
			local base = load()
			local function now(ledger: string, legacy: string): lessons.Tree
				local tree = load()
				tree.ledger = ledger
				tree.legacy = legacy
				return tree
			end
			local row = "z-design/once\tT\tpruned\tR0010\n"
			t.expect(
				prune.audit(
					base,
					now(row, "z-design/old\n"),
					{ "z-design/once" },
					{ "z-design/new-lesson", "z-design/two" }
				)
			).toEqual({})
			local function has(problems: { string }, needle: string): boolean
				return string.find(table.concat(problems, "\n"), needle, 1, true) ~= nil
			end
			t.expect(
				has(
					prune.audit(base, now(row, ""), { "z-design/old" }, {}),
					"z-design/old: deleted with no ledger row"
				)
			).toBe(true)
			t.expect(
				has(
					prune.audit(
						base,
						now(row .. "z-design/old\tT\tpruned\tR0010\n", ""),
						{ "z-design/old" },
						{}
					),
					"from: key"
				)
			).toBe(true)
			t.expect(
				has(
					prune.audit(
						base,
						now(row .. "z-design/two\tT\tpruned\tR0010\n", ""),
						{ "z-design/two" },
						{}
					),
					"2 items"
				)
			).toBe(true)
			t.expect(
				has(prune.audit(base, now(row, "z-design/old\n"), {}, { "z-design/once" }), "added or edited")
			)
				.toBe(true)
			-- a note on a legacy lesson is the protocol's own write
			t.expect(prune.audit(base, now(row, "z-design/old\n"), {}, { "z-design/old" })).toEqual({})
		end
	)

	it(
		"a pruned file that main brought back: with a second item the rerun keeps it and drops the row, with one item it deletes it again",
		function()
			build({
				[`{LES}/once.md`] = lessonText(),
				[`{LES}/twice.md`] = lessonText(),
				[`{LES}/frozen.md`] = lessonText("a user"),
				[HARVEST] = note("z-design/once") .. note("z-design/twice") .. note("z-design/frozen"),
			})
			local tree = load()
			prune.apply(ROOT, tree, prune.plan(tree, { "z-design/frozen" }), noRestore)
			-- main edits both pruned files back; only twice gets a second citing item
			put(`{LES}/once.md`, lessonText() .. "edited\n")
			put(`{LES}/twice.md`, lessonText() .. "edited\n")
			put("z-nile/.tracker/rafts/R0040/harvest.md", note("z-design/twice"))
			local again = load()
			local plan = prune.plan(again, { "z-design/frozen" })
			t.expect(plan.stop).toEqual({})
			t.expect(plan.revive).toEqual({ "z-design/twice" })
			t.expect(plan.redelete).toEqual({ "z-design/once" })
			prune.apply(ROOT, again, plan, noRestore)
			t.expect(fs.isFile(`{ROOT}/{LES}/twice.md`)).toBe(true)
			t.expect(string.find(fs.readFile(`{ROOT}/{LES}/twice.md`), "edited", 1, true) ~= nil).toBe(true)
			t.expect(fs.isFile(`{ROOT}/{LES}/once.md`)).toBe(false)
			t.expect(fs.readFile(`{ROOT}/{lessons.LEDGER_PATH}`)).toBe("z-design/once\tT\tpruned\tR0010\n")
			t.expect(lessons.check(load())).toEqual({})
		end
	)

	it("a pruned file that main brought back with a from: key and one item stops the write", function()
		build({ [`{LES}/once.md`] = lessonText(), [HARVEST] = note("z-design/once") })
		local tree = load()
		prune.apply(ROOT, tree, prune.plan(tree, {}), noRestore)
		put(`{LES}/once.md`, lessonText("a user"))
		local again = load()
		local plan = prune.plan(again, {})
		t.expect(#plan.stop).toBe(1)
		t.expect(plan.redelete).toEqual({})
		t.expect(pcall(prune.apply, ROOT, again, plan, noRestore)).toBe(false)
		t.expect(fs.isFile(`{ROOT}/{LES}/once.md`)).toBe(true)
	end)
end)
