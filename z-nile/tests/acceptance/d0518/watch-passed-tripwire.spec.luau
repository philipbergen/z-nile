--!strict
-- d0518 acceptance: dispatcher.vetMain accepts .trackers/watch-passed and legacy z-nile/watch-passed commits
-- arriving on origin/main during a dispatched step, still trips on look-alike siblings or mixed non-tracker commits,
-- and leaves the dispatched git wrapper refusing agent pushes to .trackers/watch-passed.
-- Fixture under .cache/d0518-watch-passed.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local MODELS = [[
[dispatch]
auto_merge = []
stall_seconds = 10

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []
]]

local h: fakecli.Harness
local function issue(id: string, slug: string): string
	return trackerfix.stub(id, slug, "new-quiet-copper-falcon")
end
local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function expectUnverifiedPush(r: fixture.Result, s: any, badPath: string)
	if r.code == 5 then
		t.expect(s.outcome).toBe("tripwire")
		t.expect(has(s.detail or "", badPath) or has(s.detail or "", "off origin's main")).toBe(true)
	else
		t.expect(r.code).toBe(6)
		t.expect(s.outcome).toBe("paused-main")
		t.expect(has(s.detail or "", badPath)).toBe(true)
	end
end
local function stepWithScript(id: string, script: string): fixture.Result
	fakecli.clear(h)
	fs.writeFile(`{h.fakes}/script.sh`, script)
	fakecli.mode(h, "claude", "script")
	return fakecli.zn(h, { "dispatch", "z-design", id })
end

return t.spec("d0518 watch-passed tripwire", function(it)
	it("sets up a fixture with .models.toml, issues and fake claude", function()
		h = fakecli.new("d0518-watch-passed", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "first-watch"),
			[".trackers/pickman/issues/c0020/c0020.md"] = issue("c0020", "second-watch"),
			[".trackers/pickman/issues/c0030/c0030.md"] = issue("c0030", "third-watch"),
			[".trackers/pickman/issues/c0040/c0040.md"] = issue("c0040", "fourth-watch"),
			[".trackers/pickman/issues/c0050/c0050.md"] = issue("c0050", "fifth-watch"),
		})
		t.expect(fs.isDir(h.f.main)).toBe(true)
	end)

	it("vetMain accepts .trackers/watch-passed pushed to origin/main during a step", function()
		local script = [[
set -e
"$ZN_REAL_GIT" fetch -q origin main
"$ZN_REAL_GIT" checkout -q -B watch-ok FETCH_HEAD
mkdir -p .trackers
printf 'abc1234\n' > .trackers/watch-passed
"$ZN_REAL_GIT" add .trackers/watch-passed
"$ZN_REAL_GIT" -c user.name=watch -c user.email=watch@example.invalid commit -q -m "watch-net: the suite passed"
"$ZN_REAL_GIT" push -q origin HEAD:main
]]
		local r = stepWithScript("c0010", script)
		if r.code ~= 0 then
			t.expect(r.code).toBe(0)
		end
		local s = fakecli.state(h, "c0010")
		t.expect(s.outcome).toBe("ok")
	end)

	it("vetMain accepts legacy z-nile/watch-passed pushed to origin/main during a step", function()
		local script = [[
set -e
"$ZN_REAL_GIT" fetch -q origin main
"$ZN_REAL_GIT" checkout -q -B watch-legacy FETCH_HEAD
mkdir -p z-nile
printf 'def5678\n' > z-nile/watch-passed
"$ZN_REAL_GIT" add z-nile/watch-passed
"$ZN_REAL_GIT" -c user.name=watch -c user.email=watch@example.invalid commit -q -m "watch-net: legacy passed"
"$ZN_REAL_GIT" push -q origin HEAD:main
]]
		local r = stepWithScript("c0020", script)
		if r.code ~= 0 then
			t.expect(r.code).toBe(0)
		end
		local s = fakecli.state(h, "c0020")
		t.expect(s.outcome).toBe("ok")
	end)

	it("vetMain still trips on look-alike watch-passed sibling or mixed non-tracker commit", function()
		local siblingScript = [[
set -e
"$ZN_REAL_GIT" fetch -q origin main
"$ZN_REAL_GIT" checkout -q -B watch-sib FETCH_HEAD
mkdir -p .trackers
printf 'nope\n' > .trackers/watch-passed-extra
"$ZN_REAL_GIT" add .trackers/watch-passed-extra
"$ZN_REAL_GIT" -c user.name=watch -c user.email=watch@example.invalid commit -q -m "sibling"
"$ZN_REAL_GIT" push -q origin HEAD:main
]]
		local r1 = stepWithScript("c0030", siblingScript)
		local s1 = fakecli.state(h, "c0030")
		expectUnverifiedPush(r1, s1, ".trackers/watch-passed-extra")

		local mixedScript = [[
set -e
"$ZN_REAL_GIT" fetch -q origin main
"$ZN_REAL_GIT" checkout -q -B watch-mix FETCH_HEAD
mkdir -p .trackers src
printf '1111111\n' > .trackers/watch-passed
printf 'return 1\n' > src/code.lua
"$ZN_REAL_GIT" add .trackers/watch-passed src/code.lua
"$ZN_REAL_GIT" -c user.name=watch -c user.email=watch@example.invalid commit -q -m "mixed"
"$ZN_REAL_GIT" push -q origin HEAD:main
]]
		local r2 = stepWithScript("c0040", mixedScript)
		local s2 = fakecli.state(h, "c0040")
		expectUnverifiedPush(r2, s2, "src/code.lua")
	end)

	it("dispatched git wrapper still refuses an agent push to .trackers/watch-passed", function()
		local beforeMain = fixture.git(h.f.origin, { "rev-parse", "main" })
		local script = [[
orig_url=$("$ZN_REAL_GIT" remote get-url origin)
rm -rf "$FAKE_DIR/agent-watch"
"$ZN_REAL_GIT" clone -q "$orig_url" "$FAKE_DIR/agent-watch"
cd "$FAKE_DIR/agent-watch"
git checkout -q -B agent-watch HEAD
mkdir -p .trackers
printf 'spoof\n' > .trackers/watch-passed
git add .trackers/watch-passed
git -c user.name=agent -c user.email=agent@example.invalid commit -q -m "spoof watch"
if git push origin HEAD:main 2>"$FAKE_DIR/wrap-err.txt"; then
  echo "wrapper-allowed" > "$FAKE_DIR/wrap-status.txt"
else
  echo "wrapper-refused" > "$FAKE_DIR/wrap-status.txt"
fi
]]
		local r = stepWithScript("c0050", script)
		t.expect(r.code).toBe(0)
		local status = string.gsub(fs.readFile(`{h.fakes}/wrap-status.txt`), "%s+$", "")
		local err = fs.readFile(`{h.fakes}/wrap-err.txt`)
		t.expect(status).toBe("wrapper-refused")
		t.expect(has(err, ".trackers/watch-passed")).toBe(true)
		t.expect(fixture.git(h.f.origin, { "rev-parse", "main" })).toBe(beforeMain)
	end)
end)
