--!strict
-- f0484 AC2: pure tests for bridges.toml parsing, source classification, Markdown/Obsidian/Notion/Docs
-- normalization, bounded diffs, and bridge-ledger.tsv / bridge-drift state.
local bridgeledger = require("@znile/engine/bridgeledger")
local bridgemd = require("@znile/engine/bridgemd")
local bridges = require("@znile/engine/bridges")
local t = require("@tests/lib/t")

return t.spec("f0484 pure bridge config, markdown normalizer, and ledger", function(it)
	it("parses valid bridges.toml and refuses unknown, duplicate, or token-bearing keys", function()
		local cfg, err = bridges.parse(
			[[
[linear]
enabled = true
label = "zn"
folder = "ENG"

[notion]
enabled = true
label = "sync"

[docs]
enabled = false
folder = "fld_123"

[obsidian]
enabled = true
]],
			"pickman/.tracker/bridges.toml"
		)
		t.expect(err).toBe(nil)
		t.expect(cfg ~= nil).toBe(true)
		t.expect(bridges.isEnabled(cfg)).toBe(true)
		t.expect(bridges.allowsComment(cfg, "linear", { labels = { "zn" }, folders = {} })).toBe(true)
		t.expect(bridges.allowsComment(cfg, "linear", { labels = {}, folders = { "ENG" } })).toBe(true)
		t.expect(bridges.allowsComment(cfg, "linear", { labels = { "other" }, folders = { "OPS" } }))
			.toBe(false)
		t.expect(bridges.allowsComment(cfg, "docs", { labels = {}, folders = { "fld_123" } })).toBe(false)
		t.expect(bridges.allowsComment(cfg, "obsidian", { labels = { "zn" }, folders = { "ENG" } }))
			.toBe(false)
		t.expect(bridges.allowsComment(cfg, "github", { labels = {}, folders = {} })).toBe(false)

		local offCfg, offErr = bridges.parse("[linear]\nenabled = false\n", "bridges.toml")
		t.expect(offErr).toBe(nil)
		t.expect(bridges.isEnabled(offCfg)).toBe(false)

		local _, badToken = bridges.parse('[linear]\nenabled = true\ntoken = "lin_secret"\n', "bridges.toml")
		t.expect(badToken ~= nil).toBe(true)
		local _, badApiKey = bridges.parse('[notion]\nenabled = true\napi_key = "secret"\n', "bridges.toml")
		t.expect(badApiKey ~= nil).toBe(true)
		local _, badUnknown = bridges.parse('[linear]\nenabled = true\nextra = "x"\n', "bridges.toml")
		t.expect(badUnknown ~= nil).toBe(true)
		local _, badDup =
			bridges.parse('[linear]\nenabled = true\nlabel = "a"\nlabel = "b"\n', "bridges.toml")
		t.expect(badDup ~= nil).toBe(true)
		local _, badTable = bridges.parse("[slack]\nenabled = true\n", "bridges.toml")
		t.expect(badTable ~= nil).toBe(true)
		local _, badType = bridges.parse('[linear]\nenabled = "yes"\n', "bridges.toml")
		t.expect(badType ~= nil).toBe(true)
		local _, badObsLabel = bridges.parse('[obsidian]\nenabled = true\nlabel = "zn"\n', "bridges.toml")
		t.expect(badObsLabel ~= nil).toBe(true)
	end)

	it(
		"classifies Linear, Notion, Google Docs, Markdown/Obsidian, GitHub, and rejects plain prose",
		function()
			local lin = bridgemd.detect("  ENG-123  ")
			t.expect(lin ~= nil and lin.kind == "linear" and lin.key == "ENG-123").toBe(true)
			local linUrl = bridgemd.detect("https://linear.app/acme/issue/ENG-456/fix-bug")
			t.expect(linUrl ~= nil and linUrl.kind == "linear" and linUrl.key == "ENG-456").toBe(true)

			local notUrl =
				bridgemd.detect("https://www.notion.so/acme/My-Idea-0123456789abcdef0123456789abcdef")
			t.expect(notUrl ~= nil and notUrl.kind == "notion").toBe(true)
			local notSite =
				bridgemd.detect("https://acme.notion.site/Spec?p=0123456789abcdef0123456789abcdef")
			t.expect(notSite ~= nil and notSite.kind == "notion").toBe(true)

			local docUrl =
				bridgemd.detect("https://docs.google.com/document/d/1AbCdEfGhIjKlMnOpQrStUvWxYz/edit")
			t.expect(docUrl ~= nil and docUrl.kind == "docs" and docUrl.key == "1AbCdEfGhIjKlMnOpQrStUvWxYz")
				.toBe(true)

			local ghUrl = bridgemd.detect("https://github.com/acme/repo/issues/42")
			t.expect(ghUrl ~= nil and ghUrl.kind == "github").toBe(true)
			local ghHash = bridgemd.detect("#42")
			t.expect(ghHash ~= nil and ghHash.kind == "github" and ghHash.key == "42").toBe(true)

			local mdPath = bridgemd.detect("./notes/obsidian-idea.md", "/tmp/work")
			t.expect(mdPath ~= nil and mdPath.kind == "obsidian").toBe(true)
			local mkPath = bridgemd.detect("ideas/spec.markdown", "/tmp/work")
			t.expect(mkPath ~= nil and mkPath.kind == "obsidian").toBe(true)

			t.expect(bridgemd.detect("Just a plain idea sentence.")).toBe(nil)
			t.expect(bridgemd.detect("c0485")).toBe(nil)
			t.expect(bridgemd.detect("ENG-123\nsecond line")).toBe(nil)
			t.expect(bridgemd.detect("   ")).toBe(nil)
		end
	)

	it(
		"normalizes Markdown/Obsidian, Notion blocks, and Google Docs dropping images, embeds, comments, and styling",
		function()
			local mdRaw = table.concat({
				"---",
				"title: Obsidian Idea",
				"tags: [draft, secret-meta]",
				"cssclass: wide",
				"---",
				"",
				"# Obsidian Idea",
				"",
				"%% private obsidian comment %%",
				"<!-- html comment -->",
				"<style>.x { color: red; }</style>",
				"<script>alert(1)</script>",
				'<iframe src="https://embed.example/frame"></iframe>',
				"",
				"## Context",
				"",
				"![alt](https://example.com/pic.png)",
				"![[Embedded Diagram.png]]",
				"- First item with [[Target Page|link text]]",
				"1. Ordered item with [ext](https://example.com)",
				"- [ ] Task item",
				'<span style="color:red">Important</span> detail.',
			}, "\n")
			local norm = bridgemd.normalizeMarkdown("Obsidian Idea", mdRaw)
			local _, titleCount = string.gsub(norm, "# Obsidian Idea", "")
			t.expect(titleCount).toBe(1)
			t.expect(string.find(norm, "## Context", 1, true) ~= nil).toBe(true)
			t.expect(string.find(norm, "- First item with [link text](Target Page)", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(norm, "1. Ordered item with [ext](https://example.com)", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(norm, "- [ ] Task item", 1, true) ~= nil).toBe(true)
			t.expect(string.find(norm, "Important detail.", 1, true) ~= nil).toBe(true)
			t.expect(string.find(norm, "secret-meta", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "private obsidian", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "html comment", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "pic.png", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "Embedded Diagram", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "color: red", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "alert(1)", 1, true) == nil).toBe(true)
			t.expect(string.find(norm, "embed.example", 1, true) == nil).toBe(true)

			local notionBlocks: { any } = {
				{ type = "heading_2", heading_2 = { rich_text = { { plain_text = "Goals" } } } } :: any,
				{ type = "image", image = { external = { url = "https://img.example/a.png" } } } :: any,
				{ type = "embed", embed = { url = "https://embed.example/x" } } :: any,
				{
					type = "bulleted_list_item",
					bulleted_list_item = {
						rich_text = {
							{ plain_text = "Read " } :: any,
							{ plain_text = "RFC", href = "https://example.com/rfc" } :: any,
						} :: { any },
					},
				} :: any,
			}
			local notionSnap = bridgemd.normalizeNotion("Notion Spec", notionBlocks)
			t.expect(string.find(notionSnap, "# Notion Spec", 1, true) ~= nil).toBe(true)
			t.expect(string.find(notionSnap, "## Goals", 1, true) ~= nil).toBe(true)
			t.expect(string.find(notionSnap, "- Read [RFC](https://example.com/rfc)", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(notionSnap, "a.png", 1, true) == nil).toBe(true)
			t.expect(string.find(notionSnap, "embed.example", 1, true) == nil).toBe(true)

			local docsSnap = bridgemd.normalizeDocs({
				title = "Docs Plan",
				body = {
					content = {
						{
							paragraph = {
								paragraphStyle = { namedStyleType = "HEADING_1" },
								elements = { { textRun = { content = "Overview\n" } } :: any } :: { any },
							},
						},
						{
							paragraph = {
								paragraphStyle = { namedStyleType = "NORMAL_TEXT" },
								bullet = { listId = "l1", nestingLevel = 0 },
								elements = {
									{ textRun = { content = "See " } } :: any,
									{
										textRun = {
											content = "guide",
											textStyle = { link = { url = "https://example.com/guide" } },
										},
									} :: any,
									{ inlineObjectElement = { inlineObjectId = "obj1" } } :: any,
									{ textRun = { content = "\n" } } :: any,
								} :: { any },
							},
						},
					},
				},
			})
			t.expect(string.find(docsSnap, "# Docs Plan", 1, true) ~= nil).toBe(true)
			t.expect(string.find(docsSnap, "# Overview", 1, true) ~= nil).toBe(true)
			t.expect(string.find(docsSnap, "- See [guide](https://example.com/guide)", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(docsSnap, "obj1", 1, true) == nil).toBe(true)
		end
	)

	it("computes bounded diffs and manages bridge-ledger.tsv oldest-first and drift state", function()
		local same = bridgemd.diff("# A\n\nBody\n", "# A\n\nBody\n")
		t.expect(same.changed).toBe(false)
		local diffed = bridgemd.diff("# A\n\nOld line\n", "# A\n\nNew line\n")
		t.expect(diffed.changed).toBe(true)
		t.expect(string.find(diffed.diff, "-Old line", 1, true) ~= nil).toBe(true)
		t.expect(string.find(diffed.diff, "+New line", 1, true) ~= nil).toBe(true)

		local bigA, bigB = {}, {}
		for i = 1, 60 do
			table.insert(bigA, `line-a-{i}`)
			table.insert(bigB, `line-b-{i}`)
		end
		local bounded =
			bridgemd.diff(table.concat(bigA, "\n") .. "\n", table.concat(bigB, "\n") .. "\n", 10, 512)
		t.expect(bounded.changed).toBe(true)
		t.expect(string.find(bounded.diff, "truncated", 1, true) ~= nil).toBe(true)

		local rows: { bridgeledger.Row } = {}
		local added1
		rows, added1 = bridgeledger.recordOwed(rows, {
			when = "2026-11-29T00:00:01Z",
			project = "z-nile",
			ticket = "f0100",
			origin = "ENG-1",
			milestone = "started",
		})
		t.expect(added1).toBe(true)
		local added2
		rows, added2 = bridgeledger.recordOwed(rows, {
			when = "2026-11-29T00:00:02Z",
			project = "z-nile",
			ticket = "f0101",
			origin = "ENG-2",
			milestone = "done",
		})
		t.expect(added2).toBe(true)
		local owed = bridgeledger.owed(rows)
		t.expect(#owed).toBe(2)
		t.expect(owed[1].ticket).toBe("f0100")
		t.expect(owed[2].ticket).toBe("f0101")

		rows = bridgeledger.markFailed(rows, "f0101", "done", "HTTP 500")
		local stillOwed = bridgeledger.owed(rows)
		t.expect(#stillOwed).toBe(2)
		t.expect(stillOwed[2].lastError).toBe("HTTP 500")

		rows = bridgeledger.markPosted(rows, "f0100", "started")
		local _, dupAfterPosted = bridgeledger.recordOwed(rows, {
			when = "2026-11-29T00:00:03Z",
			project = "z-nile",
			ticket = "f0100",
			origin = "ENG-1",
			milestone = "started",
		})
		t.expect(dupAfterPosted).toBe(false)

		local rendered = bridgeledger.render(rows)
		local parsed, perr = bridgeledger.parse(rendered)
		t.expect(perr).toBe(nil)
		t.expect(#(parsed :: { bridgeledger.Row })).toBe(2)
		t.expect(#bridgeledger.owed(parsed :: { bridgeledger.Row })).toBe(1)

		local driftJson = bridgeledger.renderDrift({
			f0100 = {
				origin = "ENG-1",
				snapshotHash = "aaa",
				currentHash = "bbb",
				diff = "-old\n+new\n",
				digest = "ddd",
				checkedAt = 1700000000,
			},
		})
		local driftBack = bridgeledger.parseDrift(driftJson)
		t.expect(
			driftBack.f0100 ~= nil
				and driftBack.f0100.origin == "ENG-1"
				and driftBack.f0100.diff == "-old\n+new\n"
		).toBe(true)
	end)
end)
