--!strict
-- f0483: verifies RenderModelsTOML custom multi-model agy, claude, agent, and multi-CLI configs pass models.luau parse, config, and resolveActivity.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(base: string): string
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(base)
	return base
end

return t.spec("f0483: RenderModelsTOML custom configs validate through models.luau", function(it)
	it("accepts custom multi-model agy, claude, agent, and multi-CLI .models.toml outputs", function()
		local here = checkout()
		local base = fresh(`{homeDir()}/.cache/f0483-setup-custom-models`)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
		if not cp.ok then
			error(`cp z-nile/go failed: {cp.stderr}`, 0)
		end

		local cache = `{base}/go-cache`
		fs.writeDir(cache)
		local env = (table.clone(process.env) :: any) :: { [string]: string }
		env.HOME = `{base}/home`
		fs.writeDir(env.HOME)
		env.GOCACHE = `{cache}/go-build`
		env.GOPATH = `{cache}/gopath`
		env.GOFLAGS = "-modcacherw"
		env.GOTOOLCHAIN = "local"
		env.GOTELEMETRY = "off"

		local helperDir = `{godir}/cmd/zn_render_custom_check`
		fs.writeDir(helperDir)
		fs.writeFile(
			`{helperDir}/main.go`,
			[[package main

import (
	"fmt"
	"os"
	"znile/internal/setup"
)

func main() {
	caseName := os.Args[1]
	var bindings []setup.ActivityBinding
	switch caseName {
	case "agy-custom":
		bindings = append([]setup.ActivityBinding(nil), setup.PresetBindings("agy")...)
		bindings[16] = setup.ActivityBinding{Activity: "code", Level: "normal", CLI: "agy", Model: "gemini-4-xenon-high"}
	case "claude-custom":
		bindings = append([]setup.ActivityBinding(nil), setup.PresetBindings("claude")...)
		bindings[16] = setup.ActivityBinding{Activity: "code", Level: "normal", CLI: "claude", Model: "claude-opus-5-5", Effort: "xhigh"}
	case "agent-custom":
		bindings = append([]setup.ActivityBinding(nil), setup.PresetBindings("agy")...)
		for i := range bindings {
			bindings[i].CLI = "agent"
			if i%2 == 0 {
				bindings[i].Model = "claude-opus-5-5-high"
			} else {
				bindings[i].Model = "gpt-5.2-codex"
			}
			bindings[i].Effort = ""
		}
	case "multi-cli":
		bindings = append([]setup.ActivityBinding(nil), setup.PresetBindings("agy")...)
		bindings[1] = setup.ActivityBinding{Activity: "idea-challenge", Level: "all", CLI: "claude", Model: "claude-fable-5-2", Effort: "high"}
		bindings[18] = setup.ActivityBinding{Activity: "code", Level: "risky", CLI: "agent", Model: "claude-opus-5-5-high"}
	default:
		os.Exit(2)
	}
	if err := setup.ValidateBindings(bindings); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(setup.RenderModelsTOML(bindings))
}
]]
		)

		local bin = `{base}/render-check`
		local bres = process.exec(
			"go",
			{ "build", "-o", bin, "./cmd/zn_render_custom_check" },
			{ cwd = godir, env = env }
		)
		if not bres.ok then
			error(`go build helper failed: {bres.stderr}`, 0)
		end

		local cases: { { name: string, cli: string, act: string, level: "easy" | "normal" | "risky", wantModel: string } } =
			{
				{
					name = "agy-custom",
					cli = "agy",
					act = "code",
					level = "normal",
					wantModel = "gemini-4-xenon-high",
				},
				{
					name = "claude-custom",
					cli = "claude",
					act = "code",
					level = "normal",
					wantModel = "claude-opus-5-5",
				},
				{
					name = "agent-custom",
					cli = "agent",
					act = "code",
					level = "normal",
					wantModel = "claude-opus-5-5-high",
				},
				{
					name = "multi-cli",
					cli = "agent",
					act = "code",
					level = "risky",
					wantModel = "claude-opus-5-5-high",
				},
			}
		for _, tc in cases do
			local r = process.exec(bin, { tc.name }, { cwd = godir, env = env })
			if not r.ok then
				error(`render {tc.name} failed: {r.stderr}`, 0)
			end
			local layer = models.parse(r.stdout, ".models.toml")
			local layers = { layer }
			local cfg = models.config(layers)
			t.expect(cfg.legacy).toBe(false)
			local spec, err = models.resolveActivity(layers, tc.cli, tc.act, tc.level)
			if spec == nil then
				error(`resolveActivity {tc.name} failed: {err}`, 0)
			end
			t.expect(spec.model).toBe(tc.wantModel)
			if tc.name == "multi-cli" then
				local ideaSpec, ideaErr = models.resolveActivity(layers, "agy", "idea", "normal")
				if ideaSpec == nil then
					error(`resolveActivity {tc.name} idea failed: {ideaErr}`, 0)
				end
				t.expect(ideaSpec ~= nil).toBe(true)
				local icSpec, icErr = models.resolveActivity(layers, "claude", "idea-challenge", "normal")
				if icSpec == nil then
					error(`resolveActivity {tc.name} idea-challenge failed: {icErr}`, 0)
				end
				t.expect(icSpec ~= nil).toBe(true)
			else
				local ideaSpec, ideaErr = models.resolveActivity(layers, tc.cli, "idea", "normal")
				if ideaSpec == nil then
					error(`resolveActivity {tc.name} idea failed: {ideaErr}`, 0)
				end
				t.expect(ideaSpec ~= nil).toBe(true)
				local frSpec, frErr = models.resolveActivity(layers, tc.cli, "final-review", tc.level)
				if frSpec == nil then
					error(`resolveActivity {tc.name} final-review failed: {frErr}`, 0)
				end
				t.expect(frSpec ~= nil).toBe(true)
			end
		end
	end)
end)
