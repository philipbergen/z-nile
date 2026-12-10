--!strict
-- c0581 AC5: the Go port's settings reader knows the switch. A copy of z-nile/go under this home's .cache gets one
-- black-box test file (package setup_test, written here) and runs it: ParseSettings and FormatSettings carry
-- `[gate] luau_specs = "suspended"` and refuse any other value, and setup's state and plan keep it, so re-running
-- `zn init` never drops the line.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0581-go`

local GO_TEST = [==[
package setup_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/setup"
)

const c0581File = "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n"

func TestC0581GateParsesTheCommittedFile(t *testing.T) {
	got, err := setup.ParseSettings(c0581File)
	if err != nil {
		t.Fatalf("ParseSettings: %v", err)
	}
	if got.Mode != setup.ModeInRepo || got.LuauSpecs != "suspended" {
		t.Fatalf("got %+v", got)
	}
}

func TestC0581GateRoundTrips(t *testing.T) {
	in := setup.SettingsFile{Mode: setup.ModeInRepo, Project: "pickman", LuauSpecs: "suspended"}
	txt := setup.FormatSettings(in)
	if !strings.Contains(txt, "\n[gate]\nluau_specs = \"suspended\"\n") {
		t.Fatalf("no [gate] line in:\n%s", txt)
	}
	got, err := setup.ParseSettings(txt)
	if err != nil {
		t.Fatalf("ParseSettings: %v\n%s", err, txt)
	}
	if got != in {
		t.Fatalf("round trip: got %+v, want %+v", got, in)
	}
}

func TestC0581GateOmittedWhenNotSuspended(t *testing.T) {
	txt := setup.FormatSettings(setup.SettingsFile{Mode: setup.ModeInRepo, Project: "pickman"})
	if strings.Contains(txt, "[gate]") || strings.Contains(txt, "luau_specs") {
		t.Fatalf("an unsuspended file has a [gate] line:\n%s", txt)
	}
}

func TestC0581GateRefusesAnythingElse(t *testing.T) {
	for _, b := range []string{
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"off\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = true\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nother = \"suspended\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\nluau_specs = \"suspended\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n[gate]\nluau_specs = \"suspended\"\n",
	} {
		if _, err := setup.ParseSettings(b); err == nil {
			t.Errorf("expected an error for %q", b)
		}
	}
}

func TestC0581GateLoadedIntoState(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "settings.toml"), []byte(c0581File), 0o644); err != nil {
		t.Fatal(err)
	}
	none := func(string) (string, error) { return "", errors.New("none") }
	st, err := setup.LoadStateWithLookPath(root, t.TempDir(), nil, none, nil)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if st.LuauSpecs != "suspended" {
		t.Fatalf("state LuauSpecs = %q", st.LuauSpecs)
	}
}

func TestC0581GateKeptByThePlan(t *testing.T) {
	upd := setup.Update{Mode: setup.ModeInRepo, Project: "pickman", TestCommand: "go test ./..."}
	plan, err := setup.PlanApply(setup.State{Mode: setup.ModeInRepo, Project: "pickman", LuauSpecs: "suspended"}, upd)
	if err != nil {
		t.Fatalf("PlanApply: %v", err)
	}
	if !strings.Contains(plan.SettingsBody, "\n[gate]\nluau_specs = \"suspended\"\n") {
		t.Fatalf("the plan drops the switch:\n%s", plan.SettingsBody)
	}
	plan, err = setup.PlanApply(setup.State{Mode: setup.ModeInRepo, Project: "pickman"}, upd)
	if err != nil {
		t.Fatalf("PlanApply: %v", err)
	}
	if strings.Contains(plan.SettingsBody, "[gate]") {
		t.Fatalf("the plan adds a switch nobody set:\n%s", plan.SettingsBody)
	}
}

func TestC0581GateBlocksAModeChange(t *testing.T) {
	cur := setup.State{Mode: setup.ModeInRepo, Project: "pickman", LuauSpecs: "suspended"}
	for _, mode := range []setup.Mode{setup.ModeLocal, setup.ModeSeparate} {
		_, err := setup.PlanApply(cur, setup.Update{Mode: mode, Project: "pickman"})
		if err == nil || !strings.Contains(err.Error(), "luau_specs") {
			t.Fatalf("a %s plan while suspended: err = %v, want a refusal naming luau_specs", mode, err)
		}
	}
}
]==]

local NAMES = {
	"TestC0581GateParsesTheCommittedFile",
	"TestC0581GateRoundTrips",
	"TestC0581GateOmittedWhenNotSuspended",
	"TestC0581GateRefusesAnythingElse",
	"TestC0581GateLoadedIntoState",
	"TestC0581GateKeptByThePlan",
	"TestC0581GateBlocksAModeChange",
}

local function goEnv(): { [string]: string }
	local cache = `{BASE}/go-cache`
	fs.writeDir(cache)
	return {
		HOME = `{BASE}/home`,
		GOCACHE = `{cache}/go-build`,
		GOPATH = `{cache}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		XDG_CONFIG_HOME = `{BASE}/home/.config`,
	}
end

return t.spec("c0581: the Go settings reader carries the switch", function(it)
	it(
		"AC5: ParseSettings, FormatSettings, setup's state and its plan carry [gate] luau_specs, and a mode change is refused while it is set",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/setup/c0581_gate_test.go`, GO_TEST)
			local r = process.exec(
				"go",
				{ "test", "-count=1", "-run", "^TestC0581", "-v", "./internal/setup" },
				{ cwd = `{BASE}/go`, env = goEnv() }
			)
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.assert(string.find(r.stdout, "no tests to run", 1, true) == nil, `no test ran:\n{r.stdout}`)
			for _, name in NAMES do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end
		end
	)
end)
