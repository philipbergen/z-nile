package main

import (
	"testing"
)

func TestConflictOkAllowlist(t *testing.T) {
	t.Parallel()
	unconditional := []string{
		"affected", "audit", "backtest", "board", "budget", "busy", "capture", "check-design",
		"design-record", "doctor", "explain", "find", "go-status", "guard-bash", "guesses", "lessons",
		"list", "local-limit", "members", "merge-ready", "metrics", "model", "preflight",
		"promote-check", "prompt", "proof-cache", "questions", "reach-check", "reap",
		"roots", "rounds", "settings", "specs", "stamp", "static-cache", "talk", "taste", "trace",
		"vacuous-exempt", "watch-check", "who", "workstreams",
	}
	for _, cmd := range unconditional {
		if !conflictOk(cmd, nil) {
			t.Fatalf("expected %q to be conflict-OK", cmd)
		}
	}

	cases := []struct {
		name string
		cmd  string
		args []string
		want bool
	}{
		{"stats bare", "stats", nil, true},
		{"stats measure", "stats", []string{"--measure", "list_usd"}, true},
		{"stats refresh", "stats", []string{"--refresh"}, false},
		{"stats save", "stats", []string{"--save", "my-view"}, false},
		{"stats delete-view", "stats", []string{"--delete-view", "my-view"}, false},
		{"status bare", "status", nil, true},
		{"status fresh", "status", []string{"--fresh"}, true},
		{"status one id", "status", []string{"c0010"}, true},
		{"status project val", "status", []string{"--project", "z-nile"}, true},
		{"status color eq", "status", []string{"--color=never", "--no-color", "c0010"}, true},
		{"status color val", "status", []string{"--color", "always", "c0010"}, true},
		{"status help", "status", []string{"--help"}, true},
		{"status write", "status", []string{"c0010", "prepared"}, false},
		{"status unknown flag", "status", []string{"--bogus"}, false},
		{"status missing project val", "status", []string{"--project"}, false},
		{"status missing color val", "status", []string{"--color"}, false},
		{"raft-plan read", "raft-plan", nil, true},
		{"raft-plan closure", "raft-plan", []string{"--closure", "c0010"}, true},
		{"raft-plan apply", "raft-plan", []string{"--apply"}, false},
		{"skills check", "skills", []string{"--check"}, true},
		{"skills write", "skills", nil, false},
		{"skills check extra pos", "skills", []string{"--check", "extra"}, false},
		{"skills check unknown flag", "skills", []string{"--check", "--bogus"}, false},
		{"hooks check", "hooks", []string{"--check"}, true},
		{"hooks write", "hooks", nil, false},
		{"hooks check extra pos", "hooks", []string{"--check", "extra"}, false},
		{"hooks check unknown flag", "hooks", []string{"--check", "--bogus"}, false},
		{"decision show", "decision", []string{"show", "c0010"}, true},
		{"decision check", "decision", []string{"check", "c0010"}, true},
		{"decision add", "decision", []string{"add", "c0010"}, false},
		{"decision none", "decision", []string{"none", "c0010"}, false},
		{"decision bare", "decision", nil, false},
		{"plan show", "plan", []string{"show"}, true},
		{"plan check", "plan", []string{"check"}, true},
		{"plan set", "plan", []string{"set"}, false},
		{"plan add", "plan", []string{"add"}, false},
		{"plan remove", "plan", []string{"remove"}, false},
		{"plan move", "plan", []string{"move"}, false},
		{"outcome list", "outcome", []string{"list"}, true},
		{"outcome record", "outcome", []string{"record"}, false},
		{"pdi list", "pdi", []string{"list"}, true},
		{"pdi show", "pdi", []string{"show", "P0001"}, true},
		{"pdi check", "pdi", []string{"check", "P0001"}, true},
		{"pdi new", "pdi", []string{"new"}, false},
		{"pdi report", "pdi", []string{"report"}, false},
		{"pdi promote", "pdi", []string{"promote"}, false},
		{"pdi close", "pdi", []string{"close"}, false},
		{"restack abort", "restack", []string{"R0001", "--abort"}, true},
		{"restack continue", "restack", []string{"R0001", "--continue"}, false},
		{"restack abort and continue", "restack", []string{"R0001", "--abort", "--continue"}, false},
		{"restack abort and cascade", "restack", []string{"R0001", "--abort", "--cascade"}, false},
		{"restack bare", "restack", []string{"R0001"}, false},
		{"work ui", "work", []string{"--ui"}, true},
		{"work next", "work", []string{"next"}, false},
		{"work bare", "work", nil, false},
		{"unknown command fails closed", "future-write-cmd", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := conflictOk(tc.cmd, tc.args); got != tc.want {
				t.Fatalf("conflictOk(%q, %v) = %v, want %v", tc.cmd, tc.args, got, tc.want)
			}
		})
	}
}

func TestEveryNativeCommandClassified(t *testing.T) {
	t.Parallel()
	// Every command in nativeGoCommands must be intentionally classified: either conflict-OK (bare or via
	// pre-runLocal / form-gated rules) or explicitly refused.
	preRunLocal := map[string]bool{
		"app": true, "gocache": true, "hook": true, "init": true, "install": true, "kzone": true,
		"live": true, "release": true, "replace-file": true, "run": true, "tmp": true,
		"upgrade": true, "version": true, "wrap": true,
	}
	defaultRefused := map[string]bool{
		"approve": true, "check": true, "close": true, "commit": true, "compact": true,
		"decision": true, "dispatch": true, "done": true, "dream": true, "eval": true,
		"finish": true, "focus": true, "fold": true, "guess": true, "hooks": true,
		"idea": true, "land": true, "migrate": true, "new": true, "outcome": true, "publish": true,
		"pdi": true, "plan": true, "provenance": true, "ready": true,
		"rebalance-tributaries": true, "recombine": true, "record": true, "reject": true, "release": true,
		"remap": true, "renumber": true, "resolve": true, "restack": true, "rework": true, "rule": true, "rulings": true, "salvage": true,
		"skills": true, "spend": true, "stack": true, "stage": true, "start": true,
		"stop": true, "sync": true, "tributary-describe": true, "unfold": true, "watch-bootstrap": true,
		"watch-kick": true, "watch-net": true, "watch-trace": true, "work": true,
		"worktree": true, "worktree-prune": true, "block": true,
	}
	for _, name := range nativeGoCommands {
		if preRunLocal[name] {
			continue
		}
		ok := conflictOk(name, nil)
		if name == "raft-plan" || name == "stats" {
			if !ok {
				t.Fatalf("expected %s bare to be conflict-OK", name)
			}
			continue
		}
		if defaultRefused[name] {
			if ok {
				t.Fatalf("command %q is expected to be refused by default when called with no args", name)
			}
			continue
		}
		if !ok {
			t.Fatalf("command %q is neither in preRunLocal, defaultRefused, nor conflictOk", name)
		}
	}
}
