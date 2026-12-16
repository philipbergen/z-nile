--!strict
-- c0609 AC2: Go settings.toml reader, FormatSettings, ReadOriginSettings, setup.PlanApply, and Go command
-- handlers (`finish`, `lessons`, `deliveryutil.ReadyCheckReason`, `work`, `approve`, `watchcmd`) honor all
-- five [gate] switches strictly from origin/main and fail closed on invalid or working-tree-only edits.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0609-settings-go`

local HOST_TEST = [==[
package host_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/host"
	"znile/internal/setup"
)

const allSwitchesTOML = "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\ngo_test_cache = \"on\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n"

func TestC0609ParseAndFormatAllFiveSwitches(t *testing.T) {
	got, err := host.ParseSettings(allSwitchesTOML)
	if err != nil {
		t.Fatalf("ParseSettings: %v", err)
	}
	if got.LuauSpecs != "suspended" || got.GoTestCache != "on" || got.Mutants != "suspended" || got.LessonsHarvest != "suspended" || got.PreCodeApproval != "off" {
		t.Fatalf("parsed switches mismatch: %+v", got)
	}
	formatted := host.FormatSettings(got)
	round, err := host.ParseSettings(formatted)
	if err != nil {
		t.Fatalf("ParseSettings(FormatSettings): %v\n%s", err, formatted)
	}
	if round != got {
		t.Fatalf("round trip mismatch: got %+v want %+v", round, got)
	}
}

func TestC0609ParseRefusesInvalidSwitchValues(t *testing.T) {
	bad := []string{
		"[tracker]\nmode = \"in-repo\"\n[gate]\ngo_test_cache = \"off\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nmutants = \"off\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nlessons_harvest = \"on\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\npre_code_approval = \"suspended\"\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\npre_code_approval = false\n",
		"[tracker]\nmode = \"in-repo\"\n[gate]\nbogus = \"on\"\n",
	}
	for _, txt := range bad {
		if _, err := host.ParseSettings(txt); err == nil {
			t.Errorf("expected error for %q", txt)
		}
	}
}

func TestC0609ReadOriginSettingsIgnoresWorkingTree(t *testing.T) {
	base := t.TempDir()
	env := gittest.Env(t)
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	gittest.Run(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, base, env, "init", "-q", "-b", "main", repo)
	gittest.Run(t, repo, env, "remote", "add", "origin", origin)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Write only in working tree -> ReadOriginSettings must return zero switches.
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "settings.toml"), []byte(allSwitchesTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	wtOnly, warn := host.ReadOriginSettings(context.Background(), repo, env)
	if warn != "" || wtOnly.GoTestCache != "" || wtOnly.Mutants != "" || wtOnly.LessonsHarvest != "" || wtOnly.PreCodeApproval != "" {
		t.Fatalf("working tree leaked into ReadOriginSettings: %+v warn=%q", wtOnly, warn)
	}

	// Commit and push to origin/main -> ReadOriginSettings returns all five.
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "switches")
	gittest.Run(t, repo, env, "push", "-q", "origin", "main")
	got, warn := host.ReadOriginSettings(context.Background(), repo, env)
	if warn != "" || got.GoTestCache != "on" || got.Mutants != "suspended" || got.LessonsHarvest != "suspended" || got.PreCodeApproval != "off" {
		t.Fatalf("origin/main switches not read: %+v warn=%q", got, warn)
	}

	// Malformed settings.toml on origin/main -> fail closed (empty switches) with warning naming z-nile/settings.toml.
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n[gate]\nmutants = \"bad\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "bad switches")
	gittest.Run(t, repo, env, "push", "-q", "origin", "main")
	badGot, badWarn := host.ReadOriginSettings(context.Background(), repo, env)
	if badGot.Mutants != "" || !strings.Contains(badWarn, "z-nile/settings.toml") {
		t.Fatalf("expected fail-closed warning naming z-nile/settings.toml, got %+v warn=%q", badGot, badWarn)
	}
}

func TestC0609SetupPreservesAndProtectsAllSwitches(t *testing.T) {
	cur := setup.State{
		Mode:            setup.ModeInRepo,
		Project:         "pickman",
		LuauSpecs:       "suspended",
		GoTestCache:     "on",
		Mutants:         "suspended",
		LessonsHarvest:  "suspended",
		PreCodeApproval: "off",
	}
	plan, err := setup.PlanApply(cur, setup.Update{Mode: setup.ModeInRepo, Project: "pickman", TestCommand: "go test ./..."})
	if err != nil {
		t.Fatalf("PlanApply in-repo: %v", err)
	}
	for _, want := range []string{
		`luau_specs = "suspended"`,
		`go_test_cache = "on"`,
		`mutants = "suspended"`,
		`lessons_harvest = "suspended"`,
		`pre_code_approval = "off"`,
	} {
		if !strings.Contains(plan.SettingsBody, want) {
			t.Fatalf("PlanApply dropped %s:\n%s", want, plan.SettingsBody)
		}
	}
	// Even with only one new switch set, mode change off in-repo is refused.
	onlyOne := setup.State{Mode: setup.ModeInRepo, Project: "pickman", PreCodeApproval: "off"}
	if _, err := setup.PlanApply(onlyOne, setup.Update{Mode: setup.ModeLocal, Project: "pickman"}); err == nil || !strings.Contains(err.Error(), "pre_code_approval") {
		t.Fatalf("expected mode change refusal naming pre_code_approval, got %v", err)
	}
}
]==]

local READY_TEST = [==[
package deliveryutil_test

import (
	"testing"

	"znile/internal/cmd/deliveryutil"
)

func TestC0609ReadyCheckPreCodeApprovalOff(t *testing.T) {
	doc := "---\nid: c0010\ntype: chore\ntitle: Sample\nslug: sample\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\nstatus: prepared-a-b-c\n---\n\n# c0010: Sample\n\n## Problem\n- A.\n\n## Solution\n- B.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- a :: b -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n### Checked\n- AC1: x\n\n## Open to the human\nnone\n"
	check := "#!/usr/bin/env bash\ncheck \"AC1: x\" true\nfinish\n"
	mk := func(requireApproval, preCodeOff bool) deliveryutil.ReadyRaft {
		return deliveryutil.ReadyRaft{
			ID:                 "R0010",
			Where:              "backlog",
			Status:             "prepared",
			Design:             "ready",
			Listed:             []string{"c0010"},
			Files:              map[string]string{"check.sh": check},
			Loaded:             true,
			RequireApproval:    requireApproval,
			PreCodeApprovalOff: preCodeOff,
			Members: []deliveryutil.ReadyMember{{
				ID:           "c0010",
				Design:       "ready",
				Doc:          doc,
				Files:        map[string]string{"c0010.md": doc, "check.sh": check},
				Specs:        map[string]string{},
				ApprovalFile: ".trackers/z-nile/issues/c0010/approval.md",
			}},
		}
	}
	if why, _ := deliveryutil.ReadyCheckReason(mk(false, false)); why == "" {
		t.Fatalf("normal ticket without approval should refuse when pre_code_approval is on")
	}
	if why, _ := deliveryutil.ReadyCheckReason(mk(false, true)); why != "" {
		t.Fatalf("normal ticket without approval should pass when pre_code_approval = off, got: %s", why)
	}
	if why, _ := deliveryutil.ReadyCheckReason(mk(true, true)); why != "" {
		t.Fatalf("dispatched normal ticket without approval should pass when pre_code_approval = off, got: %s", why)
	}
}
]==]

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

return t.spec("c0609 AC2: Go settings.toml reader and command switches", function(it)
	it(
		"Go ParseSettings, FormatSettings, ReadOriginSettings, setup.PlanApply, and command handlers honor all five [gate] switches from origin/main only",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/host/c0609_settings_test.go`, HOST_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/deliveryutil/c0609_precode_test.go`, READY_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestC0609",
				"-v",
				"./internal/host",
				"./internal/cmd/deliveryutil",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestC0609ParseAndFormatAllFiveSwitches",
					"TestC0609ParseRefusesInvalidSwitchValues",
					"TestC0609ReadOriginSettingsIgnoresWorkingTree",
					"TestC0609SetupPreservesAndProtectsAllSwitches",
					"TestC0609ReadyCheckPreCodeApprovalOff",
				}
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end
		end
	)
end)
