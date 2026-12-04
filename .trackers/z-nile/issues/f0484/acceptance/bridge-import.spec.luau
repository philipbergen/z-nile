--!strict
-- f0484 AC1: `zn import <source>` creates ideas with origin: and normalized origin-snapshot.md from Linear,
-- Notion, Google Docs, and local Markdown/Obsidian paths, refuses missing sign-in cleanly without creating an idea
-- or bumping the counter, and delegates GitHub URL/#N to f0430.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/pickman"

local TERMINAL: { [string]: string } = {
	ZN_DISPATCH = "",
	ZN_APPROVE_SESSION = "",
	ZN_APPROVE_RUN = "",
	ZN_HEADLESS = "",
	ZN_PUBLISH_BROKER = "",
	ZN_PUBLISH_TOKEN = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	CLAUDE_CODE_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
}

local function startStubAPIs(): (number, () -> ())
	for _ = 1, 25 do
		local port = math.random(35000, 59000)
		local ok, handle = pcall(net.serve, port, function(req: any): any
			local auth = ""
			for k, v in (req.headers or {}) do
				if string.lower(k) == "authorization" then
					auth = tostring(v)
				end
			end
			if req.path == "/linear/graphql" then
				if auth ~= "lin-secret-token" and auth ~= "Bearer lin-secret-token" then
					return { status = 401, body = "unauthorized" }
				end
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						data = {
							issue = {
								id = "lin-uuid-123",
								identifier = "ENG-123",
								title = "Linear Import Title",
								description = table.concat({
									"## Summary",
									"- Bullet one",
									"1. Ordered step",
									"- [ ] Task item",
									"![img](https://cdn.example/x.png)",
									"<!-- hidden -->",
									"<style>.x { color: red; }</style>",
									"<script>alert(1)</script>",
									'<iframe src="https://embed.example/frame"></iframe>',
									'<span style="color:red">Important</span> [spec](https://example.com/spec)',
								}, "\n"),
								labels = { nodes = { { name = "zn" } } },
								team = { key = "ENG" },
							},
						},
					}),
				}
			elseif req.path == "/notion/v1/pages/01234567-89ab-cdef-0123-456789abcdef" then
				if auth ~= "Bearer notion-secret-token" then
					return { status = 401, body = "unauthorized" }
				end
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						id = "01234567-89ab-cdef-0123-456789abcdef",
						parent = { type = "database_id", database_id = "db-1" },
						properties = {
							Name = { type = "title", title = { { plain_text = "Notion Page Title" } } },
						},
					}),
				}
			elseif req.path == "/notion/v1/blocks/01234567-89ab-cdef-0123-456789abcdef/children" then
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						results = {
							{
								type = "heading_2",
								heading_2 = { rich_text = { { plain_text = "Details" } } },
							} :: any,
							{
								type = "image",
								image = { external = { url = "https://img.example/skip.png" } },
							} :: any,
							{
								type = "embed",
								embed = { url = "https://embed.example/skip" },
							} :: any,
							{
								type = "bulleted_list_item",
								bulleted_list_item = {
									rich_text = {
										{ plain_text = "Read " } :: any,
										{ plain_text = "RFC", href = "https://example.com/rfc" } :: any,
									} :: { any },
								},
							} :: any,
							{
								type = "paragraph",
								paragraph = { rich_text = { { plain_text = "Clean Notion body." } } },
							} :: any,
						} :: { any },
						has_more = false,
					}),
				}
			elseif req.path == "/docs/v1/documents/doc_abc123" then
				if auth ~= "Bearer docs-secret-token" then
					return { status = 401, body = "unauthorized" }
				end
				return {
					status = 200,
					headers = { ["Content-Type"] = "application/json" },
					body = serde.encode("json", {
						documentId = "doc_abc123",
						title = "Google Doc Title",
						body = {
							content = {
								{
									paragraph = {
										paragraphStyle = { namedStyleType = "HEADING_2" },
										elements = { { textRun = { content = "Scope\n" } } :: any } :: { any },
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
													textStyle = {
														link = { url = "https://example.com/guide" },
													},
												},
											} :: any,
											{ inlineObjectElement = { inlineObjectId = "img_1" } } :: any,
											{ textRun = { content = "\n" } } :: any,
										} :: { any },
									},
								},
							},
						},
					}),
				}
			end
			return { status = 404, body = `not found: {req.path}` }
		end)
		if ok then
			local srv = handle :: net.ServeHandle
			return port, function()
				srv.stop()
			end
		end
	end
	error("failed to bind loopback API port", 0)
end

