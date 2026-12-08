--!strict
-- c0555 AC1: Go internal/modelstep, internal/cmd/work, and internal/cmd/idea packages pass their
-- unit tests and black-box behavioral tests covering pure-Go supervisor caps/lifeline/flock/fast-exit/
-- DriveRequest.Env/zero-Perl, work planner/walk/capability/carrier/live-worker behavior, and idea parsing.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local MODELSTEP_ACCEPTANCE_GO = [==[
package modelstep_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/modelstep"
)

func TestC0555ModelstepAcceptance(t *testing.T) {
	t.Run("adapters_argv_and_tokens", func(t *testing.T) {
		for _, rt := range []string{"claude-cli", "grok-cli", "kimi-cli", "agy-cli", "cursor-cli"} {
			ad, err := modelstep.Get(rt)
			if err != nil {
				t.Fatalf("Get(%q): %v", rt, err)
			}
			argv := ad.Argv(modelstep.Request{
				Prompt:  "hello",
				Model:   "test-model",
				Effort:  "high",
				Cwd:     "/tmp/work",
				Session: "11111111-1111-4111-8111-111111111111",
			})
			if len(argv) < 3 {
				t.Fatalf("%s argv too short: %v", rt, argv)
			}
		}
		if _, err := modelstep.Get("unknown-runtime"); err == nil {
			t.Fatal("expected error for unknown runtime")
		}
		if !modelstep.IsAgyBackgroundIdle("  root agent idle; waiting for 2 background task(s) to finish ") {
			t.Fatal("expected agy background idle line to match")
		}
		if modelstep.IsAgyBackgroundIdle("waiting for quota to reset") {
			t.Fatal("quota wait must not match agy background idle")
		}
	})

	t.Run("flock_stop_marker_and_fast_exit_lifeline", func(t *testing.T) {
		dir := t.TempDir()
		lockPath := filepath.Join(dir, "run.lock")
		lk, ok := modelstep.HoldLock(lockPath)
		if !ok || lk == nil {
			t.Fatal("HoldLock failed on fresh lock")
		}
		if !modelstep.LockHeld(lockPath) {
			t.Fatal("LockHeld returned false while lock held")
		}
		if !modelstep.SameRun(modelstep.Identity{PGID: 99999, LockFile: lockPath}) {
			t.Fatal("SameRun returned false for valid pgid + held lock")
		}
		if modelstep.SameRun(modelstep.Identity{PGID: 1, LockFile: lockPath}) {
			t.Fatal("SameRun must refuse pgid <= 1")
		}
		_ = lk.Close()

		stateDir := filepath.Join(dir, "stopped-state")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, modelstep.StopFile), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ad, err := modelstep.Get("claude-cli")
		if err != nil {
			t.Fatal(err)
		}
		res := modelstep.Run(context.Background(), modelstep.RunRequest{
			Argv:         []string{"sh", "-c", "exit 0"},
			Program:      "/bin/sh",
			Cwd:          dir,
			Env:          os.Environ(),
			Adapter:      ad,
			Cap:          10000,
			StallSeconds: 10,
			ToolSeconds:  10,
			StateDir:     stateDir,
		})
		if res.Outcome != "stopped" {
			t.Fatalf("expected stopped outcome when stop marker exists, got %q (%s)", res.Outcome, res.Detail)
		}

		// Fast-exiting command must not race lifeline setpgid/EPERM (F6).
		for i := 0; i < 5; i++ {
			fastRes := modelstep.Run(context.Background(), modelstep.RunRequest{
				Argv:         []string{"true"},
				Program:      "/usr/bin/true",
				Cwd:          dir,
				Env:          os.Environ(),
				Adapter:      ad,
				Cap:          10000,
				StallSeconds: 10,
				ToolSeconds:  10,
				StateDir:     filepath.Join(dir, "fast-state"),
			})
			if fastRes.Outcome != "ok" {
				t.Fatalf("fast-exit iter %d failed: outcome=%q detail=%q", i, fastRes.Outcome, fastRes.Detail)
			}
		}
	})

	t.Run("cap_and_drive_env_guard_enforcement", func(t *testing.T) {
		dir := t.TempDir()
		ad, err := modelstep.Get("claude-cli")
		if err != nil {
			t.Fatal(err)
		}
		capScript := filepath.Join(dir, "cap-cli.sh")
		scriptBody := "#!/bin/sh\n" +
			"printf '%s\\n' '{\"type\":\"assistant\",\"message\":{\"id\":\"m1\",\"usage\":{\"input_tokens\":600,\"output_tokens\":500},\"content\":[{\"type\":\"text\",\"text\":\"hi\"}]}}'\n" +
			"sleep 30\n"
		if err := os.WriteFile(capScript, []byte(scriptBody), 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res := modelstep.Run(ctx, modelstep.RunRequest{
			Argv:         []string{"claude"},
			Program:      capScript,
			Cwd:          dir,
			Env:          os.Environ(),
			Adapter:      ad,
			Cap:          500,
			StallSeconds: 10,
			ToolSeconds:  10,
			StateDir:     filepath.Join(dir, "cap-state"),
		})
		if res.Outcome != "cap" || !strings.Contains(res.Detail, "max_tokens") {
			t.Fatalf("expected cap on max_tokens, got outcome=%q detail=%q", res.Outcome, res.Detail)
		}
		if res.Tokens < 1100 {
			t.Fatalf("expected >=1100 tokens recorded, got %d", res.Tokens)
		}

		// Drive respects explicit Env and refuses when Guard returns a reason (F6).
		binDir := filepath.Join(dir, "fakebin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeAgy := filepath.Join(binDir, "agy")
		if err := os.WriteFile(fakeAgy, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		driven := modelstep.Drive(ctx, modelstep.DriveRequest{
			Spec: modelstep.ModelSpec{
				CLI:       "agy",
				Runtime:   "agy-cli",
				Model:     "gemini-4-neon-high",
				MaxTokens: 100000,
			},
			Settings: modelstep.Settings{StallSeconds: 120, ToolSeconds: 120},
			Prompt:   "hi",
			Cwd:      dir,
			StateDir: filepath.Join(dir, "drive-state"),
			Path:     binDir,
			Env:      []string{"HOME=" + dir, "PATH=" + binDir},
			Guard: func(bin string) string {
				return "refusing to start " + bin + ": outside .cache"
			},
		})
		if driven.Outcome != "failed" || !strings.Contains(driven.Detail, "outside .cache") {
			t.Fatalf("expected Guard refusal from Drive, got outcome=%q detail=%q", driven.Outcome, driven.Detail)
		}
	})
}
]==]

local IDEA_ACCEPTANCE_GO = [==[
package idea_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/idea"
)

func TestC0555IdeaAcceptance(t *testing.T) {
	rawDraft := "## Problem\n- The tool misses a check.\n\n## Solution\n- Add the missing check.\n\n## Non-goals\n- Refactoring unrelated code.\n"
	draft, why := idea.ParseDraft(rawDraft)
	if draft == nil || why != "" {
		t.Fatalf("ParseDraft failed: %q", why)
	}
	if len(draft.Problem) != 1 || len(draft.Solution) != 1 || len(draft.NonGoals) != 1 {
		t.Fatalf("unexpected draft counts: %+v", draft)
	}
	if bad, msg := idea.ParseDraft("## Problem\n- Missing period\n\n## Solution\n- Fix it.\n"); bad != nil || msg == "" {
		t.Fatalf("expected ParseDraft refusal for unpunctuated line, got %+v %q", bad, msg)
	}

	findings, verdict := idea.ParseReview("## Findings\n- F1: Solution is too broad.\n- F2: Missing fence.\n\n## Verdict\nrevise\n")
	if verdict != "revise" || len(findings) != 2 {
		t.Fatalf("ParseReview: verdict=%q findings=%+v", verdict, findings)
	}
	answers := idea.ParseAnswers("## Answers\n- F1: revised\n- F2: disputed: Intentional scope.\n")
	open := idea.OpenLines(findings, answers, "idea-review-001")
	if len(open) != 1 || !strings.Contains(open[0], "idea-review-001 F2:") || !strings.Contains(open[0], "disputed:") {
		t.Fatalf("unexpected OpenLines: %+v", open)
	}

	stream := "{\"type\":\"result\",\"result\":\"## Problem\\n- One sentence.\"}\n{\"event\":\"result\",\"result\":{\"status\":\"SUCCESS\",\"response\":\"Done.\"}}\n"
	prose := idea.Prose(stream)
	if !strings.Contains(prose, "One sentence.") || !strings.Contains(prose, "Done.") {
		t.Fatalf("Prose missed stream text: %q", prose)
	}
}
]==]

