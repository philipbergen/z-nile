--!strict
-- d0537 AC1: End-to-end `./zn dispatch` tripwire verification when a non-tracker-state commit lands on
-- origin/main during a step and GitHub's `commits/<sha>/pulls` endpoint lags (`[]` or error) while the
-- primary `pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20` endpoint confirms the merge,
-- plus fail-closed exit 5 on unvetted commits (empty, unmerged, wrong-base, wrong-sha, malformed JSON,
-- fallback error with valid stdout, and non-GitHub origin). Uses one shared fixture under .cache/d0537-fallback.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local MODELS = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []
]]

local FALLBACK_ENDPOINT =
	"repos/{owner}/{repo}/pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20"
local GITHUB_URL = "https://github.com/zn-fixture/d0537-fallback.git"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function expectRejected(res: fixture.Result, outcome: string?, tag: string)
	local ok = (res.code == 5 and outcome == "tripwire") or (res.code == 6 and outcome == "paused-main")
	t.assert(ok, `expected exit 5 (tripwire) or 6 (paused-main) for {tag}, got {res.code} ({outcome})`)
end

local function installFakeGh(h: fakecli.Harness)
	local script = table.concat({
		"#!/bin/sh",
		'echo "realgh $*" >> "$FAKE_DIR/log"',
		'if [ "$1" = api ]; then',
		'  case "$2" in',
		"    */commits/*/pulls)",
		'      sha=$(printf "%s" "$2" | sed -n "s#.*/commits/\\([0-9a-f]*\\)/pulls#\\1#p")',
		'      cat "$FAKE_DIR/commits-$sha.json" 2>/dev/null || echo "[]"',
		'      if [ -f "$FAKE_DIR/commits-error" ]; then echo "502 bad gateway" >&2; exit 1; fi',
		"      exit 0",
		"      ;;",
		'    *"pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20")',
		'      cat "$FAKE_DIR/fallback-pulls.json" 2>/dev/null || echo "[]"',
		'      if [ -f "$FAKE_DIR/fallback-error" ]; then echo "502 bad gateway" >&2; exit 1; fi',
		"      exit 0",
		"      ;;",
		"  esac",
		'  echo "[]"',
		"  exit 0",
		"fi",
		'if [ "$1" = pr ] && [ "$2" = view ]; then cat "$FAKE_DIR/pr-$3.json" 2>/dev/null || exit 1; exit 0; fi',
		"exit 0",
		"",
	}, "\n")
	fs.writeFile(`{h.bin}/gh`, script)
	process.exec("chmod", { "+x", `{h.bin}/gh` })
end

local shared: fakecli.Harness? = nil

local function harness(): fakecli.Harness
	if shared ~= nil then
		return shared
	end
	local h = fakecli.new("d0537-fallback", {
		[".models.toml"] = MODELS,
		[".trackers/pickman/issues/c0010/c0010.md"] = trackerfix.stub(
			"c0010",
			"one",
			"new-quiet-copper-falcon"
		),
	})
	-- GitHub-looking origin rewritten to the local bare fixture origin so `onGitHub()` is true without networking.
	fixture.git(h.f.main, { "config", `url.{h.f.origin}.insteadOf`, GITHUB_URL })
	fixture.git(h.f.main, { "remote", "set-url", "origin", GITHUB_URL })
	installFakeGh(h)
	shared = h
	return h
end

local function resetState(h: fakecli.Harness, issueId: string, useGitHubOrigin: boolean)
	fakecli.clear(h)
	local dispDir = `{h.f.main}/.cache/dispatch/{issueId}`
	if fs.isDir(dispDir) then
		fs.removeDir(dispDir)
	end
	if useGitHubOrigin then
		fixture.git(h.f.main, { "remote", "set-url", "origin", GITHUB_URL })
	else
		fixture.git(h.f.main, { "remote", "set-url", "origin", h.f.origin })
	end
end

-- Runs one dispatched `z-design` step whose fake CLI pushes a non-tracker-state commit onto origin/main
-- mid-step (recording its sha into `$FAKE_DIR/pushed-sha` and writing the configured fake `gh` response
-- files using that exact sha).
local function runMidStepMerge(
	h: fakecli.Harness,
	tag: string,
	ghSetupShell: string,
	useGitHubOrigin: boolean?
): (fixture.Result, string)
	local ghOrigin = if useGitHubOrigin == nil then true else useGitHubOrigin
	resetState(h, "c0010", ghOrigin)
	local script = table.concat({
		"git fetch -q origin main",
		`git checkout -q -B {tag} FETCH_HEAD`,
		`echo {tag} > {tag}.lua`,
		`git add {tag}.lua`,
		`git -c user.name=f -c user.email=f@example.invalid commit -q -m "{tag}"`,
		"sha=$(git rev-parse HEAD)",
		'printf "%s" "$sha" > "$FAKE_DIR/pushed-sha"',
		'"$ZN_REAL_GIT" push -q origin HEAD:main',
		ghSetupShell,
	}, "; ")
	fs.writeFile(`{h.fakes}/script.sh`, script .. "\n")
	fakecli.mode(h, "claude", "script")
	local r = fakecli.zn(h, { "dispatch", "z-design", "c0010" })
	local sha = if fs.isFile(`{h.fakes}/pushed-sha`) then fs.readFile(`{h.fakes}/pushed-sha`) else ""
	return r, sha
end