return t.spec("f0484 zn import across Linear, Notion, Docs, Obsidian, and GitHub", function(it)
	it(
		"imports all four non-GitHub sources, refuses missing sign-ins without creating ideas, and delegates GitHub",
		function()
			local port, stopApi = startStubAPIs()
			local f = trackerfix.new("f0484-bridge-import")
			local okRun, errRun = pcall(function()
				local wt = trackerfix.trOk(f, f.main, { "worktree", "import-wt" })
				-- Shadow host gcloud/linear CLIs so missing sign-in checks never see the host machine's auth
				local noAuthBin = `{f.base}/noauth-bin`
				fs.writeDir(noAuthBin)
				for _, tool in { "linear", "gcloud" } do
					fs.writeFile(`{noAuthBin}/{tool}`, "#!/bin/sh\nexit 1\n")
					process.exec("chmod", { "+x", `{noAuthBin}/{tool}` })
				end
				local basePath = `{noAuthBin}:{process.env.PATH or "/usr/bin:/bin"}`
				local baseEnv = {
					PATH = basePath,
					ZN_LINEAR_API_URL = `http://127.0.0.1:{port}/linear/graphql`,
					ZN_NOTION_API_URL = `http://127.0.0.1:{port}/notion/v1`,
					ZN_DOCS_API_URL = `http://127.0.0.1:{port}/docs/v1`,
					ZN_DRIVE_API_URL = `http://127.0.0.1:{port}/drive/v3`,
					LINEAR_API_KEY = "",
					NOTION_TOKEN = "",
					NOTION_API_KEY = "",
					GOOGLE_OAUTH_ACCESS_TOKEN = "",
					GOOGLE_ACCESS_TOKEN = "",
				}

				-- 1. Missing sign-ins refuse before creating any issue or pushing to origin/main
				local beforeIds = fs.readDir(`{wt}/{ROOT}/issues`)
				local originBefore = fixture.git(f.origin, { "rev-parse", "main" })
				local missLin = trackerfix.tr(f, wt, { "import", "ENG-123", "--project", "pickman" }, baseEnv)
				t.expect(missLin.code ~= 0).toBe(true)
				t.expect(string.find(missLin.stderr .. missLin.stdout, "LINEAR_API_KEY", 1, true) ~= nil)
					.toBe(true)
				local missNot = trackerfix.tr(f, wt, {
					"import",
					"https://www.notion.so/acme/Idea-0123456789abcdef0123456789abcdef",
					"--project",
					"pickman",
				}, baseEnv)
				t.expect(missNot.code ~= 0).toBe(true)
				t.expect(string.find(missNot.stderr .. missNot.stdout, "NOTION_TOKEN", 1, true) ~= nil)
					.toBe(true)
				local missDoc = trackerfix.tr(
					f,
					wt,
					{ "import", "https://docs.google.com/document/d/doc_abc123/edit", "--project", "pickman" },
					baseEnv
				)
				t.expect(missDoc.code ~= 0).toBe(true)
				t.expect(string.find(missDoc.stderr .. missDoc.stdout, "GOOGLE", 1, true) ~= nil).toBe(true)
				t.expect(#fs.readDir(`{wt}/{ROOT}/issues`)).toBe(#beforeIds)
				t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(originBefore)

				-- 2. Linear import with LINEAR_API_KEY
				local linEnv = table.clone(baseEnv)
				linEnv.LINEAR_API_KEY = "lin-secret-token"
				local rLin = trackerfix.tr(f, wt, { "import", "ENG-123", "--project", "pickman" }, linEnv)
				t.expect(rLin.code).toBe(0)
				local linDocPath =
					string.match(rLin.stdout, "(%.trackers/pickman/issues/[fdc]%d%d%d%d/[fdc]%d%d%d%d%.md)")
				t.expect(linDocPath ~= nil).toBe(true)
				local linDoc = fs.readFile(`{wt}/{linDocPath}`)
				t.expect(string.find(linDoc, "\norigin: ENG-123\n", 1, true) ~= nil).toBe(true)
				t.expect(string.find(linDoc, "title: Linear Import Title", 1, true) ~= nil).toBe(true)
				local linDir = string.match(linDocPath :: string, "^(.*)/[^/]+$") :: string
				local linSnap = fs.readFile(`{wt}/{linDir}/origin-snapshot.md`)
				t.expect(string.find(linSnap, "# Linear Import Title", 1, true) ~= nil).toBe(true)
				t.expect(string.find(linSnap, "## Summary", 1, true) ~= nil).toBe(true)
				t.expect(string.find(linSnap, "1. Ordered step", 1, true) ~= nil).toBe(true)
				t.expect(string.find(linSnap, "- [ ] Task item", 1, true) ~= nil).toBe(true)
				t.expect(string.find(linSnap, "Important [spec](https://example.com/spec)", 1, true) ~= nil)
					.toBe(true)
				t.expect(string.find(linSnap, "cdn.example", 1, true) == nil).toBe(true)
				t.expect(string.find(linSnap, "hidden", 1, true) == nil).toBe(true)
				t.expect(string.find(linSnap, "color: red", 1, true) == nil).toBe(true)
				t.expect(string.find(linSnap, "alert(1)", 1, true) == nil).toBe(true)
				t.expect(string.find(linSnap, "embed.example", 1, true) == nil).toBe(true)

				-- 3. Notion import with NOTION_TOKEN
				local notEnv = table.clone(baseEnv)
				notEnv.NOTION_TOKEN = "notion-secret-token"
				local notUrl = "https://www.notion.so/acme/Idea-0123456789abcdef0123456789abcdef"
				local rNot = trackerfix.tr(f, wt, { "import", notUrl, "--project", "pickman" }, notEnv)
				t.expect(rNot.code).toBe(0)
				local notDocPath =
					string.match(rNot.stdout, "(%.trackers/pickman/issues/[fdc]%d%d%d%d/[fdc]%d%d%d%d%.md)")
				t.expect(notDocPath ~= nil).toBe(true)
				local notDoc = fs.readFile(`{wt}/{notDocPath}`)
				t.expect(string.find(notDoc, `\norigin: {notUrl}\n`, 1, true) ~= nil).toBe(true)
				local notDir = string.match(notDocPath :: string, "^(.*)/[^/]+$") :: string
				local notSnap = fs.readFile(`{wt}/{notDir}/origin-snapshot.md`)
				t.expect(string.find(notSnap, "# Notion Page Title", 1, true) ~= nil).toBe(true)
				t.expect(string.find(notSnap, "## Details", 1, true) ~= nil).toBe(true)
				t.expect(string.find(notSnap, "- Read [RFC](https://example.com/rfc)", 1, true) ~= nil)
					.toBe(true)
				t.expect(string.find(notSnap, "Clean Notion body.", 1, true) ~= nil).toBe(true)
				t.expect(string.find(notSnap, "skip.png", 1, true) == nil).toBe(true)
				t.expect(string.find(notSnap, "embed.example", 1, true) == nil).toBe(true)

				-- 4. Google Docs import with gcloud CLI sign-in on PATH
				local binDir = `{f.base}/gcloud-bin`
				fs.writeDir(binDir)
				fs.writeFile(
					`{binDir}/gcloud`,
					'#!/bin/sh\nif [ "$1" = "auth" ]; then echo "docs-secret-token"; exit 0; fi\nexit 1\n'
				)
				process.exec("chmod", { "+x", `{binDir}/gcloud` })
				local docEnv = table.clone(baseEnv)
				docEnv.PATH = `{binDir}:{basePath}`
				local docUrl = "https://docs.google.com/document/d/doc_abc123/edit"
				local rDoc = trackerfix.tr(f, wt, { "import", docUrl, "--project", "pickman" }, docEnv)
				t.expect(rDoc.code).toBe(0)
				local docPath =
					string.match(rDoc.stdout, "(%.trackers/pickman/issues/[fdc]%d%d%d%d/[fdc]%d%d%d%d%.md)")
				t.expect(docPath ~= nil).toBe(true)
				local docDir = string.match(docPath :: string, "^(.*)/[^/]+$") :: string
				local docSnap = fs.readFile(`{wt}/{docDir}/origin-snapshot.md`)
				t.expect(string.find(docSnap, "# Google Doc Title", 1, true) ~= nil).toBe(true)
				t.expect(string.find(docSnap, "## Scope", 1, true) ~= nil).toBe(true)
				t.expect(string.find(docSnap, "- See [guide](https://example.com/guide)", 1, true) ~= nil)
					.toBe(true)
				t.expect(string.find(docSnap, "img_1", 1, true) == nil).toBe(true)

				-- 5. Local Markdown/Obsidian file import (zero sign-in needed; local file untouched)
				local notePath = `{f.base}/vault-note.md`
				local noteContent = table.concat({
					"---",
					"title: Vault Feature",
					"tags: [obsidian, secret-meta]",
					"cssclass: wide",
					"---",
					"",
					"# Vault Feature",
					"",
					"%% private obsidian comment %%",
					"## Idea",
					"- Keep [[Page|this link]]",
					"![[embed.png]]",
				}, "\n") .. "\n"
				fs.writeFile(notePath, noteContent)
				local rObs = trackerfix.tr(f, wt, { "import", notePath, "--project", "pickman" }, baseEnv)
				t.expect(rObs.code).toBe(0)
				local obsDocPath =
					string.match(rObs.stdout, "(%.trackers/pickman/issues/[fdc]%d%d%d%d/[fdc]%d%d%d%d%.md)")
				t.expect(obsDocPath ~= nil).toBe(true)
				local obsDoc = fs.readFile(`{wt}/{obsDocPath}`)
				t.expect(string.find(obsDoc, `origin: {notePath}`, 1, true) ~= nil).toBe(true)
				local obsDir = string.match(obsDocPath :: string, "^(.*)/[^/]+$") :: string
				local obsSnap = fs.readFile(`{wt}/{obsDir}/origin-snapshot.md`)
				local _, titleCount = string.gsub(obsSnap, "# Vault Feature", "")
				t.expect(titleCount).toBe(1)
				t.expect(string.find(obsSnap, "[this link](Page)", 1, true) ~= nil).toBe(true)
				t.expect(string.find(obsSnap, "embed.png", 1, true) == nil).toBe(true)
				t.expect(string.find(obsSnap, "private obsidian", 1, true) == nil).toBe(true)
				t.expect(string.find(obsSnap, "secret-meta", 1, true) == nil).toBe(true)
				t.expect(fs.readFile(notePath)).toBe(noteContent)

				-- 6. GitHub issue URL / #N delegates to f0430 and creates no f0484 bridge-ledger entry
				local ghBin = `{f.base}/gh-bin`
				fs.writeDir(ghBin)
				fs.writeFile(`{ghBin}/gh`, table.concat({
					"#!/bin/sh",
					'if [ "$1" = "issue" ] && [ "$2" = "view" ]; then echo \'{"number":42,"title":"GH Issue 42","body":"Fix from GH","url":"https://github.com/acme/repo/issues/42"}\'; exit 0; fi',
					'if [ "$1" = "repo" ] && [ "$2" = "view" ]; then echo \'{"nameWithOwner":"acme/repo","url":"https://github.com/acme/repo"}\'; exit 0; fi',
					'if [ "$1" = "api" ]; then echo \'{"number":42,"title":"GH Issue 42","body":"Fix from GH","html_url":"https://github.com/acme/repo/issues/42"}\'; exit 0; fi',
					"exit 0",
				}, "\n") .. "\n")
				process.exec("chmod", { "+x", `{ghBin}/gh` })
				local ghEnv = table.clone(baseEnv)
				ghEnv.PATH = `{ghBin}:{basePath}`
				local rGhHash = trackerfix.tr(f, wt, { "import", "#42", "--project", "pickman" }, ghEnv)
				t.expect(rGhHash.code).toBe(0)
				local rGhUrl = trackerfix.tr(
					f,
					wt,
					{ "import", "https://github.com/acme/repo/issues/42", "--project", "pickman" },
					ghEnv
				)
				t.expect(rGhUrl.code).toBe(0)
				local ledgerPath = `{f.main}/` .. "." .. "cache/bridge/bridge-ledger.tsv"
				t.expect(fs.isFile(ledgerPath)).toBe(false)

				-- 7. Modal backend seam (`new issue ... --owner-idea --desc-stdin`) detects pasted sources,
				-- refuses missing sign-in cleanly, and records origin: + origin-snapshot.md on valid sign-in
				local ownerBase = table.clone(baseEnv)
				for k, v in TERMINAL do
					ownerBase[k] = v
				end
				local ownerMiss = fixture.exec(f.main, "bash", {
					"scripts/tracker.sh",
					"new",
					"issue",
					"f",
					"auto",
					"--project",
					"pickman",
					"--owner-idea",
					"--desc-stdin",
				}, { env = ownerBase, stdin = "ENG-123\n" })
				t.expect(ownerMiss.code ~= 0).toBe(true)
				t.expect(string.find(ownerMiss.stderr .. ownerMiss.stdout, "LINEAR_API_KEY", 1, true) ~= nil)
					.toBe(true)

				local ownerLin = table.clone(ownerBase)
				ownerLin.LINEAR_API_KEY = "lin-secret-token"
				local ownerOk = fixture.exec(f.main, "bash", {
					"scripts/tracker.sh",
					"new",
					"issue",
					"f",
					"auto",
					"--project",
					"pickman",
					"--owner-idea",
					"--desc-stdin",
				}, { env = ownerLin, stdin = "ENG-123\n" })
				t.expect(ownerOk.code).toBe(0)
				local ownerId, ownerDocPath = string.match(
					ownerOk.stdout,
					"([fdc]%d%d%d%d)\t(%.trackers/pickman/issues/[fdc]%d%d%d%d/[fdc]%d%d%d%d%.md)"
				)
				t.expect(ownerId ~= nil and ownerDocPath ~= nil).toBe(true)
				local ownerDoc = fs.readFile(`{f.main}/{ownerDocPath}`)
				t.expect(string.find(ownerDoc, "\norigin: ENG-123\n", 1, true) ~= nil).toBe(true)
				local ownerDir = string.match(ownerDocPath :: string, "^(.*)/[^/]+$") :: string
				t.expect(fs.isFile(`{f.main}/{ownerDir}/origin-snapshot.md`)).toBe(true)
			end)
			stopApi()
			if not okRun then
				error(errRun, 0)
			end
		end
	)
end)