local WORK_ACCEPTANCE_GO = [==[
package work_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/work"
)

func TestC0555WorkAcceptance(t *testing.T) {
	// Active raft with an unfinished layer asks to implement (activity == "code").
	in := work.Input{
		Rafts: []work.RaftFact{
			{
				ID:          "R0010",
				Title:       "Test raft",
				Where:       "active",
				Status:      "active",
				DesignReady: true,
				DepsMet:     true,
				Issues:      []string{"c0010"},
				Layers: []work.LayerFact{
					{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Commits: 1, OnlyStart: true, Finished: false},
				},
				Stacked: true,
				Holder:  "tester",
				Since:   "2026-12-07",
				Level:   "normal",
			},
		},
		Issues: []work.IssueFact{
			{
				ID:          "c0010",
				Status:      "active",
				Raft:        "R0010",
				DesignReady: true,
				Level:       "normal",
			},
		},
		Asked: "R0010",
	}
	d := work.Decide(in)
	if d.Action != "implement" || d.Raft != "R0010" {
		t.Fatalf("expected implement for R0010 layer 1, got %+v", d)
	}
	act, unit, lvl := work.ActivityOf(in, d)
	if act != "code" || unit != "R0010" || lvl != "normal" {
		t.Fatalf("expected ActivityOf=(code, R0010, normal), got (%q, %q, %q)", act, unit, lvl)
	}
	statusLines := work.Status(in.Rafts)
	if len(statusLines) != 1 || !strings.Contains(statusLines[0], "R0010") || !strings.Contains(statusLines[0], "holder tester") {
		t.Fatalf("unexpected Status output: %+v", statusLines)
	}

	// Non-vacuous capability refusal: missing "code" activity must return wait naming the missing worker.
	inWithCap := in
	inWithCap.Capable = &work.Capability{
		CLI: "grok",
		Lacks: func(activity, level string) string {
			return "claude (" + activity + "/" + level + ")"
		},
	}
	wd := work.Decide(inWithCap)
	if wd.Action != "wait" || !strings.Contains(wd.Why, "waiting for a worker with ") {
		t.Fatalf("expected wait with 'waiting for a worker with ', got %+v", wd)
	}

	// GraphOf for a done raft reports it has landed.
	doneIn := work.Input{
		Rafts: []work.RaftFact{{ID: "R0099", Where: "done"}},
	}
	if got := work.GraphOf(doneIn, "R0099", nil); !strings.Contains(got, "has landed") {
		t.Fatalf("expected landed message from GraphOf, got %q", got)
	}
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

return t.spec("c0555 AC1: Go modelstep, work, and idea packages", function(it)
	it(
		"Go modelstep, work, and idea packages pass unit tests and black-box work/idea/supervisor checks",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-work-idea`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			for _, pkg in { "internal/modelstep", "internal/cmd/work", "internal/cmd/idea" } do
				t.expect(fs.isDir(`{godir}/{pkg}`)).toBe(true)
			end

			fs.writeFile(`{godir}/internal/modelstep/c0555_acceptance_test.go`, MODELSTEP_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/cmd/idea/c0555_acceptance_test.go`, IDEA_ACCEPTANCE_GO)
			fs.writeFile(`{godir}/internal/cmd/work/c0555_acceptance_test.go`, WORK_ACCEPTANCE_GO)

			local env = goEnv(base)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"./internal/modelstep",
				"./internal/cmd/work",
				"./internal/cmd/idea",
			}, { cwd = godir, env = env })
			if not r.ok then
				error(`go test AC1 failed ({r.code}):\n{r.stdout}\n{r.stderr}`, 0)
			end
			t.expect(string.find(r.stdout, "FAIL", 1, true) == nil).toBe(true)
			t.expect(string.find(r.stdout, "ok", 1, true) ~= nil).toBe(true)
		end
	)
end)
