// f0742 AC6: dispatch retries schema_enforcement_failed at most ClaudeSchemaRetryLimit (1)
// time on the primary or quota-fallback CLI and never triggers cross-CLI quota fallback on
// refusal or schema_enforcement_failed.
// SEQUESTERED: check.sh overlays this into internal/cmd/dispatch.
package dispatch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"znile/internal/modelstep"
)

func f0742InstallAgyStub(t *testing.T, r *rig) {
	t.Helper()
	agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
	r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-helium-low\\tL\\ngemini-helium-medium\\tM\\ngemini-helium-high\\tH\\ngemini-helium-xhigh\\tX\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agyBin, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestF0742AC6_DispatchNoRefusalFallback(t *testing.T) {
	t.Parallel()

	multi := `[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agy]
xlight = { model = "gemini-helium-low" }
light = { model = "gemini-helium-medium" }
heavy = { model = "gemini-helium-high" }
ultra = { model = "gemini-helium-xhigh" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`

	// 1. Refusal stops immediately with zero fallback to installed agy.
	r := newRig(t, map[string]string{".models.toml": multi})
	f0742InstallAgyStub(t, r)
	var tried []string
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended(modelstep.OutcomeRefusal, "refused", 12)
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 1, modelstep.OutcomeRefusal)
	if !slices.Equal(tried, []string{"claude"}) {
		t.Fatalf("refusal tried %v, want [claude]", tried)
	}
	if st := r.state("c0010"); st.Outcome != modelstep.OutcomeRefusal || len(st.History) != 1 || st.History[0].CLI != "claude" {
		t.Fatalf("refusal triggered unexpected retry/fallback: %+v", st)
	}

	// 2. Persistent schema_enforcement_failed retries once on claude (2 total attempts) and never falls back to agy.
	r2 := newRig(t, map[string]string{".models.toml": multi})
	f0742InstallAgyStub(t, r2)
	tried = nil
	r2.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended(modelstep.OutcomeSchemaEnforcementFailed, "bad schema", 10)
	}
	r2.expect(r2.run("z-design", "c0010", "--cli", "claude"), 1, modelstep.OutcomeSchemaEnforcementFailed)
	if !slices.Equal(tried, []string{"claude", "claude"}) {
		t.Fatalf("schema_enforcement_failed tried %v, want [claude claude]", tried)
	}
	if st := r2.state("c0010"); st.Outcome != modelstep.OutcomeSchemaEnforcementFailed || len(st.History) != 2 || st.History[0].CLI != "claude" || st.History[1].CLI != "claude" {
		t.Fatalf("schema_enforcement_failed state = %+v", st)
	}

	// 3. Primary claude schema_enforcement_failed followed by ok succeeds in 2 attempts.
	r3 := newRig(t, map[string]string{".models.toml": multi})
	f0742InstallAgyStub(t, r3)
	tried = nil
	r3.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		if len(tried) == 1 {
			return ended(modelstep.OutcomeSchemaEnforcementFailed, "bad schema", 10)
		}
		return ended("ok", "done", 20)
	}
	r3.expect(r3.run("z-design", "c0010", "--cli", "claude"), 0, "ok")
	if !slices.Equal(tried, []string{"claude", "claude"}) {
		t.Fatalf("retry-to-ok tried %v, want [claude claude]", tried)
	}
	if st := r3.state("c0010"); st.Outcome != "ok" || len(st.History) != 2 {
		t.Fatalf("retry-to-ok state = %+v", st)
	}

	// 4. Primary agy quota -> fallback claude schema_enforcement_failed -> ok (3 total attempts, exit 0).
	r4 := newRig(t, map[string]string{".models.toml": multi})
	f0742InstallAgyStub(t, r4)
	tried = nil
	r4.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		switch len(tried) {
		case 1:
			return ended("quota", "rate limit", 5)
		case 2:
			return ended(modelstep.OutcomeSchemaEnforcementFailed, "bad schema", 8)
		default:
			return ended("ok", "done", 15)
		}
	}
	r4.expect(r4.run("z-design", "c0010", "--cli", "agy"), 0, "ok")
	if !slices.Equal(tried, []string{"agy", "claude", "claude"}) {
		t.Fatalf("fallback schema retry tried %v, want [agy claude claude]", tried)
	}
	if st := r4.state("c0010"); st.Outcome != "ok" || st.CLI != "claude" || len(st.History) != 3 {
		t.Fatalf("fallback schema retry state = %+v", st)
	}

	// 5. Primary agy quota -> fallback claude refusal stops immediately with no further CLI.
	r5 := newRig(t, map[string]string{".models.toml": multi})
	f0742InstallAgyStub(t, r5)
	tried = nil
	r5.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		if req.Argv[0] == "agy" {
			return ended("quota", "rate limit", 5)
		}
		return ended(modelstep.OutcomeRefusal, "refused", 9)
	}
	r5.expect(r5.run("z-design", "c0010", "--cli", "agy"), 1, modelstep.OutcomeRefusal)
	if !slices.Equal(tried, []string{"agy", "claude"}) {
		t.Fatalf("fallback refusal tried %v, want [agy claude]", tried)
	}
	if st := r5.state("c0010"); st.Outcome != modelstep.OutcomeRefusal || len(st.History) != 2 {
		t.Fatalf("fallback refusal state = %+v", st)
	}
}
