package c0732_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ac2RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0732_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

const ac2ProbeSource = `package dispatch

import (
	"strings"
	"testing"
)

func TestC0732AC2Probe(t *testing.T) {
	t.Parallel()
	issue := func(change func(*Facts)) Facts {
		f := Facts{ID: "c0010", Kind: "issue", Where: "backlog", Status: "new", AutoMerge: []string{GatePrep, GateRaft}}
		change(&f)
		return f
	}
	prepared := func(f *Facts) { f.Status, f.Design = "prepared", "ready" }

	cases := []struct {
		name string
		in   Facts
		want Action
		why  string
	}{
		{"prepared raftless with no last step runs raft-plan", issue(prepared), Action{Kind: ActionKindStep, Step: "raft-plan", Target: "c0010"}, ""},
		{"prepared raftless after z-design ok runs raft-plan", issue(func(f *Facts) { prepared(f); f.Last = &LastStep{Step: "z-design", Outcome: OutcomeOK} }), Action{Kind: ActionKindStep, Step: "raft-plan", Target: "c0010"}, ""},
		{"prepared raftless with own old claim runs raft-plan", issue(func(f *Facts) { prepared(f); f.OwnClaim = true }), Action{Kind: ActionKindStep, Step: "raft-plan", Target: "c0010"}, ""},
		{"prepared after raft-plan ok with LocalRaft runs z-raft", issue(func(f *Facts) { prepared(f); f.LocalRaft, f.Last = "R0010", &LastStep{Step: "raft-plan", Outcome: OutcomeOK} }), Action{Kind: ActionKindStep, Step: "z-raft", Target: "R0010"}, ""},
		{"prepared after raft-plan ok with empty LocalRaft falls through to z-ready", issue(func(f *Facts) { prepared(f); f.Last = &LastStep{Step: "raft-plan", Outcome: OutcomeOK} }), Action{Kind: ActionKindStep, Step: "z-ready", Target: "c0010"}, ""},
		{"new issue still runs z-design", issue(func(*Facts) {}), Action{Kind: ActionKindStep, Step: "z-design", Target: "c0010"}, ""},
		{"preparing by another terminal still stops", issue(func(f *Facts) { f.Status = "preparing" }), Action{Kind: ActionKindStop, Code: ExitFailure}, "another terminal"},
		{"closed issue still stops done", issue(func(f *Facts) { f.Status = "closed" }), Action{Kind: ActionKindStop, Code: ExitDone}, "won't do"},
		{"done issue still stops done", issue(func(f *Facts) { f.Where = "done" }), Action{Kind: ActionKindStop, Code: ExitDone}, "c0010 is done"},
		{"blocked issue with design ready still stops", issue(func(f *Facts) { f.Status, f.Design = "blocked", "ready" }), Action{Kind: ActionKindStop, Code: ExitFailure}, "c0010 is blocked with design: ready"},
		{"prepared issue with open PR still hits GateRaft", issue(func(f *Facts) { prepared(f); f.PR = &PR{Number: 8, State: "OPEN", Green: true, Mergeable: true, Head: "abc"} }), Action{Kind: ActionKindMerge, Gate: GateRaft, PR: 8, Target: "c0010", Head: "abc"}, ""},
		{"prepared issue with Raft set still follows raft", issue(func(f *Facts) { prepared(f); f.Raft = "R0010" }), Action{Kind: ActionKindStep, Step: StepFollow, Target: "R0010"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Next(tc.in)
			if tc.why != "" && !strings.Contains(got.Why, tc.why) {
				t.Errorf("why = %q, want substring %q", got.Why, tc.why)
			}
			got.Why = ""
			if got != tc.want {
				t.Errorf("Next() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
`

// TestC0732AC2_DispatchChainChecksRaftPlanBeforeReady runs a black-box probe against znile/internal/dispatch.Next via go test -overlay.
func TestC0732AC2_DispatchChainChecksRaftPlanBeforeReady(t *testing.T) {
	t.Parallel()
	top := ac2RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	tmp := t.TempDir()

	probePath := filepath.Join(tmp, "c0732_ac2_probe_test.go")
	if err := os.WriteFile(probePath, []byte(ac2ProbeSource), 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	replace := map[string]string{
		filepath.Join(goDir, "internal", "dispatch", "c0732_ac2_probe_test.go"): probePath,
	}
	if synth := os.Getenv("C0732_CHAIN_OVERLAY"); synth != "" {
		replace[filepath.Join(goDir, "internal", "dispatch", "chain.go")] = synth
	}
	overlayBytes, err := json.Marshal(struct {
		Replace map[string]string
	}{Replace: replace})
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlayBytes, 0o644); err != nil {
		t.Fatalf("write overlay: %v", err)
	}

	cmd := exec.Command("go", "test", "-overlay", overlayPath, "-count=1", "-v", "-run", "^TestC0732AC2Probe$", "./internal/dispatch")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test -overlay failed: %v\n%s", err, out)
	}
	text := string(out)
	if !strings.Contains(text, "--- PASS: TestC0732AC2Probe") || strings.Contains(text, "--- FAIL:") || strings.Contains(text, "--- SKIP:") {
		t.Fatalf("unexpected probe result:\n%s", text)
	}
}