return t.spec("d0537: prMerged fallback on GitHub commits/<sha>/pulls lag", function(it)
	it(
		"lagging commits/pulls falls back to closed main pulls and vets the commit without tripping",
		function()
			local h = harness()
			local r, sha = runMidStepMerge(
				h,
				"lag1",
				'printf \'[{"number":1081,"merged_at":"2026-12-06T18:43:21Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"'
			)
			t.assert(sha ~= "", "expected mid-step commit sha")
			t.assert(r.code == 0, `expected exit 0, got {r.code}: {r.stdout} {r.stderr}`)
			local log = fakecli.log(h)
			local first = string.find(log, `realgh api repos/\{owner\}/\{repo\}/commits/{sha}/pulls`, 1, true)
			local second = string.find(log, `realgh api {FALLBACK_ENDPOINT}`, 1, true)
			t.assert(first ~= nil, `expected commits/<sha>/pulls call in log: {log}`)
			t.assert(second ~= nil, `expected fallback pulls call in log: {log}`)
			t.assert((first :: number) < (second :: number), "commits/<sha>/pulls must run before fallback")
			t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
		end
	)

	it("commits/pulls command error falls back to closed main pulls and vets the commit", function()
		local h = harness()
		-- Seed matching PR JSON on BOTH endpoints alongside commits-error so ignoring r.ok would skip the fallback
		-- and fail the FALLBACK_ENDPOINT assertion.
		local r, sha = runMidStepMerge(
			h,
			"err1",
			table.concat({
				'touch "$FAKE_DIR/commits-error"',
				'printf \'[{"number":1082,"merged_at":"2026-12-06T18:44:00Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/commits-$sha.json"',
				'printf \'[{"number":1082,"merged_at":"2026-12-06T18:44:00Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"',
			}, "; ")
		)
		t.assert(sha ~= "", "expected mid-step commit sha")
		t.assert(r.code == 0, `expected exit 0, got {r.code}: {r.stdout} {r.stderr}`)
		t.assert(
			has(fakecli.log(h), `realgh api {FALLBACK_ENDPOINT}`),
			"expected fallback call after commits/pulls error"
		)
		t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
	end)

	it("commits/pulls match vets the commit immediately without querying the fallback endpoint", function()
		local h = harness()
		local r, sha = runMidStepMerge(
			h,
			"dir1",
			'printf \'[{"number":1083,"merged_at":"2026-12-06T18:45:00Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/commits-$sha.json"'
		)
		t.assert(sha ~= "", "expected mid-step commit sha")
		t.assert(r.code == 0, `expected exit 0, got {r.code}: {r.stdout} {r.stderr}`)
		local log = fakecli.log(h)
		t.assert(has(log, `realgh api repos/\{owner\}/\{repo\}/commits/{sha}/pulls`), "expected primary call")
		t.expect(has(log, FALLBACK_ENDPOINT)).toBe(false)
		t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
	end)

	it(
		"fail-closed rejection still fires TRIPWIRE exit 5 on unmerged, wrong-base, wrong-sha, empty, invalid, fallback-error, or non-GitHub origin",
		function()
			local h = harness()
			local cases = {
				{
					tag = "bad-empty",
					setup = 'printf "[]" > "$FAKE_DIR/fallback-pulls.json"',
				},
				{
					tag = "bad-unmerged",
					setup = 'printf \'[{"number":1,"merged_at":null,"merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"',
				},
				{
					tag = "bad-base",
					setup = 'printf \'[{"number":2,"merged_at":"2026-12-06T18:45:00Z","merge_commit_sha":"%s","base":{"ref":"side"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"',
				},
				{
					tag = "bad-sha",
					setup = 'printf \'[{"number":3,"merged_at":"2026-12-06T18:45:00Z","merge_commit_sha":"0000000000000000000000000000000000000000","base":{"ref":"main"}}]\' > "$FAKE_DIR/fallback-pulls.json"',
				},
				{
					tag = "bad-json",
					setup = 'printf "not json" > "$FAKE_DIR/fallback-pulls.json"',
				},
				{
					tag = "bad-fallback-err",
					setup = 'touch "$FAKE_DIR/fallback-error"; printf \'[{"number":4,"merged_at":"2026-12-06T18:45:00Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"',
				},
			}
			for _, tc in cases do
				local r, sha = runMidStepMerge(h, tc.tag, tc.setup, true)
				t.assert(sha ~= "", `expected sha for {tc.tag}`)
				expectRejected(r, fakecli.state(h, "c0010").outcome, tc.tag)
			end

			-- Non-GitHub origin must fail closed without invoking `gh api` even when fallback-pulls.json matches.
			local rNonGh, shaNonGh = runMidStepMerge(
				h,
				"bad-nongh",
				'printf \'[{"number":5,"merged_at":"2026-12-06T18:45:00Z","merge_commit_sha":"%s","base":{"ref":"main"}}]\' "$sha" > "$FAKE_DIR/fallback-pulls.json"',
				false
			)
			t.assert(shaNonGh ~= "", "expected sha for bad-nongh")
			expectRejected(rNonGh, fakecli.state(h, "c0010").outcome, "bad-nongh")
			t.expect(has(fakecli.log(h), "realgh api")).toBe(false)
			-- Restore GitHub URL cleanly.
			fixture.git(h.f.main, { "remote", "set-url", "origin", GITHUB_URL })
		end
	)
end)
